package database

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func validateTeamScoringMatch(
	ctx context.Context,
	tx pgx.Tx,
	matchID int64,
) error {

	var status string

	err := tx.QueryRow(ctx, `
		SELECT status
		FROM matches
		WHERE id = $1
		FOR UPDATE
	`, matchID).Scan(&status)

	if err != nil {
		return err
	}

	if status != "completed" {
		return errors.New("match is not completed")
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

	if !snapshotExists {
		return errors.New("match roster snapshot is missing")
	}

	var statsCount int64
	var missingScores int64

	err = tx.QueryRow(ctx, `
		SELECT
			COUNT(*),
			COUNT(*) FILTER (WHERE s.id IS NULL)
		FROM player_match_stats AS ms
		LEFT JOIN player_fantasy_scores AS s
			ON ms.match_id = s.match_id
			AND ms.player_id = s.player_id
		WHERE ms.match_id = $1
	`, matchID).Scan(
		&statsCount,
		&missingScores,
	)

	if err != nil {
		return err
	}

	if statsCount == 0 {
		return errors.New("match statistics are missing")
	}

	if missingScores > 0 {
		return errors.New("player fantasy scores are incomplete")
	}

	return nil
}

func CalculateAndSaveTeamScore(
	ctx context.Context,
	db *pgxpool.Pool,
	matchID int64,
	teamID int64,
) (float64, error) {

	if matchID <= 0 {
		return 0, errors.New("invalid match ID")
	}

	if teamID <= 0 {
		return 0, errors.New("invalid team ID")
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

	query := `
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
			AND r.team_id = $2
		GROUP BY r.team_id
		ON CONFLICT (match_id, team_id)
		DO UPDATE SET
			fantasy_points = EXCLUDED.fantasy_points,
			calculated_at = CURRENT_TIMESTAMP
		RETURNING fantasy_points
	`

	var points float64

	err = tx.QueryRow(
		ctx,
		query,
		matchID,
		teamID,
	).Scan(&points)

	if errors.Is(err, pgx.ErrNoRows) {
		return 0, errors.New(
			"team was not included in the match roster snapshot",
		)
	}

	if err != nil {
		return 0, err
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}

	return points, nil
}
