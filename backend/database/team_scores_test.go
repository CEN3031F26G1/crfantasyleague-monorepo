package database

import (
	"context"
	"fmt"
	"testing"
)

func TestTeamScoreInvalidIDs(t *testing.T) {
	ctx := context.Background()

	for _, id := range []int64{0, -1} {
		if _, err := CalculateAndSaveTeamScore(
			ctx, nil, id, 1,
		); err == nil {
			t.Fatal("expected invalid match ID error")
		}

		if _, err := CalculateAndSaveTeamScore(
			ctx, nil, 1, id,
		); err == nil {
			t.Fatal("expected invalid team ID error")
		}

		if _, err := GetTeamFantasyScores(
			ctx, nil, id,
		); err == nil {
			t.Fatal("expected invalid team ID error")
		}

		if _, err := GetTeamTotalFantasyPoints(
			ctx, nil, id,
		); err == nil {
			t.Fatal("expected invalid team ID error")
		}

		if _, err := GetLeagueStandings(
			ctx, nil, id,
		); err == nil {
			t.Fatal("expected invalid league ID error")
		}

		if _, err := CalculateAndSaveMatchTeamScores(
			ctx, nil, id,
		); err == nil {
			t.Fatal("expected invalid match ID error")
		}
	}

	t.Log("Invalid IDs correctly rejected!")
}

