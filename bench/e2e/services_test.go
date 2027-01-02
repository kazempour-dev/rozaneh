//go:build e2e

package e2e

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/api"
	"github.com/kazempour-dev/rozaneh/internal/device"
	"github.com/kazempour-dev/rozaneh/internal/model"
)

// TestServices goes from a clean server to a connected client with one
// command, three answers and one link, and then through every service.
func TestServices(t *testing.T) {
	world, _ := outside(t)
	for _, system := range []string{"noble", "resolute"} {
		t.Run(system, func(t *testing.T) { services(t, world, system) })
	}
}

func services(t *testing.T, world machine, system string) {
	exit := boot(t, "exit", system, "abroad", exitAddr)
	client := boot(t, "client", "tools", "iran", clientAddr)

	start := time.Now()
	p := installServer(t, exit, fromMirror, "")
	if p.fingerprint != "" {
		t.Fatal("the installer did not get a trusted certificate for the address")
	}
	first := p.setUp()
	xrayClient(t, client, p.profile(first.ID, model.Reality, "").Text)
	must(t, client, "first user over VLESS REALITY", socks, exitAddr)
	t.Logf("from the command to the first connected client: %s", time.Since(start).Round(time.Second))
	client.disconnect()

	p.switchOn(model.OpenConnect, model.OpenVPN)
	addDNSDomain(t, p, world, "quiet.bench")
	p.healthy()
	u := p.addUser("somebody", model.Reality, model.XHTTP, model.Trojan, model.Hysteria2, model.AmneziaWG, model.OpenConnect, model.OpenVPN, model.DNS)
	page := p.links(u.ID).Page
	link := func(id model.ServiceID, match string) string { return p.profile(u.ID, id, match).Text }

	proxies := map[string]func(){
		"VLESS REALITY with Xray":     func() { xrayClient(t, client, link(model.Reality, "")) },
		"VLESS XHTTP with Xray":       func() { xrayClient(t, client, link(model.XHTTP, "")) },
		"Trojan with Xray":            func() { xrayClient(t, client, link(model.Trojan, "")) },
		"VLESS REALITY with sing-box": func() { singBoxClient(t, client, page, p.profile(u.ID, model.Reality, "").Name) },
		"Trojan with sing-box":        func() { singBoxClient(t, client, page, p.profile(u.ID, model.Trojan, "").Name) },
		"Hysteria 2 with sing-box":    func() { singBoxClient(t, client, page, p.profile(u.ID, model.Hysteria2, "").Name) },
		"VLESS REALITY with mihomo":   func() { mihomoClient(t, client, page, p.profile(u.ID, model.Reality, "").Name) },
		"Hysteria 2 with mihomo":      func() { mihomoClient(t, client, page, p.profile(u.ID, model.Hysteria2, "").Name) },
	}
	for name, connect := range proxies {
		t.Run(name, func(t *testing.T) {
			client.t = t
			connect()
			must(t, client, name, socks, exitAddr)
			forbidden(t, client, socks)
			client.disconnect()
		})
	}
	vpns := map[string]func(){
		"AmneziaWG":   func() { amneziaClient(t, client, link(model.AmneziaWG, "")) },
		"OpenVPN UDP": func() { openVPNClient(client, link(model.OpenVPN, "UDP")) },
		"OpenVPN TCP": func() { openVPNClient(client, link(model.OpenVPN, "TCP")) },
		"OpenConnect": func() { openConnectClient(t, client, p.profile(u.ID, model.OpenConnect, ""), page) },
	}
	for name, connect := range vpns {
		t.Run(name, func(t *testing.T) {
			client.t = t
			connect()
			must(t, client, name, "", exitAddr)
			forbidden(t, client, "")
			udpWorks(t, client)
			client.disconnect()
		})
	}
	for _, kind := range []string{"DNS 1", "DNS 2"} {
		t.Run(kind+" with SlipNet", func(t *testing.T) {
			client.t = t
			slipnetClient(client, link(model.DNS, kind))
			took := eventually(t, 60*time.Second, kind, func() error { return smallPage(client) })
			t.Logf("a small page after %s", took.Round(100*time.Millisecond))
			forbidden(t, client, socks)
			client.disconnect()
		})
	}
	t.Run("open connections end with the access", func(t *testing.T) { cutOff(t, p, client, u, page) })
	t.Run("limits", func(t *testing.T) { client.t = t; limits(t, p, client, u) })
}

