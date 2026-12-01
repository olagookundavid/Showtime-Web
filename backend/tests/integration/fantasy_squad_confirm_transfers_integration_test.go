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
		[]string{bench1}, []string{newSignee}, nil, permissiveRules,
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
		nil, []string{newSignee}, nil, permissiveRules,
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

// TestConfirmTransfers_HonorsStagedSlotOverBenchPromotion covers the bug this
// buySlots plumbing fixes: without it, selling a starter and buying their
// replacement in the same batch used to let an unrelated, pre-existing bench
// player get auto-promoted into the vacated slot instead of the new signing
// the manager actually staged there (Fill Slot / Select Replacement / Auto
// Pick's slot-filling pass) — the new signing landed on the bench instead.
func TestConfirmTransfers_HonorsStagedSlotOverBenchPromotion(t *testing.T) {
	f := setupFantasyFixture(t)
	lineupID, bySlot := seedFullLineup(t, f) // squad size 14
	// An existing bench player who would otherwise win DEF_1 by the normal
	// promote-the-best-eligible-bench-player rule.
	bench := seedBenchPlayer(t, f, "Defender", "M", 8.00)
	// Padding so the batch (one sell, one buy — net unchanged) still lands
	// at exactly SquadMax, same as every other ConfirmTransfers batch must.
	seedBenchPlayer(t, f, "Receiver", "M", 5.00)
	seedBenchPlayer(t, f, "Receiver", "M", 5.00)
	seedBenchPlayer(t, f, "Receiver", "M", 5.00)
	seedBenchPlayer(t, f, "Receiver", "M", 5.00)
	// squad size is now 19 (14 starters + 5 bench).
	mustExec(t, f.pool, `UPDATE fantasy_teams SET bank = 50.00 WHERE id = $1`, f.teamID)

	sold := bySlot[domain.SlotDef1]
	newSignee := marketPlayer(t, f, "Defender", "M", 9.00)

	repo := ports.NewFantasySquadRepository(f.pool)
	adjustments, err := repo.ConfirmTransfers(
		context.Background(), f.teamID, f.seasonID,
		[]string{sold}, []string{newSignee},
		map[string]domain.FantasySlot{newSignee: domain.SlotDef1},
		permissiveRules,
	)
	if err != nil {
		t.Fatalf("ConfirmTransfers failed: %v", err)
	}
	if len(adjustments) != 1 || adjustments[0].SlotLeftEmpty || adjustments[0].PromotedPlayerID != newSignee {
		t.Fatalf("expected the staged signing %s seated in DEF_1, got %+v", newSignee, adjustments)
	}
	if got := pickPlayerInSlot(t, f, lineupID, "DEF_1"); got != newSignee {
		t.Errorf("expected DEF_1 to hold the staged signing %s, got %s (bench candidate was %s)", newSignee, got, bench)
	}
	if !isOwned(t, f, bench) {
		t.Error("expected the untouched bench player to still be owned (just not promoted)")
	}
}

// TestConfirmTransfers_StagedSlotFallsBackToBenchWhenIneligible confirms the
// staged signing only gets first refusal, not an unconditional seat: if they
// don't actually fit the slot, the existing bench-promotion search still
// runs, same as if nothing had been staged for it.
func TestConfirmTransfers_StagedSlotFallsBackToBenchWhenIneligible(t *testing.T) {
	f := setupFantasyFixture(t)
	lineupID, bySlot := seedFullLineup(t, f) // squad size 14
	bench := seedBenchPlayer(t, f, "Defender", "M", 8.00)
	// Padding so the batch (one sell, one buy — net unchanged) still lands
	// at exactly SquadMax, same as every other ConfirmTransfers batch must.
	seedBenchPlayer(t, f, "Receiver", "M", 5.00)
	seedBenchPlayer(t, f, "Receiver", "M", 5.00)
	seedBenchPlayer(t, f, "Receiver", "M", 5.00)
	seedBenchPlayer(t, f, "Receiver", "M", 5.00)
	// squad size is now 19 (14 starters + 5 bench).
	mustExec(t, f.pool, `UPDATE fantasy_teams SET bank = 50.00 WHERE id = $1`, f.teamID)

	sold := bySlot[domain.SlotDef1]
	// Staged for DEF_1, but a Receiver cannot fill a Defender slot.
	newSignee := marketPlayer(t, f, "Receiver", "M", 9.00)

	repo := ports.NewFantasySquadRepository(f.pool)
	adjustments, err := repo.ConfirmTransfers(
		context.Background(), f.teamID, f.seasonID,
		[]string{sold}, []string{newSignee},
		map[string]domain.FantasySlot{newSignee: domain.SlotDef1},
		permissiveRules,
	)
	if err != nil {
		t.Fatalf("ConfirmTransfers failed: %v", err)
	}
	if len(adjustments) != 1 || adjustments[0].SlotLeftEmpty || adjustments[0].PromotedPlayerID != bench {
		t.Fatalf("expected the bench defender %s promoted into DEF_1 instead, got %+v", bench, adjustments)
	}
	if got := pickPlayerInSlot(t, f, lineupID, "DEF_1"); got != bench {
		t.Errorf("expected DEF_1 to hold the bench player %s, got %s", bench, got)
	}
	if !isOwned(t, f, newSignee) {
		t.Error("expected the ineligible staged signing to still be owned, just unplaced")
	}
}

