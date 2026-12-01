package services

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"showtime-backend/internal/domain"
	"showtime-backend/internal/dto"
	"showtime-backend/internal/ports"
)

// ─── Fakes ────────────────────────────────────────────────────────────────────

// The repository interfaces are embedded rather than fully implemented, so a
// test only stubs the methods its path actually touches — anything else panics
// loudly instead of silently returning a zero value.

type fakeFantasyRepo struct {
	ports.IFantasyRepository

	season      *domain.FantasySeason
	liveSeason  *domain.FantasySeason
	enteredTeam *domain.FantasyTeam
	gameweeks   map[string]*domain.FantasyGameweek
	candidates  map[string]domain.LineupCandidate
	teams       []domain.FantasyTeam
	stats       []domain.PlayerStat

	// lineups is keyed "teamID|gameweekID"; priorLocked by teamID.
	lineups     map[string]*domain.FantasyLineup
	priorLocked map[string]*domain.FantasyLineup

	dueForLock     []domain.FantasyGameweek
	dueForFinalize []domain.FantasyGameweek
	openForReminders []domain.FantasyGameweek
	matchGW        map[string]*domain.FantasyGameweek
	activeMatchDays []domain.FantasyGameweek

	// reminderClaims mirrors the real fantasy_lineup_reminders table:
	// keyed "teamID|gameweekID", set once ClaimLineupReminder succeeds for it.
	reminderClaims map[string]bool

	// kickoffs is the first kickoff of each event day, keyed by event day id;
	// GetEventDayFirstKickoff answers nil for a day not listed (no fixtures).
	kickoffs map[string]*time.Time

	// currentGW is what GetCurrentGameweek answers — the match day in progress,
	// or nil when nothing is.
	currentGW *domain.FantasyGameweek

	// observed effects
	teamTotals   map[string]float64
	seasonStatus map[string]domain.FantasySeasonStatus
	gwStatus     map[string]domain.GameweekStatus
	clonedInto   []string
	lockedGWs    []string
	deletedGWs   []string
	savedLineup  *domain.FantasyLineup
	savedPicks   []domain.FantasyLineupPick
	pickPoints     map[string]map[string]float64
	pointsLogLen   int
	overrides      map[string]float64
	overridesErr   error
	upsertedPrices []domain.FantasyPlayerPrice
	pricingLines     []ports.PlayerPricingLine
	teamNameTaken    bool
	nearestBreakdown *domain.FantasyGWPoints
	nearestGWNum     int
	totalPoints      float64
	selectedByPct    float64
	pointsHistory    []dto.TeamPointsHistoryRow

	// pickPointsMu guards pickPoints for the one test (TestTriggerLiveScoreForMatch)
	// that reads it from the test goroutine while a background worker-pool
	// goroutine writes it via UpdateLineupPickPoints.
	pickPointsMu sync.Mutex
}

func (f *fakeFantasyRepo) getPickPoints(lineupID, playerID string) float64 {
	f.pickPointsMu.Lock()
	defer f.pickPointsMu.Unlock()
	return f.pickPoints[lineupID][playerID]
}

func newFakeRepo() *fakeFantasyRepo {
	return &fakeFantasyRepo{
		gameweeks:      map[string]*domain.FantasyGameweek{},
		candidates:     map[string]domain.LineupCandidate{},
		lineups:        map[string]*domain.FantasyLineup{},
		priorLocked:    map[string]*domain.FantasyLineup{},
		teamTotals:     map[string]float64{},
		seasonStatus:   map[string]domain.FantasySeasonStatus{},
		gwStatus:       map[string]domain.GameweekStatus{},
		pickPoints:     map[string]map[string]float64{},
		overrides:      map[string]float64{},
		upsertedPrices: []domain.FantasyPlayerPrice{},
		matchGW:        map[string]*domain.FantasyGameweek{},
	}
}

func lineupKey(teamID, gwID string) string { return teamID + "|" + gwID }

func (f *fakeFantasyRepo) GetSeasonByID(_ context.Context, _ string) (*domain.FantasySeason, error) {
	return f.season, nil
}

func (f *fakeFantasyRepo) GetActiveSeason(_ context.Context) (*domain.FantasySeason, error) {
	return f.liveSeason, nil
}

func (f *fakeFantasyRepo) UpdateSeasonStatus(_ context.Context, id string, st domain.FantasySeasonStatus) error {
	f.seasonStatus[id] = st
	return nil
}

func (f *fakeFantasyRepo) GetGameweekByID(_ context.Context, id string) (*domain.FantasyGameweek, error) {
	return f.gameweeks[id], nil
}

func (f *fakeFantasyRepo) DeleteGameweek(_ context.Context, id string) error {
	delete(f.gameweeks, id)
	f.deletedGWs = append(f.deletedGWs, id)
	return nil
}

func (f *fakeFantasyRepo) GetSeasonPricingLines(_ context.Context, _, _ string) ([]ports.PlayerPricingLine, error) {
	if f.pricingLines != nil {
		return f.pricingLines, nil
	}
	return nil, nil
}

func (f *fakeFantasyRepo) GetSeasonRatingLines(_ context.Context, _ string) ([]ports.PlayerRatingLine, error) {
	return nil, nil
}

func (f *fakeFantasyRepo) BulkUpsertPlayerPrices(_ context.Context, p []domain.FantasyPlayerPrice) error {
	f.upsertedPrices = append(f.upsertedPrices, p...)
	return nil
}

func (f *fakeFantasyRepo) GetOverriddenPrices(_ context.Context, _ string) (map[string]float64, error) {
	if f.overridesErr != nil {
		return nil, f.overridesErr
	}
	if f.overrides == nil {
		return map[string]float64{}, nil
	}
	return f.overrides, nil
}

func (f *fakeFantasyRepo) ListPlayerPricesForAdmin(_ context.Context, _ string, _, _, _, _ string, _, _ int) ([]dto.AdminPlayerPriceItem, int, error) {
	return nil, 0, nil
}

func (f *fakeFantasyRepo) OverridePlayerPrice(_ context.Context, _, playerID string, price *float64, reset bool) (*dto.AdminPlayerPriceItem, error) {
	if reset {
		delete(f.overrides, playerID)
		return &dto.AdminPlayerPriceItem{PlayerID: playerID, IsOverridden: false}, nil
	}
	if price != nil {
		f.overrides[playerID] = *price
		return &dto.AdminPlayerPriceItem{PlayerID: playerID, Price: *price, IsOverridden: true}, nil
	}
	return nil, nil
}

func (f *fakeFantasyRepo) GetLineupCandidates(_ context.Context, _, _ string, ids []string) (map[string]domain.LineupCandidate, error) {
	out := map[string]domain.LineupCandidate{}
	for _, id := range ids {
		if c, ok := f.candidates[id]; ok {
			out[id] = c
		}
	}
	return out, nil
}

func (f *fakeFantasyRepo) GetTeamByUserAndSeason(_ context.Context, _, _ string) (*domain.FantasyTeam, error) {
	return f.enteredTeam, nil
}

func (f *fakeFantasyRepo) GetTeamByID(_ context.Context, id string) (*domain.FantasyTeam, error) {
	if f.enteredTeam != nil && f.enteredTeam.ID == id {
		return f.enteredTeam, nil
	}
	return &domain.FantasyTeam{ID: id, UserID: "user-1", SeasonID: "season-1", Name: "Test Squad", ManagerName: "Test Manager"}, nil
}

func (f *fakeFantasyRepo) GetCurrentGameweek(_ context.Context, _ string) (*domain.FantasyGameweek, error) {
	return f.currentGW, nil
}

func (f *fakeFantasyRepo) GetTeamOverallRank(_ context.Context, _, _ string) (int, int, error) {
	return 1, 1, nil
}

func (f *fakeFantasyRepo) GetOrCreateTeam(_ context.Context, userID, seasonID, name string) (*domain.FantasyTeam, error) {
	if f.teamNameTaken {
		return nil, domain.ErrTeamNameTaken
	}
	return &domain.FantasyTeam{ID: "team-" + userID, UserID: userID, SeasonID: seasonID, Name: name}, nil
}

func (f *fakeFantasyRepo) SaveLineupDraft(_ context.Context, l *domain.FantasyLineup, picks []domain.FantasyLineupPick) error {
	l.ID = "lineup-1"
	f.savedLineup = l
	f.savedPicks = picks
	// The real repo upserts on (team_id, gameweek_id), so what was just saved
	// must be visible to the next GetLineup. SaveLineup relies on that to tell
	// an already-published lineup from a fresh one.
	stored := *l
	stored.Picks = picks
	f.lineups[lineupKey(l.TeamID, l.GameweekID)] = &stored
	return nil
}

func (f *fakeFantasyRepo) GetGameweeksDueForLock(_ context.Context) ([]domain.FantasyGameweek, error) {
	return f.dueForLock, nil
}

func (f *fakeFantasyRepo) GetGameweeksDueForFinalize(_ context.Context) ([]domain.FantasyGameweek, error) {
	return f.dueForFinalize, nil
}

func (f *fakeFantasyRepo) GetGameweeksOpenForReminders(_ context.Context) ([]domain.FantasyGameweek, error) {
	return f.openForReminders, nil
}

func (f *fakeFantasyRepo) GetEventDayFirstKickoff(_ context.Context, eventDayID string) (*time.Time, error) {
	return f.kickoffs[eventDayID], nil
}

func (f *fakeFantasyRepo) ClaimLineupReminder(_ context.Context, teamID, gwID string) (bool, error) {
	if f.reminderClaims == nil {
		f.reminderClaims = map[string]bool{}
	}
	key := teamID + "|" + gwID
	if f.reminderClaims[key] {
		return false, nil
	}
	f.reminderClaims[key] = true
	return true, nil
}

func (f *fakeFantasyRepo) GetActiveGameweekByMatchID(_ context.Context, matchID string) (*domain.FantasyGameweek, error) {
	if f.matchGW != nil {
		return f.matchGW[matchID], nil
	}
	return nil, nil
}

func (f *fakeFantasyRepo) GetActiveMatchDayGameweeks(_ context.Context) ([]domain.FantasyGameweek, error) {
	return f.activeMatchDays, nil
}

func (f *fakeFantasyRepo) LockLineupsForGameweek(_ context.Context, gwID string) error {
	f.lockedGWs = append(f.lockedGWs, gwID)
	for _, l := range f.lineups {
		if l.GameweekID == gwID && l.Status == domain.LineupDraft {
			l.Status = domain.LineupLocked
		}
	}
	return nil
}

func (f *fakeFantasyRepo) ListAllActiveTeamsInSeason(_ context.Context, _ string) ([]domain.FantasyTeam, error) {
	return f.teams, nil
}

func (f *fakeFantasyRepo) GetLineup(_ context.Context, teamID, gwID string) (*domain.FantasyLineup, error) {
	return f.lineups[lineupKey(teamID, gwID)], nil
}

func (f *fakeFantasyRepo) GetLatestPriorLockedLineup(_ context.Context, teamID string, _ int) (*domain.FantasyLineup, error) {
	return f.priorLocked[teamID], nil
}

func (f *fakeFantasyRepo) CloneLineupToGameweek(_ context.Context, src *domain.FantasyLineup, targetGW string) error {
	f.clonedInto = append(f.clonedInto, src.TeamID+"->"+targetGW)
	clone := *src
	clone.ID = "clone-" + src.TeamID + "-" + targetGW
	clone.GameweekID = targetGW
	clone.Status = domain.LineupLocked
	f.lineups[lineupKey(src.TeamID, targetGW)] = &clone
	return nil
}

