package ports

import (
	"context"
	"errors"
	"fmt"
	"time"

	"showtime-backend/internal/domain"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrAlreadyOwned is returned when a manager tries to sign a player they hold.
var ErrAlreadyOwned = errors.New("this player is already in your squad")

// ErrNotOwned is returned when a manager tries to sell someone they do not own.
var ErrNotOwned = errors.New("this player is not in your squad")

type IFantasySquadRepository interface {
	// ListSquad returns the players a manager currently owns, marking the ones
	// in the given gameweek's lineup as starters. Pass an empty gameweekID to
	// skip that marking.
	ListSquad(ctx context.Context, teamID, gameweekID string) ([]domain.SquadPlayer, error)
	// GetBank returns unspent money.
	GetBank(ctx context.Context, teamID string) (float64, error)
	// GetMarketPlayer returns what a player costs today and the club they play
	// for — the two things a purchase has to be checked against.
	GetMarketPlayer(ctx context.Context, seasonID, playerID string) (price float64, clubID string, err error)
	// BuyPlayer signs a player and debits the bank in one transaction.
	BuyPlayer(ctx context.Context, teamID, playerID string, price float64) error
	// SellPlayer releases a player, credits the bank, and — for every lineup
	// that just lost them as a starter — either promotes the best eligible
	// bench replacement into the vacated slot, or corrects that lineup's own
	// status so it stops claiming a completeness it no longer has. rules is
	// the season's lineup rules, needed to check a promotion candidate
	// against the lineup's other picks (club cap, gender quotas).
	SellPlayer(ctx context.Context, teamID, seasonID, playerID string, price float64, rules domain.LineupRules) (releasedFrom int, adjustments []domain.LineupSaleAdjustment, err error)
	// ConfirmTransfers applies a whole batch of sells and buys atomically: all
	// or nothing, validated against the squad the batch would leave behind
	// (budget, club cap, final squad size) rather than leg by leg. Each sell
	// in the batch gets the same vacated-slot handling SellPlayer gives a
	// single sale — except a buy the manager staged for that exact slot
	// (buySlots, player id -> slot) gets first refusal on it over an
	// existing bench player, and any staged slot that was already empty
	// (not vacated by this batch) gets the same chance afterward.
	ConfirmTransfers(ctx context.Context, teamID, seasonID string, sells, buys []string, buySlots map[string]domain.FantasySlot, rules domain.LineupRules) ([]domain.LineupSaleAdjustment, error)
}

type FantasySquadRepository struct {
	pool *pgxpool.Pool
}

func NewFantasySquadRepository(pool *pgxpool.Pool) IFantasySquadRepository {
	return &FantasySquadRepository{pool: pool}
}

func (r *FantasySquadRepository) ListSquad(ctx context.Context, teamID, gameweekID string) ([]domain.SquadPlayer, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	// The current price comes from the season's live market: the gameweek-
	// specific row when one exists, otherwise the opening price. It is what a
	// sale would fetch, and is deliberately not the price that was paid.
	rows, err := r.pool.Query(ctx, `
		SELECT sp.id::text, sp.team_id::text, sp.player_id::text, sp.purchase_price,
		       COALESCE((
		           SELECT pp.price FROM fantasy_player_prices pp
		           WHERE pp.player_id = sp.player_id AND pp.season_id = ft.season_id
		           ORDER BY (pp.gameweek_id IS NULL), pp.created_at DESC
		           LIMIT 1
		       ), sp.purchase_price) AS current_price,
		       p.name, COALESCE(p.image, ''), COALESCE(p.position, '-'), COALESCE(p.gender, ''),
		       COALESCE(p.team_id::text, ''), COALESCE(t.name, ''), COALESCE(t.short_name, ''), COALESCE(t.logo, ''),
		       EXISTS (
		           SELECT 1 FROM fantasy_lineup_picks flp
		           JOIN fantasy_lineups fl ON fl.id = flp.lineup_id
		           WHERE flp.player_id = sp.player_id
		             AND fl.team_id = sp.team_id
		             AND ($2 = '' OR fl.gameweek_id::text = $2)
		       ) AS starting,
		       (COALESCE(t.status, 'active') = 'active' AND p.team_id IS NOT NULL) AS team_active,
		       COALESCE(p.status, 'active') AS player_status,
		       EXISTS (SELECT 1 FROM team_reserves tr WHERE tr.player_id = sp.player_id) AS is_reserve,
		       (SELECT COUNT(*) FROM fantasy_squad_players o
		        JOIN fantasy_teams oft ON oft.id = o.team_id
		        WHERE o.player_id = sp.player_id AND o.sold_at IS NULL
		          AND oft.season_id = ft.season_id) AS owned_by,
		       (SELECT COUNT(*) FROM fantasy_teams st WHERE st.season_id = ft.season_id) AS season_teams
		FROM fantasy_squad_players sp
		JOIN fantasy_teams ft ON ft.id = sp.team_id
		JOIN players p ON p.id = sp.player_id
		LEFT JOIN teams t ON t.id = p.team_id
		WHERE sp.team_id = $1 AND sp.sold_at IS NULL
		ORDER BY p.position, p.name, sp.player_id
	`, teamID, gameweekID)
	if err != nil {
		return nil, fmt.Errorf("failed to list squad: %w", err)
	}
	defer rows.Close()

	squad := make([]domain.SquadPlayer, 0)
	for rows.Next() {
		var s domain.SquadPlayer
		var seasonTeams int
		if err := rows.Scan(&s.ID, &s.TeamID, &s.PlayerID, &s.PurchasePrice, &s.CurrentPrice,
			&s.Name, &s.Image, &s.Position, &s.Gender, &s.ClubID, &s.ClubName, &s.ClubShortName, &s.ClubLogo,
			&s.Starting, &s.TeamActive, &s.PlayerStatus, &s.IsReserve, &s.OwnedBy, &seasonTeams); err != nil {
			return nil, fmt.Errorf("failed to scan squad player: %w", err)
		}
		if seasonTeams > 0 {
			s.SelectedByPct = float64(s.OwnedBy) / float64(seasonTeams) * 100
		}
		squad = append(squad, s)
	}
	return squad, rows.Err()
}

func (r *FantasySquadRepository) GetBank(ctx context.Context, teamID string) (float64, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	var bank float64
	if err := r.pool.QueryRow(ctx,
		`SELECT bank FROM fantasy_teams WHERE id = $1`, teamID).Scan(&bank); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, errors.New("team not found")
		}
		return 0, fmt.Errorf("failed to read bank: %w", err)
	}
	return bank, nil
}

