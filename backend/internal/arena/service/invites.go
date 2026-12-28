package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/mail"
	"net/url"
	"strings"

	"showtime-backend/internal/arena/domain"
	"showtime-backend/internal/arena/store"
)

// Arena only accepts Showtime accounts. Staff pick a person by searching the
// accounts that exist, or by typing an email. An email that already belongs to an
// account is used straight away; one that doesn't is invited: it is kept as a
// pending invite and the person is emailed a link to sign up. The invite is
// applied the first time that account, once its email is verified, opens Arena.

// Invitee is who staff chose: an account they found by search (UserID) or just an
// email. Both empty means "nobody", which unlinks a player's account.
type Invitee struct {
	UserID string `json:"user_id"`
	Email  string `json:"email"`
}

func (i Invitee) none() bool {
	return strings.TrimSpace(i.UserID) == "" && strings.TrimSpace(i.Email) == ""
}

// resolved is an Invitee looked up in the accounts table.
type resolved struct {
	user  *store.UserRef // nil when no account has this email yet
	email string         // the address to invite, lower case
}

// resolve finds the account an Invitee points to. An email with no account is
// returned as an address to invite.
func (s *Service) resolve(ctx context.Context, tx *store.Store, who Invitee) (*resolved, error) {
	if id := strings.TrimSpace(who.UserID); id != "" {
		u, err := tx.GetUser(ctx, id)
		if errors.Is(err, store.ErrNotFound) {
			return nil, badRequest("That account no longer exists. Search again.")
		}
		if err != nil {
			return nil, err
		}
		return &resolved{user: u, email: strings.ToLower(u.Email)}, nil
	}
	email := strings.ToLower(strings.TrimSpace(who.Email))
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || len(email) > 254 {
		return nil, badRequest("Enter a valid email address.")
	}
	u, err := tx.FindUserByEmail(ctx, email)
	if errors.Is(err, store.ErrNotFound) {
		return &resolved{email: email}, nil
	}
	if err != nil {
		return nil, err
	}
	return &resolved{user: u, email: email}, nil
}

// SearchAccounts lists Showtime accounts whose name or email contains q, for the
// pickers staff use to name a manager or a player's account.
func (s *Service) SearchAccounts(ctx context.Context, q string) ([]store.Account, error) {
	q = strings.TrimSpace(q)
	if len(q) < 2 {
		return []store.Account{}, nil
	}
	out, err := s.store.SearchAccounts(ctx, q, 8)
	return out, s.wrap(err, "accounts")
}

// ---- applying a choice -----------------------------------------------------

// managerLimit is how many managers each club may have: the current season's
// setting, or the default when there is no season yet.
func managerLimit(ctx context.Context, tx *store.Store) (int, error) {
	season, err := tx.CurrentSeason(ctx)
	if errors.Is(err, store.ErrNotFound) {
		return domain.DefaultMaxManagers, nil
	}
	if err != nil {
		return 0, err
	}
	return season.MaxManagers, nil
}

