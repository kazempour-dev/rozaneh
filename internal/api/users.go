package api

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/kazempour-dev/rozaneh/internal/connect"
	"github.com/kazempour-dev/rozaneh/internal/core"
	"github.com/kazempour-dev/rozaneh/internal/device"
	"github.com/kazempour-dev/rozaneh/internal/links"
	"github.com/kazempour-dev/rozaneh/internal/model"
)

// User is what the panel shows about a user. It holds no secret.
type User struct {
	ID       string            `json:"id"`
	Nickname string            `json:"nickname"`
	Bundle   string            `json:"bundle"`
	Services []model.ServiceID `json:"services"`
	Quota    int64             `json:"quota"`
	Period   model.Period      `json:"period"`
	Used     int64             `json:"used"`
	Total    int64             `json:"total"`
	Devices  int               `json:"devices"`
	// Connected is how many devices are connected now.
	Connected int `json:"connected"`
	// Relayed is how many of them come through a server in Iran.
	Relayed int `json:"relayed"`
	// Online describes each of them.
	Online []device.Online `json:"online"`
	// SeenAt is when the user was last connected, to the minute. It is missing for who never was, or only before version 0.4.0.
	SeenAt *time.Time `json:"seenAt,omitempty"`
	// Crowded is true while the user is held back for having too many devices.
	Crowded bool `json:"crowded"`
	// Direct users get links straight to the server abroad, next to those through Iran.
	Direct bool `json:"direct"`
	// Username is for apps that ask for one, such as those of OpenConnect.
	Username  string     `json:"username"`
	ExpiresAt *time.Time `json:"expiresAt,omitempty"`
	// Lasts is how many days begin with the first connection, while the user has not connected yet.
	Lasts     int         `json:"lasts,omitempty"`
	CreatedAt time.Time   `json:"createdAt"`
	State     model.State `json:"state" enum:"active,paused,expired,exhausted"`
}

// NewUser is one of several users that were made at once.
type NewUser struct {
	ID       string `json:"id"`
	Nickname string `json:"nickname"`
	// Page is the personal page.
	Page string `json:"page"`
}

// UserLinks are the ways of one user, for the administrator to pass on.
type UserLinks struct {
	// Page is the personal page, and QR its code.
	Page     string          `json:"page"`
	QR       string          `json:"qr"`
	Profiles []links.Profile `json:"profiles"`
	// Telegram are the links for the Telegram app alone, one for each server.
	Telegram []TelegramLink `json:"telegram"`
}

// TelegramLink opens the proxy in the Telegram app.
type TelegramLink struct {
	Name string `json:"name"`
	Link string `json:"link"`
	QR   string `json:"qr"`
}

type userInput struct {
	Nickname string            `json:"nickname" maxLength:"200"`
	Bundle   string            `json:"bundle" maxLength:"40"`
	Services []model.ServiceID `json:"services" maxItems:"20"`
	Quota    int64             `json:"quota"`
	Period   model.Period      `json:"period" enum:"once,daily,weekly,monthly"`
	Devices  int               `json:"devices"`
	Direct   bool              `json:"direct,omitempty"`
	// Username and Password are left out to keep them, or to get random ones.
	Username string `json:"username,omitempty" maxLength:"32"`
	Password string `json:"password,omitempty" maxLength:"64"`
	// ExpiresAt is left out for a user without an end.
	ExpiresAt *time.Time `json:"expiresAt,omitempty"`
	// Lasts is how many days begin with the first connection. It takes the place of ExpiresAt.
	Lasts int `json:"lasts,omitempty"`
}

func (in userInput) core() core.UserInput {
	u := core.UserInput{Nickname: in.Nickname, BundleID: in.Bundle, Services: in.Services, Quota: in.Quota, Period: in.Period, Devices: in.Devices, Direct: in.Direct, Username: in.Username, Password: in.Password, Lasts: in.Lasts}
	if in.ExpiresAt != nil {
		u.Expires = in.ExpiresAt.UTC()
	}
	return u
}

