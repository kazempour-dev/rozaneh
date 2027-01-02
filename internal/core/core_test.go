package core

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/netip"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/agent"
	"github.com/kazempour-dev/rozaneh/internal/device"
	"github.com/kazempour-dev/rozaneh/internal/driver/tunnel"
	"github.com/kazempour-dev/rozaneh/internal/links"
	"github.com/kazempour-dev/rozaneh/internal/model"
	"github.com/kazempour-dev/rozaneh/internal/relay"
	"github.com/kazempour-dev/rozaneh/internal/release"
	"github.com/kazempour-dev/rozaneh/internal/secret"
	"github.com/kazempour-dev/rozaneh/internal/store"
)

// helper remembers what it should run, and invents traffic.
type helper struct {
	desired agent.Desired
	traffic agent.Traffic
	met     chan agent.Meeting
}

func (h *helper) Apply(_ context.Context, d agent.Desired) (agent.Report, error) {
	h.desired = d
	return agent.Report{}, nil
}
func (h *helper) Usage(context.Context) (agent.Traffic, error) { return h.traffic, nil }
func (h *helper) Meet(_ context.Context, m agent.Meeting) error {
	h.met <- m
	return nil
}
func (h *helper) Services(context.Context) (map[string]bool, error)    { return nil, nil }
func (h *helper) Update(context.Context, string) error                 { return nil }
func (h *helper) Rollback(context.Context) error                       { return nil }
func (h *helper) UpdateStatus(context.Context) (release.Status, error) { return release.Status{}, nil }

type clock struct{ time.Time }

func (c *clock) now() time.Time       { return c.Time }
func (c *clock) pass(d time.Duration) { c.Time = c.Add(d) }

var config = Config{Listen: 8443, Path: "/x/", Address: netip.MustParseAddr("203.0.113.10")}

