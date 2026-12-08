package services

import (
	"context"
	"errors"
	"fmt"
	"pkg-common/logger"
	"showtime-backend/internal/domain"
	"showtime-backend/internal/dto"
	"showtime-backend/internal/ports"
	"sort"
	"time"
)

type IMatchService interface {
	GetCompetitions(ctx context.Context, page, limit int, search string, status string) (dto.PaginatedResult[dto.CompetitionResponse], error)
	CreateCompetition(ctx context.Context, comp *domain.Competition) error
	UpdateCompetition(ctx context.Context, comp *domain.Competition) error
	DeleteCompetition(ctx context.Context, id string) error
	GetTeams(ctx context.Context, page, limit int, search string, status string) (dto.PaginatedResult[dto.TeamResponse], error)
	GetAllTeams(ctx context.Context, status string, page, limit int) ([]dto.TeamResponse, int, error)
	// GetTeamByID fetches one team directly, so callers that want a single team
	// don't have to page through the whole list looking for it.
	GetTeamByID(ctx context.Context, id string) (*dto.TeamResponse, error)
	GetTeamsByCompetition(ctx context.Context, competitionID string, status string, page, limit int) ([]dto.TeamResponse, int, error)
	AddTeamToCompetition(ctx context.Context, competitionID, teamID string) error
	RemoveTeamFromCompetition(ctx context.Context, competitionID, teamID string) error
	GetMatches(ctx context.Context, competitionID string, teamID string, status string, page, limit int, search string, eventDayID string) (dto.PaginatedResult[dto.MatchResponse], error)
	GetStandings(ctx context.Context, competitionID string, page, limit int) ([]dto.StandingResponse, int, error)
	CreateMatch(ctx context.Context, match *domain.Match) error
	// OtherTournamentMatches lists matches that other tournaments already have on a
	// date that has not passed, so adding one beside them can be confirmed first.
	OtherTournamentMatches(ctx context.Context, date time.Time, competitionID, excludeMatchID string) ([]dto.SharedDayMatch, error)
	UpdateMatch(ctx context.Context, match *domain.Match) error
	DeleteMatch(ctx context.Context, id string) error
	RecalculateStandings(ctx context.Context, competitionID string) error
	CreateStanding(ctx context.Context, standing *domain.Standing) error
	UpdateStanding(ctx context.Context, standing *domain.Standing) error
	DeleteStanding(ctx context.Context, id string) error
	CreateTeam(ctx context.Context, team *domain.Team) error
	UpdateTeam(ctx context.Context, team *domain.Team) error
	DeleteTeam(ctx context.Context, id string) error
	GenerateBracket(ctx context.Context, competitionID string, req dto.GenerateBracketRequest) error
	ResetBracket(ctx context.Context, competitionID string) error
	SaveTeamSheet(ctx context.Context, matchID string, req dto.SaveTeamSheetRequest) error
	GetTeamSheet(ctx context.Context, matchID string) (*domain.MatchTeamSheet, error)
	GetMatchDetail(ctx context.Context, matchID string) (*domain.MatchDetail, error)
	GetMatchByID(ctx context.Context, id string) (*domain.Match, error)
	GetMatchDaysByCompetition(ctx context.Context, competitionID string, page, limit int) ([]string, int, error)
	GetEligiblePlayersForMatchDay(ctx context.Context, competitionID string, date string, page, limit int) ([]domain.Player, int, error)
	FemalePlayerIDs(ctx context.Context, playerIDs []string) (map[string]bool, error)
	OverrideMatchMVP(ctx context.Context, matchID string, playerID *string, override bool) error
	SetMatchScore(ctx context.Context, matchID string, home, away int) error
	SetupCup(ctx context.Context, competitionID string, req dto.SetupCupRequest) error
	FillCupRound(ctx context.Context, competitionID string) error
	AutoFillCupRounds(ctx context.Context) error
	GetCupState(ctx context.Context, competitionID string) (*dto.CupStateResponse, error)
}

type MatchService struct {
	repo            ports.MatchRepository
	storage         ports.StorageService
	contractService IContractService
	// fantasyService is optional: fixtures are edited in environments where
	// fantasy is not wired up, and a nil one simply means no resync.
	fantasyService IFantasyService
	logger         *logger.Logger
	// playerTickets is optional: when set, saving a team sheet issues a ticket to
	// every player named on it.
	playerTickets PlayerTicketIssuer
	// predictions is optional: when set, a score, status or team-sheet change
	// regrades the fans' predictions on that match.
	predictions PredictionRegrader
}

// PlayerTicketIssuer turns a saved team sheet into player tickets.
type PlayerTicketIssuer interface {
	SyncSheet(ctx context.Context, matchID, teamID string) (*dto.PlayerTicketSyncResponse, error)
}

// WithPlayerTickets wires in player tickets, so a saved team sheet hands every
// player named on it a ticket for the match.
func (s *MatchService) WithPlayerTickets(issuer PlayerTicketIssuer) *MatchService {
	s.playerTickets = issuer
	return s
}

func NewMatchService(repo ports.MatchRepository, storage ports.StorageService, contractService IContractService) IMatchService {
	return &MatchService{repo: repo, storage: storage, contractService: contractService}
}

// WithFantasyResync wires the fantasy scheduler in after construction, so a
// fixture change can bring the fantasy season's match days along with it.
// Separate from the constructor because the two services are built in the same
// pass and would otherwise be a cycle.
func (s *MatchService) WithFantasyResync(fantasy IFantasyService, log *logger.Logger) *MatchService {
	s.fantasyService = fantasy
	s.logger = log
	return s
}

// WithPredictions wires the fan-predictions grader in after construction.
func (s *MatchService) WithPredictions(p PredictionRegrader) *MatchService {
	s.predictions = p
	return s
}

func (s *MatchService) queuePredictionRegrade(matchID string) {
	if s.predictions != nil {
		s.predictions.QueueRegrade(matchID)
	}
}

func (s *MatchService) triggerContractCheck(teamIDs ...string) {
	if s.contractService != nil {
		_ = SubmitJob(func() {
			_, _ = s.contractService.CheckAndExpireContracts(context.Background(), teamIDs...)
		})
	}
}

// triggerFantasyResync keeps a fantasy season's match days in step with the
// fixtures they are built from. A gameweek is one date the competition plays on,
// so adding, moving, postponing or deleting a fixture can change the shape of
// the season — and before this it did not, leaving the two schedules to drift
// apart until someone noticed.
//
// Fire-and-forget on a worker: the admin saving a fixture should not wait on it,
// and a resync failure must not fail their save. The sync is idempotent, so the
// next fixture change repairs anything a failed run left behind.
func (s *MatchService) triggerFantasyResync(competitionID string) {
	if s.fantasyService == nil || competitionID == "" {
		return
	}
	_ = SubmitJob(func() {
		if err := s.fantasyService.SyncGameweeksForCompetition(context.Background(), competitionID); err != nil {
			s.log("fantasy gameweek resync failed for competition " + competitionID + ": " + err.Error())
		}
	})
}

func (s *MatchService) log(msg string) {
	if s.logger != nil {
		s.logger.Error(msg, nil)
	}
}


func (s *MatchService) isCompleted(ctx context.Context, competitionID string) (bool, error) {
	if competitionID == "" {
		return false, nil
	}
	comp, err := s.repo.GetCompetitionByID(ctx, competitionID)
	if err != nil {
		return false, err
	}
	return comp != nil && comp.Status == "completed", nil
}

// competitionState fetches a competition once and reports the two things the
// match flows care about: locked-for-editing, and the format itself (callers
// derive hasBracket/hasStandings from it — Preseason and Cup share Season's
// "no bracket" match rules but Playoffs' "no standings" behavior).
func (s *MatchService) competitionState(ctx context.Context, competitionID string) (completed bool, format string, err error) {
	if competitionID == "" {
		return false, "", nil
	}
	comp, err := s.repo.GetCompetitionByID(ctx, competitionID)
	if err != nil {
		return false, "", err
	}
	if comp == nil {
		return false, "", nil
	}
	return comp.Status == "completed", comp.Format, nil
}

