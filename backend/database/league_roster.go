package database

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrRosterNotMember = errors.New("league membership required")
	ErrInvalidRoster   = errors.New("roster must contain one to four distinct player IDs")
	ErrUnknownPlayer   = errors.New("one or more roster players are unavailable")
)

// LeagueRosterStore uses the same stable external player IDs as the catalog.
type LeagueRosterStore interface {
	Get(ctx context.Context, leagueID int64, userID string) ([]string, error)
	Save(ctx context.Context, leagueID int64, userID string, externalIDs []string) error
}

type postgresLeagueRosterStore struct {
	db *pgxpool.Pool
}

func NewLeagueRosterStore(db *pgxpool.Pool) LeagueRosterStore {
	return postgresLeagueRosterStore{db: db}
}

func (store postgresLeagueRosterStore) Get(ctx context.Context, leagueID int64, userID string) ([]string, error) {
	var ids []string
	err := store.db.QueryRow(ctx, `
		SELECT COALESCE(
			array_agg(p.external_id ORDER BY p.external_id) FILTER (WHERE p.id IS NOT NULL),
			ARRAY[]::text[]
		)
		FROM league_members AS m
		LEFT JOIN fantasy_teams AS t ON t.league_id = m.league_id AND t.owner_id = m.user_id
		LEFT JOIN roster_entries AS r ON r.team_id = t.id
		LEFT JOIN players AS p ON p.id = r.player_id
		WHERE m.league_id = $1 AND m.user_id = $2
		GROUP BY m.league_id
	`, leagueID, userID).Scan(&ids)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrRosterNotMember
	}
	return ids, err
}

func (store postgresLeagueRosterStore) Save(ctx context.Context, leagueID int64, userID string, externalIDs []string) error {
	if len(externalIDs) < 1 || len(externalIDs) > 4 {
		return ErrInvalidRoster
	}
	seen := make(map[string]bool, len(externalIDs))
	for _, id := range externalIDs {
		if strings.TrimSpace(id) == "" || seen[id] {
			return ErrInvalidRoster
		}
		seen[id] = true
	}

	tx, err := store.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// Keep the membership in place until the roster transaction commits.
	var teamName string
	err = tx.QueryRow(ctx, `
		SELECT COALESCE(t.name, l.name)
		FROM league_members AS m
		JOIN leagues AS l ON l.id = m.league_id
		LEFT JOIN fantasy_teams AS t ON t.league_id = m.league_id AND t.owner_id = m.user_id
		WHERE m.league_id = $1 AND m.user_id = $2
		FOR KEY SHARE OF m
	`, leagueID, userID).Scan(&teamName)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrRosterNotMember
	}
	if err != nil {
		return fmt.Errorf("check roster membership: %w", err)
	}

	var ids []int64
	err = tx.QueryRow(ctx, `
		SELECT COALESCE(array_agg(id), ARRAY[]::bigint[])
		FROM players WHERE external_id = ANY($1::text[])
	`, externalIDs).Scan(&ids)
	if err != nil {
		return fmt.Errorf("resolve roster players: %w", err)
	}
	if len(ids) != len(externalIDs) {
		return ErrUnknownPlayer
	}

	teamID, err := saveFantasyTeamRow(ctx, tx, FantasyTeam{
		Name: teamName, OwnerID: userID, LeagueID: leagueID,
	})
	if err != nil {
		return fmt.Errorf("save roster team: %w", err)
	}
	if err := replaceRosterTx(ctx, tx, teamID, userID, ids); err != nil {
		return fmt.Errorf("replace roster: %w", err)
	}
	return tx.Commit(ctx)
}
