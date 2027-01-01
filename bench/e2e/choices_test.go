//go:build e2e

package e2e

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/api"
	"github.com/kazempour-dev/rozaneh/internal/core"
	"github.com/kazempour-dev/rozaneh/internal/driver/tunnel"
	"github.com/kazempour-dev/rozaneh/internal/driver/xray"
	"github.com/kazempour-dev/rozaneh/internal/model"
)

// TestOwnConfigs gives users configurations made by hand, a brand and a chosen
// login, and connects real clients with them, directly and through Iran.
func TestOwnConfigs(t *testing.T) {
	outside(t)
	exit := boot(t, "exit", "noble", "abroad", exitAddr)
	p := installServer(t, exit, fromMirror, "")
	p.setUp()
	iran := bootEdge(t, "edge", "noble", edgeAddr)
	client := boot(t, "client", "tools", "iran", clientAddr)
	iran.sh("set -o pipefail; " + asRoot(p.invite().Command))
	p.waitForPaths(t, edgeAddr, tunnel.GOST, tunnel.GOSTWS, tunnel.Rathole, tunnel.BackPack, tunnel.Hysteria2)
	p.switchOn(model.OpenConnect, model.Shadowsocks)

	shapes := map[string]xray.Shape{
		"Vision":      {Protocol: xray.VLESS, Transport: xray.Raw, Security: xray.WithReality, Vision: true},
		"VLESS TLS":   {Protocol: xray.VLESS, Transport: xray.Raw, Security: xray.WithTLS},
		"VLESS gRPC":  {Protocol: xray.VLESS, Transport: xray.GRPC, Security: xray.WithReality, Path: "/quiet"},
		"VLESS WS":    {Protocol: xray.VLESS, Transport: xray.WebSocket, Security: xray.WithTLS, Path: "/chat"},
		"VLESS XHTTP": {Protocol: xray.VLESS, Transport: xray.XHTTPWay, Security: xray.WithTLS, Path: "/files"},
		"Trojan Real": {Protocol: xray.Trojan, Transport: xray.Raw, Security: xray.WithReality},
		"Trojan UP":   {Protocol: xray.Trojan, Transport: xray.Upgrade, Security: xray.WithTLS, Path: "/up"},
		"Trojan gRPC": {Protocol: xray.Trojan, Transport: xray.GRPC, Security: xray.WithTLS, Path: "/calls"},
		"SS 128":      {Protocol: xray.Shadowsocks, Cipher: xray.AES128},
		"SS 256":      {Protocol: xray.Shadowsocks, Cipher: xray.AES256},
		"SS ChaCha":   {Protocol: xray.Shadowsocks, Cipher: xray.ChaCha20},
	}
	names := slices.Sorted(maps.Keys(shapes))
	settings := p.settings()
	settings.Brand, settings.Website, settings.Configs = "@bench", "https://site.bench/me", core.ConfigsBoth
	for i, name := range names {
		own := core.OwnConfig{Name: name, On: true, Port: uint16(36001 + i), Shape: shapes[name]}
		if own.Protocol != xray.Shadowsocks {
			own.Fingerprint = "chrome"
		}
		if own.Security == xray.WithReality {
			own.Site = "target.bench:443"
		}
		settings.Own = append(settings.Own, own)
	}
	p.do("PUT", "/settings", settings, nil)
	p.healthy()

	const username, password = "sara", "Own.Pass@2027"
	var u api.User
	p.do("POST", "/users", map[string]any{
		"nickname": "somebody", "bundle": "everyday", "services": []model.ServiceID{model.Reality, model.XHTTP, model.Trojan, model.Shadowsocks, model.OpenConnect},
		"quota": 0, "period": "once", "devices": 3, "direct": true, "username": username, "password": password,
	}, &u)
	page := p.links(u.ID).Page
	find := func(name string, iran bool) (string, string, model.ServiceID) {
		t.Helper()
		for _, x := range p.links(u.ID).Profiles {
			if strings.HasPrefix(x.Name, "@bench - "+name) && strings.Contains(x.Name, "Iran") == iran {
				return x.Name, x.Text, x.Service
			}
		}
		t.Fatalf("no link for %q through Iran: %v", name, iran)
		return "", "", ""
	}

	for _, throughIran := range []bool{false, true} {
		t.Run("through Iran "+strconv.FormatBool(throughIran), func(t *testing.T) {
			client.t = t
			if throughIran {
				rule(t, clientOnlyEdge)
				defer clearRules(t)
			}
			for _, name := range append([]string{"Shadowsocks"}, names...) {
				full, text, _ := find(name, throughIran)
				xrayClient(t, client, text)
				must(t, client, full, socks, exitAddr)
				if !throughIran {
					forbidden(t, client, socks)
				}
				client.disconnect()
			}
		})
	}
	client.t = t
	full, _, _ := find("Shadowsocks", false)
	mihomoClient(t, client, page, full)
	must(t, client, full+" with mihomo", socks, exitAddr)
	udpThrough(t, client)
	client.disconnect()
	full, _, _ = find("VLESS gRPC", false)
	singBoxClient(t, client, page, full)
	must(t, client, full+" with sing-box", socks, exitAddr)
	client.disconnect()

	t.Run("a chosen login", func(t *testing.T) {
		client.t = t
		x := p.profile(u.ID, model.OpenConnect, "")
		if x.Username != username || x.Password != password {
			t.Errorf("the page shows %q and %q", x.Username, x.Password)
		}
		openConnectClient(t, client, x, page)
		must(t, client, "OpenConnect with a chosen login", "", exitAddr)
		client.disconnect()
		if p.try("POST", "/users", map[string]any{"nickname": "twin", "bundle": "everyday", "services": []string{}, "quota": 0, "period": "once", "devices": 1, "username": username}, nil) == nil {
			t.Error("two users have one username")
		}
	})
	t.Run("only the owner's", func(t *testing.T) {
		p.t, client.t = t, t
		now := p.settings()
		now.Configs = core.ConfigsManual
		p.do("PUT", "/settings", now, nil)
		for _, x := range p.links(u.ID).Profiles {
			if strings.Contains(x.Name, "VLESS REALITY") {
				t.Errorf("a ready-made link remains: %s", x.Name)
			}
		}
		_, text, _ := find("Vision", false)
		xrayClient(t, client, text)
		must(t, client, "after the change", socks, exitAddr)
		client.disconnect()
	})
}

