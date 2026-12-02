package database

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func validateRosterPlayers(playerIDs []int64) error {
	if len(playerIDs) == 0 {
		return errors.New("roster cannot be empty")
	}

	seen := make(map[int64]bool)

	for _, playerID := range playerIDs {
		if playerID <= 0 {
			return errors.New("invalid player ID in roster")
		}

		if seen[playerID] {
			return errors.New("duplicate player ID in roster")
		}

		seen[playerID] = true
	}

	return nil
}

func replaceRosterTx(
	ctx context.Context,
	tx pgx.Tx,
	teamID int64,
	ownerID string,
	playerIDs []int64,
) error {

	var savedTeamID int64

	err := tx.QueryRow(ctx, `
		SELECT id
		FROM fantasy_teams
		WHERE id = $1 AND owner_id = $2
		FOR UPDATE
	`, teamID, ownerID).Scan(&savedTeamID)

	if err != nil {
		return err
	}

	_, err = tx.Exec(ctx, `
		DELETE FROM roster_entries
		WHERE team_id = $1
	`, teamID)

	if err != nil {
		return err
	}

	for _, playerID := range playerIDs {
		_, err := tx.Exec(ctx, `
			INSERT INTO roster_entries (team_id, player_id)
			VALUES ($1, $2)
		`, teamID, playerID)

		if err != nil {
			return err
		}
	}

	_, err = tx.Exec(ctx, `
		UPDATE fantasy_teams
		SET updated_at = CURRENT_TIMESTAMP
		WHERE id = $1
	`, teamID)

	return err
}

func SaveRoster(ctx context.Context, db *pgxpool.Pool, teamID int64, ownerID string, playerIDs []int64) error {
	if teamID <= 0 {
		return errors.New("Invalid team ID")
	}

	if strings.TrimSpace(ownerID) == "" {
		return errors.New("Owner ID is required")
	}

	if err := validateRosterPlayers(playerIDs); err != nil {
		return err
	}

	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if err := replaceRosterTx(ctx, tx, teamID, ownerID, playerIDs); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