// GetMarketPlayer reads the live price the same way ListSquad does: the
// gameweek row when one exists, otherwise the season's opening price.
// It verifies that the player belongs to an active club participating in this competition.
func (r *FantasySquadRepository) GetMarketPlayer(ctx context.Context, seasonID, playerID string) (float64, string, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	var price float64
	var clubID string
	var teamStatus string
	var compEligible bool
	var playerStatus string
	var isReserve bool
	err := r.pool.QueryRow(ctx, `
		SELECT COALESCE((
		           SELECT pp.price FROM fantasy_player_prices pp
		           WHERE pp.player_id = p.id AND pp.season_id = $1
		           ORDER BY (pp.gameweek_id IS NULL), pp.created_at DESC
		           LIMIT 1
		       ), 3.00),
		       COALESCE(p.team_id::text, ''),
		       COALESCE(t.status, 'active'),
		       COALESCE(p.status, 'active'),
		       EXISTS (
		           SELECT 1 FROM competition_teams ct
		           JOIN fantasy_seasons fs ON fs.id = $1
		           WHERE ct.competition_id = fs.competition_id AND ct.team_id = p.team_id
		       ) OR NOT EXISTS (
		           SELECT 1 FROM competition_teams ct
		           JOIN fantasy_seasons fs ON fs.id = $1
		           WHERE ct.competition_id = fs.competition_id
		       ),
		       EXISTS (
		           SELECT 1 FROM team_reserves tr
		           WHERE tr.player_id = p.id
		       )
		FROM players p
		LEFT JOIN teams t ON p.team_id = t.id
		WHERE p.id = $2
	`, seasonID, playerID).Scan(&price, &clubID, &teamStatus, &playerStatus, &compEligible, &isReserve)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, "", errors.New("player not found")
		}
		return 0, "", fmt.Errorf("failed to read the player's price: %w", err)
	}
	// A deleted player keeps their price row, so without this check they could
	// still be signed by id even though they no longer appear in the market.
	if playerStatus != "active" {
		return 0, "", errors.New("this player has been deleted and cannot be signed")
	}
	if isReserve {
		return 0, "", errors.New("reserve squad players cannot be signed to a fantasy squad")
	}
	if clubID == "" || teamStatus != "active" {
		return 0, "", errors.New("players from inactive teams cannot be signed to a fantasy squad")
	}
	if !compEligible {
		return 0, "", errors.New("players whose teams are not participating in this competition cannot be signed")
	}
	return price, clubID, nil
}

