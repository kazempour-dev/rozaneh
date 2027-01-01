package store

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/kazempour-dev/rozaneh/internal/model"
	"github.com/kazempour-dev/rozaneh/internal/secret"
)

const userColumns = `id, nickname, alias, bundle_id, services, quota, period, period_start, used, total,
	devices, expires_at, paused, created_at, slot, secrets`

// sealedUser is what the column "secrets" holds. New properties of users go here,
// because a new column would make older backups useless.
type sealedUser struct {
	model.Credentials
	Direct bool `json:"direct,omitempty"`
	Lasts  int  `json:"lasts,omitempty"`
}

func (s *Store) seal(u model.User) (string, error) {
	return s.box.Seal("users/"+u.ID, sealedUser{u.Credentials, u.Direct, u.Lasts})
}

func (s *Store) readUser(r scanner) (model.User, error) {
	var u model.User
	var services, sealed string
	var start, expires, paused, created int64
	if err := r.Scan(&u.ID, &u.Nickname, &u.Alias, &u.BundleID, &services, &u.QuotaBytes, &u.Period, &start, &u.UsedBytes,
		&u.TotalBytes, &u.Devices, &expires, &paused, &created, &u.Slot, &sealed); err != nil {
		return u, err
	}
	u.PeriodStart, u.ExpiresAt, u.CreatedAt, u.Paused = moment(start), moment(expires), moment(created), paused != 0
	var private sealedUser
	err := errors.Join(json.Unmarshal([]byte(services), &u.Services), s.box.Open("users/"+u.ID, sealed, &private))
	u.Credentials, u.Direct, u.Lasts = private.Credentials, private.Direct, private.Lasts
	return u, err
}

// Users returns all users, newest first.
func (s *Store) Users(ctx context.Context) ([]model.User, error) {
	return list(ctx, s, s.readUser, "SELECT "+userColumns+" FROM users ORDER BY created_at DESC, slot DESC")
}

// User returns one user.
func (s *Store) User(ctx context.Context, id string) (model.User, error) {
	return one(ctx, s, s.readUser, "SELECT "+userColumns+" FROM users WHERE id = ?", id)
}

// UserByLink returns the user of a connect page.
func (s *Store) UserByLink(ctx context.Context, token string) (model.User, error) {
	return one(ctx, s, s.readUser, "SELECT "+userColumns+" FROM users WHERE link_hash = ?", secret.Hash(token))
}

// AddUser stores a new user and gives it a free slot in the VPN networks.
func (s *Store) AddUser(ctx context.Context, u *model.User) error {
	sealed, err := s.seal(*u)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if s.postgres {
		if _, err := tx.ExecContext(ctx, "LOCK TABLE users IN EXCLUSIVE MODE"); err != nil {
			return err
		}
	}
	// The lowest free slot: 0, or one after a user without a neighbour.
	err = tx.QueryRowContext(ctx, `SELECT COALESCE(MIN(n), 0) FROM (
		SELECT 0 AS n UNION SELECT slot + 1 FROM users) free WHERE n NOT IN (SELECT slot FROM users)`).Scan(&u.Slot)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, s.q("INSERT INTO users ("+userColumns+", link_hash) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)"),
		u.ID, u.Nickname, u.Alias, u.BundleID, encode(u.Services), u.QuotaBytes, u.Period, stamp(u.PeriodStart), u.UsedBytes, u.TotalBytes,
		u.Devices, stamp(u.ExpiresAt), number(u.Paused), stamp(u.CreatedAt), u.Slot, sealed, secret.Hash(u.Credentials.LinkToken)); err != nil {
		return err
	}
	return tx.Commit()
}

// SaveUser writes everything but the traffic counters, which AddUsage owns.
func (s *Store) SaveUser(ctx context.Context, u model.User) error {
	sealed, err := s.seal(u)
	if err != nil {
		return err
	}
	return s.change(ctx, `UPDATE users SET nickname = ?, alias = ?, bundle_id = ?, services = ?, quota = ?, period = ?, devices = ?,
		expires_at = ?, paused = ?, secrets = ?, link_hash = ? WHERE id = ?`,
		u.Nickname, u.Alias, u.BundleID, encode(u.Services), u.QuotaBytes, u.Period, u.Devices, stamp(u.ExpiresAt), number(u.Paused),
		sealed, secret.Hash(u.Credentials.LinkToken), u.ID)
}

// SavePeriod starts a quota period with no traffic used.
func (s *Store) SavePeriod(ctx context.Context, u model.User) error {
	return s.change(ctx, "UPDATE users SET period_start = ?, used = 0 WHERE id = ?", stamp(u.PeriodStart), u.ID)
}

// AddUsage adds traffic to the counters of the user with this alias.
func (s *Store) AddUsage(ctx context.Context, alias string, bytes int64) error {
	return s.exec(ctx, "UPDATE users SET used = used + ?, total = total + ? WHERE alias = ?", bytes, bytes, alias)
}

// DeleteUser removes a user with everything known about them.
func (s *Store) DeleteUser(ctx context.Context, id string) error {
	return s.change(ctx, "DELETE FROM users WHERE id = ?", id)
}
