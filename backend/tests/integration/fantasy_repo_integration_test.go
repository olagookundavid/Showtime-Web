package tests_integration

// Integration coverage for the fantasy repositories.
//
// These exist because the fantasy layer is almost entirely hand-written SQL:
// neither the Go compiler nor the service-level unit tests (which use fake
// repositories) can catch a query that references a column that isn't there.
// Exactly that bug shipped once — the leaderboards selected `u.name` when the
// users table has `full_name` — and it would only have surfaced as a 500 in
// production. Every query here is executed against a real, fully-migrated
// schema so a mismatch fails the build instead.
//
// To run:
//  1. Start Postgres and apply the migrations:
//     goose -dir internal/sql/migrations postgres "$TEST_DB_DSN" up
//  2. TEST_DB_DSN='postgres://user:pass@localhost:5432/db?sslmode=disable' \
//     go test ./tests/integration/ -v
//
// Skipped automatically when TEST_DB_DSN is unset.

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"showtime-backend/internal/domain"
	"showtime-backend/internal/ports"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type fantasyFixture struct {
	pool       *pgxpool.Pool
	compID     string
	seasonID   string
	gameweekID string
	eventDayID string
	leagueID   string
	teamID     string
	userID     string
	playerID   string
	clubID     string
	inviteCode string
	// dayOffset is the fixture's own slot in the calendar. event_days.date is
	// UNIQUE, so a test that needs a second event day must derive it from here
	// rather than picking a date of its own and colliding with another fixture.
	dayOffset int
}

// fixtureSeq namespaces concurrent fixtures.
var fixtureSeq int64

func mustExec(t *testing.T, pool *pgxpool.Pool, sql string, args ...interface{}) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("fixture setup failed: %v\nSQL: %s", err, sql)
	}
}

func mustScan(t *testing.T, pool *pgxpool.Pool, sql string, args ...interface{}) string {
	t.Helper()
	var id string
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&id); err != nil {
		t.Fatalf("fixture setup failed: %v\nSQL: %s", err, sql)
	}
	return id
}

// setupFantasyFixture builds a minimal but complete fantasy world: a season
// with one gameweek, a paid league, a manager with a locked lineup, and a
// wallet. Everything is namespaced so it can be torn down cleanly.
func setupFantasyFixture(t *testing.T) *fantasyFixture {
	t.Helper()

	dsn := os.Getenv("TEST_DB_DSN")
	if dsn == "" {
		t.Skip("Skipping fantasy integration tests: TEST_DB_DSN not set")
	}

	ctx := context.Background()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("failed to parse TEST_DB_DSN: %v", err)
	}
	// Production pins every connection to Africa/Lagos (see cmd/main/main_setup).
	// Kickoff maths combines a DATE and a TIME, so the session zone changes the
	// answer — the test must run under the same zone as production.
	cfg.AfterConnect = func(ctx context.Context, c *pgx.Conn) error {
		_, err := c.Exec(ctx, "SET TIME ZONE 'Africa/Lagos'")
		return err
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("failed to connect to the test database: %v", err)
	}
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("failed to reach the test database: %v", err)
	}

	// Each fixture gets its own namespace so several tests can build one
	// without colliding on the unique email / event-day date / invite code.
	n := atomic.AddInt64(&fixtureSeq, 1)
	// Unique per run, not just per process: if a cleanup ever fails, the next
	// run must not inherit its rows and fail on a unique constraint.
	seed := time.Now().UnixNano() % 1000000
	tag := fmt.Sprintf("ITest%d%d", seed, n)
	// event_days.date is UNIQUE, so each fixture needs its own calendar day.
	// Spreading by the same per-run seed keeps repeat runs from colliding.
	dayOffset := 30 + int(seed%4000) + int(n)*11
	f := &fantasyFixture{pool: pool, dayOffset: dayOffset}

	f.compID = mustScan(t, pool,
		`INSERT INTO competitions (name) VALUES ('ITest Competition') RETURNING id`)
	f.clubID = mustScan(t, pool,
		`INSERT INTO teams (name, short_name) VALUES ('ITest Club', 'ITC') RETURNING id`)
	f.userID = mustScan(t, pool,
		`INSERT INTO users (full_name, email, password_hash, role)
		 VALUES ('ITest Manager', $1, ''::bytea, 'user') RETURNING id`,
		tag+"@example.invalid")
	f.playerID = mustScan(t, pool,
		`INSERT INTO players (name, position, gender, team_id) VALUES ('ITest Receiver', 'Receiver', 'F', $1) RETURNING id`,
		f.clubID)

	f.eventDayID = mustScan(t, pool,
		`INSERT INTO event_days (title, date) VALUES ('ITest Day', CURRENT_DATE + $1::int) RETURNING id`, dayOffset)
	matchID := mustScan(t, pool,
		`INSERT INTO matches (competition_id, home_team_id, away_team_id, date, time, event_day_id)
		 VALUES ($1, $2, $2, CURRENT_DATE + $4::int, '15:00', $3) RETURNING id`,
		f.compID, f.clubID, f.eventDayID, dayOffset)
	mustExec(t, pool,
		`INSERT INTO player_stats (player_id, team_id, match_id, competition_id, match_date, receptions, receiving_yards, receiving_tds)
		 VALUES ($1, $2, $3, $4, CURRENT_DATE + $5::int, 5, 80, 1)`,
		f.playerID, f.clubID, matchID, f.compID, dayOffset)

	f.seasonID = mustScan(t, pool,
		`INSERT INTO fantasy_seasons (competition_id, name, status) VALUES ($1, 'ITest Season', 'ACTIVE') RETURNING id`,
		f.compID)
	f.gameweekID = mustScan(t, pool,
		`INSERT INTO fantasy_gameweeks (season_id, number, event_day_id, deadline)
		 VALUES ($1, 1, $2, NOW() + INTERVAL '1 day') RETURNING id`,
		f.seasonID, f.eventDayID)
	f.teamID = mustScan(t, pool,
		`INSERT INTO fantasy_teams (user_id, season_id, name, total_points)
		 VALUES ($1, $2, 'ITest XI', 42.5) RETURNING id`,
		f.userID, f.seasonID)
	f.leagueID = mustScan(t, pool,
		`INSERT INTO fantasy_leagues (season_id, name, type, invite_code, created_by_user_id, entry_fee)
		 VALUES ($1, 'ITest League', 'PRIVATE', $3, $2, 100000) RETURNING id`,
		f.seasonID, f.userID, tag+"A")
	f.inviteCode = tag + "A"
	mustExec(t, pool,
		`INSERT INTO fantasy_league_members (league_id, user_id, team_id, payment_status)
		 VALUES ($1, $2, $3, 'PAID')`,
		f.leagueID, f.userID, f.teamID)

	lineupID := mustScan(t, pool,
		`INSERT INTO fantasy_lineups (team_id, gameweek_id, total_spent, status, locked_at)
		 VALUES ($1, $2, 140.00, 'LOCKED', NOW()) RETURNING id`,
		f.teamID, f.gameweekID)
	mustExec(t, pool,
		`INSERT INTO fantasy_lineup_picks (lineup_id, player_id, slot, purchase_price)
		 VALUES ($1, $2, 'REC_1', 10.00)`,
		lineupID, f.playerID)
	mustExec(t, pool,
		`INSERT INTO fantasy_player_prices (season_id, player_id, gameweek_id, price) VALUES ($1, $2, NULL, 10.00)`,
		f.seasonID, f.playerID)
	mustExec(t, pool,
		`INSERT INTO fantasy_wallets (user_id, balance_kobo) VALUES ($1, 500000)`, f.userID)
	mustExec(t, pool,
		`INSERT INTO fantasy_payout_requests (user_id, amount_kobo, bank_name, account_number, account_name)
		 VALUES ($1, 200000, 'ITest Bank', '0123456789', 'ITest Manager')`, f.userID)

	t.Cleanup(func() {
		// Order matters: the season's rows reference the user and competition.
		// Failures are logged rather than ignored — silent cleanup failures
		// leave rows that break the next run on a unique constraint.
		for _, step := range []struct {
			what string
			sql  string
			arg  string
		}{
			{"lineups", `DELETE FROM fantasy_lineups WHERE team_id IN (SELECT id FROM fantasy_teams WHERE season_id = $1)`, f.seasonID},
			{"season", `DELETE FROM fantasy_seasons WHERE id = $1`, f.seasonID},
			{"player stats", `DELETE FROM player_stats WHERE competition_id = $1`, f.compID},
			{"matches", `DELETE FROM matches WHERE competition_id = $1`, f.compID},
			{"event day", `DELETE FROM event_days WHERE id = $1`, f.eventDayID},
			{"players", `DELETE FROM players WHERE team_id = $1`, f.clubID},
			{"user", `DELETE FROM users WHERE id = $1`, f.userID},
			{"competition", `DELETE FROM competitions WHERE id = $1`, f.compID},
			{"club", `DELETE FROM teams WHERE id = $1`, f.clubID},
		} {
			if _, err := pool.Exec(ctx, step.sql, step.arg); err != nil {
				t.Logf("cleanup: could not remove %s: %v", step.what, err)
			}
		}
		pool.Close()
	})

	return f
}

