package database

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strconv"
	"sync"
	"testing"
	"time"
)

func TestJoinPublicLeagueSerializesLastSpot(t *testing.T) {
	testDatabaseURL := os.Getenv("TEST_DATABASE_URL")
	if testDatabaseURL == "" {
		t.Skip("set TEST_DATABASE_URL to run the PostgreSQL concurrency test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := Connect(ctx, testDatabaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	var suffixBytes [16]byte
	if _, err := rand.Read(suffixBytes[:]); err != nil {
		t.Fatal(err)
	}
	prefix := "pbi10_join_" + hex.EncodeToString(suffixBytes[:])
	ownerID, firstID, secondID := prefix+"_owner", prefix+"_first", prefix+"_second"
	leagueName := fmt.Sprintf("PBI-10 concurrency %s", prefix)
	userIDs := []string{ownerID, firstID, secondID}
	createdUserIDs := make([]string, 0, len(userIDs))
	leagueCreated := false

	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cleanupCancel()
		if leagueCreated {
			if _, err := pool.Exec(
				cleanupCtx,
				`DELETE FROM leagues WHERE name = $1 AND owner_id = $2`,
				leagueName,
				ownerID,
			); err != nil {
				t.Errorf("clean up temporary league: %v", err)
			}
		}
		for _, userID := range createdUserIDs {
			if _, err := pool.Exec(
				cleanupCtx,
				`DELETE FROM users WHERE discord_id = $1`,
				userID,
			); err != nil {
				t.Errorf("clean up temporary user: %v", err)
			}
		}
	}()

	for _, userID := range userIDs {
		if _, err := pool.Exec(
			ctx,
			`INSERT INTO users (discord_id, username) VALUES ($1, $1)`,
			userID,
		); err != nil {
			t.Fatal(err)
		}
		createdUserIDs = append(createdUserIDs, userID)
	}

	store := NewLeagueStore(pool)
	createdLeague, err := store.CreateLeague(ctx, leagueName, 2, ownerID, false)
	if err != nil {
		t.Fatal(err)
	}
	leagueCreated = true
	leagueID, err := strconv.ParseInt(createdLeague.ID, 10, 64)
	if err != nil {
		t.Fatal(err)
	}

	var initialMemberCount int64
	if err := pool.QueryRow(
		ctx,
		`SELECT COUNT(*) FROM league_members WHERE league_id = $1`,
		leagueID,
	).Scan(&initialMemberCount); err != nil {
		t.Fatal(err)
	}
	if initialMemberCount != 1 {
		t.Fatalf("initial member count = %d, want creator as the only member", initialMemberCount)
	}

	type joinResult struct {
		league League
		err    error
	}
	start := make(chan struct{})
	ready := sync.WaitGroup{}
	ready.Add(2)
	results := make(chan joinResult, 2)
	for _, userID := range []string{firstID, secondID} {
		go func(userID string) {
			ready.Done()
			<-start
			league, err := store.JoinPublicLeague(ctx, leagueID, userID)
			results <- joinResult{league: league, err: err}
		}(userID)
	}
	ready.Wait()
	close(start)

	successes, full := 0, 0
	for range 2 {
		result := <-results
		switch {
		case result.err == nil:
			successes++
			if result.league.MemberCount != 2 {
				t.Errorf("successful join returned member count %d, want 2", result.league.MemberCount)
			}
		case errors.Is(result.err, ErrLeagueFull):
			full++
		default:
			t.Errorf("unexpected join result: %v", result.err)
		}
	}
	if successes != 1 || full != 1 {
		t.Fatalf("got %d successful joins and %d full results, want one of each", successes, full)
	}

	var finalMemberCount int64
	if err := pool.QueryRow(
		ctx,
		`SELECT COUNT(*) FROM league_members WHERE league_id = $1`,
		leagueID,
	).Scan(&finalMemberCount); err != nil {
		t.Fatal(err)
	}
	if finalMemberCount != 2 {
		t.Fatalf("final member count = %d, want 2", finalMemberCount)
	}
}
