package database

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"strings"
)

type FantasyTeam struct {
	ID       int64
	Name     string
	OwnerID  string
	LeagueID int64
}

type teamQueryer interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func validateFantasyTeam(team FantasyTeam) error {
	if strings.TrimSpace(team.Name) == "" {
		return errors.New("Team name is required")
	}

	if strings.TrimSpace(team.OwnerID) == "" {
		return errors.New("Owner ID is required")
	}

	if team.LeagueID <= 0 {
		return errors.New("Invalid league ID")
	}

	return nil
}

func saveFantasyTeamRow(ctx context.Context, db teamQueryer, team FantasyTeam) (int64, error) {
	query := `
		INSERT INTO fantasy_teams (name, owner_id, league_id)
		VALUES ($1, $2, $3)
		ON CONFLICT (owner_id, league_id) DO UPDATE SET 
			name = EXCLUDED.name, 
			updated_at = CURRENT_TIMESTAMP
		RETURNING id
	`

	var teamID int64
	err := db.QueryRow(ctx, query, team.Name, team.OwnerID, team.LeagueID).Scan(&teamID)

	if err != nil {
		return 0, err
	}

	return teamID, nil
}

func SaveFantasyTeam(ctx context.Context, db *pgxpool.Pool, team FantasyTeam) (int64, error) {
	if err := validateFantasyTeam(team); err != nil {
		return 0, err
	}

	return saveFantasyTeamRow(ctx, db, team)
}
