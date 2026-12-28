package service

import (
	"context"
	"sort"
	"strings"

	"showtime-backend/internal/arena/domain"
	"showtime-backend/internal/arena/store"
)

// ReportInput is a score a player or manager sends in. The score is what
// matters; player lines are optional extras.
type ReportInput struct {
	HomeScore     int        `json:"home_score"`
	AwayScore     int        `json:"away_score"`
	PenaltyWinner string     `json:"penalty_winner"`
	Stats         []StatLine `json:"stats"`
	Note          string     `json:"note"`
}

const maxNote = 500

// userClub is the club a signed-in user manages this season or, failing that,
// plays for. It returns "" when they belong to neither.
func (s *Service) userClub(ctx context.Context, tx *store.Store, userID string, among ...string) string {
	in := func(id string) bool {
		if len(among) == 0 {
			return true
		}
		for _, a := range among {
			if a == id {
				return true
			}
		}
		return false
	}
	if season, err := tx.CurrentSeason(ctx); err == nil {
		if c, err := tx.GetClubByManager(ctx, userID, &season.ID); err == nil && in(c.ID) {
			return c.ID
		}
	}
	if p, err := tx.GetPlayerByUser(ctx, userID); err == nil && p.ClubID != nil && in(*p.ClubID) {
		return *p.ClubID
	}
	return ""
}

// reporterClub is the side of a match the user may report for.
func (s *Service) reporterClub(ctx context.Context, tx *store.Store, userID string, m *domain.Match) (string, error) {
	if m.HomeClubID == nil || m.AwayClubID == nil {
		return "", badRequest("This match is waiting for its clubs.")
	}
	if id := s.userClub(ctx, tx, userID, *m.HomeClubID, *m.AwayClubID); id != "" {
		return id, nil
	}
	return "", forbidden("Only the players and the manager of %s or %s can report this result.", m.Home.Name, m.Away.Name)
}

// reportLock says why a result can't be reported yet, or "" if it can.
func (s *Service) reportLock(m *domain.Match) string {
	switch {
	case m.Played():
		return "This match already has a result."
	case m.Status == domain.MatchPostponed:
		return "This match is postponed."
	case m.KickoffAt != nil && m.KickoffAt.After(s.now()):
		return "You can report the result once the match has kicked off."
	}
	return ""
}

// ReportForm is the report screen: the entry grid for a match, plus the user's
// club's pending report if it has sent one.
type ReportForm struct {
	ResultForm
	// ClubID is the user's side of the match.
	ClubID     string               `json:"club_id"`
	Report     *domain.ResultReport `json:"report"`
	Locked     bool                 `json:"locked"`
	LockReason string               `json:"lock_reason"`
}

// ReportForm opens the report screen for a match the user's club is playing.
func (s *Service) ReportForm(ctx context.Context, userID, matchID string) (*ReportForm, error) {
	m, err := s.store.GetMatch(ctx, matchID)
	if err != nil {
		return nil, s.wrap(err, "Match")
	}
	clubID, err := s.reporterClub(ctx, s.store, userID, m)
	if err != nil {
		return nil, err
	}
	base, err := s.resultForm(ctx, matchID)
	if err != nil {
		return nil, err
	}
	out := &ReportForm{ResultForm: *base, ClubID: clubID}
	out.LockReason = s.reportLock(m)
	out.Locked = out.LockReason != ""

	pending, err := s.store.ListReports(ctx, store.ReportFilter{MatchID: matchID, ClubID: clubID, Status: domain.ReportPending, Limit: 1})
	if err != nil {
		return nil, s.wrap(err, "reports")
	}
	if len(pending) == 1 {
		r := pending[0]
		out.Report = &r
		overlayReport(&out.Home, &r)
		overlayReport(&out.Away, &r)
	}
	return out, nil
}

// overlayReport replaces a side's pre-filled rows with what the report says.
func overlayReport(side *ResultFormSide, r *domain.ResultReport) {
	byPlayer := map[string]domain.PlayerStat{}
	for _, x := range r.Stats {
		if x.ClubID == side.Club.ID {
			byPlayer[x.PlayerID] = x
		}
	}
	for i := range side.Players {
		row := &side.Players[i]
		*row = ResultFormRow{PlayerID: row.PlayerID, Gamertag: row.Gamertag, Position: row.Position, ShirtNumber: row.ShirtNumber}
		if x, ok := byPlayer[row.PlayerID]; ok {
			row.Included, row.Started, row.Goals, row.Assists, row.Rating, row.MOTM = true, x.Started, x.Goals, x.Assists, x.Rating, x.MOTM
		}
	}
}

