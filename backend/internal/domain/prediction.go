package domain

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

// Fan predictions — pure logic: pick kinds, validation, live grading, scoring.
//
// Nothing here touches the database or the clock. A grader takes a market, a
// fan's pick and a MatchSnapshot (the match as the system currently has it)
// and says where the pick stands. The service layer rebuilds the snapshot
// whenever stats change and regrades everything from scratch — never
// incrementally — because admins edit and delete plays to fix mistakes, so a
// pick that looked clinched can legitimately un-clinch.
//
// Stats are NOT guaranteed to be entered live: they may be logged during the
// match or afterwards. So nothing settles when the match ends — every verdict
// stays provisional until an admin marks the match's results confirmed.
// All markets are full-time; there are no half-time markets.
// See PLAN-predictions.md.

// PredictionKind is the type of question a market asks.
type PredictionKind string

const (
	// PredMatchResult: winner (or draw) plus a margin band. One per fixture.
	PredMatchResult PredictionKind = "MATCH_RESULT"
	// PredTotalOU: combined final points, over/under a line.
	PredTotalOU PredictionKind = "TOTAL_OU"
	// PredMatchXPOU: combined successful extra points, over/under a line.
	PredMatchXPOU PredictionKind = "MATCH_XP_OU"
	// PredTeamXPOU: one team's successful extra points, over/under its own line.
	PredTeamXPOU PredictionKind = "TEAM_XP_OU"
	// PredFirstScore: which team scores first (or nobody does).
	PredFirstScore PredictionKind = "FIRST_SCORE"
	// PredFirstTD: who scores the first touchdown (a featured player, any other
	// player, or no touchdown).
	PredFirstTD PredictionKind = "FIRST_TD"
	// PredCustom: a scenario the admin writes for one match (own question, own
	// options, own points). The admin records which option came true.
	PredCustom PredictionKind = "CUSTOM"
)

// IsMatchPick reports whether the kind is a "match pick" (one per fixture,
// always available) as opposed to a "bonus pick" the fan chooses from a menu,
// which counts against the per-round bonus allowance.
func (k PredictionKind) IsMatchPick() bool { return k == PredMatchResult }

// Valid reports whether k is a known kind.
func (k PredictionKind) Valid() bool {
	switch k {
	case PredMatchResult, PredTotalOU, PredMatchXPOU,
		PredTeamXPOU, PredFirstScore, PredFirstTD, PredCustom:
		return true
	}
	return false
}

// Sides and choices.
const (
	SideHome = "HOME"
	SideAway = "AWAY"
	SideDraw = "DRAW"
	// SideNone is "nobody": no team scored (FIRST_SCORE).
	SideNone = "NONE"

	ChoiceOver  = "OVER"
	ChoiceUnder = "UNDER"

	// First-TD pseudo players.
	FirstTDOther = "OTHER"
	FirstTDNone  = "NONE"
)

// MarginBands are the winning-margin bands: wins by 1–6, 7–12, 13–18, 19+.
// A draw has no band.
var MarginBands = []string{"1-6", "7-12", "13-18", "19+"}

// MarginBand returns who won and by how much, as a band. A draw is (SideDraw, "").
func MarginBand(home, away int) (side, band string) {
	d := home - away
	switch {
	case d == 0:
		return SideDraw, ""
	case d > 0:
		side = SideHome
	default:
		side = SideAway
		d = -d
	}
	switch {
	case d <= 6:
		band = "1-6"
	case d <= 12:
		band = "7-12"
	case d <= 18:
		band = "13-18"
	default:
		band = "19+"
	}
	return side, band
}

func validBand(b string) bool {
	for _, m := range MarginBands {
		if m == b {
			return true
		}
	}
	return false
}