// TestConfirmTransfers_FillsTwoVacatedSlotsWithTheirStagedBuys is the exact
// shape the user reported: sell two starters and stage a replacement for
// each (Auto Pick's slot-filling pass, or two manual Fill Slot picks) in one
// batch — both must land in their own intended slot, not just one of them.
func TestConfirmTransfers_FillsTwoVacatedSlotsWithTheirStagedBuys(t *testing.T) {
	f := setupFantasyFixture(t)
	lineupID, bySlot := seedFullLineup(t, f) // squad size 14
	// Padding so the batch (two sells, two buys — net unchanged) still lands
	// at exactly SquadMax.
	seedBenchPlayer(t, f, "Defender", "M", 5.00)
	seedBenchPlayer(t, f, "Defender", "M", 5.00)
	seedBenchPlayer(t, f, "Defender", "M", 5.00)
	seedBenchPlayer(t, f, "Defender", "M", 5.00)
	seedBenchPlayer(t, f, "Defender", "M", 5.00)
	// squad size is now 19 (14 starters + 5 bench).
	mustExec(t, f.pool, `UPDATE fantasy_teams SET bank = 50.00 WHERE id = $1`, f.teamID)

	soldDef := bySlot[domain.SlotDef2]
	soldRec := bySlot[domain.SlotRec3]
	newDef := marketPlayer(t, f, "Defender", "M", 9.00)
	newRec := marketPlayer(t, f, "Receiver", "M", 9.00)

	repo := ports.NewFantasySquadRepository(f.pool)
	adjustments, err := repo.ConfirmTransfers(
		context.Background(), f.teamID, f.seasonID,
		[]string{soldDef, soldRec}, []string{newDef, newRec},
		map[string]domain.FantasySlot{newDef: domain.SlotDef2, newRec: domain.SlotRec3},
		permissiveRules,
	)
	if err != nil {
		t.Fatalf("ConfirmTransfers failed: %v", err)
	}
	if len(adjustments) != 2 {
		t.Fatalf("expected 2 lineup adjustments, got %+v", adjustments)
	}
	for _, adj := range adjustments {
		if adj.SlotLeftEmpty {
			t.Errorf("slot %s was left empty, expected its staged signing seated", adj.Slot)
		}
	}
	if got := pickPlayerInSlot(t, f, lineupID, "DEF_2"); got != newDef {
		t.Errorf("expected DEF_2 to hold the staged signing %s, got %s", newDef, got)
	}
	if got := pickPlayerInSlot(t, f, lineupID, "REC_3"); got != newRec {
		t.Errorf("expected REC_3 to hold the staged signing %s, got %s", newRec, got)
	}
	if got := pickCount(t, f, lineupID); got != 14 {
		t.Errorf("expected the lineup to stay whole at 14 picks, got %d", got)
	}
}

// TestConfirmTransfers_StagedSlotFillsAnAlreadyEmptySlot covers a buy staged
// for a slot that no sale in this same batch vacated — a lineup that was
// never fully set, or an earlier sale with nobody eligible to promote at the
// time. The Transfers pitch previews it the same way either way, so Confirm
// should honor it either way.
func TestConfirmTransfers_StagedSlotFillsAnAlreadyEmptySlot(t *testing.T) {
	f := setupFantasyFixture(t)
	lineupID, _ := seedFullLineup(t, f)
	// Vacate DEF_1 directly, with no corresponding sell in this batch.
	mustExec(t, f.pool, `DELETE FROM fantasy_lineup_picks WHERE lineup_id = $1 AND slot = 'DEF_1'`, lineupID)
	// Bench depth so the batch can land at SquadMax (19) buying just one.
	seedBenchPlayer(t, f, "Defender", "M", 5.00)
	seedBenchPlayer(t, f, "Defender", "M", 5.00)
	seedBenchPlayer(t, f, "Defender", "M", 5.00)
	seedBenchPlayer(t, f, "Defender", "M", 5.00)
	mustExec(t, f.pool, `UPDATE fantasy_teams SET bank = 50.00 WHERE id = $1`, f.teamID)

	newSignee := marketPlayer(t, f, "Defender", "M", 9.00)

	repo := ports.NewFantasySquadRepository(f.pool)
	_, err := repo.ConfirmTransfers(
		context.Background(), f.teamID, f.seasonID,
		nil, []string{newSignee},
		map[string]domain.FantasySlot{newSignee: domain.SlotDef1},
		permissiveRules,
	)
	if err != nil {
		t.Fatalf("ConfirmTransfers failed: %v", err)
	}
	if got := pickPlayerInSlot(t, f, lineupID, "DEF_1"); got != newSignee {
		t.Errorf("expected DEF_1 to hold the staged signing %s, got %s", newSignee, got)
	}
	if got := pickCount(t, f, lineupID); got != 14 {
		t.Errorf("expected the lineup back to 14 picks, got %d", got)
	}
}