// TestFantasyRepositoryQueries executes every fantasy read path against a real
// schema. The assertion that matters most is simply "no error" — a column that
// doesn't exist, or a scan into the wrong Go type, fails here.
func TestFantasyRepositoryQueries(t *testing.T) {
	f := setupFantasyFixture(t)
	ctx := context.Background()
	repo := ports.NewFantasyRepository(f.pool)

	t.Run("season and gameweek reads", func(t *testing.T) {
		if _, err := repo.GetActiveSeason(ctx); err != nil {
			t.Errorf("GetActiveSeason: %v", err)
		}
		if _, err := repo.GetSeasonByID(ctx, f.seasonID); err != nil {
			t.Errorf("GetSeasonByID: %v", err)
		}
		if _, err := repo.GetGameweekByID(ctx, f.gameweekID); err != nil {
			t.Errorf("GetGameweekByID: %v", err)
		}
		if _, err := repo.GetCurrentGameweek(ctx, f.seasonID); err != nil {
			t.Errorf("GetCurrentGameweek: %v", err)
		}
		if _, err := repo.ListGameweeks(ctx, f.seasonID); err != nil {
			t.Errorf("ListGameweeks: %v", err)
		}
		if _, err := repo.GetGameweeksDueForLock(ctx); err != nil {
			t.Errorf("GetGameweeksDueForLock: %v", err)
		}
	})

	// A season is created as DRAFT, and GetActiveSeason only returns ACTIVE
	// ones. Without a listing that ignores status, an admin cannot see — let
	// alone activate — the season they just created, and the whole feature is
	// unreachable. This guards that dead end.
	t.Run("a draft season is invisible to GetActiveSeason but listed for admin", func(t *testing.T) {
		draftID := mustScan(t, f.pool,
			`INSERT INTO fantasy_seasons (competition_id, name, status) VALUES ($1, 'ITest Draft', 'DRAFT') RETURNING id`,
			f.compID)
		t.Cleanup(func() {
			_, _ = f.pool.Exec(ctx, `DELETE FROM fantasy_seasons WHERE id = $1`, draftID)
		})

		active, err := repo.GetActiveSeason(ctx)
		if err != nil {
			t.Fatalf("GetActiveSeason: %v", err)
		}
		if active != nil && active.ID == draftID {
			t.Error("GetActiveSeason must not return a DRAFT season")
		}

		all, seasonTotal, err := repo.ListSeasons(ctx, 1, 25)
		if err != nil {
			t.Fatalf("ListSeasons: %v", err)
		}
		if seasonTotal < len(all) {
			t.Errorf("the total must count every season, not just this page: %d < %d", seasonTotal, len(all))
		}
		var foundDraft bool
		for _, s := range all {
			if s.ID == draftID {
				foundDraft = true
				if s.Status != domain.FantasySeasonDraft {
					t.Errorf("expected the season to be DRAFT, got %s", s.Status)
				}
			}
		}
		if !foundDraft {
			t.Error("ListSeasons must include DRAFT seasons so an admin can activate them")
		}

		// And once activated it becomes the live season players can see.
		if err := repo.UpdateSeasonStatus(ctx, draftID, domain.FantasySeasonActive); err != nil {
			t.Fatalf("UpdateSeasonStatus: %v", err)
		}
		activated, err := repo.GetActiveSeason(ctx)
		if err != nil {
			t.Fatalf("GetActiveSeason after activation: %v", err)
		}
		if activated == nil {
			t.Fatal("expected an active season after activation")
		}
	})

	// Deleting a season cascades to its gameweeks, leagues and prices, so the
	// guards matter: an admin clearing up seasons created by mistake must never
	// be able to erase a live competition or one people have entered.
	t.Run("only an unentered draft season can be deleted", func(t *testing.T) {
		draftID := mustScan(t, f.pool,
			`INSERT INTO fantasy_seasons (competition_id, name, status) VALUES ($1, 'ITest Deletable', 'DRAFT') RETURNING id`,
			f.compID)

		if err := repo.DeleteSeason(ctx, draftID); err != nil {
			t.Fatalf("an empty draft should be deletable: %v", err)
		}
		if gone, _ := repo.GetSeasonByID(ctx, draftID); gone != nil {
			t.Error("expected the draft season to be gone")
		}

		// The fixture season is ACTIVE and has a squad entered.
		err := repo.DeleteSeason(ctx, f.seasonID)
		if err == nil {
			t.Fatal("expected an active season to be undeletable")
		}
		if !strings.Contains(err.Error(), "draft") {
			t.Errorf("expected the refusal to explain the draft rule, got: %v", err)
		}
		if still, _ := repo.GetSeasonByID(ctx, f.seasonID); still == nil {
			t.Error("the active season must survive a refused delete")
		}

		// A draft that already has a squad entered is also protected.
		enteredID := mustScan(t, f.pool,
			`INSERT INTO fantasy_seasons (competition_id, name, status) VALUES ($1, 'ITest Entered', 'DRAFT') RETURNING id`,
			f.compID)
		mustExec(t, f.pool,
			`INSERT INTO fantasy_teams (user_id, season_id, name) VALUES ($1, $2, 'Squatter XI')`,
			f.userID, enteredID)
		t.Cleanup(func() {
			_, _ = f.pool.Exec(ctx, `DELETE FROM fantasy_seasons WHERE id = $1`, enteredID)
		})

		if err := repo.DeleteSeason(ctx, enteredID); err == nil {
			t.Error("expected a draft with squads entered to be undeletable")
		}
	})

	t.Run("first kickoff resolves through the event day FK", func(t *testing.T) {
		kickoff, err := repo.GetEventDayFirstKickoff(ctx, f.eventDayID)
		if err != nil {
			t.Fatalf("GetEventDayFirstKickoff: %v", err)
		}
		if kickoff == nil {
			t.Fatal("expected a kickoff for an event day that has a fixture")
		}
		if kickoff.Hour() != 15 {
			t.Errorf("expected a 15:00 kickoff, got %s", kickoff.Format(time.RFC3339))
		}
	})

	t.Run("player market with position and gender filters", func(t *testing.T) {
		// The receiver slot's real query shape: two positions plus no gender lock.
		list, total, err := repo.ListPlayerMarket(ctx, f.seasonID, []string{"Receiver", "Center"}, "", "", "", "", 1, 50)
		if err != nil {
			t.Fatalf("ListPlayerMarket: %v", err)
		}
		if total == 0 || len(list) == 0 {
			t.Fatal("expected the seeded receiver to appear in the market")
		}
		if _, _, err := repo.ListPlayerMarket(ctx, f.seasonID, []string{"QB"}, "F", "", "", "selected", 1, 50); err != nil {
			t.Errorf("ListPlayerMarket with a gender filter: %v", err)
		}
	})

	t.Run("market filters list exactly the clubs and positions the market lists", func(t *testing.T) {
		inactiveClubID := mustScan(t, f.pool,
			`INSERT INTO teams (name, short_name, status) VALUES ('Filter Inactive Club', 'FIC', 'inactive') RETURNING id`)
		inactivePlayerID := mustScan(t, f.pool,
			`INSERT INTO players (name, position, gender, team_id) VALUES ('Filter Inactive Player', 'Rusher', 'M', $1) RETURNING id`,
			inactiveClubID)
		mustExec(t, f.pool,
			`INSERT INTO fantasy_player_prices (season_id, player_id, gameweek_id, price) VALUES ($1, $2, NULL, 10.00)`,
			f.seasonID, inactivePlayerID)
		t.Cleanup(func() {
			_, _ = f.pool.Exec(ctx, `DELETE FROM fantasy_player_prices WHERE player_id = $1`, inactivePlayerID)
			_, _ = f.pool.Exec(ctx, `DELETE FROM players WHERE id = $1`, inactivePlayerID)
			_, _ = f.pool.Exec(ctx, `DELETE FROM teams WHERE id = $1`, inactiveClubID)
		})

		filters, err := repo.ListMarketFilters(ctx, f.seasonID)
		if err != nil {
			t.Fatalf("ListMarketFilters: %v", err)
		}
		// Every club on the market page must be offered as a chip, and no more.
		list, _, err := repo.ListPlayerMarket(ctx, f.seasonID, nil, "", "", "", "", 1, 200)
		if err != nil {
			t.Fatalf("ListPlayerMarket: %v", err)
		}
		wantTeams := map[string]bool{}
		wantPos := map[string]bool{}
		for _, p := range list {
			wantTeams[p.TeamID] = true
			wantPos[p.Position] = true
		}
		gotTeams := map[string]bool{}
		for _, tm := range filters.Teams {
			if tm.ID == inactiveClubID {
				t.Errorf("inactive club offered as a filter")
			}
			gotTeams[tm.ID] = true
		}
		for id := range wantTeams {
			if !gotTeams[id] {
				t.Errorf("club %s is on the market but missing from the filters", id)
			}
		}
		if len(gotTeams) != len(wantTeams) {
			t.Errorf("filters list %d clubs, market has %d", len(gotTeams), len(wantTeams))
		}
		gotPos := map[string]bool{}
		for _, p := range filters.Positions {
			gotPos[p] = true
		}
		if gotPos["Rusher"] && !wantPos["Rusher"] {
			t.Errorf("a position only held by an inactive club was offered")
		}
		for p := range wantPos {
			if !gotPos[p] {
				t.Errorf("position %q is on the market but missing from the filters", p)
			}
		}
	})

	t.Run("excludes inactive team players from player market, lineup candidates, and purchase", func(t *testing.T) {
		inactiveClubID := mustScan(t, f.pool,
			`INSERT INTO teams (name, short_name, status) VALUES ('Inactive Club', 'INC', 'inactive') RETURNING id`)
		inactivePlayerID := mustScan(t, f.pool,
			`INSERT INTO players (name, position, gender, team_id) VALUES ('Inactive Player', 'Receiver', 'F', $1) RETURNING id`,
			inactiveClubID)
		mustExec(t, f.pool,
			`INSERT INTO fantasy_player_prices (season_id, player_id, gameweek_id, price) VALUES ($1, $2, NULL, 10.00)`,
			f.seasonID, inactivePlayerID)
		t.Cleanup(func() {
			_, _ = f.pool.Exec(ctx, `DELETE FROM fantasy_player_prices WHERE player_id = $1`, inactivePlayerID)
			_, _ = f.pool.Exec(ctx, `DELETE FROM players WHERE id = $1`, inactivePlayerID)
			_, _ = f.pool.Exec(ctx, `DELETE FROM teams WHERE id = $1`, inactiveClubID)
		})

		list, _, err := repo.ListPlayerMarket(ctx, f.seasonID, []string{"Receiver"}, "", "", "", "", 1, 100)
		if err != nil {
			t.Fatalf("ListPlayerMarket: %v", err)
		}
		for _, p := range list {
			if p.PlayerID == inactivePlayerID {
				t.Fatalf("inactive team player %s should not appear in player market", inactivePlayerID)
			}
		}

		candidates, err := repo.GetLineupCandidates(ctx, f.seasonID, f.gameweekID, []string{inactivePlayerID})
		if err != nil {
			t.Fatalf("GetLineupCandidates: %v", err)
		}
		if _, exists := candidates[inactivePlayerID]; exists {
			t.Fatalf("GetLineupCandidates should not return inactive team player %s", inactivePlayerID)
		}

		squadRepo := ports.NewFantasySquadRepository(f.pool)
		if _, _, err := squadRepo.GetMarketPlayer(ctx, f.seasonID, inactivePlayerID); err == nil {
			t.Fatalf("GetMarketPlayer should return error for inactive team player")
		}
	})

	t.Run("season rating lines aggregate", func(t *testing.T) {
		lines, err := repo.GetSeasonRatingLines(ctx, f.compID)
		if err != nil {
			t.Fatalf("GetSeasonRatingLines: %v", err)
		}
		var found bool
		for _, l := range lines {
			if l.PlayerID == f.playerID {
				found = true
				if l.Line.Receptions != 5 || l.Line.ReceivingTDs != 1 {
					t.Errorf("expected the seeded stat line to roll up, got %+v", l.Line)
				}
			}
		}
		if !found {
			t.Error("expected the seeded player in the rating lines")
		}
	})

	t.Run("lineup reads and candidate resolution", func(t *testing.T) {
		if _, err := repo.GetLineup(ctx, f.teamID, f.gameweekID); err != nil {
			t.Errorf("GetLineup: %v", err)
		}
		if _, err := repo.GetLockedLineupsForGameweek(ctx, f.gameweekID); err != nil {
			t.Errorf("GetLockedLineupsForGameweek: %v", err)
		}
		if _, err := repo.GetLatestPriorLockedLineup(ctx, f.teamID, 5); err != nil {
			t.Errorf("GetLatestPriorLockedLineup: %v", err)
		}

		candidates, err := repo.GetLineupCandidates(ctx, f.seasonID, f.gameweekID, []string{f.playerID})
		if err != nil {
			t.Fatalf("GetLineupCandidates: %v", err)
		}
		c, ok := candidates[f.playerID]
		if !ok {
			t.Fatal("expected the seeded player among the candidates")
		}
		if c.Position != "Receiver" || c.Gender != "F" || c.Price != 10.00 {
			t.Errorf("candidate resolved wrongly: %+v", c)
		}
	})

	t.Run("stats resolve through matches.event_day_id", func(t *testing.T) {
		stats, err := repo.GetPlayerStatsByEventDay(ctx, f.eventDayID, f.seasonID)
		if err != nil {
			t.Fatalf("GetPlayerStatsByEventDay: %v", err)
		}
		if len(stats) == 0 {
			t.Fatal("expected the seeded stat line for the event day")
		}
	})

	// Powers the "you are Nth of M" figure on the manager's dashboard.
	t.Run("overall rank", func(t *testing.T) {
		rank, total, err := repo.GetTeamOverallRank(ctx, f.seasonID, f.teamID)
		if err != nil {
			t.Fatalf("GetTeamOverallRank: %v", err)
		}
		if rank != 1 || total != 1 {
			t.Errorf("expected the only manager to be 1 of 1, got %d of %d", rank, total)
		}

		// A manager who isn't in the season has no rank rather than an error.
		rank, _, err = repo.GetTeamOverallRank(ctx, f.seasonID, "00000000-0000-0000-0000-000000000000")
		if err != nil {
			t.Fatalf("GetTeamOverallRank for an unknown team: %v", err)
		}
		if rank != 0 {
			t.Errorf("expected no rank for a team outside the season, got %d", rank)
		}
	})

	// Powers the Points page: a manager's score and standing as of each
	// gameweek they actually played, not just where they stand today.
	t.Run("team points history ranks a team as of each gameweek it played", func(t *testing.T) {
		gw2EventDayID := mustScan(t, f.pool,
			`INSERT INTO event_days (title, date) VALUES ('ITest Day 2', CURRENT_DATE + $1::int) RETURNING id`,
			f.dayOffset+1)
		gw2ID := mustScan(t, f.pool,
			`INSERT INTO fantasy_gameweeks (season_id, number, event_day_id, deadline)
			 VALUES ($1, 2, $2, NOW() + INTERVAL '2 day') RETURNING id`,
			f.seasonID, gw2EventDayID)
		rivalUserID := mustScan(t, f.pool,
			`INSERT INTO users (full_name, email, password_hash, role)
			 VALUES ('ITest Rival', $1, ''::bytea, 'user') RETURNING id`,
			fmt.Sprintf("itest-rival-%d@example.invalid", time.Now().UnixNano()))
		rivalTeamID := mustScan(t, f.pool,
			`INSERT INTO fantasy_teams (user_id, season_id, name, total_points)
			 VALUES ($1, $2, 'ITest Rivals', 0) RETURNING id`,
			rivalUserID, f.seasonID)

		// Self-contained teardown, deleted in dependency order, so it does not
		// depend on (or race) the outer fixture's own cleanup running later.
		t.Cleanup(func() {
			mustExec(t, f.pool, `DELETE FROM fantasy_lineups WHERE team_id = $1 OR gameweek_id = $2`, rivalTeamID, gw2ID)
			mustExec(t, f.pool, `DELETE FROM fantasy_teams WHERE id = $1`, rivalTeamID)
			mustExec(t, f.pool, `DELETE FROM fantasy_gameweeks WHERE id = $1`, gw2ID)
			mustExec(t, f.pool, `DELETE FROM event_days WHERE id = $1`, gw2EventDayID)
			mustExec(t, f.pool, `DELETE FROM users WHERE id = $1`, rivalUserID)
		})

		// Gameweek 1: the rival outscores the fixture's own team.
		mustExec(t, f.pool, `UPDATE fantasy_lineups SET points = 40.0 WHERE team_id = $1 AND gameweek_id = $2`, f.teamID, f.gameweekID)
		mustExec(t, f.pool,
			`INSERT INTO fantasy_lineups (team_id, gameweek_id, status, locked_at, points) VALUES ($1, $2, 'LOCKED', NOW(), 60.0)`,
			rivalTeamID, f.gameweekID)

		// Gameweek 2: the fixture's own team has the bigger week and overtakes.
		mustExec(t, f.pool,
			`INSERT INTO fantasy_lineups (team_id, gameweek_id, status, locked_at, points) VALUES ($1, $2, 'LOCKED', NOW(), 70.0)`,
			f.teamID, gw2ID)
		mustExec(t, f.pool,
			`INSERT INTO fantasy_lineups (team_id, gameweek_id, status, locked_at, points) VALUES ($1, $2, 'LOCKED', NOW(), 20.0)`,
			rivalTeamID, gw2ID)

		history, err := repo.GetTeamPointsHistory(ctx, f.seasonID, f.teamID)
		if err != nil {
			t.Fatalf("GetTeamPointsHistory: %v", err)
		}
		if len(history) != 2 {
			t.Fatalf("expected 2 gameweeks of history, got %d: %+v", len(history), history)
		}

		gw1, gw2 := history[0], history[1]
		if gw1.GameweekNumber != 1 || gw1.Points != 40.0 || gw1.RunningTotal != 40.0 {
			t.Errorf("gw1 row wrong: %+v", gw1)
		}
		if gw1.Rank != 2 || gw1.TotalTeams != 2 {
			t.Errorf("expected to trail the rival 2 of 2 after gw1, got rank %d of %d", gw1.Rank, gw1.TotalTeams)
		}

		if gw2.GameweekNumber != 2 || gw2.Points != 70.0 || gw2.RunningTotal != 110.0 {
			t.Errorf("gw2 row wrong: %+v", gw2)
		}
		if gw2.Rank != 1 || gw2.TotalTeams != 2 {
			t.Errorf("expected to lead 1 of 2 after gw2, got rank %d of %d", gw2.Rank, gw2.TotalTeams)
		}
	})

	t.Run("team reads and total recalculation", func(t *testing.T) {
		if _, err := repo.GetTeamByUserAndSeason(ctx, f.userID, f.seasonID); err != nil {
			t.Errorf("GetTeamByUserAndSeason: %v", err)
		}
		if _, err := repo.GetTeamByID(ctx, f.teamID); err != nil {
			t.Errorf("GetTeamByID: %v", err)
		}
		if _, err := repo.ListAllActiveTeamsInSeason(ctx, f.seasonID); err != nil {
			t.Errorf("ListAllActiveTeamsInSeason: %v", err)
		}
		if err := repo.RecalculateTeamTotalPoints(ctx, f.teamID); err != nil {
			t.Errorf("RecalculateTeamTotalPoints: %v", err)
		}
		if err := repo.RecalculateAllTeamTotalsInSeason(ctx, f.seasonID); err != nil {
			t.Errorf("RecalculateAllTeamTotalsInSeason: %v", err)
		}
	})

	t.Run("pick points and gameweek points writes", func(t *testing.T) {
		lineup, err := repo.GetLineup(ctx, f.teamID, f.gameweekID)
		if err != nil || lineup == nil {
			t.Fatalf("GetLineup: %v", err)
		}
		if err := repo.UpdateLineupPickPoints(ctx, lineup.ID, map[string]float64{f.playerID: 5.25}); err != nil {
			t.Fatalf("UpdateLineupPickPoints: %v", err)
		}

		reloaded, err := repo.GetLineup(ctx, f.teamID, f.gameweekID)
		if err != nil {
			t.Fatalf("GetLineup after pick update: %v", err)
		}
		if len(reloaded.Picks) == 0 || reloaded.Picks[0].Points != 5.25 {
			t.Errorf("expected the pick to carry 5.25 points, got %+v", reloaded.Picks)
		}
	})
}

