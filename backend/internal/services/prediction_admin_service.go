package services

import (
	"context"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"

	"showtime-backend/internal/domain"
	"showtime-backend/internal/dto"
	"showtime-backend/internal/ports"
)

// ── Reading ──────────────────────────────────────────────────────────────────

func (s *PredictionService) AdminListRounds(ctx context.Context) ([]dto.PredictionRoundSummary, error) {
	rows, err := s.repo.RoundSummaries(ctx, true, "")
	if err != nil {
		return nil, err
	}
	out := make([]dto.PredictionRoundSummary, 0, len(rows))
	for _, r := range rows {
		out = append(out, summaryDTO(r))
	}
	return out, nil
}

func (s *PredictionService) AdminGetRound(ctx context.Context, roundID string) (*dto.PredictionAdminRound, error) {
	return s.adminRound(ctx, roundID)
}

// adminMatch builds a match's admin view. markets may be nil (pending list).
func (s *PredictionService) adminMatch(ctx context.Context, ev *matchEvidence, markets []domain.PredictionMarket,
	counts map[string]int, roundID, roundName string) (dto.PredictionMatchAdmin, error) {
	now := s.now()
	m := dto.PredictionMatchAdmin{
		MatchID: ev.info.MatchID, Home: teamDTO(ev.info.Home), Away: teamDTO(ev.info.Away),
		StartTime: ev.info.Kickoff, Facts: s.factsDTO(ctx, ev), RoundID: roundID, RoundName: roundName,
		ConfirmedAt: ev.state.ConfirmedAt,
	}
	if ev.info.Status == "FINISHED" && !ev.snap.Confirmed && now.After(ev.info.Kickoff) {
		m.WaitingDays = int(now.Sub(ev.info.Kickoff).Hours() / 24)
	}

	var warnings []string
	snap := ev.snap
	if ev.info.Status == "FINISHED" && !snap.Confirmed && !snap.HasPlayLog {
		warnings = append(warnings, "No play log has been entered yet. If you confirm now, first-score, first-touchdown and extra-point picks will be void.")
	}
	if snap.FirstTDScorerUnknown {
		warnings = append(warnings, "A touchdown is logged without a scorer, so first-touchdown picks can't be graded and will be void.")
	}
	if snap.HasPlayLog && snap.FirstScoreSide == "" && snap.HomeScore+snap.AwayScore > 0 {
		warnings = append(warnings, "The score is above 0 but no scoring play is in the log, so first-score picks will be void.")
	}

	hasFirstTD := false
	var featuredNames map[string]ports.PredictionSheetPlayer
	for _, mk := range markets {
		if mk.Kind == domain.PredFirstTD {
			hasFirstTD = true
		}
	}
	for _, mk := range markets {
		am := dto.PredictionAdminMarket{
			ID: mk.ID, MatchID: mk.MatchID, Kind: string(mk.Kind), Line: mk.Line, TeamSide: mk.TeamSide,
			FeaturedPlayerIDs: mk.FeaturedPlayerIDs, Picks: counts[mk.ID], Label: marketLabel(mk, ev.info),
		}
		if mk.Kind == domain.PredCustom {
			am.Question, am.Options, am.Answer, am.Points = mk.Question, mk.Options, mk.Answer, mk.Points
			if mk.Answer == "" && counts[mk.ID] > 0 && ev.info.Status == "FINISHED" && !snap.Confirmed {
				warnings = append(warnings, fmt.Sprintf("Scenario %q has no answer yet. Record what happened before confirming, or its %d pick(s) will be void.", mk.Question, counts[mk.ID]))
			}
		}
		if mk.Kind == domain.PredFirstTD {
			players, err := s.repo.SheetPlayers(ctx, ev.info.MatchID, mk.FeaturedPlayerIDs)
			if err != nil {
				return m, err
			}
			featuredNames = players
			for _, id := range mk.FeaturedPlayerIDs {
				if p, ok := players[id]; ok {
					am.Players = append(am.Players, playerOption(p))
					if snap.TeamSheetPlayerIDs != nil && !snap.TeamSheetPlayerIDs[id] {
						warnings = append(warnings, fmt.Sprintf("%s is a first-touchdown option but isn't on the team sheet; their picks will be void.", p.Name))
					}
				}
			}
			if snap.TeamSheetPlayerIDs == nil {
				warnings = append(warnings, "No team sheet saved yet for this match.")
			}
		}
		m.Picks += counts[mk.ID]
		m.Markets = append(m.Markets, am)
	}
	_ = featuredNames
	if len(markets) > 0 && !hasFirstTD && ev.info.Status == "SCHEDULED" {
		warnings = append(warnings, "No first-touchdown question yet. Save a team sheet, then generate again (or add it by hand).")
	}
	m.Warnings = warnings
	return m, nil
}

