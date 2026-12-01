package database

import (
	"context"
	"fmt"
	"math"
	"os"
	"testing"
	"time"

	"github.com/joho/godotenv"
)

func pbi12TestRules() ScoringRules {
	return ScoringRules{
		WinPoints:            10,
		LossPoints:           0,
		DrawPoints:           3,
		TowerDestroyedPoints: 2,
		TowerLostPoints:      -1,
	}
}

func TestCalculateFantasyPoints(t *testing.T) {
	rules := pbi12TestRules()

	tests := []struct {
		name      string
		result    string
		destroyed int
		lost      int
		expected  float64
	}{
		{"match win", "win", 3, 1, 15},
		{"match loss", "loss", 1, 3, -1},
		{"match draw", "draw", 2, 2, 5},
		{"perfect win", "win", 3, 0, 16},
		{"zero towers", "draw", 0, 0, 3},
		{"zero points", "loss", 0, 0, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stats := PlayerMatchStats{
				Result:          tt.result,
				TowersDestroyed: tt.destroyed,
				TowersLost:      tt.lost,
			}

			points, err := CalculateFantasyPoints(stats, rules)

			if err != nil {
				t.Fatal(err)
			}

			if points != tt.expected {
				t.Fatalf(
					"expected %.2f points, got %.2f",
					tt.expected, points,
				)
			}

			t.Logf("Fantasy points correctly calculated: %.2f", points)
		})
	}
}

func TestFantasyPointRounding(t *testing.T) {
	rules := ScoringRules{
		WinPoints:            10.125,
		LossPoints:           -0.125,
		DrawPoints:           3.25,
		TowerDestroyedPoints: 1.5,
		TowerLostPoints:      -0.75,
	}

	tests := []struct {
		name     string
		stats    PlayerMatchStats
		expected float64
	}{
		{
			name: "fractional points",
			stats: PlayerMatchStats{
				Result:          "draw",
				TowersDestroyed: 2,
				TowersLost:      1,
			},
			expected: 5.50,
		},
		{
			name: "positive rounding",
			stats: PlayerMatchStats{
				Result: "win",
			},
			expected: 10.13,
		},
		{
			name: "negative rounding",
			stats: PlayerMatchStats{
				Result: "loss",
			},
			expected: -0.13,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			points, err := CalculateFantasyPoints(tt.stats, rules)

			if err != nil {
				t.Fatal(err)
			}

			if math.Abs(points-tt.expected) > 0.000001 {
				t.Fatalf(
					"expected %.2f points, got %.2f",
					tt.expected, points,
				)
			}

			t.Log("Fractional fantasy points correctly calculated!")
		})
	}
}

func TestCalculateFantasyPointsRejectsInvalidInput(t *testing.T) {
	rules := pbi12TestRules()

	tests := []struct {
		name  string
		stats PlayerMatchStats
	}{
		{
			name: "invalid match result",
			stats: PlayerMatchStats{
				Result: "invalid",
			},
		},
		{
			name: "blank match result",
			stats: PlayerMatchStats{
				Result: "",
			},
		},
		{
			name: "negative towers destroyed",
			stats: PlayerMatchStats{
				Result:          "win",
				TowersDestroyed: -1,
			},
		},
		{
			name: "negative towers lost",
			stats: PlayerMatchStats{
				Result:     "loss",
				TowersLost: -1,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := CalculateFantasyPoints(tt.stats, rules)

			if err == nil {
				t.Fatal("expected invalid statistics to be rejected")
			}
		})
	}
}

func TestFantasyPointsRejectNonFiniteValues(t *testing.T) {
	tests := []struct {
		name  string
		value float64
	}{
		{"NaN points", math.NaN()},
		{"positive infinity", math.Inf(1)},
		{"negative infinity", math.Inf(-1)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rules := pbi12TestRules()
			rules.WinPoints = tt.value

			stats := PlayerMatchStats{
				Result: "win",
			}

			_, err := CalculateFantasyPoints(stats, rules)

			if err == nil {
				t.Fatal("expected invalid fantasy points to be rejected")
			}
		})
	}
}