// TestFantasyLeagueRepositoryQueries covers the league and leaderboard SQL —
// the queries that carried the u.name bug.
func TestFantasyLeagueRepositoryQueries(t *testing.T) {
	f := setupFantasyFixture(t)
	ctx := context.Background()
	repo := ports.NewFantasyLeagueRepository(f.pool)

	t.Run("league reads", func(t *testing.T) {
		league, err := repo.GetLeagueByID(ctx, f.leagueID)
		if err != nil {
			t.Fatalf("GetLeagueByID: %v", err)
		}
		if league == nil || league.MemberCount != 1 {
			t.Errorf("expected one member on the seeded league, got %+v", league)
		}
		if _, err := repo.GetLeagueByInviteCode(ctx, f.inviteCode); err != nil {
			t.Errorf("GetLeagueByInviteCode: %v", err)
		}
		if _, err := repo.GetOverallLeague(ctx, f.seasonID); err != nil {
			t.Errorf("GetOverallLeague: %v", err)
		}
		if _, _, err := repo.ListLeaguesByUser(ctx, f.userID, f.seasonID, 1, 25); err != nil {
			t.Errorf("ListLeaguesByUser: %v", err)
		}
		if _, _, err := repo.ListPublicLeagues(ctx, f.seasonID, 1, 25); err != nil {
			t.Errorf("ListPublicLeagues: %v", err)
		}
		if _, err := repo.CountActiveMembers(ctx, f.leagueID); err != nil {
			t.Errorf("CountActiveMembers: %v", err)
		}
	})

	// A nil Go slice marshals to JSON `null`, not `[]`. The fantasy hub read
	// `leaderboardData.data.length` straight off the response, so an empty
	// leaderboard — a brand new season with no managers — crashed the page for
	// every visitor. Empty list endpoints must serialise as [].
	t.Run("an empty leaderboard serialises as [] not null", func(t *testing.T) {
		emptyLeagueID := mustScan(t, f.pool,
			`INSERT INTO fantasy_leagues (season_id, name, type, created_by_user_id, entry_fee)
			 VALUES ($1, 'ITest Empty', 'PUBLIC', $2, 0) RETURNING id`,
			f.seasonID, f.userID)
		t.Cleanup(func() {
			_, _ = f.pool.Exec(ctx, `DELETE FROM fantasy_leagues WHERE id = $1`, emptyLeagueID)
		})

		entries, _, err := repo.GetLeaderboard(ctx, emptyLeagueID, nil, 1, 25)
		if err != nil {
			t.Fatalf("GetLeaderboard: %v", err)
		}
		if entries == nil {
			t.Fatal("an empty leaderboard must be an empty slice, not nil")
		}

		encoded, err := json.Marshal(entries)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		if string(encoded) != "[]" {
			t.Errorf("expected an empty leaderboard to encode as [], got %s", encoded)
		}

		// The season-wide board has the same contract.
		emptySeasonID := mustScan(t, f.pool,
			`INSERT INTO fantasy_seasons (competition_id, name, status) VALUES ($1, 'ITest Empty Season', 'DRAFT') RETURNING id`,
			f.compID)
		t.Cleanup(func() {
			_, _ = f.pool.Exec(ctx, `DELETE FROM fantasy_seasons WHERE id = $1`, emptySeasonID)
		})

		overall, _, err := repo.GetOverallLeaderboard(ctx, emptySeasonID, nil, 1, 25)
		if err != nil {
			t.Fatalf("GetOverallLeaderboard: %v", err)
		}
		encoded, err = json.Marshal(overall)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		if string(encoded) != "[]" {
			t.Errorf("expected an empty overall leaderboard to encode as [], got %s", encoded)
		}
	})

	// Lets the leaderboard open on the page the viewer is actually on.
	t.Run("my rank inside one league", func(t *testing.T) {
		rank, err := repo.GetMyRankInLeague(ctx, f.leagueID, f.userID)
		if err != nil {
			t.Fatalf("GetMyRankInLeague: %v", err)
		}
		if rank != 1 {
			t.Errorf("expected the sole member to be rank 1, got %d", rank)
		}

		// A non-member has no position, and that is not an error.
		rank, err = repo.GetMyRankInLeague(ctx, f.leagueID, "00000000-0000-0000-0000-000000000000")
		if err != nil {
			t.Fatalf("GetMyRankInLeague for a non-member: %v", err)
		}
		if rank != 0 {
			t.Errorf("expected no rank for a non-member, got %d", rank)
		}

		// An anonymous viewer short-circuits without touching the database.
		if rank, err = repo.GetMyRankInLeague(ctx, f.leagueID, ""); err != nil || rank != 0 {
			t.Errorf("expected no rank for an anonymous viewer, got %d (%v)", rank, err)
		}
	})

	// Leaving is the one membership change that touches money, so its two
	// halves are pinned down here: the manager disappears from every table, and
	// a forfeited entry fee stays where it is.
	t.Run("leaving and rejoining a league", func(t *testing.T) {
		if err := repo.LeaveLeague(ctx, f.leagueID, f.userID); err != nil {
			t.Fatalf("LeaveLeague: %v", err)
		}
		t.Cleanup(func() {
			_, _ = f.pool.Exec(ctx,
				`UPDATE fantasy_league_members SET left_at = NULL, payment_status = 'FREE'
				 WHERE league_id = $1 AND user_id = $2`, f.leagueID, f.userID)
		})

		// Gone from the member count, the standings and their own league list.
		league, err := repo.GetLeagueByID(ctx, f.leagueID)
		if err != nil || league == nil {
			t.Fatalf("GetLeagueByID after leaving: %v", err)
		}
		if league.MemberCount != 0 {
			t.Errorf("expected no members after the only one left, got %d", league.MemberCount)
		}
		if rank, err := repo.GetMyRankInLeague(ctx, f.leagueID, f.userID); err != nil || rank != 0 {
			t.Errorf("a departed member must have no rank, got %d (%v)", rank, err)
		}
		if _, total, err := repo.GetLeaderboard(ctx, f.leagueID, nil, 1, 25); err != nil || total != 0 {
			t.Errorf("expected an empty table after the only member left, got %d (%v)", total, err)
		}
		rows, err := repo.ListMyLeaguesWithRank(ctx, f.userID, f.seasonID)
		if err != nil {
			t.Fatalf("ListMyLeaguesWithRank: %v", err)
		}
		for _, r := range rows {
			if r.LeagueID == f.leagueID {
				t.Error("a league the manager left must not appear on their dashboard")
			}
		}
		// GetMember is what the join path consults; a departed row must read as
		// "not a member", or rejoining silently does nothing.
		if m, err := repo.GetMember(ctx, f.leagueID, f.userID); err != nil || m != nil {
			t.Errorf("expected no current membership after leaving, got %+v (%v)", m, err)
		}

		// Leaving twice is a mistake worth naming rather than a silent no-op.
		if err := repo.LeaveLeague(ctx, f.leagueID, f.userID); err == nil {
			t.Error("expected leaving twice to be refused")
		}

		// The seeded league is a paid one, so the fee is forfeited: it stays in
		// the pool (CountPaidMembers must still see it) and there is no way back.
		payoutRepo := ports.NewFantasyPayoutRepository(f.pool)
		paid, _, err := payoutRepo.CountPaidMembers(ctx, f.leagueID)
		if err != nil {
			t.Fatalf("CountPaidMembers: %v", err)
		}
		if paid != 1 {
			t.Errorf("a forfeited entry must stay in the pool, got %d paid members", paid)
		}
		if forfeited, err := repo.HasForfeitedEntry(ctx, f.leagueID, f.userID); err != nil || !forfeited {
			t.Errorf("expected a forfeited paid entry, got %v (%v)", forfeited, err)
		}

		// A free league has nothing to forfeit, and can be walked back into.
		freeLeagueID := mustScan(t, f.pool,
			`INSERT INTO fantasy_leagues (season_id, name, type, created_by_user_id, entry_fee)
			 VALUES ($1, 'ITest Free League', 'PUBLIC', $2, 0) RETURNING id`,
			f.seasonID, f.userID)
		t.Cleanup(func() {
			_, _ = f.pool.Exec(ctx, `DELETE FROM fantasy_leagues WHERE id = $1`, freeLeagueID)
		})
		member := &domain.FantasyLeagueMember{
			LeagueID:      freeLeagueID,
			UserID:        f.userID,
			TeamID:        f.teamID,
			PaymentStatus: domain.LeaguePaymentFree,
		}
		if err := repo.AddMember(ctx, member); err != nil {
			t.Fatalf("joining the free league: %v", err)
		}
		if err := repo.LeaveLeague(ctx, freeLeagueID, f.userID); err != nil {
			t.Fatalf("leaving the free league: %v", err)
		}
		if forfeited, err := repo.HasForfeitedEntry(ctx, freeLeagueID, f.userID); err != nil || forfeited {
			t.Errorf("a free league has no entry to forfeit, got %v (%v)", forfeited, err)
		}
		// Rejoining reuses the same row, so the departure stamp has to clear.
		if err := repo.AddMember(ctx, member); err != nil {
			t.Fatalf("rejoining the free league: %v", err)
		}
		free, err := repo.GetLeagueByID(ctx, freeLeagueID)
		if err != nil || free == nil || free.MemberCount != 1 {
			t.Errorf("expected the rejoined manager back in the count, got %+v (%v)", free, err)
		}
	})

	// Powers the dashboard's "your mini-leagues and where you sit" panel.
	t.Run("my leagues with rank", func(t *testing.T) {
		rows, err := repo.ListMyLeaguesWithRank(ctx, f.userID, f.seasonID)
		if err != nil {
			t.Fatalf("ListMyLeaguesWithRank: %v", err)
		}
		if len(rows) == 0 {
			t.Fatal("expected the seeded league the manager belongs to")
		}
		var found bool
		for _, r := range rows {
			if r.LeagueID == f.leagueID {
				found = true
				if r.MyRank != 1 || r.MemberCount != 1 {
					t.Errorf("expected rank 1 of 1 member, got rank %d of %d", r.MyRank, r.MemberCount)
				}
				if r.EntryFeeKobo != 100000 {
					t.Errorf("expected the entry fee carried through, got %d", r.EntryFeeKobo)
				}
			}
		}
		if !found {
			t.Error("the manager's own league was missing from the list")
		}

		// Someone with no leagues gets an empty list, not null.
		none, err := repo.ListMyLeaguesWithRank(ctx, "00000000-0000-0000-0000-000000000000", f.seasonID)
		if err != nil {
			t.Fatalf("ListMyLeaguesWithRank for a stranger: %v", err)
		}
		encoded, _ := json.Marshal(none)
		if string(encoded) != "[]" {
			t.Errorf("expected [] for a manager with no leagues, got %s", encoded)
		}
	})

	// These joined users to select the manager's display name.
	t.Run("leaderboards join the users table correctly", func(t *testing.T) {
		entries, _, err := repo.GetLeaderboard(ctx, f.leagueID, nil, 1, 25)
		if err != nil {
			t.Fatalf("GetLeaderboard: %v", err)
		}
		if len(entries) == 0 {
			t.Fatal("expected the seeded manager on the league leaderboard")
		}
		if entries[0].UserName != "ITest Manager" {
			t.Errorf("expected the manager's full name, got %q", entries[0].UserName)
		}

		if _, _, err := repo.GetLeaderboard(ctx, f.leagueID, &f.gameweekID, 1, 25); err != nil {
			t.Errorf("GetLeaderboard with a gameweek: %v", err)
		}

		overall, _, err := repo.GetOverallLeaderboard(ctx, f.seasonID, nil, 1, 25)
		if err != nil {
			t.Fatalf("GetOverallLeaderboard: %v", err)
		}
		if len(overall) == 0 || overall[0].UserName != "ITest Manager" {
			t.Errorf("expected the manager's full name on the overall board, got %+v", overall)
		}
		if _, _, err := repo.GetOverallLeaderboard(ctx, f.seasonID, &f.gameweekID, 1, 25); err != nil {
			t.Errorf("GetOverallLeaderboard with a gameweek: %v", err)
		}
	})
}

