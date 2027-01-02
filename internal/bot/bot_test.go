package bot

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/agent"
	"github.com/kazempour-dev/rozaneh/internal/core"
	"github.com/kazempour-dev/rozaneh/internal/model"
	"github.com/kazempour-dev/rozaneh/internal/secret"
	"github.com/kazempour-dev/rozaneh/internal/store"
	"github.com/kazempour-dev/rozaneh/internal/telegram"
)

const (
	token    = "123:right"
	owner    = int64(7)
	stranger = int64(8)
)

// service plays Telegram: it hands out what people write, and keeps what the bot says.
type service struct {
	*httptest.Server
	t       *testing.T
	updates chan telegram.Update
	said    chan sent
	mu      sync.Mutex
	last    int64
	// refuse answers every upload of a file with this code.
	refuse int
}

type sent struct {
	method, text, file string
	chat               int64
	buttons            []telegram.Button
}

func newService(t *testing.T) *service {
	s := &service{t: t, updates: make(chan telegram.Update, 9), said: make(chan sent, 99)}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.Close)
	return s
}

func (s *service) serve(w http.ResponseWriter, r *http.Request) {
	reply := func(code int, result any) {
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": code == http.StatusOK, "error_code": code, "description": "no", "result": result})
	}
	method, ok := strings.CutPrefix(r.URL.Path, "/bot"+token+"/")
	if !ok {
		reply(http.StatusUnauthorized, nil)
		return
	}
	switch method {
	case "getMe":
		reply(http.StatusOK, telegram.Account{ID: 1, Username: "my_bot"})
	case "getUpdates":
		select {
		case u := <-s.updates:
			reply(http.StatusOK, []telegram.Update{u})
		case <-r.Context().Done():
		case <-time.After(50 * time.Millisecond):
			reply(http.StatusOK, []telegram.Update{})
		}
	case "sendPhoto", "sendDocument":
		if s.refuse != 0 {
			reply(s.refuse, nil)
			return
		}
		x := sent{method: method, text: r.FormValue("caption")}
		x.chat, _ = strconv.ParseInt(r.FormValue("chat_id"), 10, 64)
		for _, files := range r.MultipartForm.File {
			file, _ := files[0].Open()
			data, _ := io.ReadAll(file)
			x.file = files[0].Filename + " " + string(data)
		}
		s.said <- x
		reply(http.StatusOK, true)
	case "answerCallbackQuery", "deleteWebhook":
		reply(http.StatusOK, true)
	default:
		var in struct {
			Chat    int64           `json:"chat_id"`
			Text    string          `json:"text"`
			Preview map[string]bool `json:"link_preview_options"`
			Markup  *struct {
				Rows telegram.Keyboard `json:"inline_keyboard"`
			} `json:"reply_markup"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || !in.Preview["is_disabled"] {
			s.t.Errorf("%s lets Telegram open links: %v", method, err)
		}
		x := sent{method: method, text: in.Text, chat: in.Chat}
		if in.Markup != nil {
			for _, line := range in.Markup.Rows {
				x.buttons = append(x.buttons, line...)
			}
		}
		s.said <- x
		reply(http.StatusOK, true)
	}
}

func (s *service) update(edit func(*telegram.Update)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.last++
	u := telegram.Update{ID: s.last}
	edit(&u)
	s.updates <- u
}

func (s *service) write(from int64, text string) {
	s.update(func(u *telegram.Update) {
		u.Message = &telegram.Message{ID: 1, From: &telegram.Account{ID: from, FirstName: "Ali"}, Chat: telegram.Chat{ID: from, Type: "private"}, Text: text}
	})
}

func (s *service) tap(from int64, data string) {
	s.update(func(u *telegram.Update) {
		u.Press = &telegram.Press{ID: "x", From: telegram.Account{ID: from}, Data: data, Message: &telegram.Message{ID: 5, Chat: telegram.Chat{ID: from, Type: "private"}}}
	})
}

// hears waits for a message with this text and returns it.
func (s *service) hears(text string) sent {
	s.t.Helper()
	after := time.After(5 * time.Second)
	for {
		select {
		case x := <-s.said:
			if strings.Contains(x.text, text) {
				return x
			}
		case <-after:
			s.t.Fatalf("the bot did not say %q", text)
		}
	}
}

func (s *service) silent() {
	s.t.Helper()
	select {
	case x := <-s.said:
		s.t.Errorf("the bot said %q to %d", x.text, x.chat)
	case <-time.After(300 * time.Millisecond):
	}
}

func (x sent) offers(data string) bool {
	for _, b := range x.buttons {
		if b.Data == data {
			return true
		}
	}
	return false
}

func start(t *testing.T) (*Bot, *service) {
	t.Helper()
	box, err := secret.NewBox(secret.NewKey())
	must(t, err)
	s, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"), box)
	must(t, err)
	t.Cleanup(func() { s.Close() })
	telegram := newService(t)
	c, err := core.New(t.Context(), s, core.Config{Listen: 8443, Path: "/x/", Address: netip.MustParseAddr("203.0.113.10"), Telegram: telegram.URL}, agent.NewClient())
	must(t, err)
	b := New(c, t.TempDir(), func() string { return "9.0.0" })
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { b.Run(ctx); close(done) }()
	t.Cleanup(func() { stop(); <-done })
	return b, telegram
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// link makes the owner an admin.
func link(t *testing.T, b *Bot, s *service) {
	t.Helper()
	must(t, b.Connect(t.Context(), token, "en"))
	address, _, err := b.Invite()
	must(t, err)
	_, code, _ := strings.Cut(address, "?start=")
	s.write(owner, "/start "+code)
	s.hears("answers you from now on")
	s.hears("is ready")
}

func TestOnlyInvitedPeopleAreHeard(t *testing.T) {
	b, s := start(t)
	if err := b.Connect(t.Context(), "123:wrong", "en"); !errors.Is(err, telegram.ErrToken) || strings.Contains(err.Error(), "wrong") {
		t.Fatalf("a wrong token: %v", err)
	}
	if _, _, err := b.Invite(); !errors.Is(err, ErrOff) {
		t.Errorf("an invitation without a bot: %v", err)
	}
	must(t, b.Connect(t.Context(), token, "en"))
	address, _, err := b.Invite()
	must(t, err)
	name, code, _ := strings.Cut(address, "?start=")
	if name != "https://t.me/my_bot" {
		t.Errorf("the link leads to %s", name)
	}
	s.write(stranger, "/start")
	s.tap(stranger, "list:0")
	s.write(stranger, "hello")
	s.silent()
	s.write(stranger, "/start "+code[1:])
	s.hears("wrong or too old")
	s.write(owner, "/start "+code)
	s.hears("answers you from now on")
	s.write(stranger, "/start "+code)
	s.hears("wrong or too old")
	if admins := b.core.State().Bot.Admins; len(admins) != 1 || admins[0] != (core.BotAdmin{ID: owner, Name: "Ali"}) {
		t.Errorf("the admins are %v", admins)
	}

	_, _, err = b.Invite()
	must(t, err)
	b.now = func() time.Time { return time.Now().Add(time.Hour) }
	if b.admit(b.invitation) {
		t.Error("an old invitation works")
	}

	must(t, b.Disconnect(t.Context()))
	if state := b.core.State().Bot; state.Token != "" || len(state.Admins) != 0 {
		t.Errorf("something stays: %+v", state)
	}
}

func TestCareForUsers(t *testing.T) {
	b, s := start(t)
	link(t, b, s)
	ctx := t.Context()
	plan := b.core.State().Plans[0]

	s.tap(owner, "new")
	if x := s.hears("Choose the plan"); !x.offers("plan:"+plan.ID) || x.method != "editMessageText" {
		t.Errorf("the plans are missing: %+v", x)
	}
	s.tap(owner, "plan:"+plan.ID)
	s.hears("write a nickname")
	s.write(owner, strings.Repeat("x", 41))
	s.hears("not accepted")
	s.write(owner, "Poplar")
	made := s.hears("is ready")
	users, err := b.core.Store.Users(ctx)
	must(t, err)
	if len(users) != 1 || users[0].Lasts != plan.Days || users[0].QuotaBytes != plan.Quota {
		t.Fatalf("the user is %+v", users)
	}
	u := users[0]
	if made.method != "sendPhoto" || !strings.Contains(made.text, u.Credentials.LinkToken) || !strings.Contains(made.file, "PNG") {
		t.Errorf("the link came as %s: %s", made.method, made.text)
	}

	s.write(owner, "popl")
	if x := s.hears("Users with"); !x.offers("user:" + u.ID) {
		t.Errorf("the search found %+v", x.buttons)
	}
	s.tap(owner, "pause:"+u.ID)
	if x := s.hears("Paused"); !x.offers("resume:" + u.ID) {
		t.Errorf("a paused user offers %+v", x.buttons)
	}
	s.tap(owner, "telegram:"+u.ID)
	s.hears("has no Telegram proxy")
	s.tap(owner, "renew:"+u.ID)
	s.hears("60 days, from the first connection")

	s.tap(owner, "delete:"+u.ID)
	if x := s.hears("Are you sure"); !x.offers("sure:delete:" + u.ID) {
		t.Errorf("nobody can confirm: %+v", x.buttons)
	}
	if _, err := b.core.Store.User(ctx, u.ID); err != nil {
		t.Fatal("a user was deleted without a question")
	}
	s.tap(owner, "sure:delete:"+u.ID)
	s.hears("was deleted")
	s.tap(owner, "user:"+u.ID)
	s.hears("no longer exists")
	s.tap(owner, "status")
	s.hears("0 active of 0")

	log, err := b.core.Store.AuditLog(ctx, 50)
	must(t, err)
	if len(log) != 5 || log[0].Actor != "bot Ali" || log[0].Action != "user.delete" {
		t.Errorf("the log says %+v", log)
	}
}

func TestBackupLeavesTheServer(t *testing.T) {
	b, s := start(t)
	link(t, b, s)
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "day.backup")
	must(t, os.WriteFile(path, []byte("sealed"), 0o600))
	must(t, b.SendBackup(ctx, path))
	s.silent()
	must(t, b.core.SetBot(ctx, func(x *core.Bot) { x.Backups = true }))
	must(t, b.SendBackup(ctx, path))
	if x := s.hears("encrypted backup"); x.file != "day.backup sealed" || x.chat != owner {
		t.Errorf("the chat got %+v", x)
	}
	if b.core.State().Bot.SentAt.IsZero() {
		t.Error("the panel does not know that the backup was sent")
	}
	s.refuse = http.StatusRequestEntityTooLarge
	if err := b.SendBackup(ctx, path); !errors.Is(err, telegram.ErrTooLarge) {
		t.Errorf("a file that is too large: %v", err)
	}
	s.hears("larger than 50 MB")
}

func TestAlerts(t *testing.T) {
	m := newMemory()
	user := model.User{ID: "u", Nickname: "Poplar"}
	view := func(edge edgeState, service bool, state model.State, free int64) []string {
		var said []string
		for _, a := range m.compare(look{
			edges: []edgeLook{{id: "e", name: "Iran", state: edge}}, services: []serviceLook{{"Trojan", service}},
			users: []model.User{user}, states: map[string]model.State{"u": state}, free: free, size: 1000,
		}) {
			speech("fa").t(a.key, a.values("fa")...)
			said = append(said, speech("en").t(a.key, a.values("en")...))
		}
		return said
	}
	expect := func(step string, said []string, want ...string) {
		t.Helper()
		if len(said) != len(want) {
			t.Fatalf("%s: %q", step, said)
		}
		for i := range want {
			if !strings.Contains(said[i], want[i]) {
				t.Errorf("%s: %q lacks %q", step, said[i], want[i])
			}
		}
	}
	expect("all is well", view(edgeGood, true, model.Active, 900))
	for range patient - 1 {
		expect("a short fault", view(edgeAway, false, model.Active, 10))
	}
	expect("a lasting fault", view(edgeAway, false, model.Active, 10), "has not answered", "Trojan does not work", "almost full")
	expect("nothing new", view(edgeAway, false, model.Active, 10))
	expect("the repair", view(edgeGood, true, model.Exhausted, 900), "works again", "Trojan works again", "free space again", "Poplar")
	expect("quiet again", view(edgeGood, true, model.Exhausted, 900))
}

func TestNewVersionIsToldOnce(t *testing.T) {
	b, s := start(t)
	link(t, b, s)
	m := newMemory()
	b.alert(t.Context(), m)
	s.hears("Version 9.0.0")
	b.alert(t.Context(), m)
	s.silent()
}

func TestTextsMatch(t *testing.T) {
	for _, pair := range [][2]string{{"fa", "en"}, {"en", "fa"}} {
		for key := range texts[pair[0]] {
			if texts[pair[1]][key] == "" {
				t.Errorf("%s has no text for %s", pair[1], key)
			}
		}
	}
	if got := speech("fa").size(3 << 29); got != "۱٫۵ گیگابایت" {
		t.Errorf("a size reads %s", got)
	}
}
