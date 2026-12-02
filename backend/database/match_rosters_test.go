package database

import (
	"context"
	"testing"
	"time"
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
	f := newTeamScoreFixture(t, 2, 3, 3)

	ctx, db := f.ctx, f.db
	userIDs := f.userIDs
	playerIDs := f.playerIDs

	leagueID := f.createLeague(
		"-league", userIDs[0], userIDs,
	)

	originalRoster := []int64{
		playerIDs[0],
		playerIDs[1],
	}

	updatedRoster := []int64{
		playerIDs[0],
		playerIDs[2],
	}

	teamID := f.createTeam(
		"Original Fantasy Team",
		userIDs[0],
		leagueID,
		originalRoster,
	)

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

		f.requireNoError(err)
		defer rows.Close()

		actualPlayers := make(map[int64]bool)

		for rows.Next() {
			var playerID int64

			f.requireNoError(
				rows.Scan(&playerID),
			)

			actualPlayers[playerID] = true
		}

		f.requireNoError(rows.Err())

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

	snapshotTime := func(matchID int64) time.Time {
		t.Helper()

		var capturedAt time.Time

		err := db.QueryRow(ctx, `
			SELECT captured_at
			FROM match_roster
			WHERE match_id = $1
		`, matchID).Scan(&capturedAt)

		f.requireNoError(err)

		return capturedAt
	}

	savePlayerScores := func(matchID int64) {
		t.Helper()

		stats := baselineTeamScoreStats(
			matchID, playerIDs,
		)

		f.saveStats(stats...)
		f.scorePlayers(stats...)
	}

	matchOneID := f.saveMatch(0, "scheduled")

	f.captureRosters(matchOneID)

	checkSnapshot(
		matchOneID,
		teamID,
		originalRoster,
	)

	originalCapturedAt := snapshotTime(matchOneID)

	t.Log("Original match roster successfully captured!")

	f.saveMatch(0, "completed")

	savePlayerScores(matchOneID)

	f.checkTeamScore(matchOneID, teamID, 14)

	t.Log("Original historical team score correctly calculated!")

	err := SaveRoster(
		ctx,
		db,
		teamID,
		userIDs[0],
		updatedRoster,
	)

	f.requireNoError(err)

	currentRosterQuery := `
		SELECT COUNT(*)
		FROM roster_entries
		WHERE team_id = $1
		AND player_id = $2
	`

	f.checkCount(
		1, currentRosterQuery, teamID, playerIDs[2],
	)

	f.checkCount(
		0, currentRosterQuery, teamID, playerIDs[1],
	)

	checkSnapshot(
		matchOneID,
		teamID,
		originalRoster,
	)

	t.Log("Roster trade correctly preserves historical players!")

	f.checkTeamScore(matchOneID, teamID, 14)

	t.Log("Historical score remains unchanged after trade!")

	lateTeamID := f.createTeam(
		"Late Fantasy Team",
		userIDs[1],
		leagueID,
		originalRoster,
	)

	checkSnapshot(
		matchOneID,
		lateTeamID,
		nil,
	)

	_, err = CalculateAndSaveTeamScore(
		ctx, db, matchOneID, lateTeamID,
	)

	f.requireExactError(
		err,
		"team was not included in the match roster snapshot",
	)

	t.Log("Late fantasy team correctly excluded from historical scoring!")

	f.captureRosters(matchOneID)

	checkSnapshot(
		matchOneID,
		teamID,
		originalRoster,
	)

	checkSnapshot(
		matchOneID,
		lateTeamID,
		nil,
	)

	currentCapturedAt := snapshotTime(matchOneID)

	if !currentCapturedAt.Equal(originalCapturedAt) {
		t.Fatal("original snapshot timestamp was modified")
	}

	snapshotCountQuery := `
		SELECT COUNT(*)
		FROM match_roster
		WHERE match_id = $1
	`

	f.checkCount(
		1, snapshotCountQuery, matchOneID,
	)

	t.Log("Repeated snapshot capture correctly preserves original data!")

	f.scoreAllTeams(matchOneID)

	f.checkTotal(teamID, 14)
	f.checkHistory(lateTeamID, nil, nil)

	t.Log("Batch scoring correctly excludes late teams!")

	correctedStats := PlayerMatchStats{
		MatchID:         matchOneID,
		PlayerID:        playerIDs[0],
		Result:          "win",
		TowersDestroyed: 3,
		TowersLost:      0,
	}

	f.saveStats(correctedStats)

	f.scorePlayer(matchOneID, playerIDs[0])

	f.checkTeamScore(matchOneID, teamID, 15)

	f.scoreAllTeams(matchOneID)

	f.checkTotal(teamID, 15)

	t.Log("Corrected statistics use the original eligible roster!")

	matchTwoID := f.saveMatch(1, "scheduled")

	f.captureRosters(matchTwoID)

	checkSnapshot(
		matchTwoID,
		teamID,
		updatedRoster,
	)

	checkSnapshot(
		matchTwoID,
		lateTeamID,
		originalRoster,
	)

	f.saveMatch(1, "completed")

	savePlayerScores(matchTwoID)

	f.scoreAllTeams(matchTwoID)

	f.checkHistory(
		teamID,
		[]int64{matchOneID, matchTwoID},
		[]float64{15, 31},
	)

	f.checkTotal(teamID, 46)

	t.Log("Subsequent match correctly uses updated roster!")

	f.checkHistory(
		lateTeamID,
		[]int64{matchTwoID},
		[]float64{14},
	)

	t.Log("Late team correctly earns points in subsequent matches!")

	matchThreeID := f.saveMatch(2, "completed")

	savePlayerScores(matchThreeID)

	_, err = CalculateAndSaveTeamScore(
		ctx, db, matchThreeID, teamID,
	)

	f.requireExactError(
		err,
		"match roster snapshot is missing",
	)

	_, err = CalculateAndSaveMatchTeamScores(
		ctx, db, matchThreeID,
	)

	f.requireExactError(
		err,
		"match roster snapshot is missing",
	)

	t.Log("Scoring without a historical snapshot correctly rejected!")

	err = CaptureMatchRosters(
		ctx, db, matchThreeID,
	)

	f.requireExactError(
		err,
		"cannot capture rosters for a completed match",
	)

	t.Log("New snapshot for completed match correctly rejected!")

	f.checkCount(
		0, snapshotCountQuery, matchThreeID,
	)

	f.checkCount(0, `
		SELECT COUNT(*)
		FROM team_fantasy_scores
		WHERE match_id = $1
	`, matchThreeID)

	f.checkTotal(teamID, 46)

	t.Log("Rejected operations correctly preserve existing scores!")

	const missingID int64 = 9223372036854775807

	err = CaptureMatchRosters(
		ctx, db, missingID,
	)

	f.requireError(
		err,
		"expected nonexistent match to be rejected",
	)

	t.Log("Nonexistent snapshot match correctly rejected!")
	t.Log("All historical roster protection tests passed!")
}
