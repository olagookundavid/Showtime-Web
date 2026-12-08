package ports

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"showtime-backend/internal/domain"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// kickoffSQL is a match's kickoff as a timestamp. Same expression the fantasy
// code uses to lock lineups, so both features agree on when a match starts.
const kickoffSQL = `(m.date + COALESCE(m.time, '10:00:00'::time))::timestamptz`

// RoundRow is one round with its list-level counts.
type RoundRow struct {
	Round          domain.PredictionRound
	MatchCount     int
	FirstKickoff   *time.Time
	LastKickoff    *time.Time
	Players        int
	AcceptingPicks bool
	// ClosesAt is when picks stop: the admin's time, else the first kickoff.
	ClosesAt       *time.Time
	ClosesAtCustom bool
}

// PendingRow is a finished match in a live round whose results aren't confirmed.
type PendingRow struct {
	MatchID   string
	RoundID   string
	RoundName string
}

// GradeUpdate is a regraded pick to write back.
type GradeUpdate struct {
	ID      string
	State   domain.PickState
	Points  int
	Settled bool
}

// LeaderboardQuery asks for a leaderboard. RoundID "" means season-long.
type LeaderboardQuery struct {
	RoundID      string
	UserID       string // "" when signed out
	Limit        int
	EligibleOnly bool
}

// LeaderboardRow is one fan on a board.
type LeaderboardRow struct {
	Rank           int
	UserID         string
	Name           string
	Role           string
	SettledPoints  int
	CorrectPicks   int
	SettledPicks   int
	TiebreakerDiff *int
}

// PredictionSheetPlayer is a player on a match's team sheet, with their side.
type PredictionSheetPlayer struct {
	ID           string
	Name         string
	JerseyNumber int
	Position     string
	Image        string
	TeamSide     string // HOME | AWAY | ""
}

// TeamForm is a team's recent scoring, for suggesting lines.
type TeamForm struct {
	Games      int
	AvgFor     float64
	AvgAgainst float64
	// Games with a play log, and the average successful extra points in them.
	XPGames int
	AvgXP   float64
}

type PredictionRepository interface {
	// Rounds
	RoundSummaries(ctx context.Context, includeDraft bool, roundID string) ([]RoundRow, error)
	GetRound(ctx context.Context, id string) (*domain.PredictionRound, error)
	CreateRound(ctx context.Context, r *domain.PredictionRound) error
	UpdateRound(ctx context.Context, r *domain.PredictionRound) error
	SetRoundStatus(ctx context.Context, id, status string) error
	DeleteRound(ctx context.Context, id string) error
	RoundPickCount(ctx context.Context, id string) (int, error)

	// Markets
	ListMarkets(ctx context.Context, roundID string) ([]domain.PredictionMarket, error)
	ListMarketsByMatch(ctx context.Context, matchID string) ([]domain.PredictionMarket, error)
	GetMarket(ctx context.Context, id string) (*domain.PredictionMarket, error)
	CreateMarkets(ctx context.Context, markets []domain.PredictionMarket) (int, error)
	UpdateMarket(ctx context.Context, m domain.PredictionMarket) error
	SetMarketAnswer(ctx context.Context, id, answer string) error
	DeleteMarket(ctx context.Context, id string) error
	MarketPickCounts(ctx context.Context, roundID string) (map[string]int, error)
	MarketCrowd(ctx context.Context, roundID string) (map[string]map[string]int, error)

	// Matches and evidence
	MatchInfos(ctx context.Context, ids []string) (map[string]domain.PredictionMatchInfo, error)
	EventDayMatches(ctx context.Context, eventDayID string) ([]domain.PredictionMatchInfo, error)
	MatchesInOtherRounds(ctx context.Context, matchIDs []string, exceptRoundID string) (map[string]bool, error)
	MatchPlays(ctx context.Context, matchID string) ([]domain.PredictionPlay, error)
	MatchSheet(ctx context.Context, matchID string) (map[string]PredictionSheetPlayer, error)
	SheetPlayers(ctx context.Context, matchID string, playerIDs []string) (map[string]PredictionSheetPlayer, error)
	MatchStates(ctx context.Context, matchIDs []string) (map[string]domain.PredictionMatchState, error)
	// MatchesUpdatedAt is when each match's data (score, status, plays) last changed.
	MatchesUpdatedAt(ctx context.Context, matchIDs []string) (map[string]time.Time, error)
	SetConfirmed(ctx context.Context, matchID string, confirmed bool, userID string) error
	SetVoided(ctx context.Context, matchID string, voided bool, reason string) error
	PendingMatches(ctx context.Context) ([]PendingRow, error)

	// Picks
	ListUserPredictions(ctx context.Context, userID, roundID string) ([]domain.StoredPrediction, error)
	ListPredictionsByMatch(ctx context.Context, matchID string) ([]domain.StoredPrediction, error)
	SaveCard(ctx context.Context, userID, roundID string, tiebreaker *int,
		build func(existing []domain.StoredPrediction) (upserts []domain.StoredPrediction, deleteMarketIDs []string, err error)) error
	GetEntryTiebreaker(ctx context.Context, userID, roundID string) (*int, error)
	ApplyGrades(ctx context.Context, updates []GradeUpdate) error

	// Boards
	Leaderboard(ctx context.Context, q LeaderboardQuery) (rows []LeaderboardRow, me *LeaderboardRow, total int, err error)

	// Settings
	GetPoints(ctx context.Context) (domain.PredictionPoints, error)
	SavePoints(ctx context.Context, pp domain.PredictionPoints) error

	// Line suggestions
	RecentForm(ctx context.Context, teamID string, n int) (TeamForm, error)
	LeagueAvgTotal(ctx context.Context, competitionID string) (avg float64, games int, err error)
	TopTDCandidates(ctx context.Context, matchID string, perTeam int) ([]string, error)
}