func (f *fakeFantasyRepo) UpdateGameweekStatus(_ context.Context, id string, st domain.GameweekStatus) error {
	f.gwStatus[id] = st
	return nil
}

func (f *fakeFantasyRepo) GetPlayerStatsByEventDay(_ context.Context, _, _ string) ([]domain.PlayerStat, error) {
	return f.stats, nil
}

func (f *fakeFantasyRepo) GetPlayerGWPointsByGameweek(_ context.Context, _, _ string) (*domain.FantasyGWPoints, error) {
	return nil, nil
}

func (f *fakeFantasyRepo) GetNearestPlayerBreakdown(_ context.Context, _, _ string, _ int) (*domain.FantasyGWPoints, int, error) {
	return f.nearestBreakdown, f.nearestGWNum, nil
}

func (f *fakeFantasyRepo) GetPlayerFantasySummary(_ context.Context, _, _ string) (float64, float64, error) {
	return f.totalPoints, f.selectedByPct, nil
}

func (f *fakeFantasyRepo) GetLockedLineupsForGameweek(_ context.Context, gwID string) ([]domain.FantasyLineup, error) {
	var out []domain.FantasyLineup
	for _, l := range f.lineups {
		if l.GameweekID == gwID && l.Status == domain.LineupLocked {
			out = append(out, *l)
		}
	}
	return out, nil
}

func (f *fakeFantasyRepo) UpdateLineupPickPoints(_ context.Context, lineupID string, pts map[string]float64) error {
	f.pickPointsMu.Lock()
	f.pickPoints[lineupID] = pts
	f.pickPointsMu.Unlock()
	return nil
}

func (f *fakeFantasyRepo) UpdateLineupPoints(_ context.Context, lineupID string, points float64) error {
	for _, l := range f.lineups {
		if l.ID == lineupID {
			l.Points = points
		}
	}
	return nil
}

func (f *fakeFantasyRepo) BulkUpsertGWPoints(_ context.Context, pts []domain.FantasyGWPoints) error {
	f.pointsLogLen = len(pts)
	return nil
}

func (f *fakeFantasyRepo) GetGameweekAnalytics(_ context.Context, seasonID, gameweekID string) (*dto.GameweekReportResponse, error) {
	return &dto.GameweekReportResponse{
		SeasonID:       seasonID,
		GameweekID:     gameweekID,
		GameweekNumber: 1,
		GameweekStatus: "LOCKED",
		Summary: dto.GameweekSummaryStats{
			AveragePoints: 50.0,
			HighestPoints: 80.0,
			TotalManagers: 2,
		},
	}, nil
}

func (f *fakeFantasyRepo) GetTeamPointsHistory(_ context.Context, _, _ string) ([]dto.TeamPointsHistoryRow, error) {
	return f.pointsHistory, nil
}

// RecalculateAllTeamTotalsInSeason mirrors the production SQL: a team's total is
// the SUM of its locked lineups, never an increment. Modelling it faithfully is
// what lets the idempotency test below actually catch a regression to `+=`.
func (f *fakeFantasyRepo) RecalculateAllTeamTotalsInSeason(_ context.Context, _ string) error {
	totals := map[string]float64{}
	for _, l := range f.lineups {
		if l.Status == domain.LineupLocked {
			totals[l.TeamID] += l.Points
		}
	}
	f.teamTotals = totals
	return nil
}

type fakeLeagueRepo struct {
	ports.IFantasyLeagueRepository
	overall *domain.FantasyLeague
	added   int
}

func (f *fakeLeagueRepo) GetOverallLeague(_ context.Context, _ string) (*domain.FantasyLeague, error) {
	return f.overall, nil
}

func (f *fakeLeagueRepo) AddMember(_ context.Context, _ *domain.FantasyLeagueMember) error {
	f.added++
	return nil
}

// ─── Fixtures ─────────────────────────────────────────────────────────────────

func testSeason() *domain.FantasySeason {
	return &domain.FantasySeason{
		ID: "season-1", CompetitionID: "comp-1", Name: "Test Season",
		SquadSize: 14, Budget: 230, MinFemaleOffense: 3, MinFemaleDefense: 3,
		MaxPerClub: 3, LockMinsBefore: 15, Status: domain.FantasySeasonActive,
	}
}

func testGameweek() *domain.FantasyGameweek {
	return &domain.FantasyGameweek{
		ID: "gw-1", SeasonID: "season-1", Number: 1, EventDayID: "ed-1",
		Deadline: time.Now().Add(2 * time.Hour), Status: domain.GameweekScheduled,
	}
}

// validSquad builds a legal 14-man squad: a male and female QB, five receivers
// of whom two are female, a rusher and six defenders of whom three are female,
// spread across enough clubs to stay inside the per-club cap.
func validSquad() []domain.LineupCandidate {
	type seed struct {
		slot     domain.FantasySlot
		position string
		gender   string
	}
	seeds := []seed{
		{domain.SlotQBMale, "QB", "M"},
		{domain.SlotQBFemale, "QB", "F"},
		{domain.SlotRec1, "Receiver", "F"},
		{domain.SlotRec2, "Receiver", "F"},
		{domain.SlotRec3, "Receiver", "M"},
		{domain.SlotRec4, "Receiver", "M"},
		{domain.SlotRec5, "Receiver", "M"},
		{domain.SlotRusher, "Rusher", "F"},
		{domain.SlotDef1, "Defender", "F"},
		{domain.SlotDef2, "Defender", "F"},
		{domain.SlotDef3, "Defender", "M"},
		{domain.SlotDef4, "Defender", "M"},
		{domain.SlotDef5, "Defender", "M"},
		{domain.SlotDef6, "Defender", "M"},
	}

	squad := make([]domain.LineupCandidate, 0, len(seeds))
	for i, s := range seeds {
		squad = append(squad, domain.LineupCandidate{
			Slot:     s.slot,
			PlayerID: string(s.slot) + "-player",
			Name:     string(s.slot),
			Position: s.position,
			Gender:   s.gender,
			// Five clubs keeps every club at or under the max of 3.
			TeamID: []string{"club-a", "club-b", "club-c", "club-d", "club-e"}[i%5],
			Price:  10.00,
		})
	}
	return squad
}

// newServiceWith wires a service whose player pool is exactly the given squad.
func newServiceWith(squad []domain.LineupCandidate) (*fakeFantasyRepo, *fakeLeagueRepo, IFantasyService) {
	repo := newFakeRepo()
	repo.season = testSeason()
	gw := testGameweek()
	repo.gameweeks[gw.ID] = gw
	for _, c := range squad {
		repo.candidates[c.PlayerID] = c
	}
	repo.enteredTeam = &domain.FantasyTeam{ID: "team-user-1", UserID: "user-1", SeasonID: "season-1", Name: "Test XI"}
	leagues := &fakeLeagueRepo{overall: &domain.FantasyLeague{ID: "overall-1", Type: domain.LeagueTypeOverall}}
	// The manager owns the squad they are about to field. A lineup may only name
	// players its owner has bought, so a test that does not say who is owned is
	// testing a manager with an empty squad.
	squads := &fakeSquadRepo{owned: squad}
	return repo, leagues, NewFantasyService(repo, leagues, nil, nil, squads)
}

// fakeFantasyNotifier records every bell notification sent, so a test can
// assert who was told what.
type fakeFantasyNotifier struct {
	sent []struct{ userID, title, message, refType, refID string }
}

func (f *fakeFantasyNotifier) Send(_ context.Context, userID, _, title, message, refType string, refID *string) error {
	id := ""
	if refID != nil {
		id = *refID
	}
	f.sent = append(f.sent, struct{ userID, title, message, refType, refID string }{userID, title, message, refType, id})
	return nil
}
func (f *fakeFantasyNotifier) GetUserNotifications(context.Context, string, bool, int, int) (dto.PaginatedResult[dto.NotificationResponse], error) {
	return dto.PaginatedResult[dto.NotificationResponse]{}, nil
}
func (f *fakeFantasyNotifier) MarkAsRead(context.Context, string, string) error    { return nil }
func (f *fakeFantasyNotifier) MarkAllAsRead(context.Context, string) error         { return nil }
func (f *fakeFantasyNotifier) GetUnreadCount(context.Context, string) (int, error) { return 0, nil }

// fakeFantasyUsers resolves a userID to a deterministic name/email, mirroring
// fakeVoucherUsers/fakeWalletUsers in the other service test files.
type fakeFantasyUsers struct{}

func (fakeFantasyUsers) GetUserByID(_ context.Context, id string) (*domain.User, error) {
	return &domain.User{ID: id, FirstName: "Manager", FullName: "Manager " + id, Email: id + "@example.com"}, nil
}

// fakeFantasyEmail records every email sent. Unlike VoucherService, the
// reminder sends synchronously (no worker pool), so no WaitGroup is needed.
type fakeFantasyEmail struct {
	sent []struct{ to, subject, html string }
}

func (f *fakeFantasyEmail) SendEmail(to, subject, html string) error {
	f.sent = append(f.sent, struct{ to, subject, html string }{to, subject, html})
	return nil
}

// ownsPool builds a squad repo owning every player the fake repo knows about,
// for tests where ownership is not the subject.
func ownsPool(repo *fakeFantasyRepo) *fakeSquadRepo {
	owned := make([]domain.LineupCandidate, 0, len(repo.candidates))
	for _, c := range repo.candidates {
		owned = append(owned, c)
	}
	return &fakeSquadRepo{owned: owned}
}

// fakeSquadRepo reports a fixed set of owned players.
type fakeSquadRepo struct {
	owned []domain.LineupCandidate

	// marketPrice and marketClub are what GetMarketPlayer hands back for
	// whichever player a test is about to buy. Left at zero values, a buy
	// reads as "not on the market" — the same refusal every test before the
	// club cap relied on without needing to set these.
	marketPrice float64
	marketClub  string

	// bought and sold count the trades that actually reached the database, so a
	// test can tell "refused" from "went through and was undone".
	bought, sold int
}

func (f *fakeSquadRepo) ListSquad(_ context.Context, teamID, _ string) ([]domain.SquadPlayer, error) {
	out := make([]domain.SquadPlayer, 0, len(f.owned))
	for _, c := range f.owned {
		out = append(out, domain.SquadPlayer{
			TeamID: teamID, PlayerID: c.PlayerID, Name: c.Name,
			Position: c.Position, Gender: c.Gender, ClubID: c.TeamID,
			PurchasePrice: c.Price, CurrentPrice: c.Price,
		})
	}
	return out, nil
}

func (f *fakeSquadRepo) GetBank(context.Context, string) (float64, error) { return 0, nil }

func (f *fakeSquadRepo) GetMarketPlayer(context.Context, string, string) (float64, string, error) {
	return f.marketPrice, f.marketClub, nil
}

func (f *fakeSquadRepo) BuyPlayer(context.Context, string, string, float64) error {
	f.bought++
	return nil
}

func (f *fakeSquadRepo) SellPlayer(context.Context, string, string, string, float64, domain.LineupRules) (int, []domain.LineupSaleAdjustment, error) {
	f.sold++
	return 0, nil, nil
}

func (f *fakeSquadRepo) ConfirmTransfers(context.Context, string, string, []string, []string, map[string]domain.FantasySlot, domain.LineupRules) ([]domain.LineupSaleAdjustment, error) {
	return nil, nil
}

