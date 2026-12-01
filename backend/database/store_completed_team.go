package database

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

func SaveCompletedFantasyTeam(
	ctx context.Context,
	db *pgxpool.Pool,
	team FantasyTeam,
	playerIDs []int64,
) (int64, error) {

	if err := validateFantasyTeam(team); err != nil {
		return 0, err
	}

	if err := validateRosterPlayers(playerIDs); err != nil {
		return 0, err
	}

	tx, err := db.Begin(ctx)
	if err != nil {
		return 0, err
	}

	defer tx.Rollback(ctx)

	teamID, err := saveFantasyTeamRow(ctx, tx, team)
	if err != nil {
		return 0, err
	}

	err = replaceRosterTx(
		ctx,
		tx,
		teamID,
		team.OwnerID,
		playerIDs,
	)

	if err != nil {
		return 0, err
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}

	return teamID, nil
}
