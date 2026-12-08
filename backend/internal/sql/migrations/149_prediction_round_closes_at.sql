-- +goose Up
-- When picks stop for the whole round. NULL means "at the first kickoff of the
-- round's first match", worked out from the fixtures, so the default follows the
-- schedule if a match is moved.
ALTER TABLE prediction_rounds ADD COLUMN IF NOT EXISTS closes_at TIMESTAMPTZ;

-- +goose Down
ALTER TABLE prediction_rounds DROP COLUMN IF EXISTS closes_at;
