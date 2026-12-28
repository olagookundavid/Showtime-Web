package service

import (
	"context"
	"math"
	"sort"
	"time"

	"showtime-backend/internal/arena/domain"
	"showtime-backend/internal/arena/store"
)

// StatLine is one player's numbers in a match, as an admin enters them.
type StatLine struct {
	PlayerID string                   `json:"player_id"`
	ClubID   string                   `json:"club_id"`
	Started  bool                     `json:"started"`
	Goals    int                      `json:"goals"`
	Assists  int                      `json:"assists"`
	Rating   *float64                 `json:"rating"`
	MOTM     bool                     `json:"motm"`
	Detail   *domain.PlayerStatDetail `json:"detail"`
}

// ResultInput is a match result. For a forfeit, ForfeitWinner is "home" or "away",
// the score is set to 3-0 for that side and no player stats are kept.
type ResultInput struct {
	HomeScore     int        `json:"home_score"`
	AwayScore     int        `json:"away_score"`
	PenaltyWinner string     `json:"penalty_winner"`
	ForfeitWinner string     `json:"forfeit_winner"`
	Stats         []StatLine `json:"stats"`
}

const maxScore = 99

// RecordResult saves a match's score and player stats in one transaction, and for
// a knockout match moves the winner into the next round.
func (s *Service) RecordResult(ctx context.Context, matchID string, in ResultInput) (*domain.Match, error) {
	return s.RecordResultBy(ctx, "", matchID, in)
}

// RecordResultBy is RecordResult for a named organiser. Any reports the clubs
// sent in for the match are settled by it: one with the same score counts as
// confirmed, the others as replaced.
func (s *Service) RecordResultBy(ctx context.Context, reviewerID, matchID string, in ResultInput) (*domain.Match, error) {
	err := s.store.InTx(ctx, func(tx *store.Store) error {
		applied, err := s.applyResult(ctx, tx, matchID, in)
		if err != nil {
			return err
		}
		return tx.SettlePendingReports(ctx, matchID, "", applied.home, applied.away, applied.penalty, reviewerID)
	})
	if err != nil {
		return nil, s.wrap(err, "Match")
	}
	m, err := s.store.GetMatch(ctx, matchID)
	return m, s.wrap(err, "Match")
}

// appliedResult is the score a match ended up with.
type appliedResult struct {
	home, away int
	penalty    *string
}

// applyResult writes a result inside tx. Player goals may fall short of the
// score, because whoever enters it only has to give the numbers they know.
func (s *Service) applyResult(ctx context.Context, tx *store.Store, matchID string, in ResultInput) (appliedResult, error) {
	if err := tx.LockMatch(ctx, matchID); err != nil {
		return appliedResult{}, err
	}
	m, err := tx.GetMatch(ctx, matchID)
	if err != nil {
		return appliedResult{}, err
	}
	if m.HomeClubID == nil || m.AwayClubID == nil {
		return appliedResult{}, badRequest("This match is waiting for its clubs, so it can't have a result yet.")
	}

	status := domain.MatchCompleted
	home, away := in.HomeScore, in.AwayScore
	var penalty *string
	stats := in.Stats

	switch in.ForfeitWinner {
	case "":
		if home < 0 || away < 0 || home > maxScore || away > maxScore {
			return appliedResult{}, badRequest("Scores must be between 0 and %d.", maxScore)
		}
	case "home":
		status, home, away, stats = domain.MatchForfeit, 3, 0, nil
	case "away":
		status, home, away, stats = domain.MatchForfeit, 0, 3, nil
	default:
		return appliedResult{}, badRequest("The forfeit winner must be home or away.")
	}

	knockout := m.Stage != domain.StageLeague
	if in.PenaltyWinner != "" {
		if in.PenaltyWinner != "home" && in.PenaltyWinner != "away" {
			return appliedResult{}, badRequest("The penalty winner must be home or away.")
		}
		if !knockout || home != away {
			return appliedResult{}, badRequest("A penalty winner only applies to a knockout match that finished level.")
		}
		p := in.PenaltyWinner
		penalty = &p
	}
	if knockout && status == domain.MatchCompleted && home == away && penalty == nil {
		return appliedResult{}, badRequest("A knockout match can't end level. Say who won on penalties.")
	}

	// A knockout result can't change once the next round has been played.
	if m.FeedsMatchID != nil {
		next, err := tx.GetMatch(ctx, *m.FeedsMatchID)
		if err != nil {
			return appliedResult{}, err
		}
		if next.Played() {
			return appliedResult{}, conflict("The next round has already been played, so this result is locked.")
		}
	}

	lines, err := s.checkStats(ctx, tx, m, stats, home, away)
	if err != nil {
		return appliedResult{}, err
	}
	if err := tx.SetResult(ctx, matchID, status, home, away, penalty); err != nil {
		return appliedResult{}, err
	}
	if err := tx.ReplaceMatchStats(ctx, matchID, lines); err != nil {
		return appliedResult{}, err
	}
	return appliedResult{home: home, away: away, penalty: penalty}, s.advanceWinner(ctx, tx, matchID)
}

