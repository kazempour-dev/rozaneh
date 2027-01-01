package auth

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"

	"github.com/kazempour-dev/rozaneh/internal/secret"
	"github.com/kazempour-dev/rozaneh/internal/store"
)

// Errors that the panel explains in words.
var (
	ErrWrong      = errors.New("the name, password or code is wrong")
	ErrTooMany    = errors.New("too many attempts; wait a few minutes")
	ErrSignedOut  = errors.New("sign in first")
	ErrNoPasskeys = errors.New("passkeys need a domain with a trusted certificate")
	ErrPassword   = errors.New("a password needs at least 12 characters")
)

const (
	accountName    = "admin"
	sessionTime    = 12 * time.Hour
	halfTime       = 5 * time.Minute
	recoveryCodes  = 10
	recoveryLength = 16
	minPassword    = 12
	maxPassword    = 256
)

// account is the administrator, as stored.
type account struct {
	Username string `json:"username"`
	Hash     string `json:"hash"`
	TOTP     string `json:"totp"`
	// PendingTOTP waits for the first correct code.
	PendingTOTP string `json:"pendingTotp"`
	// LastTOTP is the time step of the last accepted code, so that no code works twice.
	LastTOTP int64    `json:"lastTotp"`
	Recovery []string `json:"recovery"`
	Handle   []byte   `json:"handle"`
}

// Service signs administrators in and out.
type Service struct {
	store *store.Store
	limit *limiter
	now   func() time.Time

	mu         sync.Mutex
	domain     string
	origin     string
	ceremonies map[string]webauthn.SessionData
}

// New returns the service. Passkeys work only after SetOrigin.
func New(s *store.Store) *Service {
	return &Service{store: s, limit: newLimiter(15*time.Minute, 8, 200), now: time.Now, ceremonies: map[string]webauthn.SessionData{}}
}

// Login is the result of a successful step.
type Login struct {
	// Token is the value of the session cookie.
	Token string
	// NeedsCode is true when a one-time code must follow.
	NeedsCode bool
}

// CreateAdmin sets the name and password, and removes every other way to sign
// in. Installation and "rozaneh reset-admin" use it.
func (s *Service) CreateAdmin(ctx context.Context, username, password string) error {
	a := account{Username: username, Hash: HashPassword(password), Handle: []byte(secret.Token(32))}
	return errors.Join(
		s.store.Put(ctx, accountName, a),
		s.store.DeletePasskeys(ctx),
		s.store.DeleteSessions(ctx, ""),
	)
}

func (s *Service) account(ctx context.Context) (account, error) {
	var a account
	err := s.store.Get(ctx, accountName, &a)
	return a, err
}

// attempt runs a check under the rate limit.
func (s *Service) attempt(address string, check func() (bool, error)) error {
	began := s.now()
	if !s.limit.begin(address, began) {
		return ErrTooMany
	}
	ok, err := check()
	if err == nil && !ok {
		return ErrWrong
	}
	s.limit.forgive(address, began)
	return err
}

// SignIn checks name and password.
func (s *Service) SignIn(ctx context.Context, address, username, password string) (Login, error) {
	a, err := s.account(ctx)
	if err != nil {
		return Login{}, err
	}
	err = s.attempt(address, func() (bool, error) {
		// The hash is computed for a wrong name too, so that the time tells nothing.
		right := len(password) <= maxPassword && CheckPassword(a.Hash, password)
		return right && username == a.Username, nil
	})
	if err != nil {
		return Login{}, err
	}
	return s.open(ctx, a.TOTP == "")
}

func (s *Service) open(ctx context.Context, strong bool) (Login, error) {
	token, life := secret.Token(32), sessionTime
	if !strong {
		life = halfTime
	}
	now := s.now()
	err := s.store.AddSession(ctx, store.Session{Hash: secret.Hash(token), CreatedAt: now, ExpiresAt: now.Add(life), Strong: strong})
	return Login{Token: token, NeedsCode: !strong}, err
}

