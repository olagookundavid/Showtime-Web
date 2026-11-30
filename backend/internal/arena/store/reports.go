package store

import (
	"context"
	"encoding/json"
	"strings"

	"showtime-backend/internal/arena/domain"

	"github.com/jackc/pgx/v5"
)

const reportSelect = `
	SELECT r.id::text, r.match_id::text, r.club_id::text,
	       c.slug, c.name, c.short, c.color, c.crest_url,
	       COALESCE(u.full_name, ''), r.home_score, r.away_score, r.penalty_winner, r.stats, r.note,
	       r.status, r.review_note, r.reviewed_at, r.created_at, r.updated_at
	FROM arena_result_reports r
	JOIN arena_clubs c ON c.id = r.club_id
	LEFT JOIN users u ON u.id = r.reported_by_user_id`

func scanReport(row pgx.Row) (*domain.ResultReport, error) {
	var r domain.ResultReport
	var club domain.ClubRef
	var raw []byte
	if err := row.Scan(&r.ID, &r.MatchID, &r.ClubID, &club.Slug, &club.Name, &club.Short, &club.Color, &club.CrestURL,
		&r.ReportedBy, &r.HomeScore, &r.AwayScore, &r.PenaltyWinner, &raw, &r.Note,
		&r.Status, &r.ReviewNote, &r.ReviewedAt, &r.CreatedAt, &r.UpdatedAt); err != nil {
		return nil, notFound(err)
	}
	club.ID = r.ClubID
	r.Club = &club
	r.Stats = []domain.PlayerStat{}
	if err := json.Unmarshal(raw, &r.Stats); err != nil {
		return nil, err
	}
	for i := range r.Stats {
		r.Stats[i].MatchID = r.MatchID
	}
	return &r, nil
}

// NewReport is what a reporter sends.
type NewReport struct {
	MatchID       string
	ClubID        string
	UserID        string
	HomeScore     int
	AwayScore     int
	PenaltyWinner *string
	Stats         []domain.PlayerStat
	Note          string
}

// UpsertReport saves the club's pending report for a match, replacing an earlier
// pending one from the same club.
func (s *Store) UpsertReport(ctx context.Context, in NewReport) (string, error) {
	stats := in.Stats
	if stats == nil {
		stats = []domain.PlayerStat{}
	}
	// JSON goes in as text and is cast, because []byte would be sent as bytea
	// under the simple protocol production uses.
	raw, err := json.Marshal(stats)
	if err != nil {
		return "", err
	}
	var id string
	err = s.db.QueryRow(ctx, `
		INSERT INTO arena_result_reports (match_id, club_id, reported_by_user_id, home_score, away_score, penalty_winner, stats, note)
		VALUES ($1, $2, $3, $4, $5, $6, $7::jsonb, $8)
		ON CONFLICT (match_id, club_id) WHERE status = 'pending' DO UPDATE SET
			reported_by_user_id = EXCLUDED.reported_by_user_id, home_score = EXCLUDED.home_score,
			away_score = EXCLUDED.away_score, penalty_winner = EXCLUDED.penalty_winner,
			stats = EXCLUDED.stats, note = EXCLUDED.note, updated_at = NOW()
		RETURNING id::text`,
		in.MatchID, in.ClubID, in.UserID, in.HomeScore, in.AwayScore, in.PenaltyWinner, string(raw), in.Note).Scan(&id)
	return id, err
}

func (s *Store) GetReport(ctx context.Context, id string) (*domain.ResultReport, error) {
	return scanReport(s.db.QueryRow(ctx, reportSelect+` WHERE r.id = $1`, id))
}

// LockReport row-locks a report so two organisers can't settle it at once.
func (s *Store) LockReport(ctx context.Context, id string) error {
	var x string
	return notFound(s.db.QueryRow(ctx, `SELECT id::text FROM arena_result_reports WHERE id = $1 FOR UPDATE`, id).Scan(&x))
}

type ReportFilter struct {
	MatchID string
	ClubID  string
	// Status "" means every status.
	Status string
	Limit  int
}

// ListReports returns reports newest first.
func (s *Store) ListReports(ctx context.Context, f ReportFilter) ([]domain.ResultReport, error) {
	var where []string
	var args []any
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, strings.ReplaceAll(cond, "?", "$"+itoa(len(args))))
	}
	if f.MatchID != "" {
		add("r.match_id = ?", f.MatchID)
	}
	if f.ClubID != "" {
		add("r.club_id = ?", f.ClubID)
	}
	if f.Status != "" {
		add("r.status = ?", f.Status)
	}
	q := reportSelect
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY r.created_at DESC"
	if f.Limit > 0 {
		q += " LIMIT " + itoa(f.Limit)
	}
	rows, err := s.db.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.ResultReport{}
	for rows.Next() {
		r, err := scanReport(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	return out, rows.Err()
}

// SetReportStatus settles one report. reviewer may be empty (no named person).
func (s *Store) SetReportStatus(ctx context.Context, id, status, note, reviewer string) error {
	var by *string
	if reviewer != "" {
		by = &reviewer
	}
	_, err := s.db.Exec(ctx, `
		UPDATE arena_result_reports
		SET status = $2, review_note = $3, reviewed_by_user_id = $4, reviewed_at = NOW(), updated_at = NOW()
		WHERE id = $1`, id, status, note, by)
	return err
}

// SettlePendingReports closes every pending report on a match. A report whose
// score equals the final result is accepted, the rest are superseded. exceptID
// (when set) is left alone because the caller already settled it.
func (s *Store) SettlePendingReports(ctx context.Context, matchID, exceptID string, home, away int, penalty *string, reviewer string) error {
	var by *string
	if reviewer != "" {
		by = &reviewer
	}
	_, err := s.db.Exec(ctx, `
		UPDATE arena_result_reports SET
			status = CASE WHEN home_score = $3 AND away_score = $4 AND penalty_winner IS NOT DISTINCT FROM $5
			              THEN 'accepted' ELSE 'superseded' END,
			review_note = CASE WHEN home_score = $3 AND away_score = $4 AND penalty_winner IS NOT DISTINCT FROM $5
			                   THEN '' ELSE 'The organiser recorded a different result.' END,
			reviewed_by_user_id = $6, reviewed_at = NOW(), updated_at = NOW()
		WHERE match_id = $1 AND status = 'pending' AND ($2 = '' OR id::text <> $2)`,
		matchID, exceptID, home, away, penalty, by)
	return err
}

// CountPendingReports is how many reports wait for an organiser.
func (s *Store) CountPendingReports(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRow(ctx, `SELECT COUNT(*) FROM arena_result_reports WHERE status = 'pending'`).Scan(&n)
	return n, err
}