// validateBracketLink ensures a feeds_match pointer is sane: HOME/AWAY slot,
// not self-referencing, and the target lives in the same competition.
func (s *MatchService) validateBracketLink(ctx context.Context, match *domain.Match) error {
	if match.FeedsMatchID == nil || *match.FeedsMatchID == "" {
		match.FeedsMatchID = nil
		return nil
	}
	if match.FeedsSlot != "HOME" && match.FeedsSlot != "AWAY" {
		return fmt.Errorf("feeds_slot must be HOME or AWAY when feeds_match_id is set")
	}
	if match.ID != "" && *match.FeedsMatchID == match.ID {
		return fmt.Errorf("a match cannot feed itself")
	}
	target, err := s.repo.GetMatchByID(ctx, *match.FeedsMatchID)
	if err != nil {
		return fmt.Errorf("feeds_match_id does not reference an existing match")
	}
	if target.CompetitionID != match.CompetitionID {
		return fmt.Errorf("a match can only feed a match in the same competition")
	}
	return nil
}

// advanceWinner propagates a knockout result down the bracket: the winner of
// the given match is written into the home/away slot it feeds. If the match
// has no decided winner (not finished, or the result was edited away), the
// slot is cleared back to TBD. Score edits that flip the winner simply
// overwrite the slot.
func (s *MatchService) advanceWinner(ctx context.Context, matchID string) error {
	return s.advanceWinnerDepth(ctx, matchID, 0)
}

func (s *MatchService) advanceWinnerDepth(ctx context.Context, matchID string, depth int) error {
	// Depth guard: a real bracket is at most a handful of rounds deep; this
	// only trips if feeds pointers were misconfigured into a cycle.
	if depth > 16 {
		return fmt.Errorf("bracket advance aborted: feeds_match chain too deep (cycle?)")
	}
	m, err := s.repo.GetMatchByID(ctx, matchID)
	if err != nil || m == nil {
		return err
	}
	if m.FeedsMatchID == nil || (m.FeedsSlot != "HOME" && m.FeedsSlot != "AWAY") {
		return nil
	}

	var winner *string
	if m.Status == domain.MatchStatusFinished {
		isBye := (m.HomeTeamID != "" && m.AwayTeamID == "") || (m.HomeTeamID == "" && m.AwayTeamID != "")
		if isBye {
			if m.HomeTeamID != "" {
				winner = &m.HomeTeamID
			} else {
				winner = &m.AwayTeamID
			}
		} else if m.HomeScore != nil && m.AwayScore != nil {
			switch {
			case *m.HomeScore > *m.AwayScore && m.HomeTeamID != "":
				winner = &m.HomeTeamID
			case *m.AwayScore > *m.HomeScore && m.AwayTeamID != "":
				winner = &m.AwayTeamID
			}
		}
	}
	if err := s.repo.SetMatchSlot(ctx, *m.FeedsMatchID, m.FeedsSlot, winner); err != nil {
		return err
	}
	// Re-propagate in case the next match was already finished and its winner
	// just changed (e.g. an admin corrected an earlier score). The chain stops
	// at the first match without a decided result.
	return s.advanceWinnerDepth(ctx, *m.FeedsMatchID, depth+1)
}

func (s *MatchService) GetCompetitions(ctx context.Context, page, limit int, search string, status string) (dto.PaginatedResult[dto.CompetitionResponse], error) {
	competitions, total, err := s.repo.GetCompetitions(ctx, page, limit, search, status)
	if err != nil {
		return dto.PaginatedResult[dto.CompetitionResponse]{}, err
	}

	var res []dto.CompetitionResponse
	for _, c := range competitions {
		res = append(res, dto.CompetitionResponse{
			ID:             c.ID,
			Name:           c.Name,
			Logo:           c.Logo,
			Status:         c.Status,
			Format:         c.Format,
			SeasonID:       c.SeasonID,
			CupRound:       c.CupRound,
			TieBreakerRule: c.TieBreakerRule,
		})
	}

	totalPages := 0
	if limit > 0 {
		totalPages = int((total + int64(limit) - 1) / int64(limit))
	}

	return dto.PaginatedResult[dto.CompetitionResponse]{
		Data:       res,
		Total:      int(total),
		Page:       page,
		Limit:      limit,
		TotalPages: totalPages,
	}, nil
}

func (s *MatchService) GetTeams(ctx context.Context, page, limit int, search string, status string) (dto.PaginatedResult[dto.TeamResponse], error) {
	teams, total, err := s.repo.GetTeams(ctx, page, limit, search, status)
	if err != nil {
		return dto.PaginatedResult[dto.TeamResponse]{}, err
	}

	var res []dto.TeamResponse
	for _, t := range teams {
		statusVal := t.Status
		if statusVal == "" {
			statusVal = "active"
		}
		res = append(res, dto.TeamResponse{
			ID:        t.ID,
			Name:      t.Name,
			ShortName: t.ShortName,
			Logo:      t.Logo,
			Status:    statusVal,
		})
	}

	totalPages := 0
	if limit > 0 {
		totalPages = int((total + int64(limit) - 1) / int64(limit))
	}

	return dto.PaginatedResult[dto.TeamResponse]{
		Data:       res,
		Total:      int(total),
		Page:       page,
		Limit:      limit,
		TotalPages: totalPages,
	}, nil
}

func (s *MatchService) GetAllTeams(ctx context.Context, status string, page, limit int) ([]dto.TeamResponse, int, error) {
	teams, total, err := s.repo.GetAllTeams(ctx, status, page, limit)
	if err != nil {
		return nil, 0, err
	}
	return teamResponses(teams), total, nil
}

func (s *MatchService) GetTeamByID(ctx context.Context, id string) (*dto.TeamResponse, error) {
	t, err := s.repo.GetTeamByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, nil
	}
	out := teamResponses([]domain.Team{*t})
	return &out[0], nil
}

// teamResponses is the shared team mapping — the all-teams and per-competition
// listings present identical fields.
func teamResponses(teams []domain.Team) []dto.TeamResponse {
	res := make([]dto.TeamResponse, 0, len(teams))
	for _, t := range teams {
		statusVal := t.Status
		if statusVal == "" {
			statusVal = "active"
		}
		res = append(res, dto.TeamResponse{
			ID:        t.ID,
			Name:      t.Name,
			ShortName: t.ShortName,
			Logo:      t.Logo,
			Status:    statusVal,
		})
	}
	return res
}

func getString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func (s *MatchService) GetMatches(ctx context.Context, competitionID string, teamID string, status string, page, limit int, search string, eventDayID string) (dto.PaginatedResult[dto.MatchResponse], error) {
	matches, total, err := s.repo.GetMatches(ctx, competitionID, teamID, status, page, limit, search, eventDayID)
	if err != nil {
		return dto.PaginatedResult[dto.MatchResponse]{}, err
	}

	var res []dto.MatchResponse
	for _, m := range matches {
		res = append(res, dto.MatchResponse{
			ID: m.ID,
			Competition: &dto.CompetitionResponse{
				ID:     m.Competition.ID,
				Name:   m.Competition.Name,
				Logo:   m.Competition.Logo,
				Format: m.Competition.Format,
			},
			HomeTeam: &dto.TeamResponse{
				ID:        m.HomeTeam.ID,
				Name:      m.HomeTeam.Name,
				ShortName: m.HomeTeam.ShortName,
				Logo:      m.HomeTeam.Logo,
			},
			AwayTeam: &dto.TeamResponse{
				ID:        m.AwayTeam.ID,
				Name:      m.AwayTeam.Name,
				ShortName: m.AwayTeam.ShortName,
				Logo:      m.AwayTeam.Logo,
			},
			Date:          m.Date.Format("2006-01-02"),
			StartTime:     m.StartTime.Format("15:04"),
			Venue:         m.Venue,
			Status:        string(m.Status),
			HomeScore:     m.HomeScore,
			AwayScore:     m.AwayScore,
			HighlightsURL: getString(m.HighlightsURL),
			TicketURL:     getString(m.TicketURL),
			Round:         m.Round,
			BracketPos:    m.BracketPos,
			FeedsMatchID:  m.FeedsMatchID,
			FeedsSlot:     m.FeedsSlot,
			SecondLegMatchID: m.SecondLegMatchID,
			PBPLocked:     m.PBPLocked,
			MVPPlayerID:   m.MVPPlayerID,
			MVPOverridden: m.MVPOverridden,
		})
	}

	totalPages := 0
	if limit > 0 {
		totalPages = int((total + int64(limit) - 1) / int64(limit))
	}

	return dto.PaginatedResult[dto.MatchResponse]{
		Data:       res,
		Total:      int(total),
		Page:       page,
		Limit:      limit,
		TotalPages: totalPages,
	}, nil
}

