package core

import (
	"context"
	"errors"
	"slices"
	"time"
)

// Bot is the Telegram bot of the owner. Without a token there is none.
type Bot struct {
	Token string
	// Name is the username of the bot, without the sign in front.
	Name     string
	Language string
	Admins   []BotAdmin
	// Alerts tells the admins what goes wrong, and Backups sends them every encrypted backup.
	Alerts, Backups bool
	// Told is the newest version that the admins have heard of.
	Told string
	// SentAt is when the last backup left the server.
	SentAt time.Time
}

// BotAdmin is somebody to whom the bot listens.
type BotAdmin struct {
	ID   int64
	Name string
}

const maxBotAdmins = 10

// ErrBotAdmins is returned when nobody else can become an admin of the bot.
var ErrBotAdmins = errors.New("a bot can have at most 10 admins")

// SetBot edits what is known about the bot.
func (c *Core) SetBot(ctx context.Context, edit func(*Bot)) error {
	return c.change(ctx, func(s *State) error { edit(&s.Bot); return nil })
}

// AddBotAdmin lets one more person use the bot.
func (c *Core) AddBotAdmin(ctx context.Context, a BotAdmin) error {
	return c.change(ctx, func(s *State) error {
		s.Bot.Admins = slices.DeleteFunc(s.Bot.Admins, func(old BotAdmin) bool { return old.ID == a.ID })
		if len(s.Bot.Admins) >= maxBotAdmins {
			return ErrBotAdmins
		}
		s.Bot.Admins = append(s.Bot.Admins, a)
		return nil
	})
}