func start(t *testing.T) (*Core, *helper, *clock) {
	t.Helper()
	box, err := secret.NewBox(secret.NewKey())
	if err != nil {
		t.Fatal(err)
	}
	s, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"), box)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	h, now := &helper{met: make(chan agent.Meeting, 1)}, &clock{time.Now()}
	c, err := New(t.Context(), s, config, h)
	if err != nil {
		t.Fatal(err)
	}
	c.now = now.now
	must(t, c.change(t.Context(), func(s *State) error {
		s.Ready, s.Settings.RealityTarget = true, "example.com:443"
		return nil
	}))
	return c, h, now
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func add(t *testing.T, c *Core, in UserInput) model.User {
	t.Helper()
	if in.Period == "" {
		in.Period = model.Once
	}
	if in.Devices == 0 {
		in.Devices = 2
	}
	if in.BundleID == "" {
		in.BundleID = "everything"
	}
	u, err := c.AddUser(t.Context(), in)
	must(t, err)
	return u
}

// serves reports whether the running configuration lets a user in.
func (h *helper) serves(u model.User) bool {
	text, _ := json.Marshal(h.desired)
	return strings.Contains(string(text), u.Alias)
}

func TestLimitsCloseTheDoor(t *testing.T) {
	c, h, now := start(t)
	ctx := t.Context()
	short := add(t, c, UserInput{Nickname: "short", Expires: now.Add(time.Hour)})
	small := add(t, c, UserInput{Nickname: "small", Quota: 1000, Period: model.Daily})
	free := add(t, c, UserInput{Nickname: "free"})
	for _, u := range []model.User{short, small, free} {
		if !h.serves(u) {
			t.Fatalf("%s cannot connect", u.Nickname)
		}
	}

	now.pass(2 * time.Hour)
	h.traffic.Users = map[string]agent.Usage{small.Alias: {Up: 400, Down: 700}, free.Alias: {Down: 1 << 40}}
	c.poll(ctx)
	if h.serves(short) || h.serves(small) || !h.serves(free) {
		t.Fatal("a limit was not kept")
	}

	h.traffic.Users = nil
	now.pass(24 * time.Hour)
	c.poll(ctx)
	if !h.serves(small) {
		t.Fatal("the daily data did not start again")
	}
	must(t, c.Act(ctx, Renew, []string{short.ID}, 30, ""))
	if !h.serves(short) {
		t.Fatal("renewing did not open the door")
	}
	must(t, c.Act(ctx, Pause, []string{free.ID}, 0, ""))
	if h.serves(free) {
		t.Fatal("a paused user can connect")
	}
	if err := c.Act(ctx, Renew, []string{free.ID}, 0, ""); !errors.Is(err, ErrAction) {
		t.Fatalf("renewing for no days: %v", err)
	}
}

func TestDaysBeginWithTheFirstConnection(t *testing.T) {
	c, h, now := start(t)
	ctx := t.Context()
	list, err := c.AddUsers(ctx, c.FromPlan(model.Plan{Bundle: "everyday", Period: model.Once, Devices: 1, Days: 30, Later: true}, "shop"), 3)
	must(t, err)
	if len(list) != 3 || list[2].Nickname != "shop 3" || list[0].Alias == list[1].Alias || !h.serves(list[2]) {
		t.Fatalf("the users are wrong: %+v", list)
	}
	first, second := list[0], list[1]
	now.pass(100 * 24 * time.Hour)
	c.poll(ctx)
	h.traffic.Users = map[string]agent.Usage{first.Alias: {Down: 1}}
	c.poll(ctx)
	h.traffic.Users = nil
	must(t, c.Act(ctx, Renew, []string{second.ID}, 10, ""))
	began, err := c.Store.User(ctx, first.ID)
	must(t, err)
	if want := now.AddDate(0, 0, 30); began.Lasts != 0 || began.ExpiresAt.Unix() != want.Unix() {
		t.Errorf("the days end at %s, not at %s", began.ExpiresAt, want)
	}
	now.pass(31 * 24 * time.Hour)
	c.poll(ctx)
	if h.serves(first) || !h.serves(second) {
		t.Error("only the user who connected can have run out of time")
	}
	waiting, err := c.Store.User(ctx, second.ID)
	must(t, err)
	if waiting.Lasts != 40 || !waiting.ExpiresAt.IsZero() {
		t.Errorf("renewing a waiting user gave %d days and the end %s", waiting.Lasts, waiting.ExpiresAt)
	}

	in := UserInput{Nickname: "x", BundleID: "everyday", Period: model.Once, Devices: 1}
	for name, n := range map[string]int{"none": 0, "too many": MaxBatch + 1} {
		if _, err := c.AddUsers(ctx, in, n); !errors.Is(err, ErrBatch) {
			t.Errorf("%s: %v", name, err)
		}
	}
	in.Username = "shared"
	if _, err := c.AddUsers(ctx, in, 2); !errors.Is(err, ErrBatch) {
		t.Errorf("several users with one login: %v", err)
	}
	in.Username, in.Lasts, in.Expires = "", 3, now.Time
	if _, err := c.AddUser(ctx, in); !errors.Is(err, model.ErrDays) {
		t.Errorf("two ends: %v", err)
	}
}

func TestPlans(t *testing.T) {
	c, _, _ := start(t)
	ctx := t.Context()
	if len(c.State().Plans) == 0 {
		t.Fatal("a new server has no plans")
	}
	own, err := c.SaveBundle(ctx, model.Bundle{Name: "own", Services: []model.ServiceID{model.Trojan}})
	must(t, err)
	plan := model.Plan{ID: "a", Name: "طلایی", Bundle: own.ID, Period: model.Monthly, Devices: 2, Days: 7}
	must(t, c.SavePlans(ctx, []model.Plan{plan, plan}))
	if got := c.State().Plans; len(got) != 2 || got[0].ID != "a" || got[1].ID == "a" {
		t.Errorf("the plans are %+v", got)
	}
	if err := c.DeleteBundle(ctx, own.ID); !errors.Is(err, ErrBundle) {
		t.Errorf("a bundle with plans was deleted: %v", err)
	}
	for name, edit := range map[string]func(*model.Plan){
		"no device": func(p *model.Plan) { p.Devices = 0 }, "endless days": func(p *model.Plan) { p.Days = 99999 },
		"line break": func(p *model.Plan) { p.Name = "a\nb" }, "unknown bundle": func(p *model.Plan) { p.Bundle = "x" },
	} {
		wrong := plan
		edit(&wrong)
		if c.SavePlans(ctx, []model.Plan{wrong}) == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	must(t, c.SavePlans(ctx, nil))
	again, err := New(ctx, c.Store, config, &helper{})
	must(t, err)
	if len(again.State().Plans) != 0 {
		t.Error("deleted plans came back after a restart")
	}
}

func TestTrafficWaitsForTheDatabase(t *testing.T) {
	c, h, _ := start(t)
	u := add(t, c, UserInput{Nickname: "a"})
	closed, end := context.WithCancel(t.Context())
	end()
	h.traffic.Users = map[string]agent.Usage{u.Alias: {Up: 1, Down: 2}}
	c.poll(closed)
	if len(c.Status(t.Context()).Problems) == 0 {
		t.Error("the overview hides that nothing can be stored")
	}
	h.traffic.Users = map[string]agent.Usage{u.Alias: {Down: 4}}
	c.poll(t.Context())
	now, err := c.Store.User(t.Context(), u.ID)
	must(t, err)
	if now.UsedBytes != 7 {
		t.Errorf("%d bytes were counted, want 7", now.UsedBytes)
	}
	if problems := c.Status(t.Context()).Problems; len(problems) != 0 {
		t.Errorf("problems after the repair: %v", problems)
	}
}

func TestTooManyDevices(t *testing.T) {
	c, h, now := start(t)
	u := add(t, c, UserInput{Nickname: "crowd", Devices: 2})
	h.traffic.Users = map[string]agent.Usage{u.Alias: {Devices: 3, Fresh: 2}}
	for range 2 * strikesToBlock {
		c.poll(t.Context())
	}
	if !h.serves(u) {
		t.Fatal("a connection that a phone left behind counts as a device")
	}
	h.traffic.Users = map[string]agent.Usage{u.Alias: {Devices: 3, Fresh: 3, Relayed: 3}}
	c.poll(t.Context())
	if connected, _ := c.Devices(); connected[u.Alias].Devices != 3 || connected[u.Alias].Relayed != 3 {
		t.Errorf("the panel shows %+v", connected[u.Alias])
	}
	if !h.serves(u) {
		t.Fatal("one short overlap must not lock anybody out")
	}
	for range strikesToBlock {
		c.poll(t.Context())
	}
	if h.serves(u) {
		t.Fatal("the device limit has no effect")
	}
	h.traffic.Users = nil
	now.pass(blockTime + time.Second)
	c.poll(t.Context())
	if !h.serves(u) {
		t.Fatal("the block did not end")
	}
}

func TestLastSeen(t *testing.T) {
	c, h, now := start(t)
	online, sender, never, gone := add(t, c, UserInput{Nickname: "a"}), add(t, c, UserInput{Nickname: "b"}), add(t, c, UserInput{Nickname: "c"}), add(t, c, UserInput{Nickname: "d"})
	list := []device.Online{{Ways: []device.Way{device.Links}}}
	h.traffic.Users = map[string]agent.Usage{online.Alias: {Devices: 1, Fresh: 1, List: list}, sender.Alias: {Up: 1}, gone.Alias: {Devices: 1}}
	c.poll(t.Context())
	first := now.UTC().Truncate(time.Minute)
	page, err := c.ConnectPage(t.Context(), online.Credentials.LinkToken)
	must(t, err)
	if len(page.Online) != 1 {
		t.Errorf("the personal page shows %d devices", len(page.Online))
	}
	must(t, c.Act(t.Context(), Remove, []string{gone.ID}, 0, ""))
	now.pass(seenEvery)
	h.traffic.Users = map[string]agent.Usage{sender.Alias: {Devices: 1}}
	c.poll(t.Context())
	again, err := New(t.Context(), c.Store, config, h)
	must(t, err)
	for name, seen := range map[string]map[string]time.Time{"now": c.LastSeen(), "after a restart": again.LastSeen()} {
		if !seen[online.ID].Equal(first) || !seen[sender.ID].Equal(now.UTC().Truncate(time.Minute)) {
			t.Errorf("%s: %v", name, seen)
		}
		if _, known := seen[never.ID]; known || len(seen) != 2 {
			t.Errorf("%s: %v", name, seen)
		}
	}
}

func TestOpenedPagesNameDevices(t *testing.T) {
	c, h, _ := start(t)
	u := add(t, c, UserInput{Nickname: "a"})
	c.Opened(u, "nonsense", "v2rayNG/1.10")
	c.Opened(u, "192.0.2.7:4000", "curl/8")
	c.Opened(u, "192.0.2.7:4000", "v2rayNG/1.10")
	want := agent.Meeting{Alias: u.Alias, Address: netip.MustParseAddr("192.0.2.7"), Kind: device.Kind{System: "android", App: "v2rayNG"}}
	if got := <-h.met; got != want {
		t.Errorf("%+v, want %+v", got, want)
	}
}

// A family must need no new link after an update: the page that they have gets the proxy.
func TestUpdateBringsTheTelegramProxy(t *testing.T) {
	c, h, _ := start(t)
	ctx := t.Context()
	own := model.Bundle{ID: "own", Name: "own", Services: []model.ServiceID{model.Reality}}
	must(t, c.Store.SaveBundle(ctx, own))
	everyday := model.BuiltinBundles()[0]
	everyday.Services = []model.ServiceID{model.Trojan, model.DNS}
	must(t, c.Store.SaveBundle(ctx, everyday))
	must(t, c.change(ctx, func(s *State) error {
		for _, settings := range []*Settings{&s.Settings, &s.Recommended} {
			delete(settings.Services, model.Telegram)
			delete(settings.Ports, PortTelegram)
		}
		return nil
	}))
	c, err := New(ctx, c.Store, config, h)
	must(t, err)
	s := c.State()
	if !s.on(model.Telegram) || !s.Recommended.Services[model.Telegram] || s.port(PortTelegram) == 0 || s.Recommended.Ports[PortTelegram] != s.port(PortTelegram) {
		t.Fatalf("the proxy is missing in %+v", s.Settings)
	}
	bundles, err := c.bundles(ctx)
	must(t, err)
	if b := bundles["everyday"]; !slices.Equal(b.Services, []model.ServiceID{model.Trojan, model.DNS, model.Telegram}) {
		t.Errorf("the everyday bundle has %v", b.Services)
	}
	if b := bundles["own"]; b.Includes(model.Telegram) {
		t.Error("a bundle of the owner was changed")
	}

	// Whoever switches it off keeps it off, whatever starts again.
	settings := s.Settings
	settings.Services[model.Telegram] = false
	must(t, c.SaveSettings(ctx, settings))
	must(t, c.Store.SaveBundle(ctx, everyday))
	c, err = New(ctx, c.Store, config, h)
	must(t, err)
	bundles, err = c.bundles(ctx)
	must(t, err)
	if s := c.State(); s.on(model.Telegram) || bundles["everyday"].Includes(model.Telegram) {
		t.Error("the proxy came back by itself")
	}
}

func TestTelegramProxy(t *testing.T) {
	c, h, _ := start(t)
	ctx := t.Context()
	u := add(t, c, UserInput{Nickname: "a"})
	p := h.desired.Telegram
	if p == nil || len(p.Users) != 1 || p.Users[0].Name != u.Alias || p.Site != "example.com:443" {
		t.Fatalf("the agent gets %+v", p)
	}
	link := func() string {
		u, err := c.Store.User(ctx, u.ID)
		must(t, err)
		profiles, err := c.Profiles(ctx, u)
		must(t, err)
		i := slices.IndexFunc(profiles, func(p links.Profile) bool { return p.Service == model.Telegram })
		if i < 0 {
			return ""
		}
		return profiles[i].Text
	}
	first := link()
	if want := "ee" + p.Users[0].Secret + hex.EncodeToString([]byte("example.com")); !strings.HasSuffix(first, want) {
		t.Errorf("the link %s does not end with %s", first, want)
	}
	must(t, c.Act(ctx, Revoke, []string{u.ID}, 0, ""))
	if next := link(); next == first || !strings.Contains(next, h.desired.Telegram.Users[0].Secret) {
		t.Errorf("the old proxy link still works: %s", next)
	}
	settings := c.State().Settings
	settings.RealityTarget = "www.example.org:443"
	effects, err := c.Preview(ctx, settings)
	if err == nil && !slices.Contains(effects, Effect{EffectNewLinks, string(model.Telegram)}) {
		t.Errorf("another site changes the link, but the preview says %v", effects)
	}
	must(t, c.Act(ctx, Pause, []string{u.ID}, 0, ""))
	if len(h.desired.Telegram.Users) != 0 {
		t.Error("a paused user may go on")
	}
}

func TestRevokingChangesEverySecret(t *testing.T) {
	c, _, _ := start(t)
	u := add(t, c, UserInput{Nickname: "a"})
	must(t, c.Act(t.Context(), Revoke, []string{u.ID}, 0, ""))
	next, err := c.Store.User(t.Context(), u.ID)
	must(t, err)
	if next.Credentials.LinkToken == u.Credentials.LinkToken || next.Credentials.Password == u.Credentials.Password || next.Credentials.UUID == u.Credentials.UUID {
		t.Fatal("an old secret still works")
	}
	if _, err := c.Store.UserByLink(t.Context(), u.Credentials.LinkToken); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("the old link still opens a page: %v", err)
	}
}

func TestBundles(t *testing.T) {
	c, h, _ := start(t)
	ctx := t.Context()
	b, err := c.SaveBundle(ctx, model.Bundle{Name: "letters", Services: []model.ServiceID{model.AmneziaWG}})
	must(t, err)
	u := add(t, c, UserInput{Nickname: "a", BundleID: b.ID})
	if len(h.desired.AmneziaWG.Peers) != 1 {
		t.Fatal("the bundle gives no access")
	}
	if err := c.DeleteBundle(ctx, b.ID); !errors.Is(err, ErrBundle) {
		t.Fatalf("a bundle with users was deleted: %v", err)
	}
	b.Services = []model.ServiceID{model.Reality}
	_, err = c.SaveBundle(ctx, b)
	must(t, err)
	if len(h.desired.AmneziaWG.Peers) != 0 || !h.serves(u) {
		t.Fatal("changing the bundle did not change its users")
	}
	must(t, c.Act(ctx, Move, []string{u.ID}, 0, "everyday"))
	must(t, c.DeleteBundle(ctx, b.ID))
	if err := c.DeleteBundle(ctx, "everyday"); !errors.Is(err, ErrBundle) {
		t.Fatalf("a built-in bundle was deleted: %v", err)
	}
}

func TestSettingsPreviewSaveAndUndo(t *testing.T) {
	c, h, _ := start(t)
	ctx := t.Context()
	before := c.State().Settings
	wanted := before.clone()
	wanted.Ports[PortAmneziaWG] = 23456
	wanted.Services[model.OpenVPN] = true
	effects, err := c.Preview(ctx, wanted)
	must(t, err)
	if !slices.Contains(effects, Effect{EffectNewLinks, "amneziawg"}) || !slices.Contains(effects, Effect{EffectOn, "openvpn"}) {
		t.Fatalf("the preview says %v", effects)
	}
	if c.State().Settings.Ports[PortAmneziaWG] == 23456 {
		t.Fatal("a preview changed something")
	}
	if err := c.Undo(ctx); !errors.Is(err, ErrNoUndo) {
		t.Fatalf("undo without a change: %v", err)
	}
	must(t, c.SaveSettings(ctx, wanted))
	if h.desired.AmneziaWG.Port != 23456 || len(h.desired.OpenVPN) != 2 {
		t.Fatal("the change did not reach the services")
	}
	must(t, c.Undo(ctx))
	if h.desired.AmneziaWG.Port != before.Ports[PortAmneziaWG] || len(h.desired.OpenVPN) != 0 {
		t.Fatal("undo did not bring back the services")
	}

	for name, spoil := range map[string]func(*Settings){
		"port of SSH":       func(s *Settings) { s.Ports[PortTrojan] = 22 },
		"port used twice":   func(s *Settings) { s.Ports[PortTrojan] = s.Ports[PortXHTTP] },
		"port behind a CDN": func(s *Settings) { s.Ports[PortPageHidden] = 12345 },
		"endless switching": func(s *Settings) { s.Weights.Rounds = 0 },
		"hidden only":       func(s *Settings) { s.HiddenOnly = true },
		"unknown service":   func(s *Settings) { s.Services["telnet"] = true },
	} {
		bad := before.clone()
		spoil(&bad)
		if err := c.SaveSettings(ctx, bad); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestHiddenOnlyClosesWhatShowsTheAddress(t *testing.T) {
	c, h, _ := start(t)
	add(t, c, UserInput{Nickname: "a"})
	cdn := netip.MustParsePrefix("192.0.2.0/24")
	must(t, c.change(t.Context(), func(s *State) error {
		s.Hidden = &Hidden{Domain: "cdn.example.com", Manual: true, Ranges: []netip.Prefix{cdn}, Certificate: s.ServicePair}
		s.Settings.HiddenOnly = true
		return nil
	}))
	must(t, c.Sync(t.Context()))
	d := h.desired
	if d.AmneziaWG != nil || d.OpenConnect != nil || len(d.OpenVPN) > 0 || d.DNS != nil || d.Xray.Reality != nil || d.Xray.Hysteria2 != nil {
		t.Fatal("a service still shows the address")
	}
	if !slices.Equal(d.CDNRanges, []netip.Prefix{cdn}) || len(d.CDNPorts) != 3 {
		t.Fatalf("the ports behind the CDN are open to %v on %v", d.CDNRanges, d.CDNPorts)
	}
}

func TestEdgeLearnsNothingAboutUsers(t *testing.T) {
	c, _, _ := start(t)
	ctx := t.Context()
	u := add(t, c, UserInput{Nickname: "a-very-special-name"})
	e, err := c.AddEdge(ctx, "edge", EdgeSecrets{Address: netip.MustParseAddr("198.51.100.20")})
	must(t, err)
	sent, err := c.EdgeConfig(ctx, e.ID)
	must(t, err)
	text, err := json.Marshal(sent)
	must(t, err)
	for _, word := range []string{u.Nickname, u.Alias, u.Credentials.UUID, u.Credentials.Password, u.Credentials.LinkToken, u.ID} {
		if strings.Contains(string(text), word) {
			t.Fatalf("the edge gets %q", word)
		}
	}
	if len(sent.Relay.Paths) == 0 || len(sent.Relay.Ports) == 0 {
		t.Fatal("the edge has nothing to do")
	}
	must(t, c.RemoveEdge(ctx, e.ID))
	if _, err := c.EdgeConfig(ctx, e.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a removed edge still gets a configuration: %v", err)
	}
}

func TestNewAddressIsNoticed(t *testing.T) {
	c, h, _ := start(t)
	moved := config
	moved.Address = netip.MustParseAddr("203.0.113.99")
	next, err := New(t.Context(), c.Store, moved, h)
	must(t, err)
	if m := next.State().Moved; m == nil || m.From != config.Address || m.To != moved.Address {
		t.Fatalf("the panel would say %v", m)
	}
	must(t, next.DismissMove(t.Context()))
	if next.State().Moved != nil {
		t.Fatal("the note stays")
	}
}

// hiddenEdge adds an edge with a domain of its own.
func hiddenEdge(t *testing.T, c *Core, report EdgeReport) Edge {
	t.Helper()
	e, err := c.AddEdge(t.Context(), "edge", EdgeSecrets{Address: netip.MustParseAddr("198.51.100.20")})
	must(t, err)
	pair := c.State().ServicePair
	must(t, c.ChangeEdge(t.Context(), e.ID, func(e *Edge) error {
		e.Hidden = &Hidden{Domain: "iran.example.com", Token: "a-secret-token", Ranges: []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}, Certificate: pair}
		return nil
	}))
	must(t, c.SaveEdgeReport(t.Context(), e.ID, report))
	must(t, c.Sync(t.Context()))
	e, err = c.Edge(t.Context(), e.ID)
	must(t, err)
	return e
}

func hiddenPorts(c EdgeConfig) []uint16 {
	var ports []uint16
	for _, p := range c.Relay.Ports {
		if slices.Contains(c.Desired.CDNPorts, p.Port) {
			ports = append(ports, p.Port)
		}
	}
	return ports
}

func TestEdgeBehindItsOwnDomain(t *testing.T) {
	c, h, _ := start(t)
	ctx := t.Context()
	u := add(t, c, UserInput{Nickname: "a"})
	e := hiddenEdge(t, c, EdgeReport{Guards: true})

	sent, err := c.EdgeConfig(ctx, e.ID)
	must(t, err)
	if len(hiddenPorts(sent)) != 3 || !slices.Equal(sent.Desired.CDNRanges, e.Hidden.Ranges) {
		t.Fatalf("the edge limits %v to %v", sent.Desired.CDNPorts, sent.Desired.CDNRanges)
	}
	text, err := json.Marshal(sent)
	must(t, err)
	if strings.Contains(string(text), "a-secret-token") || strings.Contains(string(text), string(encode(e.Hidden.Certificate.Key))) {
		t.Fatal("the edge learns the token or the key of its domain")
	}
	if d := h.desired; len(d.CDNPorts) != 3 || len(d.CDNRanges) != 0 || d.Xray.XHTTPHidden == nil {
		t.Fatalf("this server opens %v to %v", d.CDNPorts, d.CDNRanges)
	}
	if pair, err := c.PagePair("iran.example.com"); err != nil || pair != e.Hidden.Certificate || c.PagePort() == 0 {
		t.Fatalf("the pages do not answer for the domain: %v", err)
	}

	shows := func() (domain, address bool) {
		profiles, err := c.Profiles(ctx, u)
		must(t, err)
		for _, p := range profiles {
			domain = domain || strings.Contains(p.Text, "@iran.example.com:")
			address = address || strings.Contains(p.Text, "198.51.100.20")
		}
		return domain, address
	}
	if domain, address := shows(); !domain || !address {
		t.Fatalf("links with the domain: %v, with the address: %v", domain, address)
	}
	must(t, c.ShowOnlyDomain(ctx, Host(e.ID)))
	add(t, c, UserInput{Nickname: "calls only", BundleID: "calls"})
	if n, err := c.WithoutDomain(ctx); err != nil || n != 1 {
		t.Fatalf("%d users get no link with the domain, want 1: %v", n, err)
	}
	if domain, address := shows(); !domain || address {
		t.Fatalf("hidden only: links with the domain: %v, with the address: %v", domain, address)
	}
	sent, err = c.EdgeConfig(ctx, e.ID)
	must(t, err)
	if len(sent.Relay.Ports) != 3 || len(hiddenPorts(sent)) != 3 {
		t.Fatalf("a hidden edge opens %v", sent.Relay.Ports)
	}

	must(t, c.Unhide(ctx, Host(e.ID)))
	if domain, address := shows(); domain || !address {
		t.Fatalf("after leaving: links with the domain: %v, with the address: %v", domain, address)
	}
	if err := c.ChangeEdge(ctx, e.ID, func(e *Edge) error { return e.SetHiddenOnly(true) }); !errors.Is(err, ErrNotHidden) {
		t.Fatalf("hidden only without a domain: %v", err)
	}
}

func TestLinksLeadThroughIran(t *testing.T) {
	c, _, _ := start(t)
	ctx := t.Context()
	input := UserInput{Nickname: "a", BundleID: "everything"}
	u := add(t, c, input)
	calls := add(t, c, UserInput{Nickname: "b", BundleID: "calls"})
	direct := func(id string) (n int) {
		u, err := c.Store.User(ctx, id)
		must(t, err)
		profiles, err := c.Profiles(ctx, u)
		must(t, err)
		if len(profiles) == 0 {
			t.Fatal("a user has no way at all")
		}
		for _, p := range profiles {
			if strings.Contains(p.Text+p.Address, c.State().Address.String()) {
				n++
			}
		}
		return n
	}
	if direct(u.ID) == 0 {
		t.Fatal("no direct links without a server in Iran")
	}
	e := hiddenEdge(t, c, EdgeReport{Guards: true})
	if direct(u.ID) == 0 {
		t.Fatal("no direct links although the server in Iran has never answered")
	}
	must(t, c.SaveEdgeReport(ctx, e.ID, EdgeReport{Guards: true, Version: "1.0.0"}))
	if n := direct(u.ID); n != 0 {
		t.Fatalf("%d direct links next to a server in Iran", n)
	}

	input.Nickname, input.Direct, input.Devices, input.Period = u.Nickname, true, u.Devices, u.Period
	must(t, c.EditUser(ctx, u.ID, input))
	if direct(u.ID) == 0 || direct(calls.ID) != 0 {
		t.Fatal("the exception must hold for one user only")
	}
	input.Direct = false
	must(t, c.EditUser(ctx, u.ID, input))

	// The services of this user cannot pass a CDN.
	must(t, c.ShowOnlyDomain(ctx, Host(e.ID)))
	if direct(u.ID) != 0 || direct(calls.ID) == 0 {
		t.Fatal("only a user without another way gets direct links")
	}
	settings := c.State().Settings
	settings.DirectLinks = true
	must(t, c.SaveSettings(ctx, settings))
	if direct(u.ID) == 0 {
		t.Fatal("no direct links although everybody shall get them")
	}
}

// An edge of an older version would open the ports to everybody.
func TestOldEdgeGetsNoHiddenPorts(t *testing.T) {
	c, _, _ := start(t)
	e := hiddenEdge(t, c, EdgeReport{Version: "0.1.0"})
	sent, err := c.EdgeConfig(t.Context(), e.ID)
	must(t, err)
	if len(hiddenPorts(sent)) != 0 || len(sent.Relay.Ports) == 0 {
		t.Fatalf("an old edge opens %v and limits %v", sent.Relay.Ports, sent.Desired.CDNPorts)
	}
	none := func(HideStep) {}
	if err := c.Hide(t.Context(), Host(e.ID), "www.example.com", "token", none); !errors.Is(err, ErrOldEdge) {
		t.Fatalf("hiding an old edge: %v", err)
	}
	if err := c.Hide(t.Context(), Here, "iran.example.com", "token", none); !errors.Is(err, ErrDomain) {
		t.Fatalf("one domain for two servers: %v", err)
	}
}

func TestHiddenPortMovesWithinTheCDN(t *testing.T) {
	c, _, _ := start(t)
	e := hiddenEdge(t, c, EdgeReport{Guards: true})
	before, err := c.EdgeConfig(t.Context(), e.ID)
	must(t, err)
	last := slices.IndexFunc(before.Relay.Ports, func(p relay.Port) bool { return p.Port == hiddenPorts(before)[2] })
	taken := before.Relay.Ports[last]
	must(t, c.SaveEdgeReport(t.Context(), e.ID, EdgeReport{Guards: true, Taken: []relay.Port{taken}}))
	after, err := c.EdgeConfig(t.Context(), e.ID)
	must(t, err)
	moved := after.Relay.Ports[last]
	if moved.Service != taken.Service || moved.Port == taken.Port || !slices.Contains(CDNPorts, moved.Port) || len(hiddenPorts(after)) != 3 {
		t.Fatalf("port %d moved to %d", taken.Port, moved.Port)
	}
}

func TestReportOfAnEdgeIsLimited(t *testing.T) {
	c, _, _ := start(t)
	e := hiddenEdge(t, c, EdgeReport{
		Paths:   slices.Repeat([]relay.Status{{Name: "invented"}, {Name: "gost"}}, 5000),
		Problem: strings.Repeat("ش", 1<<20), Version: strings.Repeat("9", 1<<20),
	})
	if r := e.ParseReport(); len(r.Paths) > len(tunnel.Kinds) || r.Paths[0].Name != "gost" || len(e.Report) > 5000 {
		t.Fatalf("%d paths and %d bytes are stored", len(r.Paths), len(e.Report))
	}
}