// PredictionMarket is one question about one match.
type PredictionMarket struct {
	ID      string         `json:"id"`
	RoundID string         `json:"round_id,omitempty"`
	MatchID string         `json:"match_id"`
	Kind    PredictionKind `json:"kind"`

	// Line is the over/under line for the *_OU kinds. Must be a half-point
	// (38.5) so a result can never land exactly on it.
	Line *float64 `json:"line,omitempty"`
	// TeamSide is HOME or AWAY for TEAM_XP_OU.
	TeamSide string `json:"team_side,omitempty"`
	// FeaturedPlayerIDs are the named options on a FIRST_TD market. Anyone else
	// who scores first counts as "OTHER".
	FeaturedPlayerIDs []string `json:"featured_player_ids,omitempty"`

	// CUSTOM scenarios only. Question is what fans see, Options the answers they
	// choose from, Answer the option that came true ("" until the admin sets it)
	// and Points what a right answer is worth before the banker.
	Question string   `json:"question,omitempty"`
	Options  []string `json:"options,omitempty"`
	Answer   string   `json:"answer,omitempty"`
	Points   int      `json:"points,omitempty"`
}

// Limits on a custom scenario.
const (
	CustomMinOptions  = 2
	CustomMaxOptions  = 6
	CustomMaxQuestion = 140
	CustomMaxOption   = 40
	CustomMaxPoints   = 50
)

// Pick is a fan's answer. Which fields are used depends on the market kind.
type Pick struct {
	// Side: HOME/AWAY/DRAW for MATCH_RESULT; HOME/AWAY/NONE for FIRST_SCORE.
	Side string `json:"side,omitempty"`
	// Band: margin band for MATCH_RESULT when Side is HOME/AWAY. Optional — a
	// fan may call just the winner and forgo the band bonus.
	Band string `json:"band,omitempty"`
	// Choice: OVER or UNDER for the *_OU kinds.
	Choice string `json:"choice,omitempty"`
	// PlayerID: a featured player's ID, FirstTDOther or FirstTDNone for FIRST_TD.
	PlayerID string `json:"player_id,omitempty"`
	// Option: one of the market's Options for a CUSTOM scenario.
	Option string `json:"option,omitempty"`
}

var (
	ErrPredictionBadKind  = errors.New("unknown prediction kind")
	ErrPredictionBadLine  = errors.New("over/under line must be a half-point, e.g. 38.5")
	ErrPredictionBadPick  = errors.New("pick is not valid for this market")
	ErrPredictionBadSetup = errors.New("market is not set up correctly")
)

// ValidateMarket checks a market is well formed before it is published.
func ValidateMarket(m PredictionMarket) error {
	if !m.Kind.Valid() {
		return ErrPredictionBadKind
	}
	switch m.Kind {
	case PredTotalOU, PredMatchXPOU, PredTeamXPOU:
		if m.Line == nil || *m.Line < 0 || math.Abs(*m.Line-math.Floor(*m.Line)-0.5) > 1e-9 {
			return ErrPredictionBadLine
		}
	}
	if m.Kind == PredTeamXPOU && m.TeamSide != SideHome && m.TeamSide != SideAway {
		return fmt.Errorf("%w: team_side must be HOME or AWAY", ErrPredictionBadSetup)
	}
	if m.Kind == PredCustom {
		return validateCustom(m)
	}
	if m.Kind == PredFirstTD {
		if len(m.FeaturedPlayerIDs) == 0 {
			return fmt.Errorf("%w: first-TD market needs at least one featured player", ErrPredictionBadSetup)
		}
		seen := map[string]bool{}
		for _, id := range m.FeaturedPlayerIDs {
			if id == "" || id == FirstTDOther || id == FirstTDNone || seen[id] {
				return fmt.Errorf("%w: featured players must be distinct real players", ErrPredictionBadSetup)
			}
			seen[id] = true
		}
	}
	return nil
}

