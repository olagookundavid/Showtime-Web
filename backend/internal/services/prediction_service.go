package services

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sort"
	"sync"
	"time"

	"showtime-backend/internal/domain"
	"showtime-backend/internal/dto"
	"showtime-backend/internal/ports"
)

// Fan predictions. See PLAN-predictions.md.
//
// Stats are not always entered live, so nothing here assumes real time: a match
// is regraded whenever its data changes (a play is logged, a score is set, a team
// sheet is saved, an admin confirms), and picks only SETTLE when an admin
// confirms the match's results.

// Predictions errors. Handlers map these to HTTP statuses; anything else is a
// plain validation message (400).
var (
	ErrPredictionNotFound = errors.New("not found")
	ErrPredictionConflict = errors.New("conflict")
	// ErrPredictionInvalid marks a message that is safe to show the user as-is.
	ErrPredictionInvalid = errors.New("invalid")
)

// predictionErr wraps a fan/admin-readable message with a sentinel for status mapping.
type predictionErr struct {
	kind error
	msg  string
}

func (e *predictionErr) Error() string { return e.msg }
func (e *predictionErr) Unwrap() error { return e.kind }

func notFound(msg string) error { return &predictionErr{ErrPredictionNotFound, msg} }
func conflict(msg string) error { return &predictionErr{ErrPredictionConflict, msg} }
func invalid(msg string) error  { return &predictionErr{ErrPredictionInvalid, msg} }
func invalidf(format string, a ...any) error {
	return invalid(fmt.Sprintf(format, a...))
}

// PredictionRegrader is what the match and play services call when a match's
// data changes. Optional everywhere: when nil, nothing is regraded.
type PredictionRegrader interface {
	QueueRegrade(matchID string)
}

// PredictionRoundChannel is the SSE broker key for a round's update stream.
func PredictionRoundChannel(roundID string) string { return "pred:round:" + roundID }

type IPredictionService interface {
	// Fans
	ListRounds(ctx context.Context) ([]dto.PredictionRoundSummary, error)
	GetCard(ctx context.Context, roundID, userID string) (*dto.PredictionCard, error)
	SaveCard(ctx context.Context, userID, roundID string, req dto.SaveCardRequest) (*dto.PredictionCard, error)
	Leaderboard(ctx context.Context, roundID, userID string, limit int, eligibleOnly bool) (*dto.PredictionLeaderboard, error)
	PointsInfo(ctx context.Context) (*dto.PredictionPointsInfo, error)

	// Admin
	AdminListRounds(ctx context.Context) ([]dto.PredictionRoundSummary, error)
	AdminGetRound(ctx context.Context, roundID string) (*dto.PredictionAdminRound, error)
	CreateRound(ctx context.Context, req dto.CreatePredictionRoundRequest) (*dto.PredictionAdminRound, error)
	UpdateRound(ctx context.Context, roundID string, req dto.UpdatePredictionRoundRequest) (*dto.PredictionAdminRound, error)
	DeleteRound(ctx context.Context, roundID string) error
	GenerateMarkets(ctx context.Context, roundID string, req dto.GenerateMarketsRequest) (*dto.PredictionAdminRound, error)
	CreateMarket(ctx context.Context, roundID string, req dto.PredictionMarketRequest) (*dto.PredictionAdminRound, error)
	UpdateMarket(ctx context.Context, marketID string, req dto.PredictionMarketRequest) (*dto.PredictionAdminRound, error)
	DeleteMarket(ctx context.Context, marketID string) (*dto.PredictionAdminRound, error)
	SetMarketAnswer(ctx context.Context, marketID, answer string) (*dto.PredictionAdminRound, error)
	PublishRound(ctx context.Context, roundID string) (*dto.PredictionAdminRound, error)
	CloseRound(ctx context.Context, roundID string) (*dto.PredictionAdminRound, error)
	ConfirmMatch(ctx context.Context, matchID, userID string, confirmed bool) (*dto.PredictionMatchAdmin, error)
	VoidMatch(ctx context.Context, matchID string, voided bool, reason string) (*dto.PredictionMatchAdmin, error)
	PendingMatches(ctx context.Context) ([]dto.PredictionMatchAdmin, error)
	EventDayMatches(ctx context.Context, eventDayID string) ([]dto.PredictionMatchOption, error)
	MatchPlayers(ctx context.Context, matchID string) ([]dto.PredictionPlayerOption, error)
	GetSettings(ctx context.Context) (*dto.PredictionSettings, error)
	SaveSettings(ctx context.Context, req dto.PredictionSettings) (*dto.PredictionSettings, error)

	// Grading. QueueRegrade is safe to call from any hot path: it returns
	// immediately and coalesces bursts of calls for the same match.
	RegradeMatch(ctx context.Context, matchID string) error
	QueueRegrade(matchID string)
}

