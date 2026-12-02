package database

import (
	"context"
	"errors"
	"math"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func CalculateAndSavePlayerScore(ctx context.Context, db *pgxpool.Pool,
	matchID int64,
	playerID int64,
	rules ScoringRules,
) (float64, error) {

	if matchID <= 0 {
		return 0, errors.New("invalid match ID")
	}

	if playerID <= 0 {
		return 0, errors.New("invalid player ID")
	}

	tx, err := db.Begin(ctx)
	if err != nil {
		return 0, err
	}

	defer tx.Rollback(ctx)

	points, err := calculateAndSavePlayerScore(ctx, tx, matchID, playerID, rules)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return points, nil
}

func calculateAndSavePlayerScore(ctx context.Context, tx pgx.Tx, matchID, playerID int64, rules ScoringRules) (float64, error) {
	var status string

	err := tx.QueryRow(ctx, `
		SELECT status
		FROM matches
		WHERE id = $1
		FOR SHARE
	`, matchID).Scan(&status)

	if err != nil {
		return 0, err
	}

	if status != "completed" {
		return 0, errors.New("match is not completed")
	}

	stats := PlayerMatchStats{
		MatchID:  matchID,
		PlayerID: playerID,
	}

	err = tx.QueryRow(ctx, `
		SELECT result
		FROM player_match_stats
		WHERE match_id = $1 AND player_id = $2
		FOR UPDATE
	`, matchID, playerID).Scan(&stats.Result)

	if err != nil {
		return 0, err
	}

	// Calculate fantasy points.
	points, err := CalculateFantasyPoints(stats, rules)

	if err != nil {
		return 0, err
	}

	if math.IsNaN(points) || math.IsInf(points, 0) ||
		math.Abs(points) > 99999999.99 {
		return 0, errors.New("fantasy points out of range")
	}

	query := `
		INSERT INTO player_fantasy_scores (
			match_id,
			player_id,
			fantasy_points
		)
		VALUES ($1, $2, $3)
		ON CONFLICT (match_id, player_id)
		DO UPDATE SET
			fantasy_points = EXCLUDED.fantasy_points,
			calculated_at = CURRENT_TIMESTAMP
	`

	_, err = tx.Exec(
		ctx,
		query,
		matchID,
		playerID,
		points,
	)

	if err != nil {
		return 0, err
	}

	return points, nil
}
