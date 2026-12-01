package services

import (
	"sort"
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"showtime-backend/internal/domain"
	"showtime-backend/internal/dto"
	"showtime-backend/internal/ports"
	"showtime-backend/pkg/email"
)

type IFantasyService interface {
	// Admin
	CreateSeason(ctx context.Context, req dto.CreateFantasySeasonRequest) (*dto.FantasySeasonResponse, error)
	ActivateSeason(ctx context.Context, seasonID string) error
	DeleteSeason(ctx context.Context, seasonID string) error
	CreateGameweek(ctx context.Context, seasonID string, req dto.CreateGameweekRequest) (*dto.GameweekResponse, error)
	GetScheduledMatchDays(ctx context.Context, seasonID string) ([]dto.ScheduledMatchDayDTO, error)
	AutoScheduleGameweeks(ctx context.Context, seasonID string) ([]*dto.GameweekResponse, error)
	// SyncGameweeksForCompetition re-plans every season following a competition.
	// Safe to call on any fixture change: it is idempotent.
	SyncGameweeksForCompetition(ctx context.Context, competitionID string) error
	// GameweekSyncNotices reports anything the last sync of a season could not
	// resolve tidily, for the admin to see.
	GameweekSyncNotices(seasonID string) []string
	UpdateGameweekDeadline(ctx context.Context, gameweekID string, req dto.UpdateGameweekDeadlineRequest) (*dto.GameweekResponse, error)
	DeleteGameweek(ctx context.Context, gameweekID string) error
	InitializePlayerPrices(ctx context.Context, seasonID string) error
	ListPlayerPricesForAdmin(ctx context.Context, seasonID string, search, position, teamID, overrideStatus string, page, limit int) ([]dto.AdminPlayerPriceItem, int, error)
	OverridePlayerPrice(ctx context.Context, seasonID, playerID string, price *float64, reset bool) (*dto.AdminPlayerPriceItem, error)
	FinalizeGameweek(ctx context.Context, gameweekID string) error
	AutoLockGameweeks(ctx context.Context) error
	// RemindIncompleteLineups notifies (bell + email) every manager whose
	// lineup for a still-open gameweek is missing, incomplete, or complete but
	// never published — each gets reminded at most once per gameweek.
	RemindIncompleteLineups(ctx context.Context) error
	AutoFinalizeGameweeks(ctx context.Context) error
	AutoScoreAndFinalizeMatchDays(ctx context.Context) error
	TriggerLiveScoreForMatch(ctx context.Context, matchID string) error

	// User Operations
	GetActiveSeason(ctx context.Context) (*dto.FantasySeasonResponse, error)
	ListSeasons(ctx context.Context, page, limit int) ([]dto.FantasySeasonResponse, int, error)
	GetGameweeks(ctx context.Context, seasonID string) ([]dto.GameweekResponse, error)
	ListPlayerMarket(ctx context.Context, seasonID string, positions []string, gender, teamID, search, sortBy string, page, limit int) ([]dto.FantasyPlayerListItem, int, error)
	ListMarketFilters(ctx context.Context, seasonID string) (*dto.MarketFiltersResponse, error)
	GetPlayerLeaderboard(ctx context.Context, seasonID string, q dto.PlayerLeaderboardQuery) (*dto.PlayerLeaderboardResponse, error)
	GetFantasyPlayerDetail(ctx context.Context, seasonID, playerID, gameweekID string) (*dto.FantasyPlayerDetailResponse, error)
	EnterSeason(ctx context.Context, userID, seasonID string, req dto.EnterSeasonRequest) (*dto.DashboardTeam, error)
	GetDashboard(ctx context.Context, userID, seasonID string) (*dto.FantasyDashboardResponse, error)
	SaveLineup(ctx context.Context, userID string, req dto.SaveLineupRequest) (*dto.FantasyLineupResponse, error)
	GetMyLineup(ctx context.Context, userID, seasonID, gameweekID string) (*dto.FantasyLineupResponse, error)
	GetTeamLineup(ctx context.Context, requestingUserID, teamID, gameweekID string) (*dto.FantasyTeamLineupDetailResponse, error)
	GetGameweekReport(ctx context.Context, seasonID, gameweekID string) (*dto.GameweekReportResponse, error)
	GetMyPointsHistory(ctx context.Context, userID, seasonID string) (*dto.TeamPointsHistoryResponse, error)
	GetPlayerBreakdown(ctx context.Context, playerID, gameweekID string) (*dto.PlayerGWBreakdownResponse, error)
	GetPlayerPriceHistory(ctx context.Context, seasonID, playerID string) (*dto.PlayerPriceHistoryResponse, error)
	GetPlayerForm(ctx context.Context, seasonID, playerID string) (*dto.PlayerFormResponse, error)

	// Core Engine
	ComputeGameweekScores(ctx context.Context, gameweekID string) error
}

// Season defaults, applied when the admin omits a field on creation.
const (
	defaultSquadSize        = 14
	// The season budget, in fantasy millions. 100 against a 3.0–12.5 price range
	// means a manager can afford 57% of a maximum fourteen — tight enough that
	// every pick costs them somewhere else, which is what makes the league a
	// contest rather than a formality.
	defaultBudget = 100.00
	defaultMinFemaleOffense = 3
	defaultMinFemaleDefense = 3
	defaultMaxPerClub       = 3
	defaultLockMinsBefore   = 720 // 12 hours
)

type FantasyService struct {
	repo       ports.IFantasyRepository
	leagueRepo ports.IFantasyLeagueRepository
	playerRepo ports.PlayerRepository
	matchRepo  ports.MatchRepository
	// squadRepo answers the one question a team sheet cannot answer for itself:
	// does this manager actually own the players they have named?
	squadRepo ports.IFantasySquadRepository
	// notifService, email and users are all optional (wired post-construction via
	// WithNotificationService/WithEmail/WithUsers — see main_setup.go) so the
	// maintenance CLIs (reprice_fantasy, rescore_fantasy, sim_season_end) can keep
	// building a FantasyService without ever touching them. Only
	// RemindIncompleteLineups uses them.
	notifService INotificationService
	email        ports.EmailService
	users        fantasyUsers
	// lastSyncNotices holds what the most recent gameweek sync wanted an admin
	// to know, keyed by season. It is advisory and deliberately not persisted:
	// the sync runs automatically on every fixture change, so a notice is only
	// meaningful until the next one supersedes it. sync.Map because the
	// automatic path runs on a background worker while an admin may be reading.
	lastSyncNotices sync.Map

	liveScoreMu      sync.Mutex
	liveScoreRunning map[string]bool
	liveScorePending map[string]bool

	// gwScoreMu holds one *sync.Mutex per gameweek ID, serializing every path
	// that scores or finalizes that gameweek. Without it, a live-score run
	// triggered by a play (queueLiveScore, async) and a finalize triggered by
	// marking a match finished or the match-day cron (FinalizeGameweek, which
	// also locks lineups and reprices) can run concurrently against the same
	// gameweek and interleave their writes.
	gwScoreMu sync.Map
}

// gameweekLock returns the mutex serializing all scoring/finalize work for one
// gameweek. See gwScoreMu.
func (s *FantasyService) gameweekLock(gameweekID string) *sync.Mutex {
	mu, _ := s.gwScoreMu.LoadOrStore(gameweekID, &sync.Mutex{})
	return mu.(*sync.Mutex)
}

// fantasyUsers is the one lookup RemindIncompleteLineups needs to email a
// manager — kept small, like voucherUsers/walletUsers, so it is trivial to fake
// in tests. Satisfied as-is by AuthRepository.
type fantasyUsers interface {
	GetUserByID(ctx context.Context, id string) (*domain.User, error)
}

// WithNotificationService turns on the fantasy lineup reminder's bell notification.
func (s *FantasyService) WithNotificationService(n INotificationService) *FantasyService {
	s.notifService = n
	return s
}

// WithEmail turns on the fantasy lineup reminder's email.
func (s *FantasyService) WithEmail(e ports.EmailService) *FantasyService {
	s.email = e
	return s
}

// WithUsers resolves a team's manager to an email address/name for WithEmail.
func (s *FantasyService) WithUsers(u fantasyUsers) *FantasyService {
	s.users = u
	return s
}

func NewFantasyService(
	repo ports.IFantasyRepository,
	leagueRepo ports.IFantasyLeagueRepository,
	playerRepo ports.PlayerRepository,
	matchRepo ports.MatchRepository,
	squadRepo ports.IFantasySquadRepository,
) IFantasyService {
	return &FantasyService{
		repo:             repo,
		leagueRepo:       leagueRepo,
		playerRepo:       playerRepo,
		matchRepo:        matchRepo,
		squadRepo:        squadRepo,
		liveScoreRunning: make(map[string]bool),
		liveScorePending: make(map[string]bool),
	}
}

// ─── Admin Methods ────────────────────────────────────────────────────────────