// SubmitReport saves the user's club's report for a match, replacing one it
// sent earlier that nobody has settled yet.
func (s *Service) SubmitReport(ctx context.Context, userID, matchID string, in ReportInput) (*domain.ResultReport, error) {
	var id string
	err := s.store.InTx(ctx, func(tx *store.Store) error {
		if err := tx.LockMatch(ctx, matchID); err != nil {
			return err
		}
		m, err := tx.GetMatch(ctx, matchID)
		if err != nil {
			return err
		}
		clubID, err := s.reporterClub(ctx, tx, userID, m)
		if err != nil {
			return err
		}
		if why := s.reportLock(m); why != "" {
			return conflict("%s", why)
		}
		if in.HomeScore < 0 || in.AwayScore < 0 || in.HomeScore > maxScore || in.AwayScore > maxScore {
			return badRequest("Scores must be between 0 and %d.", maxScore)
		}

		var penalty *string
		knockout := m.Stage != domain.StageLeague
		if in.PenaltyWinner != "" {
			if in.PenaltyWinner != "home" && in.PenaltyWinner != "away" {
				return badRequest("The penalty winner must be home or away.")
			}
			if !knockout || in.HomeScore != in.AwayScore {
				return badRequest("A penalty winner only applies to a knockout match that finished level.")
			}
			p := in.PenaltyWinner
			penalty = &p
		}
		if knockout && in.HomeScore == in.AwayScore && penalty == nil {
			return badRequest("A knockout match can't end level. Say who won on penalties.")
		}

		note := cleanText(in.Note)
		if len(note) > maxNote {
			return badRequest("Keep the note under %d characters.", maxNote)
		}
		lines, err := s.checkStats(ctx, tx, m, in.Stats, in.HomeScore, in.AwayScore)
		if err != nil {
			return err
		}
		id, err = tx.UpsertReport(ctx, store.NewReport{
			MatchID: matchID, ClubID: clubID, UserID: userID,
			HomeScore: in.HomeScore, AwayScore: in.AwayScore, PenaltyWinner: penalty, Stats: lines, Note: note,
		})
		return err
	})
	if err != nil {
		return nil, s.wrap(err, "Match")
	}
	r, err := s.store.GetReport(ctx, id)
	return r, s.wrap(err, "Report")
}

// WithdrawReport takes back the user's club's pending report.
func (s *Service) WithdrawReport(ctx context.Context, userID, reportID string) error {
	err := s.store.InTx(ctx, func(tx *store.Store) error {
		r, err := tx.GetReport(ctx, reportID)
		if err != nil {
			return err
		}
		if s.userClub(ctx, tx, userID, r.ClubID) == "" {
			return forbidden("This isn't your club's report.")
		}
		if err := tx.LockReport(ctx, reportID); err != nil {
			return err
		}
		if r, err = tx.GetReport(ctx, reportID); err != nil {
			return err
		}
		if r.Status != domain.ReportPending {
			return conflict("This report has already been settled, so it can't be withdrawn.")
		}
		return tx.SetReportStatus(ctx, reportID, domain.ReportWithdrawn, "", "")
	})
	return s.wrap(err, "Report")
}

// ReportableMatch is a match the user's club hasn't a result for yet.
type ReportableMatch struct {
	domain.Match
	CanReport  bool   `json:"can_report"`
	LockReason string `json:"lock_reason"`
	// Report is the club's latest report on the match when it is still waiting
	// for an organiser or was turned down.
	Report *domain.ResultReport `json:"report"`
}

// ReportOverview is the "report results" list for the signed-in user.
type ReportOverview struct {
	// Club is nil when the user neither plays for nor manages a club.
	Club    *domain.ClubRef   `json:"club"`
	Matches []ReportableMatch `json:"matches"`
}

// ReportOverview lists the user's club's matches that still need a result.
func (s *Service) ReportOverview(ctx context.Context, userID string) (*ReportOverview, error) {
	out := &ReportOverview{Matches: []ReportableMatch{}}
	clubID := s.userClub(ctx, s.store, userID)
	if clubID == "" {
		return out, nil
	}
	club, err := s.store.GetClub(ctx, clubID, nil)
	if err != nil {
		return nil, s.wrap(err, "Club")
	}
	out.Club = &domain.ClubRef{ID: club.ID, Slug: club.Slug, Name: club.Name, Short: club.Short, Color: club.Color, CrestURL: club.CrestURL}

	season, err := s.currentSeason(ctx)
	if err != nil {
		return out, nil
	}
	matches, err := s.store.ListMatches(ctx, store.MatchFilter{SeasonID: season.ID, ClubID: clubID, State: "upcoming", Limit: 40})
	if err != nil {
		return nil, s.wrap(err, "matches")
	}
	reports, err := s.store.ListReports(ctx, store.ReportFilter{ClubID: clubID, Limit: 200})
	if err != nil {
		return nil, s.wrap(err, "reports")
	}
	latest := map[string]*domain.ResultReport{} // newest first, so the first seen wins
	for i := range reports {
		if _, ok := latest[reports[i].MatchID]; !ok {
			latest[reports[i].MatchID] = &reports[i]
		}
	}
	for _, m := range matches {
		if m.HomeClubID == nil || m.AwayClubID == nil {
			continue
		}
		rm := ReportableMatch{Match: m, LockReason: s.reportLock(&m)}
		rm.CanReport = rm.LockReason == ""
		if r := latest[m.ID]; r != nil && (r.Status == domain.ReportPending || r.Status == domain.ReportRejected) {
			rm.Report = r
		}
		out.Matches = append(out.Matches, rm)
	}
	return out, nil
}