func saveRequest(squad []domain.LineupCandidate) dto.SaveLineupRequest {
	picks := make([]dto.LineupSlotItem, 0, len(squad))
	for _, c := range squad {
		picks = append(picks, dto.LineupSlotItem{PlayerID: c.PlayerID, Slot: c.Slot})
	}
	return dto.SaveLineupRequest{
		SeasonID: "season-1", GameweekID: "gw-1", TeamName: "Test XI", Picks: picks,
	}
}

// ─── Season activation ────────────────────────────────────────────────────────

// Players are served "the active season", so two live at once would silently
// hide one of them.
func TestActivateSeason(t *testing.T) {
	newSvc := func(target *domain.FantasySeason, live *domain.FantasySeason) (*fakeFantasyRepo, IFantasyService) {
		repo := newFakeRepo()
		repo.season = target
		repo.liveSeason = live
		return repo, NewFantasyService(repo, &fakeLeagueRepo{}, nil, nil, ownsPool(repo))
	}

	t.Run("releases a draft when nothing else is live", func(t *testing.T) {
		draft := &domain.FantasySeason{ID: "s1", Name: "Season 1", Status: domain.FantasySeasonDraft}
		repo, svc := newSvc(draft, nil)

		if err := svc.ActivateSeason(context.Background(), "s1"); err != nil {
			t.Fatalf("expected the draft to be released, got: %v", err)
		}
		if repo.seasonStatus["s1"] != domain.FantasySeasonActive {
			t.Errorf("expected the season to be ACTIVE, got %s", repo.seasonStatus["s1"])
		}
	})

	t.Run("refuses when another season is already live", func(t *testing.T) {
		draft := &domain.FantasySeason{ID: "s2", Name: "Season 2", Status: domain.FantasySeasonDraft}
		live := &domain.FantasySeason{ID: "s1", Name: "Season 1", Status: domain.FantasySeasonActive}
		repo, svc := newSvc(draft, live)

		err := svc.ActivateSeason(context.Background(), "s2")
		assertErrContains(t, err, "already live")
		if _, wrote := repo.seasonStatus["s2"]; wrote {
			t.Error("a refused activation must not change the season's status")
		}
	})

	t.Run("refuses to reopen a completed season", func(t *testing.T) {
		done := &domain.FantasySeason{ID: "s3", Name: "Old", Status: domain.FantasySeasonCompleted}
		_, svc := newSvc(done, nil)

		err := svc.ActivateSeason(context.Background(), "s3")
		assertErrContains(t, err, "cannot be reopened")
	})

	t.Run("is a no-op complaint when already live", func(t *testing.T) {
		live := &domain.FantasySeason{ID: "s4", Name: "Live", Status: domain.FantasySeasonActive}
		_, svc := newSvc(live, live)

		err := svc.ActivateSeason(context.Background(), "s4")
		assertErrContains(t, err, "already live")
	})
}

// ─── Season entry ─────────────────────────────────────────────────────────────

// Entering is the deliberate opt-in that replaced being signed up as a side
// effect of saving a squad.
func TestEnterSeason(t *testing.T) {
	t.Run("creates the manager's team", func(t *testing.T) {
		repo := newFakeRepo()
		repo.season = testSeason()
		svc := NewFantasyService(repo, &fakeLeagueRepo{}, nil, nil, ownsPool(repo))

		team, err := svc.EnterSeason(context.Background(), "user-1", "season-1",
			dto.EnterSeasonRequest{TeamName: "  Lagos Lions  "})
		if err != nil {
			t.Fatalf("entering failed: %v", err)
		}
		if team.Name != "Lagos Lions" {
			t.Errorf("expected the team name trimmed, got %q", team.Name)
		}
	})

	t.Run("refuses a season that is not live", func(t *testing.T) {
		repo := newFakeRepo()
		repo.season = testSeason()
		repo.season.Status = domain.FantasySeasonDraft
		svc := NewFantasyService(repo, &fakeLeagueRepo{}, nil, nil, ownsPool(repo))

		_, err := svc.EnterSeason(context.Background(), "user-1", "season-1",
			dto.EnterSeasonRequest{TeamName: "Lagos Lions"})
		assertErrContains(t, err, "not open for entry")
	})

	t.Run("entering does not join any league", func(t *testing.T) {
		repo := newFakeRepo()
		repo.season = testSeason()
		leagues := &fakeLeagueRepo{overall: &domain.FantasyLeague{ID: "overall-1", Type: domain.LeagueTypeOverall}}
		svc := NewFantasyService(repo, leagues, nil, nil, ownsPool(repo))

		if _, err := svc.EnterSeason(context.Background(), "user-1", "season-1",
			dto.EnterSeasonRequest{TeamName: "Lagos Lions"}); err != nil {
			t.Fatalf("entering failed: %v", err)
		}
		if leagues.added != 0 {
			t.Errorf("entering a season must not join a league, but joined %d", leagues.added)
		}
	})

	t.Run("rejects duplicate team name", func(t *testing.T) {
		repo := newFakeRepo()
		repo.season = testSeason()
		repo.teamNameTaken = true
		svc := NewFantasyService(repo, &fakeLeagueRepo{}, nil, nil, ownsPool(repo))

		_, err := svc.EnterSeason(context.Background(), "user-1", "season-1",
			dto.EnterSeasonRequest{TeamName: "Lagos Lions"})
		if !errors.Is(err, domain.ErrTeamNameTaken) {
			t.Errorf("expected ErrTeamNameTaken, got %v", err)
		}
	})
}

// ─── Lineup validation ────────────────────────────────────────────────────────

