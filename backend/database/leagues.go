package database

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrLeagueNotFound = errors.New("league not found")
	ErrPrivateLeague  = errors.New("league is private")
	ErrAlreadyMember  = errors.New("user already belongs to league")
	ErrLeagueFull     = errors.New("league is full")
)

type League struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	MaxMembers  int32  `json:"maxMembers"`
	MemberCount int64  `json:"memberCount"`
	IsPrivate   bool   `json:"isPrivate,omitempty"`
	InviteCode  string `json:"inviteCode,omitempty"`
}

type LeagueStore interface {
	CreateLeague(ctx context.Context, name string, maxMembers int32, ownerID string, isPrivate bool) (League, error)
	ListLeagues(ctx context.Context, userID string) ([]League, error)
	ListPublicLeagues(ctx context.Context, userID string) ([]League, error)
	JoinPublicLeague(ctx context.Context, leagueID int64, userID string) (League, error)
	JoinLeagueByInvite(ctx context.Context, inviteCode, userID string) (League, error)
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
	isPrivate bool,
) (League, error) {
	var inviteCode string
	if isPrivate {
		inviteCode = rand.Text()
	}
	// Commit the league and its creator membership together.
	tx, err := store.db.Begin(ctx)
	if err != nil {
		return League{}, fmt.Errorf("begin league creation: %w", err)
	}
	defer tx.Rollback(ctx)

	var id int64
	err = tx.QueryRow(
		ctx,
		`INSERT INTO leagues (name, owner_id, max_members, is_private, invite_code)
		 VALUES ($1, $2, $3, $4, NULLIF($5, ''))
		 RETURNING id`,
		name,
		ownerID,
		maxMembers,
		isPrivate,
		inviteCode,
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
		IsPrivate: isPrivate, InviteCode: inviteCode,
	}, nil
}

func (store postgresLeagueStore) ListLeagues(
	ctx context.Context,
	userID string,
) ([]League, error) {
	rows, err := store.db.Query(
		ctx,
		`SELECT l.id, l.name, l.max_members, COUNT(members.user_id), l.is_private,
		        COALESCE(CASE WHEN l.is_private AND l.owner_id = $1 THEN l.invite_code END, '')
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
		if err := rows.Scan(
			&id, &league.Name, &league.MaxMembers, &league.MemberCount, &league.IsPrivate, &league.InviteCode,
		); err != nil {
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

func (store postgresLeagueStore) ListPublicLeagues(
	ctx context.Context,
	userID string,
) ([]League, error) {
	rows, err := store.db.Query(
		ctx,
		`SELECT l.id, l.name, l.max_members, COUNT(members.user_id)
		 FROM leagues AS l
		 LEFT JOIN league_members AS members ON members.league_id = l.id
		 WHERE l.is_private = FALSE
		   AND NOT EXISTS (
		       SELECT 1 FROM league_members AS mine
		       WHERE mine.league_id = l.id AND mine.user_id = $1
		   )
		 GROUP BY l.id
		 HAVING COUNT(members.user_id) < l.max_members
		 ORDER BY l.created_at DESC, l.id DESC`,
		userID,
	)
	if err != nil {
		return nil, fmt.Errorf("query public leagues: %w", err)
	}
	defer rows.Close()

	leagues := make([]League, 0)
	for rows.Next() {
		var id int64
		var league League
		if err := rows.Scan(&id, &league.Name, &league.MaxMembers, &league.MemberCount); err != nil {
			return nil, fmt.Errorf("scan public league: %w", err)
		}
		league.ID = strconv.FormatInt(id, 10)
		leagues = append(leagues, league)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate public leagues: %w", err)
	}
	return leagues, nil
}

func (store postgresLeagueStore) JoinPublicLeague(ctx context.Context, leagueID int64, userID string) (League, error) {
	return store.joinLeague(ctx, userID, leagueID, "")
}

func (store postgresLeagueStore) JoinLeagueByInvite(ctx context.Context, inviteCode, userID string) (League, error) {
	if inviteCode == "" {
		return League{}, ErrLeagueNotFound
	}
	return store.joinLeague(ctx, userID, 0, inviteCode)
}

func (store postgresLeagueStore) joinLeague(ctx context.Context, userID string, leagueID int64, inviteCode string) (League, error) {
	tx, err := store.db.Begin(ctx)
	if err != nil {
		return League{}, fmt.Errorf("begin league join: %w", err)
	}
	defer tx.Rollback(ctx)

	// Both join paths lock the league before counting memberships.
	byInvite := inviteCode != ""
	var row pgx.Row
	if byInvite {
		row = tx.QueryRow(ctx, `SELECT id, name, max_members, is_private
			FROM leagues WHERE is_private AND invite_code = $1 FOR UPDATE`, inviteCode)
	} else {
		row = tx.QueryRow(ctx, `SELECT id, name, max_members, is_private
			FROM leagues WHERE id = $1 FOR UPDATE`, leagueID)
	}

	var league League
	var id int64
	err = row.Scan(&id, &league.Name, &league.MaxMembers, &league.IsPrivate)
	if errors.Is(err, pgx.ErrNoRows) {
		return League{}, ErrLeagueNotFound
	}
	if err != nil {
		return League{}, fmt.Errorf("lock league for join: %w", err)
	}
	if league.IsPrivate && !byInvite {
		return League{}, ErrPrivateLeague
	}

	var alreadyMember bool
	if err := tx.QueryRow(
		ctx,
		`SELECT EXISTS (
		     SELECT 1 FROM league_members
		     WHERE league_id = $1 AND user_id = $2
		 )`,
		id,
		userID,
	).Scan(&alreadyMember); err != nil {
		return League{}, fmt.Errorf("check existing league membership: %w", err)
	}
	if alreadyMember {
		return League{}, ErrAlreadyMember
	}

	if err := tx.QueryRow(
		ctx,
		`SELECT COUNT(*) FROM league_members WHERE league_id = $1`,
		id,
	).Scan(&league.MemberCount); err != nil {
		return League{}, fmt.Errorf("count league members before join: %w", err)
	}
	if league.MemberCount >= int64(league.MaxMembers) {
		return League{}, ErrLeagueFull
	}

	if _, err := tx.Exec(
		ctx,
		`INSERT INTO league_members (league_id, user_id) VALUES ($1, $2)`,
		id,
		userID,
	); err != nil {
		return League{}, fmt.Errorf("insert league membership: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return League{}, fmt.Errorf("commit league join: %w", err)
	}

	league.ID = strconv.FormatInt(id, 10)
	league.MemberCount++
	return league, nil
}
