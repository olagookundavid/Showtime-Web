// Package domain holds Clubs Arena's models and its pure rules (standings,
// fixtures, team sheets, contracts, the playoff bracket). It imports nothing from
// the rest of Showtime so the whole product can be lifted out later.
package domain

import "time"

// Season statuses.
const (
	SeasonSetup     = "setup"
	SeasonActive    = "active"
	SeasonPlayoffs  = "playoffs"
	SeasonCompleted = "completed"
)

// Match stages and statuses.
const (
	StageLeague  = "league"
	StageQuarter = "quarter"
	StageSemi    = "semi"
	StageFinal   = "final"

	MatchScheduled = "scheduled"
	MatchCompleted = "completed"
	MatchForfeit   = "forfeit"
	MatchPostponed = "postponed"
)

// Contract statuses.
const (
	ContractAwaitingRelease = "awaiting_release"
	ContractAwaitingPlayer  = "awaiting_player"
	ContractSigned          = "signed"
	ContractRejected        = "rejected"
	ContractReleaseDeclined = "release_declined"
	ContractWithdrawn       = "withdrawn"
)

// Squad roles.
const (
	RoleFirstTeam = "first_team"
	RoleRotation  = "rotation"
	RoleReserve   = "reserve"
)

// Team sheet statuses.
const (
	SheetDraft     = "draft"
	SheetSubmitted = "submitted"
)

// Positions a player can be registered at.
var Positions = []string{"GK", "CB", "LB", "RB", "LWB", "RWB", "CDM", "CM", "CAM", "LM", "RM", "LW", "RW", "ST"}

// Platforms players compete on.
var Platforms = []string{"PS", "XBOX", "PC"}

func contains(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}

func ValidPosition(p string) bool { return contains(Positions, p) }
func ValidPlatform(p string) bool { return contains(Platforms, p) }
func ValidSquadRole(r string) bool {
	return r == RoleFirstTeam || r == RoleRotation || r == RoleReserve
}

type Season struct {
	ID       string  `json:"id"`
	Number   int     `json:"number"`
	Name     string  `json:"name"`
	StartsOn *string `json:"starts_on"`
	EndsOn   *string `json:"ends_on"`
	Status   string  `json:"status"`
	// MatchSlots is the weekly calendar every division of the season plays to:
	// any number of slots, each a weekday and a kick-off time (Lagos time). Each
	// match is given its own slot in turn.
	MatchSlots []MatchSlot `json:"match_slots"`
	// PrizeCurrency is the symbol shown before every prize amount, e.g. "$".
	PrizeCurrency string  `json:"prize_currency"`
	Prizes        []Prize `json:"prizes"`
	// MaxManagers is how many managers each club may have while this is the
	// current season. Lowering it removes nobody: a club over the limit just
	// can't add more.
	MaxManagers int        `json:"max_managers"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	Divisions   []Division `json:"divisions,omitempty"`
}

// DefaultMaxManagers and MaxManagersCap bound a season's managers-per-club limit.
const (
	DefaultMaxManagers = 1
	MaxManagersCap     = 10
)

// Prize is something the organiser has put up for a season, for any place or
// award they like ("Regular Season Winner", "Highest Goal Scorer"). Only listed
// prizes are shown publicly.
type Prize struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Amount    int64  `json:"amount"`
	SortOrder int    `json:"sort_order"`
}

type Division struct {
	ID           string `json:"id"`
	SeasonID     string `json:"season_id"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	SortOrder    int    `json:"sort_order"`
	PlayoffSpots int    `json:"playoff_spots"`
	// MatchSlots is the season's weekly calendar, copied here for convenience.
	MatchSlots []MatchSlot `json:"match_slots"`
	ClubIDs    []string    `json:"club_ids"`
	ClubCount  int         `json:"club_count"`
	// Locked is true once any of the division's matches has a result, which is
	// when clubs stop being movable.
	Locked bool `json:"locked"`
}