func TestLineupValidation(t *testing.T) {
	t.Run("accepts a legal squad", func(t *testing.T) {
		repo, leagues, svc := newServiceWith(validSquad())

		res, err := svc.SaveLineup(context.Background(), "user-1", saveRequest(validSquad()))
		if err != nil {
			t.Fatalf("expected a legal squad to save, got: %v", err)
		}
		if res.TotalSpent != 140 {
			t.Errorf("expected total spend 140.00, got %.2f", res.TotalSpent)
		}
		if res.Remaining != 90 {
			t.Errorf("expected 90.00 remaining of a 230.00 budget, got %.2f", res.Remaining)
		}
		if len(repo.savedPicks) != 14 {
			t.Errorf("expected 14 picks persisted, got %d", len(repo.savedPicks))
		}
		// Saving a squad must not sign the manager up to anything — joining a
		// league is always a separate, deliberate act.
		if leagues.added != 0 {
			t.Errorf("saving a lineup must not join any league, but joined %d", leagues.added)
		}
	})

	// A Center is scored with the Receiver formula, so it must be selectable in
	// a receiver slot — otherwise Centers are unpickable across the whole game.
	t.Run("accepts a Center in a receiver slot", func(t *testing.T) {
		squad := validSquad()
		for i := range squad {
			if squad[i].Slot == domain.SlotRec3 {
				squad[i].Position = "Center"
			}
		}
		_, _, svc := newServiceWith(squad)

		if _, err := svc.SaveLineup(context.Background(), "user-1", saveRequest(squad)); err != nil {
			t.Fatalf("expected a Center to be eligible for REC_3, got: %v", err)
		}
	})

	t.Run("rejects a Center in a defender slot", func(t *testing.T) {
		squad := validSquad()
		for i := range squad {
			if squad[i].Slot == domain.SlotDef1 {
				squad[i].Position = "Center"
			}
		}
		_, _, svc := newServiceWith(squad)

		_, err := svc.SaveLineup(context.Background(), "user-1", saveRequest(squad))
		assertErrContains(t, err, "that slot needs a Defender")
	})

	t.Run("rejects a wrong position for a slot", func(t *testing.T) {
		squad := validSquad()
		for i := range squad {
			if squad[i].Slot == domain.SlotRec1 {
				squad[i].Position = "Defender"
			}
		}
		_, _, svc := newServiceWith(squad)

		_, err := svc.SaveLineup(context.Background(), "user-1", saveRequest(squad))
		assertErrContains(t, err, "Receiver or Center")
	})

	t.Run("rejects a female QB in the male QB slot", func(t *testing.T) {
		squad := validSquad()
		for i := range squad {
			if squad[i].Slot == domain.SlotQBMale {
				squad[i].Gender = "F"
			}
		}
		_, _, svc := newServiceWith(squad)

		_, err := svc.SaveLineup(context.Background(), "user-1", saveRequest(squad))
		assertErrContains(t, err, "that slot needs a Male QB")
	})

	// Missing a quota no longer throws the sheet away. Thirteen good picks are
	// worth keeping, so the save succeeds as PARTIAL and the response carries
	// the reason it will not score. What must never happen is it becoming a
	// DRAFT, because DRAFT is what the deadline promotes into the scoring run.
	t.Run("keeps a sheet short of the offensive female quota, but never scores it", func(t *testing.T) {
		squad := validSquad()
		for i := range squad {
			if squad[i].Slot == domain.SlotRec1 {
				squad[i].Gender = "M" // leaves only the female QB + REC_2
			}
		}
		repo, _, svc := newServiceWith(squad)

		res, err := svc.SaveLineup(context.Background(), "user-1", saveRequest(squad))
		if err != nil {
			t.Fatalf("expected the sheet to be saved, got: %v", err)
		}
		if res.Complete {
			t.Error("a sheet missing the offensive quota must not be marked complete")
		}
		if repo.savedLineup.Status != domain.LineupPartial {
			t.Errorf("stored status: got %s, want PARTIAL", repo.savedLineup.Status)
		}
		if !strings.Contains(res.BlockingReason, "offensive unit requires at least 3 female athletes") {
			t.Errorf("expected the reason to name the offensive quota, got %q", res.BlockingReason)
		}
	})

	t.Run("keeps a sheet short of the defensive female quota, but never scores it", func(t *testing.T) {
		squad := validSquad()
		for i := range squad {
			if squad[i].Slot == domain.SlotDef1 {
				squad[i].Gender = "M"
			}
		}
		repo, _, svc := newServiceWith(squad)

		res, err := svc.SaveLineup(context.Background(), "user-1", saveRequest(squad))
		if err != nil {
			t.Fatalf("expected the sheet to be saved, got: %v", err)
		}
		if res.Complete {
			t.Error("a sheet missing the defensive quota must not be marked complete")
		}
		if repo.savedLineup.Status != domain.LineupPartial {
			t.Errorf("stored status: got %s, want PARTIAL", repo.savedLineup.Status)
		}
		if !strings.Contains(res.BlockingReason, "defensive unit requires at least 3 female athletes") {
			t.Errorf("expected the reason to name the defensive quota, got %q", res.BlockingReason)
		}
	})

	t.Run("rejects too many players from one club", func(t *testing.T) {
		squad := validSquad()
		for i := range squad {
			squad[i].TeamID = "club-a"
		}
		_, _, svc := newServiceWith(squad)

		_, err := svc.SaveLineup(context.Background(), "user-1", saveRequest(squad))
		assertErrContains(t, err, "no more than 3 players")
	})

	// Budget is no longer a lineup rule. The money was spent when these players
	// were bought; a team sheet only decides which of the squad takes the field,
	// so an expensive lineup drawn from an owned squad is perfectly legal.
	t.Run("does not re-charge for players already owned", func(t *testing.T) {
		squad := validSquad()
		for i := range squad {
			squad[i].Price = 20.00 // far past any budget, and irrelevant here
		}
		_, _, svc := newServiceWith(squad)

		if _, err := svc.SaveLineup(context.Background(), "user-1", saveRequest(squad)); err != nil {
			t.Fatalf("a lineup of owned players must not be priced again, got: %v", err)
		}
	})

	// The rule that replaced it: you may only field what you own.
	t.Run("rejects a player who is not in the squad", func(t *testing.T) {
		squad := validSquad()
		repo, leagues, _ := newServiceWith(squad)

		// The manager owns everyone except the player in the first slot.
		svc := NewFantasyService(repo, leagues, nil, nil, &fakeSquadRepo{owned: squad[1:]})

		_, err := svc.SaveLineup(context.Background(), "user-1", saveRequest(squad))
		assertErrContains(t, err, "not in your squad")
	})

	t.Run("names every unowned player, not just a count", func(t *testing.T) {
		squad := validSquad()
		repo, leagues, _ := newServiceWith(squad)
		svc := NewFantasyService(repo, leagues, nil, nil, &fakeSquadRepo{owned: squad[2:]})

		_, err := svc.SaveLineup(context.Background(), "user-1", saveRequest(squad))
		if err == nil {
			t.Fatal("expected two unowned players to be rejected")
		}
		// A manager told "2 players you do not own" has to hunt through fourteen
		// slots to find which two.
		for _, missing := range squad[:2] {
			if !strings.Contains(err.Error(), missing.Name) {
				t.Errorf("expected %q to be named in %q", missing.Name, err.Error())
			}
		}
	})

	t.Run("rejects the same player in two slots", func(t *testing.T) {
		squad := validSquad()
		req := saveRequest(squad)
		req.Picks[3].PlayerID = req.Picks[2].PlayerID // REC_2 duplicates REC_1
		_, _, svc := newServiceWith(squad)

		_, err := svc.SaveLineup(context.Background(), "user-1", req)
		assertErrContains(t, err, "more than one slot")
	})

	t.Run("rejects a missing slot", func(t *testing.T) {
		squad := validSquad()
		req := saveRequest(squad)
		req.Picks[13].Slot = domain.SlotDef5 // DEF_6 never filled, DEF_5 twice
		_, _, svc := newServiceWith(squad)

		_, err := svc.SaveLineup(context.Background(), "user-1", req)
		assertErrContains(t, err, "duplicate slot")
	})

	// The squad builder saves after every pick, so a short squad is the normal
	// state of a sheet being built — it is stored, not refused, and it sits the
	// gameweek out until it is finished.
	t.Run("saves a short squad as PARTIAL rather than refusing it", func(t *testing.T) {
		squad := validSquad()
		req := saveRequest(squad)
		req.Picks = req.Picks[:13]
		repo, _, svc := newServiceWith(squad)

		res, err := svc.SaveLineup(context.Background(), "user-1", req)
		if err != nil {
			t.Fatalf("expected 13 picks to be saved, got: %v", err)
		}
		if res.Complete {
			t.Error("13 of 14 must not be marked complete")
		}
		if repo.savedLineup.Status != domain.LineupPartial {
			t.Errorf("stored status: got %s, want PARTIAL", repo.savedLineup.Status)
		}
		if !strings.Contains(res.BlockingReason, "13 of 14") {
			t.Errorf("expected the reason to say how many slots are filled, got %q", res.BlockingReason)
		}
	})

	t.Run("saves a single pick", func(t *testing.T) {
		squad := validSquad()
		req := saveRequest(squad)
		req.Picks = req.Picks[:1]
		repo, _, svc := newServiceWith(squad)

		if _, err := svc.SaveLineup(context.Background(), "user-1", req); err != nil {
			t.Fatalf("the very first pick must persist, got: %v", err)
		}
		if repo.savedLineup.Status != domain.LineupPartial {
			t.Errorf("stored status: got %s, want PARTIAL", repo.savedLineup.Status)
		}
	})

	// Finishing a squad is not the same as entering it. A manager who fills all
	// fourteen while browsing has a sheet ready to publish, not a live one —
	// scoring only begins when they say so.
	t.Run("a complete valid squad is ready to publish but not yet live", func(t *testing.T) {
		squad := validSquad()
		repo, _, svc := newServiceWith(squad)

		res, err := svc.SaveLineup(context.Background(), "user-1", saveRequest(squad))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !res.Complete {
			t.Error("a full valid sheet must be marked complete")
		}
		if res.Published {
			t.Error("completing a squad must not publish it on its own")
		}
		if res.BlockingReason != "" {
			t.Errorf("expected no blocking reason, got %q", res.BlockingReason)
		}
		if repo.savedLineup.Status != domain.LineupPartial {
			t.Errorf("stored status: got %s, want PARTIAL until published", repo.savedLineup.Status)
		}
	})

	// The other half of the contract: publishing must actually make it score.
	t.Run("publishing a complete valid squad makes it a scoreable DRAFT", func(t *testing.T) {
		squad := validSquad()
		repo, _, svc := newServiceWith(squad)

		req := saveRequest(squad)
		req.Publish = true
		res, err := svc.SaveLineup(context.Background(), "user-1", req)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !res.Published {
			t.Error("expected the lineup to be published")
		}
		if repo.savedLineup.Status != domain.LineupDraft {
			t.Errorf("stored status: got %s, want DRAFT", repo.savedLineup.Status)
		}
	})

	t.Run("publishing an unfinished squad does not make it score", func(t *testing.T) {
		squad := validSquad()
		req := saveRequest(squad)
		req.Picks = req.Picks[:10]
		req.Publish = true
		repo, _, svc := newServiceWith(squad)

		res, err := svc.SaveLineup(context.Background(), "user-1", req)
		if err != nil {
			t.Fatalf("expected the sheet to be saved, got: %v", err)
		}
		if res.Published {
			t.Error("an unfinished sheet must never publish, even when asked")
		}
		if repo.savedLineup.Status != domain.LineupPartial {
			t.Errorf("stored status: got %s, want PARTIAL", repo.savedLineup.Status)
		}
	})

	// Once live, a lineup stays live through ordinary edits — swapping a player
	// must not silently drop the manager out of the gameweek.
	t.Run("editing a published lineup keeps it published", func(t *testing.T) {
		squad := validSquad()
		repo, _, svc := newServiceWith(squad)

		req := saveRequest(squad)
		req.Publish = true
		if _, err := svc.SaveLineup(context.Background(), "user-1", req); err != nil {
			t.Fatalf("publish failed: %v", err)
		}
		// A later save with no publish flag — an autosave from the builder.
		res, err := svc.SaveLineup(context.Background(), "user-1", saveRequest(squad))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !res.Published {
			t.Error("an edit to a live lineup must not unpublish it")
		}
		if repo.savedLineup.Status != domain.LineupDraft {
			t.Errorf("stored status: got %s, want DRAFT", repo.savedLineup.Status)
		}
	})

	// The exception: an edit that leaves the sheet unfinished cannot stay live,
	// because there is nothing complete left to score.
	t.Run("editing a published lineup into an incomplete one drops it back", func(t *testing.T) {
		squad := validSquad()
		repo, _, svc := newServiceWith(squad)

		req := saveRequest(squad)
		req.Publish = true
		if _, err := svc.SaveLineup(context.Background(), "user-1", req); err != nil {
			t.Fatalf("publish failed: %v", err)
		}
		short := saveRequest(squad)
		short.Picks = short.Picks[:13]
		res, err := svc.SaveLineup(context.Background(), "user-1", short)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.Published {
			t.Error("a sheet with an empty slot cannot remain live")
		}
		if repo.savedLineup.Status != domain.LineupPartial {
			t.Errorf("stored status: got %s, want PARTIAL", repo.savedLineup.Status)
		}
	})

	t.Run("rejects an unknown player", func(t *testing.T) {
		squad := validSquad()
		req := saveRequest(squad)
		req.Picks[0].PlayerID = "ghost"
		_, _, svc := newServiceWith(squad)

		_, err := svc.SaveLineup(context.Background(), "user-1", req)
		assertErrContains(t, err, "not found")
	})

	t.Run("rejects an inactive player with meaningful name instead of raw UUID", func(t *testing.T) {
		squad := validSquad()
		req := saveRequest(squad)
		req.Picks[0].PlayerID = "inactive-p1"
		repo, leagues, _ := newServiceWith(squad)
		playerMock := &mockPlayerRepo{
			players: map[string]*domain.Player{
				"inactive-p1": {
					ID:     "inactive-p1",
					Name:   "Arenah",
					TeamID: "rebels-team",
					Team:   &domain.Team{ID: "rebels-team", Name: "Rebels", Status: "inactive"},
					Status: "active",
				},
			},
		}
		svc := NewFantasyService(repo, leagues, playerMock, nil, ownsPool(repo))

		_, err := svc.SaveLineup(context.Background(), "user-1", req)
		if err == nil {
			t.Fatal("expected error, got nil")
		}
		if strings.Contains(err.Error(), "inactive-p1") {
			t.Errorf("error must not contain raw UUID, got: %v", err)
		}
		assertErrContains(t, err, "Arenah")
		assertErrContains(t, err, "Rebels")
	})

	t.Run("rejects a submission after the deadline", func(t *testing.T) {
		repo, _, svc := newServiceWith(validSquad())
		repo.gameweeks["gw-1"].Deadline = time.Now().Add(-time.Minute)

		_, err := svc.SaveLineup(context.Background(), "user-1", saveRequest(validSquad()))
		assertErrContains(t, err, "deadline for this match day has passed")
	})

	t.Run("rejects a submission to a locked gameweek", func(t *testing.T) {
		repo, _, svc := newServiceWith(validSquad())
		repo.gameweeks["gw-1"].Status = domain.GameweekLocked

		_, err := svc.SaveLineup(context.Background(), "user-1", saveRequest(validSquad()))
		assertErrContains(t, err, "locked or finalized")
	})

	// The manager complained about being enrolled without choosing to be, so
	// entry is now a prerequisite rather than a side effect.
	t.Run("refuses a squad from someone who has not entered the season", func(t *testing.T) {
		repo, _, svc := newServiceWith(validSquad())
		repo.enteredTeam = nil

		_, err := svc.SaveLineup(context.Background(), "user-1", saveRequest(validSquad()))
		assertErrContains(t, err, "join this season before picking a squad")
	})

	t.Run("rejects a submission to an inactive season", func(t *testing.T) {
		repo, _, svc := newServiceWith(validSquad())
		repo.season.Status = domain.FantasySeasonDraft

		_, err := svc.SaveLineup(context.Background(), "user-1", saveRequest(validSquad()))
		assertErrContains(t, err, "not currently active")
	})

	t.Run("rejects renaming to a taken team name", func(t *testing.T) {
		repo, _, svc := newServiceWith(validSquad())
		repo.teamNameTaken = true

		req := saveRequest(validSquad())
		req.TeamName = "Already Taken FC"

		_, err := svc.SaveLineup(context.Background(), "user-1", req)
		if !errors.Is(err, domain.ErrTeamNameTaken) {
			t.Errorf("expected ErrTeamNameTaken, got %v", err)
		}
	})
}

// ─── Rollover ─────────────────────────────────────────────────────────────────