// SignInCode is the second step: a one-time code or a recovery code.
func (s *Service) SignInCode(ctx context.Context, address, token, code string) (Login, error) {
	half, err := s.store.Session(ctx, secret.Hash(token), s.now())
	if err != nil || half.Strong {
		return Login{}, ErrSignedOut
	}
	err = s.attempt(address, func() (bool, error) {
		s.mu.Lock()
		defer s.mu.Unlock()
		a, err := s.account(ctx)
		if err != nil {
			return false, err
		}
		if !a.takeTOTP(code, s.now()) && !a.takeRecovery(code) {
			return false, nil
		}
		return true, s.store.Put(ctx, accountName, a)
	})
	if err != nil {
		return Login{}, err
	}
	if err := s.store.DeleteSession(ctx, half.Hash); err != nil {
		return Login{}, err
	}
	return s.open(ctx, true)
}

// Recover signs in with the name and one recovery code, when the password, the
// phone or the passkey is lost.
func (s *Service) Recover(ctx context.Context, address, username, code string) (Login, error) {
	err := s.attempt(address, func() (bool, error) {
		s.mu.Lock()
		defer s.mu.Unlock()
		a, err := s.account(ctx)
		if err != nil {
			return false, err
		}
		if username != a.Username || !a.takeRecovery(code) {
			return false, nil
		}
		return true, s.store.Put(ctx, accountName, a)
	})
	if err != nil {
		return Login{}, err
	}
	return s.open(ctx, true)
}

func (a *account) takeTOTP(code string, now time.Time) bool {
	if a.TOTP == "" {
		return false
	}
	step, ok := matchTOTP(a.TOTP, code, now)
	if !ok || step <= a.LastTOTP {
		return false
	}
	a.LastTOTP = step
	return true
}

func matchTOTP(key, code string, now time.Time) (step int64, ok bool) {
	code = strings.ReplaceAll(code, " ", "")
	for _, shift := range []time.Duration{0, -30 * time.Second, 30 * time.Second} {
		at := now.Add(shift)
		valid, err := totp.ValidateCustom(code, key, at, totp.ValidateOpts{Period: 30, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1})
		if err == nil && valid {
			return at.Unix() / 30, true
		}
	}
	return 0, false
}

func (a *account) takeRecovery(code string) bool {
	hash := secret.Hash(strings.NewReplacer("-", "", " ", "").Replace(strings.ToLower(code)))
	i := slices.Index(a.Recovery, hash)
	if i < 0 {
		return false
	}
	a.Recovery = slices.Delete(a.Recovery, i, i+1)
	return true
}

// Check returns nil when the token belongs to a complete session.
func (s *Service) Check(ctx context.Context, token string) error {
	x, err := s.store.Session(ctx, secret.Hash(token), s.now())
	if err != nil || !x.Strong {
		return ErrSignedOut
	}
	return nil
}

// SignOut ends the session.
func (s *Service) SignOut(ctx context.Context, token string) error {
	return s.store.DeleteSession(ctx, secret.Hash(token))
}

// Security sums up the ways to sign in, for the settings page.
type Security struct {
	Username      string `json:"username"`
	TOTP          bool   `json:"totp"`
	RecoveryCodes int    `json:"recoveryCodes"`
	// PasskeysPossible is false without a domain and a trusted certificate.
	PasskeysPossible bool          `json:"passkeysPossible"`
	Passkeys         []PasskeyInfo `json:"passkeys"`
}