// udpThrough sends a question over the UDP of a SOCKS proxy.
func udpThrough(t *testing.T, client machine) {
	t.Helper()
	client.sh(`python3 -c '
import socket, struct
c = socket.create_connection(("127.0.0.1", 1080), 5); c.sendall(b"\5\1\0"); assert c.recv(2) == b"\5\0"
c.sendall(b"\5\3\0\1" + bytes(6)); port = struct.unpack("!H", c.recv(10)[8:10])[0]
s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM); s.settimeout(3)
for i in range(5):
    s.sendto(bytes(3) + b"\1" + socket.inet_aton("` + worldAddr + `") + struct.pack("!H", 7) + b"ping", ("127.0.0.1", port))
    try:
        assert s.recv(200).endswith(b"ping"); break
    except socket.timeout: pass
else: raise SystemExit("no UDP answer")'`)
}

func (p *panel) choose(t *testing.T, e api.Edge, choices []core.TunnelChoice) {
	t.Helper()
	if err := p.try("PUT", "/edges/"+e.ID+"/tunnels", map[string]any{"tunnels": choices}, nil); err != nil {
		t.Fatal(err)
	}
}

// TestChosenTunnels puts the tunnels of a server in Iran under the control of the owner.
func TestChosenTunnels(t *testing.T) {
	p, _, u := server(t, "noble")
	iran := bootEdge(t, "edge", "noble", edgeAddr)
	client := boot(t, "client", "tools", "iran", clientAddr)
	iran.sh("set -o pipefail; " + asRoot(p.invite().Command))
	p.waitForPaths(t, edgeAddr, tunnel.GOST, tunnel.GOSTWS, tunnel.Rathole, tunnel.BackPack, tunnel.Hysteria2)
	e, err := p.edge(edgeAddr)
	if err != nil {
		t.Fatal(err)
	}
	if !e.Selects || e.Manual || len(e.Tunnels) != len(tunnel.Kinds) {
		t.Fatalf("selects %v, manual %v, %d tunnels", e.Selects, e.Manual, len(e.Tunnels))
	}
	rule(t, clientOnlyEdge)
	defer clearRules(t)

	pick := func(change func(*core.TunnelChoice)) []core.TunnelChoice {
		list := slices.Clone(e.Tunnels)
		for i := range list {
			change(&list[i])
		}
		return list
	}
	lit := func(t *testing.T, kind tunnel.Kind) {
		t.Helper()
		took := eventually(t, 60*time.Second, "traffic through "+string(kind), func() error {
			now, err := p.edge(edgeAddr)
			if err != nil {
				return err
			}
			if active(now) != string(kind) {
				return fmt.Errorf("%s", describe(now))
			}
			return nil
		})
		t.Logf("traffic goes through %s after %s", kind, took.Round(time.Second))
	}

	for i, carrier := range tunnel.Carriers {
		t.Run("BackPack as "+string(carrier), func(t *testing.T) {
			client.t = t
			p.choose(t, e, pick(func(c *core.TunnelChoice) {
				c.On = c.Kind == tunnel.BackPack
				if c.On {
					c.Port, c.Carrier = uint16(4440+i), carrier
				}
			}))
			// Until the change arrives, the panel still shows the tunnel of the step before.
			eventually(t, 30*time.Second, "the chosen port", func() error {
				if out := iran.sh("ss -Hltn"); !strings.Contains(out, ":"+strconv.Itoa(4440+i)+" ") {
					return fmt.Errorf("the server in Iran listens on\n%s", out)
				}
				return nil
			})
			lit(t, tunnel.BackPack)
			xrayClient(t, client, p.profile(u.ID, model.Reality, "Iran").Text)
			must(t, client, "through BackPack", socks, exitAddr)
			client.disconnect()
		})
	}
	t.Run("BackPack stays in its cage", func(t *testing.T) { caged(t, p, iran) })
	t.Run("the order of the owner", func(t *testing.T) {
		client.t = t
		rank := map[tunnel.Kind]int{tunnel.Rathole: 0, tunnel.GOSTWS: 1, tunnel.GOST: 2, tunnel.BackPack: 3, tunnel.Hysteria2: 4, tunnel.DNS: 5}
		list := pick(func(*core.TunnelChoice) {})
		slices.SortFunc(list, func(a, b core.TunnelChoice) int { return rank[a.Kind] - rank[b.Kind] })
		p.choose(t, e, list)
		lit(t, tunnel.Rathole)
		xrayClient(t, client, p.profile(u.ID, model.Reality, "Iran").Text)
		must(t, client, "the first tunnel", socks, exitAddr)
		first := list[0].Port
		rule(t, clientOnlyEdge, fmt.Sprintf("tcp dport %d drop", first), fmt.Sprintf("tcp sport %d drop", first))
		took := eventually(t, failover, "the next tunnel takes over", func() error { return smallPage(client) })
		t.Logf("a page opens %s after the first tunnel was blocked", took.Round(100*time.Millisecond))
		lit(t, tunnel.GOSTWS)
		rule(t, clientOnlyEdge)
		lit(t, tunnel.Rathole)
		client.disconnect()
	})
	t.Run("back to automatic", func(t *testing.T) {
		p.choose(t, e, nil)
		p.waitForPaths(t, edgeAddr, tunnel.GOST, tunnel.GOSTWS, tunnel.Rathole, tunnel.BackPack, tunnel.Hysteria2)
		if now, err := p.edge(edgeAddr); err != nil || now.Manual {
			t.Errorf("still manual: %v", err)
		}
	})
}

