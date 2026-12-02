-- +goose Up
-- Migration 145 moved the lineup-reminder claim into fantasy_lineup_reminders
-- (one row per team per gameweek). Nothing reads or writes this single-gameweek
-- column any more, so it goes.
ALTER TABLE fantasy_teams DROP COLUMN IF EXISTS last_lineup_reminder_gameweek_id;

-- +goose Down
ALTER TABLE fantasy_teams ADD COLUMN IF NOT EXISTS last_lineup_reminder_gameweek_id UUID REFERENCES fantasy_gameweeks(id);