type PredictionService struct {
	repo ports.PredictionRepository

	mu      sync.Mutex
	running map[string]bool
	pending map[string]bool
	now     func() time.Time
}

func NewPredictionService(repo ports.PredictionRepository) *PredictionService {
	return &PredictionService{
		repo:    repo,
		running: map[string]bool{},
		pending: map[string]bool{},
		now:     time.Now,
	}
}

// ── Shared builders ──────────────────────────────────────────────────────────

func teamDTO(t domain.PredictionTeamRef) dto.PredictionTeam {
	return dto.PredictionTeam{ID: t.ID, Name: t.Name, ShortName: t.ShortName, Logo: t.Logo}
}

func summaryDTO(r ports.RoundRow) dto.PredictionRoundSummary {
	return dto.PredictionRoundSummary{
		ID: r.Round.ID, Name: r.Round.Name, Status: r.Round.Status, MatchCount: r.MatchCount,
		FirstKickoff: r.FirstKickoff, LastKickoff: r.LastKickoff, Players: r.Players,
		AcceptingPicks: r.Round.Status == domain.PredictionRoundOpen && r.AcceptingPicks,
		ClosesAt:       r.ClosesAt, ClosesAtCustom: r.ClosesAtCustom,
	}
}

// kindOrder is the order markets appear within a fixture.
var kindOrder = map[domain.PredictionKind]int{
	domain.PredMatchResult: 0, domain.PredTotalOU: 1, domain.PredFirstScore: 2,
	domain.PredFirstTD: 3, domain.PredMatchXPOU: 4, domain.PredTeamXPOU: 5, domain.PredCustom: 6,
}

func sortMarkets(ms []domain.PredictionMarket) {
	sort.SliceStable(ms, func(i, j int) bool {
		if ki, kj := kindOrder[ms[i].Kind], kindOrder[ms[j].Kind]; ki != kj {
			return ki < kj
		}
		// TEAM_XP_OU: home before away.
		return ms[i].TeamSide == domain.SideHome && ms[j].TeamSide != domain.SideHome
	})
}

// matchEvidence is everything known about one match, built once per request.
type matchEvidence struct {
	info      domain.PredictionMatchInfo
	state     domain.PredictionMatchState
	snap      domain.MatchSnapshot
	updatedAt *time.Time
}

