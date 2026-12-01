package database

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/joho/godotenv"
)

func TestSaveFantasyTeam(t *testing.T) {
	//load database
	_ = godotenv.Load("../.env")

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		t.Fatal("DATABASE_URL is required")
	}

	ctx, cancel := context.WithTimeout(
		context.Background(), 30*time.Second,
	)
	defer cancel()

	db, err := Connect(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	//create a unique temp user ID.
	testID := fmt.Sprintf("pbi09-test-%d", time.Now().UnixNano())

	var leagueID int64

	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(
			context.Background(), 5*time.Second,
		)
		defer cleanupCancel()

		if leagueID > 0 {
			if _, err := db.Exec(
				cleanupCtx,
				"DELETE FROM leagues WHERE id = $1",
				leagueID,
			); err != nil {
				t.Errorf("Failed to clean up league: %v", err)
			}
		}

		if _, err := db.Exec(
			cleanupCtx,
			"DELETE FROM users WHERE discord_id = $1",
			testID,
		); err != nil {
			t.Errorf("Failed to clean up user: %v", err)
		}
	}()

	err = SaveDiscordUser(
		ctx,
		db,
		testID,
		"test_user",
		"Temporary Test User",
		"",
	)
	if err != nil {
		t.Fatal(err)
	}

	//create a temp league
	err = db.QueryRow(ctx, `
		INSERT INTO leagues (
			name,
			owner_id,
			max_members
		)
		VALUES ($1, $2, $3)
		RETURNING id
	`, "Test League", testID, 10).Scan(&leagueID)

	if err != nil {
		t.Fatal(err)
	}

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

	teamID, err := SaveFantasyTeam(ctx, db, FantasyTeam{
		Name:     "Test Fantasy Team",
		OwnerID:  testID,
		LeagueID: leagueID,
	})
	if err != nil {
		t.Fatal(err)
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

	//verify team was saved
	wantTeam := FantasyTeam{
		ID:       teamID,
		Name:     "Test Fantasy Team",
		OwnerID:  testID,
		LeagueID: leagueID,
	}

	if savedTeam != wantTeam {
		t.Fatalf("Got team %+v, want %+v", savedTeam, wantTeam)
	}

	t.Log("Fantasy team successfully saved!")

	updatedTeamID, err := SaveFantasyTeam(ctx, db, FantasyTeam{
		Name:     "Updated Fantasy Team",
		OwnerID:  testID,
		LeagueID: leagueID,
	})
	if err != nil {
		t.Fatal(err)
	}

	//verify that the update did not create another team
	if updatedTeamID != teamID {
		t.Fatal("Update created a duplicate fantasy team")
	}

	var updatedName string

	err = db.QueryRow(ctx, `
		SELECT name
		FROM fantasy_teams
		WHERE id = $1
	`, teamID).Scan(&updatedName)

	if err != nil {
		t.Fatal(err)
	}

	if updatedName != "Updated Fantasy Team" {
		t.Fatal("Fantasy team name was not updated correctly")
	}

	var teamCount int

	err = db.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM fantasy_teams
		WHERE owner_id = $1 AND league_id = $2
	`, testID, leagueID).Scan(&teamCount)

	if err != nil {
		t.Fatal(err)
	}

	if teamCount != 1 {
		t.Fatalf("Expected 1 fantasy team, got %d", teamCount)
	}

	t.Log("Fantasy team successfully updated without duplicates!")

	teams, err := GetFantasyTeams(ctx, db, testID)
	if err != nil {
		t.Fatal(err)
	}

	if len(teams) != 1 {
		t.Fatalf("Expected 1 fantasy team, got %d", len(teams))
	}

	expectedTeam := FantasyTeam{
		ID:       teamID,
		Name:     "Updated Fantasy Team",
		OwnerID:  testID,
		LeagueID: leagueID,
	}

	if teams[0] != expectedTeam {
		t.Fatalf("Got team %+v, want %+v", teams[0], expectedTeam)
	}

	t.Log("Fantasy team successfully retrieved!")

	otherTeams, err := GetFantasyTeams(ctx, db, testID+"-other")
	if err != nil {
		t.Fatal(err)
	}

	if len(otherTeams) != 0 {
		t.Fatal("Returned teams belonging to another user")
	}

	t.Log("Fantasy team ownership filtering successfully verified!")
}