// BuyPlayer signs a player at the given price.
//
// The bank row is locked first so two concurrent buys cannot both read the same
// balance and overspend it. The column's non-negative CHECK is the last line: an
// overdraft fails the transaction rather than persisting.
//
// The squad-size cap is re-checked here, inside the lock, rather than trusting
// the caller's earlier count: two buy requests fired at once would otherwise
// both read a squad one below the cap and both insert, landing at
// SquadMax+1. Serializing on the team row (the same lock the budget check
// already takes) makes the second request see the first's insert before it
// commits its own.
func (r *FantasySquadRepository) BuyPlayer(ctx context.Context, teamID, playerID string, price float64) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var bank float64
	if err := tx.QueryRow(ctx,
		`SELECT bank FROM fantasy_teams WHERE id = $1 FOR UPDATE`, teamID).Scan(&bank); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return errors.New("team not found")
		}
		return err
	}
	if bank+domain.BudgetEpsilon < price {
		return fmt.Errorf("you have %.2f SC in the bank and this costs %.2f SC", bank, price)
	}

	var squadSize int
	if err := tx.QueryRow(ctx,
		`SELECT COUNT(*) FROM fantasy_squad_players WHERE team_id = $1 AND sold_at IS NULL`,
		teamID).Scan(&squadSize); err != nil {
		return fmt.Errorf("failed to count the squad: %w", err)
	}
	if squadSize >= domain.SquadMax {
		return fmt.Errorf("your squad is full at %d players — sell someone before signing another", domain.SquadMax)
	}

	tag, err := tx.Exec(ctx, `
		INSERT INTO fantasy_squad_players (team_id, player_id, purchase_price)
		VALUES ($1, $2, $3)
		ON CONFLICT DO NOTHING
	`, teamID, playerID, price)
	if err != nil {
		return fmt.Errorf("failed to sign player: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrAlreadyOwned
	}

	if _, err := tx.Exec(ctx,
		`UPDATE fantasy_teams SET bank = bank - $1, updated_at = NOW() WHERE id = $2`,
		price, teamID); err != nil {
		return fmt.Errorf("failed to debit the bank: %w", err)
	}
	return tx.Commit(ctx)
}

// SellPlayer releases a player and credits the bank.
//
// A sold player is dropped from every lineup that still names them, locked
// ones included: you cannot field someone you no longer own. For each
// starting slot the sale vacates, the best eligible bench replacement is
// promoted into it automatically so the lineup is never left with an
// accidental hole — see fillVacatedSlot. Only when nobody eligible is left
// does the slot stay empty, and in that case the lineup's own status is
// corrected so it stops claiming a completeness it no longer has. The
// lineup's points are re-totalled from what is left so the table stays
// honest.
func (r *FantasySquadRepository) SellPlayer(
	ctx context.Context, teamID, seasonID, playerID string, price float64, rules domain.LineupRules,
) (int, []domain.LineupSaleAdjustment, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, nil, err
	}
	defer tx.Rollback(ctx)

	// Lock the bank row first, in the same order BuyPlayer takes it, so a buy
	// and a sell running together cannot deadlock.
	if _, err := tx.Exec(ctx,
		`SELECT bank FROM fantasy_teams WHERE id = $1 FOR UPDATE`, teamID); err != nil {
		return 0, nil, err
	}

	tag, err := tx.Exec(ctx, `
		UPDATE fantasy_squad_players
		SET sold_at = NOW(), sold_price = $3
		WHERE team_id = $1 AND player_id = $2 AND sold_at IS NULL
	`, teamID, playerID, price)
	if err != nil {
		return 0, nil, fmt.Errorf("failed to release player: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return 0, nil, ErrNotOwned
	}

	adjustments, released, err := r.sellOneTx(ctx, tx, teamID, seasonID, playerID, rules, nil, nil)
	if err != nil {
		return 0, nil, err
	}

	if err := r.retotalAndCreditTx(ctx, tx, teamID, price); err != nil {
		return 0, nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, nil, err
	}
	return released, adjustments, nil
}