// TestFantasyPayoutRepositoryQueries covers the money layer, including the
// database-level guarantees that unit tests with fakes cannot reach.
func TestFantasyPayoutRepositoryQueries(t *testing.T) {
	f := setupFantasyFixture(t)
	ctx := context.Background()
	repo := ports.NewFantasyPayoutRepository(f.pool)

	t.Run("wallet and payout reads", func(t *testing.T) {
		w, err := repo.GetWallet(ctx, f.userID)
		if err != nil {
			t.Fatalf("GetWallet: %v", err)
		}
		if w.BalanceKobo != 500000 {
			t.Errorf("expected a 500000 kobo balance, got %d", w.BalanceKobo)
		}
		if _, err := repo.ListWalletTransactions(ctx, f.userID, 50); err != nil {
			t.Errorf("ListWalletTransactions: %v", err)
		}
		if _, err := repo.SumPendingPayouts(ctx, f.userID); err != nil {
			t.Errorf("SumPendingPayouts: %v", err)
		}
		if _, _, err := repo.SumUserLifetime(ctx, f.userID); err != nil {
			t.Errorf("SumUserLifetime: %v", err)
		}
		bank, err := repo.GetLastBankDetails(ctx, f.userID)
		if err != nil {
			t.Fatalf("GetLastBankDetails: %v", err)
		}
		if bank == nil || bank.AccountNumber != "0123456789" {
			t.Errorf("expected the seeded bank details, got %+v", bank)
		}
		if _, _, err := repo.ListPayoutRequests(ctx, "PENDING", 1, 25); err != nil {
			t.Errorf("ListPayoutRequests: %v", err)
		}
		if _, _, err := repo.ListPayoutRequestsByUser(ctx, f.userID, 1, 25); err != nil {
			t.Errorf("ListPayoutRequestsByUser: %v", err)
		}
	})

	t.Run("admin reporting queries", func(t *testing.T) {
		if _, err := repo.GetSeasonFinance(ctx, f.seasonID); err != nil {
			t.Errorf("GetSeasonFinance: %v", err)
		}
		managers, _, err := repo.ListManagers(ctx, f.seasonID, "ITest", 1, 50)
		if err != nil {
			t.Fatalf("ListManagers: %v", err)
		}
		if len(managers) == 0 || managers[0].UserName != "ITest Manager" {
			t.Errorf("expected the seeded manager by name search, got %+v", managers)
		}
		leagues, _, err := repo.ListAllLeagues(ctx, f.seasonID, "", 1, 50)
		if err != nil {
			t.Fatalf("ListAllLeagues: %v", err)
		}
		if len(leagues) == 0 {
			t.Error("expected the private league to appear in the admin list")
		}
		members, memberTotal, err := repo.ListLeagueMembers(ctx, f.leagueID, 1, 25)
		if err != nil {
			t.Fatalf("ListLeagueMembers: %v", err)
		}
		// The count is of the whole league, not the page, so the caller can
		// work out how many pages there are.
		if memberTotal != len(members) {
			t.Errorf("one page holds every member here, so the total should match: %d vs %d",
				memberTotal, len(members))
		}
		if len(members) == 0 || members[0].UserEmail == "" {
			t.Errorf("expected the seeded member with an email, got %+v", members)
		}
	})

	t.Run("settlement credits winners once", func(t *testing.T) {
		if _, _, err := repo.CountPaidMembers(ctx, f.leagueID); err != nil {
			t.Errorf("CountPaidMembers: %v", err)
		}
		standings, err := repo.GetLeagueStandings(ctx, f.leagueID)
		if err != nil {
			t.Fatalf("GetLeagueStandings: %v", err)
		}
		if len(standings) == 0 {
			t.Fatal("expected the seeded manager in the standings")
		}

		awards := domain.DistributePrizes(standings, 90000, domain.DefaultPrizeStructure)
		if err := repo.SettleLeague(ctx, f.leagueID, 100000, 10000, 90000, awards, f.userID); err != nil {
			t.Fatalf("SettleLeague: %v", err)
		}

		// The settled_at guard must refuse a second run.
		if err := repo.SettleLeague(ctx, f.leagueID, 100000, 10000, 90000, awards, f.userID); err == nil {
			t.Error("expected the second settlement to be refused")
		}

		w, err := repo.GetWallet(ctx, f.userID)
		if err != nil {
			t.Fatalf("GetWallet after settlement: %v", err)
		}
		// 500000 seeded + 45000 (50% of a 90000 pool, sole entrant takes 1st).
		if w.BalanceKobo != 545000 {
			t.Errorf("expected 545000 kobo after one settlement, got %d", w.BalanceKobo)
		}
	})

	t.Run("prize structure round-trips", func(t *testing.T) {
		// The seeded league is settled by the previous subtest, so use a fresh one.
		leagueID := mustScan(t, f.pool,
			`INSERT INTO fantasy_leagues (season_id, name, type, invite_code, created_by_user_id, entry_fee)
			 VALUES ($1, 'ITest Prizes', 'PRIVATE', $3, $2, 50000) RETURNING id`,
			f.seasonID, f.userID, "PZ"+f.seasonID[:6])

		tiers := []domain.PrizeTier{{Rank: 1, Percent: 60}, {Rank: 2, Percent: 40}}
		if err := repo.SetPrizeStructure(ctx, leagueID, tiers); err != nil {
			t.Fatalf("SetPrizeStructure: %v", err)
		}
		got, err := repo.GetPrizeStructure(ctx, leagueID)
		if err != nil {
			t.Fatalf("GetPrizeStructure: %v", err)
		}
		if len(got) != 2 || got[0].Percent != 60 || got[1].Percent != 40 {
			t.Errorf("prize structure did not round-trip: %+v", got)
		}
		if _, err := repo.ListUnsettledPaidLeagues(ctx, f.seasonID); err != nil {
			t.Errorf("ListUnsettledPaidLeagues: %v", err)
		}
	})

	// The wallet's CHECK constraint is the last line of defence if application
	// logic ever lets a withdrawal slip past the balance.
	t.Run("the database refuses to overdraw a wallet", func(t *testing.T) {
		_, err := f.pool.Exec(ctx,
			`UPDATE fantasy_wallets SET balance_kobo = balance_kobo - 99999999 WHERE user_id = $1`, f.userID)
		if err == nil {
			t.Error("expected the non-negative balance CHECK to reject an overdraft")
		}
	})

	// Belt-and-braces against paying a league's prize money twice.
	t.Run("the database refuses a duplicate winnings row", func(t *testing.T) {
		_, err := f.pool.Exec(ctx, `
			INSERT INTO fantasy_wallet_transactions (user_id, amount_kobo, type, league_id, description)
			VALUES ($1, 1000, 'WINNINGS', $2, 'duplicate attempt')
		`, f.userID, f.leagueID)
		if err == nil {
			t.Error("expected the partial unique index to reject a second WINNINGS row for the same league")
		}
	})
}