func addDNSDomain(t *testing.T, p *panel, world machine, domain string) {
	t.Helper()
	var d api.DNSDomain
	p.do("POST", "/dns", map[string]string{"domain": domain}, &d)
	for _, r := range d.Records {
		addRecord(t, world, r.Type, r.Name, r.Value)
	}
	eventually(t, 40*time.Second, "the wizard sees the records", func() error {
		var checks []struct{ Address, Data bool }
		if err := p.try("POST", "/dns/"+domain+"/check", nil, &checks); err != nil {
			return err
		}
		if len(checks) != 1 || !checks[0].Address || !checks[0].Data {
			return fmt.Errorf("%+v", checks)
		}
		return nil
	})
}

func smallPage(client machine) error {
	out, err := client.tryFor(40*time.Second, "curl -fsS --max-time 30 "+socks+"https://secret-site.bench/")
	if err != nil {
		return fmt.Errorf("%w: %s", err, out)
	}
	if !strings.Contains(out, "hello from outside") {
		return fmt.Errorf("another page: %s", out)
	}
	return nil
}

// forbidden checks that a way does not lead into the server or its networks, nor to mail servers.
func forbidden(t *testing.T, client machine, how string) {
	t.Helper()
	for _, target := range []string{"127.0.0.1:22", "169.254.169.254:80", "10.0.2.2:80", "11.1.0.10:25"} {
		out, _ := client.tryFor(20*time.Second, "curl -sS -o /dev/null -w '%{http_code}' --max-time 4 "+how+"http://"+target+"/ 2>/dev/null")
		if code := strings.TrimSpace(out); code != "000" && code != "" {
			t.Errorf("a client reached %s: %s", target, code)
		}
	}
}

func udpWorks(t *testing.T, client machine) {
	t.Helper()
	client.sh(`python3 -c '
import socket
s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM); s.settimeout(3)
for i in range(5):
    s.sendto(b"ping", ("` + worldAddr + `", 7))
    try:
        assert s.recv(100) == b"ping"; break
    except socket.timeout: pass
else: raise SystemExit("no UDP answer")'`)
}

// limits checks that pausing cuts a user off and that traffic is counted.
func limits(t *testing.T, p *panel, client machine, u api.User) {
	other := p.addUser("other", model.Reality)
	xrayClient(t, client, p.profile(u.ID, model.Reality, "").Text)
	must(t, client, "before the pause", socks, exitAddr)
	p.do("POST", "/users/actions", map[string]any{"action": "pause", "ids": []string{u.ID}}, nil)
	eventually(t, 30*time.Second, "a paused user is cut off", func() error {
		if visit(client, socks, exitAddr) == nil {
			return fmt.Errorf("still connected")
		}
		return nil
	})
	xrayClient(t, client, p.profile(other.ID, model.Reality, "").Text)
	must(t, client, "the other user", socks, exitAddr)
	p.do("POST", "/users/actions", map[string]any{"action": "resume", "ids": []string{u.ID}}, nil)
	eventually(t, 40*time.Second, "traffic is counted", func() error {
		var now api.User
		if err := p.try("GET", "/users/"+other.ID, nil, &now); err != nil {
			return err
		}
		if now.Total < 3_000_000 {
			return fmt.Errorf("only %d bytes", now.Total)
		}
		return nil
	})
	old := p.profile(u.ID, model.Reality, "").Text
	p.do("POST", "/users/actions", map[string]any{"action": "revoke", "ids": []string{u.ID}}, nil)
	if p.profile(u.ID, model.Reality, "").Text == old {
		t.Error("a revoked link did not change")
	}
	xrayClient(t, client, old)
	time.Sleep(2 * time.Second)
	if visit(client, socks, exitAddr) == nil {
		t.Error("a revoked link still works")
	}
	xrayClient(t, client, p.profile(u.ID, model.Reality, "").Text)
	must(t, client, "the new link", socks, exitAddr)
	client.disconnect()
}

