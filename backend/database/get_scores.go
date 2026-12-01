package database

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"
)

type PlayerFantasyScore struct {
	ID            int64
	MatchID       int64
	PlayerID      int64
	FantasyPoints float64
}

func GetPlayerFantasyScores(ctx context.Context, db *pgxpool.Pool, playerID int64) ([]PlayerFantasyScore, error) {

	if playerID <= 0 {
		return nil, errors.New("invalid player ID")
	}

	query := `
		SELECT
			id,
			match_id,
			player_id,
			fantasy_points
		FROM player_fantasy_scores
		WHERE player_id = $1
		ORDER BY match_id
	`

	rows, err := db.Query(ctx, query, playerID)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	scores := []PlayerFantasyScore{}

	for rows.Next() {
		var score PlayerFantasyScore

		err := rows.Scan(
			&score.ID,
			&score.MatchID,
			&score.PlayerID,
			&score.FantasyPoints,
		)

		if err != nil {
			return nil, err
		}

		scores = append(scores, score)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return scores, nil
}