func (a *API) show(u model.User) User {
	return a.look()(u)
}

// look takes one look at who is connected, for any number of users.
func (a *API) look() func(model.User) User {
	connected, blocked := a.Core.Devices()
	seen := a.Core.LastSeen()
	return func(u model.User) User { return describe(u, connected[u.Alias], blocked[u.Alias], seen[u.ID]) }
}

func describe(u model.User, now core.Connected, crowded bool, seen time.Time) User {
	shown := User{
		ID: u.ID, Nickname: u.Nickname, Bundle: u.BundleID, Services: u.Services, Quota: u.QuotaBytes, Period: u.Period, Used: u.UsedBytes,
		Total: u.TotalBytes, Devices: u.Devices, Connected: now.Devices, Relayed: now.Relayed, Crowded: crowded, Direct: u.Direct, Username: u.Alias, CreatedAt: u.CreatedAt, State: u.StateAt(time.Now()),
	}
	shown.Lasts = u.Lasts
	if shown.Online = now.List; shown.Online == nil {
		shown.Online = []device.Online{}
	}
	if !seen.IsZero() {
		shown.SeenAt = &seen
	}
	if shown.Services == nil {
		shown.Services = []model.ServiceID{}
	}
	if !u.ExpiresAt.IsZero() {
		shown.ExpiresAt = &u.ExpiresAt
	}
	return shown
}

type (
	inputUser struct{ Body userInput }
	editUser  struct {
		ByID
		Body userInput
	}
	actOnUsers struct {
		Body struct {
			Action core.Action `json:"action" enum:"pause,resume,renew,reset,revoke,delete,move"`
			IDs    []string    `json:"ids" minItems:"1" maxItems:"5000"`
			Days   int         `json:"days,omitempty"`
			Bundle string      `json:"bundle,omitempty"`
		}
	}
	inputBundle struct{ Body model.Bundle }
	inputPlans  struct {
		Body []model.Plan `maxItems:"100"`
	}
	inputBatch struct {
		Body struct {
			User userInput `json:"user"`
			// Count is how many users are made. Their names end in a number.
			Count int `json:"count"`
		}
	}
)

