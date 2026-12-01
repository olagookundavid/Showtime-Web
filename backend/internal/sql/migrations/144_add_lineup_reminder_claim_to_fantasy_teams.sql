-- +goose Up
ALTER TABLE fantasy_teams ADD COLUMN IF NOT EXISTS last_lineup_reminder_gameweek_id UUID REFERENCES fantasy_gameweeks(id);

-- +goose Down
ALTER TABLE fantasy_teams DROP COLUMN IF EXISTS last_lineup_reminder_gameweek_id;