// loadEvidence builds the snapshot for each match. One query set per match; a
// round is a handful of matches, so this stays small.
func (s *PredictionService) loadEvidence(ctx context.Context, matchIDs []string) (map[string]*matchEvidence, error) {
	infos, err := s.repo.MatchInfos(ctx, matchIDs)
	if err != nil {
		return nil, err
	}
	states, err := s.repo.MatchStates(ctx, matchIDs)
	if err != nil {
		return nil, err
	}
	updated, err := s.repo.MatchesUpdatedAt(ctx, matchIDs)
	if err != nil {
		return nil, err
	}
	out := map[string]*matchEvidence{}
	for _, id := range matchIDs {
		info, ok := infos[id]
		if !ok {
			continue
		}
		plays, err := s.repo.MatchPlays(ctx, id)
		if err != nil {
			return nil, err
		}
		sheet, err := s.repo.MatchSheet(ctx, id)
		if err != nil {
			return nil, err
		}
		ids := make(map[string]bool, len(sheet))
		for pid := range sheet {
			ids[pid] = true
		}
		ev := &matchEvidence{info: info, state: states[id]}
		ev.snap = domain.BuildMatchSnapshot(info, plays, ev.state, ids)
		if t, ok := updated[id]; ok {
			tt := t
			ev.updatedAt = &tt
		}
		out[id] = ev
	}
	return out, nil
}

func (s *PredictionService) factsDTO(ctx context.Context, ev *matchEvidence) dto.PredictionMatchFacts {
	f := dto.PredictionMatchFacts{
		Status: ev.info.Status, HomeScore: ev.info.HomeScore, AwayScore: ev.info.AwayScore,
		HasPlayLog: ev.snap.HasPlayLog, HomeXP: ev.snap.HomeXP, AwayXP: ev.snap.AwayXP,
		FirstScoreSide: ev.snap.FirstScoreSide, Confirmed: ev.snap.Confirmed,
		Voided: ev.snap.Voided, VoidReason: ev.state.VoidReason, UpdatedAt: ev.updatedAt,
	}
	if ev.info.Status == "POSTPONED" && f.VoidReason == "" {
		f.VoidReason = "Match postponed"
	}
	if ev.snap.FirstTDPlayerID != "" {
		if ps, err := s.repo.SheetPlayers(ctx, ev.info.MatchID, []string{ev.snap.FirstTDPlayerID}); err == nil {
			f.FirstTDPlayer = ps[ev.snap.FirstTDPlayerID].Name
		}
	}
	return f
}

func marketLabel(m domain.PredictionMarket, info domain.PredictionMatchInfo) string {
	line := ""
	if m.Line != nil {
		line = " over/under " + domain.FormatLine(*m.Line)
	}
	switch m.Kind {
	case domain.PredMatchResult:
		return "Winner and margin"
	case domain.PredTotalOU:
		return "Total points" + line
	case domain.PredMatchXPOU:
		return "Match extra points" + line
	case domain.PredTeamXPOU:
		name := info.Home.ShortName
		if m.TeamSide == domain.SideAway {
			name = info.Away.ShortName
		}
		if name == "" {
			name = map[string]string{domain.SideHome: "Home", domain.SideAway: "Away"}[m.TeamSide]
		}
		return name + " extra points" + line
	case domain.PredFirstScore:
		return "First team to score"
	case domain.PredFirstTD:
		return "First touchdown scorer"
	case domain.PredCustom:
		return m.Question
	}
	return string(m.Kind)
}

func uniqueMatchIDs(markets []domain.PredictionMarket, extra *string) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range markets {
		if !seen[m.MatchID] {
			seen[m.MatchID] = true
			out = append(out, m.MatchID)
		}
	}
	if extra != nil && *extra != "" && !seen[*extra] {
		out = append(out, *extra)
	}
	return out
}

// ── Fans ─────────────────────────────────────────────────────────────────────

func (s *PredictionService) ListRounds(ctx context.Context) ([]dto.PredictionRoundSummary, error) {
	rows, err := s.repo.RoundSummaries(ctx, false, "")
	if err != nil {
		return nil, err
	}
	out := make([]dto.PredictionRoundSummary, 0, len(rows))
	for _, r := range rows {
		out = append(out, summaryDTO(r))
	}
	return out, nil
}

func (s *PredictionService) roundSummary(ctx context.Context, roundID string) (ports.RoundRow, error) {
	rows, err := s.repo.RoundSummaries(ctx, true, roundID)
	if err != nil {
		return ports.RoundRow{}, err
	}
	if len(rows) == 0 {
		return ports.RoundRow{}, notFound("round not found")
	}
	return rows[0], nil
}