// RuleSection is one numbered heading in the league rulebook (e.g. "1.0
// Administration and eligibility"), holding the rule items under it.
type RuleSection struct {
	ID        string     `json:"id"`
	Number    string     `json:"number"`
	Title     string     `json:"title"`
	SortOrder int        `json:"sort_order"`
	Items     []RuleItem `json:"items"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

// RuleItem is one numbered rule (e.g. "1.1") under a RuleSection. Inactive
// items are drafts: kept for editing but left out of the public rulebook.
type RuleItem struct {
	ID        string    `json:"id"`
	SectionID string    `json:"section_id"`
	Number    string    `json:"number"`
	Body      string    `json:"body"`
	SortOrder int       `json:"sort_order"`
	Active    bool      `json:"active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Club struct {
	ID          string `json:"id"`
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Short       string `json:"short"`
	Color       string `json:"color"`
	CrestURL    string `json:"crest_url"`
	FoundedYear *int   `json:"founded_year"`
	// Managers are the people who run the club, oldest first. All have the same
	// powers. Left out of the public pages.
	Managers []ClubManager `json:"managers,omitempty"`
	// PendingInvites is set for staff only: people emailed a sign-up link to
	// manage the club. Each one holds a manager seat.
	PendingInvites []Invite `json:"pending_invites,omitempty"`
	// ManagerLimit is set for staff only: how many managers the current season
	// allows each club.
	ManagerLimit int       `json:"manager_limit,omitempty"`
	Status       string    `json:"status"`
	DivisionID   *string   `json:"division_id,omitempty"`
	DivisionName string    `json:"division_name,omitempty"`
	SquadSize    int       `json:"squad_size"`
	HasPlayed    bool      `json:"has_played"`
	CreatedAt    time.Time `json:"created_at"`
}

// ClubManager is one person who manages a club.
type ClubManager struct {
	UserID  string    `json:"user_id"`
	Name    string    `json:"name"`
	Email   string    `json:"email"`
	AddedAt time.Time `json:"added_at"`
}

// HasManager reports whether the user is one of the club's managers.
func (c *Club) HasManager(userID string) bool {
	for _, m := range c.Managers {
		if m.UserID == userID {
			return true
		}
	}
	return false
}

