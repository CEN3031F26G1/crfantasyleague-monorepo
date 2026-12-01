package database

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"sort"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/joho/godotenv"
)

func TestSaveRoster(t *testing.T) {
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
		"pbi09-roster-test-%d",
		time.Now().UnixNano(),
	)

	var leagueID int64

	
	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(
			context.Background(),
			5*time.Second,
		)
		defer cleanupCancel()

		_, err := db.Exec(cleanupCtx, `
			DELETE FROM leagues
			WHERE id = $1
		`, leagueID)

		if err != nil {
			t.Errorf("league cleanup failed: %v", err)
		}

		_, err = db.Exec(cleanupCtx, `
			DELETE FROM players
			WHERE external_id IN ($1, $2, $3)
		`,
			testID+"-1",
			testID+"-2",
			testID+"-3",
		)

		if err != nil {
			t.Errorf("player cleanup failed: %v", err)
		}

		_, err = db.Exec(cleanupCtx, `
			DELETE FROM users
			WHERE discord_id = $1
		`, testID)

		if err != nil {
			t.Errorf("user cleanup failed: %v", err)
		}
	}()

	// Create a temporary user.
	err = SaveDiscordUser(
		ctx,
		db,
		testID,
		testID,
		"Temporary Test User",
		"",
	)

	if err != nil {
		t.Fatal(err)
	}

	// Create a temporary league.
	err = db.QueryRow(ctx, `
		INSERT INTO leagues (
			name,
			owner_id,
			max_members
		)
		VALUES ($1, $2, $3)
		RETURNING id
	`,
		"Test League",
		testID,
		10,
	).Scan(&leagueID)

	if err != nil {
		t.Fatal(err)
	}

	// Add the temporary user to the league.
	_, err = db.Exec(ctx, `
		INSERT INTO league_members (
			league_id,
			user_id
		)
		VALUES ($1, $2)
	`, leagueID, testID)

	if err != nil {
		t.Fatal(err)
	}

	// Create three temporary professional players.
	playerIDs := make([]int64, 3)

	for i := range playerIDs {
		externalID := fmt.Sprintf(
			"%s-%d",
			testID,
			i+1,
		)

		name := fmt.Sprintf(
			"Test Player %d",
			i+1,
		)

		err = db.QueryRow(ctx, `
			INSERT INTO players (
				external_id,
				name,
				country,
				country_code,
				qualification,
				route,
				bio,
				image_url,
				source_url,
				image_source_url
			)
			VALUES (
				$1, $2, '', '', '', '',
				'', $3, '', ''
			)
			RETURNING id
		`,
			externalID,
			name,
			"https://example.com/test-player.png",
		).Scan(&playerIDs[i])

		if err != nil {
			t.Fatal(err)
		}
	}

	
	team := FantasyTeam{
		Name:     "Test Fantasy Team",
		OwnerID:  testID,
		LeagueID: leagueID,
	}

	
	const missingPlayerID int64 = 9223372036854775807

	var playerExists bool

	err = db.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM players
			WHERE id = $1
		)
	`, missingPlayerID).Scan(&playerExists)

	if err != nil {
		t.Fatal(err)
	}

	if playerExists {
		t.Fatal("expected test player ID to be unused")
	}

	
	_, err = SaveCompletedFantasyTeam(
		ctx,
		db,
		team,
		[]int64{
			playerIDs[0],
			missingPlayerID,
		},
	)

	if err == nil {
		t.Fatal("expected completed team creation to fail")
	}

	
	var pgErr *pgconn.PgError

	if !errors.As(err, &pgErr) || pgErr.Code != "23503" {
		t.Fatalf("expected foreign key violation, got: %v", err)
	}

	
	var teamCount int

	err = db.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM fantasy_teams
		WHERE owner_id = $1
			AND league_id = $2
	`, testID, leagueID).Scan(&teamCount)

	if err != nil {
		t.Fatal(err)
	}

	if teamCount != 0 {
		t.Fatalf(
			"failed roster save left %d teams behind",
			teamCount,
		)
	}

	t.Log("Failed initial roster save correctly rolled back team creation!")

	
	initialRoster := []int64{
		playerIDs[0],
		playerIDs[1],
	}

	teamID, err := SaveCompletedFantasyTeam(
		ctx,
		db,
		team,
		initialRoster,
	)

	if err != nil {
		t.Fatal(err)
	}

	// Helper function to verify stored roster entries.
	checkRoster := func(expected []int64) {
		t.Helper()

		var actual []int64

		err := db.QueryRow(ctx, `
			SELECT COALESCE(
				array_agg(player_id ORDER BY player_id),
				ARRAY[]::bigint[]
			)
			FROM roster_entries
			WHERE team_id = $1
		`, teamID).Scan(&actual)

		if err != nil {
			t.Fatal(err)
		}

		expectedIDs := append([]int64{}, expected...)

		sort.Slice(expectedIDs, func(i, j int) bool {
			return expectedIDs[i] < expectedIDs[j]
		})

		if !reflect.DeepEqual(actual, expectedIDs) {
			t.Fatalf(
				"expected roster %v, got %v",
				expectedIDs,
				actual,
			)
		}
	}

	
	var savedTeam FantasyTeam

	err = db.QueryRow(ctx, `
		SELECT id, name, owner_id, league_id
		FROM fantasy_teams
		WHERE id = $1
	`, teamID).Scan(
		&savedTeam.ID,
		&savedTeam.Name,
		&savedTeam.OwnerID,
		&savedTeam.LeagueID,
	)

	if err != nil {
		t.Fatal(err)
	}

	team.ID = teamID

	if savedTeam != team {
		t.Fatalf(
			"expected team %+v, got %+v",
			team,
			savedTeam,
		)
	}

	checkRoster(initialRoster)

	t.Log("Completed fantasy team successfully saved!")
	t.Log("Atomic team creation successfully persisted the roster!")

	
	updatedTeam := team
	updatedTeam.Name = "Updated Test Team"

	_, err = SaveCompletedFantasyTeam(
		ctx,
		db,
		updatedTeam,
		[]int64{
			playerIDs[2],
			missingPlayerID,
		},
	)

	if err == nil {
		t.Fatal("expected atomic team update to fail")
	}

	if !errors.As(err, &pgErr) || pgErr.Code != "23503" {
		t.Fatalf("expected foreign key violation, got: %v", err)
	}

	var savedTeamName string

	err = db.QueryRow(ctx, `
		SELECT name
		FROM fantasy_teams
		WHERE id = $1
	`, teamID).Scan(&savedTeamName)

	if err != nil {
		t.Fatal(err)
	}

	if savedTeamName != team.Name {
		t.Fatal("failed update changed the existing team name")
	}

	checkRoster(initialRoster)

	t.Log("Failed atomic update preserved the existing team and roster!")

	
	err = SaveRoster(
		ctx,
		db,
		teamID,
		testID,
		initialRoster,
	)

	if err != nil {
		t.Fatal(err)
	}

	checkRoster(initialRoster)

	t.Log("Fantasy roster successfully saved!")

	
	updatedRoster := []int64{
		playerIDs[0],
		playerIDs[2],
	}

	err = SaveRoster(
		ctx,
		db,
		teamID,
		testID,
		updatedRoster,
	)

	if err != nil {
		t.Fatal(err)
	}

	checkRoster(updatedRoster)

	t.Log("Fantasy roster successfully updated!")

	// Test 6: Reject duplicate players.
	err = SaveRoster(
		ctx,
		db,
		teamID,
		testID,
		[]int64{
			playerIDs[0],
			playerIDs[0],
		},
	)

	if err == nil {
		t.Fatal("expected duplicate players to be rejected")
	}

	checkRoster(updatedRoster)

	t.Log("Duplicate players correctly rejected!")

	// Test 7: Reject unauthorized roster updates.
	err = SaveRoster(
		ctx,
		db,
		teamID,
		"different-owner",
		initialRoster,
	)

	if err == nil {
		t.Fatal("expected unauthorized roster update to fail")
	}

	checkRoster(updatedRoster)

	t.Log("Unauthorized roster update correctly rejected!")

	// Test 8: Verify independent roster transaction rollback.
	err = SaveRoster(
		ctx,
		db,
		teamID,
		testID,
		[]int64{
			playerIDs[1],
			missingPlayerID,
		},
	)

	if err == nil {
		t.Fatal("expected invalid player insertion to fail")
	}

	checkRoster(updatedRoster)

	t.Log("Transaction rollback successfully preserved the roster!")

	
	savedRoster, err := GetRoster(
		ctx,
		db,
		teamID,
		testID,
	)

	if err != nil {
		t.Fatal(err)
	}

	if len(savedRoster) != len(updatedRoster) {
		t.Fatalf(
			"expected %d players, got %d",
			len(updatedRoster),
			len(savedRoster),
		)
	}

	retrievedIDs := make([]int64, 0, len(savedRoster))

	for _, player := range savedRoster {
		retrievedIDs = append(
			retrievedIDs,
			player.ID,
		)
	}

	sort.Slice(retrievedIDs, func(i, j int) bool {
		return retrievedIDs[i] < retrievedIDs[j]
	})

	expectedIDs := append([]int64{}, updatedRoster...)

	sort.Slice(expectedIDs, func(i, j int) bool {
		return expectedIDs[i] < expectedIDs[j]
	})

	if !reflect.DeepEqual(retrievedIDs, expectedIDs) {
		t.Fatalf(
			"expected roster %v, got %v",
			expectedIDs,
			retrievedIDs,
		)
	}

	t.Log("Fantasy roster successfully retrieved!")

	
	unauthorizedRoster, err := GetRoster(
		ctx,
		db,
		teamID,
		testID+"-other",
	)

	if err != nil {
		t.Fatal(err)
	}

	if len(unauthorizedRoster) != 0 {
		t.Fatal("another user was able to retrieve the roster")
	}

	t.Log("Unauthorized roster retrieval correctly prevented!")

	
	_, err = db.Exec(ctx, `
		UPDATE players
		SET image_url = NULL
		WHERE id = $1
	`, playerIDs[0])

	if err != nil {
		t.Fatal(err)
	}

	rosterWithMissingFields, err := GetRoster(
		ctx,
		db,
		teamID,
		testID,
	)

	if err != nil {
		t.Fatal(err)
	}

	found := false

	for _, player := range rosterWithMissingFields {
		if player.ID == playerIDs[0] {
			found = true

			if player.ImageURL != "" {
				t.Fatal("expected NULL image URL to return an empty string")
			}
		}
	}

	if !found {
		t.Fatal("player with missing profile information was not returned")
	}

	t.Log("Roster with missing profile information successfully retrieved!")
}