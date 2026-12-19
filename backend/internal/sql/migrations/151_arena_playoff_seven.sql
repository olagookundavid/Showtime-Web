-- +goose Up

-- A 7-club playoff: 1st gets a bye to the semis, and the quarter-final round
-- needs its own stage.
ALTER TABLE arena_divisions DROP CONSTRAINT IF EXISTS arena_divisions_playoff_spots_check;
ALTER TABLE arena_divisions
    ADD CONSTRAINT arena_divisions_playoff_spots_check CHECK (playoff_spots IN (0, 2, 4, 7));

ALTER TABLE arena_matches DROP CONSTRAINT IF EXISTS arena_matches_stage_check;
ALTER TABLE arena_matches
    ADD CONSTRAINT arena_matches_stage_check CHECK (stage IN ('league', 'quarter', 'semi', 'final'));

-- +goose Down
ALTER TABLE arena_divisions DROP CONSTRAINT IF EXISTS arena_divisions_playoff_spots_check;
ALTER TABLE arena_divisions
    ADD CONSTRAINT arena_divisions_playoff_spots_check CHECK (playoff_spots IN (0, 2, 4));

ALTER TABLE arena_matches DROP CONSTRAINT IF EXISTS arena_matches_stage_check;
ALTER TABLE arena_matches
    ADD CONSTRAINT arena_matches_stage_check CHECK (stage IN ('league', 'semi', 'final'));