func (s *PredictionService) GetCard(ctx context.Context, roundID, userID string) (*dto.PredictionCard, error) {
	row, err := s.roundSummary(ctx, roundID)
	if err != nil {
		return nil, err
	}
	if row.Round.Status == domain.PredictionRoundDraft {
		return nil, notFound("round not found") // drafts are invisible to fans
	}
	markets, err := s.repo.ListMarkets(ctx, roundID)
	if err != nil {
		return nil, err
	}
	pp, err := s.repo.GetPoints(ctx)
	if err != nil {
		return nil, err
	}
	matchIDs := uniqueMatchIDs(markets, row.Round.TiebreakerMatchID)
	evidence, err := s.loadEvidence(ctx, matchIDs)
	if err != nil {
		return nil, err
	}
	crowd, err := s.repo.MarketCrowd(ctx, roundID)
	if err != nil {
		return nil, err
	}

	var mine map[string]domain.StoredPrediction
	if userID != "" {
		preds, err := s.repo.ListUserPredictions(ctx, userID, roundID)
		if err != nil {
			return nil, err
		}
		mine = make(map[string]domain.StoredPrediction, len(preds))
		for _, p := range preds {
			mine[p.MarketID] = p
		}
	}

	now := s.now()
	roundClosed := domain.RoundClosed(row.ClosesAt, now)
	byMatch := map[string][]domain.PredictionMarket{}
	for _, m := range markets {
		byMatch[m.MatchID] = append(byMatch[m.MatchID], m)
	}

	card := &dto.PredictionCard{
		Round: summaryDTO(row), BonusPicks: row.Round.BonusPicks, Bankers: row.Round.Bankers,
		Matches: []dto.PredictionMatchView{}, Points: pp, GeneratedAt: now,
	}

	// Matches in kickoff order.
	var order []*matchEvidence
	for _, id := range matchIDs {
		if ev, ok := evidence[id]; ok && len(byMatch[id]) > 0 {
			order = append(order, ev)
		}
	}
	sort.SliceStable(order, func(i, j int) bool { return order[i].info.Kickoff.Before(order[j].info.Kickoff) })

	for _, ev := range order {
		locked := ev.info.Locked(now) || roundClosed
		mv := dto.PredictionMatchView{
			MatchID: ev.info.MatchID, Home: teamDTO(ev.info.Home), Away: teamDTO(ev.info.Away),
			StartTime: ev.info.Kickoff, Venue: ev.info.Venue, Locked: locked,
			Facts: s.factsDTO(ctx, ev), Markets: []dto.PredictionMarketView{},
		}
		ms := byMatch[ev.info.MatchID]
		sortMarkets(ms)
		for _, m := range ms {
			view := dto.PredictionMarketView{
				ID: m.ID, Kind: string(m.Kind), Line: m.Line, TeamSide: m.TeamSide,
				IsBonus: !m.Kind.IsMatchPick(), Points: pp.PointsForMarket(m),
				Question: m.Question, Options: m.Options,
			}
			if m.Kind == domain.PredMatchResult {
				view.BandPoints = pp.MarginBand
			}
			if m.Kind == domain.PredFirstTD {
				players, err := s.repo.SheetPlayers(ctx, ev.info.MatchID, m.FeaturedPlayerIDs)
				if err != nil {
					return nil, err
				}
				for _, id := range m.FeaturedPlayerIDs {
					if p, ok := players[id]; ok {
						view.Players = append(view.Players, playerOption(p))
					}
				}
			}
			// Crowd split only after kickoff, so picks can't be copied before locking.
			if locked {
				view.Crowd = crowd[m.ID]
			}
			if sp, ok := mine[m.ID]; ok {
				view.Mine = &dto.PredictionMyPick{
					Pick: sp.Pick, Banker: sp.Banker, State: string(sp.State), Points: sp.Points, Settled: sp.Settled,
				}
			}
			mv.Markets = append(mv.Markets, view)
		}
		card.Matches = append(card.Matches, mv)
	}

	if tb := row.Round.TiebreakerMatchID; tb != nil {
		if ev, ok := evidence[*tb]; ok {
			t := &dto.PredictionTiebreaker{
				MatchID: ev.info.MatchID, Home: teamDTO(ev.info.Home), Away: teamDTO(ev.info.Away),
				Locked: ev.info.Locked(now) || roundClosed,
			}
			if ev.snap.Confirmed && !ev.snap.Voided {
				total := ev.snap.HomeScore + ev.snap.AwayScore
				t.ActualTotal = &total
			}
			card.Tiebreaker = t
		}
	}

	if userID != "" {
		me := &dto.PredictionMe{BonusAllowed: row.Round.BonusPicks, BankerAllowed: row.Round.Bankers}
		kinds := map[string]domain.PredictionKind{}
		for _, m := range markets {
			kinds[m.ID] = m.Kind
		}
		for _, p := range mine {
			me.PicksMade++
			if k := kinds[p.MarketID]; k != "" && !k.IsMatchPick() {
				me.BonusUsed++
			}
			if p.Banker {
				me.BankerUsed++
			}
			if p.Settled {
				me.SettledPoints += p.Points
			} else if p.State == domain.StateClinched {
				me.ProvisionalPoints += p.Points
			}
		}
		if tb, err := s.repo.GetEntryTiebreaker(ctx, userID, roundID); err == nil {
			me.TiebreakerTotal = tb
		}
		card.Me = me
	}
	return card, nil
}

