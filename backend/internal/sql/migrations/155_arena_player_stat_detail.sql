-- +goose Up
-- Full EA FC-style per-match numbers (shots, passes, dribbles, tackles,
-- distance, goalkeeping, ...), beyond goals/assists/rating/motm. Kept as one
-- flexible JSONB blob rather than many columns; Go validates its shape on
-- write (service.StatLine / domain.PlayerStatDetail).
ALTER TABLE arena_match_player_stats ADD COLUMN IF NOT EXISTS detail JSONB NOT NULL DEFAULT '{}'::jsonb;

-- +goose Down
ALTER TABLE arena_match_player_stats DROP COLUMN IF EXISTS detail;
