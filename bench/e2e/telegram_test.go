//go:build e2e

package e2e

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/api"
	"github.com/kazempour-dev/rozaneh/internal/driver/tunnel"
	"github.com/kazempour-dev/rozaneh/internal/model"
)

// noTelegram closes the real way to Telegram for people in Iran.
const noTelegram = "ip saddr 11.2.0.0/24 ip daddr 149.154.160.0/20 drop"

// telegramLink returns the link of a user for one server.
func (p *panel) telegramLink(id, match string) string {
	p.t.Helper()
	list := p.links(id).Telegram
	for _, l := range list {
		if strings.Contains(l.Name, match) {
			return l.Link
		}
	}
	p.t.Fatalf("no proxy link with %q among %v", match, list)
	return ""
}

// telegramApp moves some bytes to Telegram and back.
func telegramApp(client machine, link string, size int) error {
	out, err := client.tryFor(100*time.Second, fmt.Sprintf("/share/world app %s %d", quote(link), size))
	if err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(out))
	}
	return nil
}

func TestTelegram(t *testing.T) {
	p, _, u := server(t, "noble")
	client := boot(t, "client", "tools", "iran", clientAddr)
	rule(t, noTelegram)
	defer clearRules(t)
	const size = 2 << 20
	messenger := func(what, link string, size int, limit time.Duration) {
		t.Helper()
		took := eventually(t, limit, what, func() error { return telegramApp(client, link, size) })
		t.Logf("%s: Telegram answers (after %s)", what, took.Round(100*time.Millisecond))
	}
	if out, err := client.try("curl -sk --max-time 4 telnet://149.154.167.91:443 </dev/null"); err == nil {
		t.Fatalf("Telegram is not closed: %s", out)
	}
	link := p.telegramLink(u.ID, "")
	before := p.total(u.ID)
	messenger("straight", link, size, 30*time.Second)
	eventually(t, 60*time.Second, "the traffic is counted", func() error {
		if moved := p.total(u.ID) - before; moved < 2*size || moved > 3*size {
			return fmt.Errorf("%d bytes", moved)
		}
		return nil
	})
	strangersSeeTheSite(t, p, client, link)

	// The phone keeps its proxy when the VPN is on.
	amneziaClient(t, client, p.profile(u.ID, model.AmneziaWG, "").Text)
	must(t, client, "AmneziaWG", "", exitAddr)
	messenger("inside AmneziaWG", link, size, 30*time.Second)
	forbidden(t, client, "")
	client.disconnect()
	p.waitForNobody(t, u.ID)

	// Another user goes on when this one is stopped.
	other := p.addUser("other", model.Telegram)
	messenger("another user", p.telegramLink(other.ID, ""), 100, 10*time.Second)
	client.daemon("app", "/share/world app "+quote(link)+" hold")
	client.daemon("other", "/share/world app "+quote(p.telegramLink(other.ID, ""))+" hold")
	p.shows(t, u.ID, "the app", 1, 0)
	p.act("pause", u)
	eventually(t, 20*time.Second, "a pause ends the connection", func() error {
		if out, _ := client.try("systemctl is-active app"); strings.TrimSpace(out) == "active" {
			return fmt.Errorf("the app is still connected")
		}
		return nil
	})
	if telegramApp(client, link, 100) == nil {
		t.Error("a paused user is let in")
	}
	if out, _ := client.try("systemctl is-active other"); strings.TrimSpace(out) != "active" {
		t.Error("another user lost the connection too")
	}
	p.act("resume", u)
	messenger("after the pause", link, size, 30*time.Second)
	p.act("revoke", u)
	next := p.telegramLink(u.ID, "")
	messenger("the new link", next, size, 30*time.Second)
	if next == link || telegramApp(client, link, 100) == nil {
		t.Error("the old link still works")
	}

	telegramThroughIran(t, p, client, u, messenger)
}

// strangersSeeTheSite comes to the proxy as a browser and as a scanner.
func strangersSeeTheSite(t *testing.T, p *panel, client machine, link string) {
	t.Helper()
	site, _, _ := strings.Cut(p.settings().RealityTarget, ":")
	_, rest, _ := strings.Cut(link, "&port=")
	port, _, _ := strings.Cut(rest, "&")
	// The certificate is checked: only the real site has it.
	got := client.sh(fmt.Sprintf("curl -sS --max-time 15 --connect-to %s:443:%s:%s https://%s/", site, exitAddr, port, site))
	want := client.sh("curl -sS --max-time 15 https://" + site + "/")
	if got != want || got == "" {
		t.Errorf("a browser at the proxy sees %q, the site says %q", got, want)
	}
	if out, _ := client.try("printf 'hello\\r\\n\\r\\n' | timeout 10 nc " + exitAddr + " " + port); strings.Contains(strings.ToLower(out), "proxy") {
		t.Errorf("a scanner learns %q", out)
	}
	_, secret, _ := strings.Cut(link, "&secret=ee")
	wrong := strings.Replace(link, secret[:32], strings.Repeat("0", 32), 1)
	if telegramApp(client, wrong, 100) == nil {
		t.Error("a wrong secret is accepted")
	}
}

// telegramThroughIran uses the link of a server in Iran, in the end with nothing but DNS between the countries.
func telegramThroughIran(t *testing.T, p *panel, client machine, u api.User, messenger func(string, string, int, time.Duration)) {
	t.Helper()
	iran := bootEdge(t, "edge", "jammy", edgeAddr)
	iran.sh("set -o pipefail; " + asRoot(p.invite().Command))
	p.waitForPaths(t, edgeAddr, tunnel.GOST, tunnel.GOSTWS, tunnel.Rathole, tunnel.BackPack, tunnel.Hysteria2)
	if list := p.links(u.ID).Telegram; len(list) != 1 || !strings.Contains(list[0].Link, "server="+edgeAddr+"&") {
		t.Errorf("next to a server in Iran the links are %v", list)
	}
	link := p.telegramLink(u.ID, "Iran")
	rule(t, noTelegram, clientOnlyEdge)
	messenger("through Iran", link, 2<<20, 30*time.Second)
	client.daemon("app", "/share/world app "+quote(link)+" hold")
	p.shows(t, u.ID, "the app through Iran", 1, 1)
	client.sh("systemctl stop app")
	rule(t, append([]string{noTelegram, clientOnlyEdge}, onlyResolvers...)...)
	eventually(t, 2*failover, "only the DNS path is left", func() error {
		e, err := p.edge(edgeAddr)
		if err == nil && active(e) != string(tunnel.DNS) {
			err = fmt.Errorf("%s", describe(e))
		}
		return err
	})
	messenger("through Iran and nothing but DNS", link, 4<<10, 2*time.Minute)
}