func playerOption(p ports.PredictionSheetPlayer) dto.PredictionPlayerOption {
	return dto.PredictionPlayerOption{
		ID: p.ID, Name: p.Name, JerseyNumber: p.JerseyNumber, Position: p.Position, Image: p.Image, TeamSide: p.TeamSide,
	}
}

// SaveCard replaces the fan's picks on every unlocked market. Picks aimed at a
// locked market are ignored (the existing pick stays). The pick limits are
// checked inside the transaction, against the card as it would end up.
func (s *PredictionService) SaveCard(ctx context.Context, userID, roundID string, req dto.SaveCardRequest) (*dto.PredictionCard, error) {
	if userID == "" {
		return nil, invalid("sign in to make predictions")
	}
	round, err := s.repo.GetRound(ctx, roundID)
	if err != nil {
		return nil, err
	}
	if round == nil || round.Status == domain.PredictionRoundDraft {
		return nil, notFound("round not found")
	}
	if round.Status != domain.PredictionRoundOpen {
		return nil, invalid("this round is closed, picks can no longer be changed")
	}
	markets, err := s.repo.ListMarkets(ctx, roundID)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]domain.PredictionMarket, len(markets))
	for _, m := range markets {
		byID[m.ID] = m
	}
	infos, err := s.repo.MatchInfos(ctx, uniqueMatchIDs(markets, round.TiebreakerMatchID))
	if err != nil {
		return nil, err
	}
	now := s.now()
	// The round stops taking picks at its closing time (default: first kickoff).
	var firstKick *time.Time
	for _, m := range markets {
		if info, ok := infos[m.MatchID]; ok && (firstKick == nil || info.Kickoff.Before(*firstKick)) {
			k := info.Kickoff
			firstKick = &k
		}
	}
	roundClosed := domain.RoundClosed(domain.RoundClosesAt(round.ClosesAt, firstKick), now)
	if roundClosed && len(req.Picks) > 0 {
		return nil, invalid("picks for this round have closed, so your changes weren't saved")
	}
	locked := func(m domain.PredictionMarket) bool {
		info, ok := infos[m.MatchID]
		return roundClosed || !ok || info.Locked(now)
	}

	// Validate every submitted pick up front and keep those on open markets.
	var wanted []domain.StoredPrediction
	for _, sp := range req.Picks {
		m, ok := byID[sp.MarketID]
		if !ok {
			return nil, invalid("one of your picks is for a question that isn't in this round")
		}
		if locked(m) {
			continue
		}
		if err := domain.ValidatePick(m, sp.Pick); err != nil {
			return nil, invalid(marketLabel(m, infos[m.MatchID]) + ": " + err.Error())
		}
		wanted = append(wanted, domain.StoredPrediction{MarketID: m.ID, Pick: sp.Pick, Banker: sp.Banker})
	}

	// Tie-breaker: editable until its match kicks off.
	var tiebreaker *int
	if round.TiebreakerMatchID != nil {
		tbInfo, ok := infos[*round.TiebreakerMatchID]
		if roundClosed || (ok && tbInfo.Locked(now)) {
			tiebreaker, err = s.repo.GetEntryTiebreaker(ctx, userID, roundID)
			if err != nil {
				return nil, err
			}
		} else if req.TiebreakerTotal != nil {
			if *req.TiebreakerTotal < 0 || *req.TiebreakerTotal > 999 {
				return nil, invalid("the tie-breaker score must be between 0 and 999")
			}
			tiebreaker = req.TiebreakerTotal
		}
	}

	err = s.repo.SaveCard(ctx, userID, roundID, tiebreaker, func(existing []domain.StoredPrediction) ([]domain.StoredPrediction, []string, error) {
		wantedByMarket := make(map[string]bool, len(wanted))
		for _, w := range wanted {
			wantedByMarket[w.MarketID] = true
		}
		var card []domain.CardPick
		var deletes []string
		for _, e := range existing {
			m, ok := byID[e.MarketID]
			if ok && locked(m) {
				// A pick on a locked market stays and still counts toward the limits.
				card = append(card, domain.CardPick{MarketID: m.ID, MatchID: m.MatchID, Kind: m.Kind, Banker: e.Banker})
				continue
			}
			if !wantedByMarket[e.MarketID] {
				deletes = append(deletes, e.MarketID)
			}
		}
		for _, w := range wanted {
			m := byID[w.MarketID]
			card = append(card, domain.CardPick{MarketID: m.ID, MatchID: m.MatchID, Kind: m.Kind, Banker: w.Banker})
		}
		if err := domain.ValidateCard(card, round.Rules()); err != nil {
			return nil, nil, invalid(err.Error())
		}
		return wanted, deletes, nil
	})
	if err != nil {
		return nil, err
	}
	return s.GetCard(ctx, roundID, userID)
}