func (s *PredictionService) adminRound(ctx context.Context, roundID string) (*dto.PredictionAdminRound, error) {
	row, err := s.roundSummary(ctx, roundID)
	if err != nil {
		return nil, err
	}
	markets, err := s.repo.ListMarkets(ctx, roundID)
	if err != nil {
		return nil, err
	}
	counts, err := s.repo.MarketPickCounts(ctx, roundID)
	if err != nil {
		return nil, err
	}
	matchIDs := uniqueMatchIDs(markets, row.Round.TiebreakerMatchID)
	evidence, err := s.loadEvidence(ctx, matchIDs)
	if err != nil {
		return nil, err
	}
	byMatch := map[string][]domain.PredictionMarket{}
	for _, m := range markets {
		byMatch[m.MatchID] = append(byMatch[m.MatchID], m)
	}
	out := &dto.PredictionAdminRound{
		Round: summaryDTO(row), EventDayID: row.Round.EventDayID, BonusPicks: row.Round.BonusPicks,
		Bankers: row.Round.Bankers, TiebreakerMatchID: row.Round.TiebreakerMatchID, Matches: []dto.PredictionMatchAdmin{},
	}
	var evs []*matchEvidence
	for _, id := range matchIDs {
		if ev, ok := evidence[id]; ok {
			evs = append(evs, ev)
		}
	}
	sort.SliceStable(evs, func(i, j int) bool { return evs[i].info.Kickoff.Before(evs[j].info.Kickoff) })
	for _, ev := range evs {
		ms := byMatch[ev.info.MatchID]
		sortMarkets(ms)
		am, err := s.adminMatch(ctx, ev, ms, counts, row.Round.ID, row.Round.Name)
		if err != nil {
			return nil, err
		}
		out.Matches = append(out.Matches, am)
	}
	return out, nil
}

// matchAdminFor builds the admin view of one match, finding the round it's in.
func (s *PredictionService) matchAdminFor(ctx context.Context, matchID string) (*dto.PredictionMatchAdmin, error) {
	evidence, err := s.loadEvidence(ctx, []string{matchID})
	if err != nil {
		return nil, err
	}
	ev, ok := evidence[matchID]
	if !ok {
		return nil, notFound("match not found")
	}
	markets, err := s.repo.ListMarketsByMatch(ctx, matchID)
	if err != nil {
		return nil, err
	}
	roundID, roundName := "", ""
	counts := map[string]int{}
	if len(markets) > 0 {
		roundID = markets[0].RoundID
		if row, err := s.roundSummary(ctx, roundID); err == nil {
			roundName = row.Round.Name
		}
		if c, err := s.repo.MarketPickCounts(ctx, roundID); err == nil {
			counts = c
		}
	}
	sortMarkets(markets)
	am, err := s.adminMatch(ctx, ev, markets, counts, roundID, roundName)
	if err != nil {
		return nil, err
	}
	return &am, nil
}