// TestOverridePlayerPriceRespectsFinalizedGameweeks executes the manual price
// override against a real schema. Two things can only be checked here: that the
// hand-written UPDATEs parse and reference real columns at all, and that they
// leave a FINALIZED gameweek's price alone. That price is the published record
// of what a player was worth while the gameweek was being scored — restating it
// afterwards would rewrite a result that has already been paid out on.
func TestOverridePlayerPriceRespectsFinalizedGameweeks(t *testing.T) {
	f := setupFantasyFixture(t)
	ctx := context.Background()
	repo := ports.NewFantasyRepository(f.pool)

	// A second gameweek, already finalized, holding a published price of 7.00.
	// It needs its own event day: fantasy_gameweeks is UNIQUE per (season, day).
	finalDayID := mustScan(t, f.pool,
		`INSERT INTO event_days (title, date) VALUES ('ITest Finalized Day', CURRENT_DATE + $1::int) RETURNING id`,
		f.dayOffset+1)
	finalGWID := mustScan(t, f.pool,
		`INSERT INTO fantasy_gameweeks (season_id, number, event_day_id, deadline, status)
		 VALUES ($1, 2, $2, NOW() - INTERVAL '1 day', 'FINALIZED') RETURNING id`,
		f.seasonID, finalDayID)
	mustExec(t, f.pool,
		`INSERT INTO fantasy_player_prices (season_id, player_id, gameweek_id, price, calculated_price)
		 VALUES ($1, $2, $3, 7.00, 7.00)`,
		f.seasonID, f.playerID, finalGWID)

	// The fixture's own gameweek 1 is still SCHEDULED — an override must reach
	// this one, because it is what the live market reads.
	mustExec(t, f.pool,
		`INSERT INTO fantasy_player_prices (season_id, player_id, gameweek_id, price, calculated_price)
		 VALUES ($1, $2, $3, 9.00, 9.00)`,
		f.seasonID, f.playerID, f.gameweekID)

	// Cleanup runs LIFO, so this fires before the fixture's teardown — the
	// gameweek must go first or event_days' ON DELETE RESTRICT refuses.
	t.Cleanup(func() {
		if _, err := f.pool.Exec(ctx, `DELETE FROM fantasy_gameweeks WHERE id = $1`, finalGWID); err != nil {
			t.Logf("cleanup: could not remove finalized gameweek: %v", err)
		}
		if _, err := f.pool.Exec(ctx, `DELETE FROM event_days WHERE id = $1`, finalDayID); err != nil {
			t.Logf("cleanup: could not remove finalized event day: %v", err)
		}
	})

	priceAt := func(t *testing.T, gameweekID *string) (float64, bool) {
		t.Helper()
		var price float64
		var overridden bool
		var err error
		if gameweekID == nil {
			err = f.pool.QueryRow(ctx,
				`SELECT price, is_overridden FROM fantasy_player_prices
				 WHERE season_id = $1 AND player_id = $2 AND gameweek_id IS NULL`,
				f.seasonID, f.playerID).Scan(&price, &overridden)
		} else {
			err = f.pool.QueryRow(ctx,
				`SELECT price, is_overridden FROM fantasy_player_prices
				 WHERE season_id = $1 AND player_id = $2 AND gameweek_id = $3`,
				f.seasonID, f.playerID, *gameweekID).Scan(&price, &overridden)
		}
		if err != nil {
			t.Fatalf("could not read back price: %v", err)
		}
		return price, overridden
	}

	newPrice := 11.50
	if _, err := repo.OverridePlayerPrice(ctx, f.seasonID, f.playerID, &newPrice, false); err != nil {
		t.Fatalf("OverridePlayerPrice: %v", err)
	}

	t.Run("the opening price takes the override", func(t *testing.T) {
		price, overridden := priceAt(t, nil)
		if price != 11.50 || !overridden {
			t.Errorf("opening price: got %.2f overridden=%v, want 11.50 overridden=true", price, overridden)
		}
	})

	t.Run("a gameweek still in play takes the override", func(t *testing.T) {
		price, overridden := priceAt(t, &f.gameweekID)
		if price != 11.50 || !overridden {
			t.Errorf("scheduled gameweek price: got %.2f overridden=%v, want 11.50 overridden=true", price, overridden)
		}
	})

	t.Run("a finalized gameweek keeps its published price", func(t *testing.T) {
		price, overridden := priceAt(t, &finalGWID)
		if price != 7.00 || overridden {
			t.Errorf("finalized gameweek price: got %.2f overridden=%v, want 7.00 overridden=false — published history was rewritten", price, overridden)
		}
	})

	// Resetting must be equally careful: it reverts the live rows to the
	// model's number without disturbing what a scored gameweek recorded.
	if _, err := repo.OverridePlayerPrice(ctx, f.seasonID, f.playerID, nil, true); err != nil {
		t.Fatalf("OverridePlayerPrice reset: %v", err)
	}

	t.Run("reset reverts the live rows", func(t *testing.T) {
		price, overridden := priceAt(t, &f.gameweekID)
		if price != 9.00 || overridden {
			t.Errorf("after reset: got %.2f overridden=%v, want 9.00 overridden=false", price, overridden)
		}
	})

	t.Run("reset leaves a finalized gameweek alone", func(t *testing.T) {
		price, overridden := priceAt(t, &finalGWID)
		if price != 7.00 || overridden {
			t.Errorf("after reset: got %.2f overridden=%v, want 7.00 overridden=false", price, overridden)
		}
	})
}

// TestPartialLineupsAreNeverLocked is the guard on the whole partial-save
// feature. Saving a sheet after every pick means half-finished lineups now sit
// in the table alongside real ones, and the only thing keeping them out of the
// scoring run is that LockLineupsForGameweek promotes DRAFT and nothing else.
// If that ever widens to include PARTIAL, managers get scored on squads of
// three players — so it is pinned here against the real schema.
func TestPartialLineupsAreNeverLocked(t *testing.T) {
	f := setupFantasyFixture(t)
	ctx := context.Background()
	repo := ports.NewFantasyRepository(f.pool)

	// The fixture's own lineup is LOCKED. Add a second team holding a PARTIAL
	// sheet and a third holding a complete DRAFT, so one lock run covers all
	// three states at once.
	// fantasy_teams is UNIQUE per (user, season), so each extra team needs its
	// own manager rather than reusing the fixture's.
	newManager := func(label string) string {
		t.Helper()
		return mustScan(t, f.pool,
			`INSERT INTO users (full_name, email, password_hash, role)
			 VALUES ($1, $2, ''::bytea, 'user') RETURNING id`,
			"ITest "+label, fmt.Sprintf("itest-%s-%d@example.invalid", label, time.Now().UnixNano()))
	}
	partialUserID := newManager("partial")
	draftUserID := newManager("draft")

	partialTeamID := mustScan(t, f.pool,
		`INSERT INTO fantasy_teams (user_id, season_id, name) VALUES ($1, $2, 'ITest Partial XI') RETURNING id`,
		partialUserID, f.seasonID)
	draftTeamID := mustScan(t, f.pool,
		`INSERT INTO fantasy_teams (user_id, season_id, name) VALUES ($1, $2, 'ITest Draft XI') RETURNING id`,
		draftUserID, f.seasonID)

	partialLineupID := mustScan(t, f.pool,
		`INSERT INTO fantasy_lineups (team_id, gameweek_id, total_spent, status)
		 VALUES ($1, $2, 10.00, 'PARTIAL') RETURNING id`,
		partialTeamID, f.gameweekID)
	draftLineupID := mustScan(t, f.pool,
		`INSERT INTO fantasy_lineups (team_id, gameweek_id, total_spent, status)
		 VALUES ($1, $2, 140.00, 'DRAFT') RETURNING id`,
		draftTeamID, f.gameweekID)

	// LockLineupsForGameweek only promotes a DRAFT that really holds 14 picks
	// (anything smaller is demoted to PARTIAL), so the "complete" sheet needs a
	// full set. The partial one keeps a handful, as a half-finished save would.
	slots := []string{
		"QB_M", "QB_F", "REC_1", "REC_2", "REC_3", "REC_4", "REC_5",
		"RUSHER", "DEF_1", "DEF_2", "DEF_3", "DEF_4", "DEF_5", "DEF_6",
	}
	pickPlayerIDs := make([]string, 0, len(slots))
	for i, slot := range slots {
		playerID := mustScan(t, f.pool,
			`INSERT INTO players (name, position, gender, team_id)
			 VALUES ($1, 'Receiver', 'M', (SELECT team_id FROM players WHERE id = $2)) RETURNING id`,
			fmt.Sprintf("ITest Pick %d", i), f.playerID)
		pickPlayerIDs = append(pickPlayerIDs, playerID)
		mustExec(t, f.pool,
			`INSERT INTO fantasy_lineup_picks (lineup_id, player_id, slot, purchase_price)
			 VALUES ($1, $2, $3, 10.00)`, draftLineupID, playerID, slot)
		if i < 3 {
			mustExec(t, f.pool,
				`INSERT INTO fantasy_lineup_picks (lineup_id, player_id, slot, purchase_price)
				 VALUES ($1, $2, $3, 10.00)`, partialLineupID, playerID, slot)
		}
	}

	t.Cleanup(func() {
		// Picks go with their lineups (cascade) once the teams are removed.
		defer func() {
			for _, id := range pickPlayerIDs {
				if _, err := f.pool.Exec(ctx, `DELETE FROM players WHERE id = $1`, id); err != nil {
					t.Logf("cleanup: could not remove player %s: %v", id, err)
				}
			}
		}()
		// Teams first, then the managers they belong to.
		for _, id := range []string{partialTeamID, draftTeamID} {
			if _, err := f.pool.Exec(ctx, `DELETE FROM fantasy_teams WHERE id = $1`, id); err != nil {
				t.Logf("cleanup: could not remove team %s: %v", id, err)
			}
		}
		for _, id := range []string{partialUserID, draftUserID} {
			if _, err := f.pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, id); err != nil {
				t.Logf("cleanup: could not remove manager %s: %v", id, err)
			}
		}
	})

	statusOf := func(t *testing.T, lineupID string) string {
		t.Helper()
		var status string
		if err := f.pool.QueryRow(ctx,
			`SELECT status FROM fantasy_lineups WHERE id = $1`, lineupID).Scan(&status); err != nil {
			t.Fatalf("could not read lineup status: %v", err)
		}
		return status
	}

	if err := repo.LockLineupsForGameweek(ctx, f.gameweekID); err != nil {
		t.Fatalf("LockLineupsForGameweek: %v", err)
	}

	if got := statusOf(t, draftLineupID); got != "LOCKED" {
		t.Errorf("a complete DRAFT must lock and score: got %s, want LOCKED", got)
	}
	if got := statusOf(t, partialLineupID); got != "PARTIAL" {
		t.Errorf("an unfinished sheet must not enter the scoring run: got %s, want PARTIAL", got)
	}

	// The schema itself must reject an unknown status, so a typo in a future
	// migration or query cannot invent a fourth state that locks by accident.
	t.Run("the database refuses an unknown lineup status", func(t *testing.T) {
		_, err := f.pool.Exec(ctx,
			`UPDATE fantasy_lineups SET status = 'SUBMITTED' WHERE id = $1`, partialLineupID)
		if err == nil {
			t.Error("expected the status CHECK constraint to reject 'SUBMITTED'")
		}
	})
}

