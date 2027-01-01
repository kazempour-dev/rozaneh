package core

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/kazempour-dev/rozaneh/internal/driver/awg"
	"github.com/kazempour-dev/rozaneh/internal/model"
	"github.com/kazempour-dev/rozaneh/internal/secret"
)

// ErrBundle is returned for a bundle that does not exist or is in use.
var ErrBundle = errors.New("this bundle does not exist, or users or plans still have it")

// UserInput is what an administrator enters.
type UserInput struct {
	Nickname string
	BundleID string
	Services []model.ServiceID
	Quota    int64
	Period   model.Period
	Devices  int
	// Direct adds links straight to the server abroad.
	Direct bool
	// Username and Password are empty to keep them, or to make random ones for a new user.
	Username, Password string
	// Expires is zero for a user without an end.
	Expires time.Time
	// Lasts is how many days the user gets from the first connection on, instead of Expires.
	Lasts int
}

func (in UserInput) apply(u *model.User) {
	u.Nickname, u.BundleID, u.Services = in.Nickname, in.BundleID, in.Services
	u.Direct = in.Direct
	u.QuotaBytes, u.Period, u.Devices, u.ExpiresAt = in.Quota, in.Period, in.Devices, in.Expires
	u.Lasts = in.Lasts
}

func newCredentials() model.Credentials {
	private, public := awg.NewKeys()
	return model.Credentials{
		UUID: uuid.NewString(), Password: secret.Token(18), AWGPrivateKey: private, AWGPublicKey: public, LinkToken: secret.Token(18),
	}
}

func (c *Core) checkBundle(ctx context.Context, id string) error {
	bundles, err := c.bundles(ctx)
	if err != nil {
		return err
	}
	if _, ok := bundles[id]; !ok {
		return ErrBundle
	}
	return nil
}

// AddUser creates a user with one identity for all services.
func (c *Core) AddUser(ctx context.Context, in UserInput) (model.User, error) {
	u, err := c.newUser(ctx, in, newCredentials())
	if err != nil {
		return u, err
	}
	return u, c.Sync(ctx)
}

// MaxBatch is how many users can be made at once.
const MaxBatch = 100

// ErrBatch is returned when several users cannot be made at once.
var ErrBatch = errors.New("one to 100 users can be made at once, and each needs its own login")

// AddUsers creates several users with the same limits. Their names end in a number.
// It returns those that exist, also when a service did not follow.
func (c *Core) AddUsers(ctx context.Context, in UserInput, n int) ([]model.User, error) {
	if n < 1 || n > MaxBatch || in.Username != "" || in.Password != "" {
		return nil, ErrBatch
	}
	users := make([]model.User, 0, n)
	name := in.Nickname
	for i := range n {
		in.Nickname = name + " " + strconv.Itoa(i+1)
		u, err := c.newUser(ctx, in, newCredentials())
		if err != nil {
			return users, errors.Join(err, c.Sync(ctx))
		}
		users = append(users, u)
	}
	return users, c.Sync(ctx)
}

func (c *Core) newUser(ctx context.Context, in UserInput, credentials model.Credentials) (model.User, error) {
	now := c.now().UTC()
	u := model.User{ID: secret.Word(12), Alias: secret.Word(10), CreatedAt: now, PeriodStart: now, Credentials: credentials}
	in.apply(&u)
	if err := errors.Join(u.Validate(), c.checkBundle(ctx, u.BundleID), c.login(ctx, &u, in.Username, in.Password)); err != nil {
		return u, err
	}
	return u, c.Store.AddUser(ctx, &u)
}

// Imported is a user from another panel.
type Imported struct {
	UserInput
	UUID, Password string
	Used           int64
}

// Import adds users that keep the credential of their old panel.
func (c *Core) Import(ctx context.Context, list []Imported) (int, error) {
	existing, err := c.Store.Users(ctx)
	if err != nil {
		return 0, err
	}
	known := map[string]bool{}
	for _, u := range existing {
		known[u.Credentials.UUID], known[u.Credentials.Password] = true, true
	}
	added := 0
	for _, x := range list {
		credentials := newCredentials()
		if x.UUID != "" {
			credentials.UUID = x.UUID
		}
		if x.Password != "" {
			credentials.Password = x.Password
		}
		if known[credentials.UUID] || known[credentials.Password] {
			continue
		}
		known[credentials.UUID], known[credentials.Password] = true, true
		u, err := c.newUser(ctx, x.UserInput, credentials)
		if err != nil {
			return added, err
		}
		if x.Used > 0 {
			if err := c.Store.AddUsage(ctx, u.Alias, x.Used); err != nil {
				return added, err
			}
		}
		added++
	}
	return added, c.Sync(ctx)
}