func (s *PredictionService) PendingMatches(ctx context.Context) ([]dto.PredictionMatchAdmin, error) {
	rows, err := s.repo.PendingMatches(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(rows))
	names := map[string][2]string{}
	for _, r := range rows {
		ids = append(ids, r.MatchID)
		names[r.MatchID] = [2]string{r.RoundID, r.RoundName}
	}
	evidence, err := s.loadEvidence(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]dto.PredictionMatchAdmin, 0, len(ids))
	for _, id := range ids {
		ev, ok := evidence[id]
		if !ok {
			continue
		}
		markets, err := s.repo.ListMarketsByMatch(ctx, id)
		if err != nil {
			return nil, err
		}
		counts := map[string]int{}
		if rid := names[id][0]; rid != "" {
			if c, err := s.repo.MarketPickCounts(ctx, rid); err == nil {
				counts = c
			}
		}
		am, err := s.adminMatch(ctx, ev, markets, counts, names[id][0], names[id][1])
		if err != nil {
			return nil, err
		}
		am.Markets = nil // the pending list doesn't need the question breakdown
		out = append(out, am)
	}
	// Longest-waiting first.
	sort.SliceStable(out, func(i, j int) bool { return out[i].WaitingDays > out[j].WaitingDays })
	return out, nil
}

func (s *PredictionService) EventDayMatches(ctx context.Context, eventDayID string) ([]dto.PredictionMatchOption, error) {
	list, err := s.repo.EventDayMatches(ctx, eventDayID)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(list))
	for _, m := range list {
		ids = append(ids, m.MatchID)
	}
	taken, err := s.repo.MatchesInOtherRounds(ctx, ids, "")
	if err != nil {
		return nil, err
	}
	out := make([]dto.PredictionMatchOption, 0, len(list))
	for _, m := range list {
		out = append(out, dto.PredictionMatchOption{
			MatchID: m.MatchID, Home: teamDTO(m.Home), Away: teamDTO(m.Away), StartTime: m.Kickoff,
			Status: m.Status, InAnotherRound: taken[m.MatchID],
		})
	}
	return out, nil
}