// TestGameweekSyncFollowsTheFixtureCalendar drives the whole scheduler against a
// real schema.
//
// Everything it exercises is hand-written SQL that the compiler and the
// fake-repo unit tests cannot check: the transactional apply, the negative-number
// shuffle that lets two gameweeks swap without tripping the unique index on
// (season_id, number), and the event-day linking that keeps fixtures and
// gameweeks pointing at the same day.
func TestGameweekSyncFollowsTheFixtureCalendar(t *testing.T) {
	f := setupFantasyFixture(t)
	ctx := context.Background()
	repo := ports.NewFantasyRepository(f.pool)

	// Two more match days for this competition, each needing its own event day
	// (event_days.date is globally unique).
	addMatchDay := func(t *testing.T, offset int, kickoff string) string {
		t.Helper()
		id := mustScan(t, f.pool,
			`INSERT INTO matches (competition_id, home_team_id, away_team_id, date, time)
			 VALUES ($1, $2, $2, CURRENT_DATE + $3::int, $4::time) RETURNING id`,
			f.compID, f.clubID, offset, kickoff)
		return id
	}
	addMatchDay(t, f.dayOffset+10, "15:00")
	dayC := addMatchDay(t, f.dayOffset+20, "15:00")

	t.Cleanup(func() {
		// Event days created by the sync outlive the fixture's own teardown,
		// and event_days.date is unique, so a leak breaks the next run.
		for _, off := range []int{f.dayOffset + 10, f.dayOffset + 20} {
			if _, err := f.pool.Exec(ctx,
				`DELETE FROM fantasy_gameweeks WHERE event_day_id IN
				   (SELECT id FROM event_days WHERE date = CURRENT_DATE + $1::int)`, off); err != nil {
				t.Logf("cleanup gameweeks: %v", err)
			}
			if _, err := f.pool.Exec(ctx,
				`DELETE FROM event_days WHERE date = CURRENT_DATE + $1::int`, off); err != nil {
				t.Logf("cleanup event day: %v", err)
			}
		}
	})

	sync := func(t *testing.T) domain.SchedulePlan {
		t.Helper()
		days, err := repo.GetScheduledMatchDays(ctx, f.compID)
		if err != nil {
			t.Fatalf("GetScheduledMatchDays: %v", err)
		}
		mds := make([]domain.MatchDay, 0, len(days))
		for _, d := range days {
			md := domain.MatchDay{Date: d.Date, MatchCount: d.MatchCount}
			if k, err := time.Parse(time.RFC3339, d.EarliestKickoff); err == nil {
				md.EarliestKickoff = &k
			}
			mds = append(mds, md)
		}
		existing, err := repo.ListScheduledGameweeks(ctx, f.seasonID)
		if err != nil {
			t.Fatalf("ListScheduledGameweeks: %v", err)
		}
		plan, err := domain.PlanGameweeks(existing, mds, 720)
		if err != nil {
			t.Fatalf("PlanGameweeks: %v", err)
		}
		if err := repo.ApplyGameweekPlan(ctx, f.seasonID, f.compID, plan); err != nil {
			t.Fatalf("ApplyGameweekPlan: %v", err)
		}
		if err := repo.LinkFixturesToEventDays(ctx, f.compID); err != nil {
			t.Fatalf("LinkFixturesToEventDays: %v", err)
		}
		return plan
	}

	gameweekDates := func(t *testing.T) map[int]string {
		t.Helper()
		gws, err := repo.ListScheduledGameweeks(ctx, f.seasonID)
		if err != nil {
			t.Fatalf("ListScheduledGameweeks: %v", err)
		}
		out := map[int]string{}
		for _, gw := range gws {
			out[gw.Number] = gw.Date
		}
		return out
	}

	sync(t)

	t.Run("every match day has a gameweek, in calendar order", func(t *testing.T) {
		got := gameweekDates(t)
		if len(got) != 3 {
			t.Fatalf("expected 3 gameweeks for 3 match days, got %d: %v", len(got), got)
		}
		if !(got[1] < got[2] && got[2] < got[3]) {
			t.Errorf("gameweeks are not in calendar order: %v", got)
		}
	})

	// The bug that started this: fixtures added after the first schedule kept a
	// NULL event_day_id forever, so anything keyed on the event day lost them.
	t.Run("every fixture is linked to its day's event day", func(t *testing.T) {
		var unlinked int
		if err := f.pool.QueryRow(ctx, `
			SELECT COUNT(*) FROM matches m
			WHERE m.competition_id = $1::uuid
			  AND (m.event_day_id IS NULL
			       OR m.event_day_id <> (SELECT id FROM event_days WHERE date = m.date))
		`, f.compID).Scan(&unlinked); err != nil {
			t.Fatalf("link check: %v", err)
		}
		if unlinked != 0 {
			t.Errorf("%d fixtures are not linked to their event day", unlinked)
		}
	})

	// The gap this closed: linking used to ride along with a gameweek write, so
	// a season already in order never relinked and fixtures added to an existing
	// match day stayed orphaned.
	t.Run("fixtures added to an existing match day still get linked", func(t *testing.T) {
		extra := mustScan(t, f.pool,
			`INSERT INTO matches (competition_id, home_team_id, away_team_id, date, time)
			 VALUES ($1, $2, $2, CURRENT_DATE + $3::int, '17:00') RETURNING id`,
			f.compID, f.clubID, f.dayOffset+10)
		t.Cleanup(func() { f.pool.Exec(ctx, `DELETE FROM matches WHERE id = $1`, extra) })

		// The schedule itself does not change: the day already has a gameweek.
		plan := sync(t)
		if !plan.Empty() {
			t.Errorf("adding a fixture to an existing day should not reshape the schedule, got %+v", plan)
		}

		var linked string
		if err := f.pool.QueryRow(ctx,
			`SELECT COALESCE(event_day_id::text, '') FROM matches WHERE id = $1`, extra).Scan(&linked); err != nil {
			t.Fatalf("read back: %v", err)
		}
		if linked == "" {
			t.Error("a fixture added to an existing match day was left without an event day")
		}
	})

	t.Run("running it again changes nothing", func(t *testing.T) {
		before := gameweekDates(t)
		plan := sync(t)
		if !plan.Empty() {
			t.Errorf("a second sync must be a no-op, got %+v", plan)
		}
		if got := gameweekDates(t); len(got) != len(before) {
			t.Errorf("the schedule changed on a no-op sync: %v -> %v", before, got)
		}
	})

	t.Run("postponing every fixture on a day removes its gameweek", func(t *testing.T) {
		mustExec(t, f.pool, `UPDATE matches SET status = 'POSTPONED' WHERE id = $1`, dayC)
		sync(t)
		got := gameweekDates(t)
		if len(got) != 2 {
			t.Errorf("expected the postponed day's gameweek to go, got %v", got)
		}
	})

	t.Run("un-postponing brings it back", func(t *testing.T) {
		mustExec(t, f.pool, `UPDATE matches SET status = 'SCHEDULED' WHERE id = $1`, dayC)
		sync(t)
		if got := gameweekDates(t); len(got) != 3 {
			t.Errorf("expected the day's gameweek to return, got %v", got)
		}
	})

	// Renumbering makes two gameweeks swap numbers, which trips the unique
	// index on (season_id, number) unless the apply parks them out of the way
	// first. This is the case that proves it does.
	t.Run("a day inserted in the middle renumbers without collision", func(t *testing.T) {
		mid := addMatchDay(t, f.dayOffset+5, "15:00")
		t.Cleanup(func() {
			f.pool.Exec(ctx, `DELETE FROM matches WHERE id = $1`, mid)
			f.pool.Exec(ctx, `DELETE FROM fantasy_gameweeks WHERE event_day_id IN
			   (SELECT id FROM event_days WHERE date = CURRENT_DATE + $1::int)`, f.dayOffset+5)
			f.pool.Exec(ctx, `DELETE FROM event_days WHERE date = CURRENT_DATE + $1::int`, f.dayOffset+5)
		})

		sync(t)

		got := gameweekDates(t)
		if len(got) != 4 {
			t.Fatalf("expected 4 gameweeks, got %v", got)
		}
		if !(got[1] < got[2] && got[2] < got[3] && got[3] < got[4]) {
			t.Errorf("gameweeks are not in calendar order after the insert: %v", got)
		}
	})

	// A played gameweek is history. It keeps its number and its day whatever the
	// fixtures do, because points have already been awarded against it.
	t.Run("a finalized gameweek survives losing its fixtures", func(t *testing.T) {
		before := gameweekDates(t)
		mustExec(t, f.pool,
			`UPDATE fantasy_gameweeks SET status = 'FINALIZED' WHERE season_id = $1::uuid AND number = 1`,
			f.seasonID)
		// Delete every fixture on gameweek 1's day.
		mustExec(t, f.pool, `
			DELETE FROM matches WHERE competition_id = $1::uuid AND date = (
				SELECT ed.date FROM fantasy_gameweeks g
				JOIN event_days ed ON ed.id = g.event_day_id
				WHERE g.season_id = $2::uuid AND g.number = 1)
		`, f.compID, f.seasonID)

		plan := sync(t)

		after := gameweekDates(t)
		if after[1] != before[1] {
			t.Errorf("a finalized gameweek moved: was %s, now %s", before[1], after[1])
		}
		var stillThere bool
		for n, d := range after {
			if n == 1 && d == before[1] {
				stillThere = true
			}
		}
		if !stillThere {
			t.Error("a finalized gameweek was deleted when its fixtures went away")
		}
		if len(plan.Notices) == 0 {
			t.Error("expected a notice that a played gameweek lost its fixtures")
		}
	})
}