// sellOneTx drops one player from every non-finalized lineup that still names
// them — locked ones included, same as before: a finalised gameweek is
// history and stays that way, but the current gameweek is fair game, locked
// or not, which is the cost of selling mid-match-day and is the intended
// behaviour. For each vacated slot it tries to seat the best eligible bench
// replacement without breaking another rule (club cap, gender quotas,
// all-rounder cap), re-validating against the lineup's OTHER picks rather
// than just checking slot/position fit. It does not touch the bank or
// re-total anything; callers do that once, after every sale in a batch has
// run.
//
// slotBuyers/placed are ConfirmTransfers' bookkeeping for buys the manager
// staged for a specific slot (Fill Slot, Select Replacement, Auto Pick's
// slot-filling pass): when a vacated slot has a matching entry, that signing
// gets first refusal on it — see fillVacatedSlot — and placed is marked so
// the batch's later already-empty-slot pass doesn't also try to seat them.
// A plain single sale (SellPlayer) has neither, so both are nil here.
func (r *FantasySquadRepository) sellOneTx(
	ctx context.Context, tx pgx.Tx, teamID, seasonID, playerID string, rules domain.LineupRules,
	slotBuyers map[domain.FantasySlot]domain.LineupCandidate, placed map[string]bool,
) ([]domain.LineupSaleAdjustment, int, error) {
	rows, err := tx.Query(ctx, `
		DELETE FROM fantasy_lineup_picks flp
		USING fantasy_lineups fl, fantasy_gameweeks fgw
		WHERE flp.lineup_id = fl.id
		  AND fgw.id = fl.gameweek_id
		  AND fl.team_id = $1
		  AND flp.player_id = $2
		  AND fgw.status <> 'FINALIZED'
		RETURNING fl.id, fl.gameweek_id, fgw.number, flp.slot
	`, teamID, playerID)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to release the player from the lineup: %w", err)
	}
	type vacated struct {
		lineupID, gameweekID, slot string
		gameweekNumber             int
	}
	var vacatedList []vacated
	for rows.Next() {
		var v vacated
		if err := rows.Scan(&v.lineupID, &v.gameweekID, &v.gameweekNumber, &v.slot); err != nil {
			rows.Close()
			return nil, 0, err
		}
		vacatedList = append(vacatedList, v)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	adjustments := make([]domain.LineupSaleAdjustment, 0, len(vacatedList))
	for _, v := range vacatedList {
		slot := domain.FantasySlot(v.slot)
		var preferred *domain.LineupCandidate
		if c, ok := slotBuyers[slot]; ok && !placed[c.PlayerID] {
			preferred = &c
		}
		adj, err := r.fillVacatedSlot(ctx, tx, teamID, seasonID, v.lineupID, v.gameweekID, v.gameweekNumber, slot, rules, preferred)
		if err != nil {
			return nil, 0, err
		}
		if preferred != nil && adj.PromotedPlayerID == preferred.PlayerID {
			placed[preferred.PlayerID] = true
		}
		adjustments = append(adjustments, adj)
	}
	return adjustments, len(vacatedList), nil
}

// loadLineupPicks reads one lineup's current picks, resolved to the fields
// the slot-placement rules need. Shared by fillVacatedSlot and
// ConfirmTransfers' already-empty-slot pass.
func (r *FantasySquadRepository) loadLineupPicks(ctx context.Context, tx pgx.Tx, lineupID string) ([]domain.LineupCandidate, error) {
	rows, err := tx.Query(ctx, `
		SELECT flp.slot, flp.player_id, p.name, COALESCE(p.position, '-'), COALESCE(p.gender, 'M'),
		       COALESCE(p.team_id::text, ''), flp.purchase_price
		FROM fantasy_lineup_picks flp
		JOIN players p ON p.id = flp.player_id
		WHERE flp.lineup_id = $1
	`, lineupID)
	if err != nil {
		return nil, fmt.Errorf("failed to load the lineup's other picks: %w", err)
	}
	defer rows.Close()
	var picks []domain.LineupCandidate
	for rows.Next() {
		var c domain.LineupCandidate
		if err := rows.Scan(&c.Slot, &c.PlayerID, &c.Name, &c.Position, &c.Gender, &c.TeamID, &c.Price); err != nil {
			return nil, err
		}
		picks = append(picks, c)
	}
	return picks, rows.Err()
}