// caged checks the user of BackPack on both servers. The other end of this
// tunnel names the address that is opened, so the firewall must hold it.
func caged(t *testing.T, p *panel, iran machine) {
	exit := p.machine
	exit.t, iran.t = t, t
	reach := func(m machine, user, address string, port int) bool {
		_, err := m.tryFor(10*time.Second, fmt.Sprintf("setpriv --reuid %s --clear-groups timeout 3 bash -c 'echo >/dev/tcp/%s/%d'", user, address, port))
		return err == nil
	}
	panelPort, _ := strconv.Atoi(strings.Split(strings.Split(p.url, "/")[2], ":")[1])
	if !reach(exit, "nobody", "127.0.0.1", panelPort) || !reach(exit, "nobody", worldAddr, 443) {
		t.Fatal("the check cannot reach what is open")
	}
	for _, x := range []struct {
		address string
		port    int
	}{{"127.0.0.1", panelPort}, {exitAddr, panelPort}, {worldAddr, 443}, {"10.0.2.2", 22}, {edgeAddr, 22}} {
		if reach(exit, tunnel.BackPackUser, x.address, x.port) {
			t.Errorf("BackPack on the server abroad reaches %s:%d", x.address, x.port)
		}
	}
	if reach(iran, tunnel.BackPackUser, worldAddr, 443) {
		t.Error("BackPack on the server in Iran reaches the internet")
	}
}
