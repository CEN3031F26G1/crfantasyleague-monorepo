package data

import (
	"encoding/json"
	"testing"
)

func TestWorldFinalsSeedCoverage(t *testing.T) {
	var catalog []catalogPlayer
	if err := json.Unmarshal(catalogJSON, &catalog); err != nil {
		t.Fatal(err)
	}
	var results tournamentResults
	if err := json.Unmarshal(resultsJSON, &results); err != nil {
		t.Fatal(err)
	}
	if len(results.Matches) != 31 {
		t.Fatalf("got %d series, want 31 including the bracket reset", len(results.Matches))
	}

	knownIDs := make(map[string]bool, len(catalog))
	for _, player := range catalog {
		knownIDs[player.ID] = true
	}
	losses := make(map[string]int, len(catalog))
	games := 0
	for _, match := range results.Matches {
		if len(match.Players) != 2 {
			t.Fatalf("series %s does not have two players", match.ID)
		}
		a, b := match.Players[0], match.Players[1]
		if !knownIDs[a.ID] || !knownIDs[b.ID] || a.ID == b.ID || a.GamesWon == nil || b.GamesWon == nil || *a.GamesWon == *b.GamesWon {
			t.Fatalf("series %s has invalid players or score", match.ID)
		}
		games += *a.GamesWon + *b.GamesWon
		if *a.GamesWon < *b.GamesWon {
			losses[a.ID]++
		} else {
			losses[b.ID]++
		}
	}
	if len(losses) != 16 || games != 87 {
		t.Fatalf("got %d finalists and %d games, want 16 finalists and 87 games", len(losses), games)
	}
	for id, count := range losses {
		want := 2
		if id == "mohamed-light" {
			want = 1
		}
		if count != want {
			t.Errorf("%s has %d series losses, want %d", id, count, want)
		}
	}
}