// placeCandidateInSlot seats one candidate into one lineup's otherwise-empty
// slot, if doing so keeps every other rule intact too: the slot's own
// position/gender fit, no duplicate player, club cap, all-rounder cap, and —
// once the sheet is complete — the two gender minimums. Returns false (no
// error) rather than failing the batch when the candidate simply doesn't fit
// — that is an expected, non-fatal outcome here, not a bug. Shared by
// fillVacatedSlot (seating the best eligible bench player, or the manager's
// own staged choice, after a sale) and ConfirmTransfers' already-empty-slot
// pass (seating a staged choice into a gap this batch didn't create).
func (r *FantasySquadRepository) placeCandidateInSlot(
	ctx context.Context, tx pgx.Tx, lineupID string, slot domain.FantasySlot,
	candidate domain.LineupCandidate, otherPicks []domain.LineupCandidate, rules domain.LineupRules,
) (bool, error) {
	spec, ok := domain.SlotSpecFor(slot)
	if !ok || !spec.Accepts(candidate.Position, candidate.Gender) {
		return false, nil
	}
	candidate.Slot = slot

	trial := append(append([]domain.LineupCandidate{}, otherPicks...), candidate)
	if _, err := domain.ValidatePartialLineup(trial, rules); err != nil {
		return false, nil // fails club cap / all-rounder cap / duplicate
	}
	if domain.IsLineupComplete(trial) {
		if _, err := domain.ValidateLineup(trial, rules); err != nil {
			return false, nil // complete but misses a female minimum
		}
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO fantasy_lineup_picks (lineup_id, player_id, slot, purchase_price, points)
		VALUES ($1, $2, $3, $4, 0.000)
	`, lineupID, candidate.PlayerID, slot, candidate.Price); err != nil {
		return false, fmt.Errorf("failed to seat a lineup pick: %w", err)
	}
	return true, nil
}

// fillVacatedSlot tries to keep one lineup whole after a sale emptied a slot
// in it. The manager's own staged replacement for this exact slot (Fill
// Slot, Select Replacement, Auto Pick's slot-filling pass) gets first
// refusal — that is who the Transfers pitch previewed there — and only if
// they don't keep the lineup legal (a rule the client preview doesn't check)
// does the search fall back to the best eligible bench player, same as
// before Transfers could stage a slot at all. If nobody qualifies, the slot
// stays empty and the lineup's own status is corrected so it never again
// claims a completeness it no longer has, mirroring exactly what
// LockLineupsForGameweek already does for this same shape of problem.
func (r *FantasySquadRepository) fillVacatedSlot(
	ctx context.Context, tx pgx.Tx,
	teamID, seasonID, lineupID, gameweekID string, gameweekNumber int, slot domain.FantasySlot,
	rules domain.LineupRules, preferred *domain.LineupCandidate,
) (domain.LineupSaleAdjustment, error) {
	adj := domain.LineupSaleAdjustment{
		LineupID: lineupID, GameweekID: gameweekID, GameweekNumber: gameweekNumber, Slot: slot,
	}
	if _, ok := domain.SlotSpecFor(slot); !ok {
		adj.SlotLeftEmpty = true
		return adj, nil
	}

	// The lineup's other picks, as they stand right after the deletion —
	// already excludes the sold player.
	otherPicks, err := r.loadLineupPicks(ctx, tx, lineupID)
	if err != nil {
		return adj, err
	}

	if preferred != nil {
		ok, err := r.placeCandidateInSlot(ctx, tx, lineupID, slot, *preferred, otherPicks, rules)
		if err != nil {
			return adj, err
		}
		if ok {
			adj.PromotedPlayerID, adj.PromotedPlayerName = preferred.PlayerID, preferred.Name
			return adj, nil
		}
	}

	// Candidates: owned by this team, not already in this lineup, active club,
	// not a club reserve, not a deactivated player — the same eligibility
	// GetLineupCandidates already uses. Ordered price-descending (a quality
	// proxy), player_id ascending as a deterministic tie-break.
	candRows, err := tx.Query(ctx, `
		SELECT sp.player_id, p.name, COALESCE(p.position, '-'), COALESCE(p.gender, 'M'), COALESCE(p.team_id::text, ''),
		       COALESCE(gwp.price, openp.price, 3.00) AS current_price
		FROM fantasy_squad_players sp
		JOIN players p ON p.id = sp.player_id
		LEFT JOIN teams t ON t.id = p.team_id
		LEFT JOIN fantasy_player_prices gwp
		       ON gwp.player_id = sp.player_id AND gwp.season_id = $3 AND gwp.gameweek_id = $4
		LEFT JOIN fantasy_player_prices openp
		       ON openp.player_id = sp.player_id AND openp.season_id = $3 AND openp.gameweek_id IS NULL
		WHERE sp.team_id = $1
		  AND sp.sold_at IS NULL
		  AND COALESCE(p.status, 'active') = 'active'
		  AND p.team_id IS NOT NULL
		  AND COALESCE(t.status, 'active') = 'active'
		  AND NOT EXISTS (SELECT 1 FROM team_reserves tr WHERE tr.player_id = sp.player_id)
		  AND NOT EXISTS (SELECT 1 FROM fantasy_lineup_picks flp WHERE flp.lineup_id = $2 AND flp.player_id = sp.player_id)
		ORDER BY current_price DESC, sp.player_id ASC
	`, teamID, lineupID, seasonID, gameweekID)
	if err != nil {
		return adj, fmt.Errorf("failed to list bench candidates: %w", err)
	}
	var candidates []domain.LineupCandidate
	for candRows.Next() {
		var c domain.LineupCandidate
		if err := candRows.Scan(&c.PlayerID, &c.Name, &c.Position, &c.Gender, &c.TeamID, &c.Price); err != nil {
			candRows.Close()
			return adj, err
		}
		candidates = append(candidates, c)
	}
	candRows.Close()
	if err := candRows.Err(); err != nil {
		return adj, err
	}

	// The candidate query is fully drained before any INSERT/UPDATE below —
	// a transaction holds one connection, so issuing a write while candRows
	// is still open would deadlock the connection against itself.
	for _, c := range candidates {
		ok, err := r.placeCandidateInSlot(ctx, tx, lineupID, slot, c, otherPicks, rules)
		if err != nil {
			return adj, err
		}
		if ok {
			adj.PromotedPlayerID, adj.PromotedPlayerName = c.PlayerID, c.Name
			return adj, nil
		}
	}

	// No candidate kept the lineup legal. The slot stays empty. If this lineup
	// was claiming to be DRAFT/LOCKED (published), it no longer has 14 valid
	// picks, so correct it the same way SaveLineup already would.
	adj.SlotLeftEmpty = true
	if _, err := tx.Exec(ctx, `
		UPDATE fantasy_lineups
		SET status = 'PARTIAL', points = 0.000, updated_at = NOW()
		WHERE id = $1 AND status IN ('DRAFT', 'LOCKED')
	`, lineupID); err != nil {
		return adj, fmt.Errorf("failed to correct the lineup's status: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE fantasy_lineup_picks SET points = 0.000 WHERE lineup_id = $1
	`, lineupID); err != nil {
		return adj, fmt.Errorf("failed to zero the lineup's pick points: %w", err)
	}
	return adj, nil
}

