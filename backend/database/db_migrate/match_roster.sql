-- Ensures that fantasy points are attributed to the correct fantasy team even when users change their roster during a match. This is done by creating a snapshot of the rosters 

BEGIN;

CREATE TABLE IF NOT EXISTS match_roster (
    match_id BIGINT PRIMARY KEY
        REFERENCES matches(id) ON DELETE CASCADE,
    captured_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS match_roster_entries (
    match_id BIGINT NOT NULL
        REFERENCES match_roster(match_id) ON DELETE CASCADE,
    team_id BIGINT NOT NULL
        REFERENCES fantasy_teams(id) ON DELETE CASCADE,
    player_id BIGINT NOT NULL
        REFERENCES players(id),
    PRIMARY KEY (match_id, team_id, player_id)
);

COMMIT;
