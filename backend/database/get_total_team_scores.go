package database

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"
)

func GetTeamTotalFantasyPoints(ctx context.Context, db *pgxpool.Pool, teamID int64) (float64, error) {

	if teamID <= 0 {
		return 0, errors.New("invalid team ID")
	}

	query := `
		SELECT COALESCE(SUM(fantasy_points), 0)
		FROM team_fantasy_scores
		WHERE team_id = $1
	`

	var totalPoints float64

	err := db.QueryRow(ctx, query, teamID).Scan(&totalPoints)

	if err != nil {
		return 0, err
	}

	return totalPoints, nil
}
