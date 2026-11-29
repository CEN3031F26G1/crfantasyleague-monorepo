package database

import (
	"context"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"
)

type League struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	MaxMembers  int32  `json:"maxMembers"`
	MemberCount int64  `json:"memberCount"`
}

type LeagueStore interface {
	CreateLeague(ctx context.Context, name string, maxMembers int32, ownerID string) (League, error)
	ListLeagues(ctx context.Context, userID string) ([]League, error)
}

type postgresLeagueStore struct {
	db *pgxpool.Pool
}

func NewLeagueStore(db *pgxpool.Pool) LeagueStore {
	return postgresLeagueStore{db: db}
}

func (store postgresLeagueStore) CreateLeague(
	ctx context.Context,
	name string,
	maxMembers int32,
	ownerID string,
) (League, error) {
	// Commit the league and its creator membership together.
	tx, err := store.db.Begin(ctx)
	if err != nil {
		return League{}, fmt.Errorf("begin league creation: %w", err)
	}
	defer tx.Rollback(ctx)

	var id int64
	err = tx.QueryRow(
		ctx,
		`INSERT INTO leagues (name, owner_id, max_members)
		 VALUES ($1, $2, $3)
		 RETURNING id`,
		name,
		ownerID,
		maxMembers,
	).Scan(&id)
	if err != nil {
		return League{}, fmt.Errorf("insert league: %w", err)
	}

	if _, err := tx.Exec(
		ctx,
		`INSERT INTO league_members (league_id, user_id) VALUES ($1, $2)`,
		id,
		ownerID,
	); err != nil {
		return League{}, fmt.Errorf("add league creator as first member: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return League{}, fmt.Errorf("commit league creation: %w", err)
	}

	return League{
		ID: strconv.FormatInt(id, 10), Name: name, MaxMembers: maxMembers, MemberCount: 1,
	}, nil
}

func (store postgresLeagueStore) ListLeagues(
	ctx context.Context,
	userID string,
) ([]League, error) {
	rows, err := store.db.Query(
		ctx,
		`SELECT l.id, l.name, l.max_members, COUNT(members.user_id)
		 FROM league_members AS mine
		 JOIN leagues AS l ON l.id = mine.league_id
		 JOIN league_members AS members ON members.league_id = l.id
		 WHERE mine.user_id = $1
		 GROUP BY l.id
		 ORDER BY l.created_at DESC, l.id DESC`,
		userID,
	)
	if err != nil {
		return nil, fmt.Errorf("query user leagues: %w", err)
	}
	defer rows.Close()

	leagues := make([]League, 0)
	for rows.Next() {
		var id int64
		var league League
		if err := rows.Scan(&id, &league.Name, &league.MaxMembers, &league.MemberCount); err != nil {
			return nil, fmt.Errorf("scan user league: %w", err)
		}
		league.ID = strconv.FormatInt(id, 10)
		leagues = append(leagues, league)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate user leagues: %w", err)
	}
	return leagues, nil
}
