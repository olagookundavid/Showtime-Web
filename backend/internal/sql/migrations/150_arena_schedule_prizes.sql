-- +goose Up

-- Arena: the match schedule moves from each division to the season, prizes are
-- added, and the transfer window is dropped.
-- Clubs Arena migration (tagged "arena" in the file name so the product's files
-- are easy to find and lift out later: ls *_arena_*.sql).

-- The season now says which weekdays are game days (any number, 0 = Sunday ...
-- 6 = Saturday, Lagos time), at what times kick-offs happen, and how many
-- matches are played each game day (0 = a whole round, so every club plays once).
ALTER TABLE arena_seasons
    ADD COLUMN IF NOT EXISTS match_days SMALLINT[] NOT NULL DEFAULT ARRAY[0]::SMALLINT[],
    ADD COLUMN IF NOT EXISTS kickoff_slots TEXT[] NOT NULL DEFAULT ARRAY['20:00', '20:30'],
    ADD COLUMN IF NOT EXISTS matches_per_day INT NOT NULL DEFAULT 0 CHECK (matches_per_day >= 0),
    ADD COLUMN IF NOT EXISTS prize_currency TEXT NOT NULL DEFAULT '$';

-- A season keeps the schedule its first division had, so nothing already set
-- up changes.
UPDATE arena_seasons s
SET match_days = ARRAY[d.kickoff_day]::SMALLINT[], kickoff_slots = d.kickoff_slots
FROM (
    SELECT DISTINCT ON (season_id) season_id, kickoff_day, kickoff_slots
    FROM arena_divisions
    ORDER BY season_id, sort_order, name
) d
WHERE d.season_id = s.id;

ALTER TABLE arena_divisions DROP COLUMN IF EXISTS kickoff_day;
ALTER TABLE arena_divisions DROP COLUMN IF EXISTS kickoff_slots;

-- Contracts no longer depend on a transfer window.
ALTER TABLE arena_seasons DROP COLUMN IF EXISTS transfer_window_open;

-- Prizes are whatever the organiser lists for a season. Only listed prizes show
-- on the public Tournament page.
CREATE TABLE IF NOT EXISTS arena_prizes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    season_id UUID NOT NULL REFERENCES arena_seasons(id) ON DELETE CASCADE,
    label TEXT NOT NULL CHECK (char_length(label) BETWEEN 2 AND 60),
    amount BIGINT NOT NULL CHECK (amount >= 0),
    sort_order INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_arena_prizes_season ON arena_prizes (season_id, sort_order);

-- +goose Down
DROP TABLE IF EXISTS arena_prizes;
ALTER TABLE arena_seasons ADD COLUMN IF NOT EXISTS transfer_window_open BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE arena_divisions
    ADD COLUMN IF NOT EXISTS kickoff_day SMALLINT NOT NULL DEFAULT 0 CHECK (kickoff_day BETWEEN 0 AND 6),
    ADD COLUMN IF NOT EXISTS kickoff_slots TEXT[] NOT NULL DEFAULT ARRAY['20:00', '20:30'];
UPDATE arena_divisions d
SET kickoff_day = COALESCE(s.match_days[1], 0), kickoff_slots = s.kickoff_slots
FROM arena_seasons s WHERE s.id = d.season_id;
ALTER TABLE arena_seasons
    DROP COLUMN IF EXISTS prize_currency,
    DROP COLUMN IF EXISTS matches_per_day,
    DROP COLUMN IF EXISTS kickoff_slots,
    DROP COLUMN IF EXISTS match_days;
