package database

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

func GetFantasyTeams(ctx context.Context, db *pgxpool.Pool, ownerID string) ([]FantasyTeam, error) {
	if strings.TrimSpace(ownerID) == "" {
		return nil, errors.New("Owner ID is required")
	}

	query := `
		SELECT id, name, owner_id, league_id
		FROM fantasy_teams
		WHERE owner_id = $1
		ORDER BY id
	`

	rows, err := db.Query(ctx, query, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	//create to store user fantasy teams
	teams := []FantasyTeam{}
	for rows.Next() {
		var team FantasyTeam
		err := rows.Scan(&team.ID, &team.Name, &team.OwnerID, &team.LeagueID)
		if err != nil {
			return nil, err
		}
		teams = append(teams, team)
	}

	if err = rows.Err(); err != nil {
		return nil, err
	}

	return teams, nil
}