func (s *PredictionService) Leaderboard(ctx context.Context, roundID, userID string, limit int, eligibleOnly bool) (*dto.PredictionLeaderboard, error) {
	scope := "season"
	if roundID != "" {
		scope = "round"
		round, err := s.repo.GetRound(ctx, roundID)
		if err != nil {
			return nil, err
		}
		if round == nil || round.Status == domain.PredictionRoundDraft {
			return nil, notFound("round not found")
		}
	}
	rows, me, total, err := s.repo.Leaderboard(ctx, ports.LeaderboardQuery{
		RoundID: roundID, UserID: userID, Limit: limit, EligibleOnly: eligibleOnly,
	})
	if err != nil {
		return nil, err
	}
	conv := func(r ports.LeaderboardRow) dto.PredictionLeaderboardRow {
		return dto.PredictionLeaderboardRow{
			Rank: r.Rank, UserID: r.UserID, Name: r.Name, SettledPoints: r.SettledPoints,
			CorrectPicks: r.CorrectPicks, SettledPicks: r.SettledPicks, TiebreakerDiff: r.TiebreakerDiff,
			PrizeEligible: domain.PredictionPrizeEligible(r.Role), IsMe: userID != "" && r.UserID == userID,
		}
	}
	out := &dto.PredictionLeaderboard{Scope: scope, RoundID: roundID, Rows: make([]dto.PredictionLeaderboardRow, 0, len(rows)), Total: total}
	for _, r := range rows {
		out.Rows = append(out.Rows, conv(r))
	}
	if me != nil {
		m := conv(*me)
		out.Me = &m
	}
	return out, nil
}

