package main

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"crfantasyleague/backend/data"
	"crfantasyleague/backend/database"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	"golang.org/x/oauth2"
)

const (
	sessionCookie = "crfl_session"
	sessionTTL    = 12 * time.Hour
)

type sessionClaims struct {
	Username   string `json:"username,omitempty"`
	GlobalName string `json:"globalName,omitempty"`
	AvatarURL  string `json:"avatarUrl,omitempty"`
	jwt.RegisteredClaims
}

// Continue accepting bearer tokens for API clients, in addition to browser cookies.
func AuthMiddleware(pub *rsa.PublicKey) gin.HandlerFunc {
	return func(c *gin.Context) {
		var raw string
		if header := c.GetHeader("Authorization"); header != "" {
			parts := strings.Fields(header)
			if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
				c.AbortWithStatus(http.StatusUnauthorized)
				return
			}
			raw = parts[1]
		} else {
			raw, _ = c.Cookie(sessionCookie)
		}
		claims := &sessionClaims{}
		tok, err := jwt.ParseWithClaims(raw, claims, func(t *jwt.Token) (interface{}, error) {
			return pub, nil
		}, jwt.WithValidMethods([]string{"RS256"}), jwt.WithIssuer("crfantasyleague"), jwt.WithExpirationRequired())
		if err != nil || !tok.Valid || claims.Subject == "" {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		c.Set("userID", claims.Subject)
		c.Set("session", claims)
		c.Next()
	}
}

type appConfig struct {
	FrontendURL    string
	SecureCookies  bool
	DiscordUserURL string
	OAuth          *oauth2.Config
	DB             *pgxpool.Pool
	Leagues        database.LeagueStore
	Rosters        database.LeagueRosterStore
}

func setCookie(c *gin.Context, name, value, path string, maxAge int, secure bool) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(name, value, maxAge, path, "", secure, true)
}

func trustedBrowserRequest(c *gin.Context, frontend string) bool {
	origin := c.GetHeader("Origin")
	return (origin == "" || origin == frontend) &&
		c.GetHeader("Sec-Fetch-Site") != "cross-site"
}

