package auth

import (
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"

	"github.com/kazempour-dev/rozaneh/internal/secret"
	"github.com/kazempour-dev/rozaneh/internal/store"
)

const (
	name     = "admin-x"
	password = "correct horse battery"
	address  = "192.0.2.1"
)

func service(t *testing.T) (*Service, *time.Time) {
	t.Helper()
	box, err := secret.NewBox(secret.NewKey())
	if err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "a.db"), box)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	s := New(db)
	now := time.Now()
	s.Clock(func() time.Time { return now })
	if err := s.CreateAdmin(t.Context(), name, password); err != nil {
		t.Fatal(err)
	}
	return s, &now
}

func TestPasswordLogin(t *testing.T) {
	s, now := service(t)
	login, err := s.SignIn(t.Context(), address, name, password)
	if err != nil || login.NeedsCode {
		t.Fatalf("got %+v, %v", login, err)
	}
	if err := s.Check(t.Context(), login.Token); err != nil {
		t.Error(err)
	}
	*now = now.Add(sessionTime + time.Second)
	if err := s.Check(t.Context(), login.Token); !errors.Is(err, ErrSignedOut) {
		t.Errorf("an old session still works: %v", err)
	}
}

func TestGuessingIsLimited(t *testing.T) {
	s, now := service(t)
	for range 8 {
		if _, err := s.SignIn(t.Context(), address, name, "wrong"); !errors.Is(err, ErrWrong) {
			t.Fatalf("got %v", err)
		}
	}
	if _, err := s.SignIn(t.Context(), address, name, password); !errors.Is(err, ErrTooMany) {
		t.Errorf("got %v", err)
	}
	if _, err := s.SignIn(t.Context(), "192.0.2.2", name, password); err != nil {
		t.Errorf("another address must not suffer: %v", err)
	}
	*now = now.Add(16 * time.Minute)
	if _, err := s.SignIn(t.Context(), address, name, password); err != nil {
		t.Errorf("the limit must end: %v", err)
	}
}

func TestTOTP(t *testing.T) {
	s, now := service(t)
	ctx := t.Context()
	key, _, err := s.BeginTOTP(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if login, _ := s.SignIn(ctx, address, name, password); login.NeedsCode {
		t.Fatal("an unconfirmed key must not lock the administrator out")
	}
	code, _ := totp.GenerateCode(key, *now)
	recovery, err := s.ConfirmTOTP(ctx, code)
	if err != nil || len(recovery) != recoveryCodes {
		t.Fatalf("got %d codes, %v", len(recovery), err)
	}
	login, err := s.SignIn(ctx, address, name, password)
	if err != nil || !login.NeedsCode {
		t.Fatalf("got %+v, %v", login, err)
	}
	if err := s.Check(ctx, login.Token); !errors.Is(err, ErrSignedOut) {
		t.Error("half a sign-in opened the panel")
	}
	if _, err := s.SignInCode(ctx, address, login.Token, code); !errors.Is(err, ErrWrong) {
		t.Errorf("a code worked twice: %v", err)
	}
	*now = now.Add(time.Minute)
	code, _ = totp.GenerateCode(key, *now)
	full, err := s.SignInCode(ctx, address, login.Token, code)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Check(ctx, full.Token); err != nil {
		t.Error(err)
	}
}

func TestRecoveryCodesWorkOnce(t *testing.T) {
	s, _ := service(t)
	ctx := t.Context()
	codes, err := s.NewRecoveryCodes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Recover(ctx, address, name, codes[0]); err != nil {
		t.Error(err)
	}
	if _, err := s.Recover(ctx, address, name, codes[0]); !errors.Is(err, ErrWrong) {
		t.Errorf("got %v", err)
	}
	if _, err := s.Recover(ctx, address, "other", codes[1]); !errors.Is(err, ErrWrong) {
		t.Errorf("got %v", err)
	}
}

func TestChangePasswordSignsOthersOut(t *testing.T) {
	s, _ := service(t)
	ctx := t.Context()
	mine, _ := s.SignIn(ctx, address, name, password)
	other, _ := s.SignIn(ctx, address, name, password)
	if err := s.ChangePassword(ctx, address, mine.Token, password, "short"); !errors.Is(err, ErrPassword) {
		t.Errorf("got %v", err)
	}
	if err := s.ChangePassword(ctx, address, mine.Token, password, "another long password"); err != nil {
		t.Fatal(err)
	}
	if s.Check(ctx, mine.Token) != nil || s.Check(ctx, other.Token) == nil {
		t.Error("only the current session may survive")
	}
	if _, err := s.SignIn(ctx, address, name, "another long password"); err != nil {
		t.Error(err)
	}
}

func TestPasskeysNeedADomain(t *testing.T) {
	s, _ := service(t)
	if _, _, err := s.BeginPasskeyLogin(); !errors.Is(err, ErrNoPasskeys) {
		t.Errorf("got %v", err)
	}
	s.SetOrigin("panel.example.com", "https://panel.example.com:8443")
	if _, options, err := s.BeginPasskeyLogin(); err != nil || options == nil {
		t.Errorf("got %v, %v", options, err)
	}
}

func TestManyGuessesAtOnceAreLimited(t *testing.T) {
	l := newLimiter(time.Hour, 8, 200)
	now := time.Now()
	var passed atomic.Int32
	var group sync.WaitGroup
	for range 100 {
		group.Go(func() {
			if l.begin(address, now) {
				passed.Add(1)
			}
		})
	}
	group.Wait()
	if passed.Load() != 8 {
		t.Errorf("%d guesses passed at once", passed.Load())
	}
	l.forgive(address, now)
	if !l.begin(address, now) || l.begin(address, now) {
		t.Error("a correct attempt must free exactly one place")
	}
}

func TestChangeUsername(t *testing.T) {
	s, _ := service(t)
	ctx := t.Context()
	if err := s.ChangeUsername(ctx, address, "wrong", "another"); !errors.Is(err, ErrWrong) {
		t.Errorf("without the password: %v", err)
	}
	for _, bad := range []string{"ab", "with space", strings.Repeat("x", 41), "line\nbreak"} {
		if err := s.ChangeUsername(ctx, address, password, bad); !errors.Is(err, ErrUsername) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	if err := s.ChangeUsername(ctx, address, password, "another"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SignIn(ctx, address, name, password); !errors.Is(err, ErrWrong) {
		t.Errorf("the old name still works: %v", err)
	}
	if _, err := s.SignIn(ctx, address, "another", password); err != nil {
		t.Error(err)
	}
}
