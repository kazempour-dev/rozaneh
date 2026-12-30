package core

import (
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/agent"
	"github.com/kazempour-dev/rozaneh/internal/model"
	"github.com/kazempour-dev/rozaneh/internal/release"
	"github.com/kazempour-dev/rozaneh/internal/secret"
	"github.com/kazempour-dev/rozaneh/internal/store"
)

// helper remembers what it should run, and invents traffic.
type helper struct {
	desired agent.Desired
	traffic agent.Traffic
}

func (h *helper) Apply(_ context.Context, d agent.Desired) (agent.Report, error) {
	h.desired = d
	return agent.Report{}, nil
}
func (h *helper) Usage(context.Context) (agent.Traffic, error)         { return h.traffic, nil }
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
	h, now := &helper{}, &clock{time.Now()}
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

func TestTooManyDevices(t *testing.T) {
	c, h, now := start(t)
	u := add(t, c, UserInput{Nickname: "crowd", Devices: 2})
	h.traffic.Users = map[string]agent.Usage{u.Alias: {Devices: 3}}
	c.poll(t.Context())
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
