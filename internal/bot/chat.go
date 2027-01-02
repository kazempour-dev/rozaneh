package bot

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	qrcode "github.com/skip2/go-qrcode"

	"github.com/kazempour-dev/rozaneh/internal/core"
	"github.com/kazempour-dev/rozaneh/internal/model"
	"github.com/kazempour-dev/rozaneh/internal/store"
	"github.com/kazempour-dev/rozaneh/internal/telegram"
)

// talk is one message or one tap of an admin, with the way to answer.
type talk struct {
	*Bot
	ctx    context.Context
	client telegram.Client
	speech
	admin core.BotAdmin
	// message is the own message whose button was tapped, or 0.
	message int64
}

func (b *Bot) handle(ctx context.Context, client telegram.Client, u telegram.Update) {
	t := talk{Bot: b, ctx: ctx, client: client, speech: speech(b.core.State().Bot.Language)}
	switch {
	case u.Message != nil && u.Message.From != nil && u.Message.Chat.Type == "private":
		text := strings.TrimSpace(u.Message.Text)
		known := false
		if t.admin, known = b.admin(u.Message.From.ID); known {
			t.write(text)
			return
		}
		// Strangers who do not come with a code get no answer at all.
		if code, ok := strings.CutPrefix(text, "/start "); ok {
			t.admin = core.BotAdmin{ID: u.Message.From.ID, Name: nameOf(*u.Message.From)}
			t.join(strings.TrimSpace(code))
		}
	case u.Press != nil && u.Press.Message != nil:
		known := false
		if t.admin, known = b.admin(u.Press.From.ID); known && u.Press.Message.Chat.ID == u.Press.From.ID {
			t.message = u.Press.Message.ID
			_ = client.Answer(ctx, u.Press.ID)
			t.tap(u.Press.Data)
		}
	}
}

func nameOf(a telegram.Account) string {
	for _, name := range []string{a.FirstName, a.Username} {
		if name = strings.TrimSpace(name); name != "" && model.OneLine(name, 64) {
			return name
		}
	}
	return strconv.FormatInt(a.ID, 10)
}

// answer replaces the message with the tapped button, or writes a new one.
func (t talk) answer(text string, k telegram.Keyboard) {
	if t.message != 0 && t.client.Edit(t.ctx, t.admin.ID, t.message, text, k) == nil {
		return
	}
	_ = t.client.Send(t.ctx, t.admin.ID, text, k)
}

func row(buttons ...telegram.Button) []telegram.Button { return buttons }

func (t talk) button(key, data string) telegram.Button {
	return telegram.Button{Text: t.t(key), Data: data}
}

func (t talk) home() []telegram.Button { return row(t.button("menu.back", "menu")) }

func (t talk) note(action, subject string) {
	t.core.Audit(t.ctx, "bot "+t.admin.Name, action, subject)
}

func (t talk) join(code string) {
	if !t.admit(code) {
		_ = t.client.Send(t.ctx, t.admin.ID, t.t("invite.old"), nil)
		return
	}
	others := t.core.State().Bot.Admins
	if err := t.core.AddBotAdmin(t.ctx, t.admin); err != nil {
		key := "failed"
		if errors.Is(err, core.ErrBotAdmins) {
			key = "invite.full"
		}
		_ = t.client.Send(t.ctx, t.admin.ID, t.t(key), nil)
		return
	}
	t.note("botAdmin", t.admin.Name)
	for _, a := range others {
		_ = t.client.Send(t.ctx, a.ID, t.t("alert.admin", "name", t.admin.Name), nil)
	}
	_ = t.client.Send(t.ctx, t.admin.ID, t.t("welcome", "name", t.admin.Name), nil)
	t.menu()
}

func (t talk) menu() {
	t.answer(t.t("menu"), telegram.Keyboard{row(t.button("menu.new", "new"), t.button("menu.users", "list:0")), row(t.button("menu.status", "status"))})
}

// write handles a text: a command, the nickname of a new user, or a search.
func (t talk) write(text string) {
	plan, waits := t.waiting[t.admin.ID]
	delete(t.waiting, t.admin.ID)
	switch {
	case text == "" || strings.HasPrefix(text, "/"):
		t.menu()
	case waits:
		t.add(plan, text)
	default:
		t.search(text)
	}
}

// tap handles a button. Its data names an action and what it acts on.
func (t talk) tap(data string) {
	delete(t.waiting, t.admin.ID)
	action, subject, _ := strings.Cut(data, ":")
	switch action {
	case "menu":
		t.menu()
	case "new":
		t.plans()
	case "plan":
		t.choose(subject)
	case "list":
		page, _ := strconv.Atoi(subject)
		t.list(page)
	case "status":
		t.status()
	default:
		t.about(action, subject)
	}
}

