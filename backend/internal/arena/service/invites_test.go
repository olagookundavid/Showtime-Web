package service

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"showtime-backend/internal/arena/store"
	"showtime-backend/internal/arena/testdb"
)

// waitMail lets the background email goroutines finish.
func waitMail(m *fakeMail, sub string, want int) bool {
	for i := 0; i < 100; i++ {
		if m.count(sub) >= want {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return false
}

func TestInvites(t *testing.T) {
	curT = t
	pool := testdb.New(t)
	ctx := context.Background()
	mail := &fakeMail{}
	svc := New(store.New(pool), mail, "https://site.example")

	staff := newUser(t, pool, "staff@example.com")
	existing := newUser(t, pool, "Existing.Boss@example.com")
	club := must(svc.CreateClub(ctx, ClubInput{Name: "Alpha FC", Short: "AL"}))

	// ---- searching accounts ---------------------------------------------
	if got := must(svc.SearchAccounts(ctx, "x")); len(got) != 0 {
		t.Fatalf("a one-letter search should find nothing, got %d", len(got))
	}
	found := must(svc.SearchAccounts(ctx, "existing.boss"))
	if len(found) != 1 || found[0].ID != existing {
		t.Fatalf("search by email: %+v", found)
	}
	if got := must(svc.SearchAccounts(ctx, "%")); len(got) != 0 {
		t.Fatalf("a bare wildcard must not match everyone, got %d", len(got))
	}

	// ---- an existing account is assigned straight away --------------------
	c := must(svc.SetClubManager(ctx, club.ID, Invitee{UserID: existing}, staff))
	if c.ManagerUserID == nil || *c.ManagerUserID != existing || c.PendingInvite != nil {
		t.Fatalf("existing account by search: %+v", c)
	}
	if !waitMail(mail, "Existing.Boss@example.com|You now manage Alpha FC", 1) {
		t.Fatalf("the new manager should be told, sent %v", mail.sent)
	}
	if got := must(svc.SearchAccounts(ctx, "existing.boss")); got[0].ManagesClub != "Alpha FC" {
		t.Fatalf("search should show which club they manage: %+v", got[0])
	}

	// Typing the email of an account works the same, in any case.
	c = must(svc.SetClubManager(ctx, club.ID, Invitee{}, staff))
	c = must(svc.SetClubManager(ctx, club.ID, Invitee{Email: " EXISTING.boss@example.com "}, staff))
	if c.ManagerUserID == nil || *c.ManagerUserID != existing {
		t.Fatalf("existing account by email: %+v", c)
	}

	// ---- an email with no account is invited ------------------------------
	other := must(svc.CreateClub(ctx, ClubInput{Name: "Bravo FC", Short: "BR", ManagerEmail: "New.Person@example.com", InvitedBy: staff}))
	if other.ManagerUserID != nil || other.PendingInvite == nil || other.PendingInvite.Email != "new.person@example.com" {
		t.Fatalf("a new email should leave a pending invite: %+v", other)
	}
	if !waitMail(mail, "new.person@example.com|You're invited to Clubs Arena", 1) {
		t.Fatalf("the invite email wasn't sent: %v", mail.sent)
	}
	if got := must(svc.AdminClub(ctx, other.ID)); got.PendingInvite == nil {
		t.Fatal("staff should see the pending invite")
	}
	if got := must(svc.GetClub(ctx, other.ID)); got.PendingInvite != nil {
		t.Fatal("the invite must not leak into the plain club")
	}
	if publicClub(*other).PendingInvite != nil {
		t.Fatal("the invite must not reach the public pages")
	}
	if _, err := svc.SetClubManager(ctx, other.ID, Invitee{Email: "nope"}, staff); err == nil {
		t.Fatal("a bad email should be refused")
	} else {
		status(t, err, http.StatusBadRequest, "bad invite email")
	}

	// Inviting a different address replaces the invite, and the current manager stays.
	c = must(svc.SetClubManager(ctx, club.ID, Invitee{Email: "someone.else@example.com"}, staff))
	if c.PendingInvite == nil || c.PendingInvite.Email != "someone.else@example.com" || c.ManagerUserID == nil || *c.ManagerUserID != existing {
		t.Fatalf("an invite should wait without removing the manager: %+v", c)
	}
	c = must(svc.SetClubManager(ctx, club.ID, Invitee{Email: "replaced@example.com"}, staff))
	if c.PendingInvite.Email != "replaced@example.com" {
		t.Fatalf("a new invite replaces the old: %+v", c.PendingInvite)
	}

	// Every Arena email links to the Showtime site's /esports pages.
	if body := mail.lastBody("Existing.Boss@example.com"); !strings.Contains(body, `href="https://site.example/esports/manage"`) {
		t.Fatalf("the manager email should open /esports/manage on the site: %s", body)
	}

	// ---- the invite is applied only once the email is verified ------------
	var invitee string
	if err := pool.QueryRow(ctx, `INSERT INTO users (full_name, email) VALUES ('Nu Person', 'NEW.person@example.com') RETURNING id::text`).Scan(&invitee); err != nil {
		t.Fatal(err)
	}
	svc.ClaimInvites(ctx, invitee)
	if got := must(svc.AdminClub(ctx, other.ID)); got.ManagerUserID != nil || got.PendingInvite == nil {
		t.Fatalf("an unverified account must not claim the invite: %+v", got)
	}
	if _, err := pool.Exec(ctx, `UPDATE users SET email_verified_at = NOW() WHERE id = $1`, invitee); err != nil {
		t.Fatal(err)
	}
	must(svc.Me(ctx, invitee)) // opening Arena applies the invite
	if got := must(svc.AdminClub(ctx, other.ID)); got.PendingInvite != nil || got.ManagerUserID == nil || *got.ManagerUserID != invitee {
		t.Fatalf("the invite should be spent: %+v", got)
	}

	// ---- someone else's invite is not theirs -------------------------------
	stranger := newUser(t, pool, "stranger@example.com")
	if _, err := pool.Exec(ctx, `UPDATE users SET email_verified_at = NOW() WHERE id = $1`, stranger); err != nil {
		t.Fatal(err)
	}
	svc.ClaimInvites(ctx, stranger)
	if got := must(svc.AdminClub(ctx, club.ID)); got.PendingInvite == nil || *got.ManagerUserID != existing {
		t.Fatalf("a different account must not take it: %+v", got)
	}

	// ---- players -----------------------------------------------------------
	p := must(svc.CreatePlayer(ctx, PlayerInput{Gamertag: "ghost_one", Platform: "PS", PrimaryPosition: "ST", UserEmail: "player.new@example.com", InvitedBy: staff}))
	if p.UserID != nil || p.PendingInvite == nil || p.PendingInvite.Email != "player.new@example.com" {
		t.Fatalf("a player invited by email: %+v", p)
	}
	if !waitMail(mail, "player.new@example.com|You're invited to Clubs Arena", 1) {
		t.Fatalf("the player's invite email wasn't sent: %v", mail.sent)
	}
	if body := mail.lastBody("player.new@example.com"); !strings.Contains(body, "https://site.example/signup?email=player.new%40example.com") {
		t.Fatalf("the email should link to sign up with this address: %s", body)
	}
	var pu string
	if err := pool.QueryRow(ctx, `INSERT INTO users (full_name, email, email_verified_at) VALUES ('P', 'player.new@example.com', NOW()) RETURNING id::text`).Scan(&pu); err != nil {
		t.Fatal(err)
	}
	if me := must(svc.Me(ctx, pu)); me.Player == nil || me.Player.ID != p.ID {
		t.Fatalf("the verified account should become the player: %+v", me.Player)
	}

	// Linking by search, then unlinking.
	q := must(svc.CreatePlayer(ctx, PlayerInput{Gamertag: "linked_one", Platform: "PS", PrimaryPosition: "CM", UserID: stranger}))
	if q.UserID == nil || *q.UserID != stranger {
		t.Fatalf("a player created with a found account: %+v", q)
	}
	q = must(svc.LinkPlayerUser(ctx, q.ID, Invitee{}, staff))
	if q.UserID != nil {
		t.Fatal("choosing nobody should disconnect the player")
	}
	r := must(svc.CreatePlayer(ctx, PlayerInput{Gamertag: "pending_one", Platform: "PS", PrimaryPosition: "CB", UserEmail: "later@example.com"}))
	r = must(svc.LinkPlayerUser(ctx, r.ID, Invitee{}, staff))
	if r.PendingInvite != nil {
		t.Fatal("choosing nobody should also cancel the pending invite")
	}

	// An email that belongs to an existing account is assigned, not invited.
	two := must(svc.CreateClub(ctx, ClubInput{Name: "Charlie FC", Short: "CH", ManagerEmail: "stranger@example.com"}))
	if two.ManagerUserID == nil || *two.ManagerUserID != stranger {
		t.Fatalf("stranger is an existing account and should be assigned: %+v", two)
	}
}