func (s *FantasyService) CreateSeason(ctx context.Context, req dto.CreateFantasySeasonRequest) (*dto.FantasySeasonResponse, error) {
	season := &domain.FantasySeason{
		CompetitionID:    req.CompetitionID,
		Name:             req.Name,
		SquadSize:        defaultSquadSize,
		Budget:           floatOr(req.Budget, defaultBudget),
		MinFemaleOffense: intOr(req.MinFemaleOffense, defaultMinFemaleOffense),
		MinFemaleDefense: intOr(req.MinFemaleDefense, defaultMinFemaleDefense),
		MaxPerClub:       intOr(req.MaxPerClub, defaultMaxPerClub),
		LockMinsBefore:   intOr(req.LockMinsBefore, defaultLockMinsBefore),
		Status:           domain.FantasySeasonDraft,
	}

	if err := s.repo.CreateSeason(ctx, season); err != nil {
		return nil, err
	}

	// The season's OVERALL league is system-owned: it has no human creator, and
	// every manager belongs to it implicitly. Failing to create it is a real
	// error, not something to swallow — the mini-league UI depends on it.
	overall := &domain.FantasyLeague{
		SeasonID:        season.ID,
		Name:            season.Name + " — Official League",
		Type:            domain.LeagueTypeOverall,
		CreatedByUserID: nil,
		EntryFee:        0,
		MaxMembers:      0,
	}
	if err := s.leagueRepo.CreateLeague(ctx, overall); err != nil {
		return nil, fmt.Errorf("season created but its official league could not be set up: %w", err)
	}

	return seasonResponse(season), nil
}

// ActivateSeason publishes a season to players. Only one season may be live at
// a time: players are served "the active season", so a second one would leave
// the game silently showing whichever sorted first, with no indication that
// another existed.
func (s *FantasyService) ActivateSeason(ctx context.Context, seasonID string) error {
	season, err := s.repo.GetSeasonByID(ctx, seasonID)
	if err != nil {
		return err
	}
	if season == nil {
		return errors.New("season not found")
	}
	if season.Status == domain.FantasySeasonActive {
		return errors.New("this season is already live")
	}
	if season.Status == domain.FantasySeasonCompleted {
		return errors.New("this season has been completed and cannot be reopened")
	}

	live, err := s.repo.GetActiveSeason(ctx)
	if err != nil {
		return err
	}
	if live != nil && live.ID != seasonID {
		return fmt.Errorf("%q is already live — complete it before releasing another season", live.Name)
	}

	return s.repo.UpdateSeasonStatus(ctx, seasonID, domain.FantasySeasonActive)
}

// DeleteSeason discards a draft season, for clearing up ones created by
// mistake. The repository refuses anything already launched or entered.
func (s *FantasyService) DeleteSeason(ctx context.Context, seasonID string) error {
	return s.repo.DeleteSeason(ctx, seasonID)
}

// CreateGameweek registers a match day. It can be scheduled either by selecting
// a match date directly from the competition schedule (req.MatchDate) or an
// existing event_day_id. The submission deadline is the match day's first kickoff
// minus the season's lock_mins_before, unless the admin supplies an explicit override.
func (s *FantasyService) CreateGameweek(ctx context.Context, seasonID string, req dto.CreateGameweekRequest) (*dto.GameweekResponse, error) {
	season, err := s.repo.GetSeasonByID(ctx, seasonID)
	if err != nil {
		return nil, err
	}
	if season == nil {
		return nil, errors.New("season not found")
	}

	var eventDayID = req.EventDayID
	var kickoff *time.Time

	if req.MatchDate != "" {
		edID, k, err := s.repo.EnsureEventDayForMatchDate(ctx, season.CompetitionID, req.MatchDate, req.Number)
		if err != nil {
			return nil, err
		}
		eventDayID = edID
		kickoff = k
	} else if eventDayID != "" {
		k, err := s.repo.GetEventDayFirstKickoff(ctx, eventDayID)
		if err != nil {
			return nil, err
		}
		kickoff = k
	} else {
		return nil, errors.New("either match_date or event_day_id must be provided")
	}

	deadline, err := resolveDeadline(req.Deadline, kickoff, season.LockMinsBefore)
	if err != nil {
		return nil, err
	}

	gw := &domain.FantasyGameweek{
		SeasonID:   seasonID,
		Number:     req.Number,
		EventDayID: eventDayID,
		Deadline:   deadline,
		Status:     domain.GameweekScheduled,
	}
	if err := s.repo.CreateGameweek(ctx, gw); err != nil {
		return nil, err
	}

	return gameweekResponse(gw, kickoff), nil
}

// GetScheduledMatchDays returns all distinct match dates with fixtures for the season's competition.
func (s *FantasyService) GetScheduledMatchDays(ctx context.Context, seasonID string) ([]dto.ScheduledMatchDayDTO, error) {
	season, err := s.repo.GetSeasonByID(ctx, seasonID)
	if err != nil {
		return nil, err
	}
	if season == nil {
		return nil, errors.New("season not found")
	}
	return s.repo.GetScheduledMatchDays(ctx, season.CompetitionID)
}

// AutoScheduleGameweeks scans all scheduled match dates for the season's competition and creates
// Gameweek 1..N automatically with deadlines derived from the earliest kickoff of each day.
func (s *FantasyService) AutoScheduleGameweeks(ctx context.Context, seasonID string) ([]*dto.GameweekResponse, error) {
	season, err := s.repo.GetSeasonByID(ctx, seasonID)
	if err != nil {
		return nil, err
	}
	if season == nil {
		return nil, errors.New("season not found")
	}

	matchDays, err := s.repo.GetScheduledMatchDays(ctx, season.CompetitionID)
	if err != nil {
		return nil, err
	}
	if len(matchDays) == 0 {
		return nil, errors.New("no scheduled matches found for this competition")
	}

	existing, err := s.repo.ListScheduledGameweeks(ctx, seasonID)
	if err != nil {
		return nil, err
	}

	days := make([]domain.MatchDay, 0, len(matchDays))
	for _, md := range matchDays {
		// KickoffAt comes straight off the row. Re-parsing the formatted string
		// is what previously dropped every kickoff on the floor and left each
		// deadline sitting at midnight.
		days = append(days, domain.MatchDay{
			Date:            md.Date,
			MatchCount:      md.MatchCount,
			EarliestKickoff: md.KickoffAt,
		})
	}

	plan, err := domain.PlanGameweeks(existing, days, season.LockMinsBefore)
	if err != nil {
		return nil, err
	}
	if err := s.repo.ApplyGameweekPlan(ctx, seasonID, season.CompetitionID, plan); err != nil {
		return nil, err
	}

	// Independent of the plan: a season whose gameweeks are already right can
	// still hold fixtures that were added to an existing match day and never
	// linked to its event day.
	if err := s.repo.LinkFixturesToEventDays(ctx, season.CompetitionID); err != nil {
		return nil, err
	}

	s.lastSyncNotices.Store(seasonID, plan.Notices)

	gws, err := s.repo.ListGameweeks(ctx, seasonID)
	if err != nil {
		return nil, err
	}
	responses := make([]*dto.GameweekResponse, 0, len(gws))
	for i := range gws {
		kickoff, _ := s.repo.GetEventDayFirstKickoff(ctx, gws[i].EventDayID)
		responses = append(responses, gameweekResponse(&gws[i], kickoff))
	}
	return responses, nil
}

// SyncGameweeksForCompetition brings every fantasy season that follows a
// competition back in step with its fixtures.
//
// Called after a fixture is created, moved or removed, so the two schedules stay
// tied together without an admin remembering to press anything. It is the same
// idempotent path as the button, so running it on every save costs nothing when
// nothing has changed.
func (s *FantasyService) SyncGameweeksForCompetition(ctx context.Context, competitionID string) error {
	if competitionID == "" {
		return nil
	}
	seasonIDs, err := s.repo.SeasonIDsForCompetition(ctx, competitionID)
	if err != nil {
		return err
	}
	var failures []error
	for _, id := range seasonIDs {
		if _, err := s.AutoScheduleGameweeks(ctx, id); err != nil {
			failures = append(failures, fmt.Errorf("season %s: %w", id, err))
		}
	}
	return errors.Join(failures...)
}

// GameweekSyncNotices returns what the last sync of this season wanted the admin
// to know — chiefly a match day that could not be numbered in calendar order
// because an already-played gameweek holds the number it wanted.
func (s *FantasyService) GameweekSyncNotices(seasonID string) []string {
	v, ok := s.lastSyncNotices.Load(seasonID)
	if !ok {
		return nil
	}
	notices, _ := v.([]string)
	return notices
}

func (s *FantasyService) UpdateGameweekDeadline(ctx context.Context, gameweekID string, req dto.UpdateGameweekDeadlineRequest) (*dto.GameweekResponse, error) {
	deadline, err := time.Parse(time.RFC3339, req.Deadline)
	if err != nil {
		return nil, fmt.Errorf("deadline must be an RFC3339 timestamp: %w", err)
	}

	if err := s.repo.UpdateGameweekDeadline(ctx, gameweekID, deadline); err != nil {
		return nil, err
	}

	gw, err := s.repo.GetGameweekByID(ctx, gameweekID)
	if err != nil {
		return nil, err
	}
	if gw == nil {
		return nil, errors.New("gameweek not found")
	}
	kickoff, _ := s.repo.GetEventDayFirstKickoff(ctx, gw.EventDayID)
	return gameweekResponse(gw, kickoff), nil
}

func (s *FantasyService) DeleteGameweek(ctx context.Context, gameweekID string) error {
	gw, err := s.repo.GetGameweekByID(ctx, gameweekID)
	if err != nil {
		return err
	}
	if gw == nil {
		return errors.New("gameweek not found")
	}
	if gw.Status == domain.GameweekFinalized {
		return errors.New("cannot delete a finalized gameweek")
	}

	seasonID := gw.SeasonID

	if err := s.repo.DeleteGameweek(ctx, gameweekID); err != nil {
		return err
	}

	// Re-sync match days and renumber remaining scheduled gameweeks in calendar order.
	_, _ = s.AutoScheduleGameweeks(ctx, seasonID)

	return nil
}

