-- +goose Up
-- Arena only accepts Showtime accounts. When staff name someone who has no
-- account yet (a club manager, or the person behind a player profile), the
-- choice is kept here and an email sends them to sign up. The first time an
-- account with that email is verified and opens Arena, the invite is applied
-- and removed.
CREATE TABLE IF NOT EXISTS arena_invites (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    -- Always lower case.
    email TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('manager', 'player')),
    club_id UUID REFERENCES arena_clubs(id) ON DELETE CASCADE,
    player_id UUID REFERENCES arena_players(id) ON DELETE CASCADE,
    invited_by UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK ((kind = 'manager' AND club_id IS NOT NULL AND player_id IS NULL)
        OR (kind = 'player' AND player_id IS NOT NULL AND club_id IS NULL))
);
-- A club has one manager and a player one account, so one open invite each.
CREATE UNIQUE INDEX IF NOT EXISTS idx_arena_invites_club ON arena_invites (club_id) WHERE club_id IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS idx_arena_invites_player ON arena_invites (player_id) WHERE player_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_arena_invites_email ON arena_invites (email);

-- +goose Down
DROP TABLE IF EXISTS arena_invites;