// bracketRoundLabels names the rounds of a generated bracket using the
// league's convention: Wildcard first, then Playoff 1..N, Bowl last.
func bracketRoundLabels(rounds int) []string {
	labels := make([]string, rounds)
	labels[rounds-1] = "Bowl"
	if rounds >= 2 {
		labels[0] = "Wildcard"
	}
	for i := 1; i < rounds-1; i++ {
		labels[i] = fmt.Sprintf("Playoff %d", i)
	}
	return labels
}

// GenerateBracket creates the full knockout skeleton for a competition in one
// shot: first-round matchups from the chosen teams, TBD matches for every
// later round down to the Bowl, and the feeds pointers that drive
// auto-advance. Byes place their team directly into the next round. Adjacent
// entries pair up (slots 1&2 meet next round, 3&4 meet, ...), which is what
// keeps the bracket ordered.
func (s *MatchService) GenerateBracket(ctx context.Context, competitionID string, req dto.GenerateBracketRequest) error {
	completed, format, err := s.competitionState(ctx, competitionID)
	if err != nil {
		return err
	}
	if completed {
		return fmt.Errorf("competition is completed and cannot be modified")
	}
	if format != string(domain.CompetitionFormatPlayoffs) {
		return fmt.Errorf("brackets can only be generated for playoffs competitions")
	}

	existing, err := s.repo.CountMatchesByCompetition(ctx, competitionID)
	if err != nil {
		return err
	}
	if existing > 0 {
		return fmt.Errorf("this competition already has matches — reset the bracket first")
	}

	e := len(req.Entries)
	if e < 2 || e&(e-1) != 0 {
		return fmt.Errorf("the bracket needs 2, 4, 8 or 16 first-round slots (got %d)", e)
	}
	seen := map[string]bool{}
	claim := func(teamID, where string) error {
		if teamID == "" {
			return fmt.Errorf("%s is missing a team", where)
		}
		if seen[teamID] {
			return fmt.Errorf("a team appears more than once in the bracket")
		}
		seen[teamID] = true
		return nil
	}
	for i, en := range req.Entries {
		where := fmt.Sprintf("slot %d", i+1)
		if en.Bye {
			if err := claim(en.TeamID, where); err != nil {
				return err
			}
		} else {
			if err := claim(en.HomeTeamID, where); err != nil {
				return err
			}
			if err := claim(en.AwayTeamID, where); err != nil {
				return err
			}
		}
	}

	baseDate, err := time.Parse("2006-01-02", req.Date)
	if err != nil {
		return fmt.Errorf("invalid date format, use YYYY-MM-DD")
	}
	startTime, _ := time.Parse("15:04", "00:00")
	if req.Time != "" {
		if startTime, err = time.Parse("15:04", req.Time); err != nil {
			return fmt.Errorf("invalid time format, use HH:MM")
		}
	}

	rounds := 1
	for n := e; n > 1; n /= 2 {
		rounds++
	}
	labels := bracketRoundLabels(rounds)
	posCounter := make([]int, rounds)

	mkMatch := func(level int, home, away string, parentID *string, slot string) (string, error) {
		posCounter[level]++
		pos := posCounter[level]
		status := domain.MatchStatusScheduled
		if level == 0 && (home == "" || away == "") && (home != "" || away != "") {
			status = domain.MatchStatusFinished
		}
		m := &domain.Match{
			CompetitionID: competitionID,
			HomeTeamID:    home,
			AwayTeamID:    away,
			Date:          baseDate.AddDate(0, 0, 7*level), // one week per round; admin adjusts later
			StartTime:     startTime,
			Venue:         req.Venue,
			Status:        status,
			Round:         labels[level],
			BracketPos:    &pos,
			FeedsMatchID:  parentID,
			FeedsSlot:     slot,
		}
		if err := s.repo.CreateMatch(ctx, m); err != nil {
			return "", err
		}
		return m.ID, nil
	}

	// Recursive top-down build over entry index ranges: a span of size s sits
	// at round log2(s); the root (full span) is the Bowl. Parents are created
	// before children so feeds_match_id always has a target.
	var create func(lo, hi int, parentID *string, slot string) error
	create = func(lo, hi int, parentID *string, slot string) error {
		span := hi - lo
		if span == 1 {
			en := req.Entries[lo]
			if en.Bye {
				teamID := en.TeamID
				_, err := mkMatch(0, teamID, "", parentID, slot)
				if err != nil {
					return err
				}
				return s.repo.SetMatchSlot(ctx, *parentID, slot, &teamID)
			}
			_, err := mkMatch(0, en.HomeTeamID, en.AwayTeamID, parentID, slot)
			return err
		}
		level := 0
		for sp := span; sp > 1; sp /= 2 {
			level++
		}
		id, err := mkMatch(level, "", "", parentID, slot)
		if err != nil {
			return err
		}
		if err := create(lo, lo+span/2, &id, "HOME"); err != nil {
			return err
		}
		return create(lo+span/2, hi, &id, "AWAY")
	}
	return create(0, e, nil, "")
}

// ResetBracket wipes all matches of a knockout competition so the bracket can
// be set up again. Destructive: any recorded stats for those matches go too.
func (s *MatchService) ResetBracket(ctx context.Context, competitionID string) error {
	completed, format, err := s.competitionState(ctx, competitionID)
	if err != nil {
		return err
	}
	if completed {
		return fmt.Errorf("competition is completed and cannot be modified")
	}
	if format != string(domain.CompetitionFormatPlayoffs) {
		return fmt.Errorf("only playoffs competitions have a bracket to reset")
	}
	return s.repo.DeleteMatchesByCompetition(ctx, competitionID)
}

// validateKnockoutMatch applies the rules specific to bracket matches, while
// every other format (Season, Preseason, Cup) keeps the original
// both-teams-required requirements and carries no bracket linkage.
func (s *MatchService) validateKnockoutMatch(ctx context.Context, match *domain.Match, hasBracket bool) error {
	if !hasBracket {
		// A later Swiss round's slots wait for the previous round to fill
		// them, so they may be saved (rescheduled, say) without teams until
		// they are played.
		tbdSwissSlot := isCupSwissRound(match.Round) && match.HomeTeamID == "" && match.AwayTeamID == "" &&
			match.Status != domain.MatchStatusFinished && match.Status != domain.MatchStatusLive
		if (match.HomeTeamID == "" || match.AwayTeamID == "") && !tbdSwissSlot {
			return fmt.Errorf("home and away teams are required for non-bracket matches")
		}
		// Non-bracket matches don't carry bracket linkage. A cup's Swiss
		// rounds aren't in a bracket either, but the cup flow finds each
		// round's matches by that tag, so it is kept: clearing it on an admin
		// edit dropped the match out of its round.
		match.FeedsMatchID = nil
		match.FeedsSlot = ""
		if !isCupSwissRound(match.Round) {
			match.Round = ""
		}
		match.BracketPos = nil
		return nil
	}
	return s.validateBracketLink(ctx, match)
}

// OtherTournamentMatches is the "are you aware?" check behind adding or moving a
// match: it returns what other tournaments have on the same date. A date that has
// already passed is never flagged, because entering past results is routine and
// nothing is "about to be played" that day.
func (s *MatchService) OtherTournamentMatches(ctx context.Context, date time.Time, competitionID, excludeMatchID string) ([]dto.SharedDayMatch, error) {
	if date.IsZero() || competitionID == "" {
		return []dto.SharedDayMatch{}, nil
	}
	// Matches are played in Lagos, and the date is a plain calendar day.
	loc, err := time.LoadLocation("Africa/Lagos")
	if err != nil {
		loc = time.FixedZone("WAT", 3600)
	}
	now := time.Now().In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	day := time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC)
	if day.Before(today) {
		return []dto.SharedDayMatch{}, nil
	}
	return s.repo.FindMatchesInOtherCompetitions(ctx, day.Format("2006-01-02"), competitionID, excludeMatchID)
}

