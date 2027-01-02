package core

import (
	"encoding/json"
	"errors"
	"net/netip"
	"slices"
	"strings"
	"testing"

	"github.com/kazempour-dev/rozaneh/internal/driver/tunnel"
	"github.com/kazempour-dev/rozaneh/internal/driver/xray"
	"github.com/kazempour-dev/rozaneh/internal/links"
	"github.com/kazempour-dev/rozaneh/internal/model"
	"github.com/kazempour-dev/rozaneh/internal/relay"
	"github.com/kazempour-dev/rozaneh/internal/score"
)

func TestOwnLogin(t *testing.T) {
	c, h, _ := start(t)
	u := add(t, c, UserInput{Nickname: "a", Username: "ali", Password: "My.Pass@1"})
	if u.Alias != "ali" || u.Credentials.Password != "My.Pass@1" || !h.serves(u) {
		t.Fatalf("the user is called %s", u.Alias)
	}
	random := add(t, c, UserInput{Nickname: "b"})
	if len(random.Alias) < 8 || len(random.Credentials.Password) < 16 {
		t.Error("a user without a chosen login got a short one")
	}
	in := UserInput{Nickname: "b", BundleID: "everything", Period: model.Once, Devices: 1}
	for name, c2 := range map[string]struct {
		username, password string
		want               error
	}{
		"a taken username":  {"ali", "", ErrTaken},
		"a taken password":  {"", "My.Pass@1", ErrTaken},
		"capital letters":   {"Ali", "", ErrUsername},
		"a short password":  {"", "short", ErrPassword},
		"a line break":      {"", "password\nmore", ErrPassword},
		"the sign of files": {"", "pass|word1", ErrPassword},
	} {
		in.Username, in.Password = c2.username, c2.password
		if err := c.EditUser(t.Context(), random.ID, in); !errors.Is(err, c2.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	in.Username, in.Password = "", ""
	must(t, c.EditUser(t.Context(), random.ID, in))
	same, err := c.Store.User(t.Context(), random.ID)
	must(t, err)
	if same.Alias != random.Alias || same.Credentials != random.Credentials {
		t.Error("an edit without a login changed it")
	}
	in.Username = "sara"
	must(t, c.EditUser(t.Context(), random.ID, in))
	if text, _ := json.Marshal(h.desired); strings.Contains(string(text), random.Alias) || !strings.Contains(string(text), "sara") {
		t.Error("the old username still works")
	}
}

func own(name string, port uint16, s xray.Shape) OwnConfig {
	return OwnConfig{Name: name, On: true, Port: port, Shape: s, Fingerprint: "chrome"}
}

func names(t *testing.T, c *Core, u model.User) []string {
	t.Helper()
	profiles, err := c.Profiles(t.Context(), u)
	must(t, err)
	var list []string
	for _, p := range profiles {
		if p.Kind == links.KindLink {
			list = append(list, p.Name)
		}
	}
	return list
}

func TestOwnConfigs(t *testing.T) {
	c, h, _ := start(t)
	ctx := t.Context()
	u := add(t, c, UserInput{Nickname: "a", BundleID: "calls"})
	settings := c.State().Settings
	settings.Own = []OwnConfig{
		own("One", 2101, xray.Shape{Protocol: xray.Trojan, Transport: xray.WebSocket, Security: xray.WithTLS, Path: "/ws"}),
		own("Two", 2102, xray.Shape{Protocol: xray.Shadowsocks, Cipher: xray.AES128}),
	}
	must(t, c.SaveSettings(ctx, settings))
	if h.desired.Xray.Own != nil || slices.Contains(names(t, c, u), "One") {
		t.Fatal("own configurations run in the automatic mode")
	}
	settings = c.State().Settings
	settings.Configs, settings.Brand = ConfigsBoth, "@my"
	must(t, c.SaveSettings(ctx, settings))
	if got := names(t, c, u); !slices.Contains(got, "@my - One") || !slices.Contains(got, "@my - VLESS REALITY") || len(h.desired.Xray.Own) != 2 {
		t.Fatalf("both modes: %v", got)
	}
	first := c.State().Settings.Own[1]
	settings.Configs = ConfigsManual
	settings.Own = c.State().Settings.Own[1:]
	must(t, c.SaveSettings(ctx, settings))
	if got := names(t, c, u); !slices.Equal(got, []string{"@my - Two", "@my - Telegram"}) {
		t.Fatalf("by hand: %v", got)
	}
	if kept := c.State().Settings.Own[0]; kept != first {
		t.Errorf("a configuration lost its identity: %+v, not %+v", kept, first)
	}
	settings = c.State().Settings
	settings.Own = append(settings.Own, own("Three", 2103, xray.Shape{Protocol: xray.Trojan, Transport: xray.Raw, Security: xray.WithTLS}))
	must(t, c.SaveSettings(ctx, settings))
	if list := c.State().Settings.Own; list[0].Slot == list[1].Slot || list[0].ID == list[1].ID {
		t.Errorf("two configurations share their number: %+v", list)
	}

	for name, x := range map[string]struct {
		edit func(*Settings)
		want error
	}{
		"a port in use":     {func(s *Settings) { s.Own[0].Port = s.Ports[PortReality] }, ErrPort},
		"no name":           {func(s *Settings) { s.Own[0].Name = "" }, ErrName},
		"all switched off":  {func(s *Settings) { s.Own[0].On, s.Own[1].On = false, false }, ErrOwnNone},
		"a bad combination": {func(s *Settings) { s.Own[1].Vision = true }, xray.ErrOwn},
		"a plain address":   {func(s *Settings) { s.Website = "http://example.com" }, ErrWebsite},
		"a script":          {func(s *Settings) { s.Website = "javascript:alert(1)" }, ErrWebsite},
		"a long brand":      {func(s *Settings) { s.Brand = strings.Repeat("x", 41) }, ErrName},
		"a dividing line":   {func(s *Settings) { s.Names = map[model.ServiceID]string{model.DNS: "a|b"} }, ErrName},
	} {
		wrong := c.State().Settings
		x.edit(&wrong)
		if err := c.SaveSettings(ctx, wrong); !errors.Is(err, x.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func edge(t *testing.T, c *Core, report EdgeReport) Edge {
	t.Helper()
	e, err := c.AddEdge(t.Context(), "Iran", EdgeSecrets{Address: netip.MustParseAddr("192.0.2.9")})
	must(t, err)
	must(t, c.SaveEdgeReport(t.Context(), e.ID, report))
	e, err = c.Edge(t.Context(), e.ID)
	must(t, err)
	return e
}

func kinds(list []tunnel.Params) []tunnel.Kind {
	var result []tunnel.Kind
	for _, p := range list {
		result = append(result, p.Kind)
	}
	return result
}

func TestOldEdgeGetsNoNewTunnel(t *testing.T) {
	c, _, _ := start(t)
	old := edge(t, c, EdgeReport{Version: "0.1.5"})
	config, err := c.EdgeConfig(t.Context(), old.ID)
	must(t, err)
	if slices.Contains(kinds(config.Desired.Tunnels), tunnel.BackPack) {
		t.Error("an old edge would refuse everything because of a tunnel that it does not know")
	}
	if err := c.ChooseTunnels(t.Context(), old.ID, old.Choices()); !errors.Is(err, ErrOldEdge) {
		t.Errorf("an old edge cannot follow an order: %v", err)
	}
	// An edge from before this version has no secrets for BackPack.
	must(t, c.ChangeEdge(t.Context(), old.ID, func(e *Edge) error { delete(e.Tunnels, tunnel.BackPack); return nil }))
	must(t, c.SaveEdgeReport(t.Context(), old.ID, EdgeReport{Version: "0.1.6", Kinds: tunnel.Kinds}))
	config, err = c.EdgeConfig(t.Context(), old.ID)
	must(t, err)
	if !slices.Contains(kinds(config.Desired.Tunnels), tunnel.BackPack) {
		t.Error("the new tunnel is missing after the update of the edge")
	}
}

func TestNewTunnelOpensOnBothServers(t *testing.T) {
	c, agent, _ := start(t)
	e, err := c.AddEdge(t.Context(), "Iran", EdgeSecrets{Address: netip.MustParseAddr("192.0.2.9")})
	must(t, err)
	must(t, c.Sync(t.Context()))
	for len(c.kick) > 0 {
		<-c.kick
	}
	report := EdgeReport{Version: "0.1.6", Kinds: tunnel.Kinds}
	must(t, c.SaveEdgeReport(t.Context(), e.ID, report))
	if len(c.kick) != 1 {
		t.Fatal("this server does not learn that the edge knows a new tunnel")
	}
	<-c.kick
	must(t, c.Sync(t.Context()))
	if !slices.Contains(kinds(agent.desired.Tunnels), tunnel.BackPack) {
		t.Error("the new tunnel has no end on this server")
	}
	must(t, c.SaveEdgeReport(t.Context(), e.ID, report))
	if len(c.kick) != 0 {
		t.Error("every report starts all over")
	}
}

func TestChooseTunnels(t *testing.T) {
	c, _, _ := start(t)
	ctx := t.Context()
	e := edge(t, c, EdgeReport{Version: "0.1.6", Kinds: tunnel.Kinds})
	config, err := c.EdgeConfig(ctx, e.ID)
	must(t, err)
	if slices.ContainsFunc(config.Relay.Paths, func(p relay.Path) bool { return p.Rank != 0 }) {
		t.Error("the automatic mode prefers a tunnel")
	}
	choices := []TunnelChoice{
		{Kind: tunnel.BackPack, On: true, Port: 4001, Carrier: tunnel.Upload},
		{Kind: tunnel.Rathole, Port: 4002},
		{Kind: tunnel.GOST, On: true, Port: 4003, Reverse: true},
	}
	must(t, c.ChooseTunnels(ctx, e.ID, choices))
	config, err = c.EdgeConfig(ctx, e.ID)
	must(t, err)
	if got := kinds(config.Desired.Tunnels); !slices.Equal(got, []tunnel.Kind{tunnel.BackPack, tunnel.GOST}) {
		t.Fatalf("got %v", got)
	}
	first, second := config.Desired.Tunnels[0], config.Desired.Tunnels[1]
	if first.Port != 4001 || first.Carrier != tunnel.Upload || !second.Reverse || config.Relay.Paths[0].Rank >= config.Relay.Paths[1].Rank {
		t.Errorf("the settings did not arrive: %+v", config.Relay.Paths)
	}
	for name, edit := range map[string]func([]TunnelChoice) []TunnelChoice{
		"the port of a service": func(l []TunnelChoice) []TunnelChoice { l[0].Port = c.State().Settings.Ports[PortReality]; return l },
		"SSH":                   func(l []TunnelChoice) []TunnelChoice { l[0].Port = 22; return l },
		"one port twice":        func(l []TunnelChoice) []TunnelChoice { l[0].Port = l[2].Port; return l },
		"nothing switched on":   func(l []TunnelChoice) []TunnelChoice { l[0].On, l[2].On = false, false; return l },
		"one tunnel twice":      func(l []TunnelChoice) []TunnelChoice { return append(l, l[0]) },
		"an unknown carrier":    func(l []TunnelChoice) []TunnelChoice { l[0].Carrier = "icmp"; return l },
	} {
		if err := c.ChooseTunnels(ctx, e.ID, edit(slices.Clone(choices))); !errors.Is(err, ErrPort) && !errors.Is(err, ErrTunnels) {
			t.Errorf("%s: %v", name, err)
		}
	}
	must(t, c.ChooseTunnels(ctx, e.ID, nil))
	config, err = c.EdgeConfig(ctx, e.ID)
	must(t, err)
	if len(config.Desired.Tunnels) < 5 {
		t.Error("the automatic mode did not come back")
	}
}

func TestWorkingServerComesFirst(t *testing.T) {
	c, _, _ := start(t)
	edge(t, c, EdgeReport{Version: "0.1.6"})
	living := relay.Status{Name: string(tunnel.GOST), Quality: score.Quality{Known: true, Alive: true}}
	edge(t, c, EdgeReport{Version: "0.1.6", Paths: []relay.Status{living}})
	u := add(t, c, UserInput{Nickname: "a"})
	list := names(t, c, u)
	edges, err := c.Edges(t.Context())
	must(t, err)
	want := "VLESS REALITY (Iran 1)"
	if !edges[0].Carries(c.now()) {
		want = "VLESS REALITY (Iran 2)"
	}
	if list[0] != want {
		t.Errorf("the first link is %s, not %s", list[0], want)
	}
}

func TestPortsOfThePanelAndTheTunnelsStayFree(t *testing.T) {
	c, _, _ := start(t)
	c.Config.Listen = 41000
	ctx := t.Context()
	e := edge(t, c, EdgeReport{Version: "0.1.6", Kinds: tunnel.Kinds})
	for name, port := range map[string]uint16{
		"the panel": c.Config.Listen, "a tunnel": e.Tunnels[tunnel.GOST].Port,
	} {
		own := c.State().Settings
		own.Configs, own.Own = ConfigsBoth, []OwnConfig{{Name: "x", On: true, Port: port, Shape: xray.Shape{Protocol: xray.Shadowsocks, Cipher: xray.AES128}}}
		if err := c.SaveSettings(ctx, own); !errors.Is(err, ErrPort) {
			t.Errorf("a configuration takes the port of %s: %v", name, err)
		}
		ready := c.State().Settings.clone()
		ready.Ports[PortReality] = port
		if err := c.SaveSettings(ctx, ready); !errors.Is(err, ErrPort) {
			t.Errorf("a service takes the port of %s: %v", name, err)
		}
	}
}