func (a *API) userOperations(h huma.API) {
	register(h, read, http.MethodGet, "/users", "listUsers", func(ctx context.Context, _ *none) (*body[[]User], error) {
		list, err := a.Core.Store.Users(ctx)
		shown, show := make([]User, len(list)), a.look()
		for i, u := range list {
			shown[i] = show(u)
		}
		return reply(shown, err)
	})
	register(h, read, http.MethodGet, "/users/{id}", "getUser", func(ctx context.Context, in *ByID) (*body[User], error) {
		u, err := a.Core.Store.User(ctx, in.ID)
		return reply(a.show(u), err)
	})
	register(h, users, http.MethodPost, "/users", "addUser", func(ctx context.Context, in *inputUser) (*body[User], error) {
		u, err := a.Core.AddUser(ctx, in.Body.core())
		if u.CreatedAt.IsZero() || (err != nil && a.missing(ctx, u.ID)) {
			return nil, err
		}
		// The user exists even when a service has a problem; the overview shows it.
		a.audit(ctx, "userAdd", u.ID)
		return reply(a.show(u), nil)
	})
	register(h, users, http.MethodPost, "/users/batch", "addUsers", func(ctx context.Context, in *inputBatch) (*body[[]NewUser], error) {
		added, err := a.Core.AddUsers(ctx, in.Body.User.core(), in.Body.Count)
		if len(added) == 0 {
			return nil, err
		}
		list := make([]NewUser, len(added))
		for i, u := range added {
			a.audit(ctx, "userAdd", u.ID)
			list[i] = NewUser{u.ID, u.Nickname, a.Core.PageAddress(u)}
		}
		return reply(list, nil)
	})
	register(h, users, http.MethodPut, "/users/{id}", "editUser", func(ctx context.Context, in *editUser) (*none, error) {
		return a.done(ctx, "userEdit", in.ID, a.Core.EditUser(ctx, in.ID, in.Body.core()))
	})
	register(h, users, http.MethodPost, "/users/actions", "actOnUsers", func(ctx context.Context, in *actOnUsers) (*none, error) {
		b := in.Body
		if err := a.Core.Act(ctx, b.Action, b.IDs, b.Days, b.Bundle); err != nil {
			return nil, err
		}
		for _, id := range b.IDs {
			a.audit(ctx, "user."+string(b.Action), id)
		}
		return &none{}, nil
	})
	register(h, users, http.MethodGet, "/users/{id}/links", "getUserLinks", func(ctx context.Context, in *ByID) (*body[UserLinks], error) {
		u, err := a.Core.Store.User(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		profiles, err := a.Core.Profiles(ctx, u)
		page := a.Core.PageAddress(u)
		result := UserLinks{Page: page, QR: qr(page), Profiles: []links.Profile{}, Telegram: []TelegramLink{}}
		for _, p := range profiles {
			if p.Service == model.Telegram {
				result.Telegram = append(result.Telegram, TelegramLink{Name: p.Name, Link: p.Text, QR: qr(p.Text)})
			} else {
				result.Profiles = append(result.Profiles, p)
			}
		}
		return reply(result, err)
	})
	register(h, read, http.MethodGet, "/bundles", "listBundles", func(ctx context.Context, _ *none) (*body[[]model.Bundle], error) {
		return reply(a.Core.Store.Bundles(ctx))
	})
	register(h, admin, http.MethodPut, "/bundles", "saveBundle", func(ctx context.Context, in *inputBundle) (*body[model.Bundle], error) {
		b, err := a.Core.SaveBundle(ctx, in.Body)
		if err == nil {
			a.audit(ctx, "bundleSave", b.Name)
		}
		return reply(b, err)
	})
	register(h, admin, http.MethodDelete, "/bundles/{id}", "removeBundle", func(ctx context.Context, in *ByID) (*none, error) {
		return a.done(ctx, "bundleRemove", "", a.Core.DeleteBundle(ctx, in.ID))
	})
	register(h, read, http.MethodGet, "/plans", "listPlans", func(context.Context, *none) (*body[[]model.Plan], error) {
		return reply(a.Core.State().Plans, nil)
	})
	register(h, admin, http.MethodPut, "/plans", "savePlans", func(ctx context.Context, in *inputPlans) (*none, error) {
		return a.done(ctx, "plans", "", a.Core.SavePlans(ctx, in.Body))
	})
	register(h, read, http.MethodGet, "/apps", "listApps", func(context.Context, *none) (*body[[]connect.App], error) {
		return reply(connect.Apps(), nil)
	})
}

func (a *API) missing(ctx context.Context, id string) bool {
	_, err := a.Core.Store.User(ctx, id)
	return err != nil
}

// setUpAnswers are the three questions of the first run.
type setUpAnswers struct {
	Body struct {
		Audience core.Audience `json:"audience" enum:"family,group"`
	}
}

const gigabyte = int64(1) << 30

// firstUser gives a new server its first link.
func (a *API) firstUser(ctx context.Context, audience core.Audience) (model.User, error) {
	existing, err := a.Core.Store.Users(ctx)
	if err != nil {
		return model.User{}, err
	}
	if len(existing) > 0 {
		return slices.MinFunc(existing, func(x, y model.User) int { return x.CreatedAt.Compare(y.CreatedAt) }), nil
	}
	in := core.UserInput{Nickname: "1", BundleID: "everyday", Period: model.Monthly, Devices: 3}
	if audience == core.Group {
		in.Quota, in.Expires, in.Devices = 50*gigabyte, time.Now().UTC().AddDate(0, 0, 30), 2
	}
	u, err := a.Core.AddUser(ctx, in)
	if err != nil {
		return u, fmt.Errorf("create the first user: %w", err)
	}
	return u, nil
}
