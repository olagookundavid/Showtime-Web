package services

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"showtime-backend/internal/domain"
	"showtime-backend/internal/ports"
)

// fakeOTPAuthRepo keeps OTPs in memory with the same rules as the SQL: a code is
// valid when it matches, is unused and has not expired.
type fakeOTPAuthRepo struct {
	ports.IAuthRepository
	mu       sync.Mutex
	otps     []*fakeOTP
	verified bool
}

type fakeOTP struct {
	email, code, purpose string
	used                 bool
	expires              time.Time
}

func (f *fakeOTPAuthRepo) GetUserByID(_ context.Context, id string) (*domain.User, error) {
	return &domain.User{ID: id, Email: "Fan@Example.com"}, nil
}
func (f *fakeOTPAuthRepo) IsEmailVerified(context.Context, string) (bool, error) {
	return f.verified, nil
}
func (f *fakeOTPAuthRepo) MarkEmailVerified(context.Context, string) error {
	f.verified = true
	return nil
}
func (f *fakeOTPAuthRepo) SaveOTP(_ context.Context, email, code, purpose string, expiry time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.otps = append(f.otps, &fakeOTP{email: email, code: code, purpose: purpose, expires: time.Now().Add(expiry)})
	return nil
}
func (f *fakeOTPAuthRepo) VerifyOTP(_ context.Context, email, code, purpose string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, o := range f.otps {
		if strings.EqualFold(o.email, email) && o.code == code && o.purpose == purpose && !o.used && o.expires.After(time.Now()) {
			return true, nil
		}
	}
	return false, nil
}
func (f *fakeOTPAuthRepo) MarkOTPUsed(_ context.Context, email, code, purpose string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, o := range f.otps {
		if strings.EqualFold(o.email, email) && o.code == code && o.purpose == purpose {
			o.used = true
		}
	}
	return nil
}
func (f *fakeOTPAuthRepo) InvalidateActiveOTPs(_ context.Context, email, purpose string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, o := range f.otps {
		if strings.EqualFold(o.email, email) && o.purpose == purpose {
			o.used = true
		}
	}
	return nil
}

func newVerifyService() (*AuthService, *fakeOTPAuthRepo) {
	repo := &fakeOTPAuthRepo{}
	return &AuthService{AuthRepository: repo}, repo
}

func codes(repo *fakeOTPAuthRepo) []string {
	var out []string
	for _, o := range repo.otps {
		out = append(out, o.code)
	}
	return out
}

// The loop people were stuck in: the first email is slow, they ask again, then
// type the first code. It must still work.
func TestEarlierVerificationCodeStillWorksAfterAskingAgain(t *testing.T) {
	svc, repo := newVerifyService()
	ctx := context.Background()

	if err := svc.SendEmailVerificationCode(ctx, "u1"); err != nil {
		t.Fatal(err)
	}
	if err := svc.SendEmailVerificationCode(ctx, "u1"); err != nil {
		t.Fatal(err)
	}
	got := codes(repo)
	if len(got) != 2 {
		t.Fatalf("expected 2 codes issued, got %d", len(got))
	}
	if err := svc.VerifyEmail(ctx, "u1", got[0]); err != nil {
		t.Fatalf("the first code should still verify after asking again: %v", err)
	}
	if !repo.verified {
		t.Fatal("account should be verified")
	}
}

// A typo must not cost the person their real code.
func TestWrongVerificationCodeDoesNotBurnTheRealOne(t *testing.T) {
	svc, repo := newVerifyService()
	ctx := context.Background()

	if err := svc.SendEmailVerificationCode(ctx, "u1"); err != nil {
		t.Fatal(err)
	}
	real := codes(repo)[0]
	wrong := "000000"
	if real == wrong {
		wrong = "111111"
	}
	if err := svc.VerifyEmail(ctx, "u1", wrong); err == nil {
		t.Fatal("a wrong code must be rejected")
	}
	if err := svc.VerifyEmail(ctx, "u1", real); err != nil {
		t.Fatalf("the real code should still work after a typo: %v", err)
	}
}

func TestVerificationCodeIsSingleUse(t *testing.T) {
	svc, repo := newVerifyService()
	ctx := context.Background()

	if err := svc.SendEmailVerificationCode(ctx, "u1"); err != nil {
		t.Fatal(err)
	}
	code := codes(repo)[0]
	if err := svc.VerifyEmail(ctx, "u1", code); err != nil {
		t.Fatal(err)
	}
	repo.verified = false // pretend not verified to prove the code itself is spent
	if err := svc.VerifyEmail(ctx, "u1", code); err == nil {
		t.Fatal("a used code must not verify twice")
	}
}

func TestExpiredVerificationCodeIsRejected(t *testing.T) {
	svc, repo := newVerifyService()
	ctx := context.Background()

	if err := svc.SendEmailVerificationCode(ctx, "u1"); err != nil {
		t.Fatal(err)
	}
	repo.otps[0].expires = time.Now().Add(-time.Minute)
	if err := svc.VerifyEmail(ctx, "u1", repo.otps[0].code); err == nil {
		t.Fatal("an expired code must be rejected")
	}
}
