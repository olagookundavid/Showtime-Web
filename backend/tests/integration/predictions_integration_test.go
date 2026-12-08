package tests_integration

// Integration coverage for fan predictions. The repository is almost all
// hand-written SQL, so this runs the whole flow against a real, fully-migrated
// schema: build a round, fans pick, plays arrive, results are confirmed, picks
// settle onto the leaderboard — plus the edge cases that matter (limits, locks,
// un-confirm, void, a match confirmed with no play log).
//
// Fixtures are ZZPRED-prefixed and removed before and after. Skipped
// automatically when TEST_DB_DSN is unset; see fantasy_repo_integration_test.go
// for how to run.

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"showtime-backend/internal/domain"
	"showtime-backend/internal/dto"
	"showtime-backend/internal/ports"
	"showtime-backend/internal/services"

	"github.com/jackc/pgx/v5/pgxpool"
)

func predPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv("TEST_DB_DSN"))
	if dsn == "" {
		t.Skip("TEST_DB_DSN not set")
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	cleanPredFixtures(t, pool)
	t.Cleanup(func() {
		cleanPredFixtures(t, pool)
		pool.Close()
	})
	return pool
}

func cleanPredFixtures(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	for _, q := range []string{
		`DELETE FROM prediction_rounds WHERE name LIKE 'ZZPRED%'`,
		`DELETE FROM users WHERE email LIKE 'zzpred-%'`,
		`DELETE FROM matches WHERE competition_id IN (SELECT id FROM competitions WHERE name LIKE 'ZZPRED%')`,
		`DELETE FROM competitions WHERE name LIKE 'ZZPRED%'`,
		`DELETE FROM players WHERE name LIKE 'ZZPRED%'`,
		`DELETE FROM teams WHERE name LIKE 'ZZPRED%'`,
		`DELETE FROM event_days WHERE title LIKE 'ZZPRED%'`,
		`UPDATE prediction_settings SET points = '{}'`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("clean prediction fixtures: %v", err)
		}
	}
}

type predFx struct {
	t    *testing.T
	pool *pgxpool.Pool
	svc  *services.PredictionService
	ctx  context.Context

	comp               string
	home, away         string
	mOpen, mDone, mLog string // matches: stays open | gets played | finished with no play log
	ph1, ph2, pa1, pa2 string
	u1, u2, staff      string
}

func (f *predFx) one(q string, args ...any) string {
	f.t.Helper()
	var id string
	if err := f.pool.QueryRow(f.ctx, q, args...).Scan(&id); err != nil {
		f.t.Fatalf("fixture insert failed: %v\n%s", err, q)
	}
	return id
}

func (f *predFx) exec(q string, args ...any) {
	f.t.Helper()
	if _, err := f.pool.Exec(f.ctx, q, args...); err != nil {
		f.t.Fatalf("exec failed: %v\n%s", err, q)
	}
}

func newPredFx(t *testing.T) *predFx {
	pool := predPool(t)
	f := &predFx{t: t, pool: pool, ctx: context.Background(),
		svc: services.NewPredictionService(ports.NewPredictionRepository(pool))}

	f.comp = f.one(`INSERT INTO competitions (name) VALUES ('ZZPRED Cup') RETURNING id::text`)
	f.home = f.one(`INSERT INTO teams (name, short_name) VALUES ('ZZPRED Home', 'ZPH') RETURNING id::text`)
	f.away = f.one(`INSERT INTO teams (name, short_name) VALUES ('ZZPRED Away', 'ZPA') RETURNING id::text`)
	match := func() string {
		return f.one(`INSERT INTO matches (competition_id, home_team_id, away_team_id, date, time, status)
			VALUES ($1, $2, $3, '2099-01-01', '13:00', 'SCHEDULED') RETURNING id::text`, f.comp, f.home, f.away)
	}
	f.mOpen, f.mDone, f.mLog = match(), match(), match()

	player := func(name, team string, jersey int) string {
		return f.one(`INSERT INTO players (name, team_id, jersey_number, position) VALUES ($1, $2, $3, 'WR') RETURNING id::text`, name, team, jersey)
	}
	f.ph1, f.ph2 = player("ZZPRED Hank Home", f.home, 1), player("ZZPRED Hugo Home", f.home, 2)
	f.pa1, f.pa2 = player("ZZPRED Abe Away", f.away, 11), player("ZZPRED Ace Away", f.away, 12)
	for _, m := range []string{f.mOpen, f.mDone, f.mLog} {
		for _, p := range []struct{ team, player string }{{f.home, f.ph1}, {f.home, f.ph2}, {f.away, f.pa1}, {f.away, f.pa2}} {
			f.exec(`INSERT INTO match_team_sheets (match_id, team_id, player_id) VALUES ($1, $2, $3)`, m, p.team, p.player)
		}
	}

	user := func(name, email, role string) string {
		return f.one(`INSERT INTO users (full_name, email, role) VALUES ($1, $2, $3) RETURNING id::text`, name, email, role)
	}
	f.u1 = user("Una Fan", "zzpred-u1@example.com", "user")
	f.u2 = user("Ubu Fan", "zzpred-u2@example.com", "player")
	f.staff = user("Sam Staff", "zzpred-staff@example.com", "admin")
	return f
}

// play inserts a play-log row with the running score after it.
func (f *predFx) play(matchID string, seq int, playType, result, offense, qb, target string, homeAfter, awayAfter int) {
	f.exec(`INSERT INTO game_plays (match_id, seq, play_type, result, offense_team_id, off_qb_id, target_id, home_score_after, away_score_after)
		VALUES ($1, $2, $3, $4, $5, NULLIF($6, '')::uuid, NULLIF($7, '')::uuid, $8, $9)`,
		matchID, seq, playType, result, offense, qb, target, homeAfter, awayAfter)
}

func findMarket(t *testing.T, card *dto.PredictionCard, matchID string, kind domain.PredictionKind, side string) dto.PredictionMarketView {
	t.Helper()
	for _, m := range card.Matches {
		if m.MatchID != matchID {
			continue
		}
		for _, mk := range m.Markets {
			if mk.Kind == string(kind) && mk.TeamSide == side {
				return mk
			}
		}
	}
	t.Fatalf("no %s market (side %q) for match %s on the card", kind, side, matchID)
	return dto.PredictionMarketView{}
}

func findMatch(t *testing.T, card *dto.PredictionCard, matchID string) dto.PredictionMatchView {
	t.Helper()
	for _, m := range card.Matches {
		if m.MatchID == matchID {
			return m
		}
	}
	t.Fatalf("match %s not on the card", matchID)
	return dto.PredictionMatchView{}
}