// resolveDeadline turns an optional RFC3339 override plus the day's first
// kickoff into a concrete lock time.
func resolveDeadline(override string, kickoff *time.Time, lockMinsBefore int) (time.Time, error) {
	if override != "" {
		d, err := time.Parse(time.RFC3339, override)
		if err != nil {
			return time.Time{}, fmt.Errorf("deadline must be an RFC3339 timestamp: %w", err)
		}
		return d, nil
	}
	if kickoff == nil {
		return time.Time{}, errors.New("this event day has no fixtures yet, so a lock deadline cannot be derived — schedule its matches first, or supply an explicit deadline")
	}
	return kickoff.Add(-time.Duration(lockMinsBefore) * time.Minute), nil
}

// InitializePlayerPrices sets each player's opening price for the season from
// their current rating.
func (s *FantasyService) InitializePlayerPrices(ctx context.Context, seasonID string) error {
	return s.repriceSeason(ctx, seasonID, nil)
}

func (s *FantasyService) ListPlayerPricesForAdmin(ctx context.Context, seasonID string, search, position, teamID, overrideStatus string, page, limit int) ([]dto.AdminPlayerPriceItem, int, error) {
	return s.repo.ListPlayerPricesForAdmin(ctx, seasonID, search, position, teamID, overrideStatus, page, limit)
}

// OverridePlayerPrice sets a manual price, or clears one with reset.
//
// An override escapes the pricing model, but not the economy. PriceFloor and
// PriceCeiling are not model outputs — they are the spread that makes the
// budget bind (see domain/fantasy_pricing.go), so a price outside them breaks
// the game rather than just disagreeing with the algorithm: below the floor a
// squad can be padded for nothing, and above the ceiling one player can eat a
// share of the 230.00 budget no squad can absorb.
func (s *FantasyService) OverridePlayerPrice(ctx context.Context, seasonID, playerID string, price *float64, reset bool) (*dto.AdminPlayerPriceItem, error) {
	if !reset {
		if price == nil {
			return nil, errors.New("a price must be specified")
		}
		if *price < domain.PriceFloor || *price > domain.PriceCeiling {
			return nil, fmt.Errorf("price must be between %.1f and %.1f — outside that range the squad budget stops working",
				domain.PriceFloor, domain.PriceCeiling)
		}
	}
	return s.repo.OverridePlayerPrice(ctx, seasonID, playerID, price, reset)
}

// repriceSeason recomputes every player's price and stores it against
// gameweekID (nil writes the season's opening price).
//
// Price is built from fantasy points per game, ranked against the player's own
// position, blended with availability and put through a curve that keeps the
// median near the per-player budget allowance. See domain.PriceSeason.
func (s *FantasyService) repriceSeason(ctx context.Context, seasonID string, gameweekID *string) error {
	season, err := s.repo.GetSeasonByID(ctx, seasonID)
	if err != nil {
		return err
	}
	if season == nil {
		return errors.New("season not found")
	}

	lines, err := s.repo.GetSeasonPricingLines(ctx, seasonID, season.CompetitionID)
	if err != nil {
		return fmt.Errorf("failed to load pricing lines: %w", err)
	}

	// Points are computed with the same weights the game scores with, so a
	// price always reflects what the player would actually have earned a
	// manager. Ratings are deliberately not consulted: a rating judges how well
	// someone played, a price is what their output is worth.
	calc := domain.FantasyWeights{}
	inputs := make([]domain.PricingInput, 0, len(lines))
	for _, l := range lines {
		in := domain.PricingInput{
			PlayerID: l.PlayerID,
			Position: l.Position,
			Games:    l.Games,
			Points:   calc.Calculate(l.Totals).NetTotal,
		}
		// The movement cap governs how far a price may travel between match
		// days. An opening price has not travelled from anywhere, so it is set
		// free — otherwise it anchors to whatever happened to be in the table
		// and the whole list creeps towards its true value one gameweek at a
		// time instead of starting there.
		if gameweekID != nil {
			in.PreviousPrice = l.PreviousPrice
		}
		inputs = append(inputs, in)
	}

	// Ratings are still published alongside the price for display, but they no
	// longer decide it.
	ratingByPlayer := map[string]float64{}
	if ratingLines, err := s.repo.GetSeasonRatingLines(ctx, season.CompetitionID); err == nil {
		for _, rl := range ratingLines {
			if res := domain.RateByPosition(rl.Position, rl.Line); res != nil && res.Status != domain.RatingStatusUnrated {
				ratingByPlayer[rl.PlayerID] = res.FinalRating
			}
		}
	}

	// Read the manual overrides before writing anything. If this fails we must
	// stop: repricing with an empty override map would silently overwrite every
	// admin-set price, and there is no record afterwards of what was lost.
	overrides, err := s.repo.GetOverriddenPrices(ctx, seasonID)
	if err != nil {
		return fmt.Errorf("failed to load price overrides: %w", err)
	}

	priced := domain.PriceSeason(inputs)
	prices := make([]domain.FantasyPlayerPrice, 0, len(priced))
	for _, p := range priced {
		rating, ok := ratingByPlayer[p.PlayerID]
		if !ok {
			rating = 5.0
		}
		calcPrice := p.Price
		finalPrice := p.Price
		isOverridden := false
		if overridePrice, exists := overrides[p.PlayerID]; exists {
			finalPrice = overridePrice
			isOverridden = true
		}
		prices = append(prices, domain.FantasyPlayerPrice{
			SeasonID:        seasonID,
			PlayerID:        p.PlayerID,
			GameweekID:      gameweekID,
			BasePrice:       domain.PriceFloor,
			Rating:          rating,
			Price:           finalPrice,
			CalculatedPrice: &calcPrice,
			IsOverridden:    isOverridden,
		})
	}

	return s.repo.BulkUpsertPlayerPrices(ctx, prices)
}

// FinalizeGameweek scores a match day and settles the standings. It is safe to
// re-run: scores are recomputed and team totals rebuilt from scratch, so a
// corrected stat can be applied by simply finalising again.
func (s *FantasyService) FinalizeGameweek(ctx context.Context, gameweekID string) error {
	gw, err := s.repo.GetGameweekByID(ctx, gameweekID)
	if err != nil {
		return err
	}
	if gw == nil {
		return errors.New("gameweek not found")
	}

	// Excludes any concurrent live-score run for this same gameweek (see
	// gwScoreMu) — otherwise a play logged right as the match finishes could
	// have queueLiveScore's ComputeGameweekScores interleave with this one.
	mu := s.gameweekLock(gameweekID)
	mu.Lock()
	defer mu.Unlock()

	// A gameweek can reach finalisation without the lock cron having run (a
	// restart across the deadline, say). Lock any stragglers first, otherwise
	// their lineups are still DRAFT and would silently score nothing.
	if err := s.lockAndRollOver(ctx, *gw); err != nil {
		return fmt.Errorf("failed to lock lineups before scoring: %w", err)
	}

	if err := s.ComputeGameweekScores(ctx, gameweekID); err != nil {
		return fmt.Errorf("failed to compute gameweek scores: %w", err)
	}

	// Reprice so the next match day's market reflects form, stamped against the
	// gameweek just played.
	//
	// This deliberately does NOT write the opening price. Writing nil would
	// overwrite the season's opening row every match day, losing the price
	// history — and, because an opening price is exempt from the movement cap by
	// definition, it would silently exempt every reprice from the ±cap as well.
	// The cap only means something if there is a previous price to move from.
	//
	// A pricing failure must not undo a successful scoring run.
	if err := s.repriceSeason(ctx, gw.SeasonID, &gameweekID); err != nil {
		return fmt.Errorf("scores were finalised, but repricing the player market failed: %w", err)
	}

	return s.repo.UpdateGameweekStatus(ctx, gameweekID, domain.GameweekFinalized)
}

func (s *FantasyService) AutoLockGameweeks(ctx context.Context) error {
	dueGWs, err := s.repo.GetGameweeksDueForLock(ctx)
	if err != nil {
		return err
	}

	var failures []error
	for _, gw := range dueGWs {
		if err := s.lockAndRollOver(ctx, gw); err != nil {
			failures = append(failures, fmt.Errorf("gameweek %d: %w", gw.Number, err))
			continue
		}
		if err := s.repo.UpdateGameweekStatus(ctx, gw.ID, domain.GameweekLocked); err != nil {
			failures = append(failures, fmt.Errorf("gameweek %d status: %w", gw.Number, err))
		}
	}
	return errors.Join(failures...)
}

// lineupReminderLead is how long before a gameweek's deadline its lineup
// reminder goes out. It is sent in the last 24 hours and not before.
const lineupReminderLead = 24 * time.Hour