// checkStats validates the player lines against the score and the squads. A
// club's player goals may add up to less than its score (not everything gets
// recorded) but never to more.
func (s *Service) checkStats(ctx context.Context, tx *store.Store, m *domain.Match, in []StatLine, home, away int) ([]domain.PlayerStat, error) {
	if len(in) == 0 {
		return nil, nil
	}
	existing, err := tx.ListMatchStats(ctx, m.ID)
	if err != nil {
		return nil, err
	}
	allowed := map[string]bool{} // "club:player"
	for _, e := range existing {
		allowed[e.ClubID+":"+e.PlayerID] = true
	}
	rosters := map[string]map[string]domain.RosterPlayer{}
	for _, cid := range []string{*m.HomeClubID, *m.AwayClubID} {
		r, _, err := tx.RosterMap(ctx, cid)
		if err != nil {
			return nil, err
		}
		rosters[cid] = r
	}

	score := map[string]int{*m.HomeClubID: home, *m.AwayClubID: away}
	goals := map[string]int{}
	assists := map[string]int{}
	rows := map[string]int{}
	seen := map[string]bool{}
	motms := 0
	out := make([]domain.PlayerStat, 0, len(in))

	for _, l := range in {
		if l.ClubID != *m.HomeClubID && l.ClubID != *m.AwayClubID {
			return nil, badRequest("A player line names a club that isn't in this match.")
		}
		if seen[l.PlayerID] {
			return nil, badRequest("A player appears twice in the stats.")
		}
		seen[l.PlayerID] = true
		if _, onSquad := rosters[l.ClubID][l.PlayerID]; !onSquad && !allowed[l.ClubID+":"+l.PlayerID] {
			return nil, badRequest("A player in the stats isn't on that club's squad.")
		}
		if l.Goals < 0 || l.Assists < 0 || l.Goals > maxScore || l.Assists > maxScore {
			return nil, badRequest("Goals and assists must be between 0 and %d.", maxScore)
		}
		var rating *float64
		if l.Rating != nil {
			r := math.Round(*l.Rating*10) / 10
			if r < 0 || r > 10 {
				return nil, badRequest("Ratings run from 0 to 10.")
			}
			rating = &r
		}
		if l.MOTM {
			motms++
		}
		detail, err := validateDetail(l.Detail)
		if err != nil {
			return nil, err
		}
		goals[l.ClubID] += l.Goals
		assists[l.ClubID] += l.Assists
		rows[l.ClubID]++
		out = append(out, domain.PlayerStat{PlayerID: l.PlayerID, ClubID: l.ClubID, Started: l.Started, Goals: l.Goals, Assists: l.Assists, Rating: rating, MOTM: l.MOTM, Detail: detail})
	}
	if motms > 1 {
		return nil, badRequest("Only one player can be man of the match.")
	}
	for cid, n := range rows {
		if n == 0 {
			continue
		}
		name := m.Home.Name
		if cid == *m.AwayClubID {
			name = m.Away.Name
		}
		if goals[cid] > score[cid] {
			return nil, badRequest("%s scored %d, but the players' goals add up to %d.", name, score[cid], goals[cid])
		}
		if assists[cid] > score[cid] {
			return nil, badRequest("%s scored %d, so they can't have %d assists.", name, score[cid], assists[cid])
		}
	}
	return out, nil
}