type PostgresPredictionRepository struct {
	db *pgxpool.Pool
}

func NewPredictionRepository(db *pgxpool.Pool) PredictionRepository {
	return &PostgresPredictionRepository{db: db}
}

// ── Rounds ───────────────────────────────────────────────────────────────────

func (r *PostgresPredictionRepository) RoundSummaries(ctx context.Context, includeDraft bool, roundID string) ([]RoundRow, error) {
	q := `
		SELECT r.id, r.name, r.event_day_id::text, r.status, r.bonus_picks, r.bankers, r.tiebreaker_match_id::text,
		       COUNT(DISTINCT mk.match_id)::int,
		       MIN(` + kickoffSQL + `), MAX(` + kickoffSQL + `),
		       (SELECT COUNT(DISTINCT p.user_id) FROM predictions p WHERE p.round_id = r.id)::int,
		       COALESCE(BOOL_OR(m.status = 'SCHEDULED' AND ` + kickoffSQL + ` > NOW()), FALSE)
		       AND COALESCE(r.closes_at, MIN(` + kickoffSQL + `), 'infinity'::timestamptz) > NOW(),
		       COALESCE(r.closes_at, MIN(` + kickoffSQL + `)), (r.closes_at IS NOT NULL)
		FROM prediction_rounds r
		LEFT JOIN prediction_markets mk ON mk.round_id = r.id
		LEFT JOIN matches m ON m.id = mk.match_id
		WHERE ($1 OR r.status <> 'DRAFT') AND ($2::text = '' OR r.id::text = $2)
		GROUP BY r.id
		ORDER BY COALESCE(MIN(` + kickoffSQL + `), r.created_at) DESC, r.created_at DESC`
	rows, err := r.db.Query(ctx, q, includeDraft, roundID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RoundRow
	for rows.Next() {
		var rr RoundRow
		if err := rows.Scan(&rr.Round.ID, &rr.Round.Name, &rr.Round.EventDayID, &rr.Round.Status,
			&rr.Round.BonusPicks, &rr.Round.Bankers, &rr.Round.TiebreakerMatchID,
			&rr.MatchCount, &rr.FirstKickoff, &rr.LastKickoff, &rr.Players, &rr.AcceptingPicks,
			&rr.ClosesAt, &rr.ClosesAtCustom); err != nil {
			return nil, err
		}
		out = append(out, rr)
	}
	return out, rows.Err()
}

func (r *PostgresPredictionRepository) GetRound(ctx context.Context, id string) (*domain.PredictionRound, error) {
	var pr domain.PredictionRound
	err := r.db.QueryRow(ctx, `
		SELECT id, name, event_day_id::text, status, bonus_picks, bankers, tiebreaker_match_id::text, closes_at
		FROM prediction_rounds WHERE id::text = $1`, id).
		Scan(&pr.ID, &pr.Name, &pr.EventDayID, &pr.Status, &pr.BonusPicks, &pr.Bankers, &pr.TiebreakerMatchID, &pr.ClosesAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &pr, nil
}

func (r *PostgresPredictionRepository) CreateRound(ctx context.Context, pr *domain.PredictionRound) error {
	return r.db.QueryRow(ctx, `
		INSERT INTO prediction_rounds (name, event_day_id, status, bonus_picks, bankers, tiebreaker_match_id, closes_at)
		VALUES ($1, $2::text::uuid, $3, $4, $5, $6::text::uuid, $7)
		RETURNING id::text`,
		pr.Name, pr.EventDayID, pr.Status, pr.BonusPicks, pr.Bankers, pr.TiebreakerMatchID, pr.ClosesAt).Scan(&pr.ID)
}

func (r *PostgresPredictionRepository) UpdateRound(ctx context.Context, pr *domain.PredictionRound) error {
	_, err := r.db.Exec(ctx, `
		UPDATE prediction_rounds
		SET name = $2, event_day_id = $3::text::uuid, bonus_picks = $4, bankers = $5,
		    tiebreaker_match_id = $6::text::uuid, closes_at = $7, updated_at = NOW()
		WHERE id::text = $1`,
		pr.ID, pr.Name, pr.EventDayID, pr.BonusPicks, pr.Bankers, pr.TiebreakerMatchID, pr.ClosesAt)
	return err
}

func (r *PostgresPredictionRepository) SetRoundStatus(ctx context.Context, id, status string) error {
	_, err := r.db.Exec(ctx, `UPDATE prediction_rounds SET status = $2, updated_at = NOW() WHERE id::text = $1`, id, status)
	return err
}

func (r *PostgresPredictionRepository) DeleteRound(ctx context.Context, id string) error {
	_, err := r.db.Exec(ctx, `DELETE FROM prediction_rounds WHERE id::text = $1`, id)
	return err
}

func (r *PostgresPredictionRepository) RoundPickCount(ctx context.Context, id string) (int, error) {
	var n int
	err := r.db.QueryRow(ctx, `SELECT COUNT(*)::int FROM predictions WHERE round_id::text = $1`, id).Scan(&n)
	return n, err
}

// ── Markets ──────────────────────────────────────────────────────────────────

const marketCols = `id::text, round_id::text, match_id::text, kind, line::float8, team_side, featured_player_ids::text[], question, options, answer, custom_points`

func scanMarket(row pgx.Row) (*domain.PredictionMarket, error) {
	var m domain.PredictionMarket
	var kind string
	if err := row.Scan(&m.ID, &m.RoundID, &m.MatchID, &kind, &m.Line, &m.TeamSide, &m.FeaturedPlayerIDs, &m.Question, &m.Options, &m.Answer, &m.Points); err != nil {
		return nil, err
	}
	m.Kind = domain.PredictionKind(kind)
	return &m, nil
}

func (r *PostgresPredictionRepository) queryMarkets(ctx context.Context, where string, arg string) ([]domain.PredictionMarket, error) {
	rows, err := r.db.Query(ctx, `SELECT `+marketCols+` FROM prediction_markets WHERE `+where+` ORDER BY position, created_at, id`, arg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.PredictionMarket
	for rows.Next() {
		m, err := scanMarket(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *m)
	}
	return out, rows.Err()
}

func (r *PostgresPredictionRepository) ListMarkets(ctx context.Context, roundID string) ([]domain.PredictionMarket, error) {
	return r.queryMarkets(ctx, `round_id::text = $1`, roundID)
}

func (r *PostgresPredictionRepository) ListMarketsByMatch(ctx context.Context, matchID string) ([]domain.PredictionMarket, error) {
	return r.queryMarkets(ctx, `match_id::text = $1`, matchID)
}

func (r *PostgresPredictionRepository) GetMarket(ctx context.Context, id string) (*domain.PredictionMarket, error) {
	m, err := scanMarket(r.db.QueryRow(ctx, `SELECT `+marketCols+` FROM prediction_markets WHERE id::text = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return m, err
}

// CreateMarkets inserts markets, skipping any that already exist for the same
// round, match, kind and team side. Returns how many were created.
func (r *PostgresPredictionRepository) CreateMarkets(ctx context.Context, markets []domain.PredictionMarket) (int, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	created := 0
	for i, m := range markets {
		feat := m.FeaturedPlayerIDs
		if feat == nil {
			feat = []string{}
		}
		opts := m.Options
		if opts == nil {
			opts = []string{}
		}
		pts := m.Points
		if pts == 0 {
			pts = 3
		}
		tag, err := tx.Exec(ctx, `
			INSERT INTO prediction_markets (round_id, match_id, kind, line, team_side, featured_player_ids, position,
			                                question, options, answer, custom_points)
			VALUES ($1::text::uuid, $2::text::uuid, $3, $4, $5, $6::text[]::uuid[], $7, $8, $9::text[], $10, $11)
			ON CONFLICT (round_id, match_id, kind, team_side, question) DO NOTHING`,
			m.RoundID, m.MatchID, string(m.Kind), m.Line, m.TeamSide, feat, i,
			m.Question, opts, m.Answer, pts)
		if err != nil {
			return 0, err
		}
		created += int(tag.RowsAffected())
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return created, nil
}

func (r *PostgresPredictionRepository) UpdateMarket(ctx context.Context, m domain.PredictionMarket) error {
	featured := m.FeaturedPlayerIDs
	if featured == nil {
		featured = []string{}
	}
	opts := m.Options
	if opts == nil {
		opts = []string{}
	}
	pts := m.Points
	if pts == 0 {
		pts = 3
	}
	_, err := r.db.Exec(ctx, `
		UPDATE prediction_markets
		SET line = $2, featured_player_ids = $3::text[]::uuid[], question = $4, options = $5::text[],
		    answer = $6, custom_points = $7, updated_at = NOW()
		WHERE id::text = $1`, m.ID, m.Line, featured, m.Question, opts, m.Answer, pts)
	return err
}

// SetMarketAnswer records which option of a custom scenario came true ("" clears it).
func (r *PostgresPredictionRepository) SetMarketAnswer(ctx context.Context, id, answer string) error {
	_, err := r.db.Exec(ctx, `UPDATE prediction_markets SET answer = $2, updated_at = NOW() WHERE id::text = $1`, id, answer)
	return err
}

func (r *PostgresPredictionRepository) DeleteMarket(ctx context.Context, id string) error {
	_, err := r.db.Exec(ctx, `DELETE FROM prediction_markets WHERE id::text = $1`, id)
	return err
}

func (r *PostgresPredictionRepository) MarketPickCounts(ctx context.Context, roundID string) (map[string]int, error) {
	rows, err := r.db.Query(ctx, `SELECT market_id::text, COUNT(*)::int FROM predictions WHERE round_id::text = $1 GROUP BY market_id`, roundID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var id string
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

// MarketCrowd counts how many fans picked each option, per market. Option keys
// are HOME/AWAY/DRAW, OVER/UNDER, NONE, a player id, or OTHER. For MATCH_RESULT
// the margin band is ignored: the crowd bar is about who wins.
func (r *PostgresPredictionRepository) MarketCrowd(ctx context.Context, roundID string) (map[string]map[string]int, error) {
	rows, err := r.db.Query(ctx, `
		SELECT market_id::text, pick::text, COUNT(*)::int
		FROM predictions WHERE round_id::text = $1 GROUP BY market_id, pick`, roundID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]map[string]int{}
	for rows.Next() {
		var marketID, raw string
		var n int
		if err := rows.Scan(&marketID, &raw, &n); err != nil {
			return nil, err
		}
		var p domain.Pick
		if err := json.Unmarshal([]byte(raw), &p); err != nil {
			continue
		}
		key := p.Side
		if key == "" {
			key = p.Choice
		}
		if key == "" {
			key = p.PlayerID
		}
		if key == "" {
			key = p.Option
		}
		if key == "" {
			continue
		}
		if out[marketID] == nil {
			out[marketID] = map[string]int{}
		}
		out[marketID][key] += n
	}
	return out, rows.Err()
}

// ── Matches and evidence ─────────────────────────────────────────────────────

const matchInfoSelect = `
	SELECT m.id::text, m.competition_id::text, COALESCE(m.home_team_id::text, ''), COALESCE(m.away_team_id::text, ''),
	       ` + kickoffSQL + `, COALESCE(m.venue, ''), m.status, m.home_score, m.away_score,
	       COALESCE(ht.name, ''), COALESCE(ht.short_name, ''), COALESCE(ht.logo, ''),
	       COALESCE(at.name, ''), COALESCE(at.short_name, ''), COALESCE(at.logo, '')
	FROM matches m
	LEFT JOIN teams ht ON ht.id = m.home_team_id
	LEFT JOIN teams at ON at.id = m.away_team_id`

func scanMatchInfo(row pgx.Row) (domain.PredictionMatchInfo, error) {
	var mi domain.PredictionMatchInfo
	err := row.Scan(&mi.MatchID, &mi.CompetitionID, &mi.HomeTeamID, &mi.AwayTeamID,
		&mi.Kickoff, &mi.Venue, &mi.Status, &mi.HomeScore, &mi.AwayScore,
		&mi.Home.Name, &mi.Home.ShortName, &mi.Home.Logo,
		&mi.Away.Name, &mi.Away.ShortName, &mi.Away.Logo)
	mi.Home.ID, mi.Away.ID = mi.HomeTeamID, mi.AwayTeamID
	return mi, err
}

func (r *PostgresPredictionRepository) queryMatchInfos(ctx context.Context, where string, args ...any) ([]domain.PredictionMatchInfo, error) {
	rows, err := r.db.Query(ctx, matchInfoSelect+` WHERE `+where+` ORDER BY `+kickoffSQL+`, m.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.PredictionMatchInfo
	for rows.Next() {
		mi, err := scanMatchInfo(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, mi)
	}
	return out, rows.Err()
}

func (r *PostgresPredictionRepository) MatchInfos(ctx context.Context, ids []string) (map[string]domain.PredictionMatchInfo, error) {
	out := map[string]domain.PredictionMatchInfo{}
	if len(ids) == 0 {
		return out, nil
	}
	list, err := r.queryMatchInfos(ctx, `m.id = ANY($1::text[]::uuid[])`, ids)
	if err != nil {
		return nil, err
	}
	for _, mi := range list {
		out[mi.MatchID] = mi
	}
	return out, nil
}

func (r *PostgresPredictionRepository) EventDayMatches(ctx context.Context, eventDayID string) ([]domain.PredictionMatchInfo, error) {
	return r.queryMatchInfos(ctx, `(m.event_day_id::text = $1 OR m.date = (SELECT date FROM event_days WHERE id::text = $1))
		AND m.status <> 'POSTPONED'`, eventDayID)
}

func (r *PostgresPredictionRepository) MatchesInOtherRounds(ctx context.Context, matchIDs []string, exceptRoundID string) (map[string]bool, error) {
	out := map[string]bool{}
	if len(matchIDs) == 0 {
		return out, nil
	}
	rows, err := r.db.Query(ctx, `
		SELECT DISTINCT match_id::text FROM prediction_markets
		WHERE match_id = ANY($1::text[]::uuid[]) AND round_id::text <> $2`, matchIDs, exceptRoundID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

func (r *PostgresPredictionRepository) MatchPlays(ctx context.Context, matchID string) ([]domain.PredictionPlay, error) {
	rows, err := r.db.Query(ctx, `
		SELECT seq, COALESCE(play_type, ''), COALESCE(result, ''), COALESCE(offense_team_id::text, ''),
		       COALESCE(off_qb_id::text, ''), COALESCE(target_id::text, ''), COALESCE(defender_id::text, ''),
		       returned_for_td, home_score_after, away_score_after
		FROM game_plays WHERE match_id::text = $1 ORDER BY seq`, matchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.PredictionPlay
	for rows.Next() {
		var p domain.PredictionPlay
		if err := rows.Scan(&p.Seq, &p.PlayType, &p.Result, &p.OffenseTeamID, &p.OffQBID, &p.TargetID,
			&p.DefenderID, &p.ReturnedForTD, &p.HomeAfter, &p.AwayAfter); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

const sheetSelect = `
	SELECT p.id::text, p.name, COALESCE(p.jersey_number, 0), COALESCE(p.position, ''), COALESCE(p.image, ''),
	       CASE WHEN mts.team_id = m.home_team_id THEN 'HOME' WHEN mts.team_id = m.away_team_id THEN 'AWAY' ELSE '' END
	FROM match_team_sheets mts
	JOIN players p ON p.id = mts.player_id
	JOIN matches m ON m.id = mts.match_id`

func (r *PostgresPredictionRepository) scanSheet(rows pgx.Rows) (map[string]PredictionSheetPlayer, error) {
	defer rows.Close()
	out := map[string]PredictionSheetPlayer{}
	for rows.Next() {
		var sp PredictionSheetPlayer
		if err := rows.Scan(&sp.ID, &sp.Name, &sp.JerseyNumber, &sp.Position, &sp.Image, &sp.TeamSide); err != nil {
			return nil, err
		}
		out[sp.ID] = sp
	}
	return out, rows.Err()
}

func (r *PostgresPredictionRepository) MatchSheet(ctx context.Context, matchID string) (map[string]PredictionSheetPlayer, error) {
	rows, err := r.db.Query(ctx, sheetSelect+` WHERE mts.match_id::text = $1`, matchID)
	if err != nil {
		return nil, err
	}
	return r.scanSheet(rows)
}

// SheetPlayers returns the given players. A player who isn't on the match's
// sheet still comes back (with TeamSide ""), so a featured player the admin
// picked before the sheet existed can still be shown by name.
func (r *PostgresPredictionRepository) SheetPlayers(ctx context.Context, matchID string, playerIDs []string) (map[string]PredictionSheetPlayer, error) {
	if len(playerIDs) == 0 {
		return map[string]PredictionSheetPlayer{}, nil
	}
	rows, err := r.db.Query(ctx, `
		SELECT p.id::text, p.name, COALESCE(p.jersey_number, 0), COALESCE(p.position, ''), COALESCE(p.image, ''),
		       COALESCE((SELECT CASE WHEN mts.team_id = m.home_team_id THEN 'HOME' WHEN mts.team_id = m.away_team_id THEN 'AWAY' ELSE '' END
		                 FROM match_team_sheets mts JOIN matches m ON m.id = mts.match_id
		                 WHERE mts.match_id::text = $1 AND mts.player_id = p.id), '')
		FROM players p WHERE p.id = ANY($2::text[]::uuid[])`, matchID, playerIDs)
	if err != nil {
		return nil, err
	}
	return r.scanSheet(rows)
}

func (r *PostgresPredictionRepository) MatchStates(ctx context.Context, matchIDs []string) (map[string]domain.PredictionMatchState, error) {
	out := map[string]domain.PredictionMatchState{}
	if len(matchIDs) == 0 {
		return out, nil
	}
	rows, err := r.db.Query(ctx, `
		SELECT match_id::text, confirmed, voided, void_reason, confirmed_at, updated_at
		FROM prediction_match_results WHERE match_id = ANY($1::text[]::uuid[])`, matchIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var st domain.PredictionMatchState
		if err := rows.Scan(&id, &st.Confirmed, &st.Voided, &st.VoidReason, &st.ConfirmedAt, &st.UpdatedAt); err != nil {
			return nil, err
		}
		out[id] = st
	}
	return out, rows.Err()
}

func (r *PostgresPredictionRepository) MatchesUpdatedAt(ctx context.Context, matchIDs []string) (map[string]time.Time, error) {
	out := map[string]time.Time{}
	if len(matchIDs) == 0 {
		return out, nil
	}
	rows, err := r.db.Query(ctx, `
		SELECT m.id::text, GREATEST(m.updated_at, COALESCE(MAX(gp.updated_at), m.updated_at))
		FROM matches m LEFT JOIN game_plays gp ON gp.match_id = m.id
		WHERE m.id = ANY($1::text[]::uuid[]) GROUP BY m.id`, matchIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var t time.Time
		if err := rows.Scan(&id, &t); err != nil {
			return nil, err
		}
		out[id] = t
	}
	return out, rows.Err()
}

func (r *PostgresPredictionRepository) SetConfirmed(ctx context.Context, matchID string, confirmed bool, userID string) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO prediction_match_results (match_id, confirmed, confirmed_at, confirmed_by)
		VALUES ($1::text::uuid, $2, CASE WHEN $2 THEN NOW() END, CASE WHEN $2 THEN NULLIF($3, '')::uuid END)
		ON CONFLICT (match_id) DO UPDATE
		SET confirmed = EXCLUDED.confirmed, confirmed_at = EXCLUDED.confirmed_at,
		    confirmed_by = EXCLUDED.confirmed_by, updated_at = NOW()`, matchID, confirmed, userID)
	return err
}

func (r *PostgresPredictionRepository) SetVoided(ctx context.Context, matchID string, voided bool, reason string) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO prediction_match_results (match_id, voided, void_reason)
		VALUES ($1::text::uuid, $2, CASE WHEN $2 THEN $3 ELSE '' END)
		ON CONFLICT (match_id) DO UPDATE
		SET voided = EXCLUDED.voided, void_reason = EXCLUDED.void_reason, updated_at = NOW()`, matchID, voided, reason)
	return err
}

func (r *PostgresPredictionRepository) PendingMatches(ctx context.Context) ([]PendingRow, error) {
	rows, err := r.db.Query(ctx, `
		SELECT DISTINCT ON (m.id) m.id::text, r.id::text, r.name
		FROM matches m
		JOIN prediction_markets mk ON mk.match_id = m.id
		JOIN prediction_rounds r ON r.id = mk.round_id AND r.status IN ('OPEN', 'CLOSED')
		LEFT JOIN prediction_match_results pmr ON pmr.match_id = m.id
		WHERE m.status = 'FINISHED' AND COALESCE(pmr.confirmed, FALSE) = FALSE AND COALESCE(pmr.voided, FALSE) = FALSE
		ORDER BY m.id, r.created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PendingRow
	for rows.Next() {
		var p PendingRow
		if err := rows.Scan(&p.MatchID, &p.RoundID, &p.RoundName); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ── Picks ────────────────────────────────────────────────────────────────────

const predCols = `id::text, user_id::text, market_id::text, round_id::text, pick::text, banker, state, points, settled`

func scanPredictions(rows pgx.Rows) ([]domain.StoredPrediction, error) {
	defer rows.Close()
	var out []domain.StoredPrediction
	for rows.Next() {
		var sp domain.StoredPrediction
		var raw, state string
		if err := rows.Scan(&sp.ID, &sp.UserID, &sp.MarketID, &sp.RoundID, &raw, &sp.Banker, &state, &sp.Points, &sp.Settled); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(raw), &sp.Pick); err != nil {
			return nil, fmt.Errorf("prediction %s has an unreadable pick: %w", sp.ID, err)
		}
		sp.State = domain.PickState(state)
		out = append(out, sp)
	}
	return out, rows.Err()
}

func (r *PostgresPredictionRepository) ListUserPredictions(ctx context.Context, userID, roundID string) ([]domain.StoredPrediction, error) {
	rows, err := r.db.Query(ctx, `SELECT `+predCols+` FROM predictions WHERE user_id::text = $1 AND round_id::text = $2`, userID, roundID)
	if err != nil {
		return nil, err
	}
	return scanPredictions(rows)
}

func (r *PostgresPredictionRepository) ListPredictionsByMatch(ctx context.Context, matchID string) ([]domain.StoredPrediction, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+predCols+` FROM predictions
		WHERE market_id IN (SELECT id FROM prediction_markets WHERE match_id::text = $1)`, matchID)
	if err != nil {
		return nil, err
	}
	return scanPredictions(rows)
}

// SaveCard replaces a fan's picks atomically. It takes a per-fan-per-round
// advisory lock first, reads the fan's current picks inside the transaction and
// hands them to build, which validates the card and returns what to write — so
// two simultaneous saves can't both slip past the pick limits.
func (r *PostgresPredictionRepository) SaveCard(ctx context.Context, userID, roundID string, tiebreaker *int,
	build func(existing []domain.StoredPrediction) ([]domain.StoredPrediction, []string, error)) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, "predcard:"+userID+":"+roundID); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `SELECT `+predCols+` FROM predictions WHERE user_id::text = $1 AND round_id::text = $2`, userID, roundID)
	if err != nil {
		return err
	}
	existing, err := scanPredictions(rows)
	if err != nil {
		return err
	}

	upserts, deletes, err := build(existing)
	if err != nil {
		return err
	}

	if len(deletes) > 0 {
		if _, err := tx.Exec(ctx, `
			DELETE FROM predictions WHERE user_id::text = $1 AND round_id::text = $2
			AND market_id = ANY($3::text[]::uuid[])`, userID, roundID, deletes); err != nil {
			return err
		}
	}
	for _, u := range upserts {
		raw, err := json.Marshal(u.Pick)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO predictions (user_id, market_id, round_id, pick, banker)
			VALUES ($1::text::uuid, $2::text::uuid, $3::text::uuid, $4::jsonb, $5)
			ON CONFLICT (user_id, market_id) DO UPDATE
			SET pick = EXCLUDED.pick, banker = EXCLUDED.banker, state = 'PENDING', points = 0,
			    settled = FALSE, graded_at = NULL, updated_at = NOW()`,
			userID, u.MarketID, roundID, string(raw), u.Banker); err != nil {
			return err
		}
	}
	// The tie-breaker guess belongs to the entry; every save writes it, so a
	// card saved without one clears an earlier guess (until the match locks —
	// the service refuses to touch it after that).
	if _, err := tx.Exec(ctx, `
		INSERT INTO prediction_round_entries (round_id, user_id, tiebreaker_total)
		VALUES ($1::text::uuid, $2::text::uuid, $3)
		ON CONFLICT (round_id, user_id) DO UPDATE SET tiebreaker_total = EXCLUDED.tiebreaker_total, updated_at = NOW()`,
		roundID, userID, tiebreaker); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *PostgresPredictionRepository) GetEntryTiebreaker(ctx context.Context, userID, roundID string) (*int, error) {
	var tb *int
	err := r.db.QueryRow(ctx, `SELECT tiebreaker_total FROM prediction_round_entries WHERE user_id::text = $1 AND round_id::text = $2`,
		userID, roundID).Scan(&tb)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return tb, err
}

func (r *PostgresPredictionRepository) ApplyGrades(ctx context.Context, updates []GradeUpdate) error {
	if len(updates) == 0 {
		return nil
	}
	batch := &pgx.Batch{}
	for _, u := range updates {
		batch.Queue(`
			UPDATE predictions SET state = $2, points = $3, settled = $4, graded_at = NOW(), updated_at = NOW()
			WHERE id::text = $1 AND (state <> $2 OR points <> $3 OR settled <> $4 OR graded_at IS NULL)`,
			u.ID, string(u.State), u.Points, u.Settled)
	}
	br := r.db.SendBatch(ctx, batch)
	defer br.Close()
	for range updates {
		if _, err := br.Exec(); err != nil {
			return err
		}
	}
	return nil
}

// ── Leaderboards ─────────────────────────────────────────────────────────────

func eligibleRoleList() []string {
	return []string{"user", "player", "player_pending", "team_head", "seller"}
}

// boardSQL ranks fans. $1 round id (” = season), $2 eligible-only, $3 eligible
// roles, $4 a single user id (” = everyone), $5 row limit. Only SETTLED points
// count: a pick that is merely clinched earns nothing here until an admin
// confirms the match's results.
const boardSQL = `
	WITH agg AS (
		SELECT p.user_id,
		       COALESCE(SUM(p.points) FILTER (WHERE p.settled), 0)::int AS pts,
		       COUNT(*) FILTER (WHERE p.settled AND p.state <> 'VOID')::int AS settled_picks,
		       COUNT(*) FILTER (WHERE p.settled AND p.points > 0)::int AS correct
		FROM predictions p
		WHERE $1::text = '' OR p.round_id::text = $1
		GROUP BY p.user_id
	), board AS (
		SELECT a.user_id, a.pts, a.settled_picks, a.correct, u.role, u.full_name,
		       COALESCE(u.first_name, '') AS first_name, COALESCE(u.last_name, '') AS last_name,
		       CASE WHEN pmr.match_id IS NOT NULL AND e.tiebreaker_total IS NOT NULL AND tm.home_score IS NOT NULL
		            THEN ABS(e.tiebreaker_total - (tm.home_score + COALESCE(tm.away_score, 0))) END AS diff
		FROM agg a
		JOIN users u ON u.id = a.user_id
		LEFT JOIN prediction_rounds r ON r.id::text = $1
		LEFT JOIN prediction_round_entries e ON e.round_id = r.id AND e.user_id = a.user_id
		LEFT JOIN matches tm ON tm.id = r.tiebreaker_match_id
		LEFT JOIN prediction_match_results pmr ON pmr.match_id = tm.id AND pmr.confirmed
		WHERE NOT $2 OR u.role = ANY($3::text[])
	), ranked AS (
		SELECT board.*, RANK() OVER (ORDER BY pts DESC, diff ASC NULLS LAST) AS rnk, COUNT(*) OVER ()::int AS total
		FROM board
	)
	SELECT rnk::int, user_id::text, role, full_name, first_name, last_name, pts, correct, settled_picks, diff::int, total
	FROM ranked
	WHERE $4::text = '' OR user_id::text = $4
	ORDER BY rnk, correct DESC, user_id
	LIMIT $5`

func (r *PostgresPredictionRepository) Leaderboard(ctx context.Context, q LeaderboardQuery) ([]LeaderboardRow, *LeaderboardRow, int, error) {
	run := func(userID string, limit int) ([]LeaderboardRow, int, error) {
		rows, err := r.db.Query(ctx, boardSQL, q.RoundID, q.EligibleOnly, eligibleRoleList(), userID, limit)
		if err != nil {
			return nil, 0, err
		}
		defer rows.Close()
		var out []LeaderboardRow
		total := 0
		for rows.Next() {
			var lr LeaderboardRow
			var fullName, first, last string
			if err := rows.Scan(&lr.Rank, &lr.UserID, &lr.Role, &fullName, &first, &last,
				&lr.SettledPoints, &lr.CorrectPicks, &lr.SettledPicks, &lr.TiebreakerDiff, &total); err != nil {
				return nil, 0, err
			}
			lr.Name = displayName(first, last, fullName)
			out = append(out, lr)
		}
		return out, total, rows.Err()
	}

	if q.Limit <= 0 || q.Limit > 200 {
		q.Limit = 50
	}
	top, total, err := run("", q.Limit)
	if err != nil {
		return nil, nil, 0, err
	}
	var me *LeaderboardRow
	if q.UserID != "" {
		mine, _, err := run(q.UserID, 1)
		if err != nil {
			return nil, nil, 0, err
		}
		if len(mine) == 1 {
			me = &mine[0]
		}
	}
	return top, me, total, nil
}

// displayName shortens a name for a public board: "Jane Doe" -> "Jane D.".
func displayName(first, last, full string) string {
	first, last, full = strings.TrimSpace(first), strings.TrimSpace(last), strings.TrimSpace(full)
	if first == "" && full != "" {
		parts := strings.Fields(full)
		first = parts[0]
		if last == "" && len(parts) > 1 {
			last = parts[len(parts)-1]
		}
	}
	if first == "" {
		return "Fan"
	}
	if last == "" {
		return first
	}
	return first + " " + strings.ToUpper(string([]rune(last)[:1])) + "."
}

// ── Settings ─────────────────────────────────────────────────────────────────

func (r *PostgresPredictionRepository) GetPoints(ctx context.Context) (domain.PredictionPoints, error) {
	pp := domain.DefaultPredictionPoints()
	var raw []byte
	err := r.db.QueryRow(ctx, `SELECT points FROM prediction_settings WHERE id = 1`).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return pp, nil
	}
	if err != nil {
		return pp, err
	}
	// Unmarshal over the defaults: stored fields win, anything missing keeps its default.
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &pp); err != nil {
			return domain.DefaultPredictionPoints(), nil
		}
	}
	return pp, nil
}

func (r *PostgresPredictionRepository) SavePoints(ctx context.Context, pp domain.PredictionPoints) error {
	raw, err := json.Marshal(pp)
	if err != nil {
		return err
	}
	_, err = r.db.Exec(ctx, `
		INSERT INTO prediction_settings (id, points) VALUES (1, $1::jsonb)
		ON CONFLICT (id) DO UPDATE SET points = EXCLUDED.points, updated_at = NOW()`, string(raw))
	return err
}

// ── Line suggestions ─────────────────────────────────────────────────────────

// RecentForm is a team's average points for/against over its last n finished
// matches, and its average successful extra points over those with a play log.
func (r *PostgresPredictionRepository) RecentForm(ctx context.Context, teamID string, n int) (TeamForm, error) {
	var f TeamForm
	err := r.db.QueryRow(ctx, `
		WITH last AS (
			SELECT m.id, m.home_team_id, m.home_score, m.away_score
			FROM matches m
			WHERE m.status = 'FINISHED' AND m.home_score IS NOT NULL AND m.away_score IS NOT NULL
			  AND (m.home_team_id::text = $1 OR m.away_team_id::text = $1)
			ORDER BY m.date DESC, m.time DESC LIMIT $2
		)
		SELECT COUNT(*)::int,
		       COALESCE(AVG(CASE WHEN home_team_id::text = $1 THEN home_score ELSE away_score END), 0)::float8,
		       COALESCE(AVG(CASE WHEN home_team_id::text = $1 THEN away_score ELSE home_score END), 0)::float8
		FROM last`, teamID, n).Scan(&f.Games, &f.AvgFor, &f.AvgAgainst)
	if err != nil {
		return f, err
	}
	err = r.db.QueryRow(ctx, `
		WITH last AS (
			SELECT m.id FROM matches m
			WHERE m.status = 'FINISHED' AND (m.home_team_id::text = $1 OR m.away_team_id::text = $1)
			ORDER BY m.date DESC, m.time DESC LIMIT $2
		), per AS (
			SELECT l.id, COUNT(*) FILTER (WHERE gp.result = 'XP' AND NOT gp.returned_for_td AND gp.offense_team_id::text = $1) AS xp
			FROM last l JOIN game_plays gp ON gp.match_id = l.id
			GROUP BY l.id
		)
		SELECT COUNT(*)::int, COALESCE(AVG(xp), 0)::float8 FROM per`, teamID, n).Scan(&f.XPGames, &f.AvgXP)
	return f, err
}

func (r *PostgresPredictionRepository) LeagueAvgTotal(ctx context.Context, competitionID string) (float64, int, error) {
	var avg float64
	var games int
	err := r.db.QueryRow(ctx, `
		SELECT COALESCE(AVG(home_score + away_score), 0)::float8, COUNT(*)::int
		FROM (SELECT home_score, away_score FROM matches
		      WHERE status = 'FINISHED' AND home_score IS NOT NULL AND away_score IS NOT NULL
		        AND competition_id::text = $1
		      ORDER BY date DESC LIMIT 30) t`, competitionID).Scan(&avg, &games)
	return avg, games, err
}

// TopTDCandidates picks the most prolific touchdown scorers on each side of the
// match's team sheet, for the first-TD market's named options.
func (r *PostgresPredictionRepository) TopTDCandidates(ctx context.Context, matchID string, perTeam int) ([]string, error) {
	rows, err := r.db.Query(ctx, `
		SELECT pid FROM (
			SELECT mts.player_id::text AS pid, mts.team_id,
			       ROW_NUMBER() OVER (PARTITION BY mts.team_id
			           ORDER BY COALESCE(SUM(COALESCE(ps.rushing_tds, 0) + COALESCE(ps.receiving_tds, 0)), 0) DESC, mts.player_id) AS rn
			FROM match_team_sheets mts
			LEFT JOIN player_stats ps ON ps.player_id = mts.player_id
			WHERE mts.match_id::text = $1
			GROUP BY mts.player_id, mts.team_id
		) t WHERE rn <= $2 ORDER BY team_id, rn`, matchID, perTeam)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
