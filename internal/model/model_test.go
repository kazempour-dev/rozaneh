package model

import (
	"errors"
	"testing"
	"time"
)

func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 12, 0, 0, 0, time.UTC) }

func TestStateAt(t *testing.T) {
	now := day(2027, 1, 10)
	tests := map[string]struct {
		user User
		want State
	}{
		"no limits":                      {User{}, Active},
		"before expiry":                  {User{ExpiresAt: now.Add(time.Second)}, Active},
		"at expiry":                      {User{ExpiresAt: now}, Expired},
		"quota left":                     {User{QuotaBytes: 10, UsedBytes: 9}, Active},
		"quota used":                     {User{QuotaBytes: 10, UsedBytes: 10}, Exhausted},
		"pause wins over expiry":         {User{Paused: true, ExpiresAt: now}, Paused},
		"no quota means traffic is free": {User{UsedBytes: 1 << 40}, Active},
	}
	for name, tt := range tests {
		if got := tt.user.StateAt(now); got != tt.want {
			t.Errorf("%s: got %s, want %s", name, got, tt.want)
		}
	}
}

func TestRollPeriod(t *testing.T) {
	tests := map[string]struct {
		period     Period
		start, now time.Time
		want       time.Time
		used       int64
	}{
		"once never resets":           {Once, day(2027, 1, 1), day(2028, 1, 1), day(2027, 1, 1), 5},
		"day not over":                {Daily, day(2027, 1, 1), day(2027, 1, 2).Add(-1), day(2027, 1, 1), 5},
		"several days at once":        {Daily, day(2027, 1, 1), day(2027, 1, 5).Add(time.Hour), day(2027, 1, 5), 0},
		"week":                        {Weekly, day(2027, 1, 1), day(2027, 1, 8), day(2027, 1, 8), 0},
		"month ends early, not later": {Monthly, day(2027, 1, 31), day(2027, 2, 28), day(2027, 2, 28), 0},
	}
	for name, tt := range tests {
		u := User{Period: tt.period, PeriodStart: tt.start, UsedBytes: 5}
		u.RollPeriod(tt.now)
		if !u.PeriodStart.Equal(tt.want) || u.UsedBytes != tt.used {
			t.Errorf("%s: start %s used %d", name, u.PeriodStart, u.UsedBytes)
		}
	}
}

func TestOffers(t *testing.T) {
	everyday := BuiltinBundles()[0]
	if !(User{}).Offers(everyday, Reality) || (User{}).Offers(everyday, OpenVPN) {
		t.Error("the bundle decides when nothing is chosen by hand")
	}
	byHand := User{Services: []ServiceID{OpenVPN}}
	if byHand.Offers(everyday, Reality) || !byHand.Offers(everyday, OpenVPN) {
		t.Error("services chosen by hand replace the bundle")
	}
}

func TestValidate(t *testing.T) {
	valid := User{Nickname: "کاربر ۱", Devices: 2, Period: Monthly}
	if err := valid.Validate(); err != nil {
		t.Fatal(err)
	}
	tests := map[string]struct {
		change func(*User)
		want   error
	}{
		"empty name":     {func(u *User) { u.Nickname = "  " }, ErrNickname},
		"line break":     {func(u *User) { u.Nickname = "a\nb" }, ErrNickname},
		"text direction": {func(u *User) { u.Nickname = "a\u202eb" }, ErrNickname},
		"negative quota": {func(u *User) { u.QuotaBytes = -1 }, ErrQuota},
		"no device":      {func(u *User) { u.Devices = 0 }, ErrDevices},
		"period":         {func(u *User) { u.Period = "yearly" }, ErrPeriod},
		"service":        {func(u *User) { u.Services = []ServiceID{"x"} }, ErrService},
	}
	for name, tt := range tests {
		u := valid
		tt.change(&u)
		if err := u.Validate(); !errors.Is(err, tt.want) {
			t.Errorf("%s: got %v, want %v", name, err, tt.want)
		}
	}
}
