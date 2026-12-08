package dto

import (
	"time"

	"showtime-backend/internal/domain"
)

// Fan predictions API contract. See PLAN-predictions.md.
//
// Public (fans) — mounted at /api/v1/predictions:
//   GET  /rounds                      → []PredictionRoundSummary            (open + closed rounds, newest first)
//   GET  /rounds/:id                  → PredictionCard                      (optional auth; `me` is filled when signed in)
//   PUT  /rounds/:id/card             → PredictionCard                      (auth + verified email; body SaveCardRequest)
//   GET  /rounds/:id/leaderboard      → PredictionLeaderboard               (optional auth; ?limit=&eligible_only=)
//   GET  /rounds/:id/stream           → SSE; events `predictions_updated`   (payload PredictionUpdatedEvent)
//   GET  /leaderboard                 → PredictionLeaderboard               (season-long; optional auth; ?limit=&eligible_only=)
//   GET  /points                      → PredictionPointsInfo                (the points table, for the "how it works" panel)
//
// Admin — mounted at /api/v1/admin/predictions (feature "predictions"):
//   GET    /rounds                          → []PredictionRoundSummary      (includes drafts)
//   POST   /rounds                          ← CreatePredictionRoundRequest  → PredictionAdminRound
//   GET    /rounds/:id                      → PredictionAdminRound
//   PUT    /rounds/:id                      ← UpdatePredictionRoundRequest  → PredictionAdminRound
//   DELETE /rounds/:id                      (only while it has no picks)
//   POST   /rounds/:id/generate             ← GenerateMarketsRequest        → PredictionAdminRound
//   POST   /rounds/:id/markets              ← PredictionMarketRequest       → PredictionAdminRound
//   PUT    /markets/:id                     ← PredictionMarketRequest       → PredictionAdminRound
//   DELETE /markets/:id                     (only while it has no picks)    → PredictionAdminRound
//   PUT    /markets/:id/answer              ← SetMarketAnswerRequest        → PredictionAdminRound  (CUSTOM scenarios: which option came true; allowed any time)
//   POST   /rounds/:id/publish              → PredictionAdminRound          (DRAFT → OPEN)
//   POST   /rounds/:id/close                → PredictionAdminRound          (→ CLOSED)
//   POST   /matches/:id/confirm             ← ConfirmResultsRequest         → PredictionMatchAdmin
//   POST   /matches/:id/void                ← VoidMatchRequest              → PredictionMatchAdmin
//   GET    /matches/pending                 → []PredictionMatchAdmin        (finished, in a round, not confirmed)
//   GET    /event-days/:id/matches          → []PredictionMatchOption       (fixtures to build a round from)
//   GET    /matches/:id/players             → []PredictionPlayerOption      (the match's team sheets, for the first-touchdown picker)
//   GET    /settings                        → PredictionSettings
//   PUT    /settings                        ← PredictionSettings            → PredictionSettings
//
// Errors are {"error": "message"} with a 4xx status; messages are fan-readable.

// ── Shared ───────────────────────────────────────────────────────────────────

// PredictionTeam is a team as shown on a card.
type PredictionTeam struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	ShortName string `json:"short_name"`
	Logo      string `json:"logo"`
}

// PredictionPlayerOption is a named option on a FIRST_TD market.
type PredictionPlayerOption struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	JerseyNumber int    `json:"jersey_number"`
	Position     string `json:"position"`
	Image        string `json:"image"`
	TeamSide     string `json:"team_side"` // HOME | AWAY | "" if not on either sheet
}

// ── Fan: rounds & card ───────────────────────────────────────────────────────

// PredictionRoundSummary is one row of the rounds list.
type PredictionRoundSummary struct {
	ID           string     `json:"id"`
	Name         string     `json:"name"`
	Status       string     `json:"status"` // DRAFT | OPEN | CLOSED (DRAFT only on the admin list)
	MatchCount   int        `json:"match_count"`
	FirstKickoff *time.Time `json:"first_kickoff,omitempty"`
	LastKickoff  *time.Time `json:"last_kickoff,omitempty"`
	Players      int        `json:"players"` // distinct fans with at least one pick
	// Open (not locked) when at least one of its matches hasn't kicked off yet
	// and the round's closing time hasn't passed.
	AcceptingPicks bool `json:"accepting_picks"`
	// ClosesAt is when picks stop for the whole round: the admin's chosen time,
	// or by default the first kickoff. ClosesAtCustom says it was set by hand.
	ClosesAt       *time.Time `json:"closes_at,omitempty"`
	ClosesAtCustom bool       `json:"closes_at_custom"`
}