// RemindIncompleteLineups nudges every manager, across every ACTIVE season,
// whose lineup for the NEXT game day is missing, incomplete, or complete but
// never published (an unpublished sheet scores zero exactly like an empty one —
// see SaveLineup's publish handling), once that game day is within
// lineupReminderLead of its deadline. A gameweek is one game day, and every
// future game day already exists as a gameweek, so only a season's earliest
// open one is considered: the rest each get their turn once they are next. Each
// team is reminded at most once per game day: s.repo.ClaimLineupReminder is the
// atomic claim that enforces that, shared by both the bell notification and the
// email so neither channel can double-send on its own. Run it often; the 24-hour
// mark decides when a reminder goes out, and the claim stops repeats.
func (s *FantasyService) RemindIncompleteLineups(ctx context.Context) error {
	if s.notifService == nil {
		return nil
	}

	gws, err := s.repo.GetGameweeksOpenForReminders(ctx)
	if err != nil {
		return fmt.Errorf("failed to query gameweeks open for reminders: %w", err)
	}

	// Soonest deadline first, whatever order the repository returned them in.
	sort.SliceStable(gws, func(i, j int) bool { return gws[i].Deadline.Before(gws[j].Deadline) })

	var failures []error
	nextSeen := map[string]bool{}
	for _, gw := range gws {
		// Only the next game day of each season. If it is still more than 24
		// hours away, so is everything after it.
		if nextSeen[gw.SeasonID] {
			continue
		}
		nextSeen[gw.SeasonID] = true
		if time.Until(gw.Deadline) > lineupReminderLead {
			continue
		}
		gameDayDate := s.gameDayDate(ctx, gw)
		gameDay := "the game day on " + gameDayDate
		teams, err := s.repo.ListAllActiveTeamsInSeason(ctx, gw.SeasonID)
		if err != nil {
			failures = append(failures, fmt.Errorf("gameweek %d: %w", gw.Number, err))
			continue
		}

		for _, team := range teams {
			resp, err := s.GetMyLineup(ctx, team.UserID, team.SeasonID, gw.ID)
			if err != nil {
				failures = append(failures, fmt.Errorf("team %s lineup: %w", team.ID, err))
				continue
			}

			var msg string
			switch {
			case resp == nil:
				msg = fmt.Sprintf("You have not set a lineup for %s yet. Set it before the deadline or you will score zero that day.", gameDay)
			case !resp.Complete:
				msg = fmt.Sprintf("Lineup for %s: %s.", gameDay, resp.BlockingReason)
			case !resp.Published:
				msg = fmt.Sprintf("Your lineup for %s is complete but not published. Publish it before the deadline or you will score zero that day.", gameDay)
			default:
				continue // fully set, nothing to remind about
			}

			claimed, err := s.repo.ClaimLineupReminder(ctx, team.ID, gw.ID)
			if err != nil {
				failures = append(failures, fmt.Errorf("team %s claim: %w", team.ID, err))
				continue
			}
			if !claimed {
				continue // already reminded for this gameweek
			}

			gwID := gw.ID
			_ = s.notifService.Send(ctx, team.UserID, "FANTASY_LINEUP_REMINDER", "Set your fantasy lineup", msg, "fantasy_gameweek", &gwID)

			if s.email != nil && s.users != nil {
				if user, uErr := s.users.GetUserByID(ctx, team.UserID); uErr == nil && user != nil && user.Email != "" {
					html := email.FantasyLineupReminderEmailHTML(email.FantasyLineupReminderEmailData{
						ManagerName: user.FirstName,
						GameDay:     gameDayDate,
						Message:     msg,
						PickTeamURL: frontendURL("/fantasy/build"),
					})
					if sErr := s.email.SendEmail(user.Email, "Set your fantasy lineup", html); sErr != nil {
						log.Printf("[fantasy reminder] email to team %s user %s failed: %v", team.ID, team.UserID, sErr)
					}
				}
			}
		}
	}
	return errors.Join(failures...)
}

// gameDayDate is the date of a gameweek's game day, e.g. "Sunday 13 December",
// in Lagos time. The date is the first kickoff's; the deadline stands in for a
// day with no fixtures linked yet.
func (s *FantasyService) gameDayDate(ctx context.Context, gw domain.FantasyGameweek) string {
	when := gw.Deadline
	if kickoff, err := s.repo.GetEventDayFirstKickoff(ctx, gw.EventDayID); err == nil && kickoff != nil {
		when = *kickoff
	}
	if loc, err := time.LoadLocation("Africa/Lagos"); err == nil {
		when = when.In(loc)
	}
	return when.Format("Monday 2 January")
}

// AutoFinalizeGameweeks finds gameweeks where all match fixtures on that match
// day are FINISHED and stats have been populated, then computes scores and
// updates transfer market prices automatically.
func (s *FantasyService) AutoFinalizeGameweeks(ctx context.Context) error {
	dueGWs, err := s.repo.GetGameweeksDueForFinalize(ctx)
	if err != nil {
		return fmt.Errorf("failed to query gameweeks due for finalize: %w", err)
	}

	var failures []error
	for _, gw := range dueGWs {
		if err := s.FinalizeGameweek(ctx, gw.ID); err != nil {
			failures = append(failures, fmt.Errorf("gameweek %d (%s): %w", gw.Number, gw.ID, err))
			continue
		}
	}
	return errors.Join(failures...)
}

// AutoScoreAndFinalizeMatchDays runs on a fast interval during match days (e.g. every 2m).
// It has a built-in guard: if no gameweek is currently LOCKED or LIVE, it skips immediately (< 1ms),
// consuming zero database or CPU resources on weekdays.
// On match days, it auto-finalizes any completed gameweeks and keeps live scores fresh for ongoing ones.
func (s *FantasyService) AutoScoreAndFinalizeMatchDays(ctx context.Context) error {
	activeGWs, err := s.repo.GetActiveMatchDayGameweeks(ctx)
	if err != nil {
		return fmt.Errorf("failed to query active match-day gameweeks: %w", err)
	}
	if len(activeGWs) == 0 {
		return nil // Weekday / off-schedule: zero work
	}

	// 1. Try to finalize any gameweeks whose matches are all finished
	if err := s.AutoFinalizeGameweeks(ctx); err != nil {
		log.Printf("[WARN] auto-finalize in match day ticker: %v", err)
	}

	// 2. For gameweeks that are still active/ongoing, update live scores
	for _, gw := range activeGWs {
		latestGW, err := s.repo.GetGameweekByID(ctx, gw.ID)
		if err == nil && latestGW != nil && latestGW.Status != domain.GameweekFinalized {
			s.queueLiveScore(latestGW.ID)
		}
	}
	return nil
}

// TriggerLiveScoreForMatch checks if the given match belongs to an active (LOCKED or LIVE)
// gameweek, and if so, schedules an immediate background score calculation.
func (s *FantasyService) TriggerLiveScoreForMatch(ctx context.Context, matchID string) error {
	gw, err := s.repo.GetActiveGameweekByMatchID(ctx, matchID)
	if err != nil {
		return err
	}
	if gw == nil {
		return nil
	}
	s.queueLiveScore(gw.ID)
	return nil
}

// queueLiveScore safely schedules an asynchronous gameweek score calculation.
// If a calculation is already executing for this gameweek, it marks it as pending
// so that a follow-up calculation runs with the freshest stats once the current one finishes.
func (s *FantasyService) queueLiveScore(gameweekID string) {
	s.liveScoreMu.Lock()
	if s.liveScoreRunning == nil {
		s.liveScoreRunning = make(map[string]bool)
		s.liveScorePending = make(map[string]bool)
	}

	if s.liveScoreRunning[gameweekID] {
		s.liveScorePending[gameweekID] = true
		s.liveScoreMu.Unlock()
		return
	}

	s.liveScoreRunning[gameweekID] = true
	s.liveScoreMu.Unlock()

	_ = SubmitJob(func() {
		// ants recovers a panic inside the job internally so it can't crash the
		// process, but that means the cleanup below would never run without this
		// — liveScoreRunning[gameweekID] would stay true forever and every
		// future play for this gameweek would only ever set the pending flag,
		// with no goroutine left to consume it. Live scoring would silently stop
		// for the rest of the process's life with no visible error.
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[ERROR] live fantasy scoring panicked for gameweek %s: %v", gameweekID, r)
			}
			s.liveScoreMu.Lock()
			delete(s.liveScoreRunning, gameweekID)
			delete(s.liveScorePending, gameweekID)
			s.liveScoreMu.Unlock()
		}()

		for {
			// Shares gameweekLock with FinalizeGameweek so this can never
			// interleave with a finalize running for the same gameweek.
			func() {
				mu := s.gameweekLock(gameweekID)
				mu.Lock()
				defer mu.Unlock()
				if err := s.ComputeGameweekScores(context.Background(), gameweekID); err != nil {
					log.Printf("[WARN] live fantasy scoring failed for gameweek %s: %v", gameweekID, err)
				}
			}()

			s.liveScoreMu.Lock()
			if !s.liveScorePending[gameweekID] {
				s.liveScoreMu.Unlock()
				return
			}
			s.liveScorePending[gameweekID] = false
			s.liveScoreMu.Unlock()
		}
	})
}

// lockAndRollOver locks every draft lineup for a gameweek, then carries forward
// the most recent locked lineup for any team that didn't submit one — the
// "set and forget" manager keeps scoring without touching their squad.
func (s *FantasyService) lockAndRollOver(ctx context.Context, gw domain.FantasyGameweek) error {
	if err := s.repo.LockLineupsForGameweek(ctx, gw.ID); err != nil {
		return fmt.Errorf("failed to lock draft lineups: %w", err)
	}

	teams, err := s.repo.ListAllActiveTeamsInSeason(ctx, gw.SeasonID)
	if err != nil {
		return fmt.Errorf("failed to list teams for rollover: %w", err)
	}

	var failures []error
	for _, tm := range teams {
		existing, err := s.repo.GetLineup(ctx, tm.ID, gw.ID)
		if err != nil {
			failures = append(failures, fmt.Errorf("team %s: %w", tm.ID, err))
			continue
		}
		// Only a lineup that actually locked counts as "they submitted one".
		// A PARTIAL sheet was never scoreable, so treating it as a submission
		// would silently cost a set-and-forget manager their whole gameweek:
		// they would lose the rollover of last week's squad and score nothing,
		// because they opened the builder and picked a single player. The clone
		// below overwrites the PARTIAL row (ON CONFLICT) and clears its picks.
		if existing != nil && existing.Status == domain.LineupLocked {
			continue
		}

		prior, err := s.repo.GetLatestPriorLockedLineup(ctx, tm.ID, gw.Number)
		if err != nil {
			failures = append(failures, fmt.Errorf("team %s: %w", tm.ID, err))
			continue
		}
		// A brand-new team with no prior submission simply sits this one out.
		if prior == nil || len(prior.Picks) != len(domain.AllValidSlots) {
			continue
		}

		if s.squadRepo != nil {
			ownedSquad, err := s.squadRepo.ListSquad(ctx, tm.ID, "")
			if err != nil {
				failures = append(failures, fmt.Errorf("team %s list squad: %w", tm.ID, err))
				continue
			}
			ownedMap := make(map[string]bool, len(ownedSquad))
			for _, sp := range ownedSquad {
				ownedMap[sp.PlayerID] = true
			}
			hasUnowned := false
			for _, p := range prior.Picks {
				if !ownedMap[p.PlayerID] {
					hasUnowned = true
					break
				}
			}
			if hasUnowned {
				// Team sold a player since the prior lineup and did not submit a new legal lineup; cannot clone unowned players
				continue
			}
		}

		if err := s.repo.CloneLineupToGameweek(ctx, prior, gw.ID); err != nil {
			failures = append(failures, fmt.Errorf("team %s rollover: %w", tm.ID, err))
		}
	}
	return errors.Join(failures...)
}

