
package database

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"
)

type TeamFantasyScore struct {
	ID            int64
	MatchID       int64
	TeamID        int64
	FantasyPoints float64
}

func GetTeamFantasyScores(ctx context.Context, db *pgxpool.Pool, teamID int64) ([]TeamFantasyScore, error) {

	if teamID <= 0 {
		return nil, errors.New("invalid team ID")
	}

	query := `
		SELECT
			id,
			match_id,
			team_id,
			fantasy_points
		FROM team_fantasy_scores
		WHERE team_id = $1
		ORDER BY match_id
	`

	rows, err := db.Query(ctx, query, teamID)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	scores := []TeamFantasyScore{}

	for rows.Next() {
		var score TeamFantasyScore

		err := rows.Scan(&score.ID, &score.MatchID, &score.TeamID, &score.FantasyPoints)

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
