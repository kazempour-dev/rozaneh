package model

import (
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Period says how often a user's quota starts again.
type Period string

// The quota periods.
const (
	Once    Period = "once"
	Daily   Period = "daily"
	Weekly  Period = "weekly"
	Monthly Period = "monthly"
)

// State tells why a user can or cannot connect now.
type State string

// The user states, as shown in the panel.
const (
	Active    State = "active"
	Paused    State = "paused"
	Expired   State = "expired"
	Exhausted State = "exhausted"
)

// Credentials are the secrets of one user, shared by all services.
type Credentials struct {
	UUID          string `json:"uuid"`
	Password      string `json:"password"`
	AWGPrivateKey string `json:"awgPrivateKey"`
	AWGPublicKey  string `json:"awgPublicKey"`
	LinkToken     string `json:"linkToken"`
}

// User is one person, or one household, who uses the server.
type User struct {
	ID       string
	Nickname string
	// Alias names the user for the cores and is the username in apps that ask for one. It is
	// random unless the owner has chosen it, and no nickname reaches the files of the cores.
	Alias    string
	BundleID string
	// Services overrides the bundle when it is not empty.
	Services    []ServiceID
	QuotaBytes  int64
	Period      Period
	PeriodStart time.Time
	UsedBytes   int64
	TotalBytes  int64
	Devices     int
	ExpiresAt   time.Time
	// Lasts is how many days the user gets from the first connection on. It is zero as soon as they run.
	Lasts  int
	Paused bool
	// Direct users get links straight to the server abroad, next to those through Iran.
	Direct    bool
	CreatedAt time.Time
	// Slot numbers the user inside the VPN networks. It is never shown.
	Slot        int
	Credentials Credentials
}

// StateAt tells whether the user can connect at the given moment.
func (u User) StateAt(now time.Time) State {
	switch {
	case u.Paused:
		return Paused
	case !u.ExpiresAt.IsZero() && !now.Before(u.ExpiresAt):
		return Expired
	case u.QuotaBytes > 0 && u.UsedBytes >= u.QuotaBytes:
		return Exhausted
	}
	return Active
}

// Begin starts the days of a user who has just connected for the first time. It reports whether the user changed.
func (u *User) Begin(now time.Time) bool {
	if u.Lasts == 0 {
		return false
	}
	u.ExpiresAt, u.Lasts = now.AddDate(0, 0, u.Lasts), 0
	return true
}

// Offers reports whether the user may use the service.
func (u User) Offers(bundle Bundle, id ServiceID) bool {
	if len(u.Services) > 0 {
		return slices.Contains(u.Services, id)
	}
	return bundle.Includes(id)
}

// Remaining returns the bytes left in this period, or -1 without a quota.
func (u User) Remaining() int64 {
	if u.QuotaBytes <= 0 {
		return -1
	}
	return max(0, u.QuotaBytes-u.UsedBytes)
}

// RollPeriod starts new quota periods that have begun by now. It reports
// whether the user changed.
func (u *User) RollPeriod(now time.Time) bool {
	changed := false
	for {
		next, ok := u.periodEnd()
		if !ok || now.Before(next) {
			return changed
		}
		u.PeriodStart = next
		u.UsedBytes = 0
		changed = true
	}
}

func (u User) periodEnd() (time.Time, bool) {
	switch u.Period {
	case Daily:
		return u.PeriodStart.AddDate(0, 0, 1), true
	case Weekly:
		return u.PeriodStart.AddDate(0, 0, 7), true
	case Monthly:
		return nextMonth(u.PeriodStart), true
	}
	return time.Time{}, false
}

// nextMonth stays within the following month: 31 January leads to the last day of February.
func nextMonth(t time.Time) time.Time {
	next := t.AddDate(0, 1, 0)
	if next.Day() != t.Day() {
		next = next.AddDate(0, 0, -next.Day())
	}
	return next
}

// Limits of what an administrator can enter.
const (
	MaxNickname = 40
	MaxDevices  = 50
	MaxQuota    = int64(1) << 50
	MaxDays     = 3650
)

// Errors of Validate. The panel translates them.
var (
	ErrNickname = errors.New("nickname must have 1 to 40 characters on one line")
	ErrQuota    = errors.New("quota is out of range")
	ErrDevices  = errors.New("device count must be between 1 and 50")
	ErrPeriod   = errors.New("unknown quota period")
	ErrService  = errors.New("unknown service")
	ErrDays     = errors.New("days must be between 0 and 3650, and begin only once")
)

// Validate checks everything that an administrator or an import can set.
func (u User) Validate() error {
	n := utf8.RuneCountInString(u.Nickname)
	if n == 0 || n > MaxNickname || strings.TrimSpace(u.Nickname) == "" ||
		!utf8.ValidString(u.Nickname) || strings.ContainsFunc(u.Nickname, isControl) {
		return ErrNickname
	}
	if u.QuotaBytes < 0 || u.QuotaBytes > MaxQuota {
		return ErrQuota
	}
	if u.Devices < 1 || u.Devices > MaxDevices {
		return ErrDevices
	}
	if !slices.Contains([]Period{Once, Daily, Weekly, Monthly}, u.Period) {
		return ErrPeriod
	}
	if u.Lasts < 0 || u.Lasts > MaxDays || (u.Lasts > 0 && !u.ExpiresAt.IsZero()) {
		return ErrDays
	}
	for _, id := range u.Services {
		if _, ok := FindService(id); !ok {
			return ErrService
		}
	}
	return nil
}

// OneLine reports whether a text that is shown to people has at most size characters on one line.
func OneLine(s string, size int) bool {
	return utf8.ValidString(s) && utf8.RuneCountInString(s) <= size && strings.TrimSpace(s) == s && !strings.ContainsFunc(s, isControl)
}

// isControl also covers marks that can reorder text on the screen.
func isControl(r rune) bool {
	return r < 0x20 || r == 0x7f || (r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069)
}