// ─── User Operations ──────────────────────────────────────────────────────────

func (s *FantasyService) GetActiveSeason(ctx context.Context) (*dto.FantasySeasonResponse, error) {
	season, err := s.repo.GetActiveSeason(ctx)
	if err != nil {
		return nil, err
	}
	if season == nil {
		return nil, nil
	}
	return seasonResponse(season), nil
}

// ListSeasons powers the admin season picker. It returns drafts too, which is
// the only way an admin can reach a newly created season to activate it.
func (s *FantasyService) ListSeasons(ctx context.Context, page, limit int) ([]dto.FantasySeasonResponse, int, error) {
	list, total, err := s.repo.ListSeasons(ctx, page, limit)
	if err != nil {
		return nil, 0, err
	}
	res := make([]dto.FantasySeasonResponse, 0, len(list))
	for i := range list {
		res = append(res, *seasonResponse(&list[i]))
	}
	return res, total, nil
}

func (s *FantasyService) GetGameweeks(ctx context.Context, seasonID string) ([]dto.GameweekResponse, error) {
	list, err := s.repo.ListGameweeks(ctx, seasonID)
	if err != nil {
		return nil, err
	}

	res := make([]dto.GameweekResponse, 0, len(list))
	for i := range list {
		res = append(res, *gameweekResponse(&list[i], nil))
	}
	return res, nil
}

func (s *FantasyService) ListMarketFilters(ctx context.Context, seasonID string) (*dto.MarketFiltersResponse, error) {
	return s.repo.ListMarketFilters(ctx, seasonID)
}

func (s *FantasyService) ListPlayerMarket(ctx context.Context, seasonID string, positions []string, gender, teamID, search, sortBy string, page, limit int) ([]dto.FantasyPlayerListItem, int, error) {
	return s.repo.ListPlayerMarket(ctx, seasonID, positions, gender, teamID, search, sortBy, page, limit)
}

// EnterSeason signs a manager up, creating their team. This is the only place a
// team is created: joining is always something the manager chose to do, never a
// side effect of another action. Re-entering just renames an existing team, so
// a double submit is harmless.
func (s *FantasyService) EnterSeason(ctx context.Context, userID, seasonID string, req dto.EnterSeasonRequest) (*dto.DashboardTeam, error) {
	season, err := s.repo.GetSeasonByID(ctx, seasonID)
	if err != nil {
		return nil, err
	}
	if season == nil {
		return nil, errors.New("season not found")
	}
	if season.Status != domain.FantasySeasonActive {
		return nil, errors.New("this season is not open for entry")
	}

	team, err := s.repo.GetOrCreateTeam(ctx, userID, seasonID, strings.TrimSpace(req.TeamName))
	if err != nil {
		if errors.Is(err, domain.ErrTeamNameTaken) {
			return nil, domain.ErrTeamNameTaken
		}
		return nil, fmt.Errorf("failed to enter the season: %w", err)
	}

	rank, total, err := s.repo.GetTeamOverallRank(ctx, seasonID, team.ID)
	if err != nil {
		return nil, err
	}

	return &dto.DashboardTeam{
		ID: team.ID, Name: team.Name, TotalPoints: team.TotalPoints,
		OverallRank: rank, TotalManagers: total,
	}, nil
}

// GetDashboard assembles the manager's weekly landing view. It works before
// entry too — an un-entered visitor gets the season and the standings, which is
// what the "join this season" screen shows.
func (s *FantasyService) GetDashboard(ctx context.Context, userID, seasonID string) (*dto.FantasyDashboardResponse, error) {
	var season *domain.FantasySeason
	var err error
	if seasonID == "" {
		season, err = s.repo.GetActiveSeason(ctx)
	} else {
		season, err = s.repo.GetSeasonByID(ctx, seasonID)
	}
	if err != nil {
		return nil, err
	}
	if season == nil {
		return nil, nil
	}

	res := &dto.FantasyDashboardResponse{
		Season:      *seasonResponse(season),
		Leagues:     make([]dto.DashboardLeagueRow, 0),
		TopManagers: make([]dto.LeaderboardEntry, 0),
	}

	// The gameweek the manager cares about: the one still open, else the latest.
	gw, err := s.repo.GetCurrentGameweek(ctx, season.ID)
	if err != nil {
		return nil, err
	}
	if gw != nil {
		res.CurrentGameweek = gameweekResponse(gw, nil)
		res.DeadlinePassed = time.Now().After(gw.Deadline)
	}

	if top, _, err := s.leagueRepo.GetOverallLeaderboard(ctx, season.ID, nil, 1, 5); err == nil {
		res.TopManagers = top
	}

	team, err := s.repo.GetTeamByUserAndSeason(ctx, userID, season.ID)
	if err != nil {
		return nil, err
	}
	if team == nil {
		return res, nil // not entered yet
	}
	res.Entered = true

	rank, total, movement, err := s.repo.GetTeamOverallRankTrend(ctx, season.ID, team.ID)
	if err != nil {
		return nil, err
	}
	res.Team = &dto.DashboardTeam{
		ID: team.ID, Name: team.Name, TotalPoints: team.TotalPoints,
		OverallRank: rank, TotalManagers: total, RankMovement: movement,
	}

	if leagues, err := s.leagueRepo.ListMyLeaguesWithRank(ctx, userID, season.ID); err == nil {
		res.Leagues = leagues
	}

	if gw != nil {
		lineup, err := s.GetMyLineup(ctx, userID, season.ID, gw.ID)
		if err != nil {
			return nil, err
		}
		res.Lineup = lineup

		// gw itself has nothing scored until its deadline passes, so the points
		// tile would otherwise read as "you scored zero" rather than "this
		// hasn't started" — show the last gameweek that actually finished instead.
		pointsGW := gw
		pointsLineup := lineup
		if gw.Status == domain.GameweekScheduled {
			if last, lerr := s.repo.GetLastFinalizedGameweek(ctx, season.ID); lerr == nil && last != nil {
				pointsGW = last
				pointsLineup, err = s.GetMyLineup(ctx, userID, season.ID, last.ID)
				if err != nil {
					return nil, err
				}
			}
		}
		res.DisplayGameweek = gameweekResponse(pointsGW, nil)
		if pointsLineup != nil {
			res.Team.GameweekPoints = pointsLineup.Points
		}
	}

	return res, nil
}

