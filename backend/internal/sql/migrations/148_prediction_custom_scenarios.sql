-- +goose Up
-- Custom scenarios: questions an admin writes for a match, with their own
-- options, point value and (once known) the winning option. The standard kinds
-- leave these columns at their defaults.
ALTER TABLE prediction_markets
    ADD COLUMN IF NOT EXISTS question      TEXT   NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS options       TEXT[] NOT NULL DEFAULT '{}',
    ADD COLUMN IF NOT EXISTS answer        TEXT   NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS custom_points INT    NOT NULL DEFAULT 3;

-- A match can now carry several CUSTOM questions, told apart by their text.
DROP INDEX IF EXISTS uix_prediction_markets_kind;
CREATE UNIQUE INDEX IF NOT EXISTS uix_prediction_markets_kind
    ON prediction_markets (round_id, match_id, kind, team_side, question);

-- +goose Down
DELETE FROM prediction_markets WHERE kind = 'CUSTOM';
DROP INDEX IF EXISTS uix_prediction_markets_kind;
CREATE UNIQUE INDEX IF NOT EXISTS uix_prediction_markets_kind
    ON prediction_markets (round_id, match_id, kind, team_side);
ALTER TABLE prediction_markets
    DROP COLUMN IF EXISTS custom_points,
    DROP COLUMN IF EXISTS answer,
    DROP COLUMN IF EXISTS options,
    DROP COLUMN IF EXISTS question;
