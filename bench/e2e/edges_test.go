//go:build e2e

package e2e

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/kazempour-dev/rozaneh/internal/api"
	"github.com/kazempour-dev/rozaneh/internal/driver/tunnel"
	"github.com/kazempour-dev/rozaneh/internal/edge"
	"github.com/kazempour-dev/rozaneh/internal/model"
	"github.com/kazempour-dev/rozaneh/internal/release"
)

// failover is the limit of the brief for finding another path.
const failover = 30 * time.Second

// database opens the file of a server from outside its container.
func database(t *testing.T, m machine) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+m.path("/var/lib/rozaneh/rozaneh.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// bootEdge starts a clean server in Iran that knows the public authorities.
func bootEdge(t *testing.T, name, system, addr string) machine {
	t.Helper()
	m := boot(t, name, system, "iran", addr)
	m.sh("cp /srv/world/acme-root.pem /usr/local/share/ca-certificates/acme.crt; update-ca-certificates >/dev/null")
	return m
}

func (p *panel) invite() api.Invitation {
	p.t.Helper()
	var i api.Invitation
	p.do("POST", "/edges/invitations", nil, &i)
	return i
}

func asRoot(command string) string { return strings.Replace(command, "sudo bash", "bash", 1) }

func (p *panel) edge(address string) (api.Edge, error) {
	var list []api.Edge
	if err := p.try("GET", "/edges", nil, &list); err != nil {
		return api.Edge{}, err
	}
	for _, e := range list {
		if e.Address == address {
			return e, nil
		}
	}
	return api.Edge{}, fmt.Errorf("no edge %s among %d", address, len(list))
}

func active(e api.Edge) string {
	for _, p := range e.Paths {
		if p.State == api.Lit {
			return string(p.ID)
		}
	}
	return ""
}

func describe(e api.Edge) string {
	var parts []string
	for _, p := range e.Paths {
		parts = append(parts, fmt.Sprintf("%s=%s/%dms/%d%%/%s", p.ID, p.State, p.RTT, p.Loss, p.Cause))
	}
	return strings.Join(parts, " ") + " " + e.Problem
}

func (p *panel) waitForPaths(t *testing.T, address string, want ...tunnel.Kind) {
	t.Helper()
	took := eventually(t, 60*time.Second, "paths of "+address, func() error {
		e, err := p.edge(address)
		if err != nil {
			return err
		}
		good := map[tunnel.Kind]bool{}
		for _, path := range e.Paths {
			good[path.ID] = path.State == api.Lit || path.State == api.Ready || path.State == api.Weak
		}
		for _, kind := range want {
			if !good[kind] {
				return fmt.Errorf("%s", describe(e))
			}
		}
		return nil
	})
	t.Logf("all paths of %s work after %s", address, took.Round(time.Second))
}

func refused(t *testing.T, m machine, what, command string) {
	t.Helper()
	out, err := m.try("set -eo pipefail; " + command)
	if err == nil {
		t.Errorf("%s was accepted:\n%s", what, out)
	}
	t.Logf("%s: %s", what, strings.ReplaceAll(strings.TrimSpace(out), "\n", " | "))
}

// server is a finished exit with every service and one user.
func server(t *testing.T, system string) (p *panel, world machine, u api.User) {
	t.Helper()
	world, _ = outside(t)
	exit := boot(t, "exit", system, "abroad", exitAddr)
	p = installServer(t, exit, fromMirror, "")
	p.setUp()
	p.switchOn(model.OpenConnect, model.OpenVPN)
	addDNSDomain(t, p, world, "quiet.bench")
	p.healthy()
	return p, world, p.addUser("somebody", model.Reality, model.XHTTP, model.Trojan, model.Hysteria2, model.AmneziaWG, model.OpenConnect, model.OpenVPN, model.DNS, model.Telegram)
}

// TestOnlineEdge joins a server in Iran with the command of the panel and then
// takes one path after another away from it.
func TestOnlineEdge(t *testing.T) {
	p, _, u := server(t, "noble")
	iran := bootEdge(t, "edge", "jammy", edgeAddr)
	client := boot(t, "client", "tools", "iran", clientAddr)

	invitation := p.invite()
	mistyped := []byte(invitation.Code)
	mistyped[4], mistyped[5] = mistyped[5]+1, mistyped[4]
	refused(t, iran, "a mistyped code", asRoot(strings.Replace(invitation.Command, invitation.Code, string(mistyped), 1)))
	start := time.Now()
	iran.sh("set -o pipefail; " + asRoot(invitation.Command))
	p.waitForPaths(t, edgeAddr, tunnel.GOST, tunnel.GOSTWS, tunnel.Rathole, tunnel.BackPack, tunnel.Hysteria2)
	t.Logf("joined after %s", time.Since(start).Round(time.Second))
	for _, m := range []machine{p.machine, iran} {
		if method := strings.TrimSpace(m.sh("cat /proc/sys/net/ipv4/tcp_congestion_control")); method != "bbr" {
			t.Errorf("%s sends with %s", m.name, method)
		}
	}
	other := bootEdge(t, "edge2", "noble", edge2Addr)
	refused(t, other, "a used code", asRoot(invitation.Command))
	expired := p.invite()
	if _, err := database(t, p.machine).Exec("UPDATE pairings SET expires_at = 1 WHERE id = ?", expired.ID); err != nil {
		t.Fatal(err)
	}
	refused(t, other, "an expired code", asRoot(expired.Command))
	other.stop()

	t.Run("only through Iran", func(t *testing.T) { onlyIran(t, p, u) })
	t.Run("services", func(t *testing.T) { throughEdge(t, p, client, u) })
	t.Run("devices", func(t *testing.T) { devicesThroughEdge(t, p, client, u) })
	t.Run("conditions", func(t *testing.T) { conditions(t, p, iran, client, u) })
	t.Run("nothing about users on the edge", func(t *testing.T) { edgeKnowsNobody(t, p, iran, u) })
}

// onlyIran looks for the address of the server abroad in the links of a user.
func onlyIran(t *testing.T, p *panel, u api.User) {
	p.t = t
	shown := func() (n int) {
		for _, x := range p.links(u.ID).Profiles {
			if strings.Contains(x.Text+x.Address, exitAddr) {
				n++
			}
		}
		return n
	}
	if n := shown(); n != 0 {
		t.Errorf("%d links lead straight abroad", n)
	}
	edit := func(direct bool) {
		p.do("PUT", "/users/"+u.ID, map[string]any{"nickname": u.Nickname, "bundle": u.Bundle, "services": u.Services, "quota": u.Quota, "period": u.Period, "devices": u.Devices, "direct": direct}, nil)
	}
	edit(true)
	if shown() == 0 {
		t.Error("the exception for one user gives no direct links")
	}
	edit(false)
}

// toEdge forbids the direct way, so that only the server in Iran can help.
const (
	clientOnlyEdge = "ip saddr { " + clientAddr + ", " + client2Addr + " } ip daddr " + exitAddr + " drop"
	betweenServers = "ip saddr { " + exitAddr + ", " + edgeAddr + " } ip daddr { " + exitAddr + ", " + edgeAddr + " } "
)

func throughEdge(t *testing.T, p *panel, client machine, u api.User) {
	client.t = t
	rule(t, clientOnlyEdge)
	defer clearRules(t)
	defer client.disconnect()
	link := func(id model.ServiceID, match string) string { return p.profile(u.ID, id, match).Text }
	for _, id := range []model.ServiceID{model.Reality, model.XHTTP, model.Trojan} {
		xrayClient(t, client, link(id, "Iran"))
		must(t, client, string(id)+" through Iran", socks, exitAddr)
		client.disconnect()
	}
	page := p.links(u.ID).Page
	singBoxClient(t, client, page, p.profile(u.ID, model.Hysteria2, "Iran").Name)
	must(t, client, "Hysteria 2 through Iran", socks, exitAddr)
	client.disconnect()
	amneziaClient(t, client, link(model.AmneziaWG, "Iran"))
	must(t, client, "AmneziaWG through Iran", "", exitAddr)
	client.disconnect()
	for _, network := range []string{"UDP", "TCP"} {
		for _, x := range p.links(u.ID).Profiles {
			if x.Service == model.OpenVPN && strings.Contains(x.Name, "Iran") && strings.Contains(x.Name, network) {
				openVPNClient(client, x.Text)
				must(t, client, x.Name, "", exitAddr)
				client.disconnect()
			}
		}
	}
}

// devicesThroughEdge counts two phones behind the server in Iran, and holds the
// user back when only one is allowed.
func devicesThroughEdge(t *testing.T, p *panel, phone machine, u api.User) {
	phone.t = t
	rule(t, clientOnlyEdge)
	defer clearRules(t)
	second := boot(t, "client2", "tools", "iran", client2Addr)
	defer second.stop()
	defer phone.disconnect()
	page := p.links(u.ID).Page
	p.waitForNobody(t, u.ID)
	ways := []struct {
		name, how string
		connect   func(client machine)
	}{
		{"VLESS REALITY", socks, func(client machine) { xrayClient(t, client, p.profile(u.ID, model.Reality, "Iran").Text) }},
		{"Hysteria 2", socks, func(client machine) { singBoxClient(t, client, page, p.profile(u.ID, model.Hysteria2, "Iran").Name) }},
		{"OpenVPN", "", func(client machine) {
			for _, x := range p.links(u.ID).Profiles {
				if x.Service == model.OpenVPN && strings.Contains(x.Name, "Iran") && strings.Contains(x.Name, "UDP") {
					openVPNClient(client, x.Text)
				}
			}
		}},
	}
	for _, w := range ways {
		for i, client := range []machine{phone, second} {
			w.connect(client)
			must(t, client, w.name, w.how, exitAddr)
			client.stream(w.how)
			p.shows(t, u.ID, w.name, i+1, i+1)
		}
		for _, client := range []machine{phone, second} {
			client.sh("systemctl stop stream")
			client.disconnect()
		}
		p.waitForNobody(t, u.ID)
	}

	limited := p.addUser("only one", model.Reality)
	p.do("PUT", "/users/"+limited.ID, map[string]any{"nickname": "only one", "bundle": "everyday", "services": []model.ServiceID{model.Reality}, "quota": 0, "period": "once", "devices": 1}, nil)
	for _, client := range []machine{phone, second} {
		xrayClient(t, client, p.profile(limited.ID, model.Reality, "Iran").Text)
		must(t, client, "one of two", socks, exitAddr)
		client.stream(socks)
		client.daemon("busy", "bash -c \"while sleep 5; do curl -s --max-time 4 -o /dev/null "+socks+"https://secret-site.bench/ip; done\"")
	}
	took := eventually(t, 4*time.Minute, "the limit holds through Iran", func() error {
		var now api.User
		if err := p.try("GET", "/users/"+limited.ID, nil, &now); err != nil {
			return err
		}
		if !now.Crowded {
			return fmt.Errorf("%d devices of %d", now.Connected, now.Devices)
		}
		return nil
	})
	t.Logf("held back after %s", took.Round(time.Second))
	// The panel knows it a moment before the cores do.
	took = eventually(t, 15*time.Second, "the cores hold the user back", func() error {
		if visit(phone, socks, exitAddr) == nil {
			return errors.New("the user still connects")
		}
		return nil
	})
	t.Logf("the cores follow after %s", took.Round(time.Millisecond))
	for range 5 {
		if visit(phone, socks, exitAddr) == nil {
			t.Error("a user with too many devices connects again")
		}
	}
	for _, client := range []machine{phone, second} {
		client.sh("systemctl stop busy")
		// The stream may be gone already: it ends with the access.
		_, _ = client.try("systemctl stop stream")
	}
	p.act("delete", limited)
}

// certificateNames are what a filter can read in the first packet of the TLS tunnels.
func certificateNames(t *testing.T, iran machine) []string {
	t.Helper()
	var memory []edge.Membership
	if err := json.Unmarshal([]byte(iran.read("/var/lib/rozaneh/edge.json")), &memory); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, x := range memory[0].Config.Desired.Tunnels {
		if x.Kind == tunnel.GOST || x.Kind == tunnel.GOSTWS {
			names = append(names, x.ServerName)
		}
	}
	if len(names) != 2 {
		t.Fatalf("names of the TLS tunnels: %v", names)
	}
	return names
}

func conditions(t *testing.T, p *panel, iran, client machine, u api.User) {
	client.t = t
	defer clearRules(t)
	defer client.disconnect()
	xrayClient(t, client, p.profile(u.ID, model.Reality, "Iran").Text)

	resetNames := func(add bool) {
		for _, name := range certificateNames(t, iran) {
			for _, way := range []string{"-d", "-s"} {
				verb := map[bool]string{true: "-I", false: "-D"}[add]
				host(t, fmt.Sprintf("iptables %s FORWARD -p tcp %s %s -m string --algo bm --string %s -j REJECT --reject-with tcp-reset", verb, way, exitAddr, name))
			}
		}
	}
	list := []struct {
		name  string
		netem string
		rules []string
		names bool
		// paths are the only ones that can work, if some cannot.
		paths []tunnel.Kind
		// closed are the ones that the panel must show as closed.
		closed []tunnel.Kind
	}{
		{name: "5 % loss", netem: "loss 5%"},
		{name: "15 % loss", netem: "loss 15%"},
		{name: "30 % loss", netem: "loss 30%"},
		{name: "300 ms delay", netem: "delay 150ms"},
		{name: "jitter", netem: "delay 60ms 50ms"},
		{name: "UDP dropped", rules: []string{betweenServers + "meta l4proto udp drop"}, closed: []tunnel.Kind{tunnel.Hysteria2}},
		{name: "UDP slowed down", rules: []string{betweenServers + "meta l4proto udp limit rate over 8 kbytes/second drop"}},
		{name: "TLS reset by name", names: true, rules: []string{betweenServers + "meta l4proto udp drop"}, paths: []tunnel.Kind{tunnel.Rathole, tunnel.BackPack}, closed: []tunnel.Kind{tunnel.GOST, tunnel.GOSTWS, tunnel.Hysteria2}},
		{name: "TCP connects but carries no data", rules: []string{betweenServers + "meta l4proto tcp meta length > 100 drop"}, paths: []tunnel.Kind{tunnel.Hysteria2}, closed: []tunnel.Kind{tunnel.GOST, tunnel.GOSTWS, tunnel.Rathole, tunnel.BackPack}},
		{name: "exit address blocked", rules: []string{betweenServers + "drop"}, paths: []tunnel.Kind{tunnel.DNS}, closed: []tunnel.Kind{tunnel.GOST, tunnel.GOSTWS, tunnel.Rathole, tunnel.BackPack, tunnel.Hysteria2}},
		{name: "only DNS resolvers", rules: onlyResolvers, paths: []tunnel.Kind{tunnel.DNS}},
	}
	for _, c := range list {
		t.Run(c.name, func(t *testing.T) {
			client.t = t
			clearRules(t)
			rule(t, clientOnlyEdge)
			p.waitForPaths(t, edgeAddr, tunnel.GOST, tunnel.GOSTWS, tunnel.Rathole, tunnel.BackPack, tunnel.Hysteria2)
			must(t, client, "before", socks, exitAddr)
			rule(t, append([]string{clientOnlyEdge}, c.rules...)...)
			if c.netem != "" {
				line(t, c.netem)
			}
			if c.names {
				resetNames(true)
				defer resetNames(false)
				// Filters read the first packet of new connections only.
				iran.sh("systemctl restart 'rozaneh-tunnel-gost*'")
			}
			took := eventually(t, failover, "a page while "+c.name, func() error { return smallPage(client) })
			t.Logf("a page opens %s after the change", took.Round(100*time.Millisecond))
			eventually(t, 2*failover, "the panel shows the change", func() error {
				e, err := p.edge(edgeAddr)
				if err != nil {
					return err
				}
				if len(c.paths) > 0 && !slices.Contains(c.paths, tunnel.Kind(active(e))) {
					return fmt.Errorf("not %v: %s", c.paths, describe(e))
				}
				for _, path := range e.Paths {
					if slices.Contains(c.closed, path.ID) && path.State != api.Closed {
						return fmt.Errorf("%s is not closed: %s", path.ID, describe(e))
					}
				}
				return nil
			})
			// The way must hold, not only open once.
			good := 0
			for range 10 {
				if smallPage(client) == nil {
					good++
				}
			}
			t.Logf("%d of 10 pages open", good)
			if good < 9 {
				t.Errorf("only %d of 10 pages open", good)
			}
			if e, err := p.edge(edgeAddr); err == nil {
				t.Logf("the panel shows: %s", describe(e))
			}
		})
	}
}

// edgeKnowsNobody looks for anything that names a user in the files, the
// memory of the services and the log of a server in Iran.
func edgeKnowsNobody(t *testing.T, p *panel, iran machine, u api.User) {
	iran.t = t
	page := strings.Split(strings.Trim(p.links(u.ID).Page, "/"), "/")
	secrets := []string{u.Nickname, page[len(page)-1], clientAddr}
	for _, x := range p.links(u.ID).Profiles {
		if x.Password != "" {
			secrets = append(secrets, x.Password)
		}
	}
	// The words come in a file, because the log of the machine keeps the commands of this test.
	iran.write("/root/words", []byte(strings.Join(secrets, "\n")+"\n"))
	out, _ := iran.try("grep -rnoFf /root/words /var/lib/rozaneh* /etc/rozaneh* /run/rozaneh* /var/log/*.log 2>/dev/null; journalctl --no-pager | grep -oFf /root/words")
	if strings.TrimSpace(out) != "" {
		t.Errorf("the edge knows: %s", out)
	}
	t.Logf("searched for %d values", len(secrets))
}

// blockedOut is a server in Iran without any way to the world. Only the server abroad can call it.
const blockedOut = "ip saddr " + edge2Addr + " ip daddr != 11.2.0.0/24 ct state new drop"

// TestOfflineEdge joins a server that cannot reach anything, with a file and a reply code.
func TestOfflineEdge(t *testing.T) {
	p, _, u := server(t, "bookworm")
	iran := bootEdge(t, "edge2", "bookworm", edge2Addr)
	client := boot(t, "client", "tools", "iran", clientAddr)
	// Ordinary images bring nftables; the small file system of the bench does not.
	iran.sh("apt-get update -qq && apt-get install -qqy nftables >/dev/null 2>&1")
	border := []string{blockedOut, clientOnlyEdge}
	rule(t, border...)
	defer clearRules(t)

	var bundle []byte
	p.do("GET", "/files/edge/amd64", nil, &bundle)
	iran.write("/root/edge.tar.gz", bundle)
	out := iran.sh("tar -xzf edge.tar.gz; bash rozaneh-edge/run.sh --address " + edge2Addr)
	reply := regexp.MustCompile(`RY-[0-9A-Z-]{20,}`).FindString(out)
	if reply == "" {
		t.Fatalf("no reply code:\n%s", out)
	}
	t.Logf("a file of %d MB, a reply code of %d characters", len(bundle)>>20, len(reply))
	accept := func(code string) error {
		return p.try("POST", "/edges/replies", map[string]string{"code": code}, nil)
	}
	last := reply[len(reply)-1:]
	other := "7"
	if last == other {
		other = "8"
	}
	if err := accept(reply[:len(reply)-1] + other); err == nil {
		t.Error("a mistyped reply code was accepted")
	} else {
		t.Logf("a mistyped reply code: %v", err)
	}
	if err := accept(reply); err != nil {
		t.Fatal(err)
	}
	if err := accept(reply); err == nil {
		t.Error("a reply code was accepted twice")
	} else {
		t.Logf("a used reply code: %v", err)
	}
	p.waitForPaths(t, edge2Addr, tunnel.GOST, tunnel.GOSTWS, tunnel.Rathole, tunnel.BackPack)
	xrayClient(t, client, p.profile(u.ID, model.Reality, "Iran").Text)
	must(t, client, "through a server that cannot call out", socks, exitAddr)
	client.disconnect()

	p.do("POST", "/versions/update", map[string]string{"version": nextVersion}, nil)
	p.waitForVersion(nextVersion, release.Done)
	eventually(t, 2*time.Minute, "the edge speaks to the new version", func() error {
		e, err := p.edge(edge2Addr)
		if err != nil || !e.Online || !e.Behind {
			return fmt.Errorf("online %v, behind %v: %w", e.Online, e.Behind, err)
		}
		return nil
	})
	p.waitForPaths(t, edge2Addr, tunnel.GOST)
	p.orderUpdate(t, edge2Addr, release.Done)
	p.waitForPaths(t, edge2Addr, tunnel.GOST, tunnel.GOSTWS, tunnel.Rathole, tunnel.BackPack)
	xrayClient(t, client, p.profile(u.ID, model.Reality, "Iran").Text)
	must(t, client, "after the update of a server that cannot call out", socks, exitAddr)
	client.disconnect()
}