type Player struct {
	ID     string  `json:"id"`
	UserID *string `json:"user_id"`
	// PendingInvite is set for staff only: the person has been emailed a sign-up link.
	PendingInvite   *Invite   `json:"pending_invite,omitempty"`
	Gamertag        string    `json:"gamertag"`
	EAID            string    `json:"ea_id"`
	Platform        string    `json:"platform"`
	PrimaryPosition string    `json:"primary_position"`
	AvatarURL       string    `json:"avatar_url"`
	ClubID          *string   `json:"club_id"`
	ClubSlug        string    `json:"club_slug,omitempty"`
	ClubName        string    `json:"club_name,omitempty"`
	ClubShort       string    `json:"club_short,omitempty"`
	ClubColor       string    `json:"club_color,omitempty"`
	ShirtNumber     *int      `json:"shirt_number"`
	SquadRole       string    `json:"squad_role,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
}

// Registration is a player's membership of a club.
type Registration struct {
	ID          string     `json:"id"`
	PlayerID    string     `json:"player_id"`
	ClubID      string     `json:"club_id"`
	SeasonID    string     `json:"season_id"`
	ShirtNumber int        `json:"shirt_number"`
	SquadRole   string     `json:"squad_role"`
	ContractID  *string    `json:"contract_id"`
	StartedAt   time.Time  `json:"started_at"`
	EndedAt     *time.Time `json:"ended_at"`
}

type Match struct {
	ID           string     `json:"id"`
	SeasonID     string     `json:"season_id"`
	DivisionID   string     `json:"division_id"`
	DivisionName string     `json:"division_name,omitempty"`
	Stage        string     `json:"stage"`
	Matchweek    int        `json:"matchweek"`
	HomeClubID   *string    `json:"home_club_id"`
	AwayClubID   *string    `json:"away_club_id"`
	Home         *ClubRef   `json:"home"`
	Away         *ClubRef   `json:"away"`
	KickoffAt    *time.Time `json:"kickoff_at"`
	Status       string     `json:"status"`
	HomeScore    *int       `json:"home_score"`
	AwayScore    *int       `json:"away_score"`
	// PenaltyWinner is "home" or "away" when a knockout finished level.
	PenaltyWinner *string `json:"penalty_winner"`
	FeedsMatchID  *string `json:"feeds_match_id"`
	FeedsSlot     *string `json:"feeds_slot"`
}

// ClubRef is the small club summary shown next to a match or a table row.
type ClubRef struct {
	ID       string `json:"id"`
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	Short    string `json:"short"`
	Color    string `json:"color"`
	CrestURL string `json:"crest_url"`
}

// Played reports whether the match has a result that counts.
func (m *Match) Played() bool {
	return (m.Status == MatchCompleted || m.Status == MatchForfeit) && m.HomeScore != nil && m.AwayScore != nil
}

type PlayerStat struct {
	MatchID  string            `json:"match_id"`
	PlayerID string            `json:"player_id"`
	ClubID   string            `json:"club_id"`
	Gamertag string            `json:"gamertag,omitempty"`
	Position string            `json:"position,omitempty"` // the player's main position, not the slot they filled that match
	Started  bool              `json:"started"`
	Goals    int               `json:"goals"`
	Assists  int               `json:"assists"`
	Rating   *float64          `json:"rating"`
	MOTM     bool              `json:"motm"`
	Detail   *PlayerStatDetail `json:"detail,omitempty"`
}

// PlayerStatDetail is the full EA FC-style breakdown for one player in one
// match, beyond goals/assists/rating. Every field is optional: an admin fills
// in only what they have. The goalkeeping fields only mean something for
// whoever played in goal that match.
type PlayerStatDetail struct {
	Shots              *int     `json:"shots,omitempty"`
	ShotAccuracy       *float64 `json:"shot_accuracy,omitempty"`
	Passes             *int     `json:"passes,omitempty"`
	PassAccuracy       *float64 `json:"pass_accuracy,omitempty"`
	Dribbles           *int     `json:"dribbles,omitempty"`
	DribbleSuccessRate *float64 `json:"dribble_success_rate,omitempty"`
	Tackles            *int     `json:"tackles,omitempty"`
	TackleSuccessRate  *float64 `json:"tackle_success_rate,omitempty"`
	Offsides           *int     `json:"offsides,omitempty"`
	FoulsCommitted     *int     `json:"fouls_committed,omitempty"`
	PossessionWon      *int     `json:"possession_won,omitempty"`
	PossessionLost     *int     `json:"possession_lost,omitempty"`
	MinutesPlayed      *int     `json:"minutes_played,omitempty"`
	DistanceCoveredKm  *float64 `json:"distance_covered_km,omitempty"`
	DistanceSprintedKm *float64 `json:"distance_sprinted_km,omitempty"`

	GKShotsAgainst          *int           `json:"gk_shots_against,omitempty"`
	GKShotsOnTarget         *int           `json:"gk_shots_on_target,omitempty"`
	GKSaves                 *int           `json:"gk_saves,omitempty"`
	GKGoalsConceded         *int           `json:"gk_goals_conceded,omitempty"`
	GKSaveSuccessRate       *float64       `json:"gk_save_success_rate,omitempty"`
	GKPunchSaves            *int           `json:"gk_punch_saves,omitempty"`
	GKRushSaves             *int           `json:"gk_rush_saves,omitempty"`
	GKPenaltySaves          *int           `json:"gk_penalty_saves,omitempty"`
	GKPenaltyGoalsConceded  *int           `json:"gk_penalty_goals_conceded,omitempty"`
	GKShootoutSaves         *int           `json:"gk_shootout_saves,omitempty"`
	GKShootoutGoalsConceded *int           `json:"gk_shootout_goals_conceded,omitempty"`
	GKPunchClearance        *int           `json:"gk_punch_clearance,omitempty"`
	GKCrossClaims           *int           `json:"gk_cross_claims,omitempty"`
	GKShotTypesSaved        map[string]int `json:"gk_shot_types_saved,omitempty"`
}

// PlayerSeasonStats is one player's totals, grouped by the club they played for.
type PlayerSeasonStats struct {
	PlayerID    string   `json:"player_id"`
	Gamertag    string   `json:"gamertag"`
	Position    string   `json:"position"`
	ClubID      string   `json:"club_id"`
	ClubName    string   `json:"club_name"`
	ClubShort   string   `json:"club_short"`
	ClubColor   string   `json:"club_color"`
	ShirtNumber *int     `json:"shirt_number"`
	AvatarURL   string   `json:"avatar_url"`
	Apps        int      `json:"apps"`
	Goals       int      `json:"goals"`
	Assists     int      `json:"assists"`
	AvgRating   *float64 `json:"avg_rating"`
	MOTMs       int      `json:"motms"`
	// Detail is the season's full stat breakdown: counts summed and
	// percentages/distances/minutes averaged across every match counted above.
	Detail *PlayerStatDetail `json:"detail,omitempty"`
}

type Contract struct {
	ID           string          `json:"id"`
	SeasonID     string          `json:"season_id"`
	PlayerID     string          `json:"player_id"`
	PlayerName   string          `json:"player_name"`
	ClubID       string          `json:"club_id"`
	ClubName     string          `json:"club_name"`
	ClubShort    string          `json:"club_short"`
	ClubColor    string          `json:"club_color"`
	FromClubID   *string         `json:"from_club_id"`
	FromClubName string          `json:"from_club_name,omitempty"`
	SquadRole    string          `json:"squad_role"`
	EndDate      string          `json:"end_date"`
	FeeNGN       int64           `json:"fee_ngn"`
	Terms        string          `json:"terms"`
	Status       string          `json:"status"`
	Signature    string          `json:"signature"`
	SignedAt     *time.Time      `json:"signed_at"`
	Reason       string          `json:"reason"`
	CreatedAt    time.Time       `json:"created_at"`
	UpdatedAt    time.Time       `json:"updated_at"`
	Events       []ContractEvent `json:"events,omitempty"`
}

type ContractEvent struct {
	Label string    `json:"label"`
	At    time.Time `json:"at"`
}

type TeamSheet struct {
	ID              string      `json:"id"`
	MatchID         string      `json:"match_id"`
	ClubID          string      `json:"club_id"`
	Formation       string      `json:"formation"`
	CaptainPlayerID *string     `json:"captain_player_id"`
	Status          string      `json:"status"`
	Revision        int         `json:"revision"`
	SubmittedAt     *time.Time  `json:"submitted_at"`
	ReviewReason    string      `json:"review_reason"`
	Starters        []SheetSlot `json:"starters"`
	Bench           []string    `json:"bench"`
	Errors          []string    `json:"errors,omitempty"`
}

// SheetSlot is one starting position: Index is the slot in the formation's order.
type SheetSlot struct {
	Index    int    `json:"index"`
	Position string `json:"position"`
	PlayerID string `json:"player_id"`
}

// Result report statuses.
const (
	ReportPending    = "pending"
	ReportAccepted   = "accepted"
	ReportRejected   = "rejected"
	ReportSuperseded = "superseded"
	ReportWithdrawn  = "withdrawn"
)

// ResultReport is a score (and optional player lines) that a player or manager
// of one of the two clubs sent in. It is a proposal: the match only counts once
// an organiser confirms it or enters the result directly.
type ResultReport struct {
	ID      string   `json:"id"`
	MatchID string   `json:"match_id"`
	ClubID  string   `json:"club_id"`
	Club    *ClubRef `json:"club"`
	// ReportedBy is the name on the reporter's account.
	ReportedBy    string       `json:"reported_by"`
	HomeScore     int          `json:"home_score"`
	AwayScore     int          `json:"away_score"`
	PenaltyWinner *string      `json:"penalty_winner"`
	Stats         []PlayerStat `json:"stats"`
	Note          string       `json:"note"`
	Status        string       `json:"status"`
	ReviewNote    string       `json:"review_note"`
	ReviewedAt    *time.Time   `json:"reviewed_at"`
	CreatedAt     time.Time    `json:"created_at"`
	UpdatedAt     time.Time    `json:"updated_at"`
}

// SameScore reports whether two reports give the same final score and shoot-out.
func (r ResultReport) SameScore(o ResultReport) bool {
	if r.HomeScore != o.HomeScore || r.AwayScore != o.AwayScore {
		return false
	}
	switch {
	case r.PenaltyWinner == nil && o.PenaltyWinner == nil:
		return true
	case r.PenaltyWinner == nil || o.PenaltyWinner == nil:
		return false
	}
	return *r.PenaltyWinner == *o.PenaltyWinner
}

// Invite is a pending invitation: staff chose someone with no Showtime account
// yet, so they were emailed a sign-up link. It is applied once they register.
type Invite struct {
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"created_at"`
}