// EditUser changes a user's limits.
func (c *Core) EditUser(ctx context.Context, id string, in UserInput) error {
	return c.changeUsers(ctx, []string{id}, func(u *model.User) error {
		in.apply(u)
		return errors.Join(u.Validate(), c.checkBundle(ctx, u.BundleID), c.login(ctx, u, in.Username, in.Password))
	})
}

func (c *Core) changeUsers(ctx context.Context, ids []string, edit func(*model.User) error) error {
	for _, id := range ids {
		u, err := c.Store.User(ctx, id)
		if err != nil {
			return err
		}
		if err := edit(&u); err != nil {
			return err
		}
		if err := c.Store.SaveUser(ctx, u); err != nil {
			return err
		}
	}
	return c.Sync(ctx)
}

// Action is something that can be done with several users at once.
type Action string

// The actions on users.
const (
	Pause     Action = "pause"
	Resume    Action = "resume"
	Renew     Action = "renew"
	ResetUsed Action = "reset"
	Revoke    Action = "revoke"
	Remove    Action = "delete"
	Move      Action = "move"
)

// ErrAction is returned for an unknown action.
var ErrAction = errors.New("unknown action")

// Act does one thing with several users. Days and bundle belong to Renew and Move.
func (c *Core) Act(ctx context.Context, action Action, ids []string, days int, bundle string) error {
	switch action {
	case Pause, Resume:
		return c.changeUsers(ctx, ids, func(u *model.User) error { u.Paused = action == Pause; return nil })
	case Renew:
		if days < 1 || days > model.MaxDays {
			return ErrAction
		}
		return c.renew(ctx, ids, days)
	case ResetUsed:
		return c.resetUsed(ctx, ids)
	case Revoke:
		return c.changeUsers(ctx, ids, func(u *model.User) error {
			u.Credentials, u.Alias = newCredentials(), secret.Word(10)
			return c.Store.Delete(ctx, cryptKeyDocument(u.ID))
		})
	case Move:
		if err := c.checkBundle(ctx, bundle); err != nil {
			return err
		}
		return c.changeUsers(ctx, ids, func(u *model.User) error { u.BundleID, u.Services = bundle, nil; return nil })
	case Remove:
		for _, id := range ids {
			if err := errors.Join(c.Store.DeleteUser(ctx, id), c.Store.Delete(ctx, cryptKeyDocument(id))); err != nil {
				return err
			}
		}
		return c.Sync(ctx)
	}
	return ErrAction
}

// renew extends the time from today, from the end when it lies ahead, or from the first
// connection when that is still to come. It starts the quota again.
func (c *Core) renew(ctx context.Context, ids []string, days int) error {
	now := c.now().UTC()
	err := c.changeUsers(ctx, ids, func(u *model.User) error {
		u.Paused = false
		if u.Lasts > 0 {
			u.Lasts = min(u.Lasts+days, model.MaxDays)
			return nil
		}
		from := now
		if u.ExpiresAt.After(now) {
			from = u.ExpiresAt
		}
		u.ExpiresAt = from.AddDate(0, 0, days)
		return nil
	})
	return errors.Join(err, c.resetUsed(ctx, ids))
}

func (c *Core) resetUsed(ctx context.Context, ids []string) error {
	for _, id := range ids {
		if err := c.Store.SavePeriod(ctx, model.User{ID: id, PeriodStart: c.now().UTC()}); err != nil {
			return err
		}
	}
	return c.Sync(ctx)
}

// SaveBundle creates or changes a bundle and updates its users.
func (c *Core) SaveBundle(ctx context.Context, b model.Bundle) (model.Bundle, error) {
	bundles, err := c.bundles(ctx)
	if err != nil {
		return b, err
	}
	old, exists := bundles[b.ID]
	switch {
	case b.ID == "":
		b.ID = secret.Word(12)
	case !exists:
		return b, ErrBundle
	default:
		b.Builtin = old.Builtin
		if old.Builtin {
			b.Name = old.Name
		}
	}
	if err := (model.User{Nickname: b.Name, Devices: 1, Period: model.Once, Services: b.Services}).Validate(); err != nil {
		return b, err
	}
	if err := c.Store.SaveBundle(ctx, b); err != nil {
		return b, err
	}
	return b, c.Sync(ctx)
}

// DeleteBundle removes an own bundle that no user and no plan has.
func (c *Core) DeleteBundle(ctx context.Context, id string) error {
	users, err := c.Store.Users(ctx)
	if err != nil {
		return err
	}
	bundles, err := c.bundles(ctx)
	if err != nil {
		return err
	}
	used := slices.ContainsFunc(users, func(u model.User) bool { return u.BundleID == id }) ||
		slices.ContainsFunc(c.State().Plans, func(p model.Plan) bool { return p.Bundle == id })
	if b, ok := bundles[id]; !ok || b.Builtin || used {
		return ErrBundle
	}
	return c.Store.DeleteBundle(ctx, id)
}
