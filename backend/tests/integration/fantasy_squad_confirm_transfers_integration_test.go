package tests_integration

// Integration coverage for FantasySquadRepository.ConfirmTransfers: a staged
// batch of sells and buys must apply atomically, validated against the
// squad the whole batch would leave behind rather than leg by leg.
//
// Skipped automatically when TEST_DB_DSN is unset — see fantasy_repo_integration_test.go.

import (
	"context"
	"testing"

	"showtime-backend/internal/domain"
	"showtime-backend/internal/ports"
)

func squadSize(t *testing.T, f *fantasyFixture) int {
	t.Helper()
	var n int
	if err := f.pool.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM fantasy_squad_players WHERE team_id = $1 AND sold_at IS NULL`, f.teamID).Scan(&n); err != nil {
		t.Fatalf("failed to count the squad: %v", err)
	}
	return n
}

func bank(t *testing.T, f *fantasyFixture) float64 {
	t.Helper()
	var b float64
	if err := f.pool.QueryRow(context.Background(),
		`SELECT bank FROM fantasy_teams WHERE id = $1`, f.teamID).Scan(&b); err != nil {
		t.Fatalf("failed to read the bank: %v", err)
	}
	return b
}

func isOwned(t *testing.T, f *fantasyFixture, playerID string) bool {
	t.Helper()
	var owned bool
	if err := f.pool.QueryRow(context.Background(),
		`SELECT EXISTS(SELECT 1 FROM fantasy_squad_players WHERE team_id = $1 AND player_id = $2 AND sold_at IS NULL)`,
		f.teamID, playerID).Scan(&owned); err != nil {
		t.Fatalf("failed to check ownership: %v", err)
	}
	return owned
}

// marketPlayer creates a player with a season price but no squad ownership
// — something a batch can legally buy.
func marketPlayer(t *testing.T, f *fantasyFixture, position, gender string, price float64) string {
	t.Helper()
	playerID := mustScan(t, f.pool,
		`INSERT INTO players (name, position, gender, team_id) VALUES ('Market Player', $1, $2, $3) RETURNING id`,
		position, gender, f.clubID)
	setPrice(t, f, playerID, price)
	return playerID
}

func TestConfirmTransfers_FullBatchAppliesAtomically(t *testing.T) {
	f := setupFantasyFixture(t)
	seedFullLineup(t, f) // squad size 14
	bench1 := seedBenchPlayer(t, f, "Defender", "M", 5.00)
	seedBenchPlayer(t, f, "Defender", "M", 5.00)
	seedBenchPlayer(t, f, "Defender", "M", 5.00)
	seedBenchPlayer(t, f, "Defender", "M", 5.00)
	seedBenchPlayer(t, f, "Defender", "M", 5.00)
	// squad size is now 19 (14 starters + 5 bench).
	mustExec(t, f.pool, `UPDATE fantasy_teams SET bank = 50.00 WHERE id = $1`, f.teamID)

	startingBank := bank(t, f)
	newSignee := marketPlayer(t, f, "Defender", "M", 6.00)

	repo := ports.NewFantasySquadRepository(f.pool)
	adjustments, err := repo.ConfirmTransfers(
		context.Background(), f.teamID, f.seasonID,
		[]string{bench1}, []string{newSignee}, permissiveRules,
	)
	if err != nil {
		t.Fatalf("ConfirmTransfers failed: %v", err)
	}
	// bench1 wasn't a starter, so selling them vacates no lineup slot.
	if len(adjustments) != 0 {
		t.Errorf("expected no lineup adjustments from selling a bench player, got %+v", adjustments)
	}

	if got := squadSize(t, f); got != domain.SquadMax {
		t.Errorf("expected squad to stay at %d, got %d", domain.SquadMax, got)
	}
	if isOwned(t, f, bench1) {
		t.Error("expected the sold bench player to no longer be owned")
	}
	if !isOwned(t, f, newSignee) {
		t.Error("expected the newly bought player to be owned")
	}
	if got, want := bank(t, f), startingBank+5.00-6.00; got != want {
		t.Errorf("expected bank %.2f (start %.2f + sell 5.00 - buy 6.00), got %.2f", want, startingBank, got)
	}
}

func TestConfirmTransfers_RejectsABatchThatLeavesTheSquadShort(t *testing.T) {
	f := setupFantasyFixture(t)
	seedFullLineup(t, f) // squad size 14, no bench

	startingBank := bank(t, f)
	newSignee := marketPlayer(t, f, "Defender", "M", 6.00)

	repo := ports.NewFantasySquadRepository(f.pool)
	_, err := repo.ConfirmTransfers(
		context.Background(), f.teamID, f.seasonID,
		nil, []string{newSignee}, permissiveRules,
	)
	if err == nil {
		t.Fatal("expected ConfirmTransfers to reject a batch landing at 15, not 19")
	}

	if got := squadSize(t, f); got != 14 {
		t.Errorf("expected the squad to be untouched at 14, got %d", got)
	}
	if isOwned(t, f, newSignee) {
		t.Error("expected the rejected batch to leave the player unbought")
	}
	if got := bank(t, f); got != startingBank {
		t.Errorf("expected the bank untouched at %.2f, got %.2f", startingBank, got)
	}
}