func validateCustom(m PredictionMarket) error {
	q := strings.TrimSpace(m.Question)
	if q == "" || len([]rune(q)) > CustomMaxQuestion {
		return fmt.Errorf("%w: write the question (up to %d characters)", ErrPredictionBadSetup, CustomMaxQuestion)
	}
	if len(m.Options) < CustomMinOptions || len(m.Options) > CustomMaxOptions {
		return fmt.Errorf("%w: give between %d and %d answers", ErrPredictionBadSetup, CustomMinOptions, CustomMaxOptions)
	}
	seen := map[string]bool{}
	for _, o := range m.Options {
		t := strings.TrimSpace(o)
		if t == "" || len([]rune(t)) > CustomMaxOption {
			return fmt.Errorf("%w: each answer needs 1 to %d characters", ErrPredictionBadSetup, CustomMaxOption)
		}
		k := strings.ToLower(t)
		if seen[k] {
			return fmt.Errorf("%w: two answers are the same", ErrPredictionBadSetup)
		}
		seen[k] = true
	}
	if m.Points < 1 || m.Points > CustomMaxPoints {
		return fmt.Errorf("%w: points must be between 1 and %d", ErrPredictionBadSetup, CustomMaxPoints)
	}
	if m.Answer != "" && !hasOption(m, m.Answer) {
		return fmt.Errorf("%w: the answer must be one of the options", ErrPredictionBadSetup)
	}
	return nil
}

func hasOption(m PredictionMarket, o string) bool {
	for _, x := range m.Options {
		if x == o {
			return true
		}
	}
	return false
}

// ValidatePick checks a fan's pick is a legal answer to the market. For
// FIRST_TD a named player must be one of the market's featured players (the
// service builds that list from the match's team sheets).
func ValidatePick(m PredictionMarket, p Pick) error {
	switch m.Kind {
	case PredMatchResult:
		switch p.Side {
		case SideHome, SideAway:
			if p.Band != "" && !validBand(p.Band) {
				return fmt.Errorf("%w: unknown margin band %q", ErrPredictionBadPick, p.Band)
			}
		case SideDraw:
			if p.Band != "" {
				return fmt.Errorf("%w: a draw has no margin band", ErrPredictionBadPick)
			}
		default:
			return fmt.Errorf("%w: choose HOME, AWAY or DRAW", ErrPredictionBadPick)
		}
		return nil
	case PredTotalOU, PredMatchXPOU, PredTeamXPOU:
		if p.Choice != ChoiceOver && p.Choice != ChoiceUnder {
			return fmt.Errorf("%w: choose OVER or UNDER", ErrPredictionBadPick)
		}
		return nil
	case PredFirstScore:
		if p.Side != SideHome && p.Side != SideAway && p.Side != SideNone {
			return fmt.Errorf("%w: choose HOME, AWAY or NONE", ErrPredictionBadPick)
		}
		return nil
	case PredCustom:
		if !hasOption(m, p.Option) {
			return fmt.Errorf("%w: not an option on this question", ErrPredictionBadPick)
		}
		return nil
	case PredFirstTD:
		if p.PlayerID == FirstTDOther || p.PlayerID == FirstTDNone {
			return nil
		}
		for _, id := range m.FeaturedPlayerIDs {
			if id == p.PlayerID {
				return nil
			}
		}
		return fmt.Errorf("%w: not an option on this market", ErrPredictionBadPick)
	}
	return ErrPredictionBadKind
}

