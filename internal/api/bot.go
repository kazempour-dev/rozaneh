package api

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/kazempour-dev/rozaneh/internal/core"
)

// Bot is the Telegram bot of the owner. It never shows the token.
type Bot struct {
	On bool `json:"on"`
	// Name is the username of the bot in Telegram.
	Name     string     `json:"name"`
	Language string     `json:"language"`
	Admins   []BotAdmin `json:"admins"`
	Alerts   bool       `json:"alerts"`
	Backups  bool       `json:"backups"`
	SentAt   *time.Time `json:"sentAt,omitempty"`
	// Problem is why the bot cannot work now.
	Problem *Problem `json:"problem,omitempty"`
}

// BotAdmin is somebody to whom the bot listens.
type BotAdmin struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// BotInvitation is a link that makes one person an admin of the bot.
type BotInvitation struct {
	Link      string    `json:"link"`
	QR        string    `json:"qr"`
	ExpiresAt time.Time `json:"expiresAt"`
}

type (
	connectBot struct {
		Body struct {
			Token    string `json:"token" minLength:"1" maxLength:"200"`
			Language string `json:"language" enum:"fa,en"`
		}
	}
	editBot struct {
		Body struct {
			Language string `json:"language" enum:"fa,en"`
			Alerts   bool   `json:"alerts"`
			Backups  bool   `json:"backups"`
		}
	}
)

func (a *API) botState() Bot {
	s := a.Core.State().Bot
	shown := Bot{On: s.Token != "", Name: s.Name, Language: s.Language, Admins: []BotAdmin{}, Alerts: s.Alerts, Backups: s.Backups}
	for _, x := range s.Admins {
		shown.Admins = append(shown.Admins, BotAdmin{strconv.FormatInt(x.ID, 10), x.Name})
	}
	if !s.SentAt.IsZero() {
		shown.SentAt = &s.SentAt
	}
	if err := a.Bot.Problem(); err != nil {
		shown.Problem = explain(err)
	}
	return shown
}

func (a *API) botOperations(h huma.API) {
	register(h, person, http.MethodGet, "/bot", "getBot", func(context.Context, *none) (*body[Bot], error) { return reply(a.botState(), nil) })
	register(h, person, http.MethodPut, "/bot", "connectBot", func(ctx context.Context, in *connectBot) (*none, error) {
		return a.done(ctx, "botOn", "", a.Bot.Connect(ctx, in.Body.Token, in.Body.Language))
	})
	register(h, person, http.MethodDelete, "/bot", "disconnectBot", func(ctx context.Context, _ *none) (*none, error) {
		return a.done(ctx, "botOff", "", a.Bot.Disconnect(ctx))
	})
	register(h, person, http.MethodPut, "/bot/settings", "editBot", func(ctx context.Context, in *editBot) (*none, error) {
		return a.done(ctx, "botEdit", "", a.Core.SetBot(ctx, func(s *core.Bot) {
			s.Language, s.Alerts, s.Backups = in.Body.Language, in.Body.Alerts, in.Body.Backups
		}))
	})
	register(h, person, http.MethodPost, "/bot/invitations", "inviteToBot", func(context.Context, *none) (*body[BotInvitation], error) {
		link, until, err := a.Bot.Invite()
		return reply(BotInvitation{Link: link, QR: qr(link), ExpiresAt: until}, err)
	})
	register(h, person, http.MethodDelete, "/bot/admins/{id}", "removeBotAdmin", func(ctx context.Context, in *ByID) (*none, error) {
		return a.done(ctx, "botAdminRemove", "", a.Core.SetBot(ctx, func(s *core.Bot) {
			s.Admins = slices.DeleteFunc(s.Admins, func(x core.BotAdmin) bool { return strconv.FormatInt(x.ID, 10) == in.ID })
		}))
	})
}