// PredictionMatchFacts is what the system currently knows about a match. It is
// the same for every fan. Results arrive whenever stats are entered — during the
// match or afterwards — so there is no "live" promise; UpdatedAt says how fresh
// this is.
type PredictionMatchFacts struct {
	Status     string `json:"status"` // SCHEDULED | LIVE | FINISHED | POSTPONED
	HomeScore  *int   `json:"home_score"`
	AwayScore  *int   `json:"away_score"`
	HasPlayLog bool   `json:"has_play_log"`
	HomeXP     int    `json:"home_xp"`
	AwayXP     int    `json:"away_xp"`
	// "" until a scoring play is logged. HOME | AWAY.
	FirstScoreSide string `json:"first_score_side"`
	// Display name of the first touchdown scorer, "" until one is logged.
	FirstTDPlayer string `json:"first_td_player"`
	// Confirmed: results are final and picks have settled. Until then every
	// verdict on the card is provisional.
	Confirmed  bool       `json:"confirmed"`
	Voided     bool       `json:"voided"`
	VoidReason string     `json:"void_reason,omitempty"`
	UpdatedAt  *time.Time `json:"updated_at,omitempty"`
}

// PredictionMyPick is the signed-in fan's pick on a market.
type PredictionMyPick struct {
	Pick   domain.Pick `json:"pick"`
	Banker bool        `json:"banker"`
	// PENDING | CLINCHED | BUSTED | WON | LOST | VOID — see domain.PickState.
	// CLINCHED/BUSTED are provisional; WON/LOST/VOID are settled.
	State   string `json:"state"`
	Points  int    `json:"points"` // provisional unless Settled
	Settled bool   `json:"settled"`
}

// PredictionMarketView is one question on the card.
type PredictionMarketView struct {
	ID       string   `json:"id"`
	Kind     string   `json:"kind"` // MATCH_RESULT | TOTAL_OU | MATCH_XP_OU | TEAM_XP_OU | FIRST_SCORE | FIRST_TD
	Line     *float64 `json:"line,omitempty"`
	TeamSide string   `json:"team_side,omitempty"` // TEAM_XP_OU: HOME | AWAY
	// CUSTOM scenarios: the admin's question and the answers to choose from. A
	// pick is {"option": "<one of Options>"}.
	Question string   `json:"question,omitempty"`
	Options  []string `json:"options,omitempty"`
	// FIRST_TD options; anyone else who scores first is "OTHER".
	Players []PredictionPlayerOption `json:"players,omitempty"`
	// Bonus markets count against the fan's bonus allowance; MATCH_RESULT doesn't.
	IsBonus bool `json:"is_bonus"`
	// What the question is worth if right (before the banker).
	Points int `json:"points"`
	// Only for MATCH_RESULT: extra points for also calling the margin band.
	BandPoints int `json:"band_points,omitempty"`
	// How many fans picked each option, for the crowd bar. Keys are option ids:
	// HOME/AWAY/DRAW, OVER/UNDER, NONE, a player id, OTHER. Only shown to fans
	// once the match has kicked off (so it can't be copied before locking).
	Crowd map[string]int    `json:"crowd,omitempty"`
	Mine  *PredictionMyPick `json:"mine,omitempty"`
}

// PredictionMatchView is one fixture on the card.
type PredictionMatchView struct {
	MatchID   string         `json:"match_id"`
	Home      PredictionTeam `json:"home"`
	Away      PredictionTeam `json:"away"`
	StartTime time.Time      `json:"start_time"`
	Venue     string         `json:"venue"`
	// Locked: kicked off (or no longer scheduled). Picks on it can't change.
	Locked  bool                   `json:"locked"`
	Facts   PredictionMatchFacts   `json:"facts"`
	Markets []PredictionMarketView `json:"markets"`
}

// PredictionMe is the signed-in fan's standing on a round.
type PredictionMe struct {
	BonusUsed         int  `json:"bonus_used"`
	BonusAllowed      int  `json:"bonus_allowed"`
	BankerUsed        int  `json:"banker_used"`
	BankerAllowed     int  `json:"banker_allowed"`
	PicksMade         int  `json:"picks_made"`
	SettledPoints     int  `json:"settled_points"`
	ProvisionalPoints int  `json:"provisional_points"` // clinched, not yet confirmed
	TiebreakerTotal   *int `json:"tiebreaker_total,omitempty"`
}