// MatchPlayers lists everyone on a match's team sheets, home then away, for the
// admin to choose first-touchdown options from. It lives here, not behind the
// "matches" feature, so a role that only runs predictions can still use it.
func (s *PredictionService) MatchPlayers(ctx context.Context, matchID string) ([]dto.PredictionPlayerOption, error) {
	infos, err := s.repo.MatchInfos(ctx, []string{matchID})
	if err != nil {
		return nil, err
	}
	if _, ok := infos[matchID]; !ok {
		return nil, notFound("match not found")
	}
	sheet, err := s.repo.MatchSheet(ctx, matchID)
	if err != nil {
		return nil, err
	}
	out := make([]dto.PredictionPlayerOption, 0, len(sheet))
	for _, p := range sheet {
		out = append(out, playerOption(p))
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].TeamSide != out[j].TeamSide {
			return out[i].TeamSide == domain.SideHome
		}
		if out[i].JerseyNumber != out[j].JerseyNumber {
			return out[i].JerseyNumber < out[j].JerseyNumber
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

// ── Rounds ───────────────────────────────────────────────────────────────────

func validateRoundLimits(bonus, bankers int) error {
	if bonus < 0 || bonus > 10 {
		return invalid("bonus picks must be between 0 and 10")
	}
	if bankers < 0 || bankers > 5 {
		return invalid("bankers must be between 0 and 5")
	}
	return nil
}

func (s *PredictionService) CreateRound(ctx context.Context, req dto.CreatePredictionRoundRequest) (*dto.PredictionAdminRound, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, invalid("give the round a name")
	}
	rules := domain.DefaultCardRules()
	r := &domain.PredictionRound{
		Name: name, Status: domain.PredictionRoundDraft, BonusPicks: rules.BonusPicks, Bankers: rules.Bankers,
		EventDayID: blankToNil(req.EventDayID), TiebreakerMatchID: blankToNil(req.TiebreakerMatchID),
	}
	if req.BonusPicks != nil {
		r.BonusPicks = *req.BonusPicks
	}
	if req.Bankers != nil {
		r.Bankers = *req.Bankers
	}
	if err := validateRoundLimits(r.BonusPicks, r.Bankers); err != nil {
		return nil, err
	}
	if err := s.checkTiebreakerMatch(ctx, r.TiebreakerMatchID); err != nil {
		return nil, err
	}
	r.ClosesAt = req.ClosesAt

	// A round built from a match day brings in every fixture on that day and goes
	// live straight away: no separate pick-the-matches or publish step. Without a
	// match day it is an empty draft the API caller fills in by hand.
	var matchIDs []string
	if r.EventDayID != nil {
		ids, last, err := s.dayFixtures(ctx, *r.EventDayID)
		if err != nil {
			return nil, err
		}
		matchIDs = ids
		if r.TiebreakerMatchID == nil {
			r.TiebreakerMatchID = &last
		}
		r.Status = domain.PredictionRoundOpen
	}

	if err := s.repo.CreateRound(ctx, r); err != nil {
		log.Printf("[ERROR] predictions: create round: %v", err)
		return nil, invalid("couldn't create the round: check the event day and tie-breaker match")
	}
	if len(matchIDs) > 0 {
		if _, err := s.GenerateMarkets(ctx, r.ID, dto.GenerateMarketsRequest{MatchIDs: matchIDs}); err != nil {
			// Don't leave a live round with no questions behind.
			if delErr := s.repo.DeleteRound(ctx, r.ID); delErr != nil {
				log.Printf("[ERROR] predictions: clean up round %s after failed build: %v", r.ID, delErr)
			}
			return nil, err
		}
	}
	return s.adminRound(ctx, r.ID)
}

// dayFixtures returns the matches on a match day that can still take picks (not
// yet kicked off, not postponed, not already in another round), plus the one
// that kicks off last, which makes the natural tie-breaker.
func (s *PredictionService) dayFixtures(ctx context.Context, eventDayID string) (ids []string, last string, err error) {
	list, err := s.repo.EventDayMatches(ctx, eventDayID)
	if err != nil {
		return nil, "", err
	}
	all := make([]string, 0, len(list))
	for _, m := range list {
		all = append(all, m.MatchID)
	}
	taken, err := s.repo.MatchesInOtherRounds(ctx, all, "")
	if err != nil {
		return nil, "", err
	}
	var lastKick time.Time
	for _, m := range list {
		if taken[m.MatchID] || m.Locked(s.now()) {
			continue
		}
		ids = append(ids, m.MatchID)
		if last == "" || m.Kickoff.After(lastKick) {
			last, lastKick = m.MatchID, m.Kickoff
		}
	}
	if len(ids) == 0 {
		return nil, "", invalid("that match day has no upcoming fixtures that aren't already in a round")
	}
	return ids, last, nil
}

func (s *PredictionService) checkTiebreakerMatch(ctx context.Context, id *string) error {
	if id == nil {
		return nil
	}
	infos, err := s.repo.MatchInfos(ctx, []string{*id})
	if err != nil {
		return err
	}
	if _, ok := infos[*id]; !ok {
		return invalid("the tie-breaker match doesn't exist")
	}
	return nil
}

func (s *PredictionService) UpdateRound(ctx context.Context, roundID string, req dto.UpdatePredictionRoundRequest) (*dto.PredictionAdminRound, error) {
	r, err := s.repo.GetRound(ctx, roundID)
	if err != nil {
		return nil, err
	}
	if r == nil {
		return nil, notFound("round not found")
	}
	picks, err := s.repo.RoundPickCount(ctx, roundID)
	if err != nil {
		return nil, err
	}
	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" {
			return nil, invalid("give the round a name")
		}
		r.Name = name
	}
	if req.BonusPicks != nil {
		// Lowering the allowance after fans have picked would leave cards over the limit.
		if picks > 0 && *req.BonusPicks < r.BonusPicks {
			return nil, conflict("fans have already made picks, so the bonus allowance can only go up")
		}
		r.BonusPicks = *req.BonusPicks
	}
	if req.Bankers != nil {
		if picks > 0 && *req.Bankers < r.Bankers {
			return nil, conflict("fans have already made picks, so the banker allowance can only go up")
		}
		r.Bankers = *req.Bankers
	}
	if err := validateRoundLimits(r.BonusPicks, r.Bankers); err != nil {
		return nil, err
	}
	if req.ClearClosesAt {
		r.ClosesAt = nil
	} else if req.ClosesAt != nil {
		r.ClosesAt = req.ClosesAt
	}
	if req.ClearEventDay {
		r.EventDayID = nil
	} else if v := blankToNil(req.EventDayID); v != nil {
		r.EventDayID = v
	}
	if req.ClearTiebreaker {
		r.TiebreakerMatchID = nil
	} else if v := blankToNil(req.TiebreakerMatchID); v != nil {
		if err := s.checkTiebreakerMatch(ctx, v); err != nil {
			return nil, err
		}
		r.TiebreakerMatchID = v
	}
	if err := s.repo.UpdateRound(ctx, r); err != nil {
		return nil, err
	}
	return s.adminRound(ctx, roundID)
}