// MatchSnapshot is the match as the system currently has it. The service builds
// it from the match row, team_match_stats, game_plays and the team sheets.
type MatchSnapshot struct {
	// Voided: postponed / abandoned / forfeited — every pick is void.
	Voided bool
	// MatchOver: the match has been marked FINAL. Its score is now the final
	// score as far as anyone knows, so score-based picks get a provisional
	// verdict — but the play log may still be incomplete or about to be entered.
	MatchOver bool
	// Confirmed: an admin has confirmed the match's prediction results, i.e. its
	// stats are fully entered. This — not MatchOver — is what settles picks into
	// WON / LOST / VOID. Confirmed implies the match is over.
	Confirmed bool

	HomeScore, AwayScore int

	// HasPlayLog: the match has at least one logged play. First score, first TD
	// and extra-point picks can only be graded from a play log; a match that is
	// confirmed without one voids those picks rather than guessing.
	HasPlayLog     bool
	HomeXP, AwayXP int

	FirstScoreSide  string // "" until a scoring play is logged
	FirstTDPlayerID string // "" until a touchdown is logged
	// FirstTDScorerUnknown: the first touchdown is logged but with no scorer on
	// the play. First-TD picks can't be graded, and must not pay out "no TD".
	FirstTDScorerUnknown bool

	// TeamSheetPlayerIDs is everyone on either team's sheet for this match. Nil
	// means unknown, in which case no first-TD pick is voided for absence.
	TeamSheetPlayerIDs map[string]bool
}

// over reports whether the match has ended, by either signal.
func (s MatchSnapshot) over() bool { return s.MatchOver || s.Confirmed }

// PickState is where a pick stands.
type PickState string

const (
	// StatePending: not decided yet.
	StatePending PickState = "PENDING"
	// StateClinched: winning on the stats entered so far. Provisional until the
	// match's results are confirmed — a late or corrected play can change it.
	StateClinched PickState = "CLINCHED"
	// StateBusted: losing on the stats entered so far (same provisional caveat).
	StateBusted PickState = "BUSTED"
	// StateWon / StateLost: settled — the match's results are confirmed.
	StateWon  PickState = "WON"
	StateLost PickState = "LOST"
	// StateVoid: no result. Scores nothing but is not a loss. Settled.
	StateVoid PickState = "VOID"
)

// Settled reports whether the state is final (counts toward leaderboards).
func (s PickState) Settled() bool {
	return s == StateWon || s == StateLost || s == StateVoid
}

// Result is a grader's verdict on one pick.
type Result struct {
	State PickState
	// WinnerRight / BandRight only apply to MATCH_RESULT; they let the scorer
	// give the winner points and the band bonus separately.
	WinnerRight bool
	BandRight   bool
}

// Grade works out where one pick stands against the current snapshot.
func Grade(m PredictionMarket, p Pick, snap MatchSnapshot) Result {
	if snap.Voided {
		return Result{State: StateVoid}
	}
	switch m.Kind {
	case PredMatchResult:
		return gradeMatchResult(p, snap)
	case PredTotalOU:
		// The score is known once the match is marked FINAL, so the under side
		// can be called (provisionally) then.
		return gradeOU(m, p, snap.HomeScore+snap.AwayScore, snap.over(), snap.Confirmed)
	case PredMatchXPOU, PredTeamXPOU:
		if snap.Confirmed && !snap.HasPlayLog {
			return Result{State: StateVoid}
		}
		v := snap.HomeXP + snap.AwayXP
		if m.Kind == PredTeamXPOU {
			v = snap.HomeXP
			if m.TeamSide == SideAway {
				v = snap.AwayXP
			}
		}
		// Extra points come from the play log, which may still be mid-entry
		// after the final whistle — so the under side waits for confirmation.
		return gradeOU(m, p, v, snap.Confirmed, snap.Confirmed)
	case PredFirstScore:
		return gradeFirstScore(p, snap)
	case PredFirstTD:
		return gradeFirstTD(m, p, snap)
	case PredCustom:
		return gradeCustom(m, p, snap)
	}
	return Result{State: StatePending}
}

// gradeCustom: the admin decides the outcome of a scenario by recording the
// answer. With no answer yet it stays pending; confirming the match without one
// voids the pick rather than guess.
func gradeCustom(m PredictionMarket, p Pick, snap MatchSnapshot) Result {
	if m.Answer == "" {
		if snap.Confirmed {
			return Result{State: StateVoid}
		}
		return Result{State: StatePending}
	}
	return decidedResult(p.Option == m.Answer, snap.Confirmed)
}

