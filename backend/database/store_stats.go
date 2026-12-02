package database

import (
	"context"
	"errors"
)

// players performance in a match
type PlayerMatchStats struct {
	ID       int64
	MatchID  int64
	PlayerID int64
	Result   string
	GamesWon *int
}

// inserts or updates player match stats
func SavePlayerMatchStats(ctx context.Context, db rowQueryer, stats PlayerMatchStats) (int64, error) {
	if stats.MatchID <= 0 || stats.PlayerID <= 0 {
		return 0, errors.New("match ID and player ID are required")
	}

	if stats.Result != "win" && stats.Result != "loss" && stats.Result != "draw" {
		return 0, errors.New("invalid match result")
	}

	if stats.GamesWon != nil && *stats.GamesWon < 0 {
		return 0, errors.New("games won cannot be negative")
	}

	query := `
		INSERT INTO player_match_stats (match_id, player_id, result, games_won)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (match_id, player_id) DO UPDATE
		SET result = EXCLUDED.result,
		    games_won = COALESCE(EXCLUDED.games_won, player_match_stats.games_won),
			updated_at = CURRENT_TIMESTAMP
		RETURNING id;
	`

	var statsID int64
	err := db.QueryRow(ctx, query,
		stats.MatchID, stats.PlayerID, stats.Result, stats.GamesWon,
	).Scan(&statsID)
	return statsID, err
}