// DeleteRound removes a round with its markets, picks and scores (all cascade). Who
// may do it is decided at the route (admin role only), because it also wipes any
// fan picks and leaderboard points the round produced.
func (s *PredictionService) DeleteRound(ctx context.Context, roundID string) error {
	r, err := s.repo.GetRound(ctx, roundID)
	if err != nil {
		return err
	}
	if r == nil {
		return notFound("round not found")
	}
	return s.repo.DeleteRound(ctx, roundID)
}

func (s *PredictionService) PublishRound(ctx context.Context, roundID string) (*dto.PredictionAdminRound, error) {
	r, err := s.repo.GetRound(ctx, roundID)
	if err != nil {
		return nil, err
	}
	if r == nil {
		return nil, notFound("round not found")
	}
	if r.Status == domain.PredictionRoundOpen {
		return s.adminRound(ctx, roundID)
	}
	markets, err := s.repo.ListMarkets(ctx, roundID)
	if err != nil {
		return nil, err
	}
	if len(markets) == 0 {
		return nil, invalid("add some questions before publishing: use Generate standard markets")
	}
	for _, m := range markets {
		if err := domain.ValidateMarket(m); err != nil {
			return nil, invalidf("a question isn't set up properly (%s): %v", m.Kind, err)
		}
	}
	if err := s.repo.SetRoundStatus(ctx, roundID, domain.PredictionRoundOpen); err != nil {
		return nil, err
	}
	return s.adminRound(ctx, roundID)
}

func (s *PredictionService) CloseRound(ctx context.Context, roundID string) (*dto.PredictionAdminRound, error) {
	r, err := s.repo.GetRound(ctx, roundID)
	if err != nil {
		return nil, err
	}
	if r == nil {
		return nil, notFound("round not found")
	}
	if r.Status != domain.PredictionRoundOpen {
		return nil, invalid("only an open round can be closed")
	}
	if err := s.repo.SetRoundStatus(ctx, roundID, domain.PredictionRoundClosed); err != nil {
		return nil, err
	}
	return s.adminRound(ctx, roundID)
}

// ── Markets ──────────────────────────────────────────────────────────────────

func (s *PredictionService) editableRound(ctx context.Context, roundID string) (*domain.PredictionRound, error) {
	r, err := s.repo.GetRound(ctx, roundID)
	if err != nil {
		return nil, err
	}
	if r == nil {
		return nil, notFound("round not found")
	}
	if r.Status == domain.PredictionRoundClosed {
		return nil, invalid("this round is closed")
	}
	return r, nil
}