func pick(marketID string, p domain.Pick, banker bool) dto.SavePickRequest {
	return dto.SavePickRequest{MarketID: marketID, Pick: p, Banker: banker}
}

func boardRow(t *testing.T, lb *dto.PredictionLeaderboard, userID string) dto.PredictionLeaderboardRow {
	t.Helper()
	for _, r := range lb.Rows {
		if r.UserID == userID {
			return r
		}
	}
	t.Fatalf("user %s is not on the leaderboard", userID)
	return dto.PredictionLeaderboardRow{}
}

func wantState(t *testing.T, label string, mk dto.PredictionMarketView, state domain.PickState, points int, settled bool) {
	t.Helper()
	if mk.Mine == nil {
		t.Fatalf("%s: no pick found", label)
	}
	if mk.Mine.State != string(state) || mk.Mine.Points != points || mk.Mine.Settled != settled {
		t.Errorf("%s: state=%s points=%d settled=%v, want %s/%d/%v", label, mk.Mine.State, mk.Mine.Points, mk.Mine.Settled, state, points, settled)
	}
}

func TestPredictions_FullFlow(t *testing.T) {
	f := newPredFx(t)
	svc, ctx := f.svc, f.ctx

	// ── Build the round ────────────────────────────────────────────────────
	// This flow checks per-match locking, so close the round after the last match
	// rather than at the first kickoff (the default).
	farFuture := time.Date(2099, 12, 31, 0, 0, 0, 0, time.UTC)
	adminRound, err := svc.CreateRound(ctx, dto.CreatePredictionRoundRequest{
		Name: "ZZPRED Gameweek 1", TiebreakerMatchID: &f.mDone, ClosesAt: &farFuture,
	})
	if err != nil {
		t.Fatalf("create round: %v", err)
	}
	roundID := adminRound.Round.ID
	if adminRound.Round.Status != "DRAFT" || adminRound.BonusPicks != 3 || adminRound.Bankers != 1 {
		t.Fatalf("new round defaults wrong: %+v", adminRound)
	}

	adminRound, err = svc.GenerateMarkets(ctx, roundID, dto.GenerateMarketsRequest{MatchIDs: []string{f.mOpen, f.mDone, f.mLog}})
	if err != nil {
		t.Fatalf("generate markets: %v", err)
	}
	if len(adminRound.Matches) != 3 {
		t.Fatalf("round has %d matches, want 3", len(adminRound.Matches))
	}
	for _, m := range adminRound.Matches {
		if len(m.Markets) != 7 {
			t.Errorf("match %s has %d questions, want 7 (winner, total, first score, first TD, match XP, 2x team XP)", m.MatchID, len(m.Markets))
		}
		for _, mk := range m.Markets {
			if mk.Line != nil {
				if err := domain.ValidateMarket(domain.PredictionMarket{Kind: domain.PredictionKind(mk.Kind), Line: mk.Line, TeamSide: mk.TeamSide, FeaturedPlayerIDs: []string{"x"}}); err != nil {
					t.Errorf("generated line %v on %s is not a valid half-point line: %v", *mk.Line, mk.Kind, err)
				}
			}
			if mk.Kind == "FIRST_TD" && len(mk.Players) != 4 {
				t.Errorf("first-TD has %d named players, want 4 (2 per team)", len(mk.Players))
			}
		}
	}
	// Generating again must not duplicate anything.
	again, err := svc.GenerateMarkets(ctx, roundID, dto.GenerateMarketsRequest{MatchIDs: []string{f.mOpen}})
	if err != nil {
		t.Fatalf("regenerate: %v", err)
	}
	for _, m := range again.Matches {
		if len(m.Markets) != 7 {
			t.Errorf("after regenerating, match %s has %d questions, want 7", m.MatchID, len(m.Markets))
		}
	}

	// Fans can't see a draft.
	if _, err := svc.GetCard(ctx, roundID, f.u1); !errors.Is(err, services.ErrPredictionNotFound) {
		t.Fatalf("a draft round must be invisible to fans, got %v", err)
	}
	if rounds, _ := svc.ListRounds(ctx); len(rounds) != 0 {
		for _, r := range rounds {
			if r.ID == roundID {
				t.Fatal("a draft round must not appear in the fan list")
			}
		}
	}
	if _, err := svc.SaveCard(ctx, f.u1, roundID, dto.SaveCardRequest{}); !errors.Is(err, services.ErrPredictionNotFound) {
		t.Fatalf("saving a card on a draft round must fail, got %v", err)
	}

	if _, err := svc.PublishRound(ctx, roundID); err != nil {
		t.Fatalf("publish: %v", err)
	}
	card, err := svc.GetCard(ctx, roundID, "")
	if err != nil {
		t.Fatalf("card: %v", err)
	}
	if card.Me != nil {
		t.Error("a signed-out visitor must not get a 'me' block")
	}
	if card.Tiebreaker == nil || card.Tiebreaker.MatchID != f.mDone {
		t.Errorf("tie-breaker missing from card: %+v", card.Tiebreaker)
	}

	mkt := func(matchID string, kind domain.PredictionKind, side string) string {
		return findMarket(t, card, matchID, kind, side).ID
	}
	resOpen := mkt(f.mOpen, domain.PredMatchResult, "")
	resDone := mkt(f.mDone, domain.PredMatchResult, "")
	resLog := mkt(f.mLog, domain.PredMatchResult, "")
	totalDone := mkt(f.mDone, domain.PredTotalOU, "")
	firstScoreDone := mkt(f.mDone, domain.PredFirstScore, "")
	firstTDDone := mkt(f.mDone, domain.PredFirstTD, "")
	matchXPDone := mkt(f.mDone, domain.PredMatchXPOU, "")
	firstScoreLog := mkt(f.mLog, domain.PredFirstScore, "")

	// ── Picks: limits and validation ───────────────────────────────────────
	tb20, tb25 := 20, 25
	bonusFour := dto.SaveCardRequest{Picks: []dto.SavePickRequest{
		pick(totalDone, domain.Pick{Choice: domain.ChoiceOver}, false),
		pick(firstScoreDone, domain.Pick{Side: domain.SideHome}, false),
		pick(firstTDDone, domain.Pick{PlayerID: f.ph1}, false),
		pick(matchXPDone, domain.Pick{Choice: domain.ChoiceOver}, false),
	}}
	if _, err := svc.SaveCard(ctx, f.u1, roundID, bonusFour); !errors.Is(err, services.ErrPredictionInvalid) || !strings.Contains(err.Error(), "bonus") {
		t.Fatalf("4 bonus picks must be refused with a bonus-limit message, got %v", err)
	}
	twoBankers := dto.SaveCardRequest{Picks: []dto.SavePickRequest{
		pick(totalDone, domain.Pick{Choice: domain.ChoiceOver}, true),
		pick(firstScoreDone, domain.Pick{Side: domain.SideHome}, true),
	}}
	if _, err := svc.SaveCard(ctx, f.u1, roundID, twoBankers); err == nil || !strings.Contains(err.Error(), "banker") {
		t.Fatalf("two bankers must be refused, got %v", err)
	}
	if _, err := svc.SaveCard(ctx, f.u1, roundID, dto.SaveCardRequest{Picks: []dto.SavePickRequest{
		pick(totalDone, domain.Pick{Choice: "MAYBE"}, false),
	}}); !errors.Is(err, services.ErrPredictionInvalid) {
		t.Fatalf("an illegal pick must be refused, got %v", err)
	}
	if _, err := svc.SaveCard(ctx, f.u1, roundID, dto.SaveCardRequest{Picks: []dto.SavePickRequest{
		pick(firstTDDone, domain.Pick{PlayerID: f.pa2 /* not a featured option unless top-2 */}, false),
		pick("00000000-0000-0000-0000-000000000000", domain.Pick{Choice: domain.ChoiceOver}, false),
	}}); err == nil {
		t.Fatal("a pick on a question outside the round must be refused")
	}
	// Nothing from the failed saves may have been stored.
	if c, _ := svc.GetCard(ctx, roundID, f.u1); c.Me.PicksMade != 0 {
		t.Fatalf("failed saves left %d picks behind", c.Me.PicksMade)
	}

	// ── Picks: three fans play ─────────────────────────────────────────────
	save := func(user string, req dto.SaveCardRequest) *dto.PredictionCard {
		t.Helper()
		c, err := svc.SaveCard(ctx, user, roundID, req)
		if err != nil {
			t.Fatalf("save card for %s: %v", user, err)
		}
		return c
	}
	u1Card := save(f.u1, dto.SaveCardRequest{TiebreakerTotal: &tb20, Picks: []dto.SavePickRequest{
		pick(resDone, domain.Pick{Side: domain.SideHome, Band: "7-12"}, false),
		pick(resOpen, domain.Pick{Side: domain.SideHome}, false),
		pick(totalDone, domain.Pick{Choice: domain.ChoiceOver}, false),
		pick(firstScoreDone, domain.Pick{Side: domain.SideHome}, false),
		pick(firstTDDone, domain.Pick{PlayerID: f.ph1}, true), // banker
	}})
	if me := u1Card.Me; me == nil || me.PicksMade != 5 || me.BonusUsed != 3 || me.BankerUsed != 1 || me.BonusAllowed != 3 {
		t.Fatalf("u1 standing wrong: %+v", me)
	}
	if u1Card.Me.TiebreakerTotal == nil || *u1Card.Me.TiebreakerTotal != 20 {
		t.Errorf("tie-breaker not stored: %+v", u1Card.Me.TiebreakerTotal)
	}
	save(f.u2, dto.SaveCardRequest{TiebreakerTotal: &tb25, Picks: []dto.SavePickRequest{
		pick(resDone, domain.Pick{Side: domain.SideAway, Band: "1-6"}, false),
		pick(totalDone, domain.Pick{Choice: domain.ChoiceUnder}, false),
		pick(firstScoreDone, domain.Pick{Side: domain.SideAway}, false),
	}})
	save(f.staff, dto.SaveCardRequest{Picks: []dto.SavePickRequest{
		pick(resDone, domain.Pick{Side: domain.SideHome}, false),
		pick(resLog, domain.Pick{Side: domain.SideHome}, false),
		pick(firstScoreLog, domain.Pick{Side: domain.SideNone}, false), // will meet a match confirmed with no play log
	}})

	// Replacing a pick on an open market works, and clears the old one.
	c := save(f.u1, dto.SaveCardRequest{TiebreakerTotal: &tb20, Picks: []dto.SavePickRequest{
		pick(resDone, domain.Pick{Side: domain.SideHome, Band: "7-12"}, false),
		pick(resOpen, domain.Pick{Side: domain.SideAway, Band: "1-6"}, false), // changed
		pick(totalDone, domain.Pick{Choice: domain.ChoiceOver}, false),
		pick(firstScoreDone, domain.Pick{Side: domain.SideHome}, false),
		pick(firstTDDone, domain.Pick{PlayerID: f.ph1}, true),
	}})
	if got := findMarket(t, c, f.mOpen, domain.PredMatchResult, "").Mine; got == nil || got.Pick.Side != domain.SideAway || got.Pick.Band != "1-6" {
		t.Errorf("changed pick not stored: %+v", got)
	}
	// Dropping a pick from the request removes it.
	c = save(f.u1, dto.SaveCardRequest{TiebreakerTotal: &tb20, Picks: []dto.SavePickRequest{
		pick(resDone, domain.Pick{Side: domain.SideHome, Band: "7-12"}, false),
		pick(totalDone, domain.Pick{Choice: domain.ChoiceOver}, false),
		pick(firstScoreDone, domain.Pick{Side: domain.SideHome}, false),
		pick(firstTDDone, domain.Pick{PlayerID: f.ph1}, true),
	}})
	if findMarket(t, c, f.mOpen, domain.PredMatchResult, "").Mine != nil {
		t.Error("a pick omitted from the card should have been removed")
	}
	// Put it back for the rest of the test.
	save(f.u1, dto.SaveCardRequest{TiebreakerTotal: &tb20, Picks: []dto.SavePickRequest{
		pick(resDone, domain.Pick{Side: domain.SideHome, Band: "7-12"}, false),
		pick(resOpen, domain.Pick{Side: domain.SideHome}, false),
		pick(totalDone, domain.Pick{Choice: domain.ChoiceOver}, false),
		pick(firstScoreDone, domain.Pick{Side: domain.SideHome}, false),
		pick(firstTDDone, domain.Pick{PlayerID: f.ph1}, true),
	}})
	// Before kickoff nothing about other fans' picks is revealed.
	pre, _ := svc.GetCard(ctx, roundID, f.u2)
	if cr := findMarket(t, pre, f.mDone, domain.PredMatchResult, "").Crowd; cr != nil {
		t.Errorf("crowd split must stay hidden before kickoff, got %v", cr)
	}
	if pre.Round.Players != 3 {
		t.Errorf("round shows %d players, want 3", pre.Round.Players)
	}

	// Market edits are blocked once fans have picked.
	if _, err := svc.UpdateMarket(ctx, totalDone, dto.PredictionMarketRequest{Line: ptrF(44.5)}); !errors.Is(err, services.ErrPredictionConflict) {
		t.Errorf("editing a picked question must be a conflict, got %v", err)
	}
	if _, err := svc.DeleteMarket(ctx, totalDone); !errors.Is(err, services.ErrPredictionConflict) {
		t.Errorf("deleting a picked question must be a conflict, got %v", err)
	}
	if err := svc.DeleteRound(ctx, roundID); !errors.Is(err, services.ErrPredictionConflict) {
		t.Errorf("deleting a round with picks must be a conflict, got %v", err)
	}
	// An unpicked question can still be edited.
	if _, err := svc.UpdateMarket(ctx, matchXPDone, dto.PredictionMarketRequest{Line: ptrF(2.5)}); err != nil {
		t.Errorf("editing an unpicked question should work: %v", err)
	}
	if _, err := svc.UpdateMarket(ctx, matchXPDone, dto.PredictionMarketRequest{Line: ptrF(2)}); !errors.Is(err, services.ErrPredictionInvalid) {
		t.Errorf("a whole-number line must be refused, got %v", err)
	}

	// ── The match is played; stats arrive ──────────────────────────────────
	events := services.GlobalSSEBroker.Subscribe(services.PredictionRoundChannel(roundID))
	defer services.GlobalSSEBroker.Unsubscribe(services.PredictionRoundChannel(roundID), events)
	f.exec(`UPDATE matches SET date = '2001-01-01', status = 'FINISHED', home_score = 14, away_score = 7 WHERE id = $1`, f.mDone)
	f.play(f.mDone, 1, "TDP", "TD", f.home, f.ph2, f.ph1, 6, 0)
	f.play(f.mDone, 2, "XP-P", "XP", f.home, f.ph2, f.ph1, 7, 0)
	f.play(f.mDone, 3, "RUN", "TD", f.away, f.pa1, "", 7, 6)
	f.play(f.mDone, 4, "PAT-R", "XP", f.away, f.pa1, "", 7, 7)
	f.play(f.mDone, 5, "TDP", "TD", f.home, f.ph2, f.ph2, 13, 7)
	f.play(f.mDone, 6, "XP-P", "XP", f.home, f.ph2, f.ph1, 14, 7)
	if err := svc.RegradeMatch(ctx, f.mDone); err != nil {
		t.Fatalf("regrade: %v", err)
	}
	select {
	case msg := <-events:
		if !strings.Contains(msg, "predictions_updated") || !strings.Contains(msg, f.mDone) {
			t.Errorf("unexpected stream message: %q", msg)
		}
	case <-time.After(2 * time.Second):
		t.Error("no predictions_updated event reached the round stream")
	}

	// Finished but NOT confirmed: verdicts are provisional, nothing settles.
	c, err = svc.GetCard(ctx, roundID, f.u1)
	if err != nil {
		t.Fatal(err)
	}
	facts := findMatch(t, c, f.mDone).Facts
	if facts.Confirmed || !facts.HasPlayLog || facts.FirstScoreSide != "HOME" || facts.HomeXP != 2 || facts.AwayXP != 1 || facts.FirstTDPlayer != "ZZPRED Hank Home" {
		t.Errorf("facts wrong: %+v", facts)
	}
	wantState(t, "winner+band (finished, unconfirmed)", findMarket(t, c, f.mDone, domain.PredMatchResult, ""), domain.StateClinched, 8, false)
	wantState(t, "total over (21 < line)", findMarket(t, c, f.mDone, domain.PredTotalOU, ""), domain.StateBusted, 0, false)
	wantState(t, "first score", findMarket(t, c, f.mDone, domain.PredFirstScore, ""), domain.StateClinched, 2, false)
	wantState(t, "first TD with banker", findMarket(t, c, f.mDone, domain.PredFirstTD, ""), domain.StateClinched, 16, false)
	if c.Me.SettledPoints != 0 || c.Me.ProvisionalPoints != 26 {
		t.Errorf("u1 points: settled=%d provisional=%d, want 0/26", c.Me.SettledPoints, c.Me.ProvisionalPoints)
	}
	if cr := findMarket(t, c, f.mDone, domain.PredMatchResult, "").Crowd; cr["HOME"] != 2 || cr["AWAY"] != 1 {
		t.Errorf("crowd split after kickoff = %v, want HOME 2 / AWAY 1", cr)
	}
	// The leaderboard only counts settled points: nobody has any yet.
	lb, err := svc.Leaderboard(ctx, roundID, f.u1, 50, false)
	if err != nil {
		t.Fatalf("leaderboard: %v", err)
	}
	if r := boardRow(t, lb, f.u1); r.SettledPoints != 0 {
		t.Errorf("u1 has %d settled points before confirmation, want 0", r.SettledPoints)
	}

	// Pending list shows the match, with no warnings about a missing log.
	pending, err := svc.PendingMatches(ctx)
	if err != nil {
		t.Fatalf("pending: %v", err)
	}
	var sawDone, sawLog bool
	for _, p := range pending {
		switch p.MatchID {
		case f.mDone:
			sawDone = true
			if p.WaitingDays < 1 || len(p.Warnings) != 0 || p.RoundName != "ZZPRED Gameweek 1" {
				t.Errorf("pending entry for the played match is wrong: %+v", p)
			}
		case f.mLog:
			sawLog = true
		}
	}
	if !sawDone {
		t.Error("the finished, unconfirmed match should be on the pending list")
	}
	if sawLog {
		t.Error("a match that isn't finished must not be on the pending list")
	}

	// A match can't be confirmed before it is finished.
	if _, err := svc.ConfirmMatch(ctx, f.mOpen, f.staff, true); !errors.Is(err, services.ErrPredictionInvalid) {
		t.Errorf("confirming an unfinished match must be refused, got %v", err)
	}

	// ── Confirm: picks settle ──────────────────────────────────────────────
	if _, err := svc.ConfirmMatch(ctx, f.mDone, f.staff, true); err != nil {
		t.Fatalf("confirm: %v", err)
	}
	c, _ = svc.GetCard(ctx, roundID, f.u1)
	wantState(t, "winner+band settled", findMarket(t, c, f.mDone, domain.PredMatchResult, ""), domain.StateWon, 8, true)
	wantState(t, "total over settled", findMarket(t, c, f.mDone, domain.PredTotalOU, ""), domain.StateLost, 0, true)
	wantState(t, "first score settled", findMarket(t, c, f.mDone, domain.PredFirstScore, ""), domain.StateWon, 2, true)
	wantState(t, "first TD settled (banker)", findMarket(t, c, f.mDone, domain.PredFirstTD, ""), domain.StateWon, 16, true)
	if c.Me.SettledPoints != 26 {
		t.Errorf("u1 settled points = %d, want 26", c.Me.SettledPoints)
	}
	if !findMatch(t, c, f.mDone).Facts.Confirmed {
		t.Error("facts should show the match as confirmed")
	}
	if c.Tiebreaker == nil || c.Tiebreaker.ActualTotal == nil || *c.Tiebreaker.ActualTotal != 21 {
		t.Errorf("tie-breaker actual total wrong: %+v", c.Tiebreaker)
	}

	lb, _ = svc.Leaderboard(ctx, roundID, f.u2, 50, false)
	r1, r2, rs := boardRow(t, lb, f.u1), boardRow(t, lb, f.u2), boardRow(t, lb, f.staff)
	if r1.SettledPoints != 26 || r2.SettledPoints != 3 || rs.SettledPoints != 3 {
		t.Errorf("settled points u1/u2/staff = %d/%d/%d, want 26/3/3", r1.SettledPoints, r2.SettledPoints, rs.SettledPoints)
	}
	if !(r1.Rank < r2.Rank && r2.Rank < rs.Rank) {
		t.Errorf("ranks u1/u2/staff = %d/%d/%d: expected u1 first, then u2 (closer tie-breaker), then staff (none)", r1.Rank, r2.Rank, rs.Rank)
	}
	if r1.TiebreakerDiff == nil || *r1.TiebreakerDiff != 1 || r2.TiebreakerDiff == nil || *r2.TiebreakerDiff != 4 || rs.TiebreakerDiff != nil {
		t.Errorf("tie-breaker diffs wrong: u1=%v u2=%v staff=%v", r1.TiebreakerDiff, r2.TiebreakerDiff, rs.TiebreakerDiff)
	}
	if !r1.PrizeEligible || !r2.PrizeEligible || rs.PrizeEligible {
		t.Errorf("prize eligibility u1/u2/staff = %v/%v/%v, want true/true/false", r1.PrizeEligible, r2.PrizeEligible, rs.PrizeEligible)
	}
	if !r2.IsMe || r1.IsMe || lb.Me == nil || lb.Me.UserID != f.u2 {
		t.Errorf("'me' flags wrong: %+v / %+v", r2, lb.Me)
	}
	if r1.Name != "Una F." {
		t.Errorf("display name = %q, want %q (public boards shorten surnames)", r1.Name, "Una F.")
	}
	if r1.CorrectPicks != 3 || r1.SettledPicks != 4 {
		t.Errorf("u1 strike rate = %d/%d, want 3/4", r1.CorrectPicks, r1.SettledPicks)
	}
	elig, _ := svc.Leaderboard(ctx, roundID, "", 50, true)
	for _, r := range elig.Rows {
		if r.UserID == f.staff {
			t.Error("eligible_only must leave staff off the board")
		}
	}
	if rr := boardRow(t, elig, f.u2); rr.Rank != 2 {
		t.Errorf("with staff filtered out, u2 should be rank 2, got %d", rr.Rank)
	}
	season, err := svc.Leaderboard(ctx, "", f.u1, 50, false)
	if err != nil {
		t.Fatalf("season leaderboard: %v", err)
	}
	if boardRow(t, season, f.u1).SettledPoints != 26 || season.Scope != "season" || season.Me == nil {
		t.Errorf("season board wrong: %+v", season)
	}

	// ── Locked picks can't be changed ──────────────────────────────────────
	tb99 := 99
	c, err = svc.SaveCard(ctx, f.u1, roundID, dto.SaveCardRequest{TiebreakerTotal: &tb99, Picks: []dto.SavePickRequest{
		pick(resDone, domain.Pick{Side: domain.SideAway}, false), // locked: must be ignored
		pick(resOpen, domain.Pick{Side: domain.SideHome}, false),
	}})
	if err != nil {
		t.Fatalf("saving with locked picks in the request: %v", err)
	}
	if got := findMarket(t, c, f.mDone, domain.PredMatchResult, "").Mine; got == nil || got.Pick.Side != domain.SideHome {
		t.Errorf("a locked pick was changed: %+v", got)
	}
	if findMarket(t, c, f.mDone, domain.PredTotalOU, "").Mine == nil {
		t.Error("locked picks omitted from a save must be kept, not deleted")
	}
	if c.Me.TiebreakerTotal == nil || *c.Me.TiebreakerTotal != 20 {
		t.Errorf("tie-breaker changed after its match locked: %v", c.Me.TiebreakerTotal)
	}

	// ── Un-confirm: back to provisional ────────────────────────────────────
	if _, err := svc.ConfirmMatch(ctx, f.mDone, f.staff, false); err != nil {
		t.Fatal(err)
	}
	c, _ = svc.GetCard(ctx, roundID, f.u1)
	wantState(t, "winner+band after un-confirm", findMarket(t, c, f.mDone, domain.PredMatchResult, ""), domain.StateClinched, 8, false)
	lb, _ = svc.Leaderboard(ctx, roundID, "", 50, false)
	if boardRow(t, lb, f.u1).SettledPoints != 0 {
		t.Error("un-confirming must take the points back off the leaderboard")
	}

	// A correction while unconfirmed is picked up. The admin deletes the first
	// home touchdown and extra point; the score engine would rewrite the running
	// score on the rest of the log, so do the same here. Away now scores first.
	f.exec(`DELETE FROM game_plays WHERE match_id = $1 AND seq IN (1, 2)`, f.mDone)
	f.exec(`UPDATE game_plays SET home_score_after = home_score_after - 7 WHERE match_id = $1`, f.mDone)
	if err := svc.RegradeMatch(ctx, f.mDone); err != nil {
		t.Fatal(err)
	}
	c, _ = svc.GetCard(ctx, roundID, f.u1)
	if got := findMatch(t, c, f.mDone).Facts.FirstScoreSide; got != "AWAY" {
		t.Errorf("after the correction the first score should be AWAY, got %q", got)
	}
	wantState(t, "first score after a correction (un-clinches)", findMarket(t, c, f.mDone, domain.PredFirstScore, ""), domain.StateBusted, 0, false)
	wantState(t, "first TD after a correction (un-clinches)", findMarket(t, c, f.mDone, domain.PredFirstTD, ""), domain.StateBusted, 0, false)

	// ── Void ───────────────────────────────────────────────────────────────
	if _, err := svc.VoidMatch(ctx, f.mDone, true, ""); !errors.Is(err, services.ErrPredictionInvalid) {
		t.Errorf("voiding needs a reason, got %v", err)
	}
	if _, err := svc.VoidMatch(ctx, f.mDone, true, "Abandoned: lightning"); err != nil {
		t.Fatalf("void: %v", err)
	}
	c, _ = svc.GetCard(ctx, roundID, f.u1)
	wantState(t, "winner pick on a void match", findMarket(t, c, f.mDone, domain.PredMatchResult, ""), domain.StateVoid, 0, true)
	if f := findMatch(t, c, f.mDone).Facts; !f.Voided || f.VoidReason != "Abandoned: lightning" {
		t.Errorf("void facts wrong: %+v", f)
	}
	if _, err := svc.VoidMatch(ctx, f.mDone, false, ""); err != nil {
		t.Fatal(err)
	}

	// ── A match confirmed with no play log ─────────────────────────────────
	f.exec(`UPDATE matches SET date = '2001-01-02', status = 'FINISHED', home_score = 10, away_score = 3 WHERE id = $1`, f.mLog)
	pending, _ = svc.PendingMatches(ctx)
	for _, p := range pending {
		if p.MatchID == f.mLog {
			if len(p.Warnings) == 0 || !strings.Contains(p.Warnings[0], "play log") {
				t.Errorf("a finished match with no play log should warn about it: %+v", p.Warnings)
			}
		}
	}
	if err := svc.RegradeMatch(ctx, f.mLog); err != nil {
		t.Fatal(err)
	}
	c, _ = svc.GetCard(ctx, roundID, f.staff)
	// Score-based pick: provisional, but the play-log-based "no score" must NOT pay out.
	wantState(t, "winner on a finished match, unconfirmed", findMarket(t, c, f.mLog, domain.PredMatchResult, ""), domain.StateClinched, 3, false)
	if st := findMarket(t, c, f.mLog, domain.PredFirstScore, "").Mine.State; st != string(domain.StatePending) {
		t.Errorf("'no score' with no play log yet = %s, want PENDING (must not pay out)", st)
	}
	if _, err := svc.ConfirmMatch(ctx, f.mLog, f.staff, true); err != nil {
		t.Fatal(err)
	}
	c, _ = svc.GetCard(ctx, roundID, f.staff)
	wantState(t, "winner, confirmed", findMarket(t, c, f.mLog, domain.PredMatchResult, ""), domain.StateWon, 3, true)
	wantState(t, "'no score' confirmed with no play log", findMarket(t, c, f.mLog, domain.PredFirstScore, ""), domain.StateVoid, 0, true)

	// ── Odds and ends ──────────────────────────────────────────────────────
	// Event-day fixture list flags matches already in a round.
	ed := f.one(`INSERT INTO event_days (title, date) VALUES ('ZZPRED Day', '2099-01-01') RETURNING id::text`)
	f.exec(`UPDATE matches SET event_day_id = $1 WHERE id = $2`, ed, f.mOpen)
	opts, err := svc.EventDayMatches(ctx, ed)
	if err != nil {
		t.Fatalf("event day matches: %v", err)
	}
	found := false
	for _, o := range opts {
		if o.MatchID == f.mOpen {
			found = true
			if !o.InAnotherRound {
				t.Error("a match already in a round must be flagged")
			}
		}
	}
	if !found {
		t.Error("the event day's match is missing from the fixture list")
	}

	// Settings: valid changes apply to grading; invalid ones are refused.
	bad := domain.DefaultPredictionPoints()
	bad.Winner = -1
	if _, err := svc.SaveSettings(ctx, dto.PredictionSettings{Points: bad}); !errors.Is(err, services.ErrPredictionInvalid) {
		t.Errorf("negative points must be refused, got %v", err)
	}
	pp := domain.DefaultPredictionPoints()
	pp.Winner = 10
	if _, err := svc.SaveSettings(ctx, dto.PredictionSettings{Points: pp}); err != nil {
		t.Fatalf("save settings: %v", err)
	}
	if err := svc.RegradeMatch(ctx, f.mLog); err != nil {
		t.Fatal(err)
	}
	c, _ = svc.GetCard(ctx, roundID, f.staff)
	wantState(t, "winner under new points", findMarket(t, c, f.mLog, domain.PredMatchResult, ""), domain.StateWon, 10, true)
	if c.Points.Winner != 10 {
		t.Errorf("card shows winner points %d, want 10", c.Points.Winner)
	}

	// Closing a round stops further picks but keeps results.
	if _, err := svc.CloseRound(ctx, roundID); err != nil {
		t.Fatalf("close: %v", err)
	}
	if _, err := svc.SaveCard(ctx, f.u2, roundID, dto.SaveCardRequest{}); !errors.Is(err, services.ErrPredictionInvalid) {
		t.Errorf("saving to a closed round must be refused, got %v", err)
	}
	if _, err := svc.GetCard(ctx, roundID, f.u2); err != nil {
		t.Errorf("a closed round stays readable: %v", err)
	}
}

