package main

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"crfantasyleague/backend/database"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/oauth2"
)

func testApp(t *testing.T) (*gin.Engine, *rsa.PrivateKey) {
	return testAppWithLeagueStore(t, nil)
}

func testAppWithLeagueStore(t *testing.T, leagueStore database.LeagueStore) (*gin.Engine, *rsa.PrivateKey) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	// Exercise the real OAuth exchange and user fetch without contacting Discord.
	discord := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/token":
			if err := r.ParseForm(); err != nil || r.FormValue("code") != "valid-code" {
				http.Error(w, "invalid code", http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(`{"access_token":"discord-token","token_type":"Bearer","expires_in":3600}`))
		case "/me":
			if r.Header.Get("Authorization") != "Bearer discord-token" {
				t.Error("Discord access token was not sent")
			}
			_, _ = w.Write([]byte(`{"id":"12345","username":"testfan","global_name":"Test Fan","avatar":"abc123"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(discord.Close)
	return newRouter(appConfig{
		FrontendURL: "http://localhost:5173", DiscordUserURL: discord.URL + "/me",
		Leagues: leagueStore,
		OAuth: &oauth2.Config{
			ClientID: "test-client", ClientSecret: "test-secret", RedirectURL: "http://localhost:8080/auth/callback", Scopes: []string{"identify"},
			Endpoint: oauth2.Endpoint{AuthURL: discord.URL + "/authorize", TokenURL: discord.URL + "/token"},
		},
	}, key), key
}

type memoryLeagueStore struct {
	leagues       []database.League
	publicLeagues []database.League
	ownerID       string
	joinLeagueID  int64
	joinUserID    string
	joinError     error
}

func (store *memoryLeagueStore) CreateLeague(
	_ context.Context,
	name string,
	maxMembers int32,
	ownerID string,
	isPrivate bool,
) (database.League, error) {
	store.ownerID = ownerID
	league := database.League{
		ID: "42", Name: name, MaxMembers: maxMembers, MemberCount: 1, IsPrivate: isPrivate,
	}
	store.leagues = append([]database.League{league}, store.leagues...)
	return league, nil
}

func (store *memoryLeagueStore) ListLeagues(_ context.Context, userID string) ([]database.League, error) {
	if userID != store.ownerID {
		return []database.League{}, nil
	}
	return store.leagues, nil
}

func (store *memoryLeagueStore) ListPublicLeagues(_ context.Context, _ string) ([]database.League, error) {
	return store.publicLeagues, nil
}

func (store *memoryLeagueStore) JoinPublicLeague(
	_ context.Context,
	leagueID int64,
	userID string,
) (database.League, error) {
	store.joinLeagueID = leagueID
	store.joinUserID = userID
	if store.joinError != nil {
		return database.League{}, store.joinError
	}
	for _, league := range store.publicLeagues {
		if league.ID == strconv.FormatInt(leagueID, 10) {
			return league, nil
		}
	}
	return database.League{}, database.ErrLeagueNotFound
}

func (store *memoryLeagueStore) JoinLeagueByInvite(context.Context, string, string) (database.League, error) {
	return database.League{}, database.ErrLeagueNotFound
}

func TestOAuthRoundTrip(t *testing.T) {
	r, _ := testApp(t)
	login := httptest.NewRecorder()
	r.ServeHTTP(login, httptest.NewRequest(http.MethodGet, "/auth/login", nil))
	if login.Code != http.StatusFound {
		t.Fatalf("login status: %d", login.Code)
	}
	redirect, _ := url.Parse(login.Header().Get("Location"))
	state := redirect.Query().Get("state")
	if len(state) < 32 || redirect.Query().Get("scope") != "identify" {
		t.Fatal("login must include a random state and only the identify scope")
	}
	cookies := login.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Value != state || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteLaxMode || cookies[0].Path != "/auth/callback" {
		t.Fatal("invalid OAuth state cookie")
	}

	callback := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/auth/callback?state="+url.QueryEscape(state)+"&code=valid-code", nil)
	req.AddCookie(cookies[0])
	r.ServeHTTP(callback, req)
	if callback.Code != http.StatusSeeOther || callback.Header().Get("Location") != "http://localhost:5173/" {
		t.Fatalf("callback failed: %d %s", callback.Code, callback.Header().Get("Location"))
	}
	var session *http.Cookie
	for _, cookie := range callback.Result().Cookies() {
		if cookie.Name == sessionCookie {
			session = cookie
		}
	}
	if session == nil || !session.HttpOnly || session.SameSite != http.SameSiteLaxMode || session.Path != "/" || session.MaxAge != int(sessionTTL.Seconds()) {
		t.Fatal("callback must set an HTTP-only session cookie")
	}
	if strings.Contains(callback.Header().Get("Location"), session.Value) || strings.Contains(callback.Body.String(), session.Value) {
		t.Fatal("JWT must not appear in the redirect or response body")
	}
	me := httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/me", nil)
	req.AddCookie(session)
	r.ServeHTTP(me, req)
	var profile map[string]string
	if err := json.Unmarshal(me.Body.Bytes(), &profile); err != nil {
		t.Fatal(err)
	}
	if me.Code != http.StatusOK || profile["userID"] != "12345" || profile["globalName"] != "Test Fan" || profile["avatarUrl"] == "" || profile["expiresAt"] == "" {
		t.Fatalf("unexpected profile: %s", me.Body.String())
	}
	if me.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("profile responses must not be cached")
	}
}

func TestInvalidOAuthStateAndCancellation(t *testing.T) {
	r, _ := testApp(t)
	for _, scenario := range []struct{ query, cookie, reason string }{
		{"?state=abc&code=valid-code", "", "state"},
		{"?state=wrong&code=valid-code", "abc", "state"},
		{"?code=valid-code", "", "state"},
		{"?state=abc&error=access_denied", "abc", "cancelled"},
		{"?state=abc", "abc", "cancelled"},
		{"?state=abc&code=invalid-code", "abc", "unavailable"},
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/auth/callback"+scenario.query, nil)
		if scenario.cookie != "" {
			req.AddCookie(&http.Cookie{Name: "oauth_state", Value: scenario.cookie})
		}
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusSeeOther || !strings.HasSuffix(rec.Header().Get("Location"), "error="+scenario.reason) {
			t.Errorf("unexpected error redirect for %s: %s", scenario.query, rec.Header().Get("Location"))
		}
		for _, cookie := range rec.Result().Cookies() {
			if cookie.Name == sessionCookie && cookie.Value != "" {
				t.Error("invalid OAuth attempt created a session")
			}
		}
	}
}

func TestAuthValidationAndBearerCompatibility(t *testing.T) {
	r, key := testApp(t)
	for _, tc := range []struct {
		name, subject, issuer, method string
		expiry                        time.Time
		want                          int
	}{
		{"valid", "123", "crfantasyleague", "RS256", time.Now().Add(time.Hour), 200},
		{"expired", "123", "crfantasyleague", "RS256", time.Now().Add(-time.Hour), 401},
		{"wrong issuer", "123", "other", "RS256", time.Now().Add(time.Hour), 401},
		{"empty subject", "", "crfantasyleague", "RS256", time.Now().Add(time.Hour), 401},
		{"wrong algorithm", "123", "crfantasyleague", "HS256", time.Now().Add(time.Hour), 401},
		{"missing expiration", "123", "crfantasyleague", "RS256", time.Time{}, 401},
	} {
		t.Run(tc.name, func(t *testing.T) {
			claims := jwt.RegisteredClaims{Subject: tc.subject, Issuer: tc.issuer}
			if !tc.expiry.IsZero() {
				claims.ExpiresAt = jwt.NewNumericDate(tc.expiry)
			}
			var signingKey interface{} = key
			if tc.method == "HS256" {
				signingKey = []byte("not-the-rsa-key")
			}
			raw, err := jwt.NewWithClaims(jwt.GetSigningMethod(tc.method), claims).SignedString(signingKey)
			if err != nil {
				t.Fatal(err)
			}
			for _, bearer := range []bool{true, false} {
				req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
				if bearer {
					req.Header.Set("Authorization", "Bearer "+raw)
				} else {
					req.AddCookie(&http.Cookie{Name: sessionCookie, Value: raw})
				}
				rec := httptest.NewRecorder()
				r.ServeHTTP(rec, req)
				if rec.Code != tc.want {
					t.Errorf("bearer=%v: got %d, want %d", bearer, rec.Code, tc.want)
				}
			}
		})
	}
	for _, auth := range []string{"", "invalid", "Bearer broken"} {
		req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
		req.Header.Set("Authorization", auth)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("unauthenticated request returned %d", rec.Code)
		}
	}
}

func TestLogoutOriginAndCookie(t *testing.T) {
	r, _ := testApp(t)
	for _, origin := range []string{"http://localhost:5173", "https://evil.example", ""} {
		req := httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
		req.Header.Set("Origin", origin)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if origin == "https://evil.example" {
			if rec.Code != http.StatusForbidden {
				t.Error("cross-origin logout was accepted")
			}
			continue
		}
		cookies := rec.Result().Cookies()
		if rec.Code != http.StatusNoContent || len(cookies) != 1 || cookies[0].Name != sessionCookie || cookies[0].MaxAge != -1 {
			t.Error("logout did not clear the session cookie")
		}
	}
}

func TestSecureCookies(t *testing.T) {
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	setCookie(c, sessionCookie, "example", "/", 100, true)
	if cookies := rec.Result().Cookies(); len(cookies) != 1 || !cookies[0].Secure || !cookies[0].HttpOnly {
		t.Fatal("HTTPS session cookie must be Secure and HttpOnly")
	}
}

func TestLeagueCreationAddsCreatorAndListsMembership(t *testing.T) {
	store := &memoryLeagueStore{}
	router, key := testAppWithLeagueStore(t, store)
	raw, err := jwt.NewWithClaims(jwt.SigningMethodRS256, sessionClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   "12345",
			Issuer:    "crfantasyleague",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}).SignedString(key)
	if err != nil {
		t.Fatal(err)
	}

	invalid := httptest.NewRequest(http.MethodPost, "/api/leagues", strings.NewReader(
		`{"name":"Crown Club","maxMembers":0}`,
	))
	invalid.AddCookie(&http.Cookie{Name: sessionCookie, Value: raw})
	invalid.Header.Set("Origin", "http://localhost:5173")
	invalidResponse := httptest.NewRecorder()
	router.ServeHTTP(invalidResponse, invalid)
	if invalidResponse.Code != http.StatusBadRequest {
		t.Fatalf("invalid member limit returned %d", invalidResponse.Code)
	}

	create := httptest.NewRequest(http.MethodPost, "/api/leagues", strings.NewReader(
		`{"name":" Crown Club ","maxMembers":6}`,
	))
	create.AddCookie(&http.Cookie{Name: sessionCookie, Value: raw})
	create.Header.Set("Origin", "http://localhost:5173")
	createResponse := httptest.NewRecorder()
	router.ServeHTTP(createResponse, create)
	var created database.League
	if err := json.Unmarshal(createResponse.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if createResponse.Code != http.StatusCreated ||
		created.ID != "42" ||
		created.Name != "Crown Club" ||
		created.MaxMembers != 6 ||
		created.MemberCount != 1 ||
		store.ownerID != "12345" {
		t.Fatalf("unexpected create result: %d %s owner=%q", createResponse.Code, createResponse.Body.String(), store.ownerID)
	}

	list := httptest.NewRequest(http.MethodGet, "/api/leagues", nil)
	list.AddCookie(&http.Cookie{Name: sessionCookie, Value: raw})
	listResponse := httptest.NewRecorder()
	router.ServeHTTP(listResponse, list)
	var leagues []database.League
	if err := json.Unmarshal(listResponse.Body.Bytes(), &leagues); err != nil {
		t.Fatal(err)
	}
	if listResponse.Code != http.StatusOK || len(leagues) != 1 || leagues[0].ID != created.ID {
		t.Fatalf("unexpected league list: %d %s", listResponse.Code, listResponse.Body.String())
	}
}

func TestPublicLeagueDiscoveryAndJoinRoutes(t *testing.T) {
	store := &memoryLeagueStore{
		publicLeagues: []database.League{{
			ID: "43", Name: "Open Arena", MaxMembers: 4, MemberCount: 2,
		}},
	}
	router, key := testAppWithLeagueStore(t, store)
	raw, err := jwt.NewWithClaims(jwt.SigningMethodRS256, sessionClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   "12345",
			Issuer:    "crfantasyleague",
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}).SignedString(key)
	if err != nil {
		t.Fatal(err)
	}

	discover := httptest.NewRequest(http.MethodGet, "/api/leagues/public", nil)
	discover.AddCookie(&http.Cookie{Name: sessionCookie, Value: raw})
	discoverResponse := httptest.NewRecorder()
	router.ServeHTTP(discoverResponse, discover)
	var publicLeagues []database.League
	if err := json.Unmarshal(discoverResponse.Body.Bytes(), &publicLeagues); err != nil {
		t.Fatal(err)
	}
	if discoverResponse.Code != http.StatusOK ||
		len(publicLeagues) != 1 ||
		publicLeagues[0].ID != "43" ||
		publicLeagues[0].MemberCount != 2 {
		t.Fatalf("unexpected public leagues: %d %s", discoverResponse.Code, discoverResponse.Body.String())
	}

	join := httptest.NewRequest(http.MethodPost, "/api/leagues/43/join", nil)
	join.AddCookie(&http.Cookie{Name: sessionCookie, Value: raw})
	join.Header.Set("Origin", "http://localhost:5173")
	joinResponse := httptest.NewRecorder()
	router.ServeHTTP(joinResponse, join)
	var joined database.League
	if err := json.Unmarshal(joinResponse.Body.Bytes(), &joined); err != nil {
		t.Fatal(err)
	}
	if joinResponse.Code != http.StatusOK ||
		joined.ID != "43" ||
		store.joinLeagueID != 43 ||
		store.joinUserID != "12345" {
		t.Fatalf("unexpected join result: %d %s", joinResponse.Code, joinResponse.Body.String())
	}

	for _, scenario := range []struct {
		name string
		err  error
		want int
	}{
		{"private league", database.ErrPrivateLeague, http.StatusNotFound},
		{"already joined", database.ErrAlreadyMember, http.StatusConflict},
		{"full league", database.ErrLeagueFull, http.StatusConflict},
		{"missing league", database.ErrLeagueNotFound, http.StatusNotFound},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			store.joinError = scenario.err
			request := httptest.NewRequest(http.MethodPost, "/api/leagues/43/join", nil)
			request.AddCookie(&http.Cookie{Name: sessionCookie, Value: raw})
			request.Header.Set("Origin", "http://localhost:5173")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != scenario.want {
				t.Fatalf("join status = %d, want %d: %s", response.Code, scenario.want, response.Body.String())
			}
		})
	}
}
