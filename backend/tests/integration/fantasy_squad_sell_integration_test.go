package tests_integration

// Integration coverage for FantasySquadRepository.SellPlayer's vacated-slot
// handling: selling a starter must never leave a lineup silently claiming
// DRAFT/published while actually missing a pick. See fillVacatedSlot in
// internal/ports/fantasy_squad_repo.go.
//
// Skipped automatically when TEST_DB_DSN is unset — see fantasy_repo_integration_test.go.

import (
	"context"
	"fmt"
	"testing"

	"showtime-backend/internal/domain"
	"showtime-backend/internal/ports"
)

// permissiveRules zeroes out the quota/club-cap bookkeeping so these tests
// can focus on slot/position eligibility and the promote-or-demote decision
// itself, not on building a quota-compliant 14.
var permissiveRules = domain.LineupRules{Budget: 999, MinFemaleOffense: 0, MinFemaleDefense: 0, MaxPerClub: 0}

// fullRoster is the minimum set of positions/genders that can occupy all 14
// slots at once, independent of any quota minimum (QB_F's required gender
// is structural, not a quota).
var fullRoster = []struct {
	slot     domain.FantasySlot
	position string
	gender   string
}{
	{domain.SlotQBMale, "QB", "M"},
	{domain.SlotQBFemale, "QB", "F"},
	{domain.SlotRec1, "Receiver", "M"},
	{domain.SlotRec2, "Receiver", "M"},
	{domain.SlotRec3, "Receiver", "M"},
	{domain.SlotRec4, "Receiver", "M"},
	{domain.SlotRec5, "Receiver", "M"},
	{domain.SlotRusher, "Rusher", "M"},
	{domain.SlotDef1, "Defender", "M"},
	{domain.SlotDef2, "Defender", "M"},
	{domain.SlotDef3, "Defender", "M"},
	{domain.SlotDef4, "Defender", "M"},
	{domain.SlotDef5, "Defender", "M"},
	{domain.SlotDef6, "Defender", "M"},
}

// seedFullLineup signs 14 players matching every slot's structural
// requirement, prices them, and saves them as a DRAFT (complete, published)
// lineup for the fixture's gameweek. Returns the lineup id and each slot's
// player id.
func seedFullLineup(t *testing.T, f *fantasyFixture) (lineupID string, bySlot map[domain.FantasySlot]string) {
	t.Helper()
	bySlot = make(map[domain.FantasySlot]string, len(fullRoster))

	// setupFantasyFixture already saved a LOCKED lineup for (team, gameweek)
	// with one pick — (team_id, gameweek_id) is unique, so reuse and
	// overwrite that row rather than inserting a second one.
	lineupID = mustScan(t, f.pool,
		`UPDATE fantasy_lineups SET total_spent = 140.00, status = 'DRAFT', points = 0.000
		 WHERE team_id = $1 AND gameweek_id = $2 RETURNING id`,
		f.teamID, f.gameweekID)
	mustExec(t, f.pool, `DELETE FROM fantasy_lineup_picks WHERE lineup_id = $1`, lineupID)

	for i, r := range fullRoster {
		playerID := mustScan(t, f.pool,
			`INSERT INTO players (name, position, gender, team_id) VALUES ($1, $2, $3, $4) RETURNING id`,
			fmt.Sprintf("Starter %d", i), r.position, r.gender, f.clubID)
		mustExec(t, f.pool,
			`INSERT INTO fantasy_squad_players (team_id, player_id, purchase_price) VALUES ($1, $2, 10.00)`,
			f.teamID, playerID)
		setPrice(t, f, playerID, 10.00)
		mustExec(t, f.pool,
			`INSERT INTO fantasy_lineup_picks (lineup_id, player_id, slot, purchase_price) VALUES ($1, $2, $3, 10.00)`,
			lineupID, playerID, string(r.slot))
		bySlot[r.slot] = playerID
	}
	return lineupID, bySlot
}

// seedBenchPlayer signs one more player to the fixture's team without
// putting them in any lineup — an available (or, depending on position,
// ineligible) substitute for a sell to try to promote.
func seedBenchPlayer(t *testing.T, f *fantasyFixture, position, gender string, price float64) string {
	t.Helper()
	playerID := mustScan(t, f.pool,
		`INSERT INTO players (name, position, gender, team_id) VALUES ('Bench Player', $1, $2, $3) RETURNING id`,
		position, gender, f.clubID)
	mustExec(t, f.pool,
		`INSERT INTO fantasy_squad_players (team_id, player_id, purchase_price) VALUES ($1, $2, $3)`,
		f.teamID, playerID, price)
	setPrice(t, f, playerID, price)
	return playerID
}

// setPrice sets a player's season-opening price. Migration 101 auto-inserts
// a 3.00 opening price the instant a player is signed to an active club, so
// this upserts rather than plain-inserting, or it would collide with that
// trigger's own row.
func setPrice(t *testing.T, f *fantasyFixture, playerID string, price float64) {
	t.Helper()
	mustExec(t, f.pool, `
		INSERT INTO fantasy_player_prices (season_id, player_id, gameweek_id, price)
		VALUES ($1, $2, NULL, $3)
		ON CONFLICT (season_id, player_id) WHERE gameweek_id IS NULL
		DO UPDATE SET price = EXCLUDED.price
	`, f.seasonID, playerID, price)
}