// validateDetail checks a player's optional full stat breakdown: counts can't
// be negative, and percentages run from 0 to 100. nil (nothing entered) is fine.
func validateDetail(d *domain.PlayerStatDetail) (*domain.PlayerStatDetail, error) {
	if d == nil {
		return nil, nil
	}
	counts := []*int{
		d.Shots, d.Passes, d.Dribbles, d.Tackles, d.Offsides, d.FoulsCommitted,
		d.PossessionWon, d.PossessionLost, d.MinutesPlayed,
		d.GKShotsAgainst, d.GKShotsOnTarget, d.GKSaves, d.GKGoalsConceded,
		d.GKPunchSaves, d.GKRushSaves, d.GKPenaltySaves, d.GKPenaltyGoalsConceded,
		d.GKShootoutSaves, d.GKShootoutGoalsConceded, d.GKPunchClearance, d.GKCrossClaims,
	}
	for _, c := range counts {
		if c != nil && *c < 0 {
			return nil, badRequest("Stat counts can't be negative.")
		}
	}
	for _, n := range d.GKShotTypesSaved {
		if n < 0 {
			return nil, badRequest("Stat counts can't be negative.")
		}
	}
	percents := []*float64{d.ShotAccuracy, d.PassAccuracy, d.DribbleSuccessRate, d.TackleSuccessRate, d.GKSaveSuccessRate}
	for _, p := range percents {
		if p != nil && (*p < 0 || *p > 100) {
			return nil, badRequest("Percentages must be between 0 and 100.")
		}
	}
	distances := []*float64{d.DistanceCoveredKm, d.DistanceSprintedKm}
	for _, dist := range distances {
		if dist != nil && *dist < 0 {
			return nil, badRequest("Distance can't be negative.")
		}
	}
	return d, nil
}

// advanceWinner puts a decided knockout match's winner into the match it feeds.
func (s *Service) advanceWinner(ctx context.Context, tx *store.Store, matchID string) error {
	m, err := tx.GetMatch(ctx, matchID)
	if err != nil {
		return err
	}
	if m.Stage == domain.StageLeague || m.FeedsMatchID == nil || m.FeedsSlot == nil {
		return nil
	}
	winner, err := domain.KnockoutWinner(*m)
	if err != nil {
		return nil // no decisive result (yet): nothing to advance
	}
	return tx.SetMatchClub(ctx, *m.FeedsMatchID, *m.FeedsSlot, &winner)
}

// ClearResult takes a result off a match (for a mistaken entry).
func (s *Service) ClearResult(ctx context.Context, matchID string) (*domain.Match, error) {
	err := s.store.InTx(ctx, func(tx *store.Store) error {
		if err := tx.LockMatch(ctx, matchID); err != nil {
			return err
		}
		m, err := tx.GetMatch(ctx, matchID)
		if err != nil {
			return err
		}
		if !m.Played() {
			return badRequest("This match has no result to clear.")
		}
		if m.FeedsMatchID != nil && m.FeedsSlot != nil {
			next, err := tx.GetMatch(ctx, *m.FeedsMatchID)
			if err != nil {
				return err
			}
			if next.Played() {
				return conflict("The next round has already been played, so this result is locked.")
			}
			if err := tx.SetMatchClub(ctx, next.ID, *m.FeedsSlot, nil); err != nil {
				return err
			}
		}
		if err := tx.DeleteMatchStats(ctx, matchID); err != nil {
			return err
		}
		return tx.ClearResult(ctx, matchID)
	})
	if err != nil {
		return nil, s.wrap(err, "Match")
	}
	m, err := s.store.GetMatch(ctx, matchID)
	return m, s.wrap(err, "Match")
}

// ResultFormSide is one club's half of the result entry grid.
type ResultFormSide struct {
	Club    domain.ClubRef  `json:"club"`
	Players []ResultFormRow `json:"players"`
}

// ResultFormRow is a squad member with the numbers already entered for them (or a
// starting guess from the team sheet).
type ResultFormRow struct {
	PlayerID    string                   `json:"player_id"`
	Gamertag    string                   `json:"gamertag"`
	Position    string                   `json:"position"`
	ShirtNumber *int                     `json:"shirt_number"`
	Included    bool                     `json:"included"`
	Started     bool                     `json:"started"`
	Goals       int                      `json:"goals"`
	Assists     int                      `json:"assists"`
	Rating      *float64                 `json:"rating"`
	MOTM        bool                     `json:"motm"`
	Detail      *domain.PlayerStatDetail `json:"detail"`
}

// ResultForm is everything the result screen needs.
type ResultForm struct {
	Match domain.Match   `json:"match"`
	Home  ResultFormSide `json:"home"`
	Away  ResultFormSide `json:"away"`
	// Reports are the scores the clubs have sent in that still wait for an
	// organiser. Only the organiser's form carries them.
	Reports []domain.ResultReport `json:"reports"`
}