func TestLineupRollover(t *testing.T) {
	// gw2 is the match day being locked; each team is in a different state.
	setup := func() (*fakeFantasyRepo, IFantasyService) {
		repo := newFakeRepo()
		repo.season = testSeason()

		gw2 := &domain.FantasyGameweek{
			ID: "gw-2", SeasonID: "season-1", Number: 2, EventDayID: "ed-2",
			Deadline: time.Now().Add(-time.Minute), Status: domain.GameweekScheduled,
		}
		repo.gameweeks[gw2.ID] = gw2
		repo.dueForLock = []domain.FantasyGameweek{*gw2}

		repo.teams = []domain.FantasyTeam{
			{ID: "team-active", SeasonID: "season-1"},   // edited this week
			{ID: "team-forgot", SeasonID: "season-1"},   // set-and-forget
			{ID: "team-brandnew", SeasonID: "season-1"}, // never submitted anything
		}

		// The active manager submitted a fresh draft for gw2.
		repo.lineups[lineupKey("team-active", "gw-2")] = &domain.FantasyLineup{
			ID: "active-gw2", TeamID: "team-active", GameweekID: "gw-2",
			Status: domain.LineupDraft, TotalSpent: 140,
		}

		// The forgetful manager has a locked gw1 squad and nothing for gw2.
		prior := &domain.FantasyLineup{
			ID: "forgot-gw1", TeamID: "team-forgot", GameweekID: "gw-1",
			Status: domain.LineupLocked, TotalSpent: 140, Points: 12,
		}
		for _, c := range validSquad() {
			prior.Picks = append(prior.Picks, domain.FantasyLineupPick{
				PlayerID: c.PlayerID, Slot: c.Slot, PurchasePrice: c.Price,
			})
			repo.candidates[c.PlayerID] = c
		}
		repo.priorLocked["team-forgot"] = prior
		repo.lineups[lineupKey("team-forgot", "gw-1")] = prior

		return repo, NewFantasyService(repo, &fakeLeagueRepo{}, nil, nil, ownsPool(repo))
	}

	t.Run("locks a submitted draft without cloning it", func(t *testing.T) {
		repo, svc := setup()
		if err := svc.AutoLockGameweeks(context.Background()); err != nil {
			t.Fatalf("auto-lock failed: %v", err)
		}

		active := repo.lineups[lineupKey("team-active", "gw-2")]
		if active.Status != domain.LineupLocked {
			t.Errorf("expected the submitted draft to be locked, got %s", active.Status)
		}
		for _, c := range repo.clonedInto {
			if strings.HasPrefix(c, "team-active->") {
				t.Errorf("a team that submitted its own lineup must not be cloned into: %v", repo.clonedInto)
			}
		}
	})

	// The trap the partial-save feature introduces. Opening the builder and
	// picking one player now leaves a PARTIAL sheet behind. If that counted as
	// "they submitted a lineup", it would suppress the rollover of last week's
	// locked squad and the manager would score nothing — punished for browsing.
	t.Run("an unfinished sheet does not suppress the rollover", func(t *testing.T) {
		repo, svc := setup()
		repo.lineups[lineupKey("team-forgot", "gw-2")] = &domain.FantasyLineup{
			ID: "forgot-gw2-partial", TeamID: "team-forgot", GameweekID: "gw-2",
			Status: domain.LineupPartial, TotalSpent: 10,
			Picks: []domain.FantasyLineupPick{{PlayerID: "p1", Slot: domain.SlotQBMale, PurchasePrice: 10}},
		}

		if err := svc.AutoLockGameweeks(context.Background()); err != nil {
			t.Fatalf("auto-lock failed: %v", err)
		}

		var cloned bool
		for _, c := range repo.clonedInto {
			if strings.HasPrefix(c, "team-forgot->") {
				cloned = true
			}
		}
		if !cloned {
			t.Errorf("expected last week's squad to still roll over, cloned: %v", repo.clonedInto)
		}
	})

	t.Run("carries a set-and-forget squad forward", func(t *testing.T) {
		repo, svc := setup()
		if err := svc.AutoLockGameweeks(context.Background()); err != nil {
			t.Fatalf("auto-lock failed: %v", err)
		}

		rolled := repo.lineups[lineupKey("team-forgot", "gw-2")]
		if rolled == nil {
			t.Fatal("expected the previous locked squad to roll forward into gw-2")
		}
		if rolled.Status != domain.LineupLocked {
			t.Errorf("expected the rolled-over lineup to be locked, got %s", rolled.Status)
		}
		if len(rolled.Picks) != 14 {
			t.Errorf("expected all 14 picks carried forward, got %d", len(rolled.Picks))
		}
	})

	t.Run("leaves a team with no history alone", func(t *testing.T) {
		repo, svc := setup()
		if err := svc.AutoLockGameweeks(context.Background()); err != nil {
			t.Fatalf("auto-lock failed: %v", err)
		}

		if repo.lineups[lineupKey("team-brandnew", "gw-2")] != nil {
			t.Error("a team that never submitted a squad must not get a phantom lineup")
		}
	})

	t.Run("past gameweeks stay frozen", func(t *testing.T) {
		repo, svc := setup()
		if err := svc.AutoLockGameweeks(context.Background()); err != nil {
			t.Fatalf("auto-lock failed: %v", err)
		}

		gw1 := repo.lineups[lineupKey("team-forgot", "gw-1")]
		if gw1.Points != 12 || gw1.GameweekID != "gw-1" {
			t.Errorf("gw-1 must be immutable, got points=%.2f gw=%s", gw1.Points, gw1.GameweekID)
		}
	})

	t.Run("marks the gameweek locked", func(t *testing.T) {
		repo, svc := setup()
		if err := svc.AutoLockGameweeks(context.Background()); err != nil {
			t.Fatalf("auto-lock failed: %v", err)
		}

		if repo.gwStatus["gw-2"] != domain.GameweekLocked {
			t.Errorf("expected gw-2 to be LOCKED, got %s", repo.gwStatus["gw-2"])
		}
	})
}

func TestAutoFinalizeGameweeks(t *testing.T) {
	repo := newFakeRepo()
	repo.season = testSeason()
	gw := &domain.FantasyGameweek{
		ID: "gw-1", SeasonID: "season-1", Number: 1, EventDayID: "ed-1",
		Deadline: time.Now().Add(-2 * time.Hour), Status: domain.GameweekLocked,
	}
	repo.gameweeks[gw.ID] = gw
	repo.dueForFinalize = []domain.FantasyGameweek{*gw}

	squad := validSquad()
	lineup := &domain.FantasyLineup{
		ID: "lineup-1", TeamID: "team-1", GameweekID: "gw-1", Status: domain.LineupLocked,
	}
	for _, c := range squad {
		lineup.Picks = append(lineup.Picks, domain.FantasyLineupPick{PlayerID: c.PlayerID, Slot: c.Slot})
	}
	repo.lineups[lineupKey("team-1", "gw-1")] = lineup

	repo.stats = []domain.PlayerStat{{
		PlayerID: squad[2].PlayerID, MatchID: "match-1",
		Receptions: 5, ReceivingYards: 80, ReceivingTDs: 1,
	}}

	svc := NewFantasyService(repo, &fakeLeagueRepo{}, nil, nil, ownsPool(repo))

	if err := svc.AutoFinalizeGameweeks(context.Background()); err != nil {
		t.Fatalf("auto-finalize failed: %v", err)
	}

	if repo.gwStatus["gw-1"] != domain.GameweekFinalized {
		t.Errorf("expected gw-1 to be FINALIZED, got %s", repo.gwStatus["gw-1"])
	}

	// Verify points were recorded
	if points := repo.teamTotals["team-1"]; points < 5.24 || points > 5.26 {
		t.Errorf("expected 5.25 points after auto-finalize, got %.4f", points)
	}
}

func TestAutoScoreAndFinalizeMatchDays_WeekdaySkip(t *testing.T) {
	repo := newFakeRepo()
	repo.season = testSeason()
	// No active match days (weekday scenario)
	repo.activeMatchDays = nil

	svc := NewFantasyService(repo, &fakeLeagueRepo{}, nil, nil, ownsPool(repo))

	if err := svc.AutoScoreAndFinalizeMatchDays(context.Background()); err != nil {
		t.Fatalf("expected weekday check to succeed with 0 work, got: %v", err)
	}
	if len(repo.gwStatus) > 0 {
		t.Errorf("expected no gameweeks to be modified, got %v", repo.gwStatus)
	}
}

