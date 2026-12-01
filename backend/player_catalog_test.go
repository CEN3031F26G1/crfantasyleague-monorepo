package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPublicPlayerCatalog(t *testing.T) {
	app, _ := testApp(t) // No database or session required.
	res := httptest.NewRecorder()
	app.ServeHTTP(res, httptest.NewRequest(http.MethodGet, "/api/player-catalog", nil))
	if res.Code != http.StatusOK || !strings.HasPrefix(res.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("unexpected catalog response: %d %v", res.Code, res.Header())
	}

	var players []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &players); err != nil || len(players) == 0 {
		t.Fatalf("invalid catalog: %v", err)
	}
	ids := make(map[string]bool)
	for _, player := range players {
		if player.ID == "" || player.Name == "" || ids[player.ID] {
			t.Fatalf("missing or duplicate catalog player: %+v", player)
		}
		ids[player.ID] = true
	}
}
