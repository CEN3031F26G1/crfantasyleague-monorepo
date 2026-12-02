package database

import (
	"context"
	"math"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type WorldFinalsSeries struct {
	ID            string   `json:"id"`
	Date          *string  `json:"date,omitempty"`
	Result        string   `json:"result"`
	Opponent      *string  `json:"opponent,omitempty"`
	GamesWon      *int     `json:"gamesWon,omitempty"`
	GamesLost     *int     `json:"gamesLost,omitempty"`
	FantasyPoints *float64 `json:"fantasyPoints,omitempty"`
}

type WorldFinalsPlayerStats struct {
	Wins          int                 `json:"wins"`
	Losses        int                 `json:"losses"`
	Draws         int                 `json:"draws"`
	GamesWon      *int                `json:"gamesWon,omitempty"`
	FantasyPoints *float64            `json:"fantasyPoints,omitempty"`
	Series        []WorldFinalsSeries `json:"series"`
}

func GetWorldFinalsPlayerStats(ctx context.Context, db *pgxpool.Pool, externalID string) (WorldFinalsPlayerStats, error) {
	var stats WorldFinalsPlayerStats
	var playerID int64
	if err := db.QueryRow(ctx, `
		SELECT id FROM players WHERE external_id = $1
	`, externalID).Scan(&playerID); err != nil {
		return stats, err
	}
	rows, err := db.Query(ctx, `
		SELECT m.external_id, to_char(m.match_date AT TIME ZONE 'UTC', 'YYYY-MM-DD'),
		       s.result, p.name, s.games_won, other.games_won, fs.fantasy_points
		FROM player_match_stats AS s
		JOIN matches AS m ON m.id = s.match_id
		LEFT JOIN player_match_stats AS other ON other.match_id = m.id AND other.player_id <> s.player_id
		LEFT JOIN players AS p ON p.id = other.player_id
		LEFT JOIN player_fantasy_scores AS fs ON fs.match_id = m.id AND fs.player_id = s.player_id
		WHERE s.player_id = $1 AND m.tournament_name = $2 AND m.status = 'completed'
		ORDER BY m.match_date DESC NULLS LAST, m.external_id DESC
	`, playerID, worldFinalsTournament)
	if err != nil {
		return stats, err
	}
	stats.Series, err = pgx.CollectRows(rows, pgx.RowToStructByPos[WorldFinalsSeries])
	if err != nil {
		return stats, err
	}
	if stats.Series == nil {
		stats.Series = []WorldFinalsSeries{}
	}

	hasGames, scored := len(stats.Series) > 0, len(stats.Series) > 0
	var games int
	var points float64
	for _, series := range stats.Series {
		switch series.Result {
		case "win":
			stats.Wins++
		case "loss":
			stats.Losses++
		case "draw":
			stats.Draws++
		}
		if series.GamesWon == nil {
			hasGames = false
		} else {
			games += *series.GamesWon
		}
		if series.FantasyPoints == nil {
			scored = false
		} else {
			points += *series.FantasyPoints
		}
	}
	if hasGames {
		stats.GamesWon = &games
	}
	if scored {
		stats.FantasyPoints = new(math.Round(points*100) / 100)
	}
	return stats, nil
}
