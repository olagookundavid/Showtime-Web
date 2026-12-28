-- +goose Up
-- A club can now have several managers, all with the same powers. How many is
-- a season setting (max_managers): the current season's limit applies when staff
-- add a manager. Lowering it never removes anyone; clubs over the limit just
-- can't add more until they are back under it.
ALTER TABLE arena_seasons
    ADD COLUMN IF NOT EXISTS max_managers INT NOT NULL DEFAULT 1 CHECK (max_managers BETWEEN 1 AND 10);

CREATE TABLE IF NOT EXISTS arena_club_managers (
    club_id UUID NOT NULL REFERENCES arena_clubs(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (club_id, user_id)
);
-- A user still manages at most one club.
CREATE UNIQUE INDEX IF NOT EXISTS idx_arena_club_managers_user ON arena_club_managers (user_id);

INSERT INTO arena_club_managers (club_id, user_id)
SELECT id, manager_user_id FROM arena_clubs WHERE manager_user_id IS NOT NULL
ON CONFLICT DO NOTHING;

DROP INDEX IF EXISTS idx_arena_clubs_manager;
ALTER TABLE arena_clubs DROP COLUMN IF EXISTS manager_user_id;

-- A club may have several open manager invites, one per address.
DROP INDEX IF EXISTS idx_arena_invites_club;
CREATE UNIQUE INDEX IF NOT EXISTS idx_arena_invites_club_email ON arena_invites (club_id, email) WHERE club_id IS NOT NULL;

-- +goose Down
ALTER TABLE arena_clubs ADD COLUMN IF NOT EXISTS manager_user_id UUID REFERENCES users(id) ON DELETE SET NULL;
UPDATE arena_clubs c SET manager_user_id = m.user_id
FROM (
    SELECT DISTINCT ON (club_id) club_id, user_id FROM arena_club_managers ORDER BY club_id, created_at, user_id
) m
WHERE m.club_id = c.id;
CREATE UNIQUE INDEX IF NOT EXISTS idx_arena_clubs_manager ON arena_clubs (manager_user_id) WHERE manager_user_id IS NOT NULL;
DROP TABLE IF EXISTS arena_club_managers;

-- Back to one open manager invite per club: keep the newest.
DROP INDEX IF EXISTS idx_arena_invites_club_email;
DELETE FROM arena_invites i
USING arena_invites newer
WHERE i.club_id IS NOT NULL AND newer.club_id = i.club_id
  AND (newer.created_at, newer.id) > (i.created_at, i.id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_arena_invites_club ON arena_invites (club_id) WHERE club_id IS NOT NULL;

ALTER TABLE arena_seasons DROP COLUMN IF EXISTS max_managers;
