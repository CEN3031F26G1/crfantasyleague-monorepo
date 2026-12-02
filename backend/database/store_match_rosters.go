package database

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"
)

func CaptureMatchRosters(
	ctx context.Context,
	db *pgxpool.Pool,
	matchID int64,
) error {

	if matchID <= 0 {
		return errors.New("invalid match ID")
	}

	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}

	defer tx.Rollback(ctx)

	var status string

	err = tx.QueryRow(ctx, `
		SELECT status
		FROM matches
		WHERE id = $1
		FOR UPDATE
	`, matchID).Scan(&status)

	if err != nil {
		return err
	}

	var snapshotExists bool

	err = tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM match_roster
			WHERE match_id = $1
		)
	`, matchID).Scan(&snapshotExists)

	if err != nil {
		return err
	}

	if snapshotExists {
		return tx.Commit(ctx)
	}

	if status == "completed" {
		return errors.New("cannot capture rosters for a completed match")
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO match_roster (match_id)
		VALUES ($1)
	`, matchID)

	if err != nil {
		return err
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO match_roster_entries (
			match_id,
			team_id,
			player_id
		)
		SELECT
			$1,
			team_id,
			player_id
		FROM roster_entries
	`, matchID)

	if err != nil {
		return err
	}

	return tx.Commit(ctx)
}
