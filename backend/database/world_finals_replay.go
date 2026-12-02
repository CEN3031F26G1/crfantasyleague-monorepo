package database

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const worldFinalsTournament = "Clash Royale League 2026 World Finals"

var ErrNoWorldFinalsResults = errors.New("no completed World Finals results; start the server to load the seed first")

// ScoreWorldFinals updates individual scores atomically. It never changes roster
// snapshots or historical team scores.
func ScoreWorldFinals(ctx context.Context, db *pgxpool.Pool, rules ScoringRules) (int, error) {
	type entry struct {
		matchID  int64
		playerID int64
	}
	var scored int
	err := pgx.BeginTxFunc(ctx, db, pgx.TxOptions{IsoLevel: pgx.RepeatableRead}, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT m.id, s.player_id
			FROM matches AS m
			JOIN player_match_stats AS s ON s.match_id = m.id
			WHERE m.tournament_name = $1 AND m.status = 'completed'
			ORDER BY m.id, s.player_id
		`, worldFinalsTournament)
		if err != nil {
			return err
		}
		entries, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (entry, error) {
			var e entry
			err := row.Scan(&e.matchID, &e.playerID)
			return e, err
		})
		if err != nil {
			return err
		}
		if len(entries) == 0 {
			return ErrNoWorldFinalsResults
		}

		for _, e := range entries {
			if _, err := calculateAndSavePlayerScore(ctx, tx, e.matchID, e.playerID, rules); err != nil {
				return fmt.Errorf("score match %d player %d: %w", e.matchID, e.playerID, err)
			}
		}
		scored = len(entries)
		return nil
	})
	if err != nil {
		return 0, err
	}
	return scored, nil
}

// GetWorldFinalsReplayStandings projects the event's scores onto current
// rosters. It does not claim those rosters existed during the tournament.
func GetWorldFinalsReplayStandings(ctx context.Context, db *pgxpool.Pool, leagueID int64, userID string) ([]LeagueStanding, error) {
	var member bool
	if err := db.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM league_members WHERE league_id = $1 AND user_id = $2
	)`, leagueID, userID).Scan(&member); err != nil {
		return nil, err
	}
	if !member {
		return nil, ErrRosterNotMember
	}

	rows, err := db.Query(ctx, `
		WITH event_scores AS (
			SELECT s.player_id, SUM(s.fantasy_points) AS points
			FROM player_fantasy_scores AS s
			JOIN matches AS m ON m.id = s.match_id
			WHERE m.tournament_name = $2 AND m.status = 'completed'
			GROUP BY s.player_id
		), team_scores AS (
			SELECT t.id, t.name || ' — ' || COALESCE(NULLIF(u.display_name, ''), u.username) AS name,
			       t.owner_id, t.league_id, COALESCE(SUM(s.points), 0) AS points
			FROM fantasy_teams AS t
			JOIN users AS u ON u.discord_id = t.owner_id
			JOIN roster_entries AS r ON r.team_id = t.id
			LEFT JOIN event_scores AS s ON s.player_id = r.player_id
			WHERE t.league_id = $1 AND EXISTS (SELECT 1 FROM event_scores)
			GROUP BY t.id, u.discord_id
		)
		SELECT RANK() OVER (ORDER BY points DESC), id, name, owner_id, league_id, points
		FROM team_scores
		ORDER BY points DESC, id
	`, leagueID, worldFinalsTournament)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[LeagueStanding])
}
