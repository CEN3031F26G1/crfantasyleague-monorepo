
package database

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"
)

func CalculateAndSaveMatchTeamScores(
	ctx context.Context,
	db *pgxpool.Pool,
	matchID int64,
) (int64, error) {

	if matchID <= 0 {
		return 0, errors.New("invalid match ID")
	}

	tx, err := db.Begin(ctx)
	if err != nil {
		return 0, err
	}

	defer tx.Rollback(ctx)

	if err := validateTeamScoringMatch(
		ctx, tx, matchID,
	); err != nil {
		return 0, err
	}

	result, err := tx.Exec(ctx, `
		INSERT INTO team_fantasy_scores (
			match_id,
			team_id,
			fantasy_points
		)
		SELECT
			$1,
			r.team_id,
			COALESCE(SUM(s.fantasy_points), 0)
		FROM match_roster_entries AS r
		LEFT JOIN player_fantasy_scores AS s
			ON r.player_id = s.player_id
			AND s.match_id = r.match_id
		WHERE r.match_id = $1
		GROUP BY r.team_id
		ON CONFLICT (match_id, team_id)
		DO UPDATE SET
			fantasy_points = EXCLUDED.fantasy_points,
			calculated_at = CURRENT_TIMESTAMP
	`, matchID)

	if err != nil {
		return 0, err
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}

	return result.RowsAffected(), nil
}