// ---- organiser ----------------------------------------------------------------

// ReportGroup is one match with the reports its clubs sent in.
type ReportGroup struct {
	Match   domain.Match          `json:"match"`
	Reports []domain.ResultReport `json:"reports"`
	// Agree is true when both clubs reported and gave the same score.
	Agree bool `json:"agree"`
}

// ReportQueue is every report waiting for an organiser, grouped by match.
type ReportQueue struct {
	Pending int           `json:"pending"`
	Groups  []ReportGroup `json:"groups"`
}

// AdminReports lists the reports waiting for an organiser, oldest match first.
func (s *Service) AdminReports(ctx context.Context) (*ReportQueue, error) {
	reports, err := s.store.ListReports(ctx, store.ReportFilter{Status: domain.ReportPending})
	if err != nil {
		return nil, s.wrap(err, "reports")
	}
	q := &ReportQueue{Pending: len(reports), Groups: []ReportGroup{}}
	index := map[string]int{}
	for _, r := range reports {
		i, ok := index[r.MatchID]
		if !ok {
			m, err := s.store.GetMatch(ctx, r.MatchID)
			if err != nil {
				return nil, s.wrap(err, "Match")
			}
			q.Groups = append(q.Groups, ReportGroup{Match: *m, Reports: []domain.ResultReport{}})
			i = len(q.Groups) - 1
			index[r.MatchID] = i
		}
		q.Groups[i].Reports = append(q.Groups[i].Reports, r)
	}
	for i := range q.Groups {
		g := &q.Groups[i]
		g.Agree = len(g.Reports) == 2 && g.Reports[0].SameScore(g.Reports[1])
	}
	sort.SliceStable(q.Groups, func(i, j int) bool {
		a, b := q.Groups[i].Match.KickoffAt, q.Groups[j].Match.KickoffAt
		switch {
		case a == nil:
			return false
		case b == nil:
			return true
		}
		return a.Before(*b)
	})
	return q, nil
}

// AcceptReport confirms a club's report: its score and player lines become the
// match's result. The match's other pending reports are settled with it.
func (s *Service) AcceptReport(ctx context.Context, reviewerID, reportID string) (*domain.Match, error) {
	var matchID string
	err := s.store.InTx(ctx, func(tx *store.Store) error {
		r, err := tx.GetReport(ctx, reportID)
		if err != nil {
			return err
		}
		matchID = r.MatchID
		// Lock the match before the report, the same order a direct result takes.
		if err := tx.LockMatch(ctx, matchID); err != nil {
			return err
		}
		if err := tx.LockReport(ctx, reportID); err != nil {
			return err
		}
		if r, err = tx.GetReport(ctx, reportID); err != nil {
			return err
		}
		if r.Status != domain.ReportPending {
			return conflict("This report has already been settled.")
		}
		m, err := tx.GetMatch(ctx, matchID)
		if err != nil {
			return err
		}
		if m.Played() {
			return conflict("This match already has a result. Clear it first if you want to use this report.")
		}
		in := ResultInput{HomeScore: r.HomeScore, AwayScore: r.AwayScore}
		if r.PenaltyWinner != nil {
			in.PenaltyWinner = *r.PenaltyWinner
		}
		for _, x := range r.Stats {
			in.Stats = append(in.Stats, StatLine{PlayerID: x.PlayerID, ClubID: x.ClubID, Started: x.Started, Goals: x.Goals, Assists: x.Assists, Rating: x.Rating, MOTM: x.MOTM, Detail: x.Detail})
		}
		applied, err := s.applyResult(ctx, tx, matchID, in)
		if err != nil {
			return err
		}
		if err := tx.SetReportStatus(ctx, reportID, domain.ReportAccepted, "", reviewerID); err != nil {
			return err
		}
		return tx.SettlePendingReports(ctx, matchID, reportID, applied.home, applied.away, applied.penalty, reviewerID)
	})
	if err != nil {
		return nil, s.wrap(err, "Report")
	}
	m, err := s.store.GetMatch(ctx, matchID)
	return m, s.wrap(err, "Match")
}

// RejectReport turns a report down, with a reason the club can read.
func (s *Service) RejectReport(ctx context.Context, reviewerID, reportID, reason string) (*domain.ResultReport, error) {
	reason = cleanText(reason)
	if reason == "" {
		return nil, badRequest("Say why, so the club knows what to fix.")
	}
	if len(reason) > maxNote {
		return nil, badRequest("Keep the reason under %d characters.", maxNote)
	}
	err := s.store.InTx(ctx, func(tx *store.Store) error {
		if err := tx.LockReport(ctx, reportID); err != nil {
			return err
		}
		r, err := tx.GetReport(ctx, reportID)
		if err != nil {
			return err
		}
		if r.Status != domain.ReportPending {
			return conflict("This report has already been settled.")
		}
		return tx.SetReportStatus(ctx, reportID, domain.ReportRejected, strings.TrimSpace(reason), reviewerID)
	})
	if err != nil {
		return nil, s.wrap(err, "Report")
	}
	r, err := s.store.GetReport(ctx, reportID)
	return r, s.wrap(err, "Report")
}