// retotalAndCreditTx re-totals every non-finalized lineup's points/spend from
// the picks that remain and credits netAmount to the bank (negative to
// debit). Shared by SellPlayer and ConfirmTransfers so both apply the same
// bookkeeping once, after every leg of a sale/batch has already run.
func (r *FantasySquadRepository) retotalAndCreditTx(ctx context.Context, tx pgx.Tx, teamID string, netAmount float64) error {
	if _, err := tx.Exec(ctx, `
		UPDATE fantasy_lineups fl
		SET points = COALESCE((
		        SELECT SUM(p.points) FROM fantasy_lineup_picks p WHERE p.lineup_id = fl.id
		    ), 0),
		    total_spent = COALESCE((
		        SELECT SUM(p.purchase_price) FROM fantasy_lineup_picks p WHERE p.lineup_id = fl.id
		    ), 0),
		    updated_at = NOW()
		FROM fantasy_gameweeks fgw
		WHERE fgw.id = fl.gameweek_id
		  AND fl.team_id = $1
		  AND fgw.status <> 'FINALIZED'
	`, teamID); err != nil {
		return fmt.Errorf("failed to re-total the lineup: %w", err)
	}

	// The season total is rebuilt from the locked lineups rather than adjusted,
	// so it can never drift from the picks that remain.
	if _, err := tx.Exec(ctx, `
		UPDATE fantasy_teams ft
		SET bank = bank + $2,
		    total_points = COALESCE((
		        SELECT SUM(fl.points) FROM fantasy_lineups fl
		        WHERE fl.team_id = ft.id AND fl.status = 'LOCKED'
		    ), 0),
		    updated_at = NOW()
		WHERE ft.id = $1
	`, teamID, netAmount); err != nil {
		return fmt.Errorf("failed to credit the bank: %w", err)
	}
	return nil
}

