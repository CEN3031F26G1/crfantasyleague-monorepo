package main

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"crfantasyleague/backend/database"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

func TestLeagueRosterRoundTrip(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set TEST_DATABASE_URL to test roster routes against PostgreSQL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := database.Connect(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	prefix := "roster_api_" + rand.Text()
	owner, other, outsider := prefix+"_owner", prefix+"_other", prefix+"_outsider"
	pedro, mugi := prefix+"_pedro", prefix+"_mugi"
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		for _, statement := range []struct {
			sql  string
			args []any
		}{
			{`DELETE FROM leagues WHERE owner_id = $1`, []any{owner}},
			{`DELETE FROM players WHERE external_id IN ($1, $2)`, []any{pedro, mugi}},
			{`DELETE FROM users WHERE discord_id IN ($1, $2, $3)`, []any{owner, other, outsider}},
		} {
			if _, err := db.Exec(cleanup, statement.sql, statement.args...); err != nil {
				t.Errorf("clean up roster fixtures: %v", err)
			}
		}
	}()
	for _, user := range []string{owner, other, outsider} {
		if err := database.SaveDiscordUser(ctx, db, user, user, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	for _, player := range []string{pedro, mugi} {
		if err := database.SavePlayer(ctx, db, database.Player{ExternalID: player, Name: player}); err != nil {
			t.Fatal(err)
		}
	}
	league, err := database.NewLeagueStore(db).CreateLeague(ctx, prefix, 3, owner, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO league_members (league_id, user_id) VALUES ($1::text::bigint, $2)`, league.ID, other); err != nil {
		t.Fatal(err)
	}

	gin.SetMode(gin.TestMode)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	app := newRouter(appConfig{Rosters: database.NewLeagueRosterStore(db), FrontendURL: "http://localhost:5173"}, key)
	path := "/api/leagues/" + league.ID + "/roster"
	request := func(method, user, origin, body string, status int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if user != "" {
			claims := sessionClaims{RegisteredClaims: jwt.RegisteredClaims{
				Subject: user, Issuer: "crfantasyleague", ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			}}
			token, err := jwt.NewWithClaims(jwt.SigningMethodRS256, claims).SignedString(key)
			if err != nil {
				t.Fatal(err)
			}
			req.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
		}
		req.Header.Set("Content-Type", "application/json")
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		res := httptest.NewRecorder()
		app.ServeHTTP(res, req)
		if res.Code != status {
			t.Fatalf("%s: got %d, want %d: %s", method, res.Code, status, res.Body.String())
		}
		return res
	}
	payload := func(ids ...string) string {
		body, _ := json.Marshal(map[string][]string{"playerIds": ids})
		return string(body)
	}
	checkRoster := func(user string, want ...string) {
		t.Helper()
		res := request(http.MethodGet, user, "", "", http.StatusOK)
		var body struct {
			PlayerIDs []string `json:"playerIds"`
		}
		if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil || body.PlayerIDs == nil || !slices.Equal(body.PlayerIDs, want) {
			t.Fatalf("got roster %s, want %v (decode: %v)", res.Body.String(), want, err)
		}
	}

	request(http.MethodGet, "", "", "", http.StatusUnauthorized)
	request(http.MethodGet, outsider, "", "", http.StatusNotFound)
	request(http.MethodPut, outsider, "", payload(pedro), http.StatusNotFound)
	request(http.MethodPut, owner, "https://other.example", payload(pedro), http.StatusForbidden)
	checkRoster(owner)

	request(http.MethodPut, owner, "", payload(pedro), http.StatusNoContent)
	checkRoster(owner, pedro)
	checkRoster(other)
	request(http.MethodPut, other, "", payload(mugi), http.StatusNoContent)

	for _, invalid := range []string{
		`{"playerIds":[]}`, `{"playerIds":"pedro"}`, payload(pedro, pedro),
		payload("a", "b", "c", "d", "e"), payload(prefix + "_missing"),
	} {
		request(http.MethodPut, owner, "", invalid, http.StatusBadRequest)
	}
	checkRoster(owner, pedro)
	request(http.MethodPut, owner, "", payload(mugi), http.StatusNoContent)
	checkRoster(owner, mugi)
	request(http.MethodPut, other, "", payload(pedro), http.StatusNoContent)
	checkRoster(other, pedro)
	checkRoster(owner, mugi)
}