func (s *MatchService) CreateMatch(ctx context.Context, match *domain.Match) error {
	completed, format, err := s.competitionState(ctx, match.CompetitionID)
	if err != nil {
		return err
	}
	if completed {
		return fmt.Errorf("competition is completed and cannot be modified")
	}
	hasBracket := format == string(domain.CompetitionFormatPlayoffs) || (format == string(domain.CompetitionFormatCup) && (match.FeedsMatchID != nil || match.BracketPos != nil || match.Round == domain.CupRoundQF || match.Round == domain.CupRoundSF || match.Round == domain.CupRoundFinal))
	hasStandings := format == string(domain.CompetitionFormatSeason) || format == string(domain.CompetitionFormatCup)

	isBye := hasBracket && ((match.HomeTeamID != "" && match.AwayTeamID == "") || (match.HomeTeamID == "" && match.AwayTeamID != ""))
	if match.Status == domain.MatchStatusFinished && !isBye && (match.HomeScore == nil || match.AwayScore == nil) {
		return fmt.Errorf("home and away scores are required for finished matches")
	}
	if err := s.validateKnockoutMatch(ctx, match, hasBracket); err != nil {
		return err
	}

	if err := s.repo.CreateMatch(ctx, match); err != nil {
		return err
	}
	s.triggerFantasyResync(match.CompetitionID)
	if hasBracket {
		if err := s.advanceWinner(ctx, match.ID); err != nil {
			return err
		}
	}
	if !hasStandings {
		// Preseason: plain matches, no standings to update.
		return nil
	}
	if match.Status == domain.MatchStatusFinished {
		s.triggerContractCheck(match.HomeTeamID, match.AwayTeamID)
	}
	if match.Status == domain.MatchStatusFinished || match.Status == domain.MatchStatusLive {
		return s.repo.RecalculateStandings(ctx, match.CompetitionID)
	}
	return nil
}

func (s *MatchService) UpdateMatch(ctx context.Context, match *domain.Match) error {
	existing, err := s.repo.GetMatchByID(ctx, match.ID)
	if err != nil {
		return err
	}
	if existing == nil {
		return fmt.Errorf("match not found")
	}

	if match.CompetitionID == "" {
		match.CompetitionID = existing.CompetitionID
	}
	if match.HomeTeamID == "" {
		match.HomeTeamID = existing.HomeTeamID
	}
	if match.AwayTeamID == "" {
		match.AwayTeamID = existing.AwayTeamID
	}
	if match.Date.IsZero() {
		match.Date = existing.Date
	}
	if match.StartTime.IsZero() {
		match.StartTime = existing.StartTime
	}
	if match.Venue == "" {
		match.Venue = existing.Venue
	}
	if match.Status == "" {
		match.Status = existing.Status
	}
	if match.HomeScore == nil {
		match.HomeScore = existing.HomeScore
	}
	if match.AwayScore == nil {
		match.AwayScore = existing.AwayScore
	}
	if match.HighlightsURL == nil {
		match.HighlightsURL = existing.HighlightsURL
	}
	if match.TicketURL == nil {
		match.TicketURL = existing.TicketURL
	}
	if match.Round == "" {
		match.Round = existing.Round
	}
	if match.BracketPos == nil {
		match.BracketPos = existing.BracketPos
	}
	if match.FeedsMatchID == nil {
		match.FeedsMatchID = existing.FeedsMatchID
	}
	if match.FeedsSlot == "" {
		match.FeedsSlot = existing.FeedsSlot
	}
	if match.SecondLegMatchID == nil {
		match.SecondLegMatchID = existing.SecondLegMatchID
	}
	// Omitted keeps the MVP; an explicit "" clears it. Without this, any
	// partial update dropped the MVP and, with it, the player's MVP award.
	if match.MVPPlayerID == nil {
		match.MVPPlayerID = existing.MVPPlayerID
		match.MVPOverridden = existing.MVPOverridden
	}

	completed, format, err := s.competitionState(ctx, match.CompetitionID)
	if err != nil {
		return err
	}
	if completed {
		return fmt.Errorf("competition is completed and cannot be modified")
	}
	hasBracket := format == string(domain.CompetitionFormatPlayoffs) || (format == string(domain.CompetitionFormatCup) && (match.FeedsMatchID != nil || match.BracketPos != nil || match.Round == domain.CupRoundQF || match.Round == domain.CupRoundSF || match.Round == domain.CupRoundFinal))
	hasStandings := format == string(domain.CompetitionFormatSeason) || format == string(domain.CompetitionFormatCup)

	isBye := hasBracket && ((match.HomeTeamID != "" && match.AwayTeamID == "") || (match.HomeTeamID == "" && match.AwayTeamID != ""))
	if match.Status == domain.MatchStatusFinished && !isBye && (match.HomeScore == nil || match.AwayScore == nil) {
		return fmt.Errorf("home and away scores are required for finished matches")
	}
	if err := s.validateKnockoutMatch(ctx, match, hasBracket); err != nil {
		return err
	}

	if err := s.repo.UpdateMatch(ctx, match); err != nil {
		return err
	}
	s.queuePredictionRegrade(match.ID)
	// Covers a moved date, a changed kickoff and a postponement alike — all
	// three change what the fantasy season's match days should be.
	s.triggerFantasyResync(match.CompetitionID)
	if match.Status == domain.MatchStatusFinished {
		s.triggerContractCheck(match.HomeTeamID, match.AwayTeamID)
		if s.fantasyService != nil {
			_ = SubmitJob(func() {
				_ = s.fantasyService.AutoScoreAndFinalizeMatchDays(context.Background())
			})
		}
	}
	if hasBracket {
		if err := s.advanceWinner(ctx, match.ID); err != nil {
			return err
		}
	}
	if !hasStandings {
		// Preseason: plain matches, no standings to recalculate.
		return nil
	}
	return s.repo.RecalculateStandings(ctx, match.CompetitionID)
}

func (s *MatchService) DeleteMatch(ctx context.Context, id string) error {
	existing, err := s.repo.GetMatchByID(ctx, id)
	if err != nil || existing == nil {
		return s.repo.DeleteMatch(ctx, id)
	}
	competitionID := existing.CompetitionID

	completed, format, err := s.competitionState(ctx, competitionID)
	if err != nil {
		return err
	}
	if completed {
		return fmt.Errorf("competition is completed and cannot be modified")
	}

	if err := s.repo.DeleteMatch(ctx, id); err != nil {
		return err
	}
	s.triggerFantasyResync(competitionID)
	if format != string(domain.CompetitionFormatSeason) && format != string(domain.CompetitionFormatCup) {
		return nil
	}
	return s.repo.RecalculateStandings(ctx, competitionID)
}

func (s *MatchService) RecalculateStandings(ctx context.Context, competitionID string) error {
	completed, format, err := s.competitionState(ctx, competitionID)
	if err != nil {
		return err
	}
	if completed {
		return fmt.Errorf("competition is completed and cannot be modified")
	}
	if format != string(domain.CompetitionFormatSeason) && format != string(domain.CompetitionFormatCup) {
		return fmt.Errorf("only season and cup competitions have standings")
	}
	return s.repo.RecalculateStandings(ctx, competitionID)
}

func (s *MatchService) GetStandings(ctx context.Context, competitionID string, page, limit int) ([]dto.StandingResponse, int, error) {
	// Standings are computed live: FINISHED and in-progress LIVE matches both
	// count, so every read recalculates rather than relying solely on the
	// write-time triggers in CreateMatch/UpdateMatch to keep the table fresh.
	if err := s.repo.RecalculateStandings(ctx, competitionID); err != nil {
		return nil, 0, err
	}
	standings, err := s.repo.GetStandings(ctx, competitionID)
	if err != nil {
		return nil, 0, err
	}

	res := make([]dto.StandingResponse, 0, len(standings))
	for _, st := range standings {
		res = append(res, dto.StandingResponse{
			ID: st.ID,
			Team: &dto.TeamResponse{
				ID:        st.Team.ID,
				Name:      st.Team.Name,
				ShortName: st.Team.ShortName,
				Logo:      st.Team.Logo,
			},
			Position:     st.Position,
			Played:       st.Played,
			Won:          st.Won,
			Drawn:        st.Drawn,
			Lost:         st.Lost,
			GoalsFor:     st.GoalsFor,
			GoalsAgainst: st.GoalsAgainst,
			GoalDiff:     st.GoalDiff,
			PCT:          st.PCT,
			L5:           st.L5,
		})
	}

	// A league position only means anything relative to the whole table, so the
	// table is ranked in full and then sliced. Paginating in SQL would restart
	// the numbering on every page.
	total := len(res)
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 50
	}
	start := (page - 1) * limit
	if start >= total {
		return []dto.StandingResponse{}, total, nil
	}
	end := start + limit
	if end > total {
		end = total
	}
	return res[start:end], total, nil
}