// addManager makes the chosen person one of the club's managers, or invites
// them. Every manager and every open invite holds a seat, and there are only as
// many seats as the current season allows. It returns what to send once the
// transaction has committed.
func (s *Service) addManager(ctx context.Context, tx *store.Store, clubID string, who Invitee, invitedBy string) (func(), error) {
	if who.none() {
		return nil, badRequest("Choose a manager.")
	}
	if err := tx.LockClub(ctx, clubID); err != nil {
		return nil, err
	}
	club, err := tx.GetClub(ctx, clubID, nil)
	if err != nil {
		return nil, err
	}
	invites, err := tx.ManagerInvites(ctx, clubID)
	if err != nil {
		return nil, err
	}
	r, err := s.resolve(ctx, tx, who)
	if err != nil {
		return nil, err
	}
	if r.user != nil && club.HasManager(r.user.ID) {
		return nil, conflict("%s already manages %s.", displayName(r.user), club.Name)
	}
	for _, inv := range invites {
		if inv.Email == r.email && r.user == nil {
			return nil, conflict("%s has already been invited to manage %s.", r.email, club.Name)
		}
	}
	limit, err := managerLimit(ctx, tx)
	if err != nil {
		return nil, err
	}
	// An account whose address was invited takes that invite's seat.
	used := len(club.Managers) + len(invites)
	if r.user != nil && hasInvite(invites, r.email) {
		used--
	}
	if used >= limit {
		counting := ""
		if used > len(club.Managers) {
			counting = ", counting open invites"
		}
		return nil, conflict("This season allows %d %s per club, and %s already has %d%s. Remove one first, or raise the limit in the season settings.",
			limit, plural(limit, "manager", "managers"), club.Name, used, counting)
	}
	target := store.InviteTarget{Kind: "manager", ClubID: clubID}
	if r.user != nil {
		if err := tx.AddClubManager(ctx, clubID, r.user.ID); err != nil {
			if name, ok := store.IsUniqueViolation(err); ok && name == "idx_arena_club_managers_user" {
				return nil, conflict("%s already manages another club.", displayName(r.user))
			}
			return nil, err
		}
		if err := tx.DeleteManagerInvite(ctx, clubID, r.email); err != nil && !errors.Is(err, store.ErrNotFound) {
			return nil, err
		}
		return s.managerAssignedEmail(r.user, club), nil
	}
	// No account yet: the seat is held for them until they sign up.
	if err := tx.SaveInvite(ctx, target, r.email, invitedBy); err != nil {
		return nil, err
	}
	return s.inviteEmail(ctx, tx, r.email, invitedBy,
		"to manage <strong>"+esc(club.Name)+"</strong> in Clubs Arena", "/esports/manage"), nil
}

func hasInvite(invites []domain.Invite, email string) bool {
	for _, inv := range invites {
		if inv.Email == email {
			return true
		}
	}
	return false
}