func newRouter(config appConfig, key *rsa.PrivateKey) *gin.Engine {
	r := gin.Default()
	// Do not trust arbitrary X-Forwarded-* headers from the public internet.
	_ = r.SetTrustedProxies(nil)
	frontend := strings.TrimRight(config.FrontendURL, "/")
	loginError := func(c *gin.Context, reason string) {
		c.Redirect(http.StatusSeeOther, frontend+"/login?error="+url.QueryEscape(reason))
	}
	login := func(c *gin.Context) {
		b := make([]byte, 32)
		if _, err := rand.Read(b); err != nil {
			loginError(c, "unavailable")
			return
		}
		state := base64.RawURLEncoding.EncodeToString(b)
		setCookie(c, "oauth_state", state, "/auth/callback", 300, config.SecureCookies)
		c.Header("Cache-Control", "no-store")
		c.Redirect(http.StatusFound, config.OAuth.AuthCodeURL(state))
	}
	r.GET("/login", login) // Keep the original backend login URL working.
	r.GET("/auth/login", login)

	r.GET("/auth/callback", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		expected, err := c.Cookie("oauth_state")
		setCookie(c, "oauth_state", "", "/auth/callback", -1, config.SecureCookies)
		state := c.Query("state")
		if err != nil || expected == "" || state == "" || subtle.ConstantTimeCompare([]byte(state), []byte(expected)) != 1 {
			loginError(c, "state")
			return
		}
		if c.Query("error") != "" || c.Query("code") == "" {
			loginError(c, "cancelled")
			return
		}

		ctx := c.Request.Context()
		token, err := config.OAuth.Exchange(ctx, c.Query("code"))
		if err != nil {
			loginError(c, "unavailable")
			return
		}
		client := config.OAuth.Client(ctx, token)
		client.Timeout = 15 * time.Second
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, config.DiscordUserURL, nil)
		if err != nil {
			loginError(c, "unavailable")
			return
		}
		res, err := client.Do(req)
		if err != nil {
			loginError(c, "unavailable")
			return
		}
		defer res.Body.Close()
		user := struct {
			ID         string `json:"id"`
			Username   string `json:"username"`
			GlobalName string `json:"global_name"`
			Avatar     string `json:"avatar"`
		}{}
		if res.StatusCode != http.StatusOK || json.NewDecoder(res.Body).Decode(&user) != nil || user.ID == "" {
			loginError(c, "unavailable")
			return
		}
		avatarURL := ""
		if user.Avatar != "" {
			avatarURL = fmt.Sprintf("https://cdn.discordapp.com/avatars/%s/%s.png?size=128", url.PathEscape(user.ID), url.PathEscape(user.Avatar))
		}
		if config.DB != nil {
			if err := database.SaveDiscordUser(
				ctx,
				config.DB,
				user.ID,
				user.Username,
				user.GlobalName,
				avatarURL,
			); err != nil {
				log.Printf("Failed to save Discord user: %v", err)
				loginError(c, "unavailable")
				return
			}
		}
		claims := sessionClaims{
			Username: user.Username, GlobalName: user.GlobalName, AvatarURL: avatarURL,
			RegisteredClaims: jwt.RegisteredClaims{
				Subject: user.ID, Issuer: "crfantasyleague",
				IssuedAt: jwt.NewNumericDate(time.Now()), ExpiresAt: jwt.NewNumericDate(time.Now().Add(sessionTTL)),
			},
		}
		signed, err := jwt.NewWithClaims(jwt.SigningMethodRS256, claims).SignedString(key)
		if err != nil {
			loginError(c, "unavailable")
			return
		}
		// The JWT never enters a URL or JavaScript-accessible storage.
		setCookie(c, sessionCookie, signed, "/", int(sessionTTL.Seconds()), config.SecureCookies)
		c.Redirect(http.StatusSeeOther, frontend+"/")
	})

	r.POST("/auth/logout", func(c *gin.Context) {
		// Cookies authenticate requests automatically; require a trusted browser origin
		// on this state-changing endpoint. Non-browser clients may omit Origin.
		if !trustedBrowserRequest(c, frontend) {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
		c.Header("Cache-Control", "no-store")
		setCookie(c, sessionCookie, "", "/", -1, config.SecureCookies)
		c.Status(http.StatusNoContent)
	})

	// List the imported player catalog from PostgreSQL.
	r.GET("/api/players", func(c *gin.Context) {
		players, err := database.GetPlayers(
			c.Request.Context(),
			config.DB,
		)

		if err != nil {
			log.Printf("Failed to retrieve players: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{
				"error": "Failed to retrieve players",
			})
			return
		}

		//Format response
		result := make([]gin.H, 0, len(players))

		for _, player := range players {
			result = append(result, gin.H{
				"id":            player.ExternalID,
				"name":          player.Name,
				"country":       player.Country,
				"countryCode":   player.CountryCode,
				"qualification": player.Qualification,
				"route":         player.Route,
				"bio":           player.Bio,
				"image":         player.ImageURL,
				"source":        player.SourceURL,
				"imageSource":   player.ImageSourceURL,
			})
		}

		c.JSON(http.StatusOK, result)
	})

	registerPlayerStats(r, config.DB)

	api := r.Group("/api")
	api.Use(func(c *gin.Context) { c.Header("Cache-Control", "no-store"); c.Next() })
	api.Use(AuthMiddleware(&key.PublicKey))
	api.GET("/me", func(c *gin.Context) {
		claims := c.MustGet("session").(*sessionClaims)
		c.JSON(http.StatusOK, gin.H{
			"userID": claims.Subject, "username": claims.Username,
			"globalName": claims.GlobalName, "avatarUrl": claims.AvatarURL,
			"expiresAt": claims.ExpiresAt.Time.UTC().Format(time.RFC3339),
		})
	})
	api.GET("/leagues", func(c *gin.Context) {
		if config.Leagues == nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "League storage is unavailable"})
			return
		}
		leagues, err := config.Leagues.ListLeagues(c.Request.Context(), c.GetString("userID"))
		if err != nil {
			log.Printf("Failed to list leagues: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load leagues"})
			return
		}
		c.JSON(http.StatusOK, leagues)
	})
	api.GET("/leagues/public", func(c *gin.Context) {
		if config.Leagues == nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "League storage is unavailable"})
			return
		}
		leagues, err := config.Leagues.ListPublicLeagues(c.Request.Context(), c.GetString("userID"))
		if err != nil {
			log.Printf("Failed to list public leagues: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not load public leagues"})
			return
		}
		c.JSON(http.StatusOK, leagues)
	})
	api.POST("/leagues", func(c *gin.Context) {
		if !trustedBrowserRequest(c, frontend) {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
		var input struct {
			Name       string `json:"name"`
			MaxMembers int32  `json:"maxMembers"`
			IsPrivate  bool   `json:"isPrivate"`
		}
		if err := c.ShouldBindJSON(&input); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Provide a league name and member limit"})
			return
		}
		input.Name = strings.TrimSpace(input.Name)
		if input.Name == "" || input.MaxMembers < 1 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Provide a league name and a positive member limit"})
			return
		}
		if config.Leagues == nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "League storage is unavailable"})
			return
		}
		league, err := config.Leagues.CreateLeague(
			c.Request.Context(),
			input.Name,
			input.MaxMembers,
			c.GetString("userID"),
			input.IsPrivate,
		)
		if err != nil {
			log.Printf("Failed to create league: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not create league"})
			return
		}
		c.JSON(http.StatusCreated, league)
	})
	api.POST("/leagues/:id/join", func(c *gin.Context) {
		if !trustedBrowserRequest(c, frontend) {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
		leagueID, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || leagueID < 1 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Provide a valid league ID"})
			return
		}
		if config.Leagues == nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "League storage is unavailable"})
			return
		}
		league, err := config.Leagues.JoinPublicLeague(
			c.Request.Context(),
			leagueID,
			c.GetString("userID"),
		)
		respondLeagueJoin(c, league, err, "Public league not found")
	})
	api.POST("/leagues/join-by-invite", func(c *gin.Context) {
		if !trustedBrowserRequest(c, frontend) {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
		var input struct {
			InviteCode string `json:"inviteCode"`
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
		if err := c.ShouldBindJSON(&input); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Provide an invite code."})
			return
		}
		code := strings.TrimSpace(input.InviteCode)
		if code == "" || len(code) > 128 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Provide an invite code."})
			return
		}
		if config.Leagues == nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "League storage is unavailable"})
			return
		}
		league, err := config.Leagues.JoinLeagueByInvite(c.Request.Context(), code, c.GetString("userID"))
		respondLeagueJoin(c, league, err, "Invalid invite code.")
	})
	registerLeagueRosterRoutes(api, config.Rosters, frontend)
	registerWorldFinalsReplay(api, config.DB)
	return r
}