func ptrF(v float64) *float64 { return &v }

// Picking a match day builds the whole card and opens it: no manual fixture
// picking and no publish step.
func TestPredictions_RoundFromMatchDayGoesLive(t *testing.T) {
	f := newPredFx(t)
	svc, ctx := f.svc, f.ctx

	ed := f.one(`INSERT INTO event_days (title, date) VALUES ('ZZPRED Live Day', '2099-01-01') RETURNING id::text`)
	f.exec(`UPDATE matches SET event_day_id = $1 WHERE id IN ($2, $3)`, ed, f.mOpen, f.mDone)
	// mLog has no event_day_id but shares the day's date, which also counts as on the day.

	r, err := svc.CreateRound(ctx, dto.CreatePredictionRoundRequest{Name: "ZZPRED Auto", EventDayID: &ed})
	if err != nil {
		t.Fatalf("create from match day: %v", err)
	}
	if r.Round.Status != "OPEN" {
		t.Errorf("status = %s, want OPEN straight away", r.Round.Status)
	}
	if len(r.Matches) != 3 {
		t.Fatalf("round has %d matches, want all 3 on the day", len(r.Matches))
	}
	for _, m := range r.Matches {
		if len(m.Markets) != 7 {
			t.Errorf("match %s has %d questions, want 7", m.MatchID, len(m.Markets))
		}
	}
	if r.TiebreakerMatchID == nil {
		t.Error("a tie-breaker should default to the last match of the day")
	}
	if _, err := svc.GetCard(ctx, r.Round.ID, f.u1); err != nil {
		t.Errorf("fans should see the card immediately: %v", err)
	}

	// The same day can't be turned into a second round: its matches are taken.
	if _, err := svc.CreateRound(ctx, dto.CreatePredictionRoundRequest{Name: "ZZPRED Again", EventDayID: &ed}); !errors.Is(err, services.ErrPredictionInvalid) {
		t.Errorf("a day with every fixture already in a round must be refused, got %v", err)
	}
}

