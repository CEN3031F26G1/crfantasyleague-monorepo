package database

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

type teamScoreFixture struct {
	t                 *testing.T
	ctx               context.Context
	db                *pgxpool.Pool
	id                string
	userIDs           []string
	playerIDs         []int64
	playerExternalIDs []string
	matchExternalIDs  []string
}

func newTeamScoreFixture(
	t *testing.T,
	userCount int,
	playerCount int,
	matchCount int,
) *teamScoreFixture {

	t.Helper()

	_ = godotenv.Load("../.env")

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		t.Fatal("DATABASE_URL is not set")
	}

	ctx, cancel := context.WithTimeout(
		context.Background(), 60*time.Second,
	)

	t.Cleanup(cancel)

	db, err := Connect(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(db.Close)

	f := &teamScoreFixture{
		t:                 t,
		ctx:               ctx,
		db:                db,
		id:                fmt.Sprintf("pbi13-test-%d", time.Now().UnixNano()),
		userIDs:           make([]string, userCount),
		playerIDs:         make([]int64, playerCount),
		playerExternalIDs: make([]string, playerCount),
		matchExternalIDs:  make([]string, matchCount),
	}

	groups := []struct {
		label string
		ids   []string
	}{
		{"user", f.userIDs},
		{"player", f.playerExternalIDs},
		{"match", f.matchExternalIDs},
	}

	for _, group := range groups {
		for i := range group.ids {
			group.ids[i] = fmt.Sprintf(
				"%s-%s-%d", f.id, group.label, i+1,
			)
		}
	}

	t.Cleanup(f.cleanup)

	for _, userID := range f.userIDs {
		f.requireNoError(
			SaveDiscordUser(
				ctx, db, userID, userID,
				"Temporary Test User", "",
			),
		)
	}

	for i, externalID := range f.playerExternalIDs {
		err := db.QueryRow(ctx, `
			INSERT INTO players (
				external_id, name, image_url
			)
			VALUES ($1, $2, $3)
			RETURNING id
		`,
			externalID,
			fmt.Sprintf("Test Player %d", i+1),
			"https://example.com/player.png",
		).Scan(&f.playerIDs[i])

		f.requireNoError(err)
	}

	return f
}

func (f *teamScoreFixture) cleanup() {
	ctx, cancel := context.WithTimeout(
		context.Background(), 10*time.Second,
	)
	defer cancel()

	operations := []struct {
		query string
		ids   []string
	}{
		{
			`DELETE FROM matches
			WHERE external_id = ANY($1::text[])`,
			f.matchExternalIDs,
		},
		{
			`DELETE FROM leagues
			WHERE owner_id = ANY($1::text[])`,
			f.userIDs,
		},
		{
			`DELETE FROM players
			WHERE external_id = ANY($1::text[])`,
			f.playerExternalIDs,
		},
		{
			`DELETE FROM users
			WHERE discord_id = ANY($1::text[])`,
			f.userIDs,
		},
	}

	for _, operation := range operations {
		_, err := f.db.Exec(
			ctx, operation.query, operation.ids,
		)

		if err != nil {
			f.t.Errorf("test cleanup failed: %v", err)
		}
	}
}

func (f *teamScoreFixture) requireNoError(err error) {
	f.t.Helper()

	if err != nil {
		f.t.Fatal(err)
	}
}

func (f *teamScoreFixture) requireError(
	err error,
	message string,
) {
	f.t.Helper()

	if err == nil {
		f.t.Fatal(message)
	}
}

func (f *teamScoreFixture) requireExactError(
	err error,
	expected string,
) {
	f.t.Helper()

	if err == nil || err.Error() != expected {
		f.t.Fatalf(
			"expected error %q, got %v",
			expected, err,
		)
	}
}

func (f *teamScoreFixture) checkPoints(
	actual float64,
	expected float64,
	message string,
) {
	f.t.Helper()

	if actual != expected {
		f.t.Fatalf(
			"%s: expected %.2f, got %.2f",
			message, expected, actual,
		)
	}
}

func (f *teamScoreFixture) createLeague(
	suffix string,
	ownerID string,
	members []string,
) int64 {

	f.t.Helper()

	var leagueID int64

	err := f.db.QueryRow(f.ctx, `
		INSERT INTO leagues (name, owner_id, max_members)
		VALUES ($1, $2, $3)
		RETURNING id
	`, f.id+suffix, ownerID, 10).Scan(&leagueID)

	f.requireNoError(err)

	for _, userID := range members {
		_, err := f.db.Exec(f.ctx, `
			INSERT INTO league_members (league_id, user_id)
			VALUES ($1, $2)
		`, leagueID, userID)

		f.requireNoError(err)
	}

	return leagueID
}

func (f *teamScoreFixture) createTeam(
	name string,
	ownerID string,
	leagueID int64,
	players []int64,
) int64 {

	f.t.Helper()

	team := FantasyTeam{
		Name:     name,
		OwnerID:  ownerID,
		LeagueID: leagueID,
	}

	var teamID int64
	var err error

	if len(players) == 0 {
		teamID, err = SaveFantasyTeam(
			f.ctx, f.db, team,
		)
	} else {
		teamID, err = SaveCompletedFantasyTeam(
			f.ctx, f.db, team, players,
		)
	}

	f.requireNoError(err)

	return teamID
}