// SaveLineup validates and persists a manager's squad for a gameweek. Every
// squad rule is enforced here — the client mirrors these checks for feedback,
// but this is the authority.
func (s *FantasyService) SaveLineup(ctx context.Context, userID string, req dto.SaveLineupRequest) (*dto.FantasyLineupResponse, error) {
	season, err := s.repo.GetSeasonByID(ctx, req.SeasonID)
	if err != nil {
		return nil, err
	}
	if season == nil {
		return nil, errors.New("season not found")
	}
	if season.Status != domain.FantasySeasonActive {
		return nil, errors.New("season is not currently active")
	}

	gw, err := s.repo.GetGameweekByID(ctx, req.GameweekID)
	if err != nil {
		return nil, err
	}
	if gw == nil {
		return nil, errors.New("gameweek not found")
	}
	if gw.SeasonID != season.ID {
		return nil, errors.New("gameweek does not belong to this season")
	}
	if gw.Status != domain.GameweekScheduled {
		return nil, errors.New("gameweek is locked or finalized; modifications not permitted")
	}
	if time.Now().After(gw.Deadline) {
		return nil, errors.New("the deadline for this match day has passed")
	}

	// Resolve every player's position, gender, club and price in one query.
	playerIDs := make([]string, 0, len(req.Picks))
	for _, p := range req.Picks {
		playerIDs = append(playerIDs, p.PlayerID)
	}
	candidates, err := s.repo.GetLineupCandidates(ctx, season.ID, gw.ID, playerIDs)
	if err != nil {
		return nil, err
	}

	picks := make([]domain.LineupCandidate, 0, len(req.Picks))
	for _, p := range req.Picks {
		c, ok := candidates[p.PlayerID]
		if !ok {
			playerName := ""
			teamName := ""
			isDeactivated := false
			isReserve := false

			if s.playerRepo != nil {
				if pl, err := s.playerRepo.GetPlayerByID(ctx, p.PlayerID); err == nil && pl != nil {
					playerName = pl.Name
					if pl.Team != nil && pl.Team.Name != "" {
						teamName = pl.Team.Name
					}
					if pl.Status != "active" {
						isDeactivated = true
					}
					isReserve = pl.IsReserve
				}
			}

			if playerName != "" {
				if isDeactivated {
					return nil, fmt.Errorf("%s has been deactivated and cannot be selected", playerName)
				}
				if isReserve {
					return nil, fmt.Errorf("%s is on team reserves and cannot be selected for a fantasy lineup", playerName)
				}
				if teamName == "" {
					return nil, fmt.Errorf("%s is not assigned to an active club and cannot be selected", playerName)
				}
				return nil, fmt.Errorf("%s is not eligible to play (player or %s is inactive)", playerName, teamName)
			}
			return nil, errors.New("one of the selected players was not found or belongs to an inactive team")
		}
		c.Slot = p.Slot
		picks = append(picks, c)
	}

	// A sheet is saved as soon as it holds a legal pick, so a manager can build
	// over several sittings without losing their work. What it is saved *as*
	// depends on whether it is finished: only a complete, fully-validated sheet
	// becomes a DRAFT, and only a DRAFT is ever locked and scored. An unfinished
	// one is stored as PARTIAL and sits out the gameweek.
	//
	// The partial pass still rejects anything actually illegal — a player in a
	// slot they cannot fill, the same player twice, too many from one club — so
	// "saved" never means "unchecked".
	rules := domain.LineupRules{
		MinFemaleOffense: season.MinFemaleOffense,
		MinFemaleDefense: season.MinFemaleDefense,
		MaxPerClub:       season.MaxPerClub,
	}
	totals, err := domain.ValidatePartialLineup(picks, rules)
	if err != nil {
		return nil, err
	}

	// Whether the sheet is finished and legal. Being finished is not the same as
	// being live — see the status decision below, after the team is resolved.
	var completionErr error
	complete := domain.IsLineupComplete(picks)
	if complete {
		_, completionErr = domain.ValidateLineup(picks, rules)
	}

	// Entering a season is a deliberate act (EnterSeason), never a side effect
	// of saving a squad — a manager should never find themselves signed up to
	// something they did not choose. Saving a lineup renames their existing
	// entry at most.
	team, err := s.repo.GetTeamByUserAndSeason(ctx, userID, season.ID)
	if err != nil {
		return nil, err
	}
	if team == nil {
		return nil, errors.New("join this season before picking a squad")
	}

	// You can only field players you own. This is checked here rather than in
	// ValidateLineup because it is a fact about this manager's squad, not a rule
	// of the game — the pure rules stay testable without a database.
	if err := s.assertOwned(ctx, team.ID, picks); err != nil {
		return nil, err
	}

	// Scoring starts when a manager publishes, not the moment their fourteenth
	// pick happens to be legal — finishing a squad while browsing should not
	// enter them into the gameweek by accident.
	//
	// The one case that stays published without being asked again is a sheet
	// that already is: editing a live lineup must not quietly pull it out of the
	// scoring run. It stays published for as long as it stays complete and
	// legal, and drops back to PARTIAL only when an edit leaves it neither —
	// which is the honest outcome, since an incomplete sheet cannot be scored.
	existing, err := s.repo.GetLineup(ctx, team.ID, gw.ID)
	if err != nil {
		return nil, err
	}
	alreadyPublished := existing != nil && existing.Status != domain.LineupPartial

	status := domain.LineupPartial
	if complete && completionErr == nil && (req.Publish || alreadyPublished) {
		status = domain.LineupDraft
	}
	if req.TeamName != "" && req.TeamName != team.Name {
		if team, err = s.repo.GetOrCreateTeam(ctx, userID, season.ID, req.TeamName); err != nil {
			if errors.Is(err, domain.ErrTeamNameTaken) {
				return nil, domain.ErrTeamNameTaken
			}
			return nil, fmt.Errorf("failed to rename your team: %w", err)
		}
	}

	lineupPicks := make([]domain.FantasyLineupPick, 0, len(picks))
	responsePicks := make([]dto.FantasyLineupPickResponse, 0, len(picks))
	for _, p := range picks {
		lineupPicks = append(lineupPicks, domain.FantasyLineupPick{
			PlayerID:      p.PlayerID,
			Slot:          p.Slot,
			PurchasePrice: p.Price,
		})
		teamActive := true
		isEligible := true
		responsePicks = append(responsePicks, dto.FantasyLineupPickResponse{
			Slot:          string(p.Slot),
			PlayerID:      p.PlayerID,
			PlayerName:    p.Name,
			PlayerImage:   p.Image,
			Position:      p.Position,
			Gender:        domain.NormalizeGender(p.Gender),
			TeamID:        p.TeamID,
			TeamName:      p.TeamName,
			TeamShortName: p.TeamShortName,
			TeamLogo:      p.TeamLogo,
			PurchasePrice: p.Price,
			CurrentPrice:  p.Price,
			PlayerStatus:  "active",
			TeamActive:    &teamActive,
			IsReserve:     false,
			IsEligible:    &isEligible,
		})
	}

	lineup := &domain.FantasyLineup{
		TeamID:     team.ID,
		GameweekID: gw.ID,
		TotalSpent: totals.TotalSpent,
		Status:     status,
	}
	if err := s.repo.SaveLineupDraft(ctx, lineup, lineupPicks); err != nil {
		return nil, fmt.Errorf("failed to save lineup: %w", err)
	}

	// A full fourteen that misses a quota is still saved — throwing away
	// thirteen good picks because the fourteenth broke the female minimum would
	// be a worse outcome than storing it and saying why it cannot go live.
	// BlockingReason is that "why", and it is advice, not an error.
	var blocking string
	if completionErr != nil {
		blocking = completionErr.Error()
	} else if !complete {
		blocking = fmt.Sprintf("%d of %d slots filled", len(picks), len(domain.AllValidSlots))
	}

	return &dto.FantasyLineupResponse{
		ID:             lineup.ID,
		TeamID:         team.ID,
		TeamName:       team.Name,
		GameweekID:     gw.ID,
		TotalSpent:     totals.TotalSpent,
		Remaining:      season.Budget - totals.TotalSpent,
		Status:         string(lineup.Status),
		Complete:       complete && completionErr == nil,
		Published:      status != domain.LineupPartial,
		BlockingReason: blocking,
		Picks:          responsePicks,
	}, nil
}

func (s *FantasyService) GetMyLineup(ctx context.Context, userID, seasonID, gameweekID string) (*dto.FantasyLineupResponse, error) {
	team, err := s.repo.GetTeamByUserAndSeason(ctx, userID, seasonID)
	if err != nil {
		return nil, err
	}
	if team == nil {
		return nil, nil
	}

	lineup, err := s.repo.GetLineup(ctx, team.ID, gameweekID)
	if err != nil {
		return nil, err
	}

	season, err := s.repo.GetSeasonByID(ctx, seasonID)
	if err != nil {
		return nil, err
	}
	budget := defaultBudget
	if season != nil {
		budget = season.Budget
	}

	gw, err := s.repo.GetGameweekByID(ctx, gameweekID)
	if err != nil {
		return nil, err
	}

	// With no lineup of its own for this gameweek, the team's previous locked
	// squad is what will actually roll over and score — so show that, flagged.
	isRollover := false
	if lineup == nil && gw != nil {
		prior, err := s.repo.GetLatestPriorLockedLineup(ctx, team.ID, gw.Number)
		if err != nil {
			return nil, err
		}
		if prior != nil {
			lineup = prior
			isRollover = true
			previewRollover(lineup, gw)
		}
	}
	if lineup == nil {
		return nil, nil
	}

	// For non-finalized gameweeks or rollovers, filter out any players that the manager has sold
	// (or are no longer owned in fantasy_squad_players) so they never appear on the bill or pitch.
	picksBeforeOwnershipFilter := len(lineup.Picks)
	if s.squadRepo != nil && gw != nil && gw.Status != domain.GameweekFinalized {
		ownedSquad, err := s.squadRepo.ListSquad(ctx, team.ID, "")
		if err != nil {
			log.Printf("[ERROR] GetMyLineup: list squad for team %s to filter sold players: %v", team.ID, err)
		} else {
			ownedMap := make(map[string]bool, len(ownedSquad))
			for _, sp := range ownedSquad {
				ownedMap[sp.PlayerID] = true
			}
			filteredPicks := make([]domain.FantasyLineupPick, 0, len(lineup.Picks))
			var recomputedSpent float64
			for _, p := range lineup.Picks {
				if ownedMap[p.PlayerID] {
					filteredPicks = append(filteredPicks, p)
					recomputedSpent += p.PurchasePrice
				}
			}
			lineup.Picks = filteredPicks
			lineup.TotalSpent = recomputedSpent
		}
	}

	picks := make([]dto.FantasyLineupPickResponse, 0, len(lineup.Picks))
	for _, p := range lineup.Picks {
		item := dto.FantasyLineupPickResponse{
			Slot:          string(p.Slot),
			PlayerID:      p.PlayerID,
			PurchasePrice: p.PurchasePrice,
			CurrentPrice:  p.PurchasePrice,
			Points:        p.Points,
		}
		if p.Player != nil {
			item.PlayerName = p.Player.Name
			item.PlayerImage = p.Player.Image
			item.Position = p.Player.Position
			item.Gender = domain.NormalizeGender(p.Player.Gender)
			item.TeamID = p.Player.TeamID
			item.PlayerStatus = p.Player.Status
			item.IsReserve = p.Player.IsReserve
			if p.Player.Team != nil {
				item.TeamName = p.Player.Team.Name
				item.TeamShortName = p.Player.Team.ShortName
				item.TeamLogo = p.Player.Team.Logo
			}
			teamActive, isEligible := domain.PickEligibility(p.Player)
			item.TeamActive = &teamActive
			item.IsEligible = &isEligible
		}
		picks = append(picks, item)
	}

	// A PARTIAL sheet is the manager's own unsaved-to-live work, so it is
	// returned as it stands — hiding it behind a rollover would lose the picks
	// they made. What it does not get is a claim to score: that is Published.
	//
	// A stored PARTIAL can still be a finished fourteen the manager simply has
	// not published yet, so completeness is read from the picks, not the status.
	published := lineup.Status != domain.LineupPartial
	complete := len(lineup.Picks) == len(domain.AllValidSlots)
	blocking := ""
	if !complete {
		if isRollover && picksBeforeOwnershipFilter != len(lineup.Picks) {
			// lockAndRollOver requires all 14 prior picks to still be owned before
			// it will clone a rollover lineup at all (see that function) — a squad
			// missing even one sold player never gets cloned and scores zero. This
			// preview must say so plainly, not just "13 of 14 slots filled", or the
			// manager has no reason to think their "rolled over" squad won't score.
			sold := picksBeforeOwnershipFilter - len(lineup.Picks)
			blocking = fmt.Sprintf(
				"Your rolled-over squad is missing %d sold player(s) — submit a complete 14-player lineup before the deadline or this gameweek will score zero",
				sold,
			)
		} else {
			blocking = fmt.Sprintf("%d of %d slots filled", len(lineup.Picks), len(domain.AllValidSlots))
		}
	}

	return &dto.FantasyLineupResponse{
		ID:             lineup.ID,
		TeamID:         team.ID,
		TeamName:       team.Name,
		GameweekID:     gameweekID,
		TotalSpent:     lineup.TotalSpent,
		Remaining:      budget - lineup.TotalSpent,
		Points:         lineup.Points,
		Status:         string(lineup.Status),
		IsRollover:     isRollover,
		Complete:       complete,
		Published:      published,
		BlockingReason: blocking,
		Picks:          picks,
	}, nil
}

