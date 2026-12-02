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
)

func TestPublicPlayerCatalog(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set TEST_DATABASE_URL to test the catalog against PostgreSQL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db, err := database.Connect(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	id := "catalog_" + rand.Text()
	name := "Test Catalog Player " + id
	// Leave the optional columns NULL to exercise the public response mapping.
	if _, err := db.Exec(ctx, `INSERT INTO players (external_id, name) VALUES ($1, $2), (NULL, $2)`, id, name); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := db.Exec(cleanup, `DELETE FROM players WHERE name = $1`, name); err != nil {
			t.Errorf("clean up catalog fixtures: %v", err)
		}
	}()

	gin.SetMode(gin.TestMode)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	app := newRouter(appConfig{DB: db}, key)
	res := httptest.NewRecorder()
	app.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/api/players", nil))
	if res.Code != http.StatusOK || !strings.HasPrefix(res.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("unexpected catalog response: %d %s", res.Code, res.Body.String())
	}

	var players []struct {
		ID    string  `json:"id"`
		Name  string  `json:"name"`
		Image *string `json:"image"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &players); err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, player := range players {
		if player.Name != name {
			continue
		}
		count++
		if player.ID != id || player.Image == nil || *player.Image != "" {
			t.Errorf("unexpected catalog player: %+v", player)
		}
	}
	if count != 1 {
		t.Fatalf("found %d test players; want only the row with a catalog ID", count)
	}
}