// An admin-written scenario: add it, fans pick, it locks once picked, the admin
// records the answer and confirms, and the right pick scores the scenario's own points.
func TestPredictions_CustomScenario(t *testing.T) {
	f := newPredFx(t)
	svc, ctx := f.svc, f.ctx

	ed := f.one(`INSERT INTO event_days (title, date) VALUES ('ZZPRED Scenario Day', '2099-01-01') RETURNING id::text`)
	f.exec(`UPDATE matches SET event_day_id = $1 WHERE id = $2`, ed, f.mOpen)
	f.exec(`UPDATE matches SET date = '2098-01-01' WHERE id IN ($1, $2)`, f.mDone, f.mLog) // keep the day to one match
	r, err := svc.CreateRound(ctx, dto.CreatePredictionRoundRequest{Name: "ZZPRED Scenarios", EventDayID: &ed})
	if err != nil {
		t.Fatal(err)
	}
	roundID := r.Round.ID

	// Bad scenarios are refused with a readable error.
	for name, req := range map[string]dto.PredictionMarketRequest{
		"one option":  {MatchID: f.mOpen, Kind: "CUSTOM", Question: "Safety?", Options: []string{"Yes"}, Points: 3},
		"no question": {MatchID: f.mOpen, Kind: "CUSTOM", Options: []string{"Yes", "No"}, Points: 3},
	} {
		if _, err := svc.CreateMarket(ctx, roundID, req); !errors.Is(err, services.ErrPredictionInvalid) {
			t.Errorf("%s: want an invalid error, got %v", name, err)
		}
	}

	r, err = svc.CreateMarket(ctx, roundID, dto.PredictionMarketRequest{
		MatchID: f.mOpen, Kind: "CUSTOM", Question: " Will there be a safety? ", Options: []string{"Yes", "No"}, Points: 6,
	})
	if err != nil {
		t.Fatalf("add scenario: %v", err)
	}
	var custom dto.PredictionAdminMarket
	for _, m := range r.Matches {
		for _, mk := range m.Markets {
			if mk.Kind == "CUSTOM" {
				custom = mk
			}
		}
	}
	if custom.ID == "" || custom.Question != "Will there be a safety?" || custom.Points != 6 {
		t.Fatalf("scenario not stored as written: %+v", custom)
	}
	// The same question twice is a duplicate; a different question is fine.
	if _, err := svc.CreateMarket(ctx, roundID, dto.PredictionMarketRequest{
		MatchID: f.mOpen, Kind: "CUSTOM", Question: "Will there be a safety?", Options: []string{"Yes", "No"}, Points: 6,
	}); !errors.Is(err, services.ErrPredictionConflict) {
		t.Errorf("a duplicate scenario must conflict, got %v", err)
	}
	if _, err := svc.CreateMarket(ctx, roundID, dto.PredictionMarketRequest{
		MatchID: f.mOpen, Kind: "CUSTOM", Question: "Which team has the longest play?", Options: []string{"Home", "Away", "Tie"}, Points: 4,
	}); err != nil {
		t.Fatalf("second scenario: %v", err)
	}

	// Editing is open until a fan picks.
	if _, err := svc.UpdateMarket(ctx, custom.ID, dto.PredictionMarketRequest{
		Question: "Will there be a safety?", Options: []string{"Yes", "No"}, Points: 7,
	}); err != nil {
		t.Fatalf("edit before picks: %v", err)
	}

	// A fan picks it; a pick outside the options is refused.
	if _, err := svc.SaveCard(ctx, f.u1, roundID, dto.SaveCardRequest{Picks: []dto.SavePickRequest{
		pick(custom.ID, domain.Pick{Option: "Maybe"}, false),
	}}); !errors.Is(err, services.ErrPredictionInvalid) {
		t.Fatalf("an option that isn't offered must be refused, got %v", err)
	}
	if _, err := svc.SaveCard(ctx, f.u1, roundID, dto.SaveCardRequest{Picks: []dto.SavePickRequest{
		pick(custom.ID, domain.Pick{Option: "Yes"}, true),
	}}); err != nil {
		t.Fatalf("save scenario pick: %v", err)
	}
	card, _ := svc.GetCard(ctx, roundID, f.u1)
	var view dto.PredictionMarketView
	for _, mk := range card.Matches[0].Markets {
		if mk.ID == custom.ID {
			view = mk
		}
	}
	if view.Question == "" || len(view.Options) != 2 || view.Points != 7 || view.Mine == nil {
		t.Fatalf("fan card view of the scenario is wrong: %+v", view)
	}

	// Once picked, the question is frozen but the answer can still be recorded.
	if _, err := svc.UpdateMarket(ctx, custom.ID, dto.PredictionMarketRequest{Question: "Changed?", Options: []string{"A", "B"}, Points: 1}); !errors.Is(err, services.ErrPredictionConflict) {
		t.Errorf("editing a picked scenario must conflict, got %v", err)
	}
	if _, err := svc.SetMarketAnswer(ctx, custom.ID, "Maybe"); !errors.Is(err, services.ErrPredictionInvalid) {
		t.Errorf("an answer outside the options must be refused, got %v", err)
	}

	// Match ends. Unconfirmed + no answer = pending; with the answer = provisional win; confirmed = settled.
	f.exec(`UPDATE matches SET date = '2001-01-01', status = 'FINISHED', home_score = 14, away_score = 7 WHERE id = $1`, f.mOpen)
	if err := svc.RegradeMatch(ctx, f.mOpen); err != nil {
		t.Fatal(err)
	}
	stateOf := func() dto.PredictionMyPick {
		c, err := svc.GetCard(ctx, roundID, f.u1)
		if err != nil {
			t.Fatal(err)
		}
		for _, mk := range c.Matches[0].Markets {
			if mk.ID == custom.ID && mk.Mine != nil {
				return *mk.Mine
			}
		}
		t.Fatal("scenario pick missing")
		return dto.PredictionMyPick{}
	}
	if st := stateOf(); st.State != string(domain.StatePending) {
		t.Errorf("no answer yet = %s, want PENDING", st.State)
	}
	if _, err := svc.SetMarketAnswer(ctx, custom.ID, "Yes"); err != nil {
		t.Fatalf("set answer: %v", err)
	}
	if st := stateOf(); st.State != string(domain.StateClinched) || st.Points != 14 || st.Settled {
		t.Errorf("answer set, unconfirmed = %+v, want CLINCHED 14 (7 pts x2 banker), not settled", st)
	}
	if _, err := svc.ConfirmMatch(ctx, f.mOpen, f.staff, true); err != nil {
		t.Fatal(err)
	}
	if st := stateOf(); st.State != string(domain.StateWon) || st.Points != 14 || !st.Settled {
		t.Errorf("confirmed = %+v, want WON 14 settled", st)
	}
	// Changing the answer after confirming flips the pick.
	if _, err := svc.SetMarketAnswer(ctx, custom.ID, "No"); err != nil {
		t.Fatal(err)
	}
	if st := stateOf(); st.State != string(domain.StateLost) || st.Points != 0 {
		t.Errorf("answer corrected = %+v, want LOST 0", st)
	}
}