// previewRollover turns the previous gameweek's lineup into a preview of what
// will roll over into gw. The lineup it is handed belongs to an earlier
// gameweek, so its LOCKED status and its points are that gameweek's, not this
// one's: shown as they are, a gameweek still open for changes reads as locked
// and already carries last week's score. The preview is therefore a draft with
// nothing scored until the gameweek actually locks.
func previewRollover(l *domain.FantasyLineup, gw *domain.FantasyGameweek) {
	if l == nil || gw == nil {
		return
	}
	l.Points = 0
	for i := range l.Picks {
		l.Picks[i].Points = 0
	}
	if gw.Status == domain.GameweekScheduled {
		l.Status = domain.LineupDraft
	}
}

func (s *FantasyService) GetTeamLineup(ctx context.Context, requestingUserID, teamID, gameweekID string) (*dto.FantasyTeamLineupDetailResponse, error) {
	team, err := s.repo.GetTeamByID(ctx, teamID)
	if err != nil {
		return nil, err
	}
	if team == nil {
		return nil, fmt.Errorf("team not found")
	}

	gw, err := s.repo.GetGameweekByID(ctx, gameweekID)
	if err != nil {
		return nil, err
	}
	if gw == nil {
		return nil, ErrGameweekNotFound
	}

	resp := &dto.FantasyTeamLineupDetailResponse{
		TeamID:         team.ID,
		TeamName:       team.Name,
		ManagerName:    team.ManagerName,
		SeasonID:       team.SeasonID,
		GameweekID:     gw.ID,
		GameweekNumber: gw.Number,
		GameweekStatus: string(gw.Status),
		DeadlinePassed: gw.Status != domain.GameweekScheduled,
		Picks:          make([]dto.FantasyLineupPickResponse, 0),
	}

	lineup, err := s.repo.GetLineup(ctx, team.ID, gw.ID)
	if err != nil {
		return nil, err
	}

	isRollover := false
	if lineup == nil {
		prior, err := s.repo.GetLatestPriorLockedLineup(ctx, team.ID, gw.Number)
		if err != nil {
			return nil, err
		}
		if prior == nil {
			// Fallback: Check if the team has any saved lineup across the season
			prior, _ = s.repo.GetLatestPriorLockedLineup(ctx, team.ID, 9999)
		}
		if prior != nil {
			lineup = prior
			isRollover = true
			previewRollover(lineup, gw)
		}
	}

	if lineup == nil {
		return resp, nil
	}

	if s.squadRepo != nil && gw.Status != domain.GameweekFinalized {
		ownedSquad, err := s.squadRepo.ListSquad(ctx, team.ID, "")
		if err != nil {
			log.Printf("[ERROR] GetTeamLineup: list squad for team %s to filter sold players: %v", team.ID, err)
		} else {
			ownedMap := make(map[string]bool, len(ownedSquad))
			for _, sp := range ownedSquad {
				ownedMap[sp.PlayerID] = true
			}
			filteredPicks := make([]domain.FantasyLineupPick, 0, len(lineup.Picks))
			var recomputedSpent float64
			for _, p := range lineup.Picks {
				if ownedMap[p.PlayerID] {
					filteredPicks = append(filteredPicks, p)
					recomputedSpent += p.PurchasePrice
				}
			}
			lineup.Picks = filteredPicks
			lineup.TotalSpent = recomputedSpent
		}
	}

	resp.Points = lineup.Points
	resp.TotalSpent = lineup.TotalSpent
	resp.IsRollover = isRollover

	for _, p := range lineup.Picks {
		item := dto.FantasyLineupPickResponse{
			Slot:          string(p.Slot),
			PlayerID:      p.PlayerID,
			PurchasePrice: p.PurchasePrice,
			CurrentPrice:  p.PurchasePrice,
			Points:        p.Points,
		}
		if p.Player != nil {
			item.PlayerName = p.Player.Name
			item.PlayerImage = p.Player.Image
			item.Position = p.Player.Position
			item.Gender = domain.NormalizeGender(p.Player.Gender)
			item.TeamID = p.Player.TeamID
			item.PlayerStatus = p.Player.Status
			item.IsReserve = p.Player.IsReserve
			if p.Player.Team != nil {
				item.TeamName = p.Player.Team.Name
				item.TeamShortName = p.Player.Team.ShortName
				item.TeamLogo = p.Player.Team.Logo
			}
			teamActive, isEligible := domain.PickEligibility(p.Player)
			item.TeamActive = &teamActive
			item.IsEligible = &isEligible
		}
		resp.Picks = append(resp.Picks, item)
	}

	return resp, nil
}

func (s *FantasyService) GetGameweekReport(ctx context.Context, seasonID, gameweekID string) (*dto.GameweekReportResponse, error) {
	return s.repo.GetGameweekAnalytics(ctx, seasonID, gameweekID)
}

// GetMyPointsHistory is a manager's own gameweek-by-gameweek score history for
// a season. nil, nil means the manager never entered this season — same shape
// as GetMyLineup, so the handler can tell "never played" apart from a real error.
func (s *FantasyService) GetMyPointsHistory(ctx context.Context, userID, seasonID string) (*dto.TeamPointsHistoryResponse, error) {
	team, err := s.repo.GetTeamByUserAndSeason(ctx, userID, seasonID)
	if err != nil {
		return nil, err
	}
	if team == nil {
		return nil, nil
	}

	history, err := s.repo.GetTeamPointsHistory(ctx, seasonID, team.ID)
	if err != nil {
		return nil, err
	}

	return &dto.TeamPointsHistoryResponse{
		SeasonID: seasonID,
		TeamID:   team.ID,
		History:  history,
	}, nil
}

// ErrGameweekNotFound means the gameweek in the URL does not exist — a real
// 404, unlike a player simply having no stats recorded yet for one that does.
var ErrGameweekNotFound = errors.New("gameweek not found")