func (s *MatchService) CreateStanding(ctx context.Context, standing *domain.Standing) error {
	completed, err := s.isCompleted(ctx, standing.CompetitionID)
	if err != nil {
		return err
	}
	if completed {
		return fmt.Errorf("competition is completed and cannot be modified")
	}
	return s.repo.CreateStanding(ctx, standing)
}

func (s *MatchService) UpdateStanding(ctx context.Context, standing *domain.Standing) error {
	completed, err := s.isCompleted(ctx, standing.CompetitionID)
	if err != nil {
		return err
	}
	if completed {
		return fmt.Errorf("competition is completed and cannot be modified")
	}
	return s.repo.UpdateStanding(ctx, standing)
}

func (s *MatchService) DeleteStanding(ctx context.Context, id string) error {
	existing, err := s.repo.GetStandingByID(ctx, id)
	if err != nil || existing == nil {
		return s.repo.DeleteStanding(ctx, id)
	}
	competitionID := existing.CompetitionID

	completed, err := s.isCompleted(ctx, competitionID)
	if err != nil {
		return err
	}
	if completed {
		return fmt.Errorf("competition is completed and cannot be modified")
	}
	return s.repo.DeleteStanding(ctx, id)
}

func (s *MatchService) GetTeamsByCompetition(ctx context.Context, competitionID string, status string, page, limit int) ([]dto.TeamResponse, int, error) {
	teams, total, err := s.repo.GetTeamsByCompetition(ctx, competitionID, status, page, limit)
	if err != nil {
		return nil, 0, err
	}
	return teamResponses(teams), total, nil
}

func (s *MatchService) AddTeamToCompetition(ctx context.Context, competitionID, teamID string) error {
	return s.repo.AddTeamToCompetition(ctx, competitionID, teamID)
}

func (s *MatchService) RemoveTeamFromCompetition(ctx context.Context, competitionID, teamID string) error {
	return s.repo.RemoveTeamFromCompetition(ctx, competitionID, teamID)
}

func (s *MatchService) CreateTeam(ctx context.Context, team *domain.Team) error {
	return s.repo.CreateTeam(ctx, team)
}

func (s *MatchService) UpdateTeam(ctx context.Context, team *domain.Team) error {
	if s.storage != nil {
		existing, err := s.repo.GetTeamByID(ctx, team.ID)
		if err == nil && existing != nil && existing.Logo != "" && existing.Logo != team.Logo {
			oldImage := existing.Logo
			log := logger.GetSingletonLogger()
			log.Info("Scheduling background delete of old team logo", map[string]any{"old_url": oldImage})
			if jobErr := SubmitJob(func() {
				if delErr := s.storage.DeleteObject(context.Background(), oldImage); delErr != nil {
					logger.GetSingletonLogger().Error("Failed to delete old team logo", map[string]any{"url": oldImage, "error": delErr.Error()})
				} else {
					logger.GetSingletonLogger().Info("Deleted old team logo from R2", map[string]any{"url": oldImage})
				}
			}); jobErr != nil {
				log.Error(fmt.Sprintf("Failed to submit delete job for team logo: %v", jobErr), nil)
			}
		}
	}
	return s.repo.UpdateTeam(ctx, team)
}

func (s *MatchService) DeleteTeam(ctx context.Context, id string) error {
	if s.storage != nil {
		existing, err := s.repo.GetTeamByID(ctx, id)
		if err == nil && existing != nil && existing.Logo != "" {
			oldImage := existing.Logo
			log := logger.GetSingletonLogger()
			log.Info("Scheduling background delete of team logo on record delete", map[string]any{"url": oldImage})
			if jobErr := SubmitJob(func() {
				if delErr := s.storage.DeleteObject(context.Background(), oldImage); delErr != nil {
					logger.GetSingletonLogger().Error("Failed to delete team logo on delete", map[string]any{"url": oldImage, "error": delErr.Error()})
				} else {
					logger.GetSingletonLogger().Info("Deleted team logo from R2", map[string]any{"url": oldImage})
				}
			}); jobErr != nil {
				log.Error(fmt.Sprintf("Failed to submit delete job for team logo: %v", jobErr), nil)
			}
		}
	}
	return s.repo.DeleteTeam(ctx, id)
}

func (s *MatchService) CreateCompetition(ctx context.Context, comp *domain.Competition) error {
	return s.repo.CreateCompetition(ctx, comp)
}

func (s *MatchService) UpdateCompetition(ctx context.Context, comp *domain.Competition) error {
	if s.storage != nil {
		existing, err := s.repo.GetCompetitionByID(ctx, comp.ID)
		if err == nil && existing != nil && existing.Logo != "" && existing.Logo != comp.Logo {
			oldImage := existing.Logo
			log := logger.GetSingletonLogger()
			log.Info("Scheduling background delete of old competition logo", map[string]any{"old_url": oldImage})
			if jobErr := SubmitJob(func() {
				if delErr := s.storage.DeleteObject(context.Background(), oldImage); delErr != nil {
					logger.GetSingletonLogger().Error("Failed to delete old competition logo", map[string]any{"url": oldImage, "error": delErr.Error()})
				} else {
					logger.GetSingletonLogger().Info("Deleted old competition logo from R2", map[string]any{"url": oldImage})
				}
			}); jobErr != nil {
				log.Error(fmt.Sprintf("Failed to submit delete job for competition logo: %v", jobErr), nil)
			}
		}
	}
	return s.repo.UpdateCompetition(ctx, comp)
}

func (s *MatchService) DeleteCompetition(ctx context.Context, id string) error {
	if s.storage != nil {
		existing, err := s.repo.GetCompetitionByID(ctx, id)
		if err == nil && existing != nil && existing.Logo != "" {
			oldImage := existing.Logo
			log := logger.GetSingletonLogger()
			log.Info("Scheduling background delete of competition logo on record delete", map[string]any{"url": oldImage})
			if jobErr := SubmitJob(func() {
				if delErr := s.storage.DeleteObject(context.Background(), oldImage); delErr != nil {
					logger.GetSingletonLogger().Error("Failed to delete competition logo on delete", map[string]any{"url": oldImage, "error": delErr.Error()})
				} else {
					logger.GetSingletonLogger().Info("Deleted competition logo from R2", map[string]any{"url": oldImage})
				}
			}); jobErr != nil {
				log.Error(fmt.Sprintf("Failed to submit delete job for competition logo: %v", jobErr), nil)
			}
		}
	}
	return s.repo.DeleteCompetition(ctx, id)
}

func (s *MatchService) SaveTeamSheet(ctx context.Context, matchID string, req dto.SaveTeamSheetRequest) error {
	if err := s.repo.SaveTeamSheet(ctx, matchID, req); err != nil {
		return err
	}
	s.queuePredictionRegrade(matchID)
	// The sheet is saved whatever happens to the tickets: a failure here leaves
	// players without a code, which the sheet shows and issuing again fixes.
	if s.playerTickets != nil {
		if _, err := s.playerTickets.SyncSheet(ctx, matchID, req.TeamID); err != nil {
			fmt.Printf("⚠️ WARNING: player tickets for match %s team %s: %s\n", matchID, req.TeamID, err.Error())
		}
	}
	return nil
}

func (s *MatchService) GetTeamSheet(ctx context.Context, matchID string) (*domain.MatchTeamSheet, error) {
	return s.repo.GetTeamSheet(ctx, matchID)
}

func (s *MatchService) GetMatchDetail(ctx context.Context, matchID string) (*domain.MatchDetail, error) {
	return s.repo.GetMatchDetail(ctx, matchID)
}

func (s *MatchService) GetMatchDaysByCompetition(ctx context.Context, competitionID string, page, limit int) ([]string, int, error) {
	return s.repo.GetMatchDaysByCompetition(ctx, competitionID, page, limit)
}

func (s *MatchService) GetEligiblePlayersForMatchDay(ctx context.Context, competitionID string, date string, page, limit int) ([]domain.Player, int, error) {
	return s.repo.GetEligiblePlayersForMatchDay(ctx, competitionID, date, page, limit)
}

func (s *MatchService) GetMatchByID(ctx context.Context, id string) (*domain.Match, error) {
	return s.repo.GetMatchByID(ctx, id)
}

func (s *MatchService) FemalePlayerIDs(ctx context.Context, playerIDs []string) (map[string]bool, error) {
	return s.repo.FemalePlayerIDs(ctx, playerIDs)
}

func (s *MatchService) OverrideMatchMVP(ctx context.Context, matchID string, playerID *string, override bool) error {
	return s.repo.OverrideMatchMVP(ctx, matchID, playerID, override)
}

