-- +goose Up
-- One row per team per gameweek that has been sent its lineup reminder. The old
-- fantasy_teams.last_lineup_reminder_gameweek_id kept a single gameweek per team,
-- so with two gameweeks open the claims overwrote each other and the reminder was
-- sent again on every run. The primary key makes "once per team per gameweek"
-- something the database enforces.
CREATE TABLE IF NOT EXISTS fantasy_lineup_reminders (
    team_id     UUID        NOT NULL REFERENCES fantasy_teams(id) ON DELETE CASCADE,
    gameweek_id UUID        NOT NULL REFERENCES fantasy_gameweeks(id) ON DELETE CASCADE,
    sent_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (team_id, gameweek_id)
);

-- +goose Down
DROP TABLE IF EXISTS fantasy_lineup_reminders;