func gradeMatchResult(p Pick, snap MatchSnapshot) Result {
	// Nothing to call until the match is over — a lead can change every play.
	if !snap.over() {
		return Result{State: StatePending}
	}
	side, band := MarginBand(snap.HomeScore, snap.AwayScore)
	r := decidedResult(p.Side == side, snap.Confirmed)
	r.WinnerRight = p.Side == side
	r.BandRight = r.WinnerRight && side != SideDraw && p.Band != "" && p.Band == band
	return r
}

// gradeOU grades an over/under on a number that only ever goes up (points,
// extra points). valueFinal says the number can no longer move; settled turns a
// provisional verdict into won/lost.
//
//   - value above the line → OVER is decided immediately (UNDER is busted)
//   - value at/below the line and valueFinal → UNDER is decided
//   - otherwise pending
func gradeOU(m PredictionMarket, p Pick, value int, valueFinal, settled bool) Result {
	if m.Line == nil {
		return Result{State: StatePending}
	}
	var overWins bool
	switch {
	case float64(value) > *m.Line:
		overWins = true
	case valueFinal:
		overWins = false
	default:
		return Result{State: StatePending}
	}
	return decidedResult((p.Choice == ChoiceOver) == overWins, settled)
}

func gradeFirstScore(p Pick, snap MatchSnapshot) Result {
	switch {
	case snap.Confirmed && !snap.HasPlayLog:
		// Confirmed on the score alone — who scored first is unknowable.
		return Result{State: StateVoid}
	case snap.FirstScoreSide != "":
		return decidedResult(p.Side == snap.FirstScoreSide, snap.Confirmed)
	case snap.Confirmed && snap.HomeScore+snap.AwayScore > 0:
		// Points on the board but no scoring play in the log: the data doesn't
		// add up, so void rather than pay out "no score".
		return Result{State: StateVoid}
	case snap.Confirmed:
		// Confirmed 0–0.
		return decidedResult(p.Side == SideNone, true)
	}
	return Result{State: StatePending}
}

func gradeFirstTD(m PredictionMarket, p Pick, snap MatchSnapshot) Result {
	if snap.Confirmed && !snap.HasPlayLog {
		return Result{State: StateVoid}
	}
	if snap.FirstTDScorerUnknown {
		if snap.Confirmed {
			return Result{State: StateVoid}
		}
		return Result{State: StatePending}
	}
	// A named player who isn't on either team sheet could never have scored:
	// that pick is void, not lost.
	if snap.TeamSheetPlayerIDs != nil && isFeatured(m, p.PlayerID) && !snap.TeamSheetPlayerIDs[p.PlayerID] {
		if snap.Confirmed {
			return Result{State: StateVoid}
		}
		return Result{State: StatePending}
	}
	switch {
	case snap.FirstTDPlayerID != "":
		actual := FirstTDOther
		if isFeatured(m, snap.FirstTDPlayerID) {
			actual = snap.FirstTDPlayerID
		}
		return decidedResult(p.PlayerID == actual, snap.Confirmed)
	case snap.Confirmed:
		return decidedResult(p.PlayerID == FirstTDNone, true)
	}
	return Result{State: StatePending}
}

func isFeatured(m PredictionMarket, playerID string) bool {
	for _, id := range m.FeaturedPlayerIDs {
		if id == playerID {
			return true
		}
	}
	return false
}

// decidedResult maps a decided outcome to a state: provisional (clinched or
// busted) until the results are confirmed, settled (won or lost) after.
func decidedResult(won, settled bool) Result {
	switch {
	case won && settled:
		return Result{State: StateWon}
	case won:
		return Result{State: StateClinched}
	case settled:
		return Result{State: StateLost}
	}
	return Result{State: StateBusted}
}

// ── Scoring ─────────────────────────────────────────────────────────────────