// SetMatchScore directly updates a match's score columns — used by the
// broadcast studio's on-air scoreboard, which writes on every producer tap
// and should not pay for UpdateMatch's competition/standings validation.
func (s *MatchService) SetMatchScore(ctx context.Context, matchID string, home, away int) error {
	if err := s.repo.SetMatchScore(ctx, matchID, home, away); err != nil {
		return err
	}
	s.queuePredictionRegrade(matchID)
	return nil
}

// --- Cup tournament ---
//
// A cup is 10 teams: three Swiss rounds that everyone plays, then an 8-team
// knockout (quarterfinals, semifinals, Final). Every round's match slots are
// created, dated, when the cup is set up, so the whole calendar is known from
// the start; only Round 1 has teams then. When a Swiss round is finished its
// results fill the next round's slots, by an admin's click or automatically a
// week after that round's match day. After Round 3 the top 8 fill the
// quarterfinals; from there winners move up through feeds_match_id like the
// Bowl bracket. cup_round records the latest round whose slots are filled.

// cupMatchLimit is well above the 22 matches a 10-team cup has.
const cupMatchLimit = 100

// cupNextFill is the round each Swiss round's results fill. Knockout rounds
// need no fill: winners move up on their own.
var cupNextFill = map[string]string{
	domain.CupRound1: domain.CupRound2,
	domain.CupRound2: domain.CupRound3,
	domain.CupRound3: domain.CupRoundQF,
}

// cupAutoFillDays is how many days after a finished round's match day the
// next round fills itself if no admin has filled it.
const cupAutoFillDays = 7

// cupDefaultGapMinutes is the time between kickoffs on a cup day when the
// admin gives none (cup days have run 13:20, 14:40, 16:00, 17:20, 18:40).
const cupDefaultGapMinutes = 80

// cupQFPairForPos maps a quarterfinal slot's bracket_pos to its pairing from
// GenerateQuarterfinalPairings (1v5, 2v6, 3v7, 4v8). Slots run top to bottom
// as the bracket is drawn: 1v5 and 4v8 feed SF1, 2v6 and 3v7 feed SF2.
var cupQFPairForPos = map[int]int{1: 0, 2: 3, 3: 1, 4: 2}

var cupRoundLabels = map[string]string{
	domain.CupRound1:     "Round 1",
	domain.CupRound2:     "Round 2",
	domain.CupRound3:     "Round 3",
	domain.CupRoundQF:    "the quarterfinals",
	domain.CupRoundSF:    "the semifinals",
	domain.CupRoundFinal: "the Final",
}

func cupRoundLabel(round string) string {
	if l, ok := cupRoundLabels[round]; ok {
		return l
	}
	return round
}

func isCupSwissRound(round string) bool {
	return round == domain.CupRound1 || round == domain.CupRound2 || round == domain.CupRound3
}

func (s *MatchService) cupMatches(ctx context.Context, competitionID string) ([]domain.Match, error) {
	matches, _, err := s.repo.GetMatches(ctx, competitionID, "", "", 1, cupMatchLimit, "", "")
	return matches, err
}

func cupMatchesByRound(matches []domain.Match) map[string][]domain.Match {
	byRound := make(map[string][]domain.Match)
	for _, m := range matches {
		byRound[m.Round] = append(byRound[m.Round], m)
	}
	return byRound
}

// cupMissingRounds lists, in playing order, the rounds with no slots yet.
func cupMissingRounds(byRound map[string][]domain.Match) []string {
	missing := make([]string, 0, len(domain.CupRounds))
	for _, r := range domain.CupRounds {
		if len(byRound[r]) == 0 {
			missing = append(missing, r)
		}
	}
	return missing
}

func cupRoundProgress(matches []domain.Match) (finished, total int) {
	for _, m := range matches {
		if m.Status == domain.MatchStatusFinished {
			finished++
		}
	}
	return finished, len(matches)
}

// cupAutoFillDue says when `next` fills itself from `current`'s results: a
// week after current's (last) match day, once all of current is finished and
// next's slots exist with no teams in them yet.
func cupAutoFillDue(current, next []domain.Match) (time.Time, bool) {
	finished, total := cupRoundProgress(current)
	if total == 0 || finished < total || len(next) == 0 {
		return time.Time{}, false
	}
	for _, m := range next {
		if m.HomeTeamID != "" || m.AwayTeamID != "" {
			return time.Time{}, false
		}
	}
	var last time.Time
	for _, m := range current {
		if d := dateOnly(m.Date); d.After(last) {
			last = d
		}
	}
	return last.AddDate(0, 0, cupAutoFillDays), true
}

// pastMatchups lists who has already played whom in the Swiss rounds, both ways.
func pastMatchups(matches []domain.Match) map[string]map[string]bool {
	past := make(map[string]map[string]bool)
	mark := func(a, b string) {
		if past[a] == nil {
			past[a] = make(map[string]bool)
		}
		past[a][b] = true
	}
	for _, m := range matches {
		if isCupSwissRound(m.Round) && m.HomeTeamID != "" && m.AwayTeamID != "" {
			mark(m.HomeTeamID, m.AwayTeamID)
			mark(m.AwayTeamID, m.HomeTeamID)
		}
	}
	return past
}

// cupDay is one round's match day and its first kickoff.
type cupDay struct {
	day   time.Time
	first time.Time
}

// parseCupSchedule reads the dates given for the rounds in `need`, and checks
// every round's day, given or already scheduled, runs in playing order.
func parseCupSchedule(req dto.SetupCupRequest, need []string, byRound map[string][]domain.Match) (map[string]cupDay, time.Duration, error) {
	gap := req.GapMinutes
	if gap == 0 {
		gap = cupDefaultGapMinutes
	}
	if gap < 10 || gap > 360 {
		return nil, 0, fmt.Errorf("time between kickoffs must be 10 to 360 minutes")
	}

	given := make(map[string]dto.CupRoundDate, len(req.Rounds))
	for _, r := range req.Rounds {
		if _, ok := domain.CupRoundSlots[r.Round]; !ok {
			return nil, 0, fmt.Errorf("unknown cup round %q", r.Round)
		}
		given[r.Round] = r
	}

	days := make(map[string]cupDay, len(need))
	for _, round := range need {
		g, ok := given[round]
		if !ok || g.Date == "" {
			return nil, 0, fmt.Errorf("%s needs a date", cupRoundLabel(round))
		}
		day, err := time.Parse("2006-01-02", g.Date)
		if err != nil {
			return nil, 0, fmt.Errorf("%s: date must be YYYY-MM-DD", cupRoundLabel(round))
		}
		kickoff := g.FirstKickoff
		if kickoff == "" {
			kickoff = "12:00"
		}
		first, err := time.Parse("15:04", kickoff)
		if err != nil {
			return nil, 0, fmt.Errorf("%s: first kickoff must be HH:MM", cupRoundLabel(round))
		}
		days[round] = cupDay{day: day, first: first}
	}

	var prev time.Time
	prevRound := ""
	for _, round := range domain.CupRounds {
		var d time.Time
		if cd, ok := days[round]; ok {
			d = cd.day
		} else {
			for _, m := range byRound[round] {
				if md := dateOnly(m.Date); md.After(d) {
					d = md
				}
			}
		}
		if d.IsZero() {
			continue
		}
		if !prev.IsZero() && d.Before(prev) {
			return nil, 0, fmt.Errorf("%s (%s) can't be before %s (%s)",
				cupRoundLabel(round), d.Format("2 Jan"), cupRoundLabel(prevRound), prev.Format("2 Jan"))
		}
		prev, prevRound = d, round
	}
	return days, time.Duration(gap) * time.Minute, nil
}

// cupSlot is a round's i-th match of the day, kicking off i gaps after the first.
func cupSlot(competitionID, round string, at cupDay, i int, gap time.Duration, venue string) *domain.Match {
	return &domain.Match{
		CompetitionID: competitionID,
		Round:         round,
		Date:          at.day,
		StartTime:     at.first.Add(time.Duration(i) * gap),
		Venue:         venue,
		Status:        domain.MatchStatusScheduled,
	}
}