// TestMatchListingOrder pins the direction a match list comes back in.
//
// The direction used to be chosen by whether a status filter was set rather than
// by what was being shown, so the two screens that pass no filter — the admin
// match list and the match centre's default "All" tab — displayed a season's
// fixtures newest-first, with the last match day at the top.
func TestMatchListingOrder(t *testing.T) {
	f := setupFantasyFixture(t)
	ctx := context.Background()
	repo := ports.NewMatchRepository(f.pool)

	// Three match days, inserted out of order so a missing ORDER BY cannot pass
	// by accident.
	for _, spec := range []struct {
		offset int
		status string
	}{
		{f.dayOffset + 20, "FINISHED"},
		{f.dayOffset + 5, "FINISHED"},
		{f.dayOffset + 12, "FINISHED"},
	} {
		mustExec(t, f.pool,
			`INSERT INTO matches (competition_id, home_team_id, away_team_id, date, time, status, home_score, away_score)
			 VALUES ($1, $2, $2, CURRENT_DATE + $3::int, '15:00', $4, 1, 0)`,
			f.compID, f.clubID, spec.offset, spec.status)
	}
	t.Cleanup(func() {
		f.pool.Exec(ctx, `DELETE FROM matches WHERE competition_id = $1 AND status = 'FINISHED'`, f.compID)
	})

	dates := func(t *testing.T, status string) []string {
		t.Helper()
		ms, _, err := repo.GetMatches(ctx, f.compID, "", status, 1, 50, "", "")
		if err != nil {
			t.Fatalf("GetMatches(%q): %v", status, err)
		}
		out := make([]string, 0, len(ms))
		for _, m := range ms {
			out = append(out, m.Date.Format("2006-01-02"))
		}
		return out
	}

	isSorted := func(v []string, ascending bool) bool {
		for i := 1; i < len(v); i++ {
			if ascending && v[i-1] > v[i] {
				return false
			}
			if !ascending && v[i-1] < v[i] {
				return false
			}
		}
		return true
	}

	// The case from the screenshots: no filter, and the list came back backwards.
	t.Run("with no status filter, fixtures read forwards", func(t *testing.T) {
		got := dates(t, "")
		if len(got) < 3 {
			t.Fatalf("expected at least 3 matches, got %d", len(got))
		}
		if !isSorted(got, true) {
			t.Errorf("an unfiltered match list must run oldest-first, got %v", got)
		}
	})

	t.Run("scheduled fixtures read forwards", func(t *testing.T) {
		if got := dates(t, "SCHEDULED"); !isSorted(got, true) {
			t.Errorf("fixtures must run soonest-first, got %v", got)
		}
	})

	// Results are the one list that genuinely reads backwards.
	t.Run("results read backwards, newest first", func(t *testing.T) {
		got := dates(t, "FINISHED")
		if len(got) < 3 {
			t.Fatalf("expected the 3 finished matches, got %d", len(got))
		}
		if !isSorted(got, false) {
			t.Errorf("results must run newest-first, got %v", got)
		}
	})
}

// TestEmptyLockedGameweekIsClearedButPlayedOnesSurvive covers the case that left
// a permanently stuck Gameweek 1 on the live season: a gameweek locked purely
// because its deadline passed, on a date with no fixtures, that nobody had ever
// fielded a side in. It could not score and could not be removed.
//
// The SQL guard is what matters here — the plan says what should go, but the
// delete re-checks that nothing hangs off the gameweek before removing it.
func TestEmptyLockedGameweekIsClearedButPlayedOnesSurvive(t *testing.T) {
	f := setupFantasyFixture(t)
	ctx := context.Background()
	repo := ports.NewFantasyRepository(f.pool)

	// Two locked gameweeks on dates with no fixtures. One has a lineup against
	// it, the other has nothing.
	mkEmptyDay := func(t *testing.T, offset, number int) string {
		t.Helper()
		edID := mustScan(t, f.pool,
			`INSERT INTO event_days (title, date) VALUES ($1, CURRENT_DATE + $2::int) RETURNING id`,
			fmt.Sprintf("ITest Empty %d", number), offset)
		gwID := mustScan(t, f.pool,
			`INSERT INTO fantasy_gameweeks (season_id, number, event_day_id, deadline, status)
			 VALUES ($1, $2, $3, NOW() - INTERVAL '1 day', 'LOCKED') RETURNING id`,
			f.seasonID, number, edID)
		t.Cleanup(func() {
			f.pool.Exec(ctx, `DELETE FROM fantasy_gameweeks WHERE id = $1`, gwID)
			f.pool.Exec(ctx, `DELETE FROM event_days WHERE id = $1`, edID)
		})
		return gwID
	}

	emptyGW := mkEmptyDay(t, f.dayOffset+30, 90)
	playedGW := mkEmptyDay(t, f.dayOffset+31, 91)

	// Somebody actually played the second one.
	mustExec(t, f.pool,
		`INSERT INTO fantasy_lineups (team_id, gameweek_id, total_spent, points, status)
		 VALUES ($1, $2, 140.00, 42.5, 'LOCKED')`,
		f.teamID, playedGW)

	existing, err := repo.ListScheduledGameweeks(ctx, f.seasonID)
	if err != nil {
		t.Fatalf("ListScheduledGameweeks: %v", err)
	}

	// The history flag is what the planner decides on, so check it is read.
	byID := map[string]domain.ScheduledGameweek{}
	for _, gw := range existing {
		byID[gw.ID] = gw
	}
	if byID[emptyGW].HasHistory {
		t.Error("a gameweek with no lineups must not report history")
	}
	if !byID[playedGW].HasHistory {
		t.Error("a gameweek with a lineup must report history")
	}

	days, err := repo.GetScheduledMatchDays(ctx, f.compID)
	if err != nil {
		t.Fatalf("GetScheduledMatchDays: %v", err)
	}
	mds := make([]domain.MatchDay, 0, len(days))
	for _, d := range days {
		mds = append(mds, domain.MatchDay{
			Date:            d.Date,
			MatchCount:      d.MatchCount,
			EarliestKickoff: d.KickoffAt,
		})
	}

	plan, err := domain.PlanGameweeks(existing, mds, 720)
	if err != nil {
		t.Fatalf("PlanGameweeks: %v", err)
	}
	if err := repo.ApplyGameweekPlan(ctx, f.seasonID, f.compID, plan); err != nil {
		t.Fatalf("ApplyGameweekPlan: %v", err)
	}

	stillThere := func(t *testing.T, id string) bool {
		t.Helper()
		var n int
		if err := f.pool.QueryRow(ctx,
			`SELECT COUNT(*) FROM fantasy_gameweeks WHERE id = $1::uuid`, id).Scan(&n); err != nil {
			t.Fatalf("existence check: %v", err)
		}
		return n > 0
	}

	if stillThere(t, emptyGW) {
		t.Error("an empty locked gameweek should have been cleared")
	}
	if !stillThere(t, playedGW) {
		t.Error("a locked gameweek someone played in must never be deleted")
	}

	// The planner would never ask for this, which is the point: the apply must
	// refuse it anyway. A plan is computed from a snapshot, and between planning
	// and applying a manager can save a lineup — so the guard has to live in the
	// statement, not in the caller's good intentions.
	t.Run("a stale plan cannot delete a gameweek someone has played", func(t *testing.T) {
		if err := repo.ApplyGameweekPlan(ctx, f.seasonID, f.compID, domain.SchedulePlan{
			Delete: []string{playedGW},
		}); err != nil {
			t.Fatalf("ApplyGameweekPlan: %v", err)
		}
		if !stillThere(t, playedGW) {
			t.Error("the apply deleted a gameweek holding a manager's lineup")
		}
	})

	// And its points are intact.
	var points float64
	if err := f.pool.QueryRow(ctx,
		`SELECT COALESCE(SUM(points), 0) FROM fantasy_lineups WHERE gameweek_id = $1::uuid`,
		playedGW).Scan(&points); err != nil {
		t.Fatalf("points check: %v", err)
	}
	if points != 42.5 {
		t.Errorf("points were lost: got %.1f, want 42.5", points)
	}
}

// TestEmptyGameweeksNeverLock stops the artefact being created in the first
// place: locking used to depend on the deadline alone, so a gameweek on a date
// with no fixtures locked itself and then could never score.
func TestEmptyGameweeksNeverLock(t *testing.T) {
	f := setupFantasyFixture(t)
	ctx := context.Background()
	repo := ports.NewFantasyRepository(f.pool)

	// An overdue gameweek on a date that has no fixtures at all.
	edID := mustScan(t, f.pool,
		`INSERT INTO event_days (title, date) VALUES ('ITest No Fixtures', CURRENT_DATE + $1::int) RETURNING id`,
		f.dayOffset+40)
	emptyGW := mustScan(t, f.pool,
		`INSERT INTO fantasy_gameweeks (season_id, number, event_day_id, deadline, status)
		 VALUES ($1, 95, $2, NOW() - INTERVAL '1 hour', 'SCHEDULED') RETURNING id`,
		f.seasonID, edID)
	t.Cleanup(func() {
		f.pool.Exec(ctx, `DELETE FROM fantasy_gameweeks WHERE id = $1`, emptyGW)
		f.pool.Exec(ctx, `DELETE FROM event_days WHERE id = $1`, edID)
	})

	due, err := repo.GetGameweeksDueForLock(ctx)
	if err != nil {
		t.Fatalf("GetGameweeksDueForLock: %v", err)
	}
	for _, gw := range due {
		if gw.ID == emptyGW {
			t.Error("a gameweek with no fixtures must not be due for locking")
		}
	}

	// Give the day a fixture and it becomes lockable like any other.
	mustExec(t, f.pool,
		`INSERT INTO matches (competition_id, home_team_id, away_team_id, date, time)
		 VALUES ($1, $2, $2, CURRENT_DATE + $3::int, '15:00')`,
		f.compID, f.clubID, f.dayOffset+40)
	t.Cleanup(func() {
		f.pool.Exec(ctx, `DELETE FROM matches WHERE competition_id = $1 AND date = CURRENT_DATE + $2::int`,
			f.compID, f.dayOffset+40)
	})

	due, err = repo.GetGameweeksDueForLock(ctx)
	if err != nil {
		t.Fatalf("GetGameweeksDueForLock: %v", err)
	}
	var found bool
	for _, gw := range due {
		if gw.ID == emptyGW {
			found = true
		}
	}
	if !found {
		t.Error("once the day has a fixture the gameweek must lock normally")
	}
}

