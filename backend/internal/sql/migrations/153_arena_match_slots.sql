-- +goose Up

-- Arena: a season's schedule becomes a plain list of weekly kick-off slots (a
-- weekday and a time each, as many as the organiser likes) in place of "these
-- days x these times, N matches a day". Every match is dealt its own slot.
-- Clubs Arena migration (tagged "arena" in the file name: ls *_arena_*.sql).

ALTER TABLE arena_seasons
    ADD COLUMN IF NOT EXISTS match_slots JSONB NOT NULL
        DEFAULT '[{"day":0,"time":"20:00"},{"day":0,"time":"20:30"}]'::jsonb;

-- A season keeps its days and times: one slot for every day at every time.
UPDATE arena_seasons s
SET match_slots = COALESCE((
    SELECT jsonb_agg(jsonb_build_object('day', d, 'time', t) ORDER BY d, t)
    FROM unnest(s.match_days) AS d, unnest(s.kickoff_slots) AS t
), s.match_slots);

ALTER TABLE arena_seasons
    DROP COLUMN IF EXISTS match_days,
    DROP COLUMN IF EXISTS kickoff_slots,
    DROP COLUMN IF EXISTS matches_per_day;

-- +goose Down
ALTER TABLE arena_seasons
    ADD COLUMN IF NOT EXISTS match_days SMALLINT[] NOT NULL DEFAULT ARRAY[0]::SMALLINT[],
    ADD COLUMN IF NOT EXISTS kickoff_slots TEXT[] NOT NULL DEFAULT ARRAY['20:00', '20:30'],
    ADD COLUMN IF NOT EXISTS matches_per_day INT NOT NULL DEFAULT 0 CHECK (matches_per_day >= 0);

UPDATE arena_seasons s
SET match_days = COALESCE((SELECT array_agg(DISTINCT (e->>'day')::smallint ORDER BY (e->>'day')::smallint)
                           FROM jsonb_array_elements(s.match_slots) e), s.match_days),
    kickoff_slots = COALESCE((SELECT array_agg(DISTINCT e->>'time' ORDER BY e->>'time')
                              FROM jsonb_array_elements(s.match_slots) e), s.kickoff_slots);

ALTER TABLE arena_seasons DROP COLUMN IF EXISTS match_slots;