func TestTriggerLiveScoreForMatch(t *testing.T) {
	repo := newFakeRepo()
	repo.season = testSeason()
	gw := &domain.FantasyGameweek{
		ID: "gw-1", SeasonID: "season-1", Number: 1, EventDayID: "ed-1",
		Deadline: time.Now().Add(-time.Hour), Status: domain.GameweekLocked,
	}
	repo.gameweeks[gw.ID] = gw
	repo.matchGW["match-1"] = gw

	squad := validSquad()
	lineup := &domain.FantasyLineup{
		ID: "lineup-1", TeamID: "team-1", GameweekID: "gw-1", Status: domain.LineupLocked,
	}
	for _, c := range squad {
		lineup.Picks = append(lineup.Picks, domain.FantasyLineupPick{PlayerID: c.PlayerID, Slot: c.Slot})
	}
	repo.lineups[lineupKey("team-1", "gw-1")] = lineup

	repo.stats = []domain.PlayerStat{{
		PlayerID: squad[2].PlayerID, MatchID: "match-1",
		Receptions: 5, ReceivingYards: 80, ReceivingTDs: 1,
	}}

	svc := NewFantasyService(repo, &fakeLeagueRepo{}, nil, nil, ownsPool(repo))

	if err := svc.TriggerLiveScoreForMatch(context.Background(), "match-1"); err != nil {
		t.Fatalf("TriggerLiveScoreForMatch failed: %v", err)
	}

	// The scoring job runs asynchronously on the worker pool. Poll for it to
	// land instead of a fixed sleep, which would be flaky under CI load; both
	// this read and the job's write go through getPickPoints/pickPointsMu so
	// they can't race each other either.
	deadline := time.Now().Add(2 * time.Second)
	var got float64
	for {
		got = repo.getPickPoints("lineup-1", squad[2].PlayerID)
		if got >= 5.24 && got <= 5.26 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("expected the scoring player's pick to carry 5.25 points via live trigger, got %.4f", got)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// ─── Scoring ──────────────────────────────────────────────────────────────────

// A gameweek must be safely re-scorable: correcting a stat and finalising again
// has to restate the standings, not add a second helping of points.
func TestGameweekScoringIsIdempotent(t *testing.T) {
	repo := newFakeRepo()
	repo.season = testSeason()
	gw := &domain.FantasyGameweek{
		ID: "gw-1", SeasonID: "season-1", Number: 1, EventDayID: "ed-1",
		Deadline: time.Now().Add(-time.Hour), Status: domain.GameweekLocked,
	}
	repo.gameweeks[gw.ID] = gw

	squad := validSquad()
	lineup := &domain.FantasyLineup{
		ID: "lineup-1", TeamID: "team-1", GameweekID: "gw-1", Status: domain.LineupLocked,
	}
	for _, c := range squad {
		lineup.Picks = append(lineup.Picks, domain.FantasyLineupPick{PlayerID: c.PlayerID, Slot: c.Slot})
	}
	repo.lineups[lineupKey("team-1", "gw-1")] = lineup

	// One receiver: 5 catches (1.250) + 80 yds (2.000) + 1 TD (2.000) = 5.250
	repo.stats = []domain.PlayerStat{{
		PlayerID: squad[2].PlayerID, MatchID: "match-1",
		Receptions: 5, ReceivingYards: 80, ReceivingTDs: 1,
	}}

	svc := NewFantasyService(repo, &fakeLeagueRepo{}, nil, nil, ownsPool(repo))

	if err := svc.ComputeGameweekScores(context.Background(), "gw-1"); err != nil {
		t.Fatalf("first scoring run failed: %v", err)
	}
	first := repo.teamTotals["team-1"]
	if first < 5.24 || first > 5.26 {
		t.Fatalf("expected 5.25 points after scoring, got %.4f", first)
	}

	if err := svc.ComputeGameweekScores(context.Background(), "gw-1"); err != nil {
		t.Fatalf("second scoring run failed: %v", err)
	}
	if second := repo.teamTotals["team-1"]; second != first {
		t.Errorf("re-scoring must be idempotent: total went from %.4f to %.4f", first, second)
	}

	// The per-pick score must actually be written — the squad view reads it.
	if got := repo.pickPoints["lineup-1"][squad[2].PlayerID]; got < 5.24 || got > 5.26 {
		t.Errorf("expected the scoring player's pick to carry 5.25 points, got %.4f", got)
	}
	if got := repo.pickPoints["lineup-1"][squad[0].PlayerID]; got != 0 {
		t.Errorf("expected a player with no stats to score 0, got %.4f", got)
	}
}

// All-Rounders must score only the points of the unit they are fielded in:
// Offensive slots score only offensive stats, Defensive slots score only defensive stats.
// Standard players retain their full match score across all phases.
func TestComputeGameweekScores_AllrounderSlotScoring(t *testing.T) {
	repo := newFakeRepo()
	repo.season = testSeason()
	gw := &domain.FantasyGameweek{
		ID: "gw-1", SeasonID: "season-1", Number: 1, EventDayID: "ed-1",
		Deadline: time.Now().Add(-time.Hour), Status: domain.GameweekLocked,
	}
	repo.gameweeks[gw.ID] = gw

	arPlayer := &domain.Player{ID: "player-ar", Position: "All-Rounder"}
	normPlayer := &domain.Player{ID: "player-norm", Position: "Receiver"}

	// Team 1 places the All-Rounder in an Offensive slot (REC_1)
	lineup1 := &domain.FantasyLineup{
		ID: "lineup-1", TeamID: "team-1", GameweekID: "gw-1", Status: domain.LineupLocked,
		Picks: []domain.FantasyLineupPick{
			{PlayerID: arPlayer.ID, Slot: domain.SlotRec1, Player: arPlayer},
		},
	}
	repo.lineups[lineupKey("team-1", "gw-1")] = lineup1

	// Team 2 places the SAME All-Rounder in a Defensive slot (DEF_1)
	lineup2 := &domain.FantasyLineup{
		ID: "lineup-2", TeamID: "team-2", GameweekID: "gw-1", Status: domain.LineupLocked,
		Picks: []domain.FantasyLineupPick{
			{PlayerID: arPlayer.ID, Slot: domain.SlotDef1, Player: arPlayer},
		},
	}
	repo.lineups[lineupKey("team-2", "gw-1")] = lineup2

	// Team 3 places a regular Receiver in an Offensive slot (REC_1)
	lineup3 := &domain.FantasyLineup{
		ID: "lineup-3", TeamID: "team-3", GameweekID: "gw-1", Status: domain.LineupLocked,
		Picks: []domain.FantasyLineupPick{
			{PlayerID: normPlayer.ID, Slot: domain.SlotRec1, Player: normPlayer},
		},
	}
	repo.lineups[lineupKey("team-3", "gw-1")] = lineup3

	// Both players record identical match stats:
	// Offense: 5 rec (1.25) + 80 yds (2.0) + 1 TD (2.0) = 5.25 pts
	// Defense: 1 interception (4.0) = 4.0 pts
	// Full match total = 9.25 pts
	repo.stats = []domain.PlayerStat{
		{
			PlayerID: arPlayer.ID, MatchID: "match-1",
			Receptions: 5, ReceivingYards: 80, ReceivingTDs: 1,
			Interceptions: 1,
		},
		{
			PlayerID: normPlayer.ID, MatchID: "match-1",
			Receptions: 5, ReceivingYards: 80, ReceivingTDs: 1,
			Interceptions: 1,
		},
	}

	svc := NewFantasyService(repo, &fakeLeagueRepo{}, nil, nil, ownsPool(repo))

	if err := svc.ComputeGameweekScores(context.Background(), "gw-1"); err != nil {
		t.Fatalf("scoring failed: %v", err)
	}

	// 1. Team 1: All-Rounder in REC_1 should only earn offensive points (5.25)
	if got := repo.pickPoints["lineup-1"][arPlayer.ID]; got < 5.24 || got > 5.26 {
		t.Errorf("expected All-Rounder in REC_1 to score 5.25 offensive pts, got %.4f", got)
	}
	if got := repo.teamTotals["team-1"]; got < 5.24 || got > 5.26 {
		t.Errorf("expected Team 1 total to be 5.25, got %.4f", got)
	}

	// 2. Team 2: All-Rounder in DEF_1 should only earn defensive points (4.00)
	if got := repo.pickPoints["lineup-2"][arPlayer.ID]; got < 3.99 || got > 4.01 {
		t.Errorf("expected All-Rounder in DEF_1 to score 4.00 defensive pts, got %.4f", got)
	}
	if got := repo.teamTotals["team-2"]; got < 3.99 || got > 4.01 {
		t.Errorf("expected Team 2 total to be 4.00, got %.4f", got)
	}

	// 3. Team 3: Regular Receiver in REC_1 should receive full net points (9.25)
	if got := repo.pickPoints["lineup-3"][normPlayer.ID]; got < 9.24 || got > 9.26 {
		t.Errorf("expected normal player in REC_1 to score full match 9.25 pts, got %.4f", got)
	}
	if got := repo.teamTotals["team-3"]; got < 9.24 || got > 9.26 {
		t.Errorf("expected Team 3 total to be 9.25, got %.4f", got)
	}

	// 4. Scoring must be idempotent
	if err := svc.ComputeGameweekScores(context.Background(), "gw-1"); err != nil {
		t.Fatalf("rescore failed: %v", err)
	}
	if got := repo.teamTotals["team-1"]; got < 5.24 || got > 5.26 {
		t.Errorf("expected Team 1 total to stay 5.25 on rescore, got %.4f", got)
	}
	if got := repo.teamTotals["team-2"]; got < 3.99 || got > 4.01 {
		t.Errorf("expected Team 2 total to stay 4.00 on rescore, got %.4f", got)
	}
}

// A position edit made after a lineup is locked must not retroactively change
// an already-scored gameweek: scoring has to key off the All-Rounder snapshot
// taken at lock time (IsAllrounderAtLock), not the player's live position.
func TestComputeGameweekScores_UsesAllrounderSnapshotAtLock(t *testing.T) {
	repo := newFakeRepo()
	repo.season = testSeason()
	gw := &domain.FantasyGameweek{
		ID: "gw-1", SeasonID: "season-1", Number: 1, EventDayID: "ed-1",
		Deadline: time.Now().Add(-time.Hour), Status: domain.GameweekLocked,
	}
	repo.gameweeks[gw.ID] = gw

	// The player was an All-Rounder when the lineup locked (isAllrounderAtLock
	// = true), but their live position has since been edited to a plain
	// Receiver — simulating an admin correction made after this gameweek was
	// already finalized once.
	wasAR := true
	player := &domain.Player{ID: "player-1", Position: "Receiver"}
	lineup := &domain.FantasyLineup{
		ID: "lineup-1", TeamID: "team-1", GameweekID: "gw-1", Status: domain.LineupLocked,
		Picks: []domain.FantasyLineupPick{
			{PlayerID: player.ID, Slot: domain.SlotRec1, Player: player, IsAllrounderAtLock: &wasAR},
		},
	}
	repo.lineups[lineupKey("team-1", "gw-1")] = lineup

	// Offense: 5.25 pts, Defense: 4.00 pts (same stat line as the test above).
	repo.stats = []domain.PlayerStat{
		{
			PlayerID: player.ID, MatchID: "match-1",
			Receptions: 5, ReceivingYards: 80, ReceivingTDs: 1,
			Interceptions: 1,
		},
	}

	svc := NewFantasyService(repo, &fakeLeagueRepo{}, nil, nil, ownsPool(repo))

	if err := svc.ComputeGameweekScores(context.Background(), "gw-1"); err != nil {
		t.Fatalf("scoring failed: %v", err)
	}

	// Must still score as an All-Rounder in an offensive slot (5.25), not as a
	// plain Receiver's full match total (9.25) — the snapshot, not the live
	// position, decides this.
	if got := repo.pickPoints["lineup-1"][player.ID]; got < 5.24 || got > 5.26 {
		t.Errorf("expected snapshot-based All-Rounder scoring of 5.25, got %.4f (live-position scoring would give 9.25)", got)
	}
}

// ─── Deadline derivation ──────────────────────────────────────────────────────

func TestResolveDeadline(t *testing.T) {
	kickoff := time.Date(2026, 3, 14, 15, 0, 0, 0, time.UTC)

	t.Run("derives from first kickoff minus the lock window", func(t *testing.T) {
		got, err := resolveDeadline("", &kickoff, 15)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if want := kickoff.Add(-15 * time.Minute); !got.Equal(want) {
			t.Errorf("expected %s, got %s", want, got)
		}
	})

	t.Run("an explicit override wins", func(t *testing.T) {
		got, err := resolveDeadline("2026-03-14T12:00:00Z", &kickoff, 15)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if want := time.Date(2026, 3, 14, 12, 0, 0, 0, time.UTC); !got.Equal(want) {
			t.Errorf("expected %s, got %s", want, got)
		}
	})

	t.Run("rejects a malformed override", func(t *testing.T) {
		_, err := resolveDeadline("next tuesday", &kickoff, 15)
		assertErrContains(t, err, "RFC3339")
	})

	// Silently inventing a deadline is how a match day ends up locking at an
	// arbitrary time, so an event day with no fixtures must be refused.
	t.Run("refuses an event day with no fixtures", func(t *testing.T) {
		_, err := resolveDeadline("", nil, 15)
		assertErrContains(t, err, "no fixtures yet")
	})
}

func assertErrContains(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected an error containing %q, got nil", want)
	}
	if !strings.Contains(err.Error(), want) {
		t.Errorf("expected an error containing %q, got: %v", want, err)
	}
}

func TestOverridePlayerPrice_Validation(t *testing.T) {
	repo := newFakeRepo()
	svc := NewFantasyService(repo, &fakeLeagueRepo{}, nil, nil, ownsPool(repo))

	ctx := context.Background()

	t.Run("rejects a missing price", func(t *testing.T) {
		_, err := svc.OverridePlayerPrice(ctx, "s1", "p1", nil, false)
		assertErrContains(t, err, "a price must be specified")
	})

	// The band is an economy rule, not a model preference: below the floor a
	// squad can be padded with near-free players, above the ceiling one player
	// eats more of the 230.00 budget than a squad can carry.
	t.Run("rejects a price outside the floor-to-ceiling band", func(t *testing.T) {
		for _, bad := range []float64{-5.0, 0.0, domain.PriceFloor - 0.1, domain.PriceCeiling + 0.1, 50.0} {
			price := bad
			if _, err := svc.OverridePlayerPrice(ctx, "s1", "p1", &price, false); err == nil {
				t.Errorf("expected %.2f to be rejected as outside [%.1f, %.1f]", bad, domain.PriceFloor, domain.PriceCeiling)
			}
		}
	})

	t.Run("accepts a price anywhere inside the band, edges included", func(t *testing.T) {
		for _, ok := range []float64{domain.PriceFloor, 11.50, domain.PriceCeiling} {
			price := ok
			res, err := svc.OverridePlayerPrice(ctx, "s1", "p1", &price, false)
			if err != nil {
				t.Fatalf("unexpected error for %.2f: %v", ok, err)
			}
			if res.Price != ok || !res.IsOverridden {
				t.Errorf("expected price %.2f and is_overridden true, got %+v", ok, res)
			}
		}
	})

	t.Run("accepts reset without price", func(t *testing.T) {
		res, err := svc.OverridePlayerPrice(ctx, "s1", "p1", nil, true)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.IsOverridden {
			t.Errorf("expected is_overridden false, got %+v", res)
		}
	})
}

func TestRepriceSeason_PreservesOverrides(t *testing.T) {
	repo := newFakeRepo()
	repo.season = testSeason()
	repo.pricingLines = []ports.PlayerPricingLine{
		{PlayerID: "p-normal", Position: "QB", Games: 1},
		{PlayerID: "p-overridden", Position: "QB", Games: 1},
	}
	repo.overrides["p-overridden"] = 12.50

	svc := NewFantasyService(repo, &fakeLeagueRepo{}, nil, nil, ownsPool(repo))
	ctx := context.Background()

	err := svc.InitializePlayerPrices(ctx, repo.season.ID)
	if err != nil {
		t.Fatalf("unexpected error initializing prices: %v", err)
	}

	var foundOverridden, foundNormal bool
	for _, p := range repo.upsertedPrices {
		if p.PlayerID == "p-overridden" {
			foundOverridden = true
			if p.Price != 12.50 {
				t.Errorf("expected overridden price 12.50, got %f", p.Price)
			}
			if !p.IsOverridden {
				t.Errorf("expected is_overridden true")
			}
			if p.CalculatedPrice == nil {
				t.Errorf("expected calculated_price to be populated")
			}
		}
		if p.PlayerID == "p-normal" {
			foundNormal = true
			if p.IsOverridden {
				t.Errorf("expected normal player is_overridden false")
			}
		}
	}
	if !foundOverridden || !foundNormal {
		t.Errorf("expected both players in upsertedPrices, found overridden=%v normal=%v", foundOverridden, foundNormal)
	}
}

// A failure to read the overrides must abort the run. If it were swallowed the
// reprice would continue with an empty override map and quietly overwrite every
// admin-set price, leaving no record of what they were.
func TestRepriceSeason_AbortsWhenOverridesUnreadable(t *testing.T) {
	repo := newFakeRepo()
	repo.season = testSeason()
	repo.pricingLines = []ports.PlayerPricingLine{
		{PlayerID: "p-normal", Position: "QB", Games: 1},
	}
	repo.overridesErr = errors.New("connection reset by peer")

	svc := NewFantasyService(repo, &fakeLeagueRepo{}, nil, nil, ownsPool(repo))

	err := svc.InitializePlayerPrices(context.Background(), repo.season.ID)
	assertErrContains(t, err, "connection reset by peer")

	if len(repo.upsertedPrices) != 0 {
		t.Errorf("expected no prices written when overrides could not be read, got %d", len(repo.upsertedPrices))
	}
}

func TestDeleteGameweek_RejectsFinalized(t *testing.T) {
	repo := newFakeRepo()
	gw := testGameweek()
	gw.Status = domain.GameweekFinalized
	repo.gameweeks[gw.ID] = gw

	svc := NewFantasyService(repo, &fakeLeagueRepo{}, nil, nil, ownsPool(repo))

	err := svc.DeleteGameweek(context.Background(), gw.ID)
	if err == nil {
		t.Fatal("expected error deleting finalized gameweek, got nil")
	}
	assertErrContains(t, err, "cannot delete a finalized gameweek")

	if len(repo.deletedGWs) != 0 {
		t.Errorf("expected gameweek not to be deleted, got %v", repo.deletedGWs)
	}
}

func TestDeleteGameweek_SucceedsForUnfinalized(t *testing.T) {
	for _, st := range []domain.GameweekStatus{domain.GameweekScheduled, domain.GameweekLocked, domain.GameweekLive} {
		t.Run(string(st), func(t *testing.T) {
			repo := newFakeRepo()
			gw := testGameweek()
			gw.Status = st
			repo.gameweeks[gw.ID] = gw

			svc := NewFantasyService(repo, &fakeLeagueRepo{}, nil, nil, ownsPool(repo))

			err := svc.DeleteGameweek(context.Background(), gw.ID)
			if err != nil {
				t.Fatalf("unexpected error deleting gameweek: %v", err)
			}

			if len(repo.deletedGWs) != 1 || repo.deletedGWs[0] != gw.ID {
				t.Errorf("expected gameweek %s to be deleted, got %v", gw.ID, repo.deletedGWs)
			}
			if repo.gameweeks[gw.ID] != nil {
				t.Errorf("expected gameweek to be removed from map")
			}
		})
	}
}

func TestGetPlayerBreakdown_NearestWeekFallback(t *testing.T) {
	repo := newFakeRepo()
	gw := testGameweek()
	gw.Number = 2
	repo.gameweeks[gw.ID] = gw

	// Player has no live stats in GW 2, but has nearest stats in GW 1
	repo.stats = nil
	repo.totalPoints = 12.5
	repo.selectedByPct = 34.0
	repo.nearestGWNum = 1
	repo.nearestBreakdown = &domain.FantasyGWPoints{
		MatchID: "match-101",
		Points:  5.5,
		Breakdown: domain.FantasyPointsBreakdown{
			PassDeflectionsPts: 1.5,
			InterceptionsPts:   4.0,
			DefensiveTotal:     5.5,
			NetTotal:           5.5,
		},
	}

	svc := NewFantasyService(repo, &fakeLeagueRepo{}, nil, nil, ownsPool(repo))

	resp, err := svc.GetPlayerBreakdown(context.Background(), "player-1", gw.ID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp == nil {
		t.Fatal("expected breakdown response, got nil")
	}

	if !resp.IsNearestWeek {
		t.Errorf("expected IsNearestWeek to be true")
	}
	if resp.GameweekNumber != 1 {
		t.Errorf("expected GameweekNumber 1, got %d", resp.GameweekNumber)
	}
	if resp.Points != 5.5 {
		t.Errorf("expected Points 5.5, got %f", resp.Points)
	}
	if resp.TotalPoints != 12.5 {
		t.Errorf("expected TotalPoints 12.5, got %f", resp.TotalPoints)
	}
	if resp.SelectedByPct != 34.0 {
		t.Errorf("expected SelectedByPct 34.0, got %f", resp.SelectedByPct)
	}
	if resp.Breakdown.PassDeflectionsPts != 1.5 {
		t.Errorf("expected PassDeflectionsPts 1.5, got %f", resp.Breakdown.PassDeflectionsPts)
	}
}

func TestGetPlayerBreakdown_NoStatsReturnsSummary(t *testing.T) {
	repo := newFakeRepo()
	gw := testGameweek()
	gw.Number = 3
	repo.gameweeks[gw.ID] = gw

	repo.stats = nil
	repo.nearestBreakdown = nil
	repo.totalPoints = 0.0
	repo.selectedByPct = 5.0

	svc := NewFantasyService(repo, &fakeLeagueRepo{}, nil, nil, ownsPool(repo))

	resp, err := svc.GetPlayerBreakdown(context.Background(), "player-2", gw.ID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp == nil {
		t.Fatal("expected non-nil response even with no stats")
	}

	if resp.Points != 0 {
		t.Errorf("expected 0 points, got %f", resp.Points)
	}
	if resp.SelectedByPct != 5.0 {
		t.Errorf("expected SelectedByPct 5.0, got %f", resp.SelectedByPct)
	}
	if resp.IsNearestWeek {
		t.Errorf("expected IsNearestWeek to be false")
	}
}

func TestGetMyLineup_FiltersSoldPlayersFromRollover(t *testing.T) {
	repo := newFakeRepo()
	repo.season = testSeason()

	gw1 := testGameweek()
	gw1.ID = "gw-1"
	gw1.Number = 1
	gw1.Status = domain.GameweekFinalized

	gw2 := testGameweek()
	gw2.ID = "gw-2"
	gw2.Number = 2
	gw2.Status = domain.GameweekScheduled

	repo.gameweeks["gw-1"] = gw1
	repo.gameweeks["gw-2"] = gw2

	team := &domain.FantasyTeam{ID: "team-1", UserID: "user-1", SeasonID: "season-1", Name: "My Team"}
	repo.enteredTeam = team

	// Prior locked lineup had 2 players
	prior := &domain.FantasyLineup{
		ID: "lineup-1", TeamID: "team-1", GameweekID: "gw-1",
		Status: domain.LineupLocked, TotalSpent: 25,
		Picks: []domain.FantasyLineupPick{
			{PlayerID: "player-kept", Slot: domain.SlotQBMale, PurchasePrice: 15},
			{PlayerID: "player-sold", Slot: domain.SlotRec1, PurchasePrice: 10},
		},
	}
	repo.priorLocked["team-1"] = prior

	// Squad repo only owns player-kept (player-sold was sold)
	squadRepo := &fakeSquadRepo{
		owned: []domain.LineupCandidate{
			{PlayerID: "player-kept", Name: "Kept Player", Price: 15, Position: "QB", Gender: "M", TeamID: "club-1"},
		},
	}

	svc := NewFantasyService(repo, &fakeLeagueRepo{}, nil, nil, squadRepo)

	res, err := svc.GetMyLineup(context.Background(), "user-1", "season-1", "gw-2")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res == nil {
		t.Fatal("expected non-nil lineup response")
	}

	if !res.IsRollover {
		t.Errorf("expected IsRollover to be true")
	}

	if len(res.Picks) != 1 {
		t.Fatalf("expected 1 pick remaining after filtering sold player, got %d", len(res.Picks))
	}

	if res.Picks[0].PlayerID != "player-kept" {
		t.Errorf("expected pick to be player-kept, got %s", res.Picks[0].PlayerID)
	}

	if res.TotalSpent != 15 {
		t.Errorf("expected TotalSpent to be 15, got %f", res.TotalSpent)
	}

	// A rollover missing a sold player never actually gets cloned at lock time
	// (lockAndRollOver requires every prior pick to still be owned), so this
	// preview must say plainly that the gameweek will score zero rather than
	// the generic "N of 14 slots filled" a manager might read as harmless.
	if res.Complete {
		t.Errorf("expected Complete to be false for a rollover missing a sold player")
	}
	if !strings.Contains(res.BlockingReason, "score zero") {
		t.Errorf("expected BlockingReason to warn the gameweek will score zero, got %q", res.BlockingReason)
	}
}

// ─── RemindIncompleteLineups ───────────────────────────────────────────────────

// remindFixture builds one open gameweek and one team, ready for
// RemindIncompleteLineups. squad is the player pool the team is allowed to
// have bought (and the only players a lineup's picks may legally reference).
func remindFixture(squad []domain.LineupCandidate) (*fakeFantasyRepo, *domain.FantasyGameweek, *domain.FantasyTeam) {
	repo := newFakeRepo()
	repo.season = testSeason()
	gw := testGameweek()
	repo.gameweeks[gw.ID] = gw
	repo.openForReminders = []domain.FantasyGameweek{*gw}
	for _, c := range squad {
		repo.candidates[c.PlayerID] = c
	}
	team := &domain.FantasyTeam{ID: "team-user-1", UserID: "user-1", SeasonID: "season-1", Name: "Test XI"}
	repo.enteredTeam = team
	repo.teams = []domain.FantasyTeam{*team}
	return repo, gw, team
}

// picksFromSquad takes the first n players of squad as a lineup's picks.
func picksFromSquad(squad []domain.LineupCandidate, n int) []domain.FantasyLineupPick {
	picks := make([]domain.FantasyLineupPick, 0, n)
	for _, c := range squad[:n] {
		picks = append(picks, domain.FantasyLineupPick{PlayerID: c.PlayerID, Slot: c.Slot, PurchasePrice: c.Price})
	}
	return picks
}

func TestRemindIncompleteLineups(t *testing.T) {
	squad := validSquad()

	newSvc := func(repo *fakeFantasyRepo, notifier *fakeFantasyNotifier, mail *fakeFantasyEmail) *FantasyService {
		svc := NewFantasyService(repo, &fakeLeagueRepo{}, nil, nil, &fakeSquadRepo{owned: squad}).(*FantasyService)
		svc.WithNotificationService(notifier)
		if mail != nil {
			svc.WithEmail(mail).WithUsers(fakeFantasyUsers{})
		}
		return svc
	}

	t.Run("no lineup at all sends a generic reminder", func(t *testing.T) {
		repo, _, team := remindFixture(squad)
		notifier := &fakeFantasyNotifier{}
		mail := &fakeFantasyEmail{}
		svc := newSvc(repo, notifier, mail)

		if err := svc.RemindIncompleteLineups(context.Background()); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if len(notifier.sent) != 1 {
			t.Fatalf("expected 1 notification, got %d", len(notifier.sent))
		}
		if notifier.sent[0].userID != team.UserID {
			t.Errorf("expected notification for %s, got %s", team.UserID, notifier.sent[0].userID)
		}
		if !strings.Contains(notifier.sent[0].message, "have not set a lineup") {
			t.Errorf("expected a 'have not set a lineup' message, got %q", notifier.sent[0].message)
		}
		if len(mail.sent) != 1 || mail.sent[0].to != "user-1@example.com" {
			t.Errorf("expected 1 email to user-1@example.com, got %+v", mail.sent)
		}
	})

	t.Run("partial lineup reports slots filled", func(t *testing.T) {
		repo, gw, team := remindFixture(squad)
		repo.lineups[lineupKey(team.ID, gw.ID)] = &domain.FantasyLineup{
			ID: "lineup-1", TeamID: team.ID, GameweekID: gw.ID,
			Status: domain.LineupPartial, Picks: picksFromSquad(squad, 9),
		}
		notifier := &fakeFantasyNotifier{}
		svc := newSvc(repo, notifier, nil)

		if err := svc.RemindIncompleteLineups(context.Background()); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if len(notifier.sent) != 1 {
			t.Fatalf("expected 1 notification, got %d", len(notifier.sent))
		}
		if !strings.Contains(notifier.sent[0].message, "9 of 14 slots filled") {
			t.Errorf("expected the slots-filled reason, got %q", notifier.sent[0].message)
		}
	})

	t.Run("complete but never published still gets reminded", func(t *testing.T) {
		repo, gw, team := remindFixture(squad)
		repo.lineups[lineupKey(team.ID, gw.ID)] = &domain.FantasyLineup{
			ID: "lineup-1", TeamID: team.ID, GameweekID: gw.ID,
			Status: domain.LineupPartial, Picks: picksFromSquad(squad, 14),
		}
		notifier := &fakeFantasyNotifier{}
		svc := newSvc(repo, notifier, nil)

		if err := svc.RemindIncompleteLineups(context.Background()); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if len(notifier.sent) != 1 {
			t.Fatalf("expected 1 notification, got %d", len(notifier.sent))
		}
		if !strings.Contains(notifier.sent[0].message, "not published") {
			t.Errorf("expected a 'not published' message, got %q", notifier.sent[0].message)
		}
	})

	t.Run("complete and published lineup is left alone", func(t *testing.T) {
		repo, gw, team := remindFixture(squad)
		repo.lineups[lineupKey(team.ID, gw.ID)] = &domain.FantasyLineup{
			ID: "lineup-1", TeamID: team.ID, GameweekID: gw.ID,
			Status: domain.LineupDraft, Picks: picksFromSquad(squad, 14),
		}
		notifier := &fakeFantasyNotifier{}
		svc := newSvc(repo, notifier, nil)

		if err := svc.RemindIncompleteLineups(context.Background()); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(notifier.sent) != 0 {
			t.Fatalf("expected no notification for a complete, published lineup, got %+v", notifier.sent)
		}
	})

	t.Run("a team is only ever reminded once per gameweek", func(t *testing.T) {
		repo, _, _ := remindFixture(squad)
		notifier := &fakeFantasyNotifier{}
		svc := newSvc(repo, notifier, nil)

		if err := svc.RemindIncompleteLineups(context.Background()); err != nil {
			t.Fatalf("unexpected error on first run: %v", err)
		}
		if err := svc.RemindIncompleteLineups(context.Background()); err != nil {
			t.Fatalf("unexpected error on second run: %v", err)
		}
		if len(notifier.sent) != 1 {
			t.Fatalf("expected the second run to send nothing new, got %d total", len(notifier.sent))
		}
	})

	t.Run("only goes out in the last 24 hours before the deadline", func(t *testing.T) {
		for _, tc := range []struct {
			name     string
			deadline time.Duration
			want     int
		}{
			{"two days away is too early", 48 * time.Hour, 0},
			{"just over 24 hours away is too early", 25 * time.Hour, 0},
			{"just under 24 hours away goes out", 23 * time.Hour, 1},
			{"an hour away still goes out", time.Hour, 1},
		} {
			t.Run(tc.name, func(t *testing.T) {
				repo, gw, _ := remindFixture(squad)
				gw.Deadline = time.Now().Add(tc.deadline)
				repo.openForReminders = []domain.FantasyGameweek{*gw}
				notifier := &fakeFantasyNotifier{}
				mail := &fakeFantasyEmail{}
				svc := newSvc(repo, notifier, mail)

				if err := svc.RemindIncompleteLineups(context.Background()); err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if len(notifier.sent) != tc.want || len(mail.sent) != tc.want {
					t.Fatalf("got %d notifications and %d emails, want %d of each", len(notifier.sent), len(mail.sent), tc.want)
				}
			})
		}
	})

	t.Run("only the next game day is reminded, not the ones after it", func(t *testing.T) {
		repo, gw, _ := remindFixture(squad)
		// Two game days both inside 24 hours, and a third weeks away. Handed over
		// out of order on purpose: the soonest is still the one that counts.
		second := *gw
		second.ID, second.Number, second.EventDayID, second.Deadline = "gw-2", 2, "ed-2", time.Now().Add(20*time.Hour)
		third := *gw
		third.ID, third.Number, third.EventDayID, third.Deadline = "gw-3", 3, "ed-3", time.Now().Add(21*24*time.Hour)
		repo.openForReminders = []domain.FantasyGameweek{third, second, *gw} // gw closes in 2 hours
		for _, g := range []*domain.FantasyGameweek{&second, &third} {
			repo.gameweeks[g.ID] = g
		}
		kick := func(d time.Duration) *time.Time { k := time.Now().Add(d); return &k }
		repo.kickoffs = map[string]*time.Time{"ed-1": kick(3 * time.Hour), "ed-2": kick(21 * time.Hour)}
		notifier := &fakeFantasyNotifier{}
		svc := newSvc(repo, notifier, nil)

		// Run twice: the second run must not reach for the next game day either.
		for i := 0; i < 2; i++ {
			if err := svc.RemindIncompleteLineups(context.Background()); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		}
		if len(notifier.sent) != 1 {
			t.Fatalf("expected exactly one reminder, for the next game day only, got %d: %+v", len(notifier.sent), notifier.sent)
		}
		if got := notifier.sent[0].refID; got != gw.ID {
			t.Errorf("reminder was for gameweek %q, want the next one (%q)", got, gw.ID)
		}
	})

	t.Run("each season gets its own next game day", func(t *testing.T) {
		repo, gw, _ := remindFixture(squad)
		// Season 2's next game day is inside 24 hours too, and season 1 has a
		// later game day inside 24 hours as well, which must still be skipped.
		other := *gw
		other.ID, other.SeasonID, other.Deadline = "gw-other", "season-2", time.Now().Add(5*time.Hour)
		laterSameSeason := *gw
		laterSameSeason.ID, laterSameSeason.Number, laterSameSeason.Deadline = "gw-later", 2, time.Now().Add(22*time.Hour)
		repo.openForReminders = []domain.FantasyGameweek{*gw, other, laterSameSeason}
		repo.gameweeks[other.ID] = &other
		repo.gameweeks[laterSameSeason.ID] = &laterSameSeason
		notifier := &fakeFantasyNotifier{}
		svc := newSvc(repo, notifier, nil)

		if err := svc.RemindIncompleteLineups(context.Background()); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		// The fake hands the same team to every season, so each season's next game
		// day produces one reminder: gw-1 and gw-other, never gw-later.
		got := map[string]bool{}
		for _, n := range notifier.sent {
			got[n.refID] = true
		}
		if len(notifier.sent) != 2 || !got[gw.ID] || !got["gw-other"] || got["gw-later"] {
			t.Fatalf("expected reminders for %s and gw-other only, got %+v", gw.ID, notifier.sent)
		}
	})

	t.Run("the message names the game day and its date, in Lagos time", func(t *testing.T) {
		repo, gw, _ := remindFixture(squad)
		// 23:30 UTC on Saturday 12 December is 00:30 on Sunday 13 December in Lagos.
		kickoff := time.Date(2026, time.December, 12, 23, 30, 0, 0, time.UTC)
		repo.kickoffs = map[string]*time.Time{gw.EventDayID: &kickoff}
		notifier := &fakeFantasyNotifier{}
		mail := &fakeFantasyEmail{}
		svc := newSvc(repo, notifier, mail)

		if err := svc.RemindIncompleteLineups(context.Background()); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(notifier.sent) != 1 || len(mail.sent) != 1 {
			t.Fatalf("expected one notification and one email, got %d and %d", len(notifier.sent), len(mail.sent))
		}
		msg := notifier.sent[0].message
		if !strings.Contains(msg, "the game day on Sunday 13 December") {
			t.Errorf("message should name the game day and date, got %q", msg)
		}
		if strings.Contains(strings.ToLower(msg), "gameweek") {
			t.Errorf("message should not say gameweek, got %q", msg)
		}
		if !strings.Contains(mail.sent[0].html, "Game day: Sunday 13 December") {
			t.Errorf("email heading should name the game day, got %q", mail.sent[0].html)
		}
		if strings.Contains(strings.ToLower(mail.sent[0].html), "gameweek") {
			t.Errorf("email should not say gameweek")
		}
	})

	t.Run("no open gameweeks is a no-op", func(t *testing.T) {
		repo, _, _ := remindFixture(squad)
		repo.openForReminders = nil
		notifier := &fakeFantasyNotifier{}
		svc := newSvc(repo, notifier, nil)

		if err := svc.RemindIncompleteLineups(context.Background()); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(notifier.sent) != 0 {
			t.Fatalf("expected no notifications, got %+v", notifier.sent)
		}
	})

	t.Run("email and users left unwired: notification still sends, no panic", func(t *testing.T) {
		repo, _, _ := remindFixture(squad)
		notifier := &fakeFantasyNotifier{}
		svc := newSvc(repo, notifier, nil) // mail == nil: WithEmail/WithUsers never called

		if err := svc.RemindIncompleteLineups(context.Background()); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(notifier.sent) != 1 {
			t.Fatalf("expected 1 notification, got %d", len(notifier.sent))
		}
	})

	t.Run("notifService left unwired is a no-op, not a panic", func(t *testing.T) {
		repo, _, _ := remindFixture(squad)
		svc := NewFantasyService(repo, &fakeLeagueRepo{}, nil, nil, &fakeSquadRepo{owned: squad}).(*FantasyService)

		if err := svc.RemindIncompleteLineups(context.Background()); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}