// PasskeyInfo describes a passkey without its secrets.
type PasskeyInfo struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"createdAt"`
	// Usable is false for passkeys that belong to an earlier domain.
	Usable bool `json:"usable"`
}

// Security returns the current ways to sign in.
func (s *Service) Security(ctx context.Context) (Security, error) {
	a, err := s.account(ctx)
	if err != nil {
		return Security{}, err
	}
	keys, err := s.passkeys(ctx)
	if err != nil {
		return Security{}, err
	}
	result := Security{
		Username: a.Username, TOTP: a.TOTP != "", RecoveryCodes: len(a.Recovery),
		PasskeysPossible: s.PasskeysPossible(), Passkeys: []PasskeyInfo{},
	}
	for _, k := range keys {
		result.Passkeys = append(result.Passkeys, PasskeyInfo{ID: k.ID, Name: k.Name, CreatedAt: k.CreatedAt, Usable: k.Domain == s.currentDomain()})
	}
	return result, nil
}

// ErrUsername is returned for a name that cannot be used.
var ErrUsername = errors.New("the name of the administrator has 3 to 40 characters without spaces")

// CheckAdmin reports whether a name and a password suit the administrator.
func CheckAdmin(username, password string) error {
	if err := checkUsername(username); err != nil {
		return err
	}
	return checkPassword(password)
}

func checkUsername(name string) error {
	n := utf8.RuneCountInString(name)
	if n < 3 || n > 40 || !utf8.ValidString(name) || strings.ContainsFunc(name, func(r rune) bool { return unicode.IsSpace(r) || !unicode.IsPrint(r) }) {
		return ErrUsername
	}
	return nil
}

func checkPassword(password string) error {
	if len(password) < minPassword || len(password) > maxPassword {
		return ErrPassword
	}
	return nil
}

// ChangeUsername gives the administrator another name. It needs the password.
func (s *Service) ChangeUsername(ctx context.Context, address, password, username string) error {
	if err := checkUsername(username); err != nil {
		return err
	}
	return s.edit(ctx, address, password, func(a *account) { a.Username = username })
}

// edit changes the account of somebody who knows the password.
func (s *Service) edit(ctx context.Context, address, password string, change func(*account)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, err := s.account(ctx)
	if err != nil {
		return err
	}
	if err := s.attempt(address, func() (bool, error) { return CheckPassword(a.Hash, password), nil }); err != nil {
		return err
	}
	change(&a)
	return s.store.Put(ctx, accountName, a)
}

// ChangePassword sets a new password and signs out everywhere else.
func (s *Service) ChangePassword(ctx context.Context, address, token, old, password string) error {
	if err := checkPassword(password); err != nil {
		return err
	}
	if err := s.edit(ctx, address, old, func(a *account) { a.Hash = HashPassword(password) }); err != nil {
		return err
	}
	return s.store.DeleteSessions(ctx, secret.Hash(token))
}

// BeginTOTP returns a new key for an authenticator app. It counts only after ConfirmTOTP.
func (s *Service) BeginTOTP(ctx context.Context) (key, uri string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, err := s.account(ctx)
	if err != nil {
		return "", "", err
	}
	// The issuer is neutral: the entry in the app should not name this project.
	k, err := totp.Generate(totp.GenerateOpts{Issuer: "Server", AccountName: a.Username})
	if err != nil {
		return "", "", err
	}
	a.PendingTOTP = k.Secret()
	return k.Secret(), k.URL(), s.store.Put(ctx, accountName, a)
}

// ConfirmTOTP switches one-time codes on after the first correct code, and
// returns fresh recovery codes.
func (s *Service) ConfirmTOTP(ctx context.Context, code string) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, err := s.account(ctx)
	if err != nil {
		return nil, err
	}
	step, ok := matchTOTP(a.PendingTOTP, code, s.now())
	if a.PendingTOTP == "" || !ok {
		return nil, ErrWrong
	}
	a.TOTP, a.PendingTOTP, a.LastTOTP = a.PendingTOTP, "", step
	return s.renewRecovery(ctx, &a)
}

// DisableTOTP switches one-time codes off.
func (s *Service) DisableTOTP(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, err := s.account(ctx)
	if err != nil {
		return err
	}
	a.TOTP, a.PendingTOTP = "", ""
	return s.store.Put(ctx, accountName, a)
}

// NewRecoveryCodes replaces all recovery codes.
func (s *Service) NewRecoveryCodes(ctx context.Context) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, err := s.account(ctx)
	if err != nil {
		return nil, err
	}
	return s.renewRecovery(ctx, &a)
}

func (s *Service) renewRecovery(ctx context.Context, a *account) ([]string, error) {
	codes := make([]string, recoveryCodes)
	a.Recovery = make([]string, recoveryCodes)
	for i := range codes {
		word := secret.Word(recoveryLength)
		a.Recovery[i] = secret.Hash(word)
		codes[i] = word[:4] + "-" + word[4:8] + "-" + word[8:12] + "-" + word[12:]
	}
	return codes, s.store.Put(ctx, accountName, *a)
}

type storedPasskey struct {
	store.Passkey
	passkeySecrets
}

type passkeySecrets struct {
	Domain     string              `json:"domain"`
	Credential webauthn.Credential `json:"credential"`
}

func (s *Service) passkeys(ctx context.Context) ([]storedPasskey, error) {
	rows, err := s.store.Passkeys(ctx)
	if err != nil {
		return nil, err
	}
	keys := make([]storedPasskey, len(rows))
	for i, row := range rows {
		keys[i].Passkey = row
		if err := json.Unmarshal(row.Secrets, &keys[i].passkeySecrets); err != nil {
			return nil, err
		}
	}
	return keys, nil
}
