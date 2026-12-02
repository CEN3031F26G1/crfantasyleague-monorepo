package database

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/joho/godotenv"
)

func TestCaptureMatchRostersInvalidIDs(t *testing.T) {
	ctx := context.Background()

	for _, id := range []int64{0, -1} {
		err := CaptureMatchRosters(ctx, nil, id)

		if err == nil {
			t.Fatal("expected invalid match ID error")
		}
	}

	t.Log("Invalid snapshot match IDs correctly rejected!")
}

func TestHistoricalRosterProtection(t *testing.T) {
	_ = godotenv.Load("../.env")

	databaseURL := os.Getenv("DATABASE_URL")

	if databaseURL == "" {
		t.Fatal("DATABASE_URL is not set")
	}

	ctx, cancel := context.WithTimeout(
		context.Background(), 60*time.Second,
	)
	defer cancel()

	db, err := Connect(ctx, databaseURL)

	if err != nil {
		t.Fatal(err)
	}

	defer db.Close()

	requireNoError := func(err error) {
		t.Helper()

		if err != nil {
			t.Fatal(err)
		}
	}

	requireError := func(err error, expected string) {
		t.Helper()

		if err == nil {
			t.Fatalf("expected error: %s", expected)
		}

		if err.Error() != expected {
			t.Fatalf(
				"expected error %q, got %q",
				expected,
				err.Error(),
			)
		}
	}

	checkPoints := func(
		actual float64,
		expected float64,
		message string,
	) {
		t.Helper()

		if actual != expected {
			t.Fatalf(
				"%s: expected %.2f, got %.2f",
				message,
				expected,
				actual,
			)
		}
	}

	testID := fmt.Sprintf(
		"pbi13-roster-test-%d",
		time.Now().UnixNano(),
	)

	userIDs := []string{
		testID + "-user-1",
		testID + "-user-2",
	}

	playerExternalIDs := []string{
		testID + "-player-1",
		testID + "-player-2",
		testID + "-player-3",
	}

	matchExternalIDs := []string{
		testID + "-match-1",
		testID + "-match-2",
		testID + "-match-3",
	}

	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(
			context.Background(), 10*time.Second,
		)
		defer cleanupCancel()

		_, err := db.Exec(cleanupCtx, `
			DELETE FROM matches
			WHERE external_id = ANY($1::text[])
		`, matchExternalIDs)

		if err != nil {
			t.Errorf("match cleanup failed: %v", err)
		}

		_, err = db.Exec(cleanupCtx, `
			DELETE FROM leagues
			WHERE owner_id = ANY($1::text[])
		`, userIDs)

		if err != nil {
			t.Errorf("league cleanup failed: %v", err)
		}

		_, err = db.Exec(cleanupCtx, `
			DELETE FROM players
			WHERE external_id = ANY($1::text[])
		`, playerExternalIDs)

		if err != nil {
			t.Errorf("player cleanup failed: %v", err)
		}

		_, err = db.Exec(cleanupCtx, `
			DELETE FROM users
			WHERE discord_id = ANY($1::text[])
		`, userIDs)

		if err != nil {
			t.Errorf("user cleanup failed: %v", err)
		}
	}()

	for _, userID := range userIDs {
		err := SaveDiscordUser(
			ctx,
			db,
			userID,
			userID,
			"Historical Roster Test User",
			"",
		)

		requireNoError(err)
	}

	var leagueID int64

	err = db.QueryRow(ctx, `
		INSERT INTO leagues (
			name,
			owner_id,
			max_members
		)
		VALUES ($1, $2, $3)
		RETURNING id
	`, testID+"-league", userIDs[0], 10).Scan(&leagueID)

	requireNoError(err)

	for _, userID := range userIDs {
		_, err := db.Exec(ctx, `
			INSERT INTO league_members (
				league_id,
				user_id
			)
			VALUES ($1, $2)
		`, leagueID, userID)

		requireNoError(err)
	}

	playerIDs := make([]int64, 3)

	for i, externalID := range playerExternalIDs {
		err := db.QueryRow(ctx, `
			INSERT INTO players (
				external_id,
				name,
				image_url
			)
			VALUES ($1, $2, $3)
			RETURNING id
		`,
			externalID,
			fmt.Sprintf("Historical Test Player %d", i+1),
			"https://example.com/player.png",
		).Scan(&playerIDs[i])

		requireNoError(err)
	}

	teamID, err := SaveCompletedFantasyTeam(
		ctx,
		db,
		FantasyTeam{
			Name:     "Original Fantasy Team",
			OwnerID:  userIDs[0],
			LeagueID: leagueID,
		},
		[]int64{playerIDs[0], playerIDs[1]},
	)

	requireNoError(err)

	saveMatch := func(
		externalID string,
		status string,
	) int64 {
		t.Helper()

		matchID, err := SaveMatch(ctx, db, Match{
			ExternalID:     externalID,
			TournamentName: "Historical Test Tournament",
			Status:         status,
		})

		requireNoError(err)

		return matchID
	}

	checkSnapshot := func(
		matchID int64,
		teamID int64,
		expectedPlayers []int64,
	) {
		t.Helper()

		rows, err := db.Query(ctx, `
			SELECT player_id
			FROM match_roster_entries
			WHERE match_id = $1
			AND team_id = $2
		`, matchID, teamID)

		requireNoError(err)
		defer rows.Close()

		actualPlayers := make(map[int64]bool)

		for rows.Next() {
			var playerID int64

			requireNoError(
				rows.Scan(&playerID),
			)

			actualPlayers[playerID] = true
		}

		requireNoError(rows.Err())

		if len(actualPlayers) != len(expectedPlayers) {
			t.Fatalf(
				"expected %d snapshot players, got %d",
				len(expectedPlayers),
				len(actualPlayers),
			)
		}

		for _, playerID := range expectedPlayers {
			if !actualPlayers[playerID] {
				t.Fatalf(
					"player %d missing from snapshot",
					playerID,
				)
			}
		}
	}

	rules := ScoringRules{
		WinPoints:            10,
		LossPoints:           0,
		DrawPoints:           3,
		TowerDestroyedPoints: 2,
		TowerLostPoints:      -1,
	}

	savePlayerScores := func(matchID int64) {
		t.Helper()

		stats := []PlayerMatchStats{
			{
				MatchID:         matchID,
				PlayerID:        playerIDs[0],
				Result:          "win",
				TowersDestroyed: 3,
				TowersLost:      1,
			},
			{
				MatchID:         matchID,
				PlayerID:        playerIDs[1],
				Result:          "loss",
				TowersDestroyed: 1,
				TowersLost:      3,
			},
			{
				MatchID:         matchID,
				PlayerID:        playerIDs[2],
				Result:          "win",
				TowersDestroyed: 3,
				TowersLost:      0,
			},
		}

		for _, stat := range stats {
			_, err := SavePlayerMatchStats(
				ctx, db, stat,
			)

			requireNoError(err)

			_, err = CalculateAndSavePlayerScore(
				ctx,
				db,
				matchID,
				stat.PlayerID,
				rules,
			)

			requireNoError(err)
		}
	}

	matchOneID := saveMatch(
		matchExternalIDs[0], "scheduled",
	)

	requireNoError(
		CaptureMatchRosters(ctx, db, matchOneID),
	)

	checkSnapshot(
		matchOneID,
		teamID,
		[]int64{playerIDs[0], playerIDs[1]},
	)

	var originalCapturedAt time.Time

	err = db.QueryRow(ctx, `
		SELECT captured_at
		FROM match_roster
		WHERE match_id = $1
	`, matchOneID).Scan(&originalCapturedAt)

	requireNoError(err)

	t.Log("Original match roster successfully captured!")

	saveMatch(matchExternalIDs[0], "completed")

	savePlayerScores(matchOneID)

	points, err := CalculateAndSaveTeamScore(
		ctx, db, matchOneID, teamID,
	)

	requireNoError(err)
	checkPoints(points, 14, "original team score")

	t.Log("Original historical team score correctly calculated!")

	err = SaveRoster(
		ctx,
		db,
		teamID,
		userIDs[0],
		[]int64{playerIDs[0], playerIDs[2]},
	)

	requireNoError(err)

	var currentRosterCount int64

	err = db.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM roster_entries
		WHERE team_id = $1
		AND player_id = $2
	`, teamID, playerIDs[2]).Scan(&currentRosterCount)

	requireNoError(err)

	if currentRosterCount != 1 {
		t.Fatal("new player was not added to current roster")
	}

	err = db.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM roster_entries
		WHERE team_id = $1
		AND player_id = $2
	`, teamID, playerIDs[1]).Scan(&currentRosterCount)

	requireNoError(err)

	if currentRosterCount != 0 {
		t.Fatal("traded player remains in current roster")
	}

	checkSnapshot(
		matchOneID,
		teamID,
		[]int64{playerIDs[0], playerIDs[1]},
	)

	t.Log("Roster trade correctly preserves historical players!")

	points, err = CalculateAndSaveTeamScore(
		ctx, db, matchOneID, teamID,
	)

	requireNoError(err)
	checkPoints(points, 14, "historical score after trade")

	t.Log("Historical score remains unchanged after trade!")

	lateTeamID, err := SaveCompletedFantasyTeam(
		ctx,
		db,
		FantasyTeam{
			Name:     "Late Fantasy Team",
			OwnerID:  userIDs[1],
			LeagueID: leagueID,
		},
		[]int64{playerIDs[0], playerIDs[1]},
	)

	requireNoError(err)

	checkSnapshot(
		matchOneID,
		lateTeamID,
		[]int64{},
	)

	_, err = CalculateAndSaveTeamScore(
		ctx, db, matchOneID, lateTeamID,
	)

	requireError(
		err,
		"team was not included in the match roster snapshot",
	)

	t.Log("Late fantasy team correctly excluded from historical scoring!")

	requireNoError(
		CaptureMatchRosters(ctx, db, matchOneID),
	)

	checkSnapshot(
		matchOneID,
		teamID,
		[]int64{playerIDs[0], playerIDs[1]},
	)

	checkSnapshot(
		matchOneID,
		lateTeamID,
		[]int64{},
	)

	var currentCapturedAt time.Time
	var snapshotCount int64

	err = db.QueryRow(ctx, `
		SELECT captured_at
		FROM match_roster
		WHERE match_id = $1
	`, matchOneID).Scan(&currentCapturedAt)

	requireNoError(err)

	if !currentCapturedAt.Equal(originalCapturedAt) {
		t.Fatal("original snapshot timestamp was modified")
	}

	err = db.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM match_roster
		WHERE match_id = $1
	`, matchOneID).Scan(&snapshotCount)

	requireNoError(err)

	if snapshotCount != 1 {
		t.Fatal("duplicate match roster snapshot created")
	}

	t.Log("Repeated snapshot capture correctly preserves original data!")

	_, err = CalculateAndSaveMatchTeamScores(
		ctx, db, matchOneID,
	)

	requireNoError(err)

	total, err := GetTeamTotalFantasyPoints(
		ctx, db, teamID,
	)

	requireNoError(err)
	checkPoints(total, 14, "batch historical score")

	lateScores, err := GetTeamFantasyScores(
		ctx, db, lateTeamID,
	)

	requireNoError(err)

	if len(lateScores) != 0 {
		t.Fatal("late team received retroactive fantasy points")
	}

	t.Log("Batch scoring correctly excludes late teams!")

	_, err = SavePlayerMatchStats(
		ctx,
		db,
		PlayerMatchStats{
			MatchID:         matchOneID,
			PlayerID:        playerIDs[0],
			Result:          "win",
			TowersDestroyed: 3,
			TowersLost:      0,
		},
	)

	requireNoError(err)

	_, err = CalculateAndSavePlayerScore(
		ctx,
		db,
		matchOneID,
		playerIDs[0],
		rules,
	)

	requireNoError(err)

	points, err = CalculateAndSaveTeamScore(
		ctx, db, matchOneID, teamID,
	)

	requireNoError(err)
	checkPoints(points, 15, "corrected historical score")

	_, err = CalculateAndSaveMatchTeamScores(
		ctx, db, matchOneID,
	)

	requireNoError(err)

	total, err = GetTeamTotalFantasyPoints(
		ctx, db, teamID,
	)

	requireNoError(err)
	checkPoints(total, 15, "corrected historical total")

	t.Log("Corrected statistics use the original eligible roster!")

	matchTwoID := saveMatch(
		matchExternalIDs[1], "scheduled",
	)

	requireNoError(
		CaptureMatchRosters(ctx, db, matchTwoID),
	)

	checkSnapshot(
		matchTwoID,
		teamID,
		[]int64{playerIDs[0], playerIDs[2]},
	)

	checkSnapshot(
		matchTwoID,
		lateTeamID,
		[]int64{playerIDs[0], playerIDs[1]},
	)

	saveMatch(matchExternalIDs[1], "completed")

	savePlayerScores(matchTwoID)

	_, err = CalculateAndSaveMatchTeamScores(
		ctx, db, matchTwoID,
	)

	requireNoError(err)

	scores, err := GetTeamFantasyScores(
		ctx, db, teamID,
	)

	requireNoError(err)

	if len(scores) != 2 {
		t.Fatalf(
			"expected two team scores, got %d",
			len(scores),
		)
	}

	if scores[0].MatchID != matchOneID ||
		scores[1].MatchID != matchTwoID {
		t.Fatal("incorrect historical match score records")
	}

	checkPoints(
		scores[0].FantasyPoints,
		15,
		"match one historical score",
	)

	checkPoints(
		scores[1].FantasyPoints,
		31,
		"match two updated roster score",
	)

	t.Log("Subsequent match correctly uses updated roster!")

	total, err = GetTeamTotalFantasyPoints(
		ctx, db, teamID,
	)

	requireNoError(err)
	checkPoints(total, 46, "original team accumulated points")

	lateScores, err = GetTeamFantasyScores(
		ctx, db, lateTeamID,
	)

	requireNoError(err)

	if len(lateScores) != 1 {
		t.Fatal("late team should only have one match score")
	}

	if lateScores[0].MatchID != matchTwoID {
		t.Fatal("late team received an incorrect match score")
	}

	checkPoints(
		lateScores[0].FantasyPoints,
		14,
		"late team eligible match score",
	)

	t.Log("Late team correctly earns points in subsequent matches!")

	matchThreeID := saveMatch(
		matchExternalIDs[2], "completed",
	)

	savePlayerScores(matchThreeID)

	_, err = CalculateAndSaveTeamScore(
		ctx, db, matchThreeID, teamID,
	)

	requireError(
		err,
		"match roster snapshot is missing",
	)

	_, err = CalculateAndSaveMatchTeamScores(
		ctx, db, matchThreeID,
	)

	requireError(
		err,
		"match roster snapshot is missing",
	)

	t.Log("Scoring without a historical snapshot correctly rejected!")

	err = CaptureMatchRosters(
		ctx, db, matchThreeID,
	)

	requireError(
		err,
		"cannot capture rosters for a completed match",
	)

	t.Log("New snapshot for completed match correctly rejected!")

	err = db.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM match_roster
		WHERE match_id = $1
	`, matchThreeID).Scan(&snapshotCount)

	requireNoError(err)

	if snapshotCount != 0 {
		t.Fatal("rejected snapshot was incorrectly stored")
	}

	var scoreCount int64

	err = db.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM team_fantasy_scores
		WHERE match_id = $1
	`, matchThreeID).Scan(&scoreCount)

	requireNoError(err)

	if scoreCount != 0 {
		t.Fatal("match without snapshot incorrectly received scores")
	}

	total, err = GetTeamTotalFantasyPoints(
		ctx, db, teamID,
	)

	requireNoError(err)
	checkPoints(total, 46, "final accumulated team points")

	t.Log("Rejected operations correctly preserve existing scores!")

	const missingID int64 = 9223372036854775807

	err = CaptureMatchRosters(
		ctx, db, missingID,
	)

	if err == nil {
		t.Fatal("expected nonexistent match to be rejected")
	}

	t.Log("Nonexistent snapshot match correctly rejected!")
	t.Log("All historical roster protection tests passed!")
}
