package service

import (
	"context"
	"net/http"
	"testing"

	"showtime-backend/internal/arena/domain"
	"showtime-backend/internal/arena/store"
	"showtime-backend/internal/arena/testdb"
)

// The season decides how many managers each club may have. Every manager and
// every open invite holds a seat; lowering the limit removes nobody.
func TestManagerLimit(t *testing.T) {
	curT = t
	pool := testdb.New(t)
	ctx := context.Background()
	svc := New(store.New(pool), &fakeMail{}, "https://site.example")

	// ---- the setting --------------------------------------------------------
	sea := must(svc.CreateSeason(ctx, SeasonInput{Number: 1, Name: "Season 01"}))
	if sea.MaxManagers != 1 {
		t.Fatalf("a new season allows one manager per club, got %d", sea.MaxManagers)
	}
	for _, n := range []int{-1, 11} {
		if _, err := svc.CreateSeason(ctx, SeasonInput{Number: 2, Name: "Bad", MaxManagers: n}); err == nil {
			t.Errorf("max managers %d should be refused", n)
		} else {
			status(t, err, http.StatusBadRequest, "bad max managers")
		}
	}
	sea = must(svc.UpdateSeason(ctx, sea.ID, SeasonInput{Name: "Season 01", MaxManagers: 2}))
	if sea.MaxManagers != 2 {
		t.Fatalf("edited limit: %d", sea.MaxManagers)
	}
	sea = must(svc.UpdateSeason(ctx, sea.ID, SeasonInput{Name: "Season 01"}))
	if sea.MaxManagers != 2 {
		t.Fatalf("an edit that leaves the limit out keeps it, got %d", sea.MaxManagers)
	}

	// ---- seats --------------------------------------------------------------
	div := must(svc.CreateDivision(ctx, sea.ID, DivisionInput{Name: "Premier", PlayoffSpots: 0}))
	club := must(svc.CreateClub(ctx, ClubInput{Name: "Alpha FC", Short: "AL", DivisionID: div.ID}))
	must(svc.CreateClub(ctx, ClubInput{Name: "Bravo FC", Short: "BR", DivisionID: div.ID}))
	one := newUser(t, pool, "one@example.com")
	two := newUser(t, pool, "two@example.com")
	three := newUser(t, pool, "three@example.com")

	must(svc.AddClubManager(ctx, club.ID, Invitee{UserID: one}, ""))
	c := must(svc.AddClubManager(ctx, club.ID, Invitee{UserID: two}, ""))
	if len(c.Managers) != 2 || c.ManagerLimit != 2 {
		t.Fatalf("two managers fit a limit of 2: %+v", c)
	}
	if _, err := svc.AddClubManager(ctx, club.ID, Invitee{UserID: three}, ""); err == nil {
		t.Fatal("a third manager should be refused")
	} else {
		status(t, err, http.StatusConflict, "third manager")
	}
	if _, err := svc.AddClubManager(ctx, club.ID, Invitee{Email: "invitee@example.com"}, ""); err == nil {
		t.Fatal("an invite needs a free seat too")
	} else {
		status(t, err, http.StatusConflict, "invite over the limit")
	}
	for _, who := range []string{one, two} {
		if got, err := svc.ManagerClub(ctx, who); err != nil || got.ID != club.ID {
			t.Fatalf("every manager acts for the club: %v %v", got, err)
		}
	}

	// ---- lowering the limit removes nobody -----------------------------------
	must(svc.UpdateSeason(ctx, sea.ID, SeasonInput{Name: "Season 01", MaxManagers: 1}))
	c = must(svc.AdminClub(ctx, club.ID))
	if len(c.Managers) != 2 || c.ManagerLimit != 1 {
		t.Fatalf("both managers stay when the limit drops: %+v", c)
	}
	for _, who := range []string{one, two} {
		if got, err := svc.ManagerClub(ctx, who); err != nil || got.ID != club.ID {
			t.Fatalf("a manager over the limit keeps access: %v %v", got, err)
		}
	}
	must(svc.RemoveClubManager(ctx, club.ID, two))
	if _, err := svc.AddClubManager(ctx, club.ID, Invitee{UserID: three}, ""); err == nil {
		t.Fatal("back at the limit, nobody can be added")
	}

	// An invite holds its seat, and the account it was meant for takes that seat.
	must(svc.RemoveClubManager(ctx, club.ID, one))
	must(svc.AddClubManager(ctx, club.ID, Invitee{Email: "later@example.com"}, ""))
	if _, err := svc.AddClubManager(ctx, club.ID, Invitee{UserID: three}, ""); err == nil {
		t.Fatal("an open invite holds the only seat")
	}
	later := newUser(t, pool, "later@example.com")
	c = must(svc.AddClubManager(ctx, club.ID, Invitee{UserID: later}, ""))
	if len(c.Managers) != 1 || c.Managers[0].UserID != later || len(c.PendingInvites) != 0 {
		t.Fatalf("the invited address takes its own seat: %+v", c)
	}

	// ---- a completed season's limit is fixed ----------------------------------
	must(svc.SetSeasonStatus(ctx, sea.ID, domain.SeasonActive))
	must(svc.SetSeasonStatus(ctx, sea.ID, domain.SeasonCompleted))
	if _, err := svc.UpdateSeason(ctx, sea.ID, SeasonInput{Name: "Season 01", MaxManagers: 3}); err == nil {
		t.Fatal("a completed season's limit can't change")
	} else {
		status(t, err, http.StatusBadRequest, "completed season limit")
	}
	if up := must(svc.UpdateSeason(ctx, sea.ID, SeasonInput{Name: "Season One", MaxManagers: 1})); up.Name != "Season One" || up.MaxManagers != 1 {
		t.Fatalf("other edits still work, with the limit unchanged: %+v", up)
	}
}