// displayName is how an account is named in a message: its name, else its email.
func displayName(u *store.UserRef) string {
	if n := strings.TrimSpace(u.Name); n != "" {
		return n
	}
	return u.Email
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// choosePlayerAccount links the player to the chosen account, or invites them.
func (s *Service) choosePlayerAccount(ctx context.Context, tx *store.Store, playerID string, who Invitee, invitedBy string) (func(), error) {
	target := store.InviteTarget{Kind: "player", PlayerID: playerID}
	if who.none() {
		if err := tx.SetPlayerUser(ctx, playerID, nil); err != nil {
			return nil, err
		}
		return nil, tx.DeleteInvite(ctx, target)
	}
	r, err := s.resolve(ctx, tx, who)
	if err != nil {
		return nil, err
	}
	player, err := tx.GetPlayer(ctx, playerID)
	if err != nil {
		return nil, err
	}
	if r.user != nil {
		if err := tx.SetPlayerUser(ctx, playerID, &r.user.ID); err != nil {
			return nil, err
		}
		if err := tx.DeleteInvite(ctx, target); err != nil {
			return nil, err
		}
		return s.playerLinkedEmail(r.user, player), nil
	}
	if err := tx.SaveInvite(ctx, target, r.email, invitedBy); err != nil {
		return nil, err
	}
	return s.inviteEmail(ctx, tx, r.email, invitedBy,
		"to be the person behind the Clubs Arena player profile <strong>"+esc(player.Gamertag)+"</strong>", "/esports/me"), nil
}

// ---- emails ----------------------------------------------------------------

func (s *Service) managerAssignedEmail(u *store.UserRef, club *domain.Club) func() {
	return func() {
		s.sendSite(u.Email, "You now manage "+club.Name, "You are now a club manager",
			"You have been made the manager of <strong>"+esc(club.Name)+"</strong> in Clubs Arena. You can now pick team sheets and make offers to players.",
			"/esports/manage", "Open my club")
	}
}

func (s *Service) playerLinkedEmail(u *store.UserRef, p *domain.Player) func() {
	return func() {
		s.sendSite(u.Email, "Your Clubs Arena player profile", "You have a player profile",
			"Your account has been linked to the Clubs Arena player profile <strong>"+esc(p.Gamertag)+"</strong>. Clubs can now send you contract offers.",
			"/esports/me", "Open my profile")
	}
}

// inviteEmail tells someone with no Showtime account that they were chosen, and
// sends them to sign up with this address. what finishes "… has invited you ___".
func (s *Service) inviteEmail(ctx context.Context, tx *store.Store, to, invitedBy, what, returnPath string) func() {
	by := "Clubs Arena staff"
	if invitedBy != "" {
		if u, err := tx.GetUser(ctx, invitedBy); err == nil && strings.TrimSpace(u.Name) != "" {
			by = u.Name
		}
	}
	return func() {
		link := ""
		if s.siteURL != "" {
			link = s.siteURL + "/signup?email=" + url.QueryEscape(to) + "&returnUrl=" + url.QueryEscape(returnPath)
		}
		s.sendHref(to, "You're invited to Clubs Arena", "You're invited to Clubs Arena",
			fmt.Sprintf(`%s has invited you %s.<br><br>Clubs Arena runs on Showtime accounts, and there is no account for this email yet. Create one with <strong>%s</strong> (the same address, so we know it is you), verify your email, and you will be set up automatically.`,
				esc(by), what, esc(to)),
			link, "Create my Showtime account")
	}
}

// ---- claiming --------------------------------------------------------------

// ClaimInvites applies any invites addressed to this account. It runs whenever
// the account opens Arena, and never fails the request that triggered it.
func (s *Service) ClaimInvites(ctx context.Context, userID string) {
	invites, err := s.store.InvitesForUser(ctx, userID)
	if err != nil {
		log.Printf("arena: invites for %s: %v", userID, err)
		return
	}
	for _, inv := range invites {
		err := s.store.InTx(ctx, func(tx *store.Store) error {
			var err error
			if inv.Kind == "manager" {
				// The seat was taken when the invite was sent, so the limit isn't checked again.
				err = tx.AddClubManager(ctx, inv.ClubID, userID)
			} else {
				err = tx.SetPlayerUser(ctx, inv.PlayerID, &userID)
			}
			if err != nil {
				return err
			}
			return tx.DeleteInviteByID(ctx, inv.ID)
		})
		// A clash (they already manage another club, or are linked to another
		// player) leaves the invite pending for staff to sort out.
		if err != nil {
			if _, clash := store.IsUniqueViolation(err); !clash {
				log.Printf("arena: applying invite %s: %v", inv.ID, err)
			}
		}
	}
}

// ---- what staff see --------------------------------------------------------

// AdminClub is a club with its pending manager invites and the season's
// managers-per-club limit, for staff.
func (s *Service) AdminClub(ctx context.Context, id string) (*domain.Club, error) {
	c, err := s.GetClub(ctx, id)
	if err != nil {
		return nil, err
	}
	if c.PendingInvites, err = s.store.ManagerInvites(ctx, id); err != nil {
		return nil, s.wrap(err, "invites")
	}
	if c.ManagerLimit, err = managerLimit(ctx, s.store); err != nil {
		return nil, s.wrap(err, "season")
	}
	return c, nil
}

// AdminClubs lists clubs with their pending manager invites and the season's
// managers-per-club limit, for staff.
func (s *Service) AdminClubs(ctx context.Context, f ClubFilter) ([]domain.Club, error) {
	clubs, err := s.ListClubs(ctx, f)
	if err != nil {
		return nil, err
	}
	invites, err := s.store.AllManagerInvites(ctx)
	if err != nil {
		return nil, s.wrap(err, "invites")
	}
	limit, err := managerLimit(ctx, s.store)
	if err != nil {
		return nil, s.wrap(err, "season")
	}
	for i := range clubs {
		clubs[i].PendingInvites = invites[clubs[i].ID]
		clubs[i].ManagerLimit = limit
	}
	return clubs, nil
}

// AdminPlayer is a player with their pending account invite, for staff.
func (s *Service) AdminPlayer(ctx context.Context, id string) (*domain.Player, error) {
	p, err := s.GetPlayer(ctx, id)
	if err != nil {
		return nil, err
	}
	inv, err := s.store.PendingInvite(ctx, store.InviteTarget{Kind: "player", PlayerID: id})
	if err != nil {
		return nil, s.wrap(err, "invite")
	}
	p.PendingInvite = inv
	return p, nil
}

// AdminPlayers lists players with their pending account invites, for staff.
func (s *Service) AdminPlayers(ctx context.Context, f store.PlayerFilter) ([]domain.Player, error) {
	players, err := s.ListPlayers(ctx, f)
	if err != nil {
		return nil, err
	}
	invites, err := s.store.PendingPlayerInvites(ctx)
	if err != nil {
		return nil, s.wrap(err, "invites")
	}
	for i := range players {
		if inv, ok := invites[players[i].ID]; ok {
			players[i].PendingInvite = &inv
		}
	}
	return players, nil
}