func lineupStatus(t *testing.T, f *fantasyFixture, lineupID string) string {
	t.Helper()
	var status string
	if err := f.pool.QueryRow(context.Background(),
		`SELECT status FROM fantasy_lineups WHERE id = $1`, lineupID).Scan(&status); err != nil {
		t.Fatalf("failed to read lineup status: %v", err)
	}
	return status
}

func pickCount(t *testing.T, f *fantasyFixture, lineupID string) int {
	t.Helper()
	var n int
	if err := f.pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM fantasy_lineup_picks WHERE lineup_id = $1`, lineupID).Scan(&n); err != nil {
		t.Fatalf("failed to count picks: %v", err)
	}
	return n
}

func pickPlayerInSlot(t *testing.T, f *fantasyFixture, lineupID, slot string) string {
	t.Helper()
	var playerID string
	err := f.pool.QueryRow(context.Background(),
		`SELECT player_id FROM fantasy_lineup_picks WHERE lineup_id = $1 AND slot = $2`, lineupID, slot).Scan(&playerID)
	if err != nil {
		return ""
	}
	return playerID
}

func TestSellPlayer_PromotesEligibleBenchReplacement(t *testing.T) {
	f := setupFantasyFixture(t)
	lineupID, bySlot := seedFullLineup(t, f)
	bench := seedBenchPlayer(t, f, "Defender", "M", 8.00)

	repo := ports.NewFantasySquadRepository(f.pool)
	sold := bySlot[domain.SlotDef1]

	released, adjustments, err := repo.SellPlayer(context.Background(), f.teamID, f.seasonID, sold, 9.00, permissiveRules)
	if err != nil {
		t.Fatalf("SellPlayer failed: %v", err)
	}
	if released != 1 {
		t.Fatalf("expected 1 lineup touched, got %d", released)
	}
	if len(adjustments) != 1 || adjustments[0].SlotLeftEmpty || adjustments[0].PromotedPlayerID != bench {
		t.Fatalf("expected %s promoted into DEF_1, got %+v", bench, adjustments)
	}

	if got := pickCount(t, f, lineupID); got != 14 {
		t.Errorf("expected 14 picks after promotion, got %d", got)
	}
	if got := pickPlayerInSlot(t, f, lineupID, "DEF_1"); got != bench {
		t.Errorf("expected bench player %s in DEF_1, got %s", bench, got)
	}
	if got := lineupStatus(t, f, lineupID); got != "DRAFT" {
		t.Errorf("expected lineup to stay DRAFT, got %s", got)
	}
}

func TestSellPlayer_NoReplacementDemotesToPartial(t *testing.T) {
	f := setupFantasyFixture(t)
	lineupID, bySlot := seedFullLineup(t, f)
	// No bench player seeded: the squad is exactly the 14 starters.

	repo := ports.NewFantasySquadRepository(f.pool)
	sold := bySlot[domain.SlotRusher]

	_, adjustments, err := repo.SellPlayer(context.Background(), f.teamID, f.seasonID, sold, 9.00, permissiveRules)
	if err != nil {
		t.Fatalf("SellPlayer failed: %v", err)
	}
	if len(adjustments) != 1 || !adjustments[0].SlotLeftEmpty || adjustments[0].PromotedPlayerID != "" {
		t.Fatalf("expected the RUSHER slot left empty, got %+v", adjustments)
	}

	if got := pickCount(t, f, lineupID); got != 13 {
		t.Errorf("expected 13 picks after the sale, got %d", got)
	}
	if got := lineupStatus(t, f, lineupID); got != "PARTIAL" {
		t.Errorf("expected the lineup corrected to PARTIAL, got %s", got)
	}
}

func TestSellPlayer_IneligibleBenchPlayerIsSkipped(t *testing.T) {
	f := setupFantasyFixture(t)
	lineupID, bySlot := seedFullLineup(t, f)
	// A bench player exists, but their position doesn't fit the vacated
	// slot — they must be skipped, not wrongly seated.
	seedBenchPlayer(t, f, "Receiver", "M", 20.00)

	repo := ports.NewFantasySquadRepository(f.pool)
	sold := bySlot[domain.SlotDef2]

	_, adjustments, err := repo.SellPlayer(context.Background(), f.teamID, f.seasonID, sold, 9.00, permissiveRules)
	if err != nil {
		t.Fatalf("SellPlayer failed: %v", err)
	}
	if len(adjustments) != 1 || !adjustments[0].SlotLeftEmpty {
		t.Fatalf("expected DEF_2 left empty (receiver cannot fill a defender slot), got %+v", adjustments)
	}

	if got := pickCount(t, f, lineupID); got != 13 {
		t.Errorf("expected 13 picks, got %d", got)
	}
	if got := lineupStatus(t, f, lineupID); got != "PARTIAL" {
		t.Errorf("expected the lineup corrected to PARTIAL, got %s", got)
	}
}
