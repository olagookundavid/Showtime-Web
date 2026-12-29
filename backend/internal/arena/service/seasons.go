package service

import (
	"context"
	"strings"
	"time"

	"showtime-backend/internal/arena/domain"
	"showtime-backend/internal/arena/store"
)

// ---- seasons ---------------------------------------------------------------

type SeasonInput struct {
	Number   int    `json:"number"`
	Name     string `json:"name"`
	StartsOn string `json:"starts_on"`
	EndsOn   string `json:"ends_on"`
	// The weekly calendar: any number of kick-off slots, each a weekday and a
	// time. Left out, a new season plays Sundays at 20:00 and 20:30 and an edited
	// season keeps what it had.
	MatchSlots []domain.MatchSlot `json:"match_slots"`
	// MaxManagers is how many managers each club may have while this is the
	// current season, 1 to 10. Left out (0), a new season allows 4 and an
	// edited season keeps what it had.
	MaxManagers int `json:"max_managers"`
}

// validateMaxManagers checks the managers-per-club limit, falling back to
// current (or the default) when none was sent.
func validateMaxManagers(in SeasonInput, current int) (int, error) {
	if in.MaxManagers == 0 {
		if current == 0 {
			return domain.DefaultMaxManagers, nil
		}
		return current, nil
	}
	if in.MaxManagers < 1 || in.MaxManagers > domain.MaxManagersCap {
		return 0, badRequest("Allow 1 to %d managers per club.", domain.MaxManagersCap)
	}
	return in.MaxManagers, nil
}

// maxMatchSlots is only a guard against a runaway request, not a rule: nobody
// plans a week with this many.
const maxMatchSlots = 500

// validateSchedule checks the match slots and puts them in week order, falling
// back to current (or the default) when none were sent.
func validateSchedule(in SeasonInput, current []domain.MatchSlot) ([]domain.MatchSlot, error) {
	if in.MatchSlots == nil {
		if len(current) == 0 {
			return []domain.MatchSlot{{Day: 0, Time: "20:00"}, {Day: 0, Time: "20:30"}}, nil
		}
		return current, nil
	}
	if len(in.MatchSlots) > maxMatchSlots {
		return nil, badRequest("That is too many kick-off slots in one week.")
	}
	slots := make([]domain.MatchSlot, len(in.MatchSlots))
	for i, sl := range in.MatchSlots {
		slots[i] = domain.MatchSlot{Day: sl.Day, Time: strings.TrimSpace(sl.Time)}
	}
	if err := domain.CheckSlots(slots); err != nil {
		return nil, badRequest("%s", err.Error())
	}
	return domain.SortSlots(slots), nil
}

func validateSeason(in SeasonInput) (name string, starts, ends *string, err error) {
	name = cleanText(in.Name)
	if len(name) < 2 || len(name) > 60 {
		return "", nil, nil, badRequest("Give the season a name of 2 to 60 characters.")
	}
	if starts, err = parseDate(in.StartsOn); err != nil {
		return
	}
	if ends, err = parseDate(in.EndsOn); err != nil {
		return
	}
	if starts != nil && ends != nil && *ends < *starts {
		return "", nil, nil, badRequest("The season can't end before it starts.")
	}
	return name, starts, ends, nil
}