func (s *PredictionService) openMatch(ctx context.Context, matchID string) (domain.PredictionMatchInfo, error) {
	infos, err := s.repo.MatchInfos(ctx, []string{matchID})
	if err != nil {
		return domain.PredictionMatchInfo{}, err
	}
	info, ok := infos[matchID]
	if !ok {
		return info, notFound("match not found")
	}
	if info.Status == "POSTPONED" {
		return info, invalid("that match is postponed")
	}
	if info.Locked(s.now()) {
		return info, invalidf("%s v %s has already kicked off, so questions can't be added", info.Home.ShortName, info.Away.ShortName)
	}
	return info, nil
}

// GenerateMarkets adds the standard set of questions for each match. Existing
// questions are left alone, so it is safe to run again (e.g. once a team sheet
// has been saved and the first-touchdown question can be built).
func (s *PredictionService) GenerateMarkets(ctx context.Context, roundID string, req dto.GenerateMarketsRequest) (*dto.PredictionAdminRound, error) {
	if _, err := s.editableRound(ctx, roundID); err != nil {
		return nil, err
	}
	var all []domain.PredictionMarket
	for _, matchID := range req.MatchIDs {
		info, err := s.openMatch(ctx, matchID)
		if err != nil {
			return nil, err
		}
		homeForm, err := s.repo.RecentForm(ctx, info.HomeTeamID, 5)
		if err != nil {
			return nil, err
		}
		awayForm, err := s.repo.RecentForm(ctx, info.AwayTeamID, 5)
		if err != nil {
			return nil, err
		}
		avg, games, err := s.repo.LeagueAvgTotal(ctx, info.CompetitionID)
		if err != nil {
			return nil, err
		}
		lines := domain.SuggestLines(formInput(homeForm), formInput(awayForm), avg, games)
		featured, err := s.repo.TopTDCandidates(ctx, matchID, 2)
		if err != nil {
			return nil, err
		}

		line := func(v float64) *float64 { return &v }
		add := func(kind domain.PredictionKind, l *float64, side string, feat []string) {
			all = append(all, domain.PredictionMarket{
				RoundID: roundID, MatchID: matchID, Kind: kind, Line: l, TeamSide: side, FeaturedPlayerIDs: feat,
			})
		}
		add(domain.PredMatchResult, nil, "", nil)
		add(domain.PredTotalOU, line(lines.Total), "", nil)
		add(domain.PredFirstScore, nil, "", nil)
		if len(featured) > 0 {
			add(domain.PredFirstTD, nil, "", featured)
		}
		add(domain.PredMatchXPOU, line(lines.MatchXP), "", nil)
		add(domain.PredTeamXPOU, line(lines.HomeXP), domain.SideHome, nil)
		add(domain.PredTeamXPOU, line(lines.AwayXP), domain.SideAway, nil)
	}
	for _, m := range all {
		if err := domain.ValidateMarket(m); err != nil {
			return nil, invalidf("generated an invalid question (%s): %v", m.Kind, err)
		}
	}
	if _, err := s.repo.CreateMarkets(ctx, all); err != nil {
		return nil, err
	}
	return s.adminRound(ctx, roundID)
}

func formInput(f ports.TeamForm) domain.TeamFormInput {
	return domain.TeamFormInput{Games: f.Games, AvgFor: f.AvgFor, AvgAgainst: f.AvgAgainst, XPGames: f.XPGames, AvgXP: f.AvgXP}
}

