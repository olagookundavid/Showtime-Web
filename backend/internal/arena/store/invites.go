package store

import (
	"context"
	"errors"
	"strings"

	"showtime-backend/internal/arena/domain"
)

// Account is a Showtime account as staff see it when choosing a manager or the
// person behind a player.
type Account struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
	// ManagesClub is the club they already manage, if any.
	ManagesClub string `json:"manages_club"`
	// Player is the gamertag of the player profile already linked to them, if any.
	Player string `json:"player"`
}

// likeEscaper makes a typed search safe to use inside LIKE.
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// SearchAccounts finds Showtime accounts whose name or email contains q. Exact
// email matches come first.
func (s *Store) SearchAccounts(ctx context.Context, q string, limit int) ([]Account, error) {
	q = strings.TrimSpace(q)
	rows, err := s.db.Query(ctx, `
		SELECT u.id::text, u.full_name, u.email,
		       COALESCE((SELECT c.name FROM arena_club_managers cm JOIN arena_clubs c ON c.id = cm.club_id WHERE cm.user_id = u.id LIMIT 1), ''),
		       COALESCE((SELECT p.gamertag FROM arena_players p WHERE p.user_id = u.id LIMIT 1), '')
		FROM users u
		WHERE u.full_name ILIKE $1 OR u.email ILIKE $1
		ORDER BY (LOWER(u.email) = LOWER($2)) DESC, LOWER(u.full_name), u.email
		LIMIT $3`, "%"+likeEscaper.Replace(q)+"%", q, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Account{}
	for rows.Next() {
		var a Account
		if err := rows.Scan(&a.ID, &a.Name, &a.Email, &a.ManagesClub, &a.Player); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// InviteTarget says what an invite is for: a club (manager) or a player. A club
// can have several open manager invites, one per address; a player has at most
// one.
type InviteTarget struct {
	Kind     string // "manager" or "player"
	ClubID   string
	PlayerID string
}

func (t InviteTarget) column() string {
	if t.Kind == "manager" {
		return "club_id"
	}
	return "player_id"
}

func (t InviteTarget) id() string {
	if t.Kind == "manager" {
		return t.ClubID
	}
	return t.PlayerID
}

// SaveInvite records that email has been invited to this target. A player's
// earlier invite is replaced; for a club, only an earlier invite to the same
// address is.
func (s *Store) SaveInvite(ctx context.Context, t InviteTarget, email string, invitedBy string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if t.Kind == "manager" {
		if err := s.DeleteManagerInvite(ctx, t.ClubID, email); err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
	} else if err := s.DeleteInvite(ctx, t); err != nil {
		return err
	}
	var by *string
	if invitedBy != "" {
		by = &invitedBy
	}
	var club, player *string
	if t.Kind == "manager" {
		club = &t.ClubID
	} else {
		player = &t.PlayerID
	}
	_, err := s.db.Exec(ctx,
		`INSERT INTO arena_invites (email, kind, club_id, player_id, invited_by) VALUES ($1, $2, $3, $4, $5)`,
		email, t.Kind, club, player, by)
	return err
}

// DeleteInvite drops every open invite for a target.
func (s *Store) DeleteInvite(ctx context.Context, t InviteTarget) error {
	_, err := s.db.Exec(ctx, `DELETE FROM arena_invites WHERE `+t.column()+` = $1`, t.id())
	return err
}

// DeleteManagerInvite drops the open invite for one address to manage a club.
// It reports ErrNotFound when there was none.
func (s *Store) DeleteManagerInvite(ctx context.Context, clubID, email string) error {
	tag, err := s.db.Exec(ctx, `DELETE FROM arena_invites WHERE club_id = $1 AND email = $2`, clubID, strings.ToLower(strings.TrimSpace(email)))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ManagerInvites are a club's open manager invites, oldest first.
func (s *Store) ManagerInvites(ctx context.Context, clubID string) ([]domain.Invite, error) {
	rows, err := s.db.Query(ctx, `SELECT email, created_at FROM arena_invites WHERE club_id = $1 ORDER BY created_at, email`, clubID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Invite{}
	for rows.Next() {
		var inv domain.Invite
		if err := rows.Scan(&inv.Email, &inv.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, inv)
	}
	return out, rows.Err()
}

// AllManagerInvites lists every open manager invite, keyed by club id, oldest first.
func (s *Store) AllManagerInvites(ctx context.Context) (map[string][]domain.Invite, error) {
	rows, err := s.db.Query(ctx, `SELECT club_id::text, email, created_at FROM arena_invites WHERE kind = 'manager' ORDER BY created_at, email`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]domain.Invite{}
	for rows.Next() {
		var id string
		var inv domain.Invite
		if err := rows.Scan(&id, &inv.Email, &inv.CreatedAt); err != nil {
			return nil, err
		}
		out[id] = append(out[id], inv)
	}
	return out, rows.Err()
}

// PendingInvite is a player's open invite, or nil.
func (s *Store) PendingInvite(ctx context.Context, t InviteTarget) (*domain.Invite, error) {
	var inv domain.Invite
	err := s.db.QueryRow(ctx, `SELECT email, created_at FROM arena_invites WHERE `+t.column()+` = $1`, t.id()).
		Scan(&inv.Email, &inv.CreatedAt)
	if err != nil {
		if e := notFound(err); e == ErrNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &inv, nil
}

// PendingPlayerInvites lists the open player invites, keyed by player id.
func (s *Store) PendingPlayerInvites(ctx context.Context) (map[string]domain.Invite, error) {
	rows, err := s.db.Query(ctx, `SELECT player_id::text, email, created_at FROM arena_invites WHERE kind = 'player'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]domain.Invite{}
	for rows.Next() {
		var id string
		var inv domain.Invite
		if err := rows.Scan(&id, &inv.Email, &inv.CreatedAt); err != nil {
			return nil, err
		}
		out[id] = inv
	}
	return out, rows.Err()
}

// ClaimableInvite is an open invite found for an account.
type ClaimableInvite struct {
	ID       string
	Kind     string
	ClubID   string
	PlayerID string
}

// InvitesForUser lists the open invites addressed to a user's email. It returns
// nothing until the user has verified that email, so that signing up with
// someone else's address achieves nothing.
func (s *Store) InvitesForUser(ctx context.Context, userID string) ([]ClaimableInvite, error) {
	rows, err := s.db.Query(ctx, `
		SELECT i.id::text, i.kind, COALESCE(i.club_id::text, ''), COALESCE(i.player_id::text, '')
		FROM arena_invites i
		JOIN users u ON LOWER(u.email) = i.email
		WHERE u.id = $1 AND u.email_verified_at IS NOT NULL
		ORDER BY i.created_at`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ClaimableInvite
	for rows.Next() {
		var c ClaimableInvite
		if err := rows.Scan(&c.ID, &c.Kind, &c.ClubID, &c.PlayerID); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// DeleteInviteByID removes one invite once it has been applied.
func (s *Store) DeleteInviteByID(ctx context.Context, id string) error {
	_, err := s.db.Exec(ctx, `DELETE FROM arena_invites WHERE id = $1`, id)
	return err
}