func respondLeagueJoin(c *gin.Context, league database.League, err error, notFound string) {
	switch {
	case errors.Is(err, database.ErrLeagueNotFound), errors.Is(err, database.ErrPrivateLeague):
		c.JSON(http.StatusNotFound, gin.H{"error": notFound})
	case errors.Is(err, database.ErrAlreadyMember):
		c.JSON(http.StatusConflict, gin.H{"error": "You have already joined this league"})
	case errors.Is(err, database.ErrLeagueFull):
		c.JSON(http.StatusConflict, gin.H{"error": "This league is full"})
	case err != nil:
		log.Printf("Failed to join league: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not join league"})
	default:
		c.JSON(http.StatusOK, league)
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func validOrigin(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && u.User == nil && (u.Path == "" || u.Path == "/") && u.RawQuery == "" && u.Fragment == ""
}

func main() {
	if err := godotenv.Load(".env"); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Fatal("Could not load environment file: ", err)
	}
	if os.Getenv("DISCORD_CLIENT_SECRET") == "" {
		log.Fatal("DISCORD_CLIENT_SECRET is required")
	}
	frontend := strings.TrimRight(envOr("FRONTEND_URL", "http://localhost:5173"), "/")
	if !validOrigin(frontend) {
		log.Fatal("FRONTEND_URL must be an http(s) origin without a path")
	}
	redirect := envOr("DISCORD_REDIRECT_URL", "http://localhost:8080/auth/callback")
	callback, err := url.Parse(redirect)
	if err != nil || callback.Host == "" || (callback.Scheme != "http" && callback.Scheme != "https") || callback.Path != "/auth/callback" || callback.User != nil || callback.RawQuery != "" || callback.Fragment != "" {
		log.Fatal("DISCORD_REDIRECT_URL must be an http(s) URL ending in /auth/callback")
	}
	pem, err := os.ReadFile(envOr("JWT_PRIVATE_KEY_PATH", "./private.pem"))
	if err != nil {
		log.Fatal("Could not load private key: ", err)
	}
	key, err := jwt.ParseRSAPrivateKeyFromPEM(pem)
	if err != nil {
		log.Fatal("Could not parse private key: ", err)
	}
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL is required")
	}
	dbContext, cancelDBConnect := context.WithTimeout(context.Background(), 5*time.Second)
	db, err := database.Connect(dbContext, databaseURL)
	cancelDBConnect()
	if err != nil {
		log.Fatal("Could not connect to PostgreSQL: ", err)
	}
	defer db.Close()

	seedContext, cancelSeed := context.WithTimeout(context.Background(), 30*time.Second)
	seeded, err := data.LoadStartup(seedContext, db)
	cancelSeed()
	if err != nil {
		log.Fatal("Could not seed CRL data: ", err)
	}
	log.Printf("Loaded CRL data: %d players, %d series, %d player results", seeded.Players, seeded.Matches, seeded.Results)

	// Bound OAuth exchange requests as well as Discord profile requests.
	http.DefaultClient.Timeout = 15 * time.Second
	r := newRouter(appConfig{
		FrontendURL: frontend, SecureCookies: callback.Scheme == "https",
		DB: db, Leagues: database.NewLeagueStore(db), Rosters: database.NewLeagueRosterStore(db),
		DiscordUserURL: "https://discord.com/api/users/@me",
		OAuth: &oauth2.Config{
			ClientID:     envOr("DISCORD_CLIENT_ID", "1565415990093684767"),
			ClientSecret: os.Getenv("DISCORD_CLIENT_SECRET"), RedirectURL: redirect,
			Scopes:   []string{"identify"},
			Endpoint: oauth2.Endpoint{AuthURL: "https://discord.com/oauth2/authorize", TokenURL: "https://discord.com/api/oauth2/token"},
		},
	}, key)
	server := &http.Server{Addr: ":" + envOr("PORT", "8080"), Handler: r, ReadHeaderTimeout: 10 * time.Second}
	log.Fatal(server.ListenAndServe())
}