// PredictionPoints is the per-pick point table. Commissioner-tunable; these are
// the starting values from PLAN-predictions.md.
type PredictionPoints struct {
	Winner      int `json:"winner"`
	MarginBand  int `json:"margin_band"` // bonus on top of a correct winner
	TotalOU     int `json:"total_ou"`
	MatchXPOU   int `json:"match_xp_ou"`
	TeamXPOU    int `json:"team_xp_ou"`
	FirstScore  int `json:"first_score"`
	FirstTD     int `json:"first_td"`
	BankerMulti int `json:"banker_multiplier"`
}

// DefaultPredictionPoints are the launch values.
func DefaultPredictionPoints() PredictionPoints {
	return PredictionPoints{
		Winner: 3, MarginBand: 5, TotalOU: 3, MatchXPOU: 3,
		TeamXPOU: 3, FirstScore: 2, FirstTD: 8, BankerMulti: 2,
	}
}

// Score returns the points a graded pick is worth. Clinched picks return their
// provisional points (shown on the card); only settled picks should be summed
// into the leaderboard. Void, lost, busted and pending score nothing.
func (pp PredictionPoints) Score(kind PredictionKind, r Result, banker bool) int {
	pts := 0
	if kind == PredMatchResult {
		// WinnerRight is only set once the match is over (clinched or won).
		if r.WinnerRight {
			pts = pp.Winner
			if r.BandRight {
				pts += pp.MarginBand
			}
		}
	} else if r.State == StateWon || r.State == StateClinched {
		pts = pp.forKind(kind)
	}
	if banker && pts > 0 {
		pts *= pp.BankerMulti
	}
	return pts
}

// PointsFor is what a correct pick on a market of this kind is worth (before
// the banker). For MATCH_RESULT that is the winner points; the margin band is a
// bonus on top (MarginBand).
func (pp PredictionPoints) PointsFor(k PredictionKind) int {
	if k == PredMatchResult {
		return pp.Winner
	}
	return pp.forKind(k)
}

// ScoreMarket is Score for a specific market, so a custom scenario is worth the
// points its author set.
func (pp PredictionPoints) ScoreMarket(m PredictionMarket, r Result, banker bool) int {
	if m.Kind != PredCustom {
		return pp.Score(m.Kind, r, banker)
	}
	pts := 0
	if r.State == StateWon || r.State == StateClinched {
		pts = m.Points
	}
	if banker && pts > 0 {
		pts *= pp.BankerMulti
	}
	return pts
}

// PointsForMarket is PointsFor for a specific market.
func (pp PredictionPoints) PointsForMarket(m PredictionMarket) int {
	if m.Kind == PredCustom {
		return m.Points
	}
	return pp.PointsFor(m.Kind)
}

func (pp PredictionPoints) forKind(k PredictionKind) int {
	switch k {
	case PredTotalOU:
		return pp.TotalOU
	case PredMatchXPOU:
		return pp.MatchXPOU
	case PredTeamXPOU:
		return pp.TeamXPOU
	case PredFirstScore:
		return pp.FirstScore
	case PredFirstTD:
		return pp.FirstTD
	}
	return 0
}

// ── Card rules ──────────────────────────────────────────────────────────────

// CardPick is one pick on a fan's card for a round, as the card validator sees it.
type CardPick struct {
	MarketID string
	MatchID  string
	Kind     PredictionKind
	Banker   bool
}

// CardRules are the per-round limits that keep every fan on equal footing.
type CardRules struct {
	// BonusPicks is how many bonus (non-match-result) picks a fan may make.
	BonusPicks int
	// Bankers is how many picks may carry the banker multiplier.
	Bankers int
}

// DefaultCardRules: 3 bonus picks and 1 banker per round.
func DefaultCardRules() CardRules { return CardRules{BonusPicks: 3, Bankers: 1} }

