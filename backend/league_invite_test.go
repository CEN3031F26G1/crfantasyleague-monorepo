package main

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"crfantasyleague/backend/database"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

func TestPrivateLeagueInviteRoundTrip(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set TEST_DATABASE_URL to test private leagues against PostgreSQL")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	db, err := database.Connect(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	prefix := "league_invite_" + rand.Text()
	owner, first, second := prefix+"_owner", prefix+"_first", prefix+"_second"
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := db.Exec(cleanup, `DELETE FROM leagues WHERE owner_id = $1`, owner); err != nil {
			t.Errorf("clean up private league: %v", err)
		}
		if _, err := db.Exec(cleanup, `DELETE FROM users WHERE discord_id IN ($1, $2, $3)`, owner, first, second); err != nil {
			t.Errorf("clean up test users: %v", err)
		}
	}()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tokens := make(map[string]string)
	for _, user := range []string{owner, first, second} {
		if err := database.SaveDiscordUser(ctx, db, user, user, "", ""); err != nil {
			t.Fatal(err)
		}
		claims := sessionClaims{RegisteredClaims: jwt.RegisteredClaims{
			Subject: user, Issuer: "crfantasyleague", ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		}}
		tokens[user], err = jwt.NewWithClaims(jwt.SigningMethodRS256, claims).SignedString(key)
		if err != nil {
			t.Fatal(err)
		}
	}

	const frontend = "http://localhost:5173"
	const joinPath = "/api/leagues/join-by-invite"
	gin.SetMode(gin.TestMode)
	app := newRouter(appConfig{FrontendURL: frontend, Leagues: database.NewLeagueStore(db)}, key)
	request := func(method, path, user, origin, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "application/json")
		if token := tokens[user]; token != "" {
			req.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
		}
		res := httptest.NewRecorder()
		app.ServeHTTP(res, req)
		return res
	}
	checkStatus := func(res *httptest.ResponseRecorder, want int) {
		t.Helper()
		if res.Code != want {
			t.Fatalf("got HTTP %d, want %d: %s", res.Code, want, res.Body.String())
		}
	}
	readLeague := func(res *httptest.ResponseRecorder) (league database.League) {
		t.Helper()
		if err := json.Unmarshal(res.Body.Bytes(), &league); err != nil {
			t.Fatal(err)
		}
		return league
	}
	list := func(path, user string) []database.League {
		t.Helper()
		res := request(http.MethodGet, path, user, frontend, "")
		checkStatus(res, http.StatusOK)
		var leagues []database.League
		if err := json.Unmarshal(res.Body.Bytes(), &leagues); err != nil {
			t.Fatal(err)
		}
		return leagues
	}

	res := request(http.MethodPost, "/api/leagues", owner, frontend, `{"name":"Private test league","maxMembers":2,"isPrivate":true}`)
	checkStatus(res, http.StatusCreated)
	created := readLeague(res)
	if !created.IsPrivate || created.InviteCode == "" || created.MemberCount != 1 {
		t.Fatalf("private league was not created correctly: %+v", created)
	}
	if leagues := list("/api/leagues", owner); len(leagues) != 1 || leagues[0].InviteCode != created.InviteCode {
		t.Fatal("owner did not get the invite code on reload")
	}
	for _, league := range list("/api/leagues/public", first) {
		if league.ID == created.ID {
			t.Fatal("private league appeared in public discovery")
		}
	}

	payload := `{"inviteCode":"  ` + created.InviteCode + `  "}`
	checkStatus(request(http.MethodPost, joinPath, "", frontend, payload), http.StatusUnauthorized)
	checkStatus(request(http.MethodPost, joinPath, first, "https://other.example", payload), http.StatusForbidden)
	checkStatus(request(http.MethodPost, joinPath, first, frontend, `{"inviteCode":"  "}`), http.StatusBadRequest)
	checkStatus(request(http.MethodPost, joinPath, first, frontend, `{"inviteCode":"unknown"}`), http.StatusNotFound)
	checkStatus(request(http.MethodPost, "/api/leagues/"+created.ID+"/join", first, frontend, ""), http.StatusNotFound)

	type attempt struct {
		user string
		res  *httptest.ResponseRecorder
	}
	results := make(chan attempt, 2)
	start := make(chan struct{})
	for _, user := range []string{first, second} {
		go func() {
			<-start
			results <- attempt{user, request(http.MethodPost, joinPath, user, frontend, payload)}
		}()
	}
	close(start)
	a, b := <-results, <-results
	if a.res.Code != http.StatusOK {
		a, b = b, a
	}
	checkStatus(a.res, http.StatusOK)
	checkStatus(b.res, http.StatusConflict)
	if !strings.Contains(b.res.Body.String(), "This league is full") {
		t.Fatal("second player should be told the league is full")
	}
	joined := readLeague(a.res)
	if joined.ID != created.ID || !joined.IsPrivate || joined.MemberCount != 2 || joined.InviteCode != "" {
		t.Fatalf("unexpected private join response: %+v", joined)
	}
	if leagues := list("/api/leagues", a.user); len(leagues) != 1 || leagues[0] != joined {
		t.Fatal("member did not get the league on reload, or received the invite code")
	}
	if leagues := list("/api/leagues", b.user); len(leagues) != 0 {
		t.Fatal("player who was refused still got a membership")
	}
	res = request(http.MethodPost, joinPath, a.user, frontend, payload)
	checkStatus(res, http.StatusConflict)
	if !strings.Contains(res.Body.String(), "already joined") {
		t.Fatal("member should be told they already joined")
	}
}