// Picks close for the whole round at its closing time, which defaults to the
// first kickoff and can be set (and cleared) by the admin.
func TestPredictions_RoundClosingTime(t *testing.T) {
	f := newPredFx(t)
	svc, ctx := f.svc, f.ctx

	ed := f.one(`INSERT INTO event_days (title, date) VALUES ('ZZPRED Close Day', '2099-01-01') RETURNING id::text`)
	f.exec(`UPDATE matches SET event_day_id = $1 WHERE id = $2`, ed, f.mOpen)
	f.exec(`UPDATE matches SET date = '2098-01-01' WHERE id IN ($1, $2)`, f.mDone, f.mLog)
	r, err := svc.CreateRound(ctx, dto.CreatePredictionRoundRequest{Name: "ZZPRED Closing", EventDayID: &ed})
	if err != nil {
		t.Fatal(err)
	}
	roundID := r.Round.ID

	// Default: closes at the first kickoff (2099-01-01 13:00), not custom.
	if r.Round.ClosesAt == nil || r.Round.ClosesAtCustom || r.Round.ClosesAt.Year() != 2099 {
		t.Fatalf("default close = %v custom=%v, want the first kickoff and not custom", r.Round.ClosesAt, r.Round.ClosesAtCustom)
	}
	if !r.Round.AcceptingPicks {
		t.Error("a round before its close must accept picks")
	}

	// Admin closes it in the past: nothing can be picked and every match shows locked.
	past := time.Now().Add(-time.Hour)
	if r, err = svc.UpdateRound(ctx, roundID, dto.UpdatePredictionRoundRequest{ClosesAt: &past}); err != nil {
		t.Fatalf("set close: %v", err)
	}
	if !r.Round.ClosesAtCustom || r.Round.AcceptingPicks {
		t.Errorf("after a past close: custom=%v accepting=%v, want custom and not accepting", r.Round.ClosesAtCustom, r.Round.AcceptingPicks)
	}
	card, err := svc.GetCard(ctx, roundID, f.u1)
	if err != nil {
		t.Fatal(err)
	}
	if !card.Matches[0].Locked {
		t.Error("matches must show locked once the round has closed")
	}
	winner := findMarket(t, card, f.mOpen, domain.PredMatchResult, "")
	if _, err := svc.SaveCard(ctx, f.u1, roundID, dto.SaveCardRequest{Picks: []dto.SavePickRequest{
		pick(winner.ID, domain.Pick{Side: domain.SideHome}, false),
	}}); !errors.Is(err, services.ErrPredictionInvalid) {
		t.Fatalf("saving picks on a closed round must be refused with a clear message, got %v", err)
	}
	card, _ = svc.GetCard(ctx, roundID, f.u1)
	if findMarket(t, card, f.mOpen, domain.PredMatchResult, "").Mine != nil {
		t.Error("a pick saved after the round closed must not be stored")
	}

	// Clearing it returns to the default and picks work again.
	if r, err = svc.UpdateRound(ctx, roundID, dto.UpdatePredictionRoundRequest{ClearClosesAt: true}); err != nil {
		t.Fatal(err)
	}
	if r.Round.ClosesAtCustom || !r.Round.AcceptingPicks {
		t.Errorf("after clearing: custom=%v accepting=%v, want default and accepting", r.Round.ClosesAtCustom, r.Round.AcceptingPicks)
	}
	if _, err := svc.SaveCard(ctx, f.u1, roundID, dto.SaveCardRequest{Picks: []dto.SavePickRequest{
		pick(winner.ID, domain.Pick{Side: domain.SideHome}, false),
	}}); err != nil {
		t.Fatal(err)
	}
	card, _ = svc.GetCard(ctx, roundID, f.u1)
	if findMarket(t, card, f.mOpen, domain.PredMatchResult, "").Mine == nil {
		t.Error("the pick should be stored once the round is open again")
	}

	// A round can be created with a closing time already set.
	later := time.Date(2099, 1, 1, 9, 0, 0, 0, time.UTC)
	ed2 := f.one(`INSERT INTO event_days (title, date) VALUES ('ZZPRED Close Day 2', '2098-06-01') RETURNING id::text`)
	f.exec(`UPDATE matches SET event_day_id = $1, date = '2098-06-01' WHERE id = $2`, ed2, f.mDone)
	r2, err := svc.CreateRound(ctx, dto.CreatePredictionRoundRequest{Name: "ZZPRED Closing 2", EventDayID: &ed2, ClosesAt: &later})
	if err != nil {
		t.Fatal(err)
	}
	if !r2.Round.ClosesAtCustom || r2.Round.ClosesAt == nil || !r2.Round.ClosesAt.Equal(later) {
		t.Errorf("created with a close time: %v custom=%v", r2.Round.ClosesAt, r2.Round.ClosesAtCustom)
	}
}