// ValidateCard checks a whole card against the round limits: one pick per
// market, one match-result pick per fixture, the bonus allowance and the banker
// allowance. Per-pick legality is ValidatePick's job.
func ValidateCard(picks []CardPick, rules CardRules) error {
	seenMarket := map[string]bool{}
	matchResultFor := map[string]bool{}
	bonus, bankers := 0, 0
	for _, p := range picks {
		if seenMarket[p.MarketID] {
			return errors.New("only one pick per question")
		}
		seenMarket[p.MarketID] = true
		if p.Kind.IsMatchPick() {
			if matchResultFor[p.MatchID] {
				return errors.New("only one winner pick per fixture")
			}
			matchResultFor[p.MatchID] = true
		} else {
			bonus++
		}
		if p.Banker {
			bankers++
		}
	}
	if bonus > rules.BonusPicks {
		return fmt.Errorf("you can make %d bonus picks per round — remove %d", rules.BonusPicks, bonus-rules.BonusPicks)
	}
	if bankers > rules.Bankers {
		return fmt.Errorf("only %d banker per round", rules.Bankers)
	}
	return nil
}

// ── Rounds and storage rows ─────────────────────────────────────────────────

// Round statuses.
const (
	PredictionRoundDraft  = "DRAFT"
	PredictionRoundOpen   = "OPEN"
	PredictionRoundClosed = "CLOSED"
)

// PredictionRound is one prediction card: a set of matches and their markets.
type PredictionRound struct {
	ID                string  `json:"id"`
	Name              string  `json:"name"`
	EventDayID        *string `json:"event_day_id,omitempty"`
	Status            string  `json:"status"`
	BonusPicks        int     `json:"bonus_picks"`
	Bankers           int     `json:"bankers"`
	TiebreakerMatchID *string `json:"tiebreaker_match_id,omitempty"`
	// ClosesAt is when picks stop for the whole round. Nil means the first
	// kickoff of the round's matches (see RoundClosesAt).
	ClosesAt *time.Time `json:"closes_at,omitempty"`
}

// RoundClosesAt is when picks stop for a round: the admin's chosen time, or
// otherwise the first kickoff of its matches. Nil when neither is known (a round
// with no fixtures yet). Each match still locks at its own kickoff if that is
// earlier, so this can only shorten the window, never extend it.
func RoundClosesAt(custom, firstKickoff *time.Time) *time.Time {
	if custom != nil {
		return custom
	}
	return firstKickoff
}

// RoundClosed reports whether the round has stopped taking picks.
func RoundClosed(closesAt *time.Time, now time.Time) bool {
	return closesAt != nil && !now.Before(*closesAt)
}

// Rules returns the round's per-fan card limits.
func (r PredictionRound) Rules() CardRules {
	return CardRules{BonusPicks: r.BonusPicks, Bankers: r.Bankers}
}

// StoredPrediction is a fan's pick as stored, with its current grade.
type StoredPrediction struct {
	ID       string
	UserID   string
	MarketID string
	RoundID  string
	Pick     Pick
	Banker   bool
	State    PickState
	Points   int
	Settled  bool
}

// prizeEligibleRoles are the roles that may win prizes. Everyone else is staff
// (admins, stat-keepers, referees...) who enter the data that decides results:
// they can play and appear on the board, but aren't prize-eligible.
var prizeEligibleRoles = map[string]bool{
	"user": true, "player": true, "player_pending": true, "team_head": true, "seller": true,
}

// PredictionPrizeEligible reports whether a user with this role can win prizes.
func PredictionPrizeEligible(role string) bool { return prizeEligibleRoles[role] }

// FormatLine renders an over/under line for display ("38.5").
func FormatLine(line float64) string { return fmt.Sprintf("%.1f", line) }

// Valid reports whether a points table is sane to save.
func (pp PredictionPoints) Valid() bool {
	return pp.Winner >= 0 && pp.MarginBand >= 0 && pp.TotalOU >= 0 && pp.MatchXPOU >= 0 &&
		pp.TeamXPOU >= 0 && pp.FirstScore >= 0 && pp.FirstTD >= 0 && pp.BankerMulti >= 1 && pp.BankerMulti <= 10
}
