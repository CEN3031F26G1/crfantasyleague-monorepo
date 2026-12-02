package database

import (
	"context"
	_ "embed"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed db_migrate/match_results.sql
var matchResultSchema string

// EnsureMatchResultSchema upgrades existing Compose volumes before loading results.
func EnsureMatchResultSchema(ctx context.Context, db *pgxpool.Pool) error {
	var ready bool
	err := db.QueryRow(ctx, `
		SELECT COUNT(*) FILTER (WHERE attname = 'games_won') = 1
			AND COUNT(*) FILTER (WHERE attnotnull OR atthasdef) = 0
		FROM pg_attribute
		WHERE attrelid = 'player_match_stats'::regclass
			AND NOT attisdropped
			AND attname IN ('games_won', 'towers_destroyed', 'towers_lost')
	`).Scan(&ready)
	if err != nil {
		return fmt.Errorf("check match-result schema: %w", err)
	}
	if ready {
		return nil
	}
	if _, err := db.Exec(ctx, matchResultSchema); err != nil {
		return fmt.Errorf("upgrade match-result schema: %w", err)
	}
	return nil
}