func baselineTeamScoreStats(
	matchID int64,
	playerIDs []int64,
) []PlayerMatchStats {

	return []PlayerMatchStats{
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
}

func TestTeamScoringIntegration(t *testing.T) {
	f := newTeamScoreFixture(t, 5, 4, 2)

	ctx, db := f.ctx, f.db
	userIDs := f.userIDs
	playerIDs := f.playerIDs

	leagueID := f.createLeague(
		"-league-1", userIDs[0], userIDs[:4],
	)

	otherLeagueID := f.createLeague(
		"-league-2", userIDs[4], userIDs[4:],
	)

	rosters := [][]int64{
		{playerIDs[0], playerIDs[1]},
		{playerIDs[2], playerIDs[3]},
		{playerIDs[0], playerIDs[1]},
		{},
		{playerIDs[3]},
	}

	teamIDs := make([]int64, len(rosters))

	for i, roster := range rosters {
		teamLeagueID := leagueID

		if i == 4 {
			teamLeagueID = otherLeagueID
		}

		teamIDs[i] = f.createTeam(
			fmt.Sprintf("Test Team %d", i+1),
			userIDs[i],
			teamLeagueID,
			roster,
		)
	}

	f.checkHistory(teamIDs[0], nil, nil)
	f.checkTotal(teamIDs[0], 0)

	t.Log("Teams without scores correctly return zero!")

	matchOneID := f.saveMatch(0, "scheduled")

	f.captureRosters(matchOneID)

	t.Log("Match one roster snapshot successfully captured!")

	rejectScoring := func(expected string) {
		t.Helper()

		_, err := CalculateAndSaveTeamScore(
			ctx, db, matchOneID, teamIDs[0],
		)

		f.requireExactError(err, expected)

		_, err = CalculateAndSaveMatchTeamScores(
			ctx, db, matchOneID,
		)

		f.requireExactError(err, expected)
	}

	rejectScoring("match is not completed")

	t.Log("Scheduled match scoring correctly prevented!")

	f.saveMatch(0, "ongoing")

	rejectScoring("match is not completed")

	t.Log("Ongoing match scoring correctly prevented!")

	f.saveMatch(0, "completed")

	rejectScoring("match statistics are missing")

	t.Log("Missing match statistics correctly rejected!")

	matchOneStats := baselineTeamScoreStats(
		matchOneID, playerIDs,
	)

	f.saveStats(matchOneStats...)

	f.scorePlayer(matchOneID, playerIDs[0])

	rejectScoring("player fantasy scores are incomplete")

	f.checkHistory(teamIDs[0], nil, nil)

	t.Log("Incomplete individual scores correctly rejected!")

	f.scorePlayers(matchOneStats...)

	_, err := CalculateAndSaveTeamScore(
		ctx, db, matchOneID, teamIDs[3],
	)

	f.requireExactError(
		err,
		"team was not included in the match roster snapshot",
	)

	t.Log("Teams without captured rosters correctly rejected!")

	const missingID int64 = 9223372036854775807

	_, err = CalculateAndSaveTeamScore(
		ctx, db, missingID, teamIDs[0],
	)

	f.requireError(
		err, "expected nonexistent match error",
	)

	_, err = CalculateAndSaveTeamScore(
		ctx, db, matchOneID, missingID,
	)

	f.requireError(
		err, "expected nonexistent team error",
	)

	_, err = CalculateAndSaveMatchTeamScores(
		ctx, db, missingID,
	)

	f.requireError(
		err, "expected nonexistent batch match error",
	)

	t.Log("Nonexistent matches and teams correctly rejected!")

	f.checkTeamScore(matchOneID, teamIDs[0], 14)

	f.checkHistory(
		teamIDs[0],
		[]int64{matchOneID},
		[]float64{14},
	)

	t.Log("Fantasy team score correctly calculated!")
	t.Log("Players outside the captured roster correctly excluded!")
	t.Log("Fantasy team score successfully stored!")

	matchOneStats[0].TowersLost = 0

	f.saveStats(matchOneStats[0])
	f.scorePlayer(matchOneID, playerIDs[0])

	f.checkTeamScore(matchOneID, teamIDs[0], 15)

	f.checkCount(1, `
		SELECT COUNT(*)
		FROM team_fantasy_scores
		WHERE match_id = $1 AND team_id = $2
	`, matchOneID, teamIDs[0])

	t.Log("Fantasy team score successfully recalculated!")
	t.Log("Duplicate team scores correctly prevented!")

	if updated := f.scoreAllTeams(matchOneID); updated < 4 {
		t.Fatalf(
			"expected at least four updated teams, got %d",
			updated,
		)
	}

	f.checkTotals(
		teamIDs,
		[]float64{15, 16, 15, 0, 0},
	)

	t.Log("Match-wide team scoring successfully completed!")
	t.Log("Nonparticipating players correctly contribute zero!")

	matchTwoID := f.saveMatch(1, "scheduled")

	f.captureRosters(matchTwoID)

	t.Log("Match two roster snapshot successfully captured!")

	f.saveMatch(1, "completed")

	matchTwoStats := []PlayerMatchStats{
		{
			MatchID:         matchTwoID,
			PlayerID:        playerIDs[0],
			Result:          "win",
			TowersDestroyed: 3,
			TowersLost:      0,
		},
		{
			MatchID:         matchTwoID,
			PlayerID:        playerIDs[1],
			Result:          "draw",
			TowersDestroyed: 0,
			TowersLost:      0,
		},
		{
			MatchID:         matchTwoID,
			PlayerID:        playerIDs[2],
			Result:          "loss",
			TowersDestroyed: 0,
			TowersLost:      3,
		},
	}

	f.saveStats(matchTwoStats...)
	f.scorePlayers(matchTwoStats...)

	if updated := f.scoreAllTeams(matchTwoID); updated < 4 {
		t.Fatalf(
			"expected at least four updated teams, got %d",
			updated,
		)
	}

	expectedTotals := []float64{34, 13, 34, 0, 0}

	f.checkTotals(teamIDs, expectedTotals)

	t.Log("Multiple-match aggregation correctly calculated!")

	matchIDs := []int64{matchOneID, matchTwoID}

	expectedHistories := [][]float64{
		{15, 19},
		{16, -3},
		{15, 19},
		{},
		{0, 0},
	}

	for i, teamID := range teamIDs {
		if i == 3 {
			f.checkHistory(teamID, nil, nil)
		} else {
			f.checkHistory(
				teamID, matchIDs, expectedHistories[i],
			)
		}
	}

	t.Log("Team fantasy score history successfully retrieved!")
	t.Log("Team score isolation correctly maintained!")
	t.Log("Negative team fantasy points correctly stored!")
	t.Log("Empty rosters correctly excluded from batch scoring!")

	f.checkStandings(
		leagueID,
		[]int64{
			teamIDs[0],
			teamIDs[2],
			teamIDs[1],
			teamIDs[3],
		},
		[]int64{1, 1, 3, 4},
		[]float64{34, 34, 13, 0},
	)

	t.Log("League standings correctly ranked!")
	t.Log("Tied teams correctly share the same rank!")
	t.Log("Teams without scores correctly appear in standings!")

	f.checkStandings(
		otherLeagueID,
		[]int64{teamIDs[4]},
		[]int64{1},
		[]float64{0},
	)

	t.Log("League isolation correctly maintained!")

	f.scoreAllTeams(matchOneID)
	f.scoreAllTeams(matchTwoID)

	f.checkTotals(teamIDs, expectedTotals)

	for i, teamID := range teamIDs {
		expectedCount := int64(2)

		if i == 3 {
			expectedCount = 0
		}

		f.checkCount(expectedCount, `
			SELECT COUNT(*)
			FROM team_fantasy_scores
			WHERE team_id = $1
		`, teamID)
	}

	t.Log("Repeated batch scoring correctly prevents duplicates!")
	t.Log("All team scoring integration tests passed!")
}