func TestFantasyScoreQueriesRejectInvalidIDs(t *testing.T) {
	ctx := context.Background()
	rules := pbi12TestRules()

	for _, invalidID := range []int64{0, -1} {
		t.Run(fmt.Sprintf("invalid ID %d", invalidID), func(t *testing.T) {

			_, err := CalculateAndSavePlayerScore(
				ctx, nil, invalidID, 1, rules,
			)

			if err == nil {
				t.Fatal("expected invalid match ID to be rejected")
			}

			_, err = CalculateAndSavePlayerScore(
				ctx, nil, 1, invalidID, rules,
			)

			if err == nil {
				t.Fatal("expected invalid player ID to be rejected")
			}

			_, err = GetPlayerFantasyScores(
				ctx, nil, invalidID,
			)

			if err == nil {
				t.Fatal("expected invalid player ID to be rejected")
			}

			_, err = GetPlayerTotalFantasyPoints(
				ctx, nil, invalidID,
			)

			if err == nil {
				t.Fatal("expected invalid player ID to be rejected")
			}
		})
	}
}

func TestPlayerFantasyScoreStorage(t *testing.T) {
	_ = godotenv.Load("../.env")

	databaseURL := os.Getenv("DATABASE_URL")

	if databaseURL == "" {
		t.Fatal("DATABASE_URL is not set")
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		30*time.Second,
	)
	defer cancel()

	db, err := Connect(ctx, databaseURL)

	if err != nil {
		t.Fatal(err)
	}

	defer db.Close()

	testID := fmt.Sprintf(
		"pbi12-test-%d",
		time.Now().UnixNano(),
	)

	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(
			context.Background(),
			5*time.Second,
		)

		defer cleanupCancel()

		_, err := db.Exec(cleanupCtx, `
			DELETE FROM matches
			WHERE external_id IN ($1, $2)
		`,
			testID+"-match-1",
			testID+"-match-2",
		)

		if err != nil {
			t.Errorf("match cleanup failed: %v", err)
		}

		_, err = db.Exec(cleanupCtx, `
			DELETE FROM players
			WHERE external_id IN ($1, $2)
		`,
			testID+"-player-1",
			testID+"-player-2",
		)

		if err != nil {
			t.Errorf("player cleanup failed: %v", err)
		}
	}()

	rules := pbi12TestRules()
	rules.DrawPoints = 3.125

	playerIDs := make([]int64, 2)

	for i := range playerIDs {
		externalID := fmt.Sprintf(
			"%s-player-%d", testID, i+1,
		)

		err = SavePlayer(ctx, db, Player{
			ExternalID: externalID,
			Name:       fmt.Sprintf("Test Fantasy Player %d", i+1),
		})

		if err != nil {
			t.Fatal(err)
		}

		err = db.QueryRow(ctx, `
			SELECT id
			FROM players
			WHERE external_id = $1
		`, externalID).Scan(&playerIDs[i])

		if err != nil {
			t.Fatal(err)
		}
	}

	playerID := playerIDs[0]
	otherPlayerID := playerIDs[1]

	checkPoints := func(actual, expected float64) {
		t.Helper()

		if math.IsNaN(actual) ||
			math.IsInf(actual, 0) ||
			math.Abs(actual-expected) > 0.000001 {

			t.Fatalf(
				"expected %.2f points, got %.2f",
				expected, actual,
			)
		}
	}

	checkStoredScore := func(matchID, playerID int64, expected float64) {
		t.Helper()

		var storedPoints float64

		err := db.QueryRow(ctx, `
			SELECT fantasy_points
			FROM player_fantasy_scores
			WHERE match_id = $1 AND player_id = $2
		`, matchID, playerID).Scan(&storedPoints)

		if err != nil {
			t.Fatal(err)
		}

		checkPoints(storedPoints, expected)
	}

	checkScoreCount := func(matchID, playerID int64, expected int) {
		t.Helper()

		var count int

		err := db.QueryRow(ctx, `
			SELECT COUNT(*)
			FROM player_fantasy_scores
			WHERE match_id = $1 AND player_id = $2
		`, matchID, playerID).Scan(&count)

		if err != nil {
			t.Fatal(err)
		}

		if count != expected {
			t.Fatalf(
				"expected %d score records, got %d",
				expected, count,
			)
		}
	}

	total, err := GetPlayerTotalFantasyPoints(
		ctx, db, playerID,
	)

	if err != nil {
		t.Fatal(err)
	}

	checkPoints(total, 0)

	t.Log("Player without fantasy scores correctly returns zero!")

	scores, err := GetPlayerFantasyScores(
		ctx, db, playerID,
	)

	if err != nil {
		t.Fatal(err)
	}

	if len(scores) != 0 {
		t.Fatal("expected an empty fantasy score history")
	}

	t.Log("Empty fantasy score history successfully retrieved!")

	matchID, err := SaveMatch(ctx, db, Match{
		ExternalID:     testID + "-match-1",
		TournamentName: "Test Tournament",
		Status:         "completed",
	})

	if err != nil {
		t.Fatal(err)
	}

	_, err = CalculateAndSavePlayerScore(
		ctx, db, matchID, playerID, rules,
	)

	if err == nil {
		t.Fatal("expected missing match statistics to be rejected")
	}

	checkScoreCount(matchID, playerID, 0)

	t.Log("Missing match statistics correctly rejected!")

	stats := PlayerMatchStats{
		MatchID:         matchID,
		PlayerID:        playerID,
		Result:          "win",
		TowersDestroyed: 3,
		TowersLost:      1,
	}

	_, err = SavePlayerMatchStats(ctx, db, stats)

	if err != nil {
		t.Fatal(err)
	}

	points, err := CalculateAndSavePlayerScore(
		ctx, db, matchID, playerID, rules,
	)

	if err != nil {
		t.Fatal(err)
	}

	checkPoints(points, 15)
	checkStoredScore(matchID, playerID, 15)
	checkScoreCount(matchID, playerID, 1)

	t.Log("Fantasy points successfully calculated and saved!")

	stats.TowersLost = 0

	_, err = SavePlayerMatchStats(ctx, db, stats)

	if err != nil {
		t.Fatal(err)
	}

	points, err = CalculateAndSavePlayerScore(
		ctx, db, matchID, playerID, rules,
	)

	if err != nil {
		t.Fatal(err)
	}

	checkPoints(points, 16)
	checkStoredScore(matchID, playerID, 16)

	t.Log("Fantasy points successfully recalculated!")

	checkScoreCount(matchID, playerID, 1)

	t.Log("Duplicate fantasy scores correctly prevented!")

	invalidRules := rules
	invalidRules.WinPoints = 100000000

	_, err = CalculateAndSavePlayerScore(
		ctx, db, matchID, playerID, invalidRules,
	)

	if err == nil {
		t.Fatal("expected out-of-range fantasy points to be rejected")
	}

	checkStoredScore(matchID, playerID, 16)
	checkScoreCount(matchID, playerID, 1)

	t.Log("Out-of-range score rejected and existing score preserved!")

	secondMatchID, err := SaveMatch(ctx, db, Match{
		ExternalID:     testID + "-match-2",
		TournamentName: "Test Tournament",
		Status:         "scheduled",
	})

	if err != nil {
		t.Fatal(err)
	}

	secondStats := PlayerMatchStats{
		MatchID:         secondMatchID,
		PlayerID:        playerID,
		Result:          "draw",
		TowersDestroyed: 2,
		TowersLost:      2,
	}

	_, err = SavePlayerMatchStats(ctx, db, secondStats)

	if err != nil {
		t.Fatal(err)
	}

	_, err = CalculateAndSavePlayerScore(
		ctx, db, secondMatchID, playerID, rules,
	)

	if err == nil {
		t.Fatal("expected scheduled match to be rejected")
	}

	checkScoreCount(secondMatchID, playerID, 0)

	t.Log("Scheduled match scoring correctly prevented!")

	_, err = SaveMatch(ctx, db, Match{
		ExternalID:     testID + "-match-2",
		TournamentName: "Test Tournament",
		Status:         "ongoing",
	})

	if err != nil {
		t.Fatal(err)
	}

	_, err = CalculateAndSavePlayerScore(
		ctx, db, secondMatchID, playerID, rules,
	)

	if err == nil {
		t.Fatal("expected ongoing match to be rejected")
	}

	checkScoreCount(secondMatchID, playerID, 0)

	t.Log("Ongoing match scoring correctly prevented!")

	_, err = SaveMatch(ctx, db, Match{
		ExternalID:     testID + "-match-2",
		TournamentName: "Test Tournament",
		Status:         "completed",
	})

	if err != nil {
		t.Fatal(err)
	}

	points, err = CalculateAndSavePlayerScore(
		ctx, db, secondMatchID, playerID, rules,
	)

	if err != nil {
		t.Fatal(err)
	}

	checkPoints(points, 5.13)
	checkStoredScore(secondMatchID, playerID, 5.13)
	checkScoreCount(secondMatchID, playerID, 1)

	t.Log("Fractional fantasy points successfully stored!")

	otherStats := PlayerMatchStats{
		MatchID:         matchID,
		PlayerID:        otherPlayerID,
		Result:          "loss",
		TowersDestroyed: 0,
		TowersLost:      3,
	}

	_, err = SavePlayerMatchStats(ctx, db, otherStats)

	if err != nil {
		t.Fatal(err)
	}

	points, err = CalculateAndSavePlayerScore(
		ctx, db, matchID, otherPlayerID, rules,
	)

	if err != nil {
		t.Fatal(err)
	}

	checkPoints(points, -3)
	checkStoredScore(matchID, otherPlayerID, -3)
	checkScoreCount(matchID, otherPlayerID, 1)

	t.Log("Negative fantasy points successfully stored!")

	scores, err = GetPlayerFantasyScores(
		ctx, db, playerID,
	)

	if err != nil {
		t.Fatal(err)
	}

	if len(scores) != 2 {
		t.Fatalf(
			"expected two fantasy scores, got %d",
			len(scores),
		)
	}

	expectedScores := map[int64]float64{
		matchID:       16,
		secondMatchID: 5.13,
	}

	for _, score := range scores {
		expected, exists := expectedScores[score.MatchID]

		if !exists {
			t.Fatalf("unexpected match ID: %d", score.MatchID)
		}

		if score.PlayerID != playerID {
			t.Fatal("retrieved score belonging to another player")
		}

		checkPoints(score.FantasyPoints, expected)

		delete(expectedScores, score.MatchID)
	}

	if len(expectedScores) != 0 {
		t.Fatal("expected fantasy scores were not returned")
	}

	t.Log("Individual fantasy scores successfully retrieved!")

	total, err = GetPlayerTotalFantasyPoints(
		ctx, db, playerID,
	)

	if err != nil {
		t.Fatal(err)
	}

	checkPoints(total, 21.13)

	t.Log("Accumulated fantasy points correctly calculated!")

	otherTotal, err := GetPlayerTotalFantasyPoints(
		ctx, db, otherPlayerID,
	)

	if err != nil {
		t.Fatal(err)
	}

	checkPoints(otherTotal, -3)

	otherScores, err := GetPlayerFantasyScores(
		ctx, db, otherPlayerID,
	)

	if err != nil {
		t.Fatal(err)
	}

	if len(otherScores) != 1 {
		t.Fatal("expected one fantasy score for the second player")
	}

	if otherScores[0].PlayerID != otherPlayerID {
		t.Fatal("retrieved incorrect player score")
	}

	checkPoints(otherScores[0].FantasyPoints, -3)

	t.Log("Individual player fantasy scores correctly isolated!")
}