// cupSwissSlots builds a Swiss round's 5 slots. With pairs (Round 1's draw)
// they get teams; otherwise they wait for the previous round to fill them.
func cupSwissSlots(competitionID, round string, at cupDay, gap time.Duration, venue string, pairs []MatchupPair) []*domain.Match {
	n := domain.CupRoundSlots[round]
	slots := make([]*domain.Match, 0, n)
	for i := 0; i < n; i++ {
		m := cupSlot(competitionID, round, at, i, gap, venue)
		if i < len(pairs) {
			m.HomeTeamID, m.AwayTeamID = pairs[i].HomeTeamID, pairs[i].AwayTeamID
		}
		slots = append(slots, m)
	}
	return slots
}

// cupKnockoutSlots builds the knockout tree with no teams yet: four
// quarterfinals, two semifinals and the Final, each on its round's day.
// bracket_pos runs top to bottom as the bracket is drawn, like
// GenerateBracket; QF 1 and 2 feed SF1, QF 3 and 4 feed SF2, and the
// semifinals feed the Final. The Final and semifinals come first in the slice
// so their IDs exist before the matches that feed them are saved.
func cupKnockoutSlots(competitionID string, days map[string]cupDay, gap time.Duration, venue string) []*domain.Match {
	slot := func(round string, pos int) *domain.Match {
		m := cupSlot(competitionID, round, days[round], pos-1, gap, venue)
		p := pos
		m.BracketPos = &p
		return m
	}
	final := slot(domain.CupRoundFinal, 1)
	sf1 := slot(domain.CupRoundSF, 1)
	sf1.FeedsMatchID, sf1.FeedsSlot = &final.ID, "HOME"
	sf2 := slot(domain.CupRoundSF, 2)
	sf2.FeedsMatchID, sf2.FeedsSlot = &final.ID, "AWAY"

	feeds := []struct {
		sf   *domain.Match
		side string
	}{{sf1, "HOME"}, {sf1, "AWAY"}, {sf2, "HOME"}, {sf2, "AWAY"}}

	matches := []*domain.Match{final, sf1, sf2}
	for i, f := range feeds {
		qf := slot(domain.CupRoundQF, i+1)
		qf.FeedsMatchID, qf.FeedsSlot = &f.sf.ID, f.side
		matches = append(matches, qf)
	}
	return matches
}

// cupStandings recalculates and returns the Swiss table, ranked 1st to 10th.
func (s *MatchService) cupStandings(ctx context.Context, competitionID string) ([]domain.Standing, error) {
	if err := s.repo.RecalculateStandings(ctx, competitionID); err != nil {
		return nil, err
	}
	standings, err := s.repo.GetStandings(ctx, competitionID)
	if err != nil {
		return nil, err
	}
	if len(standings) < 10 {
		return nil, fmt.Errorf("cup standings have %d teams, need 10", len(standings))
	}
	return standings, nil
}

// cupTeamIDs returns the cup's enrolled active teams, which must be exactly 10.
func (s *MatchService) cupTeamIDs(ctx context.Context, competitionID string) ([]string, error) {
	teams, total, err := s.repo.GetTeamsByCompetition(ctx, competitionID, "active", 1, 100)
	if err != nil {
		return nil, err
	}
	if total != 10 || len(teams) != 10 {
		return nil, fmt.Errorf("cup tournament requires exactly 10 teams (found %d)", total)
	}
	teamIDs := make([]string, len(teams))
	for i, t := range teams {
		teamIDs[i] = t.ID
	}
	return teamIDs, nil
}

// existingRound1 checks whether matches entered by hand form a complete Round 1
// the cup can adopt: exactly 5 matches, none placed in a bracket, between them
// using each of the 10 enrolled teams exactly once. It returns their IDs, or
// why they don't qualify.
func existingRound1(matches []domain.Match, teamIDs []string) ([]string, error) {
	if len(matches) != 5 {
		return nil, fmt.Errorf("a Round 1 is exactly 5 matches, found %d", len(matches))
	}
	enrolled := make(map[string]bool, len(teamIDs))
	for _, id := range teamIDs {
		enrolled[id] = true
	}
	used := make(map[string]bool, len(teamIDs))
	ids := make([]string, 0, len(matches))
	for _, m := range matches {
		if m.BracketPos != nil || m.FeedsMatchID != nil {
			return nil, fmt.Errorf("a match is already placed in a knockout bracket")
		}
		for _, team := range []string{m.HomeTeamID, m.AwayTeamID} {
			switch {
			case team == "":
				return nil, fmt.Errorf("a match is missing a team")
			case !enrolled[team]:
				return nil, fmt.Errorf("a match includes a team that isn't enrolled in this cup")
			case used[team]:
				return nil, fmt.Errorf("a team plays more than once")
			}
			used[team] = true
		}
		ids = append(ids, m.ID)
	}
	return ids, nil
}

func (s *MatchService) cupForChange(ctx context.Context, competitionID string) (*domain.Competition, error) {
	comp, err := s.repo.GetCompetitionByID(ctx, competitionID)
	if err != nil || comp == nil {
		return nil, fmt.Errorf("competition not found")
	}
	if comp.Status == "completed" {
		return nil, fmt.Errorf("competition is completed and cannot be modified")
	}
	if comp.Format != string(domain.CompetitionFormatCup) {
		return nil, fmt.Errorf("only cup competitions have a cup schedule")
	}
	return comp, nil
}

// SetupCup dates every round that has no match slots yet and creates those
// slots. An unstarted cup is started too: Round 1 is drawn at random, or a
// Round 1 entered by hand is adopted. A cup that started before slots were
// created up front gets only its missing rounds, so its played and scheduled
// matches are kept as they are.
func (s *MatchService) SetupCup(ctx context.Context, competitionID string, req dto.SetupCupRequest) error {
	comp, err := s.cupForChange(ctx, competitionID)
	if err != nil {
		return err
	}
	teamIDs, err := s.cupTeamIDs(ctx, competitionID)
	if err != nil {
		return err
	}
	all, err := s.cupMatches(ctx, competitionID)
	if err != nil {
		return err
	}

	started := comp.CupRound != nil && *comp.CupRound != ""
	byRound := cupMatchesByRound(all)
	var adopt []string
	if !started && len(all) > 0 {
		ids, err := existingRound1(all, teamIDs)
		if err != nil {
			return fmt.Errorf("can't start the cup from the %d matches already entered: %w", len(all), err)
		}
		adopt = ids
		byRound = map[string][]domain.Match{domain.CupRound1: all}
	}

	missing := cupMissingRounds(byRound)
	if len(missing) == 0 {
		return fmt.Errorf("every round already has its fixtures")
	}
	koMissing := 0
	for _, r := range missing {
		if !isCupSwissRound(r) {
			koMissing++
		}
	}
	if koMissing != 0 && koMissing != 3 {
		return fmt.Errorf("the knockout is only partly set up; fix it from the matches list")
	}

	days, gap, err := parseCupSchedule(req, missing, byRound)
	if err != nil {
		return err
	}

	var slots []*domain.Match
	for _, round := range missing {
		if !isCupSwissRound(round) {
			continue
		}
		var pairs []MatchupPair
		if round == domain.CupRound1 {
			if pairs, err = GenerateRound1Pairings(teamIDs); err != nil {
				return err
			}
		}
		slots = append(slots, cupSwissSlots(competitionID, round, days[round], gap, req.Venue, pairs)...)
	}
	if koMissing == 3 {
		slots = append(slots, cupKnockoutSlots(competitionID, days, gap, req.Venue)...)
	}

	if err := s.repo.SetupCupSchedule(ctx, competitionID, !started, adopt, slots); err != nil {
		return err
	}
	if !started {
		if err := s.repo.RecalculateStandings(ctx, competitionID); err != nil {
			return err
		}
	}
	s.triggerFantasyResync(competitionID)
	return nil
}

// FillCupRound fills the next round's slots from the finished current round:
// Rounds 2 and 3 by record (GenerateSwissRoundPairings), the quarterfinals
// with the top 8 (GenerateQuarterfinalPairings). Ranks 9 and 10 go out.
func (s *MatchService) FillCupRound(ctx context.Context, competitionID string) error {
	comp, err := s.cupForChange(ctx, competitionID)
	if err != nil {
		return err
	}
	if comp.CupRound == nil || *comp.CupRound == "" {
		return fmt.Errorf("the cup hasn't been set up yet")
	}
	return s.fillNextCupRound(ctx, comp)
}