// PredictionCard is a whole round as a fan sees it.
type PredictionCard struct {
	Round PredictionRoundSummary `json:"round"`
	// Bonus picks and bankers allowed per fan (also in Me, but present for
	// signed-out visitors so the page can explain the rules).
	BonusPicks int `json:"bonus_picks"`
	Bankers    int `json:"bankers"`
	// The tie-breaker match, if one is set: fans guess its combined score.
	Tiebreaker *PredictionTiebreaker `json:"tiebreaker,omitempty"`
	Matches    []PredictionMatchView `json:"matches"`
	// nil when signed out.
	Me *PredictionMe `json:"me,omitempty"`
	// Scoring table, for the rules panel.
	Points domain.PredictionPoints `json:"points"`
	// When this payload was built.
	GeneratedAt time.Time `json:"generated_at"`
}

// PredictionTiebreaker describes the tie-breaker question.
type PredictionTiebreaker struct {
	MatchID string         `json:"match_id"`
	Home    PredictionTeam `json:"home"`
	Away    PredictionTeam `json:"away"`
	Locked  bool           `json:"locked"`
	// Actual combined score once known (confirmed); nil before.
	ActualTotal *int `json:"actual_total,omitempty"`
}

// SavePickRequest is one pick on a card being saved.
type SavePickRequest struct {
	MarketID string      `json:"market_id" binding:"required"`
	Pick     domain.Pick `json:"pick"`
	Banker   bool        `json:"banker"`
}

// SaveCardRequest replaces the fan's picks on every UNLOCKED market of the round:
// markets omitted from `picks` have their pick removed; picks on locked markets
// are kept as they are and cannot be changed (they still count toward the
// bonus/banker allowance). Send the whole card every time.
type SaveCardRequest struct {
	Picks           []SavePickRequest `json:"picks"`
	TiebreakerTotal *int              `json:"tiebreaker_total"`
}

// PredictionUpdatedEvent is the SSE payload on /rounds/:id/stream. It only says
// "something changed — refetch the card"; it carries no results itself.
type PredictionUpdatedEvent struct {
	RoundID   string    `json:"round_id"`
	MatchID   string    `json:"match_id"`
	UpdatedAt time.Time `json:"updated_at"`
}

// ── Fan: leaderboard ─────────────────────────────────────────────────────────

type PredictionLeaderboardRow struct {
	Rank          int    `json:"rank"`
	UserID        string `json:"user_id"`
	Name          string `json:"name"` // display name, e.g. "Jane D."
	SettledPoints int    `json:"settled_points"`
	// Picks that earned points / picks that have settled — a strike rate.
	CorrectPicks int `json:"correct_picks"`
	SettledPicks int `json:"settled_picks"`
	// Tie-breaker distance from the actual score; nil if not applicable.
	TiebreakerDiff *int `json:"tiebreaker_diff,omitempty"`
	// False for staff (admins, stat-keepers) who enter the data that decides
	// results: they can play and appear here but aren't prize-eligible.
	PrizeEligible bool `json:"prize_eligible"`
	IsMe          bool `json:"is_me"`
}

type PredictionLeaderboard struct {
	Scope   string                     `json:"scope"` // "round" | "season"
	RoundID string                     `json:"round_id,omitempty"`
	Rows    []PredictionLeaderboardRow `json:"rows"`
	// The signed-in fan's row, even when outside the top `limit`.
	Me    *PredictionLeaderboardRow `json:"me,omitempty"`
	Total int                       `json:"total"` // fans on the board
}

// PredictionPointsInfo is the public points table.
type PredictionPointsInfo struct {
	Points     domain.PredictionPoints `json:"points"`
	BonusPicks int                     `json:"bonus_picks"`
	Bankers    int                     `json:"bankers"`
}

// ── Admin ────────────────────────────────────────────────────────────────────

type CreatePredictionRoundRequest struct {
	Name              string  `json:"name" binding:"required"`
	EventDayID        *string `json:"event_day_id"`
	BonusPicks        *int    `json:"bonus_picks"`
	Bankers           *int    `json:"bankers"`
	TiebreakerMatchID *string `json:"tiebreaker_match_id"`
	// When picks close for the round. Omit for the default, the first kickoff.
	ClosesAt *time.Time `json:"closes_at"`
}

type UpdatePredictionRoundRequest struct {
	Name              *string `json:"name"`
	EventDayID        *string `json:"event_day_id"`
	BonusPicks        *int    `json:"bonus_picks"`
	Bankers           *int    `json:"bankers"`
	TiebreakerMatchID *string `json:"tiebreaker_match_id"`
	// Send true to clear the tie-breaker match / event day.
	ClearTiebreaker bool `json:"clear_tiebreaker"`
	ClearEventDay   bool `json:"clear_event_day"`
	// ClosesAt sets when picks close; ClearClosesAt returns to the default (first kickoff).
	ClosesAt      *time.Time `json:"closes_at"`
	ClearClosesAt bool       `json:"clear_closes_at"`
}