// ResultForm builds the result entry screen for a match. Players already in the
// match's stats come first with their numbers; otherwise the submitted team sheet
// pre-selects the starters and bench; otherwise the squad is listed unselected.
func (s *Service) ResultForm(ctx context.Context, matchID string) (*ResultForm, error) {
	form, err := s.resultForm(ctx, matchID)
	if err != nil {
		return nil, err
	}
	reports, err := s.store.ListReports(ctx, store.ReportFilter{MatchID: matchID, Status: domain.ReportPending})
	if err != nil {
		return nil, s.wrap(err, "reports")
	}
	form.Reports = reports
	return form, nil
}

// resultForm is the entry grid without the clubs' reports.
func (s *Service) resultForm(ctx context.Context, matchID string) (*ResultForm, error) {
	m, err := s.store.GetMatch(ctx, matchID)
	if err != nil {
		return nil, s.wrap(err, "Match")
	}
	if m.Home == nil || m.Away == nil {
		return nil, badRequest("This match is waiting for its clubs.")
	}
	stats, err := s.store.ListMatchStats(ctx, matchID)
	if err != nil {
		return nil, s.wrap(err, "stats")
	}
	byPlayer := map[string]domain.PlayerStat{}
	for _, x := range stats {
		byPlayer[x.PlayerID] = x
	}

	build := func(club *domain.ClubRef) (ResultFormSide, error) {
		side := ResultFormSide{Club: *club, Players: []ResultFormRow{}}
		squad, err := s.store.Roster(ctx, club.ID)
		if err != nil {
			return side, err
		}
		sheet, err := s.store.GetSheet(ctx, matchID, club.ID)
		if err != nil && err != store.ErrNotFound {
			return side, err
		}
		starters, bench := map[string]bool{}, map[string]bool{}
		if sheet != nil && sheet.Status == domain.SheetSubmitted {
			for _, st := range sheet.Starters {
				starters[st.PlayerID] = true
			}
			for _, b := range sheet.Bench {
				bench[b] = true
			}
		}
		seen := map[string]bool{}
		add := func(id, tag, pos string, shirt *int) {
			row := ResultFormRow{PlayerID: id, Gamertag: tag, Position: pos, ShirtNumber: shirt}
			if x, ok := byPlayer[id]; ok && x.ClubID == club.ID {
				row.Included, row.Started, row.Goals, row.Assists, row.Rating, row.MOTM, row.Detail = true, x.Started, x.Goals, x.Assists, x.Rating, x.MOTM, x.Detail
			} else if len(stats) == 0 && (starters[id] || bench[id]) {
				row.Included, row.Started = true, starters[id]
			}
			seen[id] = true
			side.Players = append(side.Players, row)
		}
		for _, p := range squad {
			add(p.ID, p.Gamertag, p.PrimaryPosition, p.ShirtNumber)
		}
		// Someone who played but has since moved on still belongs to this match.
		for _, x := range stats {
			if x.ClubID == club.ID && !seen[x.PlayerID] {
				if p, err := s.store.GetPlayer(ctx, x.PlayerID); err == nil {
					add(p.ID, p.Gamertag, p.PrimaryPosition, nil)
				}
			}
		}
		sort.SliceStable(side.Players, func(i, j int) bool {
			a, b := side.Players[i], side.Players[j]
			if a.Included != b.Included {
				return a.Included
			}
			if a.Started != b.Started {
				return a.Started
			}
			return false
		})
		return side, nil
	}
	form := &ResultForm{Match: *m, Reports: []domain.ResultReport{}}
	if form.Home, err = build(m.Home); err != nil {
		return nil, s.wrap(err, "squad")
	}
	if form.Away, err = build(m.Away); err != nil {
		return nil, s.wrap(err, "squad")
	}
	return form, nil
}

// ---- playoffs --------------------------------------------------------------