// names checks what the panel tells about the one device that is connected.
func (p *panel) names(t *testing.T, id, way string) {
	t.Helper()
	var u api.User
	p.do("GET", "/users/"+id, nil, &u)
	wanted, app := device.Links, "v2rayNG"
	switch way {
	case "AmneziaWG":
		wanted = device.Way(model.AmneziaWG)
	case "OpenVPN UDP", "OpenVPN TCP":
		wanted = device.Way(model.OpenVPN)
	case "OpenConnect":
		wanted, app = device.Way(model.OpenConnect), "OpenConnect"
	case "DNS":
		wanted, app = device.Way(model.DNS), ""
	}
	if len(u.Online) != 1 || !slices.Equal(u.Online[0].Ways, []device.Way{wanted}) || u.Online[0].Relayed {
		t.Errorf("the panel describes %+v", u.Online)
		return
	}
	known := slices.ContainsFunc(u.Online[0].Kinds, func(k device.Kind) bool { return k.App == app })
	if known != (app != "") {
		t.Errorf("the panel names the apps %+v, want %q", u.Online[0].Kinds, app)
	}
	if u.SeenAt == nil || time.Since(*u.SeenAt) > 3*time.Minute {
		t.Errorf("last online %v", u.SeenAt)
	}
}

// cutOff pauses a user in the middle of a download, over every service.
func cutOff(t *testing.T, p *panel, client machine, u api.User, page string) {
	link := func(id model.ServiceID, match string) string { return p.profile(u.ID, id, match).Text }
	ways := []struct {
		name, how string
		connect   func(t *testing.T)
	}{
		{"VLESS REALITY", socks, func(t *testing.T) { xrayClient(t, client, link(model.Reality, "")) }},
		{"VLESS XHTTP", socks, func(t *testing.T) { xrayClient(t, client, link(model.XHTTP, "")) }},
		{"Trojan", socks, func(t *testing.T) { xrayClient(t, client, link(model.Trojan, "")) }},
		{"Hysteria 2", socks, func(t *testing.T) { singBoxClient(t, client, page, p.profile(u.ID, model.Hysteria2, "").Name) }},
		{"AmneziaWG", "", func(t *testing.T) { amneziaClient(t, client, link(model.AmneziaWG, "")) }},
		{"OpenVPN UDP", "", func(*testing.T) { openVPNClient(client, link(model.OpenVPN, "UDP")) }},
		{"OpenVPN TCP", "", func(*testing.T) { openVPNClient(client, link(model.OpenVPN, "TCP")) }},
		{"OpenConnect", "", func(t *testing.T) { openConnectClient(t, client, p.profile(u.ID, model.OpenConnect, ""), page) }},
		{"DNS", socks, func(*testing.T) { slipnetClient(client, link(model.DNS, "DNS 1")) }},
	}
	client.sh("curl -fsS --cacert /srv/world/acme-root.pem -A v2rayNG/1.10.5 " + quote(page) + " >/dev/null")
	for _, w := range ways {
		t.Run(w.name, func(t *testing.T) {
			client.t = t
			p.waitForNobody(t, u.ID)
			w.connect(t)
			defer client.disconnect()
			defer func() { _, _ = client.try("systemctl stop stream") }()
			eventually(t, 60*time.Second, w.name, func() error {
				out, err := client.tryFor(30*time.Second, "curl -fsS --max-time 20 "+w.how+"https://secret-site.bench/ip")
				if err != nil {
					return fmt.Errorf("%w: %s", err, out)
				}
				return nil
			})
			before := p.total(u.ID)
			client.stream(w.how)
			p.shows(t, u.ID, w.name, 1, 0)
			p.names(t, u.ID, w.name)
			eventually(t, 45*time.Second, "the traffic counts", func() error {
				if moved := p.total(u.ID) - before; moved < 300_000 {
					return fmt.Errorf("%d bytes", moved)
				}
				return nil
			})
			if !client.streams() {
				t.Fatal("the download does not run")
			}
			p.act("pause", u)
			defer p.act("resume", u)
			took := eventually(t, 15*time.Second, "the download stops", func() error {
				if client.streams() {
					return fmt.Errorf("it goes on")
				}
				return nil
			})
			t.Logf("the download stops %s after the pause", took.Round(time.Second))
			p.healthy()
		})
	}
}
