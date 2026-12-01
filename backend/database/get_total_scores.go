package database

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"
)

func GetPlayerTotalFantasyPoints(ctx context.Context, db *pgxpool.Pool,
	playerID int64,
) (float64, error) {

	if playerID <= 0 {
		return 0, errors.New("invalid player ID")
	}

	query := `
		SELECT COALESCE(SUM(fantasy_points), 0)
		FROM player_fantasy_scores
		WHERE player_id = $1
	`

	var totalPoints float64

	err := db.QueryRow(
		ctx,
		query,
		playerID,
	).Scan(&totalPoints)

	if err != nil {
		return 0, err
	}

	return totalPoints, nil
}
