package database

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"
)

type LeagueStanding struct {
	Rank        int64
	TeamID      int64
	TeamName    string
	OwnerID     string
	LeagueID    int64
	TotalPoints float64
}

func GetLeagueStandings(ctx context.Context, db *pgxpool.Pool, leagueID int64) ([]LeagueStanding, error) {

	if leagueID <= 0 {
		return nil, errors.New("invalid league ID")
	}

	query := `
		SELECT
			RANK() OVER (
				ORDER BY COALESCE(SUM(s.fantasy_points), 0) DESC
			),
			t.id,
			t.name,
			t.owner_id,
			t.league_id,
			COALESCE(SUM(s.fantasy_points), 0)
		FROM fantasy_teams AS t
		LEFT JOIN team_fantasy_scores AS s
			ON t.id = s.team_id
		WHERE t.league_id = $1
		GROUP BY
			t.id,
			t.name,
			t.owner_id,
			t.league_id
		ORDER BY
			COALESCE(SUM(s.fantasy_points), 0) DESC,
			t.id ASC
	`

	rows, err := db.Query(ctx, query, leagueID)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	standings := []LeagueStanding{}

	for rows.Next() {
		var standing LeagueStanding

		err := rows.Scan(&standing.Rank, &standing.TeamID, &standing.TeamName, &standing.OwnerID, &standing.LeagueID, &standing.TotalPoints)

		if err != nil {
			return nil, err
		}

		standings = append(standings, standing)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return standings, nil
}
