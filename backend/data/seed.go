package data

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"crfantasyleague/backend/database"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed players.json
var catalogJSON []byte

//go:embed crl-2026-world-finals.json
var resultsJSON []byte

type ImportCounts struct {
	Players int
	Matches int
	Results int
}

// LoadStartup imports the catalog first so results can resolve stable player IDs.
func LoadStartup(ctx context.Context, db *pgxpool.Pool) (ImportCounts, error) {
	var counts ImportCounts
	if err := database.EnsureMatchResultSchema(ctx, db); err != nil {
		return counts, err
	}
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		players, err := importPlayers(ctx, tx, catalogJSON)
		if err != nil {
			return err
		}
		counts, err = importResults(ctx, tx, resultsJSON)
		counts.Players = players
		return err
	})
	if err != nil {
		return ImportCounts{}, err
	}
	return counts, nil
}

func ImportPlayers(ctx context.Context, db *pgxpool.Pool, raw []byte) (int, error) {
	var count int
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		var err error
		count, err = importPlayers(ctx, tx, raw)
		return err
	})
	if err != nil {
		return 0, err
	}
	return count, nil
}

type catalogPlayer struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Country       string `json:"country"`
	CountryCode   string `json:"countryCode"`
	Qualification string `json:"qualification"`
	Route         string `json:"route"`
	Bio           string `json:"bio"`
	Image         string `json:"image"`
	Source        string `json:"source"`
	ImageSource   string `json:"imageSource"`
}

func importPlayers(ctx context.Context, tx pgx.Tx, raw []byte) (int, error) {
	var players []catalogPlayer
	if err := json.Unmarshal(raw, &players); err != nil {
		return 0, fmt.Errorf("decode player catalog: %w", err)
	}
	if len(players) == 0 {
		return 0, errors.New("player catalog is empty")
	}
	for _, p := range players {
		err := database.SavePlayer(ctx, tx, database.Player{
			ExternalID: p.ID, Name: p.Name, Country: p.Country, CountryCode: p.CountryCode,
			Qualification: p.Qualification, Route: p.Route, Bio: p.Bio,
			ImageURL: p.Image, SourceURL: p.Source, ImageSourceURL: p.ImageSource,
		})
		if err != nil {
			return 0, fmt.Errorf("import player %q: %w", p.ID, err)
		}
	}
	return len(players), nil
}

type seriesResult struct {
	ID      string `json:"id"`
	Date    string `json:"date"`
	Players []struct {
		ID       string `json:"id"`
		GamesWon *int   `json:"gamesWon"`
	} `json:"players"`
}

type tournamentResults struct {
	Tournament string         `json:"tournament"`
	Source     string         `json:"source"`
	Matches    []seriesResult `json:"matches"`
}

func ImportResults(ctx context.Context, db *pgxpool.Pool, raw []byte) (ImportCounts, error) {
	var counts ImportCounts
	if err := database.EnsureMatchResultSchema(ctx, db); err != nil {
		return counts, err
	}
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		var err error
		counts, err = importResults(ctx, tx, raw)
		return err
	})
	if err != nil {
		return ImportCounts{}, err
	}
	return counts, nil
}

func importResults(ctx context.Context, tx pgx.Tx, raw []byte) (ImportCounts, error) {
	var data tournamentResults
	if err := json.Unmarshal(raw, &data); err != nil {
		return ImportCounts{}, fmt.Errorf("decode match results: %w", err)
	}
	if data.Tournament == "" || data.Source == "" || len(data.Matches) == 0 {
		return ImportCounts{}, errors.New("match results require a tournament, source, and at least one series")
	}

	counts := ImportCounts{}
	matchIDs := make(map[string]bool, len(data.Matches))
	playerIDs := make(map[string]int64)
	for _, match := range data.Matches {
		if matchIDs[match.ID] {
			return ImportCounts{}, fmt.Errorf("duplicate series ID %q", match.ID)
		}
		matchIDs[match.ID] = true
		if len(match.Players) != 2 || match.Players[0].ID == match.Players[1].ID {
			return ImportCounts{}, fmt.Errorf("series %q requires two different players", match.ID)
		}
		for _, p := range match.Players {
			if p.GamesWon == nil || *p.GamesWon < 0 {
				return ImportCounts{}, fmt.Errorf("series %q: missing or invalid series score for %q", match.ID, p.ID)
			}
		}
		date, err := time.Parse(time.DateOnly, match.Date)
		if err != nil {
			return ImportCounts{}, fmt.Errorf("series %q: invalid date: %w", match.ID, err)
		}
		matchID, err := database.SaveMatch(ctx, tx, database.Match{
			ExternalID: match.ID, TournamentName: data.Tournament, MatchDate: &date, Status: "completed",
		})
		if err != nil {
			return ImportCounts{}, fmt.Errorf("import series %q: %w", match.ID, err)
		}

		for i, p := range match.Players {
			playerID, ok := playerIDs[p.ID]
			if !ok {
				err := tx.QueryRow(ctx, `SELECT id FROM players WHERE external_id = $1`, p.ID).Scan(&playerID)
				if errors.Is(err, pgx.ErrNoRows) {
					return ImportCounts{}, fmt.Errorf("series %q references unknown catalog player %q", match.ID, p.ID)
				}
				if err != nil {
					return ImportCounts{}, fmt.Errorf("resolve catalog player %q: %w", p.ID, err)
				}
				playerIDs[p.ID] = playerID
			}
			outcome := "draw"
			otherScore := *match.Players[1-i].GamesWon
			if *p.GamesWon > otherScore {
				outcome = "win"
			} else if *p.GamesWon < otherScore {
				outcome = "loss"
			}

			_, err := database.SavePlayerMatchStats(ctx, tx, database.PlayerMatchStats{
				MatchID: matchID, PlayerID: playerID, Result: outcome, GamesWon: p.GamesWon,
			})
			if err != nil {
				return ImportCounts{}, fmt.Errorf("import series %q result for %q: %w", match.ID, p.ID, err)
			}
			counts.Results++
		}
		counts.Matches++
	}
	return counts, nil
}
