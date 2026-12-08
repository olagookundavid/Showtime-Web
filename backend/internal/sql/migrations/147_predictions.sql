-- +goose Up

-- Fan predictions ("Predict N Win"). See PLAN-predictions.md.
--
-- A ROUND is one prediction card: a set of matches (usually one match day) with
-- a set of MARKETS (questions). Fans make PREDICTIONS on markets before each
-- match kicks off. Picks are graded whenever match stats change and settle only
-- when an admin confirms the match's results — stats are not always entered
-- live, so "the match ended" is not the same as "the stats are complete".

CREATE TABLE IF NOT EXISTS prediction_rounds (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name                TEXT NOT NULL,
    -- Optional: the match day this round covers, so the admin builder can list
    -- its fixtures. Rounds are not required to follow an event day.
    event_day_id        UUID REFERENCES event_days(id) ON DELETE SET NULL,
    -- DRAFT: hidden from fans. OPEN: fans can play. CLOSED: archived, read-only.
    status              TEXT NOT NULL DEFAULT 'DRAFT' CHECK (status IN ('DRAFT', 'OPEN', 'CLOSED')),
    -- Per-fan limits for this round: how many bonus (non-winner) picks and how
    -- many bankers (x2 multiplier). Same for everyone so the board is fair.
    bonus_picks         INT NOT NULL DEFAULT 3 CHECK (bonus_picks >= 0),
    bankers             INT NOT NULL DEFAULT 1 CHECK (bankers >= 0),
    -- Tie-breaker: fans guess this match's combined final score.
    tiebreaker_match_id UUID REFERENCES matches(id) ON DELETE SET NULL,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS prediction_markets (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    round_id            UUID NOT NULL REFERENCES prediction_rounds(id) ON DELETE CASCADE,
    match_id            UUID NOT NULL REFERENCES matches(id) ON DELETE CASCADE,
    -- MATCH_RESULT | TOTAL_OU | MATCH_XP_OU | TEAM_XP_OU | FIRST_SCORE | FIRST_TD
    -- (validated in Go, kept as TEXT so kinds can evolve without a migration).
    kind                TEXT NOT NULL,
    -- Over/under line (half-points only; validated in Go).
    line                NUMERIC(6,1),
    -- HOME | AWAY, for TEAM_XP_OU.
    team_side           TEXT NOT NULL DEFAULT '',
    -- Named options on a FIRST_TD market.
    featured_player_ids UUID[] NOT NULL DEFAULT '{}',
    position            INT NOT NULL DEFAULT 0,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- One market of a given kind (and team side) per match per round.
CREATE UNIQUE INDEX IF NOT EXISTS uix_prediction_markets_kind
    ON prediction_markets (round_id, match_id, kind, team_side);
CREATE INDEX IF NOT EXISTS idx_prediction_markets_match ON prediction_markets (match_id);

CREATE TABLE IF NOT EXISTS predictions (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    market_id   UUID NOT NULL REFERENCES prediction_markets(id) ON DELETE CASCADE,
    -- Denormalised so a fan's card and the leaderboards don't need a join.
    round_id    UUID NOT NULL REFERENCES prediction_rounds(id) ON DELETE CASCADE,
    -- The answer; shape depends on the market kind (see domain.Pick).
    pick        JSONB NOT NULL,
    banker      BOOLEAN NOT NULL DEFAULT FALSE,
    -- Where the pick stands right now (domain.PickState) and what it is worth.
    state       TEXT NOT NULL DEFAULT 'PENDING',
    points      INT NOT NULL DEFAULT 0,
    -- True once the match's results are confirmed; only settled points count
    -- toward the leaderboards. Cleared again if an admin un-confirms.
    settled     BOOLEAN NOT NULL DEFAULT FALSE,
    graded_at   TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (user_id, market_id)
);
CREATE INDEX IF NOT EXISTS idx_predictions_round ON predictions (round_id);
CREATE INDEX IF NOT EXISTS idx_predictions_market ON predictions (market_id);
CREATE INDEX IF NOT EXISTS idx_predictions_user_round ON predictions (user_id, round_id);

-- One per fan per round: the tie-breaker guess.
CREATE TABLE IF NOT EXISTS prediction_round_entries (
    round_id         UUID NOT NULL REFERENCES prediction_rounds(id) ON DELETE CASCADE,
    user_id          UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    tiebreaker_total INT CHECK (tiebreaker_total IS NULL OR tiebreaker_total >= 0),
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (round_id, user_id)
);

-- Per-match admin state. A row exists only once an admin has acted on the match.
CREATE TABLE IF NOT EXISTS prediction_match_results (
    match_id     UUID PRIMARY KEY REFERENCES matches(id) ON DELETE CASCADE,
    -- Stats are fully entered; picks on this match settle. This, not the match
    -- being FINISHED, is what settles.
    confirmed    BOOLEAN NOT NULL DEFAULT FALSE,
    confirmed_at TIMESTAMPTZ,
    confirmed_by UUID REFERENCES users(id) ON DELETE SET NULL,
    -- Abandoned / forfeited: every pick on the match is void. (A POSTPONED match
    -- status voids automatically without a row here.)
    voided       BOOLEAN NOT NULL DEFAULT FALSE,
    void_reason  TEXT NOT NULL DEFAULT '',
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Single-row settings. An empty points object means "use the defaults in code".
CREATE TABLE IF NOT EXISTS prediction_settings (
    id         SMALLINT PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    points     JSONB NOT NULL DEFAULT '{}',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
INSERT INTO prediction_settings (id) VALUES (1) ON CONFLICT (id) DO NOTHING;

-- The admin page (feature "predictions"). Selected from roles so a role deleted
-- since migration 115 doesn't break this; app_admin has everything regardless.
INSERT INTO role_permissions (role_key, feature, level)
SELECT key, 'predictions', 'full' FROM roles WHERE key = 'admin'
ON CONFLICT (role_key, feature) DO NOTHING;

-- +goose Down

DELETE FROM role_permissions WHERE feature = 'predictions';
DROP TABLE IF EXISTS prediction_settings;
DROP TABLE IF EXISTS prediction_match_results;
DROP TABLE IF EXISTS prediction_round_entries;
DROP TABLE IF EXISTS predictions;
DROP TABLE IF EXISTS prediction_markets;
DROP TABLE IF EXISTS prediction_rounds;