func (t talk) plans() {
	keys := telegram.Keyboard{}
	for _, p := range t.core.State().Plans {
		keys = append(keys, row(telegram.Button{Text: t.plan(p), Data: "plan:" + p.ID}))
	}
	if len(keys) == 0 {
		t.answer(t.t("new.none"), telegram.Keyboard{t.home()})
		return
	}
	t.answer(t.t("new.plan"), append(keys, t.home()))
}

func (t talk) find(plan string) (model.Plan, bool) {
	plans := t.core.State().Plans
	i := slices.IndexFunc(plans, func(p model.Plan) bool { return p.ID == plan })
	if i < 0 {
		return model.Plan{}, false
	}
	return plans[i], true
}

func (t talk) choose(id string) {
	p, ok := t.find(id)
	if !ok {
		t.plans()
		return
	}
	t.waiting[t.admin.ID] = id
	t.answer(t.t("new.name", "plan", t.plan(p)), telegram.Keyboard{t.home()})
}

func (t talk) add(plan, nickname string) {
	p, ok := t.find(plan)
	if !ok {
		t.plans()
		return
	}
	u, err := t.core.AddUser(t.ctx, t.core.FromPlan(p, nickname))
	switch {
	case errors.Is(err, model.ErrNickname):
		t.waiting[t.admin.ID] = plan
		t.answer(t.t("failed.name"), telegram.Keyboard{t.home()})
		return
	case err != nil && !errors.Is(err, core.ErrServices):
		t.answer(t.t("failed"), telegram.Keyboard{t.home()})
		return
	case err != nil:
		t.answer(t.t("half"), nil)
	}
	t.note("userAdd", u.ID)
	t.show(u, t.t("new.made", "name", u.Nickname, "plan", t.plan(p), "link", t.core.PageAddress(u)))
}

// show sends the personal link with its code.
func (t talk) show(u model.User, text string) {
	link := t.core.PageAddress(u)
	keys := telegram.Keyboard{
		row(telegram.Button{Text: t.t("link.copy"), Copy: &telegram.CopyText{Text: link}}),
		row(telegram.Button{Text: "👤 " + u.Nickname, Data: "user:" + u.ID}, t.button("menu.back", "menu")),
	}
	const side = 512
	code, err := qrcode.Encode(link, qrcode.Medium, side)
	if err != nil || t.client.Photo(t.ctx, t.admin.ID, code, text, keys) != nil {
		_ = t.client.Send(t.ctx, t.admin.ID, text, keys)
	}
}

// telegram sends the links of the proxy. Telegram itself opens the form with this address, wherever the message is forwarded to.
func (t talk) telegram(u model.User) {
	back := row(telegram.Button{Text: "👤 " + u.Nickname, Data: "user:" + u.ID}, t.button("menu.back", "menu"))
	profiles, err := t.core.Profiles(t.ctx, u)
	if err != nil {
		t.answer(t.t("failed"), telegram.Keyboard{back})
		return
	}
	var list []string
	for _, p := range profiles {
		if query, ok := strings.CutPrefix(p.Text, "tg://proxy?"); ok {
			list = append(list, p.Name+":\nhttps://t.me/proxy?"+query)
		}
	}
	if len(list) == 0 {
		t.answer(t.t("telegram.none", "name", u.Nickname), telegram.Keyboard{back})
		return
	}
	_ = t.client.Send(t.ctx, t.admin.ID, t.t("telegram", "name", u.Nickname, "links", strings.Join(list, "\n\n")), telegram.Keyboard{back})
}

const perPage = 8

func (t talk) users() []model.User {
	users, err := t.core.Store.Users(t.ctx)
	if err != nil {
		t.answer(t.t("failed"), telegram.Keyboard{t.home()})
	}
	return users
}

func (t talk) rows(users []model.User) telegram.Keyboard {
	keys := telegram.Keyboard{}
	for _, u := range users {
		keys = append(keys, row(telegram.Button{Text: signs[u.StateAt(t.now())] + " " + u.Nickname, Data: "user:" + u.ID}))
	}
	return keys
}

