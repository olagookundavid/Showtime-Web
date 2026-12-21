package service

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"showtime-backend/internal/arena/domain"
	"showtime-backend/internal/arena/store"
	"showtime-backend/internal/arena/testdb"
)

func TestResultReports(t *testing.T) {
	curT = t
	pool := testdb.New(t)
	ctx := context.Background()
	svc := New(store.New(pool), &fakeMail{}, "https://arena.example")
	// After week 1 kicks off (Sun 18 Oct 20:00) but before week 2 (25 Oct).
	svc.now = func() time.Time { return time.Date(2026, 10, 20, 12, 0, 0, 0, domain.Lagos) }

	sea := must(svc.CreateSeason(ctx, SeasonInput{Number: 1, Name: "Season 01", StartsOn: "2026-10-12", EndsOn: "2026-12-31", MatchSlots: []domain.MatchSlot{{Day: 0, Time: "20:00"}}}))
	div := must(svc.CreateDivision(ctx, sea.ID, DivisionInput{Name: "Premier", PlayoffSpots: 2}))

	mgrA := newUser(t, pool, "mgr-a@example.com")
	mgrB := newUser(t, pool, "mgr-b@example.com")
	playerA := newUser(t, pool, "player-a@example.com")
	outsider := newUser(t, pool, "outsider@example.com")
	a := must(svc.CreateClub(ctx, ClubInput{Name: "Alpha FC", Short: "AL", Color: "#284D40", DivisionID: div.ID, ManagerEmail: "mgr-a@example.com"}))
	b := must(svc.CreateClub(ctx, ClubInput{Name: "Bravo FC", Short: "BR", Color: "#284D40", DivisionID: div.ID, ManagerEmail: "mgr-b@example.com"}))
	_, _ = mgrA, mgrB

	pa1 := must(svc.CreatePlayer(ctx, PlayerInput{Gamertag: "alpha_one", Platform: "PS", PrimaryPosition: "ST", ClubID: a.ID, Shirt: 9, UserEmail: "player-a@example.com"}))
	pa2 := must(svc.CreatePlayer(ctx, PlayerInput{Gamertag: "alpha_two", Platform: "PS", PrimaryPosition: "CM", ClubID: a.ID, Shirt: 8}))
	pb1 := must(svc.CreatePlayer(ctx, PlayerInput{Gamertag: "bravo_one", Platform: "PS", PrimaryPosition: "ST", ClubID: b.ID, Shirt: 9}))
	_ = playerA

	must(svc.GenerateFixtures(ctx, div.ID, FixtureRequest{FirstDate: "2026-10-12"}))
	must(svc.SetSeasonStatus(ctx, sea.ID, domain.SeasonActive))
	ms := must(svc.Matches(ctx, div.ID, "", "")).Matches
	if len(ms) != 2 {
		t.Fatalf("want 2 fixtures, got %d", len(ms))
	}
	first, second := ms[0], ms[1] // week 1 has kicked off, week 2 has not
	if !first.KickoffAt.Before(svc.now()) || !second.KickoffAt.After(svc.now()) {
		t.Fatalf("fixture dates are not as the test assumes: %v %v", first.KickoffAt, second.KickoffAt)
	}
	homeID := *first.HomeClubID
	aIsHome := homeID == a.ID
	// score(a, b) puts Alpha's and Bravo's goals on the right sides of this match.
	score := func(m domain.Match, ag, bg int) (int, int) {
		if m.HomeClubID != nil && *m.HomeClubID == a.ID {
			return ag, bg
		}
		return bg, ag
	}

	// ---- who may report, and when ------------------------------------------------
	h, aw := score(first, 2, 1)
	if _, err := svc.SubmitReport(ctx, outsider, first.ID, ReportInput{HomeScore: h, AwayScore: aw}); err == nil {
		t.Fatal("someone from neither club must not be able to report")
	} else {
		status(t, err, http.StatusForbidden, "outsider")
	}
	h2, aw2 := score(second, 1, 0)
	if _, err := svc.SubmitReport(ctx, mgrA, second.ID, ReportInput{HomeScore: h2, AwayScore: aw2}); err == nil {
		t.Fatal("a match that hasn't kicked off can't be reported")
	} else {
		status(t, err, http.StatusConflict, "before kick-off")
	}
	if _, err := svc.SubmitReport(ctx, mgrA, first.ID, ReportInput{HomeScore: 100, AwayScore: 0}); err == nil {
		t.Fatal("a score over 99 should be refused")
	}

	// ---- a player reports just the score; extra data is optional ----------------------
	r1 := must(svc.SubmitReport(ctx, playerA, first.ID, ReportInput{HomeScore: h, AwayScore: aw, Note: "  GG  "}))
	if r1.Status != domain.ReportPending || r1.ClubID != a.ID || r1.Note != "GG" || len(r1.Stats) != 0 {
		t.Fatalf("player report: %+v", r1)
	}
	// Partial player lines are fine: Alpha scored 2 but only one scorer is given.
	rating := 8.0
	r1 = must(svc.SubmitReport(ctx, playerA, first.ID, ReportInput{HomeScore: h, AwayScore: aw, Stats: []StatLine{
		{PlayerID: pa1.ID, ClubID: a.ID, Started: true, Goals: 1, Rating: &rating, MOTM: true},
	}}))
	if len(r1.Stats) != 1 {
		t.Fatalf("partial stats should be kept: %+v", r1.Stats)
	}
	// ...but more goals than the score is not.
	if _, err := svc.SubmitReport(ctx, playerA, first.ID, ReportInput{HomeScore: h, AwayScore: aw, Stats: []StatLine{
		{PlayerID: pa1.ID, ClubID: a.ID, Goals: 3}}}); err == nil || !strings.Contains(err.Error(), "add up") {
		t.Fatalf("too many player goals should be refused, got %v", err)
	}
	// Sending again replaces the pending report rather than adding a second.
	queue := must(svc.AdminReports(ctx))
	if queue.Pending != 1 || len(queue.Groups) != 1 || queue.Groups[0].Agree {
		t.Fatalf("one club reported: %+v", queue)
	}

	// ---- the other club's manager agrees ---------------------------------------------
	must(svc.SubmitReport(ctx, mgrB, first.ID, ReportInput{HomeScore: h, AwayScore: aw}))
	queue = must(svc.AdminReports(ctx))
	if queue.Pending != 2 || len(queue.Groups) != 1 || !queue.Groups[0].Agree {
		t.Fatalf("both clubs agree: %+v", queue)
	}

	// A club never sees the other club's report on its own form.
	form := must(svc.ReportForm(ctx, mgrB, first.ID))
	if len(form.Reports) != 0 || form.Report == nil || form.Report.ClubID != b.ID || form.ClubID != b.ID {
		t.Fatalf("report form leaks or misses: %+v", form.Report)
	}
	// Alpha's form shows its own partial stats.
	form = must(svc.ReportForm(ctx, playerA, first.ID))
	included := 0
	for _, side := range []ResultFormSide{form.Home, form.Away} {
		for _, p := range side.Players {
			if p.Included {
				included++
				if p.PlayerID != pa1.ID || p.Goals != 1 || !p.MOTM {
					t.Fatalf("overlay wrong: %+v", p)
				}
			}
		}
	}
	if included != 1 {
		t.Fatalf("overlay should show only the reported player, got %d", included)
	}

	// ---- the organiser confirms Alpha's report ---------------------------------------
	var alphaReport domain.ResultReport
	for _, r := range queue.Groups[0].Reports {
		if r.ClubID == a.ID {
			alphaReport = r
		}
	}
	if _, err := svc.RejectReport(ctx, mgrA, alphaReport.ID, "  "); err == nil {
		t.Fatal("rejecting needs a reason")
	}
	m := must(svc.AcceptReport(ctx, mgrA, alphaReport.ID))
	if !m.Played() || *m.HomeScore != h || *m.AwayScore != aw {
		t.Fatalf("accepting should record the score: %+v", m)
	}
	detail := must(svc.MatchDetail(ctx, first.ID))
	if len(detail.Stats) != 1 || detail.Stats[0].PlayerID != pa1.ID {
		t.Fatalf("accepted stats: %+v", detail.Stats)
	}
	if q := must(svc.AdminReports(ctx)); q.Pending != 0 {
		t.Fatalf("the agreeing report should settle with it: %+v", q)
	}
	settled := must(svc.store.ListReports(ctx, store.ReportFilter{MatchID: first.ID}))
	for _, r := range settled {
		if r.Status != domain.ReportAccepted {
			t.Fatalf("both reports gave the same score, so both are accepted: %s %s", r.Club.Name, r.Status)
		}
	}
	if _, err := svc.AcceptReport(ctx, mgrA, alphaReport.ID); err == nil {
		t.Fatal("accepting twice should fail")
	} else {
		status(t, err, http.StatusConflict, "second accept")
	}
	if _, err := svc.SubmitReport(ctx, playerA, first.ID, ReportInput{HomeScore: h, AwayScore: aw}); err == nil {
		t.Fatal("a match with a result can't be reported")
	} else {
		status(t, err, http.StatusConflict, "after result")
	}

	// ---- disagreement, rejection and a corrected report ------------------------------------
	// Move "now" past week 2 so it can be reported.
	svc.now = func() time.Time { return time.Date(2026, 10, 27, 12, 0, 0, 0, domain.Lagos) }
	ah, aa := score(second, 3, 0)
	bh, ba := score(second, 0, 3)
	ra := must(svc.SubmitReport(ctx, mgrA, second.ID, ReportInput{HomeScore: ah, AwayScore: aa}))
	must(svc.SubmitReport(ctx, mgrB, second.ID, ReportInput{HomeScore: bh, AwayScore: ba}))
	queue = must(svc.AdminReports(ctx))
	if len(queue.Groups) != 1 || queue.Groups[0].Agree {
		t.Fatalf("mismatching scores must not read as agreement: %+v", queue)
	}
	rej := must(svc.RejectReport(ctx, mgrA, ra.ID, "The score is the wrong way round."))
	if rej.Status != domain.ReportRejected || rej.ReviewNote == "" {
		t.Fatalf("rejected: %+v", rej)
	}
	ov := must(svc.ReportOverview(ctx, mgrA))
	if ov.Club == nil || ov.Club.ID != a.ID || len(ov.Matches) != 1 || ov.Matches[0].Report == nil || ov.Matches[0].Report.Status != domain.ReportRejected || !ov.Matches[0].CanReport {
		t.Fatalf("overview after rejection: %+v", ov)
	}
	if out := must(svc.ReportOverview(ctx, outsider)); out.Club != nil || len(out.Matches) != 0 {
		t.Fatalf("a user with no club has nothing to report: %+v", out)
	}
	// Alpha corrects it, then withdraws it.
	fix := must(svc.SubmitReport(ctx, mgrA, second.ID, ReportInput{HomeScore: bh, AwayScore: ba}))
	if fix.Status != domain.ReportPending || fix.ID == ra.ID {
		t.Fatalf("a new report after a rejection: %+v", fix)
	}
	if err := svc.WithdrawReport(ctx, outsider, fix.ID); err == nil {
		t.Fatal("only the club can withdraw its report")
	}
	if err := svc.WithdrawReport(ctx, mgrA, fix.ID); err != nil {
		t.Fatalf("withdraw: %v", err)
	}
	if q := must(svc.AdminReports(ctx)); q.Pending != 1 {
		t.Fatalf("only Bravo's report should be left: %+v", q)
	}

	// ---- an organiser who types the result in directly settles the reports ----------------
	// Bravo's report says 0-3 for Alpha; the organiser records Alpha 3-0 (the
	// opposite), so that report is superseded rather than accepted.
	must(svc.RecordResultBy(ctx, mgrA, second.ID, ResultInput{HomeScore: ah, AwayScore: aa}))
	if q := must(svc.AdminReports(ctx)); q.Pending != 0 {
		t.Fatalf("a direct result closes the queue: %+v", q)
	}
	for _, r := range must(svc.store.ListReports(ctx, store.ReportFilter{MatchID: second.ID, ClubID: b.ID})) {
		if r.Status != domain.ReportSuperseded {
			t.Fatalf("Bravo's differing report should be superseded, got %s", r.Status)
		}
	}
	_, _, _ = pa2, pb1, aIsHome
}