func (s *PredictionService) PointsInfo(ctx context.Context) (*dto.PredictionPointsInfo, error) {
	pp, err := s.repo.GetPoints(ctx)
	if err != nil {
		return nil, err
	}
	rules := domain.DefaultCardRules()
	return &dto.PredictionPointsInfo{Points: pp, BonusPicks: rules.BonusPicks, Bankers: rules.Bankers}, nil
}

// ── Grading ──────────────────────────────────────────────────────────────────

// RegradeMatch regrades every pick on a match from scratch against what the
// system currently knows, writes back whatever changed, and tells open pages to
// refresh. Safe to call repeatedly: it recomputes rather than accumulates.
func (s *PredictionService) RegradeMatch(ctx context.Context, matchID string) error {
	markets, err := s.repo.ListMarketsByMatch(ctx, matchID)
	if err != nil {
		return err
	}
	if len(markets) == 0 {
		return nil
	}
	evidence, err := s.loadEvidence(ctx, []string{matchID})
	if err != nil {
		return err
	}
	ev, ok := evidence[matchID]
	if !ok {
		return nil
	}
	pp, err := s.repo.GetPoints(ctx)
	if err != nil {
		return err
	}
	preds, err := s.repo.ListPredictionsByMatch(ctx, matchID)
	if err != nil {
		return err
	}
	byID := make(map[string]domain.PredictionMarket, len(markets))
	rounds := map[string]bool{}
	for _, m := range markets {
		byID[m.ID] = m
		rounds[m.RoundID] = true
	}

	var updates []ports.GradeUpdate
	for _, p := range preds {
		m, ok := byID[p.MarketID]
		if !ok {
			continue
		}
		res := domain.Grade(m, p.Pick, ev.snap)
		pts := pp.ScoreMarket(m, res, p.Banker)
		settled := res.State.Settled()
		if res.State != p.State || pts != p.Points || settled != p.Settled {
			updates = append(updates, ports.GradeUpdate{ID: p.ID, State: res.State, Points: pts, Settled: settled})
		}
	}
	if err := s.repo.ApplyGrades(ctx, updates); err != nil {
		return err
	}

	evt := dto.PredictionUpdatedEvent{MatchID: matchID, UpdatedAt: s.now()}
	for roundID := range rounds {
		evt.RoundID = roundID
		GlobalSSEBroker.Broadcast(PredictionRoundChannel(roundID), "predictions_updated", evt)
	}
	return nil
}

// QueueRegrade schedules a regrade without blocking the caller. If one is
// already running for the match it marks a follow-up, so a burst of plays
// logged in quick succession costs one extra pass, not one per play, and the
// last pass always sees the freshest data.
func (s *PredictionService) QueueRegrade(matchID string) {
	s.mu.Lock()
	if s.running[matchID] {
		s.pending[matchID] = true
		s.mu.Unlock()
		return
	}
	s.running[matchID] = true
	s.mu.Unlock()

	go func() {
		for {
			func() {
				defer func() {
					if r := recover(); r != nil {
						log.Printf("[ERROR] predictions regrade for match %s panicked: %v", matchID, r)
					}
				}()
				ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
				defer cancel()
				if err := s.RegradeMatch(ctx, matchID); err != nil {
					log.Printf("[ERROR] predictions regrade for match %s: %v", matchID, err)
				}
			}()

			s.mu.Lock()
			if s.pending[matchID] {
				delete(s.pending, matchID)
				s.mu.Unlock()
				continue
			}
			delete(s.running, matchID)
			s.mu.Unlock()
			return
		}
	}()
}
