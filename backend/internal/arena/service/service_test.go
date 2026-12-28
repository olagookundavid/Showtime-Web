package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"showtime-backend/internal/arena/domain"
	"showtime-backend/internal/arena/store"
	"showtime-backend/internal/arena/testdb"

	"github.com/jackc/pgx/v5/pgxpool"
)

type fakeMail struct {
	mu     sync.Mutex
	sent   []string
	bodies map[string]string // recipient -> last body
}

func (f *fakeMail) lastBody(to string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.bodies[to]
}

func (f *fakeMail) SendEmail(to, subject, body string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, to+"|"+subject)
	if f.bodies == nil {
		f.bodies = map[string]string{}
	}
	f.bodies[to] = body
	return nil
}

func (f *fakeMail) count(sub string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, s := range f.sent {
		if strings.Contains(s, sub) {
			n++
		}
	}
	return n
}

func newUser(t *testing.T, pool *pgxpool.Pool, email string) string {
	t.Helper()
	var id string
	if err := pool.QueryRow(context.Background(), `INSERT INTO users (full_name, email) VALUES ($1, $2) RETURNING id::text`, email, email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// status asserts err is a service Error with the given HTTP status.
func status(t *testing.T, err error, want int, what string) {
	t.Helper()
	var se *Error
	if !errors.As(err, &se) {
		t.Fatalf("%s: want a %d error, got %v", what, want, err)
	}
	if se.Status != want {
		t.Fatalf("%s: want status %d, got %d (%s)", what, want, se.Status, se.Message)
	}
}

// curT is the running test, so must can wrap a call that returns (value, error).
var curT *testing.T

func must[T any](v T, err error) T {
	curT.Helper()
	if err != nil {
		curT.Fatalf("unexpected error: %v", err)
	}
	return v
}

func TestTournamentLifecycle(t *testing.T) {
	curT = t
	pool := testdb.New(t)
	ctx := context.Background()
	mail := &fakeMail{}
	svc := New(store.New(pool), mail, "https://site.example")
	// Pin "now" so kick-off locks and contract dates are deterministic.
	svc.now = func() time.Time { return time.Date(2026, 10, 14, 12, 0, 0, 0, domain.Lagos) }

	// ---- setup -----------------------------------------------------------
	sea := must(svc.CreateSeason(ctx, SeasonInput{Number: 4, Name: "Season 04", StartsOn: "2026-10-12", EndsOn: "2026-12-31"}))
	if _, err := svc.CreateSeason(ctx, SeasonInput{Number: 4, Name: "Dup"}); err == nil {
		t.Fatal("duplicate season number should fail")
	} else {
		status(t, err, http.StatusConflict, "duplicate season")
	}
	div := must(svc.CreateDivision(ctx, sea.ID, DivisionInput{Name: "Premier Division", PlayoffSpots: 4}))
	if _, err := svc.CreateDivision(ctx, sea.ID, DivisionInput{Name: "x", PlayoffSpots: 3}); err == nil {
		t.Fatal("bad division should fail")
	}

	names := []string{"Lagos Legends", "Royal Elite", "Phantom FC", "Atlas United"}
	shorts := []string{"LL", "RE", "PH", "AU"}
	var clubs []*domain.Club
	managers := map[string]string{} // club id -> manager user id
	for i, n := range names {
		email := fmt.Sprintf("manager%d@example.com", i)
		uid := newUser(t, pool, email)
		c := must(svc.CreateClub(ctx, ClubInput{Name: n, Short: strings.ToLower(shorts[i]), Color: "#284D40", DivisionID: div.ID, ManagerEmail: email}))
		if c.Short != shorts[i] || c.Color != "#284d40" || len(c.Managers) != 1 || c.Managers[0].UserID != uid || c.DivisionID == nil {
			t.Fatalf("club not set up as expected: %+v", c)
		}
		clubs = append(clubs, c)
		managers[c.ID] = uid
	}
	if _, err := svc.CreateClub(ctx, ClubInput{Name: "Bad", Short: "TOOLONG"}); err == nil {
		t.Fatal("bad abbreviation should fail")
	}
	if _, err := svc.CreateClub(ctx, ClubInput{Name: "Ghost FC", Short: "GH", ManagerEmail: "not an email"}); err == nil {
		t.Fatal("a manager that isn't an email should fail")
	} else {
		status(t, err, http.StatusBadRequest, "bad manager email")
	}
	if _, err := svc.CreateClub(ctx, ClubInput{Name: "Copycat", Short: "CC", ManagerEmail: "manager0@example.com"}); err == nil {
		t.Fatal("a person can't manage two clubs")
	} else {
		status(t, err, http.StatusConflict, "second club for one manager")
	}

	// Each club gets 13 players: a GK plus twelve outfielders.
	positions := []string{"GK", "CB", "CB", "LB", "RB", "CDM", "CM", "CAM", "LW", "RW", "ST", "ST", "CB"}
	players := map[string][]*domain.Player{}
	for ci, c := range clubs {
		for pi, pos := range positions {
			p := must(svc.CreatePlayer(ctx, PlayerInput{
				Gamertag: fmt.Sprintf("%s_%02d", shorts[ci], pi), Platform: "PS", PrimaryPosition: pos, ClubID: c.ID, Shirt: pi + 1,
			}))
			players[c.ID] = append(players[c.ID], p)
		}
	}
	if _, err := svc.CreatePlayer(ctx, PlayerInput{Gamertag: "LL_00", PrimaryPosition: "ST"}); err == nil {
		t.Fatal("duplicate gamertag should fail")
	}

	// ---- fixtures ---------------------------------------------------------
	preview := must(svc.PreviewFixtures(ctx, div.ID, FixtureRequest{FirstDate: "2026-10-12"}))
	if len(preview.Fixtures) != 12 || preview.Matchweeks != 6 {
		t.Fatalf("preview: %d fixtures over %d weeks", len(preview.Fixtures), preview.Matchweeks)
	}
	plan := must(svc.GenerateFixtures(ctx, div.ID, FixtureRequest{FirstDate: "2026-10-12"}))
	if len(plan.Fixtures) != 12 {
		t.Fatalf("generated %d", len(plan.Fixtures))
	}
	if _, err := svc.GenerateFixtures(ctx, div.ID, FixtureRequest{}); err == nil {
		t.Fatal("generating twice should fail")
	} else {
		status(t, err, http.StatusConflict, "second generation")
	}
	if _, err := svc.SetDivisionClubs(ctx, div.ID, []string{clubs[0].ID}); err == nil {
		t.Fatal("clubs can't change once fixtures exist")
	} else {
		status(t, err, http.StatusConflict, "club change after fixtures")
	}

	// Starting a season needs a division with clubs; ours has them.
	must(svc.SetSeasonStatus(ctx, sea.ID, domain.SeasonActive))
	if _, err := svc.GeneratePlayoffs(ctx, div.ID); err == nil {
		t.Fatal("playoffs before the league is finished should fail")
	}

	// ---- results ----------------------------------------------------------
	all := must(svc.Matches(ctx, div.ID, "", ""))
	if len(all.Matches) != 12 {
		t.Fatalf("matches: %d", len(all.Matches))
	}
	first := all.Matches[0]

	// Stats may fall short of the score but never exceed it, name squad members and have one MOTM.
	home := players[*first.HomeClubID]
	away := players[*first.AwayClubID]
	rating := 8.4
	bad := ResultInput{HomeScore: 2, AwayScore: 1, Stats: []StatLine{
		{PlayerID: home[10].ID, ClubID: *first.HomeClubID, Started: true, Goals: 3, Rating: &rating},
	}}
	if _, err := svc.RecordResult(ctx, first.ID, bad); err == nil || !strings.Contains(err.Error(), "add up") {
		t.Fatalf("more player goals than the score should be refused, got %v", err)
	}
	bad.Stats = []StatLine{{PlayerID: away[10].ID, ClubID: *first.HomeClubID, Goals: 2}}
	if _, err := svc.RecordResult(ctx, first.ID, bad); err == nil || !strings.Contains(err.Error(), "squad") {
		t.Fatalf("a player from the other club should be refused, got %v", err)
	}
	bad.Stats = []StatLine{{PlayerID: home[10].ID, ClubID: *first.HomeClubID, Goals: 2, MOTM: true}, {PlayerID: home[11].ID, ClubID: *first.HomeClubID, MOTM: true}}
	if _, err := svc.RecordResult(ctx, first.ID, bad); err == nil || !strings.Contains(err.Error(), "man of the match") {
		t.Fatalf("two MOTMs should be refused, got %v", err)
	}
	good := ResultInput{HomeScore: 2, AwayScore: 1, Stats: []StatLine{
		{PlayerID: home[10].ID, ClubID: *first.HomeClubID, Started: true, Goals: 1, Assists: 0, Rating: &rating, MOTM: true},
		{PlayerID: home[11].ID, ClubID: *first.HomeClubID, Started: true, Goals: 1, Assists: 1},
		{PlayerID: away[10].ID, ClubID: *first.AwayClubID, Started: true, Goals: 1},
	}}
	m := must(svc.RecordResult(ctx, first.ID, good))
	if !m.Played() || *m.HomeScore != 2 {
		t.Fatalf("result not saved: %+v", m)
	}
	// Re-recording replaces the stats rather than doubling them.
	good.Stats[0].Goals, good.Stats[1].Goals = 2, 0
	must(svc.RecordResult(ctx, first.ID, good))
	detail := must(svc.MatchDetail(ctx, first.ID))
	goals := 0
	for _, st := range detail.Stats {
		goals += st.Goals
	}
	if len(detail.Stats) != 3 || goals != 3 {
		t.Fatalf("stats after edit: %d rows, %d goals", len(detail.Stats), goals)
	}
	if err := svc.DeleteFixtures(ctx, div.ID); err == nil {
		t.Fatal("fixtures can't be deleted once a result is in")
	}

	// The form shows what was entered.
	form := must(svc.ResultForm(ctx, first.ID))
	included := 0
	for _, p := range form.Home.Players {
		if p.Included {
			included++
		}
	}
	if included != 2 || len(form.Home.Players) != 13 {
		t.Fatalf("result form: %d included of %d", included, len(form.Home.Players))
	}

	// Forfeit: 3-0 to the winner, stats dropped.
	forfeit := must(svc.RecordResult(ctx, all.Matches[1].ID, ResultInput{ForfeitWinner: "away", Stats: []StatLine{{PlayerID: "ignored", ClubID: "ignored"}}}))
	if forfeit.Status != domain.MatchForfeit || *forfeit.AwayScore != 3 || *forfeit.HomeScore != 0 {
		t.Fatalf("forfeit: %+v", forfeit)
	}

	// Everything else gets a score: home wins 1-0 so the table is easy to predict.
	for _, mm := range all.Matches[2:] {
		must(svc.RecordResult(ctx, mm.ID, ResultInput{HomeScore: 1, AwayScore: 0}))
	}

	// ---- standings, overview, profile ------------------------------------
	st := must(svc.Standings(ctx, div.ID))
	if len(st.Rows) != 4 || st.Metrics.MatchesPlayed != 12 || st.Metrics.LastMatchweek != 6 {
		t.Fatalf("standings: %d rows, %+v", len(st.Rows), st.Metrics)
	}
	for i, r := range st.Rows {
		if r.Played != 6 || r.Rank != i+1 {
			t.Errorf("row %d: %+v", i, r)
		}
	}
	ov := must(svc.Overview(ctx, ""))
	if ov.Scope.Division == nil || len(ov.Latest) != 5 || len(ov.Upcoming) != 0 || ov.Metrics.Clubs != 4 || ov.Metrics.Players != 52 {
		t.Fatalf("overview: latest=%d upcoming=%d metrics=%+v", len(ov.Latest), len(ov.Upcoming), ov.Metrics)
	}
	if len(ov.TopScorers) == 0 || ov.TopScorers[0].Goals != 2 {
		t.Fatalf("top scorers: %+v", ov.TopScorers)
	}
	prof := must(svc.ClubProfile(ctx, clubs[0].Slug))
	if prof.Standing == nil || len(prof.Squad) != 13 {
		t.Fatalf("club profile: standing=%v squad=%d", prof.Standing, len(prof.Squad))
	}
	pp := must(svc.PlayerProfile(ctx, home[10].ID))
	if pp.Season == nil || pp.Season.Goals != 2 || len(pp.Recent) != 1 {
		t.Fatalf("player profile: %+v", pp)
	}

	// ---- playoffs ---------------------------------------------------------
	semis := must(svc.GeneratePlayoffs(ctx, div.ID))
	if len(semis) != 3 {
		t.Fatalf("bracket: %d matches", len(semis))
	}
	if _, err := svc.GeneratePlayoffs(ctx, div.ID); err == nil {
		t.Fatal("a second bracket should fail")
	}
	cur := must(svc.store.GetSeason(ctx, sea.ID))
	if cur.Status != domain.SeasonPlayoffs {
		t.Fatalf("season should be in the playoffs, is %s", cur.Status)
	}
	br := must(svc.Bracket(ctx, div.ID))
	if len(br.Semis) != 2 || br.Final == nil || br.Final.Home != nil {
		t.Fatalf("bracket view: %+v", br)
	}
	rank := st.Rows
	if *br.Semis[0].HomeClubID != rank[0].Club.ID || *br.Semis[0].AwayClubID != rank[3].Club.ID {
		t.Fatalf("semi 1 should be 1st v 4th: %+v", br.Semis[0])
	}
	// A knockout can't end level without penalties.
	if _, err := svc.RecordResult(ctx, br.Semis[0].ID, ResultInput{HomeScore: 1, AwayScore: 1}); err == nil {
		t.Fatal("a level knockout needs penalties")
	}
	must(svc.RecordResult(ctx, br.Semis[0].ID, ResultInput{HomeScore: 1, AwayScore: 1, PenaltyWinner: "away"}))
	must(svc.RecordResult(ctx, br.Semis[1].ID, ResultInput{HomeScore: 3, AwayScore: 2}))
	br = must(svc.Bracket(ctx, div.ID))
	if br.Final.Home == nil || br.Final.Away == nil ||
		br.Final.Home.ID != rank[3].Club.ID || br.Final.Away.ID != rank[1].Club.ID {
		t.Fatalf("final should be 4th v 2nd after the semis: %+v / %+v", br.Final.Home, br.Final.Away)
	}
	must(svc.RecordResult(ctx, br.Final.ID, ResultInput{HomeScore: 2, AwayScore: 0}))
	if _, err := svc.RecordResult(ctx, br.Semis[0].ID, ResultInput{HomeScore: 5, AwayScore: 0}); err == nil {
		t.Fatal("a semi can't change after the final was played")
	} else {
		status(t, err, http.StatusConflict, "locked semi")
	}
	br = must(svc.Bracket(ctx, div.ID))
	if br.Champion == nil || br.Champion.ID != rank[3].Club.ID {
		t.Fatalf("champion: %+v", br.Champion)
	}
	must(svc.SetSeasonStatus(ctx, sea.ID, domain.SeasonCompleted))
	if _, err := svc.SetSeasonStatus(ctx, sea.ID, domain.SeasonActive); err == nil {
		t.Fatal("a completed season can't restart")
	}
}

// TestPlayoffBracketSeven walks a 7-club division through the bye-plus-random-draw
// bracket: a quarter-final round, two semis (one already seated with the bye),
// and a final, end to end.
func TestPlayoffBracketSeven(t *testing.T) {
	curT = t
	pool := testdb.New(t)
	ctx := context.Background()
	mail := &fakeMail{}
	svc := New(store.New(pool), mail, "https://site.example")
	svc.now = func() time.Time { return time.Date(2026, 10, 14, 12, 0, 0, 0, domain.Lagos) }

	sea := must(svc.CreateSeason(ctx, SeasonInput{Number: 1, Name: "Season 01", StartsOn: "2026-10-12"}))
	div := must(svc.CreateDivision(ctx, sea.ID, DivisionInput{Name: "Premier Division", PlayoffSpots: 7}))

	names := []string{"A FC", "B FC", "C FC", "D FC", "E FC", "F FC", "G FC"}
	shorts := []string{"afc", "bfc", "cfc", "dfc", "efc", "ffc", "gfc"}
	for i, n := range names {
		must(svc.CreateClub(ctx, ClubInput{Name: n, Short: shorts[i], Color: "#284D40", DivisionID: div.ID}))
	}

	must(svc.GenerateFixtures(ctx, div.ID, FixtureRequest{FirstDate: "2026-10-12"}))
	must(svc.SetSeasonStatus(ctx, sea.ID, domain.SeasonActive))

	all := must(svc.Matches(ctx, div.ID, "", ""))
	for _, mm := range all.Matches {
		must(svc.RecordResult(ctx, mm.ID, ResultInput{HomeScore: 1, AwayScore: 0}))
	}

	st := must(svc.Standings(ctx, div.ID))
	if len(st.Rows) != 7 {
		t.Fatalf("standings: %d rows", len(st.Rows))
	}
	rank := st.Rows

	matches := must(svc.GeneratePlayoffs(ctx, div.ID))
	if len(matches) != 6 {
		t.Fatalf("bracket: %d matches", len(matches))
	}

	br := must(svc.Bracket(ctx, div.ID))
	if len(br.Quarters) != 3 || len(br.Semis) != 2 || br.Final == nil {
		t.Fatalf("bracket view: %d quarters, %d semis, final=%v", len(br.Quarters), len(br.Semis), br.Final)
	}

	// 1st has a bye: it's already seated in one semi, and appears in no quarter-final.
	byeSemi := -1
	for i, sm := range br.Semis {
		if sm.HomeClubID != nil && *sm.HomeClubID == rank[0].Club.ID {
			byeSemi = i
		}
	}
	if byeSemi == -1 {
		t.Fatalf("1st should already be seated in a semi: %+v", br.Semis)
	}
	otherSemi := br.Semis[1-byeSemi]
	if otherSemi.HomeClubID != nil || otherSemi.AwayClubID != nil {
		t.Fatalf("the non-bye semi should start empty: %+v", otherSemi)
	}
	for _, q := range br.Quarters {
		if (q.HomeClubID != nil && *q.HomeClubID == rank[0].Club.ID) || (q.AwayClubID != nil && *q.AwayClubID == rank[0].Club.ID) {
			t.Fatalf("1st should not appear in a quarter-final: %+v", q)
		}
	}

	// 2nd, 3rd and 4th each anchor one quarter-final against one of 5th/6th/7th,
	// with no repeats either side.
	anchors := map[string]bool{rank[1].Club.ID: false, rank[2].Club.ID: false, rank[3].Club.ID: false}
	opponents := map[string]bool{rank[4].Club.ID: false, rank[5].Club.ID: false, rank[6].Club.ID: false}
	for _, q := range br.Quarters {
		if q.HomeClubID == nil || q.AwayClubID == nil {
			t.Fatalf("a quarter-final should start with both clubs known: %+v", q)
		}
		seen, ok := anchors[*q.HomeClubID]
		if !ok || seen {
			t.Fatalf("quarter-final home should be 2nd, 3rd or 4th, each once: %+v", q)
		}
		anchors[*q.HomeClubID] = true
		seen, ok = opponents[*q.AwayClubID]
		if !ok || seen {
			t.Fatalf("quarter-final away should be 5th, 6th or 7th, each once: %+v", q)
		}
		opponents[*q.AwayClubID] = true
	}

	// Play the quarters (home wins) and both semis, then the final.
	for _, q := range br.Quarters {
		must(svc.RecordResult(ctx, q.ID, ResultInput{HomeScore: 2, AwayScore: 0}))
	}
	br = must(svc.Bracket(ctx, div.ID))
	for _, sm := range br.Semis {
		if sm.HomeClubID == nil || sm.AwayClubID == nil {
			t.Fatalf("both semis should be filled in once the quarters are done: %+v", sm)
		}
	}
	if _, err := svc.RecordResult(ctx, br.Semis[0].ID, ResultInput{HomeScore: 1, AwayScore: 1}); err == nil {
		t.Fatal("a level knockout needs penalties")
	}
	must(svc.RecordResult(ctx, br.Semis[0].ID, ResultInput{HomeScore: 1, AwayScore: 1, PenaltyWinner: "home"}))
	must(svc.RecordResult(ctx, br.Semis[1].ID, ResultInput{HomeScore: 2, AwayScore: 1}))

	br = must(svc.Bracket(ctx, div.ID))
	if br.Final.HomeClubID == nil || br.Final.AwayClubID == nil {
		t.Fatalf("the final should be filled in once the semis are done: %+v", br.Final)
	}
	must(svc.RecordResult(ctx, br.Final.ID, ResultInput{HomeScore: 3, AwayScore: 0}))
	br = must(svc.Bracket(ctx, div.ID))
	if br.Champion == nil {
		t.Fatalf("a champion should be decided: %+v", br)
	}
}

func TestTransfersAndTeamSheets(t *testing.T) {
	curT = t
	pool := testdb.New(t)
	ctx := context.Background()
	mail := &fakeMail{}
	svc := New(store.New(pool), mail, "https://site.example")
	now := time.Date(2026, 10, 14, 12, 0, 0, 0, domain.Lagos)
	svc.now = func() time.Time { return now }

	sea := must(svc.CreateSeason(ctx, SeasonInput{Number: 4, Name: "Season 04", EndsOn: "2026-12-31"}))
	div := must(svc.CreateDivision(ctx, sea.ID, DivisionInput{Name: "Premier", PlayoffSpots: 2}))

	mgrA, mgrB := newUser(t, pool, "a@example.com"), newUser(t, pool, "b@example.com")
	clubA := must(svc.CreateClub(ctx, ClubInput{Name: "Alpha FC", Short: "AL", DivisionID: div.ID, ManagerEmail: "a@example.com"}))
	clubB := must(svc.CreateClub(ctx, ClubInput{Name: "Bravo FC", Short: "BR", DivisionID: div.ID, ManagerEmail: "b@example.com"}))

	squad := func(c *domain.Club, tag string) []*domain.Player {
		pos := []string{"GK", "CB", "CB", "LB", "RB", "CDM", "CM", "CAM", "LW", "RW", "ST", "ST", "CM", "CB"}
		var out []*domain.Player
		for i, p := range pos {
			out = append(out, must(svc.CreatePlayer(ctx, PlayerInput{Gamertag: fmt.Sprintf("%s%02d", tag, i), PrimaryPosition: p, ClubID: c.ID, Shirt: i + 1})))
		}
		return out
	}
	sa, sb := squad(clubA, "A"), squad(clubB, "B")
	must(svc.GenerateFixtures(ctx, div.ID, FixtureRequest{FirstDate: "2026-10-18"}))
	must(svc.SetSeasonStatus(ctx, sea.ID, domain.SeasonActive))

	// ---- offers work at any time: there is no transfer window ------------------
	endDate := "2026-12-01"
	offer := OfferInput{PlayerID: sb[10].ID, SquadRole: "first_team", EndDate: endDate, FeeNGN: 5000, Terms: "Play on match nights."}

	if _, err := svc.MakeOffer(ctx, newUser(t, pool, "nobody@example.com"), offer); err == nil {
		t.Fatal("only a club manager can make an offer")
	} else {
		status(t, err, http.StatusForbidden, "non-manager offer")
	}
	own := offer
	own.PlayerID = sa[3].ID
	if _, err := svc.MakeOffer(ctx, mgrA, own); err == nil {
		t.Fatal("offering to your own player should fail")
	}
	late := offer
	late.EndDate = "2027-02-01"
	if _, err := svc.MakeOffer(ctx, mgrA, late); err == nil {
		t.Fatal("a contract can't outlast the season")
	}

	// ---- free agent: straight to the player ---------------------------------
	pUser := newUser(t, pool, "free@example.com")
	free := must(svc.CreateMyPlayer(ctx, pUser, MyPlayerInput{Gamertag: "FreeBird", Platform: "XBOX", PrimaryPosition: "ST"}))
	if free.ClubID != nil {
		t.Fatal("a self-made profile starts as a free agent")
	}
	if _, err := svc.CreateMyPlayer(ctx, pUser, MyPlayerInput{Gamertag: "Second", PrimaryPosition: "ST"}); err == nil {
		t.Fatal("one profile per account")
	}
	k1 := must(svc.MakeOffer(ctx, mgrA, OfferInput{PlayerID: free.ID, SquadRole: "rotation", EndDate: endDate, FeeNGN: 0, Terms: "Welcome."}))
	if k1.Status != domain.ContractAwaitingPlayer || len(k1.Events) != 1 {
		t.Fatalf("free agent offer: %+v", k1)
	}
	k2 := must(svc.MakeOffer(ctx, mgrB, OfferInput{PlayerID: free.ID, SquadRole: "first_team", EndDate: endDate, Terms: "Join us."}))
	if _, err := svc.MakeOffer(ctx, mgrB, OfferInput{PlayerID: free.ID, EndDate: endDate, Terms: "Again."}); err == nil {
		t.Fatal("a second open offer from the same club should fail")
	} else {
		status(t, err, http.StatusConflict, "duplicate offer")
	}
	time.Sleep(50 * time.Millisecond)
	if mail.count("free@example.com") != 2 {
		t.Errorf("the player should be emailed about both offers, got %d", mail.count("free@example.com"))
	}

	// Someone else can't sign or reject it, and a wrong signature fails.
	other := newUser(t, pool, "other@example.com")
	must(svc.CreateMyPlayer(ctx, other, MyPlayerInput{Gamertag: "Other", PrimaryPosition: "CM"}))
	if _, err := svc.SignContract(ctx, other, k1.ID, SignInput{Signature: "FreeBird", Consent: true}); err == nil {
		t.Fatal("another player can't sign my offer")
	} else {
		status(t, err, http.StatusForbidden, "someone else signing")
	}
	if _, err := svc.SignContract(ctx, pUser, k1.ID, SignInput{Signature: "wrong", Consent: true}); err == nil {
		t.Fatal("wrong signature should fail")
	}
	if _, err := svc.SignContract(ctx, pUser, k1.ID, SignInput{Signature: "freebird", Consent: false}); err == nil {
		t.Fatal("consent is required")
	}
	signed := must(svc.SignContract(ctx, pUser, k1.ID, SignInput{Signature: "freebird", Consent: true}))
	if signed.Status != domain.ContractSigned || signed.Signature != "freebird" {
		t.Fatalf("signed: %+v", signed)
	}
	me := must(svc.GetPlayer(ctx, free.ID))
	if me.ClubID == nil || *me.ClubID != clubA.ID || me.ShirtNumber == nil || *me.ShirtNumber != 15 {
		t.Fatalf("after signing: %+v shirt=%v", me, me.ShirtNumber)
	}
	k2after := must(svc.store.GetContract(ctx, k2.ID))
	if k2after.Status != domain.ContractWithdrawn {
		t.Fatalf("the other offer should be withdrawn, is %s", k2after.Status)
	}
	if _, err := svc.SignContract(ctx, pUser, k1.ID, SignInput{Signature: "freebird", Consent: true}); err == nil {
		t.Fatal("signing twice should fail")
	}

	// ---- a registered player needs a release -------------------------------
	star := sb[10]
	k3 := must(svc.MakeOffer(ctx, mgrA, OfferInput{PlayerID: star.ID, SquadRole: "first_team", EndDate: endDate, Terms: "Come over."}))
	if k3.Status != domain.ContractAwaitingRelease || k3.FromClubID == nil || *k3.FromClubID != clubB.ID {
		t.Fatalf("registered player offer: %+v", k3)
	}
	starUser := newUser(t, pool, "star@example.com")
	must(svc.LinkPlayerUser(ctx, star.ID, Invitee{Email: "star@example.com"}, ""))
	if _, err := svc.SignContract(ctx, starUser, k3.ID, SignInput{Signature: star.Gamertag, Consent: true}); err == nil {
		t.Fatal("the player can't sign before their club releases them")
	}
	if _, err := svc.ApproveRelease(ctx, mgrA, k3.ID); err == nil {
		t.Fatal("only the current club can approve the release")
	} else {
		status(t, err, http.StatusForbidden, "wrong club approving")
	}

	// Team sheets: B submits one that names the star, then loses him.
	fixB := must(svc.ClubFixtures(ctx, clubB.ID))
	if len(fixB) != 2 {
		t.Fatalf("club B fixtures: %d", len(fixB))
	}
	ed := must(svc.GetSheetEditor(ctx, clubB.ID, fixB[0].ID, false))
	if ed.Locked || len(ed.Errors) != 0 || len(ed.Sheet.Starters) != 11 || ed.Sheet.Status != domain.SheetDraft {
		t.Fatalf("default editor: locked=%v errors=%v starters=%d", ed.Locked, ed.Errors, len(ed.Sheet.Starters))
	}
	starters := map[int]string{}
	for _, s := range ed.Sheet.Starters {
		starters[s.Index] = s.PlayerID
	}
	submit := SheetSave{Formation: ed.Sheet.Formation, Starters: starters, Bench: ed.Sheet.Bench, Captain: *ed.Sheet.CaptainPlayerID, Submit: true}
	namesStar := false
	for _, id := range starters {
		if id == star.ID {
			namesStar = true
		}
	}
	if !namesStar {
		t.Fatal("test setup: the auto-picked XI should include the striker")
	}
	subbed := must(svc.SaveSheet(ctx, clubB.ID, fixB[0].ID, submit, false))
	if subbed.Sheet.Status != domain.SheetSubmitted || subbed.Sheet.Revision != 1 {
		t.Fatalf("submitted: %+v", subbed.Sheet)
	}
	// The other club's manager can't touch it.
	if _, err := svc.SaveSheet(ctx, clubA.ID, fixB[0].ID, submit, false); err == nil {
		t.Fatal("a club can't save a sheet for a match it isn't in... with another club's players")
	}
	bad := submit
	bad.Starters = map[int]string{0: sa[0].ID}
	if _, err := svc.SaveSheet(ctx, clubB.ID, fixB[0].ID, bad, false); err == nil {
		t.Fatal("incomplete sheets can't be submitted")
	}
	draft := must(svc.SaveSheet(ctx, clubB.ID, fixB[0].ID, SheetSave{Formation: "4-3-3", Starters: map[int]string{0: sb[8].ID}}, false))
	if draft.Sheet.Status != domain.SheetDraft || draft.Sheet.Formation != "4-3-3" || len(draft.Sheet.Starters) != 1 {
		t.Fatalf("draft: %+v", draft.Sheet)
	}
	// A club can field fewer than 11 people: ten starters submit fine.
	few := submit
	few.Starters = map[int]string{}
	for i, id := range starters {
		if i != 3 {
			few.Starters[i] = id
		}
	}
	if ed := must(svc.SaveSheet(ctx, clubB.ID, fixB[0].ID, few, false)); ed.Sheet.Status != domain.SheetSubmitted || len(ed.Sheet.Starters) != 10 {
		t.Fatalf("a sheet with 10 starters should submit: %+v", ed.Sheet)
	}
	must(svc.SaveSheet(ctx, clubB.ID, fixB[0].ID, submit, false))

	// B approves the release; the player signs.
	if _, err := svc.ApproveRelease(ctx, mgrB, k3.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SignContract(ctx, starUser, k3.ID, SignInput{Signature: star.Gamertag, Consent: true}); err != nil {
		t.Fatal(err)
	}
	moved := must(svc.GetPlayer(ctx, star.ID))
	if *moved.ClubID != clubA.ID || *moved.ShirtNumber != 11 && *moved.ShirtNumber == 0 {
		t.Fatalf("moved: %+v", moved)
	}
	after := must(svc.GetSheetEditor(ctx, clubB.ID, fixB[0].ID, false))
	if after.Sheet.Status != domain.SheetDraft || len(after.Sheet.Starters) != 10 {
		t.Fatalf("B's sheet should be reopened without the star: status=%s starters=%d", after.Sheet.Status, len(after.Sheet.Starters))
	}
	if !strings.Contains(after.Sheet.ReviewReason, "moved") {
		t.Errorf("review reason: %q", after.Sheet.ReviewReason)
	}
	if mail.count("left your club") != 1 {
		t.Errorf("B's manager should be told about the transfer, got %d", mail.count("left your club"))
	}

	// The shirt number clash is resolved: A already had #11 (ST).
	taken := must(svc.store.TakenShirts(ctx, clubA.ID))
	if len(taken) != 16 {
		t.Errorf("A's squad should have 16 distinct shirts, has %d", len(taken))
	}

	// ---- decline, reject, withdraw ------------------------------------------
	k4 := must(svc.MakeOffer(ctx, mgrB, OfferInput{PlayerID: sa[2].ID, EndDate: endDate, Terms: "Please."}))
	declined := must(svc.DeclineRelease(ctx, mgrA, k4.ID, "Not this year"))
	if declined.Status != domain.ContractReleaseDeclined || declined.Reason != "Not this year" {
		t.Fatalf("declined: %+v", declined)
	}
	k5 := must(svc.MakeOffer(ctx, mgrB, OfferInput{PlayerID: sa[3].ID, EndDate: endDate, Terms: "Please."}))
	if w := must(svc.WithdrawOffer(ctx, mgrB, k5.ID)); w.Status != domain.ContractWithdrawn {
		t.Fatalf("withdrawn: %+v", w)
	}
	if _, err := svc.WithdrawOffer(ctx, mgrB, k5.ID); err == nil {
		t.Fatal("withdrawing twice should fail")
	}
	// Reject: the free-agent path.
	fa2User := newUser(t, pool, "fa2@example.com")
	fa2 := must(svc.CreateMyPlayer(ctx, fa2User, MyPlayerInput{Gamertag: "Wanderer", PrimaryPosition: "CM"}))
	k6 := must(svc.MakeOffer(ctx, mgrB, OfferInput{PlayerID: fa2.ID, EndDate: endDate, Terms: "Join."}))
	if r := must(svc.RejectOffer(ctx, fa2User, k6.ID, "No thanks")); r.Status != domain.ContractRejected {
		t.Fatalf("rejected: %+v", r)
	}
	// Staff can close a stuck offer.
	k7 := must(svc.MakeOffer(ctx, mgrB, OfferInput{PlayerID: fa2.ID, EndDate: endDate, Terms: "Join."}))
	if w := must(svc.AdminWithdrawOffer(ctx, mgrA, k7.ID)); w.Status != domain.ContractWithdrawn {
		t.Fatalf("admin withdraw: %+v", w)
	}

	// An offer left open stays open (nothing closes it).
	must(svc.MakeOffer(ctx, mgrB, OfferInput{PlayerID: fa2.ID, EndDate: endDate, Terms: "Join."}))

	// ---- team sheet lock at kick-off ------------------------------------------
	ko := fixB[0].KickoffAt
	now = ko.Add(time.Minute)
	if _, err := svc.SaveSheet(ctx, clubB.ID, fixB[0].ID, submit, false); err == nil {
		t.Fatal("sheets lock at kick-off")
	} else {
		status(t, err, http.StatusConflict, "sheet after kick-off")
	}
	if _, err := svc.GetSheetEditor(ctx, clubB.ID, fixB[0].ID, true); err != nil {
		t.Fatal(err)
	}
	locked := must(svc.GetSheetEditor(ctx, clubB.ID, fixB[0].ID, false))
	if !locked.Locked {
		t.Fatal("the editor should report the lock")
	}
	staffEdit := must(svc.GetSheetEditor(ctx, clubB.ID, fixB[0].ID, true))
	if staffEdit.Locked {
		t.Fatal("staff can still edit at kick-off")
	}
}

func TestAdminRegistrationRules(t *testing.T) {
	curT = t
	pool := testdb.New(t)
	ctx := context.Background()
	svc := New(store.New(pool), nil, "")

	if _, err := svc.CreatePlayer(ctx, PlayerInput{Gamertag: "Early", PrimaryPosition: "ST", ClubID: "x"}); err == nil {
		t.Fatal("registering before a season exists should fail")
	}
	sea := must(svc.CreateSeason(ctx, SeasonInput{Number: 1, Name: "Season 01"}))
	div := must(svc.CreateDivision(ctx, sea.ID, DivisionInput{Name: "Div", PlayoffSpots: 0}))
	a := must(svc.CreateClub(ctx, ClubInput{Name: "A Club", Short: "AC", DivisionID: div.ID}))
	b := must(svc.CreateClub(ctx, ClubInput{Name: "B Club", Short: "BC", DivisionID: div.ID}))

	p := must(svc.CreatePlayer(ctx, PlayerInput{Gamertag: "Solo", PrimaryPosition: "GK", ClubID: a.ID, Shirt: 1}))
	if *p.ShirtNumber != 1 || p.ClubID == nil || *p.ClubID != a.ID {
		t.Fatalf("registered: %+v", p)
	}
	if _, err := svc.CreatePlayer(ctx, PlayerInput{Gamertag: "Duo", PrimaryPosition: "ST", ClubID: a.ID, Shirt: 1}); err == nil {
		t.Fatal("a shirt number can't be shared")
	} else {
		status(t, err, http.StatusConflict, "shared shirt")
	}
	// The failed creation must not leave a half-made player behind.
	if list := must(svc.ListPlayers(ctx, store.PlayerFilter{Query: "Duo"})); len(list) != 0 {
		t.Fatalf("a failed registration left a player behind: %+v", list)
	}
	auto := must(svc.CreatePlayer(ctx, PlayerInput{Gamertag: "Auto", PrimaryPosition: "ST", ClubID: a.ID}))
	if *auto.ShirtNumber != 2 {
		t.Fatalf("no preference should take the first free number, got %d", *auto.ShirtNumber)
	}
	if _, err := svc.RegisterPlayer(ctx, p.ID, b.ID, 5, ""); err == nil {
		t.Fatal("a registered player must be released before joining another club")
	} else {
		status(t, err, http.StatusConflict, "double registration")
	}
	released := must(svc.ReleasePlayer(ctx, p.ID))
	if released.ClubID != nil {
		t.Fatal("released players are free agents")
	}
	moved := must(svc.RegisterPlayer(ctx, p.ID, b.ID, 1, "reserve"))
	if *moved.ClubID != b.ID || moved.SquadRole != "reserve" {
		t.Fatalf("moved: %+v", moved)
	}
	if _, err := svc.RegisterPlayer(ctx, p.ID, b.ID, 100, ""); err == nil {
		t.Fatal("shirt numbers stop at 99")
	}

	// A club with players can't be deleted; an empty one can, and a played one can't.
	if err := svc.DeleteClub(ctx, a.ID); err == nil {
		t.Fatal("a club with players can't be deleted")
	}
	empty := must(svc.CreateClub(ctx, ClubInput{Name: "Empty FC", Short: "EF"}))
	if err := svc.DeleteClub(ctx, empty.ID); err != nil {
		t.Fatalf("an unused club can be deleted: %v", err)
	}
	if err := svc.DeletePlayer(ctx, auto.ID); err != nil {
		t.Fatalf("a player with no history can be deleted: %v", err)
	}

	// Manager and account linking.
	boss := newUser(t, pool, "boss@example.com")
	c := must(svc.AddClubManager(ctx, a.ID, Invitee{Email: "boss@example.com"}, ""))
	if len(c.Managers) != 1 || c.Managers[0].Email != "boss@example.com" {
		t.Fatalf("manager: %+v", c)
	}
	if _, err := svc.AddClubManager(ctx, a.ID, Invitee{}, ""); err == nil {
		t.Fatal("adding nobody should be refused")
	}
	c = must(svc.RemoveClubManager(ctx, a.ID, boss))
	if len(c.Managers) != 0 {
		t.Fatal("removing the manager leaves none")
	}
	if _, err := svc.RemoveClubManager(ctx, a.ID, boss); err == nil {
		t.Fatal("removing someone who isn't a manager should fail")
	} else {
		status(t, err, http.StatusNotFound, "remove a non-manager")
	}
	if _, err := svc.LinkPlayerUser(ctx, p.ID, Invitee{UserID: "00000000-0000-0000-0000-000000000000"}, ""); err == nil {
		t.Fatal("linking to an account that doesn't exist should fail")
	}

	// Season rules.
	if _, err := svc.SetSeasonStatus(ctx, sea.ID, domain.SeasonPlayoffs); err == nil {
		t.Fatal("a season in setup can't jump to playoffs")
	}
	bare := must(svc.CreateSeason(ctx, SeasonInput{Number: 9, Name: "Bare"}))
	must(svc.CreateDivision(ctx, bare.ID, DivisionInput{Name: "Empty", PlayoffSpots: 0}))
	if _, err := svc.SetSeasonStatus(ctx, bare.ID, domain.SeasonActive); err == nil {
		t.Fatal("a season needs a division with 2 clubs to start")
	}
	must(svc.SetSeasonStatus(ctx, sea.ID, domain.SeasonActive))
	s2 := must(svc.CreateSeason(ctx, SeasonInput{Number: 2, Name: "Season 02"}))
	d2 := must(svc.CreateDivision(ctx, s2.ID, DivisionInput{Name: "Div", PlayoffSpots: 2}))
	must(svc.SetDivisionClubs(ctx, d2.ID, []string{a.ID, b.ID}))
	if _, err := svc.SetSeasonStatus(ctx, s2.ID, domain.SeasonActive); err == nil {
		t.Fatal("two seasons can't be live at once")
	}
}

// The season sets the schedule, divisions follow it, and prizes are whatever
// the organiser lists.
func TestSeasonScheduleAndPrizes(t *testing.T) {
	curT = t
	pool := testdb.New(t)
	ctx := context.Background()
	svc := New(store.New(pool), &fakeMail{}, "https://site.example")
	svc.now = func() time.Time { return time.Date(2026, 10, 12, 9, 0, 0, 0, domain.Lagos) } // a Monday

	// A season with no schedule gets Sundays at 20:00 and 20:30.
	plain := must(svc.CreateSeason(ctx, SeasonInput{Number: 1, Name: "Plain"}))
	if fmt.Sprint(plain.MatchSlots) != "[{0 20:00} {0 20:30}]" || plain.PrizeCurrency != "$" || plain.Prizes == nil || len(plain.Prizes) != 0 {
		t.Fatalf("defaults: %+v", plain)
	}
	for name, in := range map[string]SeasonInput{
		"bad weekday": {Number: 2, Name: "Bad", MatchSlots: []domain.MatchSlot{{Day: 7, Time: "20:00"}}},
		"bad time":    {Number: 2, Name: "Bad", MatchSlots: []domain.MatchSlot{{Day: 1, Time: "8pm"}}},
		"no slots":    {Number: 2, Name: "Bad", MatchSlots: []domain.MatchSlot{}},
	} {
		if _, err := svc.CreateSeason(ctx, in); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}

	// As many slots as the organiser likes, in any order, even the same time twice.
	sea := must(svc.CreateSeason(ctx, SeasonInput{Number: 3, Name: "Busy", MatchSlots: []domain.MatchSlot{
		{Day: 6, Time: "18:00"}, {Day: 2, Time: "19:00"}, {Day: 4, Time: "20:00"}, {Day: 2, Time: "19:00"},
	}}))
	if fmt.Sprint(sea.MatchSlots) != "[{2 19:00} {2 19:00} {4 20:00} {6 18:00}]" {
		t.Fatalf("schedule: %+v", sea.MatchSlots)
	}
	div := must(svc.CreateDivision(ctx, sea.ID, DivisionInput{Name: "Premier", PlayoffSpots: 2}))
	if fmt.Sprint(div.MatchSlots) != fmt.Sprint(sea.MatchSlots) {
		t.Fatalf("a division follows its season: %+v", div)
	}
	for i, n := range []string{"Alpha FC", "Bravo FC", "Cobra FC", "Delta FC"} {
		must(svc.CreateClub(ctx, ClubInput{Name: n, Short: fmt.Sprintf("C%d", i), DivisionID: div.ID}))
	}
	plan := must(svc.PreviewFixtures(ctx, div.ID, FixtureRequest{FirstDate: "2026-10-12"}))
	if len(plan.Fixtures) != 12 {
		t.Fatalf("%d fixtures, want 12", len(plan.Fixtures))
	}
	// 12 matches at 4 a week: Tue 13 (two at 19:00), Thu 15, Sat 17, then the same for two more weeks.
	var got12 []string
	for _, f := range plan.Fixtures {
		got12 = append(got12, f.KickoffAt.In(domain.Lagos).Format("Mon 2 15:04"))
	}
	if g := fmt.Sprint(got12[:5]); g != "[Tue 13 19:00 Tue 13 19:00 Thu 15 20:00 Sat 17 18:00 Tue 20 19:00]" {
		t.Errorf("first kick-offs: %s", g)
	}
	if last := got12[len(got12)-1]; last != "Sat 31 18:00" {
		t.Errorf("last kick-off %q, want Sat 31 18:00", last)
	}

	// Editing the season changes the schedule; leaving it out keeps it.
	up := must(svc.UpdateSeason(ctx, sea.ID, SeasonInput{Name: "Busy 2"}))
	if up.Name != "Busy 2" || len(up.MatchSlots) != 4 {
		t.Fatalf("an edit without a schedule keeps it: %+v", up)
	}
	up = must(svc.UpdateSeason(ctx, sea.ID, SeasonInput{Name: "Busy 2", MatchSlots: []domain.MatchSlot{{Day: 1, Time: "21:00"}}}))
	if fmt.Sprint(up.MatchSlots) != "[{1 21:00}]" {
		t.Fatalf("changed schedule: %+v", up)
	}

	// Prizes: any labels, kept in order, replaced as a whole.
	if _, err := svc.SetPrizes(ctx, sea.ID, PrizesInput{Prizes: []PrizeInput{{Label: "x", Amount: 5}}}); err == nil {
		t.Error("a one-letter prize name should be refused")
	}
	if _, err := svc.SetPrizes(ctx, sea.ID, PrizesInput{Prizes: []PrizeInput{{Label: "Winner", Amount: -1}}}); err == nil {
		t.Error("a negative prize should be refused")
	}
	got := must(svc.SetPrizes(ctx, sea.ID, PrizesInput{Currency: "NGN", Prizes: []PrizeInput{
		{Label: "Playoffs Winner", Amount: 600}, {Label: "Highest Goal Scorer", Amount: 100}, {Label: "Best Defender", Amount: 50},
	}}))
	if got.PrizeCurrency != "NGN" || len(got.Prizes) != 3 || got.Prizes[0].Label != "Playoffs Winner" || got.Prizes[2].Amount != 50 || len(got.Divisions) != 1 {
		t.Fatalf("prizes: %+v", got)
	}
	got = must(svc.SetPrizes(ctx, sea.ID, PrizesInput{Prizes: []PrizeInput{{Label: "Regular Season Winner", Amount: 200}}}))
	if len(got.Prizes) != 1 || got.PrizeCurrency != "$" {
		t.Fatalf("replaced prizes: %+v", got)
	}
	sc := must(svc.ResolveScope(ctx, ""))
	if sc.Season.ID != sea.ID || len(sc.Season.Prizes) != 1 || sc.Season.Prizes[0].Label != "Regular Season Winner" {
		t.Fatalf("the public scope carries the season's prizes: %+v", sc.Season)
	}
	if none := must(svc.SetPrizes(ctx, sea.ID, PrizesInput{})); len(none.Prizes) != 0 {
		t.Fatalf("clearing: %+v", none.Prizes)
	}
}

func intp(n int) *int { return &n }

// TestRules covers validation, the admin/public split (drafts and empty
// sections hidden from PublicRules) and error wrapping for the rulebook.
func TestRules(t *testing.T) {
	curT = t
	ctx := context.Background()
	pool := testdb.New(t)
	svc := New(store.New(pool), nil, "")

	if _, err := svc.CreateRuleSection(ctx, RuleSectionInput{Number: "", Title: "No number"}); err == nil {
		t.Error("an empty section number should be refused")
	}
	if _, err := svc.CreateRuleSection(ctx, RuleSectionInput{Number: "1.0", Title: "x"}); err == nil {
		t.Error("a one-letter section title should be refused")
	}

	draftOnly := must(svc.CreateRuleSection(ctx, RuleSectionInput{Number: "90.0", Title: "Draft-only section", SortOrder: 90}))
	live := must(svc.CreateRuleSection(ctx, RuleSectionInput{Number: "91.0", Title: "Live section", SortOrder: 91}))

	if _, err := svc.CreateRuleItem(ctx, draftOnly.ID, RuleItemInput{Number: "90.1", Body: ""}); err == nil {
		t.Error("an empty rule body should be refused")
	}
	if _, err := svc.CreateRuleItem(ctx, "not-a-real-section", RuleItemInput{Number: "x", Body: "body"}); err == nil {
		t.Error("creating a rule under a missing section should fail")
	}

	draftItem := must(svc.CreateRuleItem(ctx, draftOnly.ID, RuleItemInput{Number: "90.1", Body: "Not published yet.", Active: false}))
	liveItem := must(svc.CreateRuleItem(ctx, live.ID, RuleItemInput{Number: "91.1", Body: "Published rule.", Active: true}))

	admin := must(svc.AdminRules(ctx))
	foundDraft, foundLive := false, false
	for _, sec := range admin {
		if sec.ID == draftOnly.ID {
			foundDraft = true
			if len(sec.Items) != 1 || sec.Items[0].Active {
				t.Errorf("admin view should still show the draft section and its inactive item: %+v", sec)
			}
		}
		if sec.ID == live.ID {
			foundLive = true
		}
	}
	if !foundDraft || !foundLive {
		t.Fatalf("admin rules should list every section, found draft=%v live=%v", foundDraft, foundLive)
	}

	public := must(svc.PublicRules(ctx))
	for _, sec := range public {
		if sec.ID == draftOnly.ID {
			t.Errorf("a section with only inactive items should be hidden from the public rulebook: %+v", sec)
		}
		for _, it := range sec.Items {
			if !it.Active {
				t.Errorf("an inactive item leaked into the public rulebook: %+v", it)
			}
		}
	}
	var publicLive *domain.RuleSection
	for i := range public {
		if public[i].ID == live.ID {
			publicLive = &public[i]
		}
	}
	if publicLive == nil || len(publicLive.Items) != 1 || publicLive.Items[0].ID != liveItem.ID {
		t.Fatalf("the live section with its active item should be public: %+v", publicLive)
	}

	// Publishing the draft item makes its section appear publicly too.
	if _, err := svc.UpdateRuleItem(ctx, draftItem.ID, RuleItemInput{Number: "90.1", Body: "Now published.", Active: true}); err != nil {
		t.Fatalf("update rule item: %v", err)
	}
	public = must(svc.PublicRules(ctx))
	found := false
	for _, sec := range public {
		if sec.ID == draftOnly.ID {
			found = true
		}
	}
	if !found {
		t.Error("a section whose only item was just published should now be public")
	}

	if err := svc.DeleteRuleItem(ctx, liveItem.ID); err != nil {
		t.Fatalf("delete rule item: %v", err)
	}
	if err := svc.DeleteRuleSection(ctx, live.ID); err != nil {
		t.Fatalf("delete rule section: %v", err)
	}
	if err := svc.DeleteRuleSection(ctx, live.ID); err == nil {
		t.Error("deleting an already-deleted section should fail")
	}
}