// GenerateMarketsRequest builds the standard market set for the given matches:
// winner+margin, total points, first score, first TD (featured players from the
// team sheets), match extra points, and each team's extra points. Lines are
// suggested from recent results and rounded to .5. Existing markets are kept.
type GenerateMarketsRequest struct {
	MatchIDs []string `json:"match_ids" binding:"required,min=1"`
}

// PredictionMarketRequest creates or edits one market.
type PredictionMarketRequest struct {
	MatchID           string   `json:"match_id"` // create only
	Kind              string   `json:"kind"`     // create only
	Line              *float64 `json:"line"`
	TeamSide          string   `json:"team_side"` // create only
	FeaturedPlayerIDs []string `json:"featured_player_ids"`
	// CUSTOM scenarios (kind "CUSTOM"): question, 2 to 6 options, points for a right answer.
	// Editable only while no fan has picked on it.
	Question string   `json:"question"`
	Options  []string `json:"options"`
	Points   int      `json:"points"`
}

// SetMarketAnswerRequest records which option of a CUSTOM scenario came true.
// An empty answer clears it.
type SetMarketAnswerRequest struct {
	Answer string `json:"answer"`
}

// PredictionAdminMarket is a market on the admin builder.
type PredictionAdminMarket struct {
	ID                string                   `json:"id"`
	MatchID           string                   `json:"match_id"`
	Kind              string                   `json:"kind"`
	Line              *float64                 `json:"line,omitempty"`
	TeamSide          string                   `json:"team_side,omitempty"`
	FeaturedPlayerIDs []string                 `json:"featured_player_ids,omitempty"`
	Players           []PredictionPlayerOption `json:"players,omitempty"`
	Question          string                   `json:"question,omitempty"` // CUSTOM
	Options           []string                 `json:"options,omitempty"`  // CUSTOM
	Answer            string                   `json:"answer,omitempty"`   // CUSTOM: the option that came true, "" if not set yet
	Points            int                      `json:"points,omitempty"`   // CUSTOM: worth if right
	Picks             int                      `json:"picks"`              // fans who've picked — editing/deleting is blocked once > 0
	// Label is a ready-to-show summary, e.g. "Total points over/under 38.5".
	Label string `json:"label"`
}

// PredictionMatchAdmin is a match's prediction state for the admin.
type PredictionMatchAdmin struct {
	MatchID   string               `json:"match_id"`
	Home      PredictionTeam       `json:"home"`
	Away      PredictionTeam       `json:"away"`
	StartTime time.Time            `json:"start_time"`
	Facts     PredictionMatchFacts `json:"facts"`
	RoundID   string               `json:"round_id,omitempty"`
	RoundName string               `json:"round_name,omitempty"`
	Picks     int                  `json:"picks"`
	// Days since the match was marked FINISHED without results being confirmed.
	WaitingDays int                     `json:"waiting_days"`
	ConfirmedAt *time.Time              `json:"confirmed_at,omitempty"`
	Warnings    []string                `json:"warnings,omitempty"` // e.g. "No play log entered yet"
	Markets     []PredictionAdminMarket `json:"markets,omitempty"`
}

// PredictionAdminRound is a round on the admin builder.
type PredictionAdminRound struct {
	Round             PredictionRoundSummary `json:"round"`
	EventDayID        *string                `json:"event_day_id,omitempty"`
	BonusPicks        int                    `json:"bonus_picks"`
	Bankers           int                    `json:"bankers"`
	TiebreakerMatchID *string                `json:"tiebreaker_match_id,omitempty"`
	Matches           []PredictionMatchAdmin `json:"matches"`
}

// PredictionMatchOption is a fixture the admin can add to a round.
type PredictionMatchOption struct {
	MatchID        string         `json:"match_id"`
	Home           PredictionTeam `json:"home"`
	Away           PredictionTeam `json:"away"`
	StartTime      time.Time      `json:"start_time"`
	Status         string         `json:"status"`
	InAnotherRound bool           `json:"in_another_round"`
}

type ConfirmResultsRequest struct {
	// false un-confirms (to correct stats), re-opening the picks as provisional.
	Confirmed bool `json:"confirmed"`
}

type VoidMatchRequest struct {
	Voided bool   `json:"voided"`
	Reason string `json:"reason"`
}

// PredictionSettings is the points table the admin can tune.
type PredictionSettings struct {
	Points domain.PredictionPoints `json:"points"`
}
