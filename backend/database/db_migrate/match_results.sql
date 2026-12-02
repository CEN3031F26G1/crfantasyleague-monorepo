ALTER TABLE player_match_stats
    ADD COLUMN IF NOT EXISTS games_won INTEGER CHECK (games_won >= 0);

-- Keep legacy measurements intact. Old columns must not default new rows to zero.
DO $$
DECLARE
    legacy_column TEXT;
BEGIN
    FOR legacy_column IN
        SELECT attname
        FROM pg_attribute
        WHERE attrelid = 'player_match_stats'::regclass
            AND NOT attisdropped
            AND attname IN ('towers_destroyed', 'towers_lost')
            AND (attnotnull OR atthasdef)
    LOOP
        EXECUTE format(
            'ALTER TABLE player_match_stats ALTER COLUMN %1$I DROP NOT NULL, ALTER COLUMN %1$I DROP DEFAULT',
            legacy_column
        );
    END LOOP;
END
$$;