// TestSyncRepairsALiveSeasonWithEmptyGameweeks reproduces the shape a live
// season was actually in: nine weekly gameweeks, but fixtures on only six of
// those dates. The three empties were real match days once — their deadlines
// were derived from a real kickoff — and the fixtures were removed afterwards,
// leaving the gameweeks and their now-meaningless deadlines behind because
// nothing re-synced.
//
// One of the empties had locked itself on its stale deadline, which is what made
// it permanent. This is the end-to-end proof that a sync clears all three.
func TestSyncRepairsALiveSeasonWithEmptyGameweeks(t *testing.T) {
	f := setupFantasyFixture(t)
	ctx := context.Background()
	repo := ports.NewFantasyRepository(f.pool)

	// Clear the fixture's own gameweek and match so the season starts bare.
	mustExec(t, f.pool, `DELETE FROM fantasy_lineups WHERE gameweek_id = $1`, f.gameweekID)
	mustExec(t, f.pool, `DELETE FROM fantasy_gameweeks WHERE season_id = $1`, f.seasonID)
	mustExec(t, f.pool, `DELETE FROM matches WHERE competition_id = $1`, f.compID)

	base := f.dayOffset + 100
	// Nine weekly dates. Fixtures on all but the 1st, 5th and 9th — exactly the
	// gaps from the screenshot.
	empties := map[int]bool{0: true, 4: true, 8: true}

	var createdDays []int
	for week := 0; week < 9; week++ {
		offset := base + week*7
		createdDays = append(createdDays, offset)

		edID := mustScan(t, f.pool,
			`INSERT INTO event_days (title, date) VALUES ($1, CURRENT_DATE + $2::int) RETURNING id`,
			fmt.Sprintf("ITest Week %d", week+1), offset)

		// Every gameweek gets a deadline derived from a 13:20 kickoff, because
		// every one of these dates had fixtures when it was created.
		status := "SCHEDULED"
		if week == 0 {
			status = "LOCKED" // the stuck one
		}
		mustScan(t, f.pool,
			`INSERT INTO fantasy_gameweeks (season_id, number, event_day_id, deadline, status)
			 VALUES ($1, $2, $3, (CURRENT_DATE + $4::int) + TIME '13:05', $5) RETURNING id`,
			f.seasonID, week+1, edID, offset, status)

		// Only the six live dates keep their fixtures.
		if !empties[week] {
			for i := 0; i < 5; i++ {
				mustExec(t, f.pool,
					`INSERT INTO matches (competition_id, home_team_id, away_team_id, date, time, event_day_id)
					 VALUES ($1, $2, $2, CURRENT_DATE + $3::int, '13:20', $4)`,
					f.compID, f.clubID, offset, edID)
			}
		}
	}

	t.Cleanup(func() {
		for _, off := range createdDays {
			f.pool.Exec(ctx, `DELETE FROM fantasy_gameweeks WHERE event_day_id IN
			  (SELECT id FROM event_days WHERE date = CURRENT_DATE + $1::int)`, off)
			f.pool.Exec(ctx, `DELETE FROM matches WHERE competition_id = $1 AND date = CURRENT_DATE + $2::int`,
				f.compID, off)
			f.pool.Exec(ctx, `DELETE FROM event_days WHERE date = CURRENT_DATE + $1::int`, off)
		}
	})

	before, err := repo.ListScheduledGameweeks(ctx, f.seasonID)
	if err != nil {
		t.Fatalf("ListScheduledGameweeks: %v", err)
	}
	if len(before) != 9 {
		t.Fatalf("expected the broken season to have 9 gameweeks, got %d", len(before))
	}

	// Sync, exactly as the admin button does.
	days, err := repo.GetScheduledMatchDays(ctx, f.compID)
	if err != nil {
		t.Fatalf("GetScheduledMatchDays: %v", err)
	}
	mds := make([]domain.MatchDay, 0, len(days))
	for _, d := range days {
		mds = append(mds, domain.MatchDay{
			Date:            d.Date,
			MatchCount:      d.MatchCount,
			EarliestKickoff: d.KickoffAt,
		})
	}
	plan, err := domain.PlanGameweeks(before, mds, 720)
	if err != nil {
		t.Fatalf("PlanGameweeks: %v", err)
	}
	if err := repo.ApplyGameweekPlan(ctx, f.seasonID, f.compID, plan); err != nil {
		t.Fatalf("ApplyGameweekPlan: %v", err)
	}

	after, err := repo.ListScheduledGameweeks(ctx, f.seasonID)
	if err != nil {
		t.Fatalf("ListScheduledGameweeks: %v", err)
	}

	t.Run("only the six real match days survive", func(t *testing.T) {
		if len(after) != 6 {
			t.Fatalf("expected 6 gameweeks, got %d: %+v", len(after), after)
		}
	})

	t.Run("every remaining gameweek has fixtures", func(t *testing.T) {
		for _, gw := range after {
			var n int
			if err := f.pool.QueryRow(ctx,
				`SELECT COUNT(*) FROM matches WHERE competition_id = $1::uuid AND date = $2::date`,
				f.compID, gw.Date).Scan(&n); err != nil {
				t.Fatalf("fixture count: %v", err)
			}
			if n == 0 {
				t.Errorf("Gameweek %d (%s) has no fixtures", gw.Number, gw.Date)
			}
		}
	})

	t.Run("they are numbered 1..6 in calendar order", func(t *testing.T) {
		for i, gw := range after {
			if gw.Number != i+1 {
				t.Errorf("position %d is Gameweek %d, expected %d", i, gw.Number, i+1)
			}
			if i > 0 && after[i-1].Date >= gw.Date {
				t.Errorf("gameweeks out of calendar order: %s then %s", after[i-1].Date, gw.Date)
			}
		}
	})

	t.Run("the first real match day becomes Gameweek 1", func(t *testing.T) {
		var firstFixture string
		if err := f.pool.QueryRow(ctx,
			`SELECT MIN(date)::text FROM matches WHERE competition_id = $1::uuid`, f.compID).Scan(&firstFixture); err != nil {
			t.Fatalf("first fixture: %v", err)
		}
		if after[0].Date != firstFixture {
			t.Errorf("Gameweek 1 is %s but the season's first fixture is %s", after[0].Date, firstFixture)
		}
	})

	t.Run("deadlines are derived from each day's real kickoff", func(t *testing.T) {
		for _, gw := range after {
			var kickoff time.Time
			if err := f.pool.QueryRow(ctx,
				`SELECT MIN(date + time)::timestamptz FROM matches
				 WHERE competition_id = $1::uuid AND date = $2::date`,
				f.compID, gw.Date).Scan(&kickoff); err != nil {
				t.Fatalf("kickoff: %v", err)
			}
			want := kickoff.Add(-720 * time.Minute)
			if !gw.Deadline.Equal(want) {
				t.Errorf("Gameweek %d deadline %s, want %s (12h before the %s kickoff)",
					gw.Number, gw.Deadline, want, kickoff)
			}
		}
	})
}

// TestLineupPicksCarryEligibility guards the hydration every lineup view reads.
//
// Both GetLineup and GetLatestPriorLockedLineup (which serves rolled-over
// squads) must fill in the player's club, the club's status and whether the
// player is on the club's reserve list. When GetLineup left TeamID empty and
// the rollover query skipped club status entirely, every pick on every manager's
// sheet came back ineligible — a fake repository cannot catch that, because the
// bug was in the SQL.
func TestLineupPicksCarryEligibility(t *testing.T) {
	f := setupFantasyFixture(t)
	ctx := context.Background()
	repo := ports.NewFantasyRepository(f.pool)

	// The fixture's GW1 lineup is LOCKED, so it is also what a rollover into
	// gameweek 2 would carry forward.
	load := map[string]func(t *testing.T) *domain.FantasyLineup{
		"GetLineup": func(t *testing.T) *domain.FantasyLineup {
			l, err := repo.GetLineup(ctx, f.teamID, f.gameweekID)
			if err != nil {
				t.Fatalf("GetLineup: %v", err)
			}
			return l
		},
		"GetLatestPriorLockedLineup": func(t *testing.T) *domain.FantasyLineup {
			l, err := repo.GetLatestPriorLockedLineup(ctx, f.teamID, 2)
			if err != nil {
				t.Fatalf("GetLatestPriorLockedLineup: %v", err)
			}
			return l
		},
	}

	pickFor := func(t *testing.T, l *domain.FantasyLineup) *domain.Player {
		t.Helper()
		if l == nil {
			t.Fatal("no lineup returned")
		}
		for _, p := range l.Picks {
			if p.PlayerID == f.playerID {
				return p.Player
			}
		}
		t.Fatalf("fixture player missing from lineup")
		return nil
	}

	for name, fetch := range load {
		t.Run(name+": an active player at an active club is eligible", func(t *testing.T) {
			pl := pickFor(t, fetch(t))
			if pl.TeamID != f.clubID {
				t.Errorf("TeamID not hydrated: got %q, want %q", pl.TeamID, f.clubID)
			}
			if teamActive, eligible := domain.PickEligibility(pl); !teamActive || !eligible {
				t.Errorf("expected eligible, got teamActive=%v eligible=%v (club status %q)",
					teamActive, eligible, pl.Team.Status)
			}
		})
	}

	// A club reserve is reported, and cannot start.
	mustExec(t, f.pool, `INSERT INTO team_reserves (team_id, player_id) VALUES ($1, $2)`, f.clubID, f.playerID)
	for name, fetch := range load {
		t.Run(name+": a club reserve is flagged and cannot start", func(t *testing.T) {
			pl := pickFor(t, fetch(t))
			if !pl.IsReserve {
				t.Error("expected the reserve flag to be hydrated")
			}
			if teamActive, eligible := domain.PickEligibility(pl); !teamActive || eligible {
				t.Errorf("a reserve at an active club: want teamActive=true eligible=false, got %v %v", teamActive, eligible)
			}
		})
	}

	// The bench reads the squad, not the sheet, and must see the same flag so a
	// reserve can be shown — and kept out of the "Start" action — there too.
	t.Run("ListSquad flags a club reserve on the bench", func(t *testing.T) {
		mustExec(t, f.pool,
			`INSERT INTO fantasy_squad_players (team_id, player_id, purchase_price) VALUES ($1, $2, 10.00)`,
			f.teamID, f.playerID)
		t.Cleanup(func() {
			f.pool.Exec(ctx, `DELETE FROM fantasy_squad_players WHERE team_id = $1 AND player_id = $2`, f.teamID, f.playerID)
		})
		squad, err := ports.NewFantasySquadRepository(f.pool).ListSquad(ctx, f.teamID, "")
		if err != nil {
			t.Fatalf("ListSquad: %v", err)
		}
		found := false
		for _, sp := range squad {
			if sp.PlayerID == f.playerID {
				found = true
				if !sp.IsReserve {
					t.Error("expected the squad row to carry the reserve flag")
				}
			}
		}
		if !found {
			t.Fatal("the squad row just inserted was not listed")
		}
	})
	mustExec(t, f.pool, `DELETE FROM team_reserves WHERE player_id = $1`, f.playerID)

	// A genuinely inactive club is still caught.
	mustExec(t, f.pool, `UPDATE teams SET status = 'inactive' WHERE id = $1`, f.clubID)
	t.Cleanup(func() { f.pool.Exec(ctx, `UPDATE teams SET status = 'active' WHERE id = $1`, f.clubID) })
	for name, fetch := range load {
		t.Run(name+": a player at an inactive club is ineligible", func(t *testing.T) {
			pl := pickFor(t, fetch(t))
			if _, eligible := domain.PickEligibility(pl); eligible {
				t.Error("a player at an inactive club must be ineligible")
			}
		})
	}
}

// The lineup reminder is claimed once per team per gameweek. It used to be one
// column on the team holding a single gameweek id, so with two gameweeks open the
// claim for the second overwrote the first and the reminder went out again on
// every run. Only the real query shows that.
func TestClaimLineupReminderIsOncePerTeamPerGameweek(t *testing.T) {
	f := setupFantasyFixture(t)
	ctx := context.Background()
	repo := ports.NewFantasyRepository(f.pool)

	gw2EventDayID := mustScan(t, f.pool,
		`INSERT INTO event_days (title, date) VALUES ('ITest Reminder Day 2', CURRENT_DATE + $1::int) RETURNING id`,
		f.dayOffset+1)
	gw2ID := mustScan(t, f.pool,
		`INSERT INTO fantasy_gameweeks (season_id, number, event_day_id, deadline)
		 VALUES ($1, 2, $2, NOW() + INTERVAL '2 day') RETURNING id`,
		f.seasonID, gw2EventDayID)

	claim := func(gwID string) bool {
		t.Helper()
		ok, err := repo.ClaimLineupReminder(ctx, f.teamID, gwID)
		if err != nil {
			t.Fatalf("ClaimLineupReminder: %v", err)
		}
		return ok
	}

	if !claim(f.gameweekID) {
		t.Fatal("the first claim for gameweek 1 should win")
	}
	if !claim(gw2ID) {
		t.Fatal("the first claim for gameweek 2 should win: it is a different gameweek")
	}
	// The case that used to fail: both gameweeks claimed, then run again.
	if claim(f.gameweekID) {
		t.Error("gameweek 1 was claimed a second time after gameweek 2 was claimed")
	}
	if claim(gw2ID) {
		t.Error("gameweek 2 was claimed a second time")
	}
}
