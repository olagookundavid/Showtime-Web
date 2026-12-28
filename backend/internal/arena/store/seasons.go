package store

import (
	"context"
	"encoding/json"

	"showtime-backend/internal/arena/domain"

	"github.com/jackc/pgx/v5"
)

const seasonCols = `s.id, s.number, s.name, to_char(s.starts_on, 'YYYY-MM-DD'), to_char(s.ends_on, 'YYYY-MM-DD'),
	s.status, s.match_slots, s.prize_currency, s.max_managers, s.created_at, s.updated_at`

func scanSeason(row pgx.Row) (*domain.Season, error) {
	var s domain.Season
	var slots []byte
	var err error
	if err = row.Scan(&s.ID, &s.Number, &s.Name, &s.StartsOn, &s.EndsOn, &s.Status, &slots, &s.PrizeCurrency, &s.MaxManagers, &s.CreatedAt, &s.UpdatedAt); err != nil {
		return nil, notFound(err)
	}
	if s.MatchSlots, err = decodeSlots(slots); err != nil {
		return nil, err
	}
	s.Prizes = []domain.Prize{}
	return &s, nil
}

// ListSeasons returns every season, newest first.
func (s *Store) ListSeasons(ctx context.Context) ([]domain.Season, error) {
	rows, err := s.db.Query(ctx, `SELECT `+seasonCols+` FROM arena_seasons s ORDER BY s.number DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Season{}
	for rows.Next() {
		var x domain.Season
		var slots []byte
		if err := rows.Scan(&x.ID, &x.Number, &x.Name, &x.StartsOn, &x.EndsOn, &x.Status, &slots, &x.PrizeCurrency, &x.MaxManagers, &x.CreatedAt, &x.UpdatedAt); err != nil {
			return nil, err
		}
		if x.MatchSlots, err = decodeSlots(slots); err != nil {
			return nil, err
		}
		x.Prizes = []domain.Prize{}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) GetSeason(ctx context.Context, id string) (*domain.Season, error) {
	return scanSeason(s.db.QueryRow(ctx, `SELECT `+seasonCols+` FROM arena_seasons s WHERE s.id = $1`, id))
}

// GetSeasonForUpdate locks the season row for the length of the transaction.
func (s *Store) GetSeasonForUpdate(ctx context.Context, id string) (*domain.Season, error) {
	return scanSeason(s.db.QueryRow(ctx, `SELECT `+seasonCols+` FROM arena_seasons s WHERE s.id = $1 FOR UPDATE`, id))
}

// CurrentSeason is the live season (active or in playoffs), else the newest one.
func (s *Store) CurrentSeason(ctx context.Context) (*domain.Season, error) {
	return scanSeason(s.db.QueryRow(ctx, `SELECT `+seasonCols+` FROM arena_seasons s
		ORDER BY (s.status IN ('active', 'playoffs')) DESC, s.number DESC LIMIT 1`))
}

// decodeSlots reads a season's match_slots column.
func decodeSlots(raw []byte) ([]domain.MatchSlot, error) {
	out := []domain.MatchSlot{}
	if len(raw) == 0 {
		return out, nil
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func encodeSlots(slots []domain.MatchSlot) (string, error) {
	if slots == nil {
		slots = []domain.MatchSlot{}
	}
	b, err := json.Marshal(slots)
	return string(b), err
}

// SeasonFields are the parts of a season an organiser sets.
type SeasonFields struct {
	Name        string
	StartsOn    *string
	EndsOn      *string
	Slots       []domain.MatchSlot
	MaxManagers int
}

func (s *Store) CreateSeason(ctx context.Context, number int, f SeasonFields) (*domain.Season, error) {
	js, err := encodeSlots(f.Slots)
	if err != nil {
		return nil, err
	}
	return scanSeason(s.db.QueryRow(ctx, `
		INSERT INTO arena_seasons AS s (number, name, starts_on, ends_on, match_slots, max_managers)
		VALUES ($1, $2, $3::date, $4::date, $5::jsonb, $6)
		RETURNING `+seasonCols, number, f.Name, f.StartsOn, f.EndsOn, js, f.MaxManagers))
}

func (s *Store) UpdateSeason(ctx context.Context, id string, f SeasonFields) (*domain.Season, error) {
	js, err := encodeSlots(f.Slots)
	if err != nil {
		return nil, err
	}
	return scanSeason(s.db.QueryRow(ctx, `
		UPDATE arena_seasons s SET name = $2, starts_on = $3::date, ends_on = $4::date,
			match_slots = $5::jsonb, max_managers = $6, updated_at = NOW()
		WHERE s.id = $1 RETURNING `+seasonCols, id, f.Name, f.StartsOn, f.EndsOn, js, f.MaxManagers))
}

func (s *Store) SetSeasonStatus(ctx context.Context, id, status string) error {
	tag, err := s.db.Exec(ctx, `UPDATE arena_seasons SET status = $2, updated_at = NOW() WHERE id = $1`, id, status)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ---- prizes ----------------------------------------------------------------

// ListPrizes returns a season's prizes in the order the organiser put them.
func (s *Store) ListPrizes(ctx context.Context, seasonID string) ([]domain.Prize, error) {
	rows, err := s.db.Query(ctx, `SELECT id, label, amount, sort_order FROM arena_prizes WHERE season_id = $1 ORDER BY sort_order, created_at`, seasonID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Prize{}
	for rows.Next() {
		var p domain.Prize
		if err := rows.Scan(&p.ID, &p.Label, &p.Amount, &p.SortOrder); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// PrizeInput is one prize as the organiser enters it.
type PrizeInput struct {
	Label  string
	Amount int64
}

// ReplacePrizes sets a season's currency symbol and its whole prize list.
func (s *Store) ReplacePrizes(ctx context.Context, seasonID, currency string, prizes []PrizeInput) error {
	tag, err := s.db.Exec(ctx, `UPDATE arena_seasons SET prize_currency = $2, updated_at = NOW() WHERE id = $1`, seasonID, currency)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if _, err := s.db.Exec(ctx, `DELETE FROM arena_prizes WHERE season_id = $1`, seasonID); err != nil {
		return err
	}
	for i, p := range prizes {
		if _, err := s.db.Exec(ctx, `INSERT INTO arena_prizes (season_id, label, amount, sort_order) VALUES ($1, $2, $3, $4)`, seasonID, p.Label, p.Amount, i); err != nil {
			return err
		}
	}
	return nil
}

// ---- divisions -------------------------------------------------------------

const divisionCols = `d.id, d.season_id, d.name, d.description, d.sort_order, d.playoff_spots,
	(SELECT se.match_slots FROM arena_seasons se WHERE se.id = d.season_id),
	COALESCE((SELECT array_agg(dc.club_id::text ORDER BY dc.club_id) FROM arena_division_clubs dc WHERE dc.division_id = d.id), '{}'),
	EXISTS (SELECT 1 FROM arena_matches m WHERE m.division_id = d.id AND m.status IN ('completed', 'forfeit'))`

func scanDivision(row pgx.Row) (*domain.Division, error) {
	var d domain.Division
	var slots []byte
	if err := row.Scan(&d.ID, &d.SeasonID, &d.Name, &d.Description, &d.SortOrder, &d.PlayoffSpots, &slots, &d.ClubIDs, &d.Locked); err != nil {
		return nil, notFound(err)
	}
	var err error
	if d.MatchSlots, err = decodeSlots(slots); err != nil {
		return nil, err
	}
	d.ClubCount = len(d.ClubIDs)
	return &d, nil
}

func (s *Store) ListDivisions(ctx context.Context, seasonID string) ([]domain.Division, error) {
	rows, err := s.db.Query(ctx, `SELECT `+divisionCols+` FROM arena_divisions d WHERE d.season_id = $1 ORDER BY d.sort_order, d.name`, seasonID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Division{}
	for rows.Next() {
		var d domain.Division
		var slots []byte
		if err := rows.Scan(&d.ID, &d.SeasonID, &d.Name, &d.Description, &d.SortOrder, &d.PlayoffSpots, &slots, &d.ClubIDs, &d.Locked); err != nil {
			return nil, err
		}
		var err error
		if d.MatchSlots, err = decodeSlots(slots); err != nil {
			return nil, err
		}
		d.ClubCount = len(d.ClubIDs)
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) GetDivision(ctx context.Context, id string) (*domain.Division, error) {
	return scanDivision(s.db.QueryRow(ctx, `SELECT `+divisionCols+` FROM arena_divisions d WHERE d.id = $1`, id))
}

func (s *Store) GetDivisionForUpdate(ctx context.Context, id string) error {
	var x string
	return notFound(s.db.QueryRow(ctx, `SELECT id FROM arena_divisions WHERE id = $1 FOR UPDATE`, id).Scan(&x))
}

type DivisionInput struct {
	Name         string
	Description  string
	PlayoffSpots int
}

func (s *Store) CreateDivision(ctx context.Context, seasonID string, in DivisionInput) (*domain.Division, error) {
	var id string
	err := s.db.QueryRow(ctx, `
		INSERT INTO arena_divisions (season_id, name, description, playoff_spots, sort_order)
		VALUES ($1, $2, $3, $4, COALESCE((SELECT MAX(sort_order) + 1 FROM arena_divisions WHERE season_id = $1), 0))
		RETURNING id`, seasonID, in.Name, in.Description, in.PlayoffSpots).Scan(&id)
	if err != nil {
		return nil, err
	}
	return s.GetDivision(ctx, id)
}

func (s *Store) UpdateDivision(ctx context.Context, id string, in DivisionInput) (*domain.Division, error) {
	tag, err := s.db.Exec(ctx, `
		UPDATE arena_divisions SET name = $2, description = $3, playoff_spots = $4, updated_at = NOW()
		WHERE id = $1`, id, in.Name, in.Description, in.PlayoffSpots)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrNotFound
	}
	return s.GetDivision(ctx, id)
}

func (s *Store) DeleteDivision(ctx context.Context, id string) error {
	tag, err := s.db.Exec(ctx, `DELETE FROM arena_divisions WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ClubsWithResults are the club ids in a division that have a played match there.
func (s *Store) ClubsWithResults(ctx context.Context, divisionID string) (map[string]bool, error) {
	rows, err := s.db.Query(ctx, `
		SELECT DISTINCT c FROM (
			SELECT home_club_id AS c FROM arena_matches WHERE division_id = $1 AND status IN ('completed', 'forfeit')
			UNION ALL
			SELECT away_club_id FROM arena_matches WHERE division_id = $1 AND status IN ('completed', 'forfeit')
		) t WHERE c IS NOT NULL`, divisionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// SetDivisionClubs makes the division's clubs exactly clubIDs for the season.
// Clubs not listed are removed, and clubs already in another division this season
// move. The caller has already checked that no club with results is being moved.
func (s *Store) SetDivisionClubs(ctx context.Context, divisionID, seasonID string, clubIDs []string) error {
	if _, err := s.db.Exec(ctx, `DELETE FROM arena_division_clubs WHERE division_id = $1 AND NOT (club_id::text = ANY($2))`, divisionID, clubIDs); err != nil {
		return err
	}
	// Moving a club out of another division this season.
	if _, err := s.db.Exec(ctx, `DELETE FROM arena_division_clubs WHERE season_id = $1 AND division_id <> $2 AND club_id::text = ANY($3)`, seasonID, divisionID, clubIDs); err != nil {
		return err
	}
	for _, id := range clubIDs {
		if _, err := s.db.Exec(ctx, `
			INSERT INTO arena_division_clubs (division_id, club_id, season_id) VALUES ($1, $2, $3)
			ON CONFLICT DO NOTHING`, divisionID, id, seasonID); err != nil {
			return err
		}
	}
	return nil
}

// DivisionOfClub is the division a club plays in for a season, if any.
func (s *Store) DivisionOfClub(ctx context.Context, clubID, seasonID string) (*domain.Division, error) {
	var id string
	err := s.db.QueryRow(ctx, `SELECT division_id FROM arena_division_clubs WHERE club_id = $1 AND season_id = $2`, clubID, seasonID).Scan(&id)
	if err != nil {
		return nil, notFound(err)
	}
	return s.GetDivision(ctx, id)
}

// DivisionClubRefs are the clubs in a division, for building its table.
func (s *Store) DivisionClubRefs(ctx context.Context, divisionID string) ([]domain.ClubRef, error) {
	rows, err := s.db.Query(ctx, `
		SELECT c.id, c.slug, c.name, c.short, c.color, c.crest_url
		FROM arena_division_clubs dc JOIN arena_clubs c ON c.id = dc.club_id
		WHERE dc.division_id = $1 ORDER BY c.name`, divisionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.ClubRef{}
	for rows.Next() {
		var c domain.ClubRef
		if err := rows.Scan(&c.ID, &c.Slug, &c.Name, &c.Short, &c.Color, &c.CrestURL); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