func (s *MatchService) fillNextCupRound(ctx context.Context, comp *domain.Competition) error {
	current := *comp.CupRound
	next, ok := cupNextFill[current]
	if !ok {
		return fmt.Errorf("nothing to fill: from the quarterfinals on, winners move up on their own")
	}
	all, err := s.cupMatches(ctx, comp.ID)
	if err != nil {
		return err
	}
	byRound := cupMatchesByRound(all)

	finished, total := cupRoundProgress(byRound[current])
	if total == 0 {
		return fmt.Errorf("%s has no matches", cupRoundLabel(current))
	}
	if finished < total {
		return fmt.Errorf("%s isn't finished yet (%d/%d played)", cupRoundLabel(current), finished, total)
	}
	slots := byRound[next]
	if len(slots) == 0 {
		return fmt.Errorf("%s has no fixtures yet: set its date first", cupRoundLabel(next))
	}
	if len(slots) != domain.CupRoundSlots[next] {
		return fmt.Errorf("%s has %d fixtures, expected %d; fix it from the matches list", cupRoundLabel(next), len(slots), domain.CupRoundSlots[next])
	}
	for _, m := range slots {
		if m.HomeTeamID != "" || m.AwayTeamID != "" {
			return fmt.Errorf("%s already has teams entered by hand; clear them to fill it automatically", cupRoundLabel(next))
		}
	}

	standings, err := s.cupStandings(ctx, comp.ID)
	if err != nil {
		return err
	}

	assignments := make([]domain.CupSlotAssignment, 0, len(slots))
	if isCupSwissRound(next) {
		pairings, err := GenerateSwissRoundPairings(standings, pastMatchups(all))
		if err != nil {
			return err
		}
		// The top pairing takes the day's first slot.
		sort.Slice(slots, func(i, j int) bool {
			if !slots[i].Date.Equal(slots[j].Date) {
				return slots[i].Date.Before(slots[j].Date)
			}
			return slots[i].StartTime.Before(slots[j].StartTime)
		})
		for i, p := range pairings {
			assignments = append(assignments, domain.CupSlotAssignment{MatchID: slots[i].ID, HomeTeamID: p.HomeTeamID, AwayTeamID: p.AwayTeamID})
		}
	} else {
		qf, err := GenerateQuarterfinalPairings(standings)
		if err != nil {
			return err
		}
		for _, m := range slots {
			if m.BracketPos == nil {
				return fmt.Errorf("a quarterfinal has no bracket position; fix it from the matches list")
			}
			pair, ok := cupQFPairForPos[*m.BracketPos]
			if !ok {
				return fmt.Errorf("a quarterfinal has bracket position %d, expected 1 to 4", *m.BracketPos)
			}
			assignments = append(assignments, domain.CupSlotAssignment{MatchID: m.ID, HomeTeamID: qf[pair].HomeTeamID, AwayTeamID: qf[pair].AwayTeamID})
		}
	}

	if err := s.repo.FillCupRound(ctx, comp.ID, current, next, assignments); err != nil {
		return err
	}
	s.triggerFantasyResync(comp.ID)
	return nil
}

// AutoFillCupRounds fills the next round of every active cup whose current
// Swiss round finished and whose match day was at least a week ago, when no
// admin has filled it. Run on a schedule.
func (s *MatchService) AutoFillCupRounds(ctx context.Context) error {
	comps, _, err := s.repo.GetCompetitions(ctx, 1, 500, "", "active")
	if err != nil {
		return err
	}
	today := todayLagos(time.Now())
	var errs []error
	for i := range comps {
		c := &comps[i]
		if c.Format != string(domain.CompetitionFormatCup) || c.CupRound == nil {
			continue
		}
		next, ok := cupNextFill[*c.CupRound]
		if !ok {
			continue
		}
		all, err := s.cupMatches(ctx, c.ID)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", c.Name, err))
			continue
		}
		byRound := cupMatchesByRound(all)
		due, ok := cupAutoFillDue(byRound[*c.CupRound], byRound[next])
		if !ok || today.Before(due) {
			continue
		}
		if err := s.fillNextCupRound(ctx, c); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", c.Name, err))
		}
	}
	return errors.Join(errs...)
}

// unstartedCupState says whether a cup that hasn't started can be set up: it
// needs 10 enrolled teams, and either no matches yet (Round 1 is drawn) or
// matches entered by hand that form a complete Round 1 (they are adopted).
func (s *MatchService) unstartedCupState(ctx context.Context, competitionID string) (*dto.CupStateResponse, error) {
	state := &dto.CupStateResponse{
		CompetitionID: competitionID,
		CurrentRound:  "UNINITIALIZED",
		NextRound:     domain.CupRound1,
		MissingRounds: append([]string(nil), domain.CupRounds...),
	}
	teamIDs, err := s.cupTeamIDs(ctx, competitionID)
	if err != nil {
		state.StatusMessage = fmt.Sprintf("Can't set up yet: %v.", err)
		return state, nil
	}
	existing, err := s.cupMatches(ctx, competitionID)
	if err != nil {
		return nil, err
	}
	if len(existing) == 0 {
		state.CanAdvance = true
		state.StatusMessage = "Not set up. Setting up dates every round, from Round 1 to the Final, and draws Round 1 at random."
		return state, nil
	}
	if _, err := existingRound1(existing, teamIDs); err != nil {
		state.StatusMessage = fmt.Sprintf("Can't set up from the %d matches already entered: %v. Fix or delete them, then set up.", len(existing), err)
		return state, nil
	}
	state.MatchesFinished, state.MatchesTotal = cupRoundProgress(existing)
	state.CanAdvance = true
	state.AdoptsExistingMatches = true
	state.MissingRounds = state.MissingRounds[1:]
	state.StatusMessage = "Not set up. The 5 matches already entered form a full Round 1; setting up keeps them as Round 1, results and play-by-play included, and dates every later round."
	return state, nil
}

func (s *MatchService) GetCupState(ctx context.Context, competitionID string) (*dto.CupStateResponse, error) {
	comp, err := s.repo.GetCompetitionByID(ctx, competitionID)
	if err != nil || comp == nil {
		return nil, fmt.Errorf("competition not found")
	}
	if comp.Status == "completed" {
		return &dto.CupStateResponse{
			CompetitionID: competitionID,
			CurrentRound:  domain.CupRoundCompleted,
			MissingRounds: []string{},
			StatusMessage: "Cup tournament is completed.",
		}, nil
	}
	if comp.CupRound == nil || *comp.CupRound == "" {
		return s.unstartedCupState(ctx, competitionID)
	}

	all, err := s.cupMatches(ctx, competitionID)
	if err != nil {
		return nil, err
	}
	byRound := cupMatchesByRound(all)
	current := *comp.CupRound
	state := &dto.CupStateResponse{
		CompetitionID: competitionID,
		CurrentRound:  current,
		MissingRounds: cupMissingRounds(byRound),
	}

	if next, ok := cupNextFill[current]; ok {
		finished, total := cupRoundProgress(byRound[current])
		state.MatchesFinished, state.MatchesTotal = finished, total
		state.NextRound = next
		cur, nxt := cupRoundLabel(current), cupRoundLabel(next)
		switch due, canFill := cupAutoFillDue(byRound[current], byRound[next]); {
		case total == 0 || finished < total:
			state.StatusMessage = fmt.Sprintf("%s in progress: %d/%d played.", cur, finished, total)
		case len(byRound[next]) == 0:
			state.StatusMessage = fmt.Sprintf("%s is finished. Set the dates for the remaining rounds, then fill %s.", cur, nxt)
		case !canFill:
			state.StatusMessage = fmt.Sprintf("%s is finished, but %s already has teams entered by hand.", cur, nxt)
		default:
			state.CanAdvance = true
			state.AutoFillOn = due.Format("2006-01-02")
			state.StatusMessage = fmt.Sprintf("%s is finished. Fill %s now, or it fills itself on %s.", cur, nxt, due.Format("Mon 2 Jan"))
		}
		return state, nil
	}

	// Knockout: winners move up on their own as results are saved.
	var knockout []domain.Match
	for _, r := range []string{domain.CupRoundQF, domain.CupRoundSF, domain.CupRoundFinal} {
		knockout = append(knockout, byRound[r]...)
	}
	state.MatchesFinished, state.MatchesTotal = cupRoundProgress(knockout)
	if final := byRound[domain.CupRoundFinal]; len(final) == 1 && final[0].Status == domain.MatchStatusFinished {
		state.StatusMessage = "The Final has been played."
	} else {
		state.StatusMessage = fmt.Sprintf("Knockout: %d/%d played. Winners move up on their own.", state.MatchesFinished, state.MatchesTotal)
	}
	return state, nil
}
