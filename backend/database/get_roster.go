package database

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

func GetRoster(ctx context.Context, db *pgxpool.Pool, teamID int64, ownerID string) ([]Player, error) {
	if teamID <= 0 {
		return nil, errors.New("Invalid team ID")
	}

	if strings.TrimSpace(ownerID) == "" {
		return nil, errors.New("Owner ID is required")
	}

	query := `
		SELECT 
			p.id, p.external_id, p.name, 
			COALESCE(p.country, ''),
			COALESCE(p.country_code, ''),
			COALESCE(p.qualification, ''),
			COALESCE(p.route, ''),
			COALESCE(p.bio, ''),
			COALESCE(p.image_url, ''),
			COALESCE(p.source_url, ''),
			COALESCE(p.image_source_url, '')
		FROM roster_entries AS r
		JOIN players AS p 
			ON r.player_id = p.id
		JOIN fantasy_teams AS t
			ON r.team_id = t.id
		WHERE t.id = $1 AND t.owner_id = $2
		ORDER BY p.name
	`

	rows, err := db.Query(ctx, query, teamID, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	players := []Player{}
	for rows.Next() {
		var player Player
		err := rows.Scan(
			&player.ID, &player.ExternalID, &player.Name, &player.Country,
			&player.CountryCode, &player.Qualification, &player.Route, &player.Bio,
			&player.ImageURL, &player.SourceURL, &player.ImageSourceURL,
		)

		if err != nil {
			return nil, err
		}
		players = append(players, player)
	}

	if err = rows.Err(); err != nil {
		return nil, err
	}
	return players, nil
}