func (s *PredictionService) CreateMarket(ctx context.Context, roundID string, req dto.PredictionMarketRequest) (*dto.PredictionAdminRound, error) {
	if _, err := s.editableRound(ctx, roundID); err != nil {
		return nil, err
	}
	if _, err := s.openMatch(ctx, req.MatchID); err != nil {
		return nil, err
	}
	m := domain.PredictionMarket{
		RoundID: roundID, MatchID: req.MatchID, Kind: domain.PredictionKind(req.Kind), Line: req.Line,
		TeamSide: req.TeamSide, FeaturedPlayerIDs: req.FeaturedPlayerIDs,
	}
	if m.Kind == domain.PredCustom {
		m.Question, m.Options, m.Points = cleanScenario(req)
	}
	if m.Kind != domain.PredTeamXPOU {
		m.TeamSide = ""
	}
	if m.Kind != domain.PredCustom {
		m.Line = lineOnly(m.Kind, m.Line)
	}
	if m.Kind != domain.PredFirstTD {
		m.FeaturedPlayerIDs = nil
	}
	if err := domain.ValidateMarket(m); err != nil {
		return nil, invalid(err.Error())
	}
	if err := s.checkPlayersExist(ctx, req.MatchID, m.FeaturedPlayerIDs); err != nil {
		return nil, err
	}
	n, err := s.repo.CreateMarkets(ctx, []domain.PredictionMarket{m})
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, conflict("that question already exists for this match")
	}
	return s.adminRound(ctx, roundID)
}

func (s *PredictionService) checkPlayersExist(ctx context.Context, matchID string, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	found, err := s.repo.SheetPlayers(ctx, matchID, ids)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if _, ok := found[id]; !ok {
			return invalid("one of the chosen players doesn't exist")
		}
	}
	return nil
}

// lockedByPicks blocks edits to a market once fans have picked on it: changing
// the line under them would change what they predicted.
func (s *PredictionService) lockedByPicks(ctx context.Context, m *domain.PredictionMarket) error {
	counts, err := s.repo.MarketPickCounts(ctx, m.RoundID)
	if err != nil {
		return err
	}
	if n := counts[m.ID]; n > 0 {
		return conflict(fmt.Sprintf("%d fan(s) have already picked on this question, so it can't be changed or removed", n))
	}
	return nil
}

func (s *PredictionService) UpdateMarket(ctx context.Context, marketID string, req dto.PredictionMarketRequest) (*dto.PredictionAdminRound, error) {
	m, err := s.repo.GetMarket(ctx, marketID)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, notFound("question not found")
	}
	if _, err := s.editableRound(ctx, m.RoundID); err != nil {
		return nil, err
	}
	if err := s.lockedByPicks(ctx, m); err != nil {
		return nil, err
	}
	switch m.Kind {
	case domain.PredTotalOU, domain.PredMatchXPOU, domain.PredTeamXPOU:
		if req.Line != nil {
			m.Line = req.Line
		}
	case domain.PredFirstTD:
		if req.FeaturedPlayerIDs != nil {
			m.FeaturedPlayerIDs = req.FeaturedPlayerIDs
		}
	case domain.PredCustom:
		m.Question, m.Options, m.Points = cleanScenario(req)
		if m.Answer != "" && !containsString(m.Options, m.Answer) {
			m.Answer = "" // the answer it pointed at is gone
		}
	}
	if err := domain.ValidateMarket(*m); err != nil {
		return nil, invalid(err.Error())
	}
	if err := s.checkPlayersExist(ctx, m.MatchID, m.FeaturedPlayerIDs); err != nil {
		return nil, err
	}
	if err := s.repo.UpdateMarket(ctx, *m); err != nil {
		return nil, err
	}
	return s.adminRound(ctx, m.RoundID)
}

// cleanScenario trims a custom scenario's text and applies the default points.
func cleanScenario(req dto.PredictionMarketRequest) (question string, options []string, points int) {
	question = strings.TrimSpace(req.Question)
	for _, o := range req.Options {
		if t := strings.TrimSpace(o); t != "" {
			options = append(options, t)
		}
	}
	points = req.Points
	if points == 0 {
		points = 3
	}
	return
}

func lineOnly(k domain.PredictionKind, l *float64) *float64 {
	switch k {
	case domain.PredTotalOU, domain.PredMatchXPOU, domain.PredTeamXPOU:
		return l
	}
	return nil
}

