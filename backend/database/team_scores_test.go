package database

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/joho/godotenv"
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

func TestTeamScoringIntegration(t *testing.T) {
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

	requireError := func(err error, message string) {
		t.Helper()

		if err == nil {
			t.Fatal(message)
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
		"pbi13-test-%d",
		time.Now().UnixNano(),
	)

	userIDs := make([]string, 5)
	playerExternalIDs := make([]string, 4)

	for i := range userIDs {
		userIDs[i] = fmt.Sprintf(
			"%s-user-%d", testID, i+1,
		)
	}

	for i := range playerExternalIDs {
		playerExternalIDs[i] = fmt.Sprintf(
			"%s-player-%d", testID, i+1,
		)
	}

	matchExternalIDs := []string{
		testID + "-match-1",
		testID + "-match-2",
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
			"Temporary Test User",
			"",
		)

		requireNoError(err)
	}

	var leagueID int64
	var otherLeagueID int64

	err = db.QueryRow(ctx, `
		INSERT INTO leagues (
			name,
			owner_id,
			max_members
		)
		VALUES ($1, $2, $3)
		RETURNING id
	`, testID+"-league-1", userIDs[0], 10).Scan(&leagueID)

	requireNoError(err)

	err = db.QueryRow(ctx, `
		INSERT INTO leagues (
			name,
			owner_id,
			max_members
		)
		VALUES ($1, $2, $3)
		RETURNING id
	`, testID+"-league-2", userIDs[4], 10).Scan(&otherLeagueID)

	requireNoError(err)

	for i, userID := range userIDs {
		memberLeagueID := leagueID

		if i == 4 {
			memberLeagueID = otherLeagueID
		}

		_, err := db.Exec(ctx, `
			INSERT INTO league_members (
				league_id,
				user_id
			)
			VALUES ($1, $2)
		`, memberLeagueID, userID)

		requireNoError(err)
	}

	playerIDs := make([]int64, 4)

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
			fmt.Sprintf("Test Player %d", i+1),
			"https://example.com/player.png",
		).Scan(&playerIDs[i])

		requireNoError(err)
	}

	teamIDs := make([]int64, 5)

	rosters := [][]int64{
		{playerIDs[0], playerIDs[1]},
		{playerIDs[2], playerIDs[3]},
		{playerIDs[0], playerIDs[1]},
		{},
		{playerIDs[3]},
	}

	for i := range teamIDs {
		teamLeagueID := leagueID

		if i == 4 {
			teamLeagueID = otherLeagueID
		}

		team := FantasyTeam{
			Name:     fmt.Sprintf("Test Team %d", i+1),
			OwnerID:  userIDs[i],
			LeagueID: teamLeagueID,
		}

		if len(rosters[i]) == 0 {
			teamIDs[i], err = SaveFantasyTeam(
				ctx, db, team,
			)
		} else {
			teamIDs[i], err = SaveCompletedFantasyTeam(
				ctx, db, team, rosters[i],
			)
		}

		requireNoError(err)
	}

	scores, err := GetTeamFantasyScores(
		ctx, db, teamIDs[0],
	)

	requireNoError(err)

	if len(scores) != 0 {
		t.Fatal("expected no initial team scores")
	}

	total, err := GetTeamTotalFantasyPoints(
		ctx, db, teamIDs[0],
	)

	requireNoError(err)
	checkPoints(total, 0, "initial team total")

	t.Log("Teams without scores correctly return zero!")

	saveMatch := func(
		externalID string,
		status string,
	) int64 {
		t.Helper()

		matchID, err := SaveMatch(ctx, db, Match{
			ExternalID:     externalID,
			TournamentName: "Test Tournament",
			Status:         status,
		})

		requireNoError(err)

		return matchID
	}

	matchOneID := saveMatch(
		matchExternalIDs[0], "scheduled",
	)

	requireNoError(
		CaptureMatchRosters(ctx, db, matchOneID),
	)

	t.Log("Match one roster snapshot successfully captured!")

	_, err = CalculateAndSaveTeamScore(
		ctx, db, matchOneID, teamIDs[0],
	)

	requireError(
		err,
		"expected scheduled match to be rejected",
	)

	_, err = CalculateAndSaveMatchTeamScores(
		ctx, db, matchOneID,
	)

	requireError(
		err,
		"expected scheduled batch scoring to be rejected",
	)

	t.Log("Scheduled match scoring correctly prevented!")

	saveMatch(matchExternalIDs[0], "ongoing")

	_, err = CalculateAndSaveTeamScore(
		ctx, db, matchOneID, teamIDs[0],
	)

	requireError(
		err,
		"expected ongoing match to be rejected",
	)

	_, err = CalculateAndSaveMatchTeamScores(
		ctx, db, matchOneID,
	)

	requireError(
		err,
		"expected ongoing batch scoring to be rejected",
	)

	t.Log("Ongoing match scoring correctly prevented!")

	saveMatch(matchExternalIDs[0], "completed")

	_, err = CalculateAndSaveTeamScore(
		ctx, db, matchOneID, teamIDs[0],
	)

	requireError(
		err,
		"expected missing statistics error",
	)

	_, err = CalculateAndSaveMatchTeamScores(
		ctx, db, matchOneID,
	)

	requireError(
		err,
		"expected missing batch statistics error",
	)

	t.Log("Missing match statistics correctly rejected!")

	rules := ScoringRules{
		WinPoints:            10,
		LossPoints:           0,
		DrawPoints:           3,
		TowerDestroyedPoints: 2,
		TowerLostPoints:      -1,
	}

	matchOneStats := []PlayerMatchStats{
		{
			MatchID:         matchOneID,
			PlayerID:        playerIDs[0],
			Result:          "win",
			TowersDestroyed: 3,
			TowersLost:      1,
		},
		{
			MatchID:         matchOneID,
			PlayerID:        playerIDs[1],
			Result:          "loss",
			TowersDestroyed: 1,
			TowersLost:      3,
		},
		{
			MatchID:         matchOneID,
			PlayerID:        playerIDs[2],
			Result:          "win",
			TowersDestroyed: 3,
			TowersLost:      0,
		},
	}

	for _, stats := range matchOneStats {
		_, err := SavePlayerMatchStats(ctx, db, stats)
		requireNoError(err)
	}

	_, err = CalculateAndSavePlayerScore(
		ctx, db, matchOneID, playerIDs[0], rules,
	)

	requireNoError(err)

	_, err = CalculateAndSaveTeamScore(
		ctx, db, matchOneID, teamIDs[0],
	)

	requireError(
		err,
		"expected incomplete individual scores error",
	)

	_, err = CalculateAndSaveMatchTeamScores(
		ctx, db, matchOneID,
	)

	requireError(
		err,
		"expected incomplete batch scoring error",
	)

	t.Log("Incomplete individual scores correctly rejected!")

	scores, err = GetTeamFantasyScores(
		ctx, db, teamIDs[0],
	)

	requireNoError(err)

	if len(scores) != 0 {
		t.Fatal("failed calculations must not store scores")
	}

	for _, stats := range matchOneStats {
		_, err := CalculateAndSavePlayerScore(
			ctx,
			db,
			stats.MatchID,
			stats.PlayerID,
			rules,
		)

		requireNoError(err)
	}

	_, err = CalculateAndSaveTeamScore(
		ctx, db, matchOneID, teamIDs[3],
	)

	requireError(
		err,
		"expected team without a captured roster to be rejected",
	)

	t.Log("Teams without captured rosters correctly rejected!")

	const missingID int64 = 9223372036854775807

	_, err = CalculateAndSaveTeamScore(
		ctx, db, missingID, teamIDs[0],
	)

	requireError(
		err,
		"expected nonexistent match error",
	)

	_, err = CalculateAndSaveTeamScore(
		ctx, db, matchOneID, missingID,
	)

	requireError(
		err,
		"expected nonexistent team error",
	)

	_, err = CalculateAndSaveMatchTeamScores(
		ctx, db, missingID,
	)

	requireError(
		err,
		"expected nonexistent batch match error",
	)

	t.Log("Nonexistent matches and teams correctly rejected!")

	points, err := CalculateAndSaveTeamScore(
		ctx, db, matchOneID, teamIDs[0],
	)

	requireNoError(err)
	checkPoints(points, 14, "initial team score")

	t.Log("Fantasy team score correctly calculated!")
	t.Log("Players outside the captured roster correctly excluded!")

	var storedPoints float64

	err = db.QueryRow(ctx, `
		SELECT fantasy_points
		FROM team_fantasy_scores
		WHERE match_id = $1
		AND team_id = $2
	`, matchOneID, teamIDs[0]).Scan(&storedPoints)

	requireNoError(err)
	checkPoints(storedPoints, 14, "stored team score")

	t.Log("Fantasy team score successfully stored!")

	matchOneStats[0].TowersLost = 0

	_, err = SavePlayerMatchStats(
		ctx, db, matchOneStats[0],
	)

	requireNoError(err)

	_, err = CalculateAndSavePlayerScore(
		ctx, db, matchOneID, playerIDs[0], rules,
	)

	requireNoError(err)

	points, err = CalculateAndSaveTeamScore(
		ctx, db, matchOneID, teamIDs[0],
	)

	requireNoError(err)
	checkPoints(points, 15, "corrected team score")

	t.Log("Fantasy team score successfully recalculated!")

	var scoreCount int64

	err = db.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM team_fantasy_scores
		WHERE match_id = $1
		AND team_id = $2
	`, matchOneID, teamIDs[0]).Scan(&scoreCount)

	requireNoError(err)

	if scoreCount != 1 {
		t.Fatalf(
			"expected one score, got %d",
			scoreCount,
		)
	}

	t.Log("Duplicate team scores correctly prevented!")

	updatedTeams, err := CalculateAndSaveMatchTeamScores(
		ctx, db, matchOneID,
	)

	requireNoError(err)

	if updatedTeams < 4 {
		t.Fatalf(
			"expected at least four updated teams, got %d",
			updatedTeams,
		)
	}

	expectedMatchOne := []float64{
		15, 16, 15, 0, 0,
	}

	for i, teamID := range teamIDs {
		total, err := GetTeamTotalFantasyPoints(
			ctx, db, teamID,
		)

		requireNoError(err)

		checkPoints(
			total,
			expectedMatchOne[i],
			fmt.Sprintf("match one team %d", i+1),
		)
	}

	t.Log("Match-wide team scoring successfully completed!")
	t.Log("Nonparticipating players correctly contribute zero!")

	matchTwoID := saveMatch(
		matchExternalIDs[1], "scheduled",
	)

	requireNoError(
		CaptureMatchRosters(ctx, db, matchTwoID),
	)

	t.Log("Match two roster snapshot successfully captured!")

	saveMatch(matchExternalIDs[1], "completed")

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

	for _, stats := range matchTwoStats {
		_, err := SavePlayerMatchStats(
			ctx, db, stats,
		)

		requireNoError(err)

		_, err = CalculateAndSavePlayerScore(
			ctx,
			db,
			stats.MatchID,
			stats.PlayerID,
			rules,
		)

		requireNoError(err)
	}

	updatedTeams, err = CalculateAndSaveMatchTeamScores(
		ctx, db, matchTwoID,
	)

	requireNoError(err)

	if updatedTeams < 4 {
		t.Fatal("expected at least four scored teams")
	}

	expectedTotals := []float64{
		34, 13, 34, 0, 0,
	}

	for i, teamID := range teamIDs {
		total, err := GetTeamTotalFantasyPoints(
			ctx, db, teamID,
		)

		requireNoError(err)

		checkPoints(
			total,
			expectedTotals[i],
			fmt.Sprintf("accumulated team %d points", i+1),
		)
	}

	t.Log("Multiple-match aggregation correctly calculated!")

	scores, err = GetTeamFantasyScores(
		ctx, db, teamIDs[0],
	)

	requireNoError(err)

	if len(scores) != 2 {
		t.Fatalf(
			"expected two match scores, got %d",
			len(scores),
		)
	}

	if scores[0].MatchID != matchOneID ||
		scores[1].MatchID != matchTwoID {
		t.Fatal("unexpected match IDs or score ordering")
	}

	for _, score := range scores {
		if score.TeamID != teamIDs[0] {
			t.Fatal("retrieved another team's score")
		}

		if score.ID <= 0 {
			t.Fatal("invalid stored score ID")
		}
	}

	checkPoints(
		scores[0].FantasyPoints,
		15,
		"retrieved match one score",
	)

	checkPoints(
		scores[1].FantasyPoints,
		19,
		"retrieved match two score",
	)

	t.Log("Team fantasy score history successfully retrieved!")
	t.Log("Team score isolation correctly maintained!")

	scores, err = GetTeamFantasyScores(
		ctx, db, teamIDs[1],
	)

	requireNoError(err)

	if len(scores) != 2 {
		t.Fatal("expected two scores for team two")
	}

	checkPoints(
		scores[1].FantasyPoints,
		-3,
		"negative fantasy score",
	)

	t.Log("Negative team fantasy points correctly stored!")

	scores, err = GetTeamFantasyScores(
		ctx, db, teamIDs[3],
	)

	requireNoError(err)

	if len(scores) != 0 {
		t.Fatal("empty roster should not have stored scores")
	}

	t.Log("Empty rosters correctly excluded from batch scoring!")

	standings, err := GetLeagueStandings(
		ctx, db, leagueID,
	)

	requireNoError(err)

	if len(standings) != 4 {
		t.Fatalf(
			"expected four standings, got %d",
			len(standings),
		)
	}

	expectedRanks := []int64{1, 1, 3, 4}

	expectedStandingTeams := []int64{
		teamIDs[0],
		teamIDs[2],
		teamIDs[1],
		teamIDs[3],
	}

	expectedStandingPoints := []float64{
		34, 34, 13, 0,
	}

	for i, standing := range standings {
		if standing.Rank != expectedRanks[i] {
			t.Fatalf(
				"expected rank %d, got %d",
				expectedRanks[i],
				standing.Rank,
			)
		}

		if standing.TeamID != expectedStandingTeams[i] {
			t.Fatal("incorrect team ranking or ordering")
		}

		if standing.LeagueID != leagueID {
			t.Fatal("standings include another league")
		}

		checkPoints(
			standing.TotalPoints,
			expectedStandingPoints[i],
			"leaderboard points",
		)
	}

	t.Log("League standings correctly ranked!")
	t.Log("Tied teams correctly share the same rank!")
	t.Log("Teams without scores correctly appear in standings!")

	otherStandings, err := GetLeagueStandings(
		ctx, db, otherLeagueID,
	)

	requireNoError(err)

	if len(otherStandings) != 1 {
		t.Fatal("expected one team in the second league")
	}

	if otherStandings[0].TeamID != teamIDs[4] ||
		otherStandings[0].LeagueID != otherLeagueID ||
		otherStandings[0].Rank != 1 {
		t.Fatal("incorrect second league standings")
	}

	checkPoints(
		otherStandings[0].TotalPoints,
		0,
		"second league team points",
	)

	t.Log("League isolation correctly maintained!")

	_, err = CalculateAndSaveMatchTeamScores(
		ctx, db, matchOneID,
	)

	requireNoError(err)

	_, err = CalculateAndSaveMatchTeamScores(
		ctx, db, matchTwoID,
	)

	requireNoError(err)

	for i, teamID := range teamIDs {
		total, err := GetTeamTotalFantasyPoints(
			ctx, db, teamID,
		)

		requireNoError(err)

		checkPoints(
			total,
			expectedTotals[i],
			"recalculated accumulated points",
		)

		var count int64

		err = db.QueryRow(ctx, `
			SELECT COUNT(*)
			FROM team_fantasy_scores
			WHERE team_id = $1
		`, teamID).Scan(&count)

		requireNoError(err)

		expectedCount := int64(2)

		if i == 3 {
			expectedCount = 0
		}

		if count != expectedCount {
			t.Fatalf(
				"team %d: expected %d scores, got %d",
				i+1,
				expectedCount,
				count,
			)
		}
	}

	t.Log("Repeated batch scoring correctly prevents duplicates!")
	t.Log("All team scoring integration tests passed!")
}