// sameDate reports whether two optional dates are the same; two unset dates are.
func sameDate(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func (s *Service) ListSeasons(ctx context.Context) ([]domain.Season, error) {
	out, err := s.store.ListSeasons(ctx)
	if err != nil {
		return nil, s.wrap(err, "seasons")
	}
	for i := range out {
		if out[i].Prizes, err = s.store.ListPrizes(ctx, out[i].ID); err != nil {
			return nil, s.wrap(err, "prizes")
		}
	}
	return out, nil
}

// SeasonWithDivisions is a season and its divisions.
func (s *Service) SeasonWithDivisions(ctx context.Context, id string) (*domain.Season, error) {
	season, err := s.store.GetSeason(ctx, id)
	if err != nil {
		return nil, s.wrap(err, "Season")
	}
	if season.Prizes, err = s.store.ListPrizes(ctx, id); err != nil {
		return nil, s.wrap(err, "prizes")
	}
	season.Divisions, err = s.store.ListDivisions(ctx, id)
	return season, s.wrap(err, "divisions")
}

func (s *Service) CreateSeason(ctx context.Context, in SeasonInput) (*domain.Season, error) {
	if in.Number < 1 || in.Number > 999 {
		return nil, badRequest("The season number must be between 1 and 999.")
	}
	name, starts, ends, err := validateSeason(in)
	if err != nil {
		return nil, err
	}
	sched, err := validateSchedule(in, nil)
	if err != nil {
		return nil, err
	}
	maxManagers, err := validateMaxManagers(in, 0)
	if err != nil {
		return nil, err
	}
	season, err := s.store.CreateSeason(ctx, in.Number, store.SeasonFields{
		Name: name, StartsOn: starts, EndsOn: ends, Slots: sched, MaxManagers: maxManagers,
	})
	if err != nil {
		return nil, s.wrap(err, "season")
	}
	season.Prizes = []domain.Prize{}
	return season, nil
}

func (s *Service) UpdateSeason(ctx context.Context, id string, in SeasonInput) (*domain.Season, error) {
	name, starts, ends, err := validateSeason(in)
	if err != nil {
		return nil, err
	}
	current, err := s.store.GetSeason(ctx, id)
	if err != nil {
		return nil, s.wrap(err, "Season")
	}
	sched, err := validateSchedule(in, current.MatchSlots)
	if err != nil {
		return nil, err
	}
	maxManagers, err := validateMaxManagers(in, current.MaxManagers)
	if err != nil {
		return nil, err
	}
	// Once a season is live its name, dates and manager limit are fixed; only the
	// schedule can still change.
	if current.Status != domain.SeasonSetup &&
		(name != current.Name || !sameDate(starts, current.StartsOn) || !sameDate(ends, current.EndsOn) || maxManagers != current.MaxManagers) {
		when := "has started"
		if current.Status == domain.SeasonCompleted {
			when = "is completed"
		}
		return nil, badRequest("This season %s, so its name, dates and managers per club can't be changed.", when)
	}
	season, err := s.store.UpdateSeason(ctx, id, store.SeasonFields{
		Name: name, StartsOn: starts, EndsOn: ends, Slots: sched, MaxManagers: maxManagers,
	})
	if err != nil {
		return nil, s.wrap(err, "Season")
	}
	season.Prizes, err = s.store.ListPrizes(ctx, id)
	return season, s.wrap(err, "prizes")
}

// allowedSeasonMoves is where a season's status may go next.
var allowedSeasonMoves = map[string][]string{
	domain.SeasonSetup:     {domain.SeasonActive},
	domain.SeasonActive:    {domain.SeasonPlayoffs, domain.SeasonCompleted},
	domain.SeasonPlayoffs:  {domain.SeasonActive, domain.SeasonCompleted},
	domain.SeasonCompleted: {},
}

// SetSeasonStatus moves a season along setup, active, playoffs, completed.
func (s *Service) SetSeasonStatus(ctx context.Context, id, to string) (*domain.Season, error) {
	err := s.store.InTx(ctx, func(tx *store.Store) error {
		season, err := tx.GetSeasonForUpdate(ctx, id)
		if err != nil {
			return err
		}
		ok := false
		for _, n := range allowedSeasonMoves[season.Status] {
			if n == to {
				ok = true
			}
		}
		if !ok {
			return badRequest("A season that is %s can't be moved to %s.", season.Status, to)
		}
		if season.Status == domain.SeasonSetup {
			divs, err := tx.ListDivisions(ctx, id)
			if err != nil {
				return err
			}
			hasLeague := false
			for _, d := range divs {
				if d.ClubCount >= 2 {
					hasLeague = true
				}
			}
			if !hasLeague {
				return badRequest("Add a division with at least 2 clubs before starting the season.")
			}
		}
		return tx.SetSeasonStatus(ctx, id, to)
	})
	if err != nil {
		return nil, s.wrap(err, "Season")
	}
	return s.SeasonWithDivisions(ctx, id)
}

// ---- prizes ----------------------------------------------------------------

const maxPrizes = 30

// PrizeInput is one prize in the list an organiser saves.
type PrizeInput struct {
	Label  string `json:"label"`
	Amount int64  `json:"amount"`
}

// PrizesInput replaces a season's prizes.
type PrizesInput struct {
	Currency string       `json:"currency"`
	Prizes   []PrizeInput `json:"prizes"`
}

// SetPrizes replaces a season's whole prize list, and the currency symbol shown
// with it. Only listed prizes appear on the public Tournament page.
func (s *Service) SetPrizes(ctx context.Context, id string, in PrizesInput) (*domain.Season, error) {
	currency := cleanText(in.Currency)
	if currency == "" {
		currency = "$"
	}
	if len([]rune(currency)) > 5 {
		return nil, badRequest("The currency symbol can be up to 5 characters.")
	}
	if len(in.Prizes) > maxPrizes {
		return nil, badRequest("Add up to %d prizes.", maxPrizes)
	}
	list := make([]store.PrizeInput, 0, len(in.Prizes))
	for _, p := range in.Prizes {
		label := cleanText(p.Label)
		if n := len([]rune(label)); n < 2 || n > 60 {
			return nil, badRequest("Give each prize a name of 2 to 60 characters.")
		}
		if p.Amount < 0 || p.Amount > 1_000_000_000_000 {
			return nil, badRequest("A prize amount can't be negative.")
		}
		list = append(list, store.PrizeInput{Label: label, Amount: p.Amount})
	}
	if _, err := s.store.GetSeason(ctx, id); err != nil {
		return nil, s.wrap(err, "Season")
	}
	if err := s.store.InTx(ctx, func(tx *store.Store) error { return tx.ReplacePrizes(ctx, id, currency, list) }); err != nil {
		return nil, s.wrap(err, "prizes")
	}
	return s.SeasonWithDivisions(ctx, id)
}

// ---- divisions -------------------------------------------------------------

type DivisionInput struct {
	Name         string `json:"name"`
	Description  string `json:"description"`
	PlayoffSpots int    `json:"playoff_spots"`
}

func validateDivision(in DivisionInput) (store.DivisionInput, error) {
	name := cleanText(in.Name)
	if len(name) < 2 || len(name) > 40 {
		return store.DivisionInput{}, badRequest("Give the division a name of 2 to 40 characters.")
	}
	if len(in.Description) > 90 {
		return store.DivisionInput{}, badRequest("Keep the description under 90 characters.")
	}
	if in.PlayoffSpots != 0 && in.PlayoffSpots != 2 && in.PlayoffSpots != 4 && in.PlayoffSpots != 7 {
		return store.DivisionInput{}, badRequest("Playoff places must be 0, 2, 4 or 7.")
	}
	return store.DivisionInput{Name: name, Description: cleanText(in.Description), PlayoffSpots: in.PlayoffSpots}, nil
}

func (s *Service) CreateDivision(ctx context.Context, seasonID string, in DivisionInput) (*domain.Division, error) {
	v, err := validateDivision(in)
	if err != nil {
		return nil, err
	}
	season, err := s.store.GetSeason(ctx, seasonID)
	if err != nil {
		return nil, s.wrap(err, "Season")
	}
	if season.Status == domain.SeasonCompleted {
		return nil, badRequest("A completed season can't get new divisions.")
	}
	d, err := s.store.CreateDivision(ctx, seasonID, v)
	return d, s.wrap(err, "division")
}

func (s *Service) UpdateDivision(ctx context.Context, id string, in DivisionInput) (*domain.Division, error) {
	v, err := validateDivision(in)
	if err != nil {
		return nil, err
	}
	d, err := s.store.UpdateDivision(ctx, id, v)
	return d, s.wrap(err, "Division")
}

func (s *Service) DeleteDivision(ctx context.Context, id string) error {
	d, err := s.store.GetDivision(ctx, id)
	if err != nil {
		return s.wrap(err, "Division")
	}
	if d.Locked {
		return conflict("This division has recorded results, so it can't be deleted.")
	}
	return s.wrap(s.store.DeleteDivision(ctx, id), "Division")
}

// SetDivisionClubs decides which clubs play in a division. It refuses anything
// that would disturb recorded results or already-made fixtures.
func (s *Service) SetDivisionClubs(ctx context.Context, divisionID string, clubIDs []string) (*domain.Division, error) {
	clubIDs = uniqueStrings(clubIDs)
	err := s.store.InTx(ctx, func(tx *store.Store) error {
		if err := tx.GetDivisionForUpdate(ctx, divisionID); err != nil {
			return err
		}
		d, err := tx.GetDivision(ctx, divisionID)
		if err != nil {
			return err
		}
		season, err := tx.GetSeason(ctx, d.SeasonID)
		if err != nil {
			return err
		}
		if season.Status == domain.SeasonCompleted {
			return badRequest("A completed season can't change its clubs.")
		}

		current := toSet(d.ClubIDs)
		wanted := toSet(clubIDs)
		if sameSet(current, wanted) {
			return nil
		}

		total, _, err := tx.CountMatches(ctx, divisionID, domain.StageLeague)
		if err != nil {
			return err
		}
		if total > 0 {
			return conflict("This division already has fixtures. Delete them (only possible before any result) to change its clubs.")
		}

		// Clubs coming from another division must not have results there.
		for _, id := range clubIDs {
			club, err := tx.GetClub(ctx, id, &d.SeasonID)
			if err != nil {
				return badRequest("One of the selected clubs doesn't exist.")
			}
			if club.Status != "active" {
				return badRequest("%s is archived and can't be added.", club.Name)
			}
			if club.HasPlayed && club.DivisionID != nil && *club.DivisionID != divisionID {
				return conflict("%s has already played this season, so it stays in %s.", club.Name, club.DivisionName)
			}
		}
		return tx.SetDivisionClubs(ctx, divisionID, d.SeasonID, clubIDs)
	})
	if err != nil {
		return nil, s.wrap(err, "Division")
	}
	d, err := s.store.GetDivision(ctx, divisionID)
	return d, s.wrap(err, "Division")
}

// ---- fixtures --------------------------------------------------------------

type FixtureRequest struct {
	// FirstDate is the earliest date the first matchweek may fall on (yyyy-mm-dd).
	FirstDate string `json:"first_date"`
	// Legs is 1 or 2; 2 (home and away) when omitted.
	Legs int `json:"legs"`
}

// PlannedFixture is a fixture as shown in a preview, with club names.
type PlannedFixture struct {
	Matchweek int            `json:"matchweek"`
	Home      domain.ClubRef `json:"home"`
	Away      domain.ClubRef `json:"away"`
	KickoffAt time.Time      `json:"kickoff_at"`
}

type FixturePlan struct {
	Division   domain.Division  `json:"division"`
	Matchweeks int              `json:"matchweeks"`
	Fixtures   []PlannedFixture `json:"fixtures"`
}

func (s *Service) planFixtures(ctx context.Context, tx *store.Store, divisionID string, req FixtureRequest) (*FixturePlan, []domain.Fixture, *domain.Division, error) {
	d, err := tx.GetDivision(ctx, divisionID)
	if err != nil {
		return nil, nil, nil, err
	}
	if d.ClubCount < 2 {
		return nil, nil, nil, badRequest("Add at least 2 clubs to %s before making fixtures.", d.Name)
	}
	total, _, err := tx.CountMatches(ctx, divisionID, domain.StageLeague)
	if err != nil {
		return nil, nil, nil, err
	}
	if total > 0 {
		return nil, nil, nil, conflict("%s already has fixtures. Delete them first to make new ones.", d.Name)
	}
	season, err := tx.GetSeason(ctx, d.SeasonID)
	if err != nil {
		return nil, nil, nil, err
	}
	if season.Status == domain.SeasonCompleted {
		return nil, nil, nil, badRequest("A completed season can't get fixtures.")
	}

	first := s.today()
	if req.FirstDate != "" {
		t, perr := time.Parse("2006-01-02", req.FirstDate)
		if perr != nil {
			return nil, nil, nil, badRequest("The first date must look like 2026-10-12.")
		}
		first = t
	} else if season.StartsOn != nil {
		if t, perr := time.Parse("2006-01-02", *season.StartsOn); perr == nil && t.After(first) {
			first = t
		}
	}
	legs := req.Legs
	if legs == 0 {
		legs = 2
	}

	refs, err := tx.DivisionClubRefs(ctx, divisionID)
	if err != nil {
		return nil, nil, nil, err
	}
	byID := map[string]domain.ClubRef{}
	ids := make([]string, 0, len(refs))
	for _, r := range refs {
		byID[r.ID] = r
		ids = append(ids, r.ID)
	}
	fx, gerr := domain.GenerateFixtures(domain.FixtureInput{
		ClubIDs: ids, FirstDate: first, Slots: d.MatchSlots, Legs: legs,
	})
	if gerr != nil {
		return nil, nil, nil, badRequest("%s", gerr.Error())
	}
	plan := &FixturePlan{Division: *d, Fixtures: make([]PlannedFixture, 0, len(fx))}
	for _, f := range fx {
		plan.Fixtures = append(plan.Fixtures, PlannedFixture{Matchweek: f.Matchweek, Home: byID[f.HomeClubID], Away: byID[f.AwayClubID], KickoffAt: f.KickoffAt})
		if f.Matchweek > plan.Matchweeks {
			plan.Matchweeks = f.Matchweek
		}
	}
	return plan, fx, d, nil
}

// PreviewFixtures shows what GenerateFixtures would create, changing nothing.
func (s *Service) PreviewFixtures(ctx context.Context, divisionID string, req FixtureRequest) (*FixturePlan, error) {
	plan, _, _, err := s.planFixtures(ctx, s.store, divisionID, req)
	if err != nil {
		return nil, s.wrap(err, "Division")
	}
	return plan, nil
}

// GenerateFixtures creates a division's league fixtures.
func (s *Service) GenerateFixtures(ctx context.Context, divisionID string, req FixtureRequest) (*FixturePlan, error) {
	var plan *FixturePlan
	err := s.store.InTx(ctx, func(tx *store.Store) error {
		if err := tx.GetDivisionForUpdate(ctx, divisionID); err != nil {
			return err
		}
		p, fx, d, err := s.planFixtures(ctx, tx, divisionID, req)
		if err != nil {
			return err
		}
		for _, f := range fx {
			h, a, ko := f.HomeClubID, f.AwayClubID, f.KickoffAt
			if _, err := tx.InsertMatch(ctx, store.NewMatch{
				SeasonID: d.SeasonID, DivisionID: divisionID, Stage: domain.StageLeague,
				Matchweek: f.Matchweek, HomeClubID: &h, AwayClubID: &a, KickoffAt: &ko,
			}); err != nil {
				return err
			}
		}
		plan = p
		return nil
	})
	if err != nil {
		return nil, s.wrap(err, "Division")
	}
	return plan, nil
}

// DeleteFixtures clears a division's matches, but only while none has a result.
func (s *Service) DeleteFixtures(ctx context.Context, divisionID string) error {
	return s.wrap(s.store.InTx(ctx, func(tx *store.Store) error {
		if err := tx.GetDivisionForUpdate(ctx, divisionID); err != nil {
			return err
		}
		d, err := tx.GetDivision(ctx, divisionID)
		if err != nil {
			return err
		}
		if d.Locked {
			return conflict("%s has recorded results, so its fixtures can't be deleted.", d.Name)
		}
		return tx.DeleteMatches(ctx, divisionID, "")
	}), "Division")
}

// RescheduleInput moves a match, or marks it postponed.
type RescheduleInput struct {
	KickoffAt *time.Time `json:"kickoff_at"`
	Postponed bool       `json:"postponed"`
}

func (s *Service) RescheduleMatch(ctx context.Context, matchID string, in RescheduleInput) (*domain.Match, error) {
	err := s.store.InTx(ctx, func(tx *store.Store) error {
		if err := tx.LockMatch(ctx, matchID); err != nil {
			return err
		}
		m, err := tx.GetMatch(ctx, matchID)
		if err != nil {
			return err
		}
		if m.Played() {
			return conflict("This match has a result, so it can't be rescheduled.")
		}
		status := domain.MatchScheduled
		if in.Postponed {
			status = domain.MatchPostponed
		}
		if in.KickoffAt == nil && !in.Postponed {
			return badRequest("Choose a new kick-off time, or mark the match postponed.")
		}
		ko := in.KickoffAt
		if ko == nil {
			ko = m.KickoffAt
		}
		return tx.SetSchedule(ctx, matchID, ko, status)
	})
	if err != nil {
		return nil, s.wrap(err, "Match")
	}
	m, err := s.store.GetMatch(ctx, matchID)
	return m, s.wrap(err, "Match")
}

// ---- small set helpers ------------------------------------------------------

func uniqueStrings(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, v := range in {
		v = strings.TrimSpace(v)
		if v != "" && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

func toSet(in []string) map[string]bool {
	m := make(map[string]bool, len(in))
	for _, v := range in {
		m[v] = true
	}
	return m
}

func sameSet(a, b map[string]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if !b[k] {
			return false
		}
	}
	return true
}