func containsString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// SetMarketAnswer records which option of a custom scenario came true and
// regrades the match. Unlike editing a scenario, it works after fans have
// picked and after the round closes: results arrive after the fact.
func (s *PredictionService) SetMarketAnswer(ctx context.Context, marketID, answer string) (*dto.PredictionAdminRound, error) {
	m, err := s.repo.GetMarket(ctx, marketID)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, notFound("question not found")
	}
	if m.Kind != domain.PredCustom {
		return nil, invalid("only custom scenarios have an answer you set by hand")
	}
	if answer != "" && !containsString(m.Options, answer) {
		return nil, invalid("the answer must be one of the options")
	}
	if err := s.repo.SetMarketAnswer(ctx, m.ID, answer); err != nil {
		return nil, err
	}
	if err := s.RegradeMatch(ctx, m.MatchID); err != nil {
		log.Printf("[ERROR] predictions: regrade after answer on %s: %v", m.ID, err)
	}
	return s.adminRound(ctx, m.RoundID)
}

func (s *PredictionService) DeleteMarket(ctx context.Context, marketID string) (*dto.PredictionAdminRound, error) {
	m, err := s.repo.GetMarket(ctx, marketID)
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, notFound("question not found")
	}
	if _, err := s.editableRound(ctx, m.RoundID); err != nil {
		return nil, err
	}
	if err := s.lockedByPicks(ctx, m); err != nil {
		return nil, err
	}
	if err := s.repo.DeleteMarket(ctx, m.ID); err != nil {
		return nil, err
	}
	return s.adminRound(ctx, m.RoundID)
}

// ── Results ──────────────────────────────────────────────────────────────────

// ConfirmMatch marks a match's stats as fully entered, which settles every pick
// on it onto the leaderboards (or, with confirmed=false, takes it back so stats
// can be corrected and the picks go provisional again).
func (s *PredictionService) ConfirmMatch(ctx context.Context, matchID, userID string, confirmed bool) (*dto.PredictionMatchAdmin, error) {
	infos, err := s.repo.MatchInfos(ctx, []string{matchID})
	if err != nil {
		return nil, err
	}
	info, ok := infos[matchID]
	if !ok {
		return nil, notFound("match not found")
	}
	if confirmed && info.Status != "FINISHED" {
		return nil, invalid("mark the match as finished before confirming its prediction results")
	}
	if err := s.repo.SetConfirmed(ctx, matchID, confirmed, userID); err != nil {
		return nil, err
	}
	// Regrade now, not in the background, so the admin sees the settled state.
	if err := s.RegradeMatch(ctx, matchID); err != nil {
		return nil, err
	}
	return s.matchAdminFor(ctx, matchID)
}

func (s *PredictionService) VoidMatch(ctx context.Context, matchID string, voided bool, reason string) (*dto.PredictionMatchAdmin, error) {
	infos, err := s.repo.MatchInfos(ctx, []string{matchID})
	if err != nil {
		return nil, err
	}
	if _, ok := infos[matchID]; !ok {
		return nil, notFound("match not found")
	}
	reason = strings.TrimSpace(reason)
	if voided && reason == "" {
		return nil, invalid("give a reason, fans will see it")
	}
	if err := s.repo.SetVoided(ctx, matchID, voided, reason); err != nil {
		return nil, err
	}
	if err := s.RegradeMatch(ctx, matchID); err != nil {
		return nil, err
	}
	return s.matchAdminFor(ctx, matchID)
}

// ── Settings ─────────────────────────────────────────────────────────────────

func (s *PredictionService) GetSettings(ctx context.Context) (*dto.PredictionSettings, error) {
	pp, err := s.repo.GetPoints(ctx)
	if err != nil {
		return nil, err
	}
	return &dto.PredictionSettings{Points: pp}, nil
}

func (s *PredictionService) SaveSettings(ctx context.Context, req dto.PredictionSettings) (*dto.PredictionSettings, error) {
	if !req.Points.Valid() {
		return nil, invalid("points can't be negative, and the banker multiplier must be between 1 and 10")
	}
	if err := s.repo.SavePoints(ctx, req.Points); err != nil {
		return nil, err
	}
	return &dto.PredictionSettings{Points: req.Points}, nil
}