// ConfirmTransfers applies a whole batch of sells and buys atomically. The
// batch is validated against the squad it would leave behind — final size,
// budget, club cap — before anything is written, rather than leg by leg, so
// a batch that only works because of the order its legs run in never
// partially succeeds.
func (r *FantasySquadRepository) ConfirmTransfers(
	ctx context.Context, teamID, seasonID string, sells, buys []string, buySlots map[string]domain.FantasySlot, rules domain.LineupRules,
) ([]domain.LineupSaleAdjustment, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var bank float64
	if err := tx.QueryRow(ctx,
		`SELECT bank FROM fantasy_teams WHERE id = $1 FOR UPDATE`, teamID).Scan(&bank); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errors.New("team not found")
		}
		return nil, err
	}

	// Current squad's club composition, for the projected club-cap check below
	// and to confirm every "sell" is actually owned.
	clubRows, err := tx.Query(ctx, `
		SELECT sp.player_id, COALESCE(p.team_id::text, '')
		FROM fantasy_squad_players sp
		JOIN players p ON p.id = sp.player_id
		WHERE sp.team_id = $1 AND sp.sold_at IS NULL
	`, teamID)
	if err != nil {
		return nil, fmt.Errorf("failed to read the squad: %w", err)
	}
	clubByPlayer := map[string]string{}
	for clubRows.Next() {
		var playerID, clubID string
		if err := clubRows.Scan(&playerID, &clubID); err != nil {
			clubRows.Close()
			return nil, err
		}
		clubByPlayer[playerID] = clubID
	}
	clubRows.Close()
	if err := clubRows.Err(); err != nil {
		return nil, err
	}

	sellSet := make(map[string]bool, len(sells))
	for _, playerID := range sells {
		if _, owned := clubByPlayer[playerID]; !owned {
			return nil, ErrNotOwned
		}
		sellSet[playerID] = true
	}

	finalSize := len(clubByPlayer) - len(sells) + len(buys)
	if finalSize > domain.SquadMax {
		return nil, fmt.Errorf("a squad may hold at most %d players, this batch would leave %d", domain.SquadMax, finalSize)
	}
	if finalSize != domain.SquadMax {
		return nil, fmt.Errorf("confirming transfers needs a full squad of %d players, this batch would leave %d", domain.SquadMax, finalSize)
	}

	// Price every leg before writing anything. Sells price at today's market
	// rate, the same expression ListSquad's current_price column uses. Buys
	// reuse GetMarketPlayer, which also carries the deleted/reserve/inactive-
	// club/competition-eligibility checks a buy already has to pass.
	sellPrices := make(map[string]float64, len(sells))
	for _, playerID := range sells {
		var currentPrice float64
		if err := tx.QueryRow(ctx, `
			SELECT COALESCE((
			    SELECT pp.price FROM fantasy_player_prices pp
			    WHERE pp.player_id = sp.player_id AND pp.season_id = $2
			    ORDER BY (pp.gameweek_id IS NULL), pp.created_at DESC
			    LIMIT 1
			), sp.purchase_price)
			FROM fantasy_squad_players sp
			WHERE sp.team_id = $1 AND sp.player_id = $3 AND sp.sold_at IS NULL
		`, teamID, seasonID, playerID).Scan(&currentPrice); err != nil {
			return nil, fmt.Errorf("failed to price a player being sold: %w", err)
		}
		sellPrices[playerID] = currentPrice
	}

	buysSet := make(map[string]bool, len(buys))
	for _, playerID := range buys {
		buysSet[playerID] = true
	}

	buyPrices := make(map[string]float64, len(buys))
	buyClubs := make(map[string]string, len(buys))
	for _, playerID := range buys {
		price, clubID, err := r.GetMarketPlayer(ctx, seasonID, playerID)
		if err != nil {
			return nil, err
		}
		buyPrices[playerID] = price
		buyClubs[playerID] = clubID
	}

	// Buys staged for a specific pitch slot (Fill Slot, Select Replacement,
	// or Auto Pick's slot-filling pass) get first refusal on that slot once
	// it's vacant or found already empty, below — that staging is what the
	// Transfers pitch previewed, so Confirm should honor it rather than
	// leaving it to chance. A slot name outside buys is ignored (a stale or
	// malformed request body, never something the real UI sends).
	slotCandidates := make(map[domain.FantasySlot]domain.LineupCandidate, len(buySlots))
	if len(buySlots) > 0 {
		playerIDs := make([]string, 0, len(buySlots))
		for playerID := range buySlots {
			if buysSet[playerID] {
				playerIDs = append(playerIDs, playerID)
			}
		}
		if len(playerIDs) > 0 {
			rows, err := tx.Query(ctx, `
				SELECT id::text, name, COALESCE(position, '-'), COALESCE(gender, 'M'), COALESCE(team_id::text, '')
				FROM players WHERE id = ANY($1::uuid[])
			`, playerIDs)
			if err != nil {
				return nil, fmt.Errorf("failed to load staged signings' details: %w", err)
			}
			for rows.Next() {
				var c domain.LineupCandidate
				if err := rows.Scan(&c.PlayerID, &c.Name, &c.Position, &c.Gender, &c.TeamID); err != nil {
					rows.Close()
					return nil, err
				}
				c.Price = buyPrices[c.PlayerID]
				slotCandidates[buySlots[c.PlayerID]] = c
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return nil, err
			}
		}
	}

	var totalSellPrice, totalBuyPrice float64
	for _, p := range sellPrices {
		totalSellPrice += p
	}
	for _, p := range buyPrices {
		totalBuyPrice += p
	}
	if bank+totalSellPrice-totalBuyPrice < -domain.BudgetEpsilon {
		return nil, fmt.Errorf("you have %.2f SC in the bank and this batch costs %.2f SC net", bank, totalBuyPrice-totalSellPrice)
	}

	// Club cap is checked once against the squad the batch would leave
	// behind, not leg by leg — a sale earlier in the same batch can free a
	// club slot a later buy needs.
	if rules.MaxPerClub > 0 {
		finalClubCounts := map[string]int{}
		for playerID, clubID := range clubByPlayer {
			if clubID == "" || sellSet[playerID] {
				continue
			}
			finalClubCounts[clubID]++
		}
		for _, clubID := range buyClubs {
			if clubID == "" {
				continue
			}
			finalClubCounts[clubID]++
			if finalClubCounts[clubID] > rules.MaxPerClub {
				return nil, fmt.Errorf("this batch would leave you with more than %d players from one club", rules.MaxPerClub)
			}
		}
	}

	// Only once every check above has passed does the batch actually write.
	// Buys are signed first — before any sell runs its vacated-slot search —
	// so a buy staged for a specific slot already exists as a valid squad
	// member by the time that search can consider it.
	for _, playerID := range buys {
		tag, err := tx.Exec(ctx, `
			INSERT INTO fantasy_squad_players (team_id, player_id, purchase_price)
			VALUES ($1, $2, $3)
			ON CONFLICT DO NOTHING
		`, teamID, playerID, buyPrices[playerID])
		if err != nil {
			return nil, fmt.Errorf("failed to sign a player: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return nil, ErrAlreadyOwned
		}
	}

	var allAdjustments []domain.LineupSaleAdjustment
	placedSlotBuys := make(map[string]bool, len(slotCandidates))
	for _, playerID := range sells {
		tag, err := tx.Exec(ctx, `
			UPDATE fantasy_squad_players
			SET sold_at = NOW(), sold_price = $3
			WHERE team_id = $1 AND player_id = $2 AND sold_at IS NULL
		`, teamID, playerID, sellPrices[playerID])
		if err != nil {
			return nil, fmt.Errorf("failed to release a player: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return nil, ErrNotOwned
		}
		adjustments, _, err := r.sellOneTx(ctx, tx, teamID, seasonID, playerID, rules, slotCandidates, placedSlotBuys)
		if err != nil {
			return nil, err
		}
		allAdjustments = append(allAdjustments, adjustments...)
	}

	// A staged slot buy that no sale in this batch vacated for it (the slot
	// was already empty — an unfinished lineup, or an earlier sale with
	// nobody eligible at the time) gets the same chance here, against every
	// non-finalized lineup that's still missing that slot. Unlike
	// fillVacatedSlot, there is no bench-candidate fallback: a slot nothing
	// in this batch touched is not this batch's problem to fix with someone
	// else's signing.
	for slot, candidate := range slotCandidates {
		if placedSlotBuys[candidate.PlayerID] {
			continue
		}
		spec, ok := domain.SlotSpecFor(slot)
		if !ok || !spec.Accepts(candidate.Position, candidate.Gender) {
			continue
		}
		lineupRows, err := tx.Query(ctx, `
			SELECT fl.id::text
			FROM fantasy_lineups fl
			JOIN fantasy_gameweeks fgw ON fgw.id = fl.gameweek_id
			WHERE fl.team_id = $1
			  AND fgw.status <> 'FINALIZED'
			  AND NOT EXISTS (
			      SELECT 1 FROM fantasy_lineup_picks flp
			      WHERE flp.lineup_id = fl.id AND flp.slot = $2
			  )
		`, teamID, string(slot))
		if err != nil {
			return nil, fmt.Errorf("failed to check an already-empty slot: %w", err)
		}
		var lineupIDs []string
		for lineupRows.Next() {
			var id string
			if err := lineupRows.Scan(&id); err != nil {
				lineupRows.Close()
				return nil, err
			}
			lineupIDs = append(lineupIDs, id)
		}
		lineupRows.Close()
		if err := lineupRows.Err(); err != nil {
			return nil, err
		}
		for _, lineupID := range lineupIDs {
			otherPicks, err := r.loadLineupPicks(ctx, tx, lineupID)
			if err != nil {
				return nil, err
			}
			if _, err := r.placeCandidateInSlot(ctx, tx, lineupID, slot, candidate, otherPicks, rules); err != nil {
				return nil, err
			}
		}
	}

	if err := r.retotalAndCreditTx(ctx, tx, teamID, totalSellPrice-totalBuyPrice); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return allAdjustments, nil
}
