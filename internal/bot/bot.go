// Package bot lets the owner care for the server from Telegram, and tells them what goes wrong.
// It listens only to the admins that the panel has linked, and only in private chats.
package bot

import (
	"context"
	"crypto/subtle"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/core"
	"github.com/kazempour-dev/rozaneh/internal/secret"
	"github.com/kazempour-dev/rozaneh/internal/telegram"
)

// ErrOff is returned when there is no bot yet.
var ErrOff = errors.New("connect a bot first")

const invitationLife = 15 * time.Minute

// Bot is the bot of this server. It rests until the panel gives it a token.
type Bot struct {
	core *core.Core
	// dir is the folder whose disk is watched, and latest returns a newer version, if one is known.
	dir    string
	latest func() string
	now    func() time.Time

	mu         sync.Mutex
	problem    error
	invitation string
	until      time.Time
	// changed is closed when the token changes.
	changed chan struct{}

	// waiting holds the plan for which an admin is about to write a nickname. Only serve uses it.
	waiting map[int64]string
}

// New returns the bot of a server.
func New(c *core.Core, dir string, latest func() string) *Bot {
	return &Bot{core: c, dir: dir, latest: latest, now: time.Now, changed: make(chan struct{}), waiting: map[int64]string{}}
}

func (b *Bot) client(token string) telegram.Client {
	return telegram.Client{Base: b.core.Config.Telegram, Token: token}
}

// Connect checks a token and starts the bot.
func (b *Bot) Connect(ctx context.Context, token, language string) error {
	client := b.client(token)
	me, err := client.Me(ctx)
	if err != nil {
		return err
	}
	if err := client.Listen(ctx); err != nil {
		return err
	}
	err = b.core.SetBot(ctx, func(s *core.Bot) {
		if s.Token == "" {
			s.Alerts = true
		}
		if s.Name != me.Username {
			s.Admins = nil
		}
		s.Token, s.Name, s.Language = token, me.Username, language
	})
	b.restart()
	return err
}

// Disconnect forgets the token and the admins.
func (b *Bot) Disconnect(ctx context.Context) error {
	err := b.core.SetBot(ctx, func(s *core.Bot) { *s = core.Bot{} })
	b.restart()
	return err
}

func (b *Bot) restart() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.problem, b.invitation = nil, ""
	close(b.changed)
	b.changed = make(chan struct{})
}

// Problem is why the bot cannot talk to Telegram now.
func (b *Bot) Problem() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.problem
}

func (b *Bot) report(err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.problem = err
}

// Invite returns a link that makes one person an admin, and when it ends.
func (b *Bot) Invite() (link string, until time.Time, err error) {
	s := b.core.State().Bot
	if s.Token == "" {
		return "", until, ErrOff
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.invitation, b.until = secret.Token(24), b.now().Add(invitationLife)
	return "https://t.me/" + s.Name + "?start=" + b.invitation, b.until, nil
}

// admit checks a code, and spends it when it is right.
func (b *Bot) admit(code string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	right := b.invitation != "" && b.now().Before(b.until) && subtle.ConstantTimeCompare([]byte(code), []byte(b.invitation)) == 1
	if right {
		b.invitation = ""
	}
	return right
}

// Run talks to Telegram until the context ends.
func (b *Bot) Run(ctx context.Context) {
	for ctx.Err() == nil {
		b.mu.Lock()
		changed := b.changed
		b.mu.Unlock()
		during, stop := context.WithCancel(ctx)
		var wait sync.WaitGroup
		if token := b.core.State().Bot.Token; token != "" {
			wait.Go(func() { b.serve(during, b.client(token)) })
			wait.Go(func() { b.watch(during) })
		}
		select {
		case <-changed:
		case <-ctx.Done():
		}
		stop()
		wait.Wait()
	}
}

const pauseAfterError = 15 * time.Second

func (b *Bot) serve(ctx context.Context, client telegram.Client) {
	last := int64(-1)
	for ctx.Err() == nil {
		updates, err := client.Updates(ctx, last)
		if ctx.Err() != nil {
			return
		}
		b.report(err)
		if err != nil {
			pause(ctx, pauseAfterError)
			continue
		}
		for _, u := range updates {
			last = u.ID
			b.handle(ctx, client, u)
		}
	}
}

func pause(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

// tell writes to every admin. It returns the first failure.
func (b *Bot) tell(send func(client telegram.Client, chat int64, s speech) error) error {
	state := b.core.State().Bot
	if state.Token == "" {
		return nil
	}
	var failure error
	for _, a := range state.Admins {
		failure = errors.Join(failure, send(b.client(state.Token), a.ID, speech(state.Language)))
	}
	return failure
}

func (b *Bot) say(ctx context.Context, key string, values ...string) {
	b.sayIn(ctx, key, func(speech) []string { return values })
}

// sayIn is for values that depend on the language.
func (b *Bot) sayIn(ctx context.Context, key string, values func(speech) []string) {
	_ = b.tell(func(client telegram.Client, chat int64, s speech) error {
		return client.Send(ctx, chat, s.t(key, values(s)...), nil)
	})
}

// SignedIn warns the admins that somebody has entered the panel.
func (b *Bot) SignedIn() {
	if b.core.State().Bot.Alerts {
		go b.say(context.Background(), "alert.signIn")
	}
}

// SendBackup brings an encrypted backup out of the server.
func (b *Bot) SendBackup(ctx context.Context, path string) error {
	state := b.core.State().Bot
	if !state.Backups || len(state.Admins) == 0 {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	err = b.tell(func(client telegram.Client, chat int64, s speech) error {
		return client.Document(ctx, chat, filepath.Base(path), data, s.t("backup"))
	})
	switch {
	case errors.Is(err, telegram.ErrTooLarge):
		b.say(ctx, "backup.large")
	case err != nil:
		b.say(ctx, "backup.failed")
	default:
		err = b.core.SetBot(ctx, func(s *core.Bot) { s.SentAt = b.now().UTC() })
	}
	return err
}

func (b *Bot) admin(id int64) (core.BotAdmin, bool) {
	admins := b.core.State().Bot.Admins
	i := slices.IndexFunc(admins, func(a core.BotAdmin) bool { return a.ID == id })
	if i < 0 {
		return core.BotAdmin{}, false
	}
	return admins[i], true
}