// GetPlayerBreakdown scores a player's gameweek directly from the official
// stat lines or from the saved gameweek points log. If the requested gameweek
// has no stats for this player yet, it falls back to the nearest gameweek in the
// season where the player recorded stats, and always returns the player's
// season-long total points and ownership percentage.
func (s *FantasyService) GetPlayerBreakdown(ctx context.Context, playerID, gameweekID string) (*dto.PlayerGWBreakdownResponse, error) {
	var gw *domain.FantasyGameweek
	// "current" is the frontend's sentinel for "no gameweek context yet" (see
	// FantasyPlayerModal); fantasy_gameweeks.id is a uuid column, so passing
	// that straight to GetGameweekByID fails the uuid cast with a real error
	// (not pgx.ErrNoRows) and would skip the fallback below entirely.
	if gameweekID != "" && gameweekID != "current" {
		var err error
		gw, err = s.repo.GetGameweekByID(ctx, gameweekID)
		if err != nil {
			return nil, err
		}
	}
	if gw == nil {
		// Fall back to current active season gameweek if specific id not found
		if activeSeason, sErr := s.repo.GetActiveSeason(ctx); sErr == nil && activeSeason != nil {
			if curGW, gErr := s.repo.GetCurrentGameweek(ctx, activeSeason.ID); gErr == nil && curGW != nil {
				gw = curGW
			}
		}
	}
	if gw == nil {
		return nil, ErrGameweekNotFound
	}

	name := playerID
	if s.playerRepo != nil {
		if player, err := s.playerRepo.GetPlayerByID(ctx, playerID); err == nil && player != nil {
			name = player.Name
		}
	}

	totalPoints, selectedByPct, _ := s.repo.GetPlayerFantasySummary(ctx, gw.SeasonID, playerID)

	// 1. Try to compute live stats directly from match day stats
	calc := domain.FantasyWeights{}
	var parts []domain.FantasyPointsBreakdown
	matchID := ""

	stats, err := s.repo.GetPlayerStatsByEventDay(ctx, gw.EventDayID, gw.SeasonID)
	if err == nil {
		for _, st := range stats {
			if st.PlayerID != playerID {
				continue
			}
			if matchID == "" {
				matchID = st.MatchID
			}
			parts = append(parts, calc.Calculate(st))
		}
	}

	// 2. If no live stats found for this gameweek, check stored fantasy_gw_points
	if len(parts) == 0 {
		if gwPoints, err := s.repo.GetPlayerGWPointsByGameweek(ctx, gw.ID, playerID); err == nil && gwPoints != nil {
			parts = append(parts, gwPoints.Breakdown)
			if matchID == "" {
				matchID = gwPoints.MatchID
			}
		}
	}

	// 3. If stats were found for this requested gameweek, return them
	if len(parts) > 0 {
		total := domain.SumBreakdowns(parts)
		return &dto.PlayerGWBreakdownResponse{
			PlayerID:       playerID,
			PlayerName:     name,
			MatchID:        matchID,
			MatchLabel:     fmt.Sprintf("Match Day %d", gw.Number),
			GameweekNumber: gw.Number,
			IsNearestWeek:  false,
			Points:         total.NetTotal,
			TotalPoints:    totalPoints,
			SelectedByPct:  selectedByPct,
			Breakdown:      total,
		}, nil
	}

	// 4. Fallback to nearest gameweek data in the season so breakdown is not empty
	nearest, nearestGWNum, err := s.repo.GetNearestPlayerBreakdown(ctx, gw.SeasonID, playerID, gw.Number)
	if err == nil && nearest != nil {
		return &dto.PlayerGWBreakdownResponse{
			PlayerID:       playerID,
			PlayerName:     name,
			MatchID:        nearest.MatchID,
			MatchLabel:     fmt.Sprintf("Match Day %d", nearestGWNum),
			GameweekNumber: nearestGWNum,
			IsNearestWeek:  true,
			Points:         nearest.Points,
			TotalPoints:    totalPoints,
			SelectedByPct:  selectedByPct,
			Breakdown:      nearest.Breakdown,
		}, nil
	}

	// 5. If player has no stats anywhere in the season yet, return empty breakdown
	// with season summary stats so the UI never displays '—' for Total Points or Ownership.
	return &dto.PlayerGWBreakdownResponse{
		PlayerID:       playerID,
		PlayerName:     name,
		MatchID:        matchID,
		MatchLabel:     fmt.Sprintf("Match Day %d", gw.Number),
		GameweekNumber: gw.Number,
		IsNearestWeek:  false,
		Points:         0,
		TotalPoints:    totalPoints,
		SelectedByPct:  selectedByPct,
		Breakdown:      domain.FantasyPointsBreakdown{},
	}, nil
}

func (s *FantasyService) GetPlayerPriceHistory(ctx context.Context, seasonID, playerID string) (*dto.PlayerPriceHistoryResponse, error) {
	if seasonID == "" {
		activeSeason, err := s.repo.GetActiveSeason(ctx)
		if err != nil {
			return nil, err
		}
		if activeSeason == nil {
			return nil, errors.New("no active fantasy season found")
		}
		seasonID = activeSeason.ID
	}

	return s.repo.GetPlayerPriceHistory(ctx, seasonID, playerID)
}

// ─── Scoring Engine ───────────────────────────────────────────────────────────

// ComputeGameweekScores scores every locked lineup for a gameweek from the
// official player_stats for that match day. It is idempotent: the points log is
// upserted, lineup and pick scores are overwritten, and season totals are
// rebuilt as a sum rather than incremented — so re-running after a stat
// correction produces the right standings instead of double-counting.
func (s *FantasyService) ComputeGameweekScores(ctx context.Context, gameweekID string) error {
	gw, err := s.repo.GetGameweekByID(ctx, gameweekID)
	if err != nil {
		return err
	}
	if gw == nil {
		return errors.New("gameweek not found")
	}

	stats, err := s.repo.GetPlayerStatsByEventDay(ctx, gw.EventDayID, gw.SeasonID)
	if err != nil {
		return fmt.Errorf("failed to get player stats for gameweek: %w", err)
	}

	// Score each player's match once, then fan the result out to the squads
	// that own them — the arithmetic doesn't depend on who picked whom.
	calc := domain.FantasyWeights{}
	type matchScore struct {
		matchID   string
		breakdown domain.FantasyPointsBreakdown
	}
	scoresByPlayer := make(map[string][]matchScore, len(stats))
	for _, st := range stats {
		b := calc.Calculate(st)
		scoresByPlayer[st.PlayerID] = append(scoresByPlayer[st.PlayerID], matchScore{
			matchID:   st.MatchID,
			breakdown: b,
		})
	}

	lineups, err := s.repo.GetLockedLineupsForGameweek(ctx, gameweekID)
	if err != nil {
		return fmt.Errorf("failed to load locked lineups: %w", err)
	}

	var pointsLog []domain.FantasyGWPoints
	for _, lineup := range lineups {
		var lineupTotal float64
		pickPoints := make(map[string]float64, len(lineup.Picks))

		for _, pick := range lineup.Picks {
			var playerTotal float64
			// The lineup lock snapshots All-Rounder status so a later position
			// edit can't retroactively change an already-scored gameweek; only
			// picks locked before that snapshot existed (nil) fall back to the
			// player's live position.
			var isAR bool
			if pick.IsAllrounderAtLock != nil {
				isAR = *pick.IsAllrounderAtLock
			} else {
				isAR = pick.Player != nil && domain.IsAllrounderPlayer(pick.Player.Position, pick.Player.SecondaryPosition)
			}
			for _, ms := range scoresByPlayer[pick.PlayerID] {
				pts, scopedBreakdown := ms.breakdown.ForSlot(pick.Slot, isAR)
				playerTotal += pts
				pointsLog = append(pointsLog, domain.FantasyGWPoints{
					TeamID:     lineup.TeamID,
					GameweekID: gw.ID,
					PlayerID:   pick.PlayerID,
					MatchID:    ms.matchID,
					Points:     pts,
					Breakdown:  scopedBreakdown,
				})
			}
			pickPoints[pick.PlayerID] = playerTotal
			lineupTotal += playerTotal
		}

		if err := s.repo.UpdateLineupPickPoints(ctx, lineup.ID, pickPoints); err != nil {
			return err
		}
		if err := s.repo.UpdateLineupPoints(ctx, lineup.ID, lineupTotal); err != nil {
			return err
		}
	}

	if err := s.repo.BulkUpsertGWPoints(ctx, pointsLog); err != nil {
		return err
	}

	return s.repo.RecalculateAllTeamTotalsInSeason(ctx, gw.SeasonID)
}

// ─── Response helpers ─────────────────────────────────────────────────────────

func seasonResponse(s *domain.FantasySeason) *dto.FantasySeasonResponse {
	return &dto.FantasySeasonResponse{
		ID:               s.ID,
		CompetitionID:    s.CompetitionID,
		Name:             s.Name,
		SquadSize:        s.SquadSize,
		Budget:           s.Budget,
		MinFemaleOffense: s.MinFemaleOffense,
		MinFemaleDefense: s.MinFemaleDefense,
		MaxPerClub:       s.MaxPerClub,
		LockMinsBefore:   s.LockMinsBefore,
		Status:           string(s.Status),
		CreatedAt:        s.CreatedAt.Format(time.RFC3339),
	}
}

func gameweekResponse(gw *domain.FantasyGameweek, kickoff *time.Time) *dto.GameweekResponse {
	res := &dto.GameweekResponse{
		ID:         gw.ID,
		SeasonID:   gw.SeasonID,
		Number:     gw.Number,
		EventDayID: gw.EventDayID,
		Deadline:   gw.Deadline.Format(time.RFC3339),
		Status:     string(gw.Status),
	}
	if kickoff != nil {
		res.FirstKickoff = kickoff.Format(time.RFC3339)
	}
	return res
}

func intOr(v *int, fallback int) int {
	if v == nil {
		return fallback
	}
	return *v
}

func floatOr(v *float64, fallback float64) float64 {
	if v == nil || *v <= 0 {
		return fallback
	}
	return *v
}

// assertOwned refuses a team sheet naming anyone the manager does not own.
//
// The squad is what the budget bought; the lineup only chooses which of them
// play. Without this a manager could field the whole league for free, and a
// player sold mid-gameweek could quietly reappear on the next team sheet.
func (s *FantasyService) assertOwned(ctx context.Context, teamID string, picks []domain.LineupCandidate) error {
	squad, err := s.squadRepo.ListSquad(ctx, teamID, "")
	if err != nil {
		return fmt.Errorf("failed to read your squad: %w", err)
	}

	owned := make(map[string]bool, len(squad))
	for _, p := range squad {
		owned[p.PlayerID] = true
	}

	// Named rather than counted: "3 players you do not own" sends a manager
	// hunting through fourteen slots to find which.
	var missing []string
	for _, p := range picks {
		if !owned[p.PlayerID] {
			name := p.Name
			if name == "" && s.playerRepo != nil {
				if pl, err := s.playerRepo.GetPlayerByID(ctx, p.PlayerID); err == nil && pl != nil && pl.Name != "" {
					name = pl.Name
				}
			}
			if name == "" {
				name = "an unowned player"
			}
			missing = append(missing, name)
		}
	}
	if len(missing) == 1 {
		return fmt.Errorf("%s is not in your squad — buy them before naming them in your lineup", missing[0])
	}
	if len(missing) > 1 {
		return fmt.Errorf("these players are not in your squad: %s — buy them before naming them in your lineup",
			strings.Join(missing, ", "))
	}
	return nil
}