func (t talk) list(page int) {
	users := t.users()
	if len(users) == 0 {
		t.answer(t.t("list.none"), telegram.Keyboard{row(t.button("menu.new", "new")), t.home()})
		return
	}
	pages := (len(users) + perPage - 1) / perPage
	page = min(max(page, 0), pages-1)
	keys := t.rows(users[page*perPage : min(len(users), (page+1)*perPage)])
	var turn []telegram.Button
	if page > 0 {
		turn = append(turn, t.button("list.previous", "list:"+strconv.Itoa(page-1)))
	}
	if page+1 < pages {
		turn = append(turn, t.button("list.next", "list:"+strconv.Itoa(page+1)))
	}
	if len(turn) > 0 {
		keys = append(keys, turn)
	}
	t.answer(t.t("list", "n", t.n(len(users)), "page", t.n(page+1), "pages", t.n(pages)), append(keys, t.home()))
}

func (t talk) search(text string) {
	const most = 20
	wanted := strings.ToLower(text)
	found := slices.DeleteFunc(t.users(), func(u model.User) bool {
		return !strings.Contains(strings.ToLower(u.Nickname), wanted) && u.Alias != wanted
	})
	if len([]rune(text)) > model.MaxNickname {
		text = string([]rune(text)[:model.MaxNickname]) + "…"
	}
	if len(found) == 0 {
		t.answer(t.t("found.none", "text", text), telegram.Keyboard{t.home()})
		return
	}
	t.answer(t.t("found", "n", t.n(len(found)), "text", text), append(t.rows(found[:min(len(found), most)]), t.home()))
}

const renewDays = 30

// actions are the ones on a user, and whether they ask first.
var actions = map[string]struct {
	action core.Action
	sure   bool
}{
	"pause": {core.Pause, false}, "resume": {core.Resume, false}, "renew": {core.Renew, false}, "reset": {core.ResetUsed, false},
	"revoke": {core.Revoke, true}, "delete": {core.Remove, true},
}

// about does something with one user.
func (t talk) about(action, id string) {
	sure := false
	if action == "sure" {
		sure = true
		action, id, _ = strings.Cut(id, ":")
	}
	u, err := t.core.Store.User(t.ctx, id)
	if err != nil {
		key := "failed"
		if errors.Is(err, store.ErrNotFound) {
			key = "gone"
		}
		t.answer(t.t(key), telegram.Keyboard{t.home()})
		return
	}
	do, known := actions[action]
	switch {
	case action == "link":
		t.show(u, t.t("link", "name", u.Nickname, "link", t.core.PageAddress(u)))
		return
	case action == "telegram":
		t.telegram(u)
		return
	case !known:
		t.card(u)
		return
	case do.sure && !sure:
		t.answer(t.t("sure."+action, "name", u.Nickname), telegram.Keyboard{row(t.button("sure.yes", "sure:"+action+":"+id)), row(t.button("sure.no", "user:"+id))})
		return
	}
	err = t.core.Act(t.ctx, do.action, []string{id}, renewDays, "")
	if err != nil && !errors.Is(err, core.ErrServices) {
		t.answer(t.t("failed"), telegram.Keyboard{t.home()})
		return
	}
	t.note("user."+string(do.action), id)
	if err != nil {
		_ = t.client.Send(t.ctx, t.admin.ID, t.t("half"), nil)
	}
	if do.action == core.Remove {
		t.answer(t.t("deleted", "name", u.Nickname), telegram.Keyboard{row(t.button("act.back", "list:0"), t.button("menu.back", "menu"))})
		return
	}
	if u, err = t.core.Store.User(t.ctx, id); err != nil {
		t.answer(t.t("failed"), telegram.Keyboard{t.home()})
		return
	}
	if do.action == core.Revoke {
		t.show(u, t.t("link", "name", u.Nickname, "link", t.core.PageAddress(u)))
		return
	}
	t.card(u)
}

func (t talk) card(u model.User) {
	connected, _ := t.core.Devices()
	hold := t.button("act.pause", "pause:"+u.ID)
	if u.Paused {
		hold = t.button("act.resume", "resume:"+u.ID)
	}
	t.answer(t.user(u, connected[u.Alias].Devices, t.core.LastSeen()[u.ID], t.now()), telegram.Keyboard{
		row(t.button("act.link", "link:"+u.ID), t.button("act.telegram", "telegram:"+u.ID)),
		row(hold, t.button("act.renew", "renew:"+u.ID)),
		row(t.button("act.reset", "reset:"+u.ID), t.button("act.revoke", "revoke:"+u.ID)),
		row(t.button("act.delete", "delete:"+u.ID)),
		row(t.button("act.back", "list:0"), t.button("menu.back", "menu")),
	})
}

func (t talk) status() {
	l, err := t.look(t.ctx)
	if err != nil {
		t.answer(t.t("failed"), telegram.Keyboard{t.home()})
		return
	}
	t.answer(l.describe(t.speech), telegram.Keyboard{row(t.button("menu.status", "status")), t.home()})
}