// GeneratePlayoffs builds a division's knockout bracket from its final league
// table. The league must be finished.
func (s *Service) GeneratePlayoffs(ctx context.Context, divisionID string) ([]domain.Match, error) {
	err := s.store.InTx(ctx, func(tx *store.Store) error {
		if err := tx.GetDivisionForUpdate(ctx, divisionID); err != nil {
			return err
		}
		d, err := tx.GetDivision(ctx, divisionID)
		if err != nil {
			return err
		}
		if d.PlayoffSpots == 0 {
			return badRequest("%s has no playoff places.", d.Name)
		}
		total, played, err := tx.CountMatches(ctx, divisionID, domain.StageLeague)
		if err != nil {
			return err
		}
		if total == 0 {
			return badRequest("%s has no league fixtures yet.", d.Name)
		}
		if played < total {
			return badRequest("%d league match(es) in %s still need a result before the playoffs.", total-played, d.Name)
		}
		for _, stage := range []string{domain.StageQuarter, domain.StageSemi, domain.StageFinal} {
			n, _, err := tx.CountMatches(ctx, divisionID, stage)
			if err != nil {
				return err
			}
			if n > 0 {
				return conflict("The playoffs for %s have already been made.", d.Name)
			}
		}

		table, err := s.table(ctx, tx, divisionID)
		if err != nil {
			return err
		}
		ranked := make([]string, 0, len(table))
		for _, r := range table {
			ranked = append(ranked, r.Club.ID)
		}
		plan, err := domain.PlanBracket(d.PlayoffSpots, ranked)
		if err != nil {
			return badRequest("%s", err.Error())
		}

		// Playoffs follow the last league match, one round after another, each
		// dealt into the season's kick-off slots in turn.
		lastWeek, err := tx.ListMatches(ctx, store.MatchFilter{DivisionID: divisionID, Stage: domain.StageLeague, Newest: true, Limit: 1})
		if err != nil {
			return err
		}
		startAfter := s.today()
		if len(lastWeek) == 1 && lastWeek[0].KickoffAt != nil {
			startAfter = *lastWeek[0].KickoffAt
		}
		matchweek := 1
		if len(lastWeek) == 1 {
			matchweek = lastWeek[0].Matchweek + 1
		}

		// Give every round the plan actually uses its own matchweek and kick-offs,
		// in order (quarters, then semis, then the final). A round starts on the
		// day after the one before it ended.
		kickoffsByStage := map[string][]time.Time{}
		mwByStage := map[string]int{}
		after, mw := startAfter, matchweek
		for _, stage := range []string{domain.StageQuarter, domain.StageSemi, domain.StageFinal} {
			count := 0
			for _, b := range plan {
				if b.Stage == stage {
					count++
				}
			}
			if count == 0 {
				continue
			}
			from := after.In(domain.Lagos)
			from = time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, domain.Lagos).AddDate(0, 0, 1)
			times, err := domain.DealKickoffs(d.MatchSlots, from, count)
			if err != nil {
				return badRequest("%s", err.Error())
			}
			kickoffsByStage[stage] = times
			mwByStage[stage] = mw
			after = times[len(times)-1]
			mw++
		}

		ids := map[string]string{}
		slotByStage := map[string]int{}
		for _, b := range plan {
			ko := kickoffsByStage[b.Stage][slotByStage[b.Stage]]
			slotByStage[b.Stage]++
			nm := store.NewMatch{SeasonID: d.SeasonID, DivisionID: divisionID, Stage: b.Stage, Matchweek: mwByStage[b.Stage], KickoffAt: &ko}
			// A bye can seat one side of a match (e.g. semi1's home) while the
			// other still waits for a feeder, so each side is set independently.
			if b.HomeClubID != "" {
				h := b.HomeClubID
				nm.HomeClubID = &h
			}
			if b.AwayClubID != "" {
				a := b.AwayClubID
				nm.AwayClubID = &a
			}
			id, err := tx.InsertMatch(ctx, nm)
			if err != nil {
				return err
			}
			ids[b.Key] = id
		}
		for _, b := range plan {
			if b.FeedsKey != "" {
				if err := tx.SetFeeds(ctx, ids[b.Key], ids[b.FeedsKey], b.FeedsSlot); err != nil {
					return err
				}
			}
		}
		// The season moves into its playoffs the first time one is made.
		season, err := tx.GetSeasonForUpdate(ctx, d.SeasonID)
		if err != nil {
			return err
		}
		if season.Status == domain.SeasonActive {
			return tx.SetSeasonStatus(ctx, season.ID, domain.SeasonPlayoffs)
		}
		return nil
	})
	if err != nil {
		return nil, s.wrap(err, "Division")
	}
	out := []domain.Match{}
	for _, stage := range []string{domain.StageQuarter, domain.StageSemi, domain.StageFinal} {
		ms, err := s.store.ListMatches(ctx, store.MatchFilter{DivisionID: divisionID, Stage: stage})
		if err != nil {
			return nil, s.wrap(err, "matches")
		}
		out = append(out, ms...)
	}
	return out, nil
}