func (f *teamScoreFixture) saveMatch(
	index int,
	status string,
) int64 {

	f.t.Helper()

	matchID, err := SaveMatch(f.ctx, f.db, Match{
		ExternalID:     f.matchExternalIDs[index],
		TournamentName: "Test Tournament",
		Status:         status,
	})

	f.requireNoError(err)

	return matchID
}

func (f *teamScoreFixture) captureRosters(matchID int64) {
	f.t.Helper()

	f.requireNoError(
		CaptureMatchRosters(f.ctx, f.db, matchID),
	)
}

func teamScoreTestRules() ScoringRules {
	return ScoringRules{
		WinPoints:            10,
		LossPoints:           0,
		DrawPoints:           3,
		TowerDestroyedPoints: 2,
		TowerLostPoints:      -1,
	}
}

func (f *teamScoreFixture) saveStats(
	stats ...PlayerMatchStats,
) {
	f.t.Helper()

	for _, stat := range stats {
		_, err := SavePlayerMatchStats(
			f.ctx, f.db, stat,
		)

		f.requireNoError(err)
	}
}

func (f *teamScoreFixture) scorePlayer(
	matchID int64,
	playerID int64,
) {
	f.t.Helper()

	_, err := CalculateAndSavePlayerScore(
		f.ctx,
		f.db,
		matchID,
		playerID,
		teamScoreTestRules(),
	)

	f.requireNoError(err)
}

func (f *teamScoreFixture) scorePlayers(
	stats ...PlayerMatchStats,
) {
	f.t.Helper()

	for _, stat := range stats {
		f.scorePlayer(stat.MatchID, stat.PlayerID)
	}
}

func (f *teamScoreFixture) checkTeamScore(
	matchID int64,
	teamID int64,
	expected float64,
) {
	f.t.Helper()

	points, err := CalculateAndSaveTeamScore(
		f.ctx, f.db, matchID, teamID,
	)

	f.requireNoError(err)

	f.checkPoints(
		points, expected, "calculated team score",
	)
}

func (f *teamScoreFixture) scoreAllTeams(
	matchID int64,
) int64 {
	f.t.Helper()

	count, err := CalculateAndSaveMatchTeamScores(
		f.ctx, f.db, matchID,
	)

	f.requireNoError(err)

	return count
}

func (f *teamScoreFixture) checkTotal(
	teamID int64,
	expected float64,
) {
	f.t.Helper()

	total, err := GetTeamTotalFantasyPoints(
		f.ctx, f.db, teamID,
	)

	f.requireNoError(err)

	f.checkPoints(
		total, expected, "accumulated team points",
	)
}

func (f *teamScoreFixture) checkTotals(
	teamIDs []int64,
	expected []float64,
) {
	f.t.Helper()

	for i, teamID := range teamIDs {
		f.checkTotal(teamID, expected[i])
	}
}

func (f *teamScoreFixture) checkHistory(
	teamID int64,
	matchIDs []int64,
	expected []float64,
) {
	f.t.Helper()

	scores, err := GetTeamFantasyScores(
		f.ctx, f.db, teamID,
	)

	f.requireNoError(err)

	if len(scores) != len(matchIDs) {
		f.t.Fatalf(
			"expected %d scores, got %d",
			len(matchIDs), len(scores),
		)
	}

	for i, score := range scores {
		if score.ID <= 0 ||
			score.TeamID != teamID ||
			score.MatchID != matchIDs[i] {

			f.t.Fatalf(
				"unexpected score record: %+v",
				score,
			)
		}

		f.checkPoints(
			score.FantasyPoints,
			expected[i],
			"retrieved match score",
		)
	}
}

func (f *teamScoreFixture) checkCount(
	expected int64,
	query string,
	args ...any,
) {
	f.t.Helper()

	var count int64

	err := f.db.QueryRow(
		f.ctx, query, args...,
	).Scan(&count)

	f.requireNoError(err)

	if count != expected {
		f.t.Fatalf(
			"expected %d records, got %d",
			expected, count,
		)
	}
}

func (f *teamScoreFixture) checkStandings(
	leagueID int64,
	teamIDs []int64,
	ranks []int64,
	expected []float64,
) {
	f.t.Helper()

	standings, err := GetLeagueStandings(
		f.ctx, f.db, leagueID,
	)

	f.requireNoError(err)

	if len(standings) != len(teamIDs) {
		f.t.Fatalf(
			"expected %d standings, got %d",
			len(teamIDs), len(standings),
		)
	}

	for i, standing := range standings {
		if standing.Rank != ranks[i] ||
			standing.TeamID != teamIDs[i] ||
			standing.LeagueID != leagueID {

			f.t.Fatalf(
				"unexpected standing: %+v",
				standing,
			)
		}

		f.checkPoints(
			standing.TotalPoints,
			expected[i],
			"leaderboard points",
		)
	}
}
