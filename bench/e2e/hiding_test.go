//go:build e2e

package e2e

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/api"
	"github.com/kazempour-dev/rozaneh/internal/core"
	"github.com/kazempour-dev/rozaneh/internal/driver/tunnel"
	"github.com/kazempour-dev/rozaneh/internal/edge"
	"github.com/kazempour-dev/rozaneh/internal/model"
)

const hiddenDomain = "www.hidden1.bench"

// hide puts this server behind a domain, or the server in Iran with that ID.
func (p *panel) hide(edge, domain, token string, only bool) *api.Problem {
	p.t.Helper()
	of := "/hiding?edge=" + edge
	p.do("POST", of, map[string]any{"domain": domain, "token": token, "hiddenOnly": only}, nil)
	var state api.Hiding
	eventually(p.t, 3*time.Minute, "hiding ends", func() error {
		if err := p.try("GET", of, nil, &state); err != nil {
			return err
		}
		if state.Running {
			return fmt.Errorf("still at %s", state.Step)
		}
		return nil
	})
	return state.Error
}

// openPorts asks every TCP port of a server from the outside.
func openPorts(m machine, address string) []int {
	out := m.sh(`python3 - <<'P'
import asyncio
async def ask(p, slots):
    async with slots:
        try:
            _, w = await asyncio.wait_for(asyncio.open_connection("` + address + `", p), 1.5); w.close(); return p
        except Exception: return None
async def main():
    slots = asyncio.Semaphore(500)
    print(*[p for p in await asyncio.gather(*(ask(p, slots) for p in range(1, 65536))) if p])
asyncio.run(main())
P`)
	var ports []int
	for _, field := range strings.Fields(out) {
		if port, err := strconv.Atoi(field); err == nil {
			ports = append(ports, port)
		}
	}
	return ports
}

// TestHiding puts a server behind the CDN, connects through it, and then
// looks for ways around the CDN.
func TestHiding(t *testing.T) {
	world, _ := outside(t)
	exit := boot(t, "exit", "noble", "abroad", exitAddr)
	client := boot(t, "client", "tools", "iran", clientAddr)
	p := installServer(t, exit, fromMirror, "")
	p.setUp()

	if problem := p.hide("", hiddenDomain, "wrong-token", false); problem == nil || problem.Code != "cloudflareToken" {
		t.Errorf("a wrong token: %v", problem)
	}
	if problem := p.hide("", "www.elsewhere.bench", "bench-token", false); problem == nil || problem.Code != "cloudflareZone" {
		t.Errorf("a domain of somebody else: %v", problem)
	}
	start := time.Now()
	if problem := p.hide("", hiddenDomain, "bench-token", false); problem != nil {
		t.Fatalf("hiding: %v", problem)
	}
	t.Logf("hidden after %s", time.Since(start).Round(time.Second))
	p.healthy()
	u := p.addUser("somebody", model.Reality, model.XHTTP, model.Trojan)
	if page := p.links(u.ID).Page; !strings.HasPrefix(page, "https://"+hiddenDomain) {
		t.Errorf("the personal page shows the server: %s", page)
	}
	through := func(id model.ServiceID) string {
		for _, x := range p.links(u.ID).Profiles {
			if x.Service == id && strings.Contains(x.Text, "@"+hiddenDomain) {
				return x.Text
			}
		}
		t.Fatalf("no link for %s through the CDN", id)
		return ""
	}

	settings := p.settings()
	settings.HiddenOnly = true
	p.do("PUT", "/settings", settings, nil)
	p.healthy()
	for _, x := range p.links(u.ID).Profiles {
		if strings.Contains(x.Text, exitAddr) {
			t.Errorf("%s still shows the address of the server", x.Name)
		}
	}
	rule(t, clientOnlyEdge)
	defer clearRules(t)
	for _, id := range []model.ServiceID{model.XHTTP, model.Trojan} {
		xrayClient(t, client, through(id))
		must(t, client, string(id)+" through the CDN", socks, exitAddr)
		client.stream(socks)
		p.shows(t, u.ID, string(id)+" through the CDN", 1, 0)
		client.sh("systemctl stop stream")
		client.disconnect()
	}
	clearRules(t)

	state := p.settings()
	panelPort, _ := strconv.Atoi(strings.Split(strings.Split(p.url, "/")[2], ":")[1])
	allowed := []int{panelPort, int(state.Ports[core.PortControl])}
	found := openPorts(client, exitAddr)
	t.Logf("open to strangers: %v; the panel and the pairing port are %v", found, allowed)
	for _, port := range found {
		if !slices.Contains(allowed, port) {
			t.Errorf("port %d of the hidden server answers strangers", port)
		}
	}
	for _, name := range []core.PortName{core.PortXHTTPHidden, core.PortTrojanHidden, core.PortPageHidden} {
		port := strconv.Itoa(int(state.Ports[name]))
		if out, err := client.try("curl -sk --max-time 4 --resolve " + hiddenDomain + ":" + port + ":" + exitAddr + " https://" + hiddenDomain + ":" + port + "/"); err == nil {
			t.Errorf("the origin answers around the CDN on port %s: %s", port, out)
		}
	}

	addRecord(t, world, "A", "mail.hidden1.bench", exitAddr)
	var leaks []struct{ Name string }
	p.do("GET", "/hiding/leaks", nil, &leaks)
	if len(leaks) != 1 || leaks[0].Name != "mail.hidden1.bench" {
		t.Errorf("records that show the address: %v", leaks)
	}
	p.do("DELETE", "/hiding", nil, nil)
	p.healthy()
	xrayClient(t, client, p.profile(u.ID, model.Reality, "").Text)
	must(t, client, "directly after leaving the CDN", socks, exitAddr)
	client.disconnect()
}

// TestHiddenEdge gives the server in Iran a domain of its own, connects through
// it, and then looks for its address and for ways around the CDN.
func TestHiddenEdge(t *testing.T) {
	const domain = "iran.hidden1.bench"
	p, world, u := server(t, "noble")
	iran := bootEdge(t, "edge", "resolute", edgeAddr)
	client := boot(t, "client", "tools", "iran", clientAddr)
	iran.sh("set -o pipefail; " + asRoot(p.invite().Command))
	p.waitForPaths(t, edgeAddr, tunnel.GOST, tunnel.GOSTWS, tunnel.Rathole, tunnel.BackPack, tunnel.Hysteria2)
	e, err := p.edge(edgeAddr)
	if err != nil {
		t.Fatal(err)
	}
	if problem := p.hide(e.ID, domain, "bench-token", false); problem != nil {
		t.Fatalf("hiding: %v", problem)
	}
	p.healthy()

	shown := func(what string) (found []string) {
		for _, x := range p.links(u.ID).Profiles {
			if strings.Contains(x.Text+x.Address, what) {
				found = append(found, x.Text)
			}
		}
		return found
	}
	if len(shown(edgeAddr)) == 0 {
		t.Error("the open ways through Iran are gone before anybody closed them")
	}
	if problem := p.hide(e.ID, domain, "bench-token", true); problem != nil {
		t.Fatalf("showing only the domain: %v", problem)
	}
	if left := shown(edgeAddr); len(left) > 0 {
		t.Errorf("links still show the address of the server in Iran: %v", left)
	}
	links := shown("@" + domain)
	if len(links) != 2 {
		t.Fatalf("links behind the domain: %v", links)
	}

	// Only the CDN and the server in Iran can help this client.
	rule(t, clientOnlyEdge)
	defer clearRules(t)
	for _, link := range links {
		xrayClient(t, client, link)
		must(t, client, strings.Split(link, ":")[0]+" through the CDN and Iran", socks, exitAddr)
		client.disconnect()
	}

	var memory []edge.Membership
	if err := json.Unmarshal([]byte(iran.read("/var/lib/rozaneh/edge.json")), &memory); err != nil {
		t.Fatal(err)
	}
	config := memory[0].Config.Desired
	allowed := []int{int(memory[0].Listen)}
	for _, x := range config.Tunnels {
		if x.Kind.ByExit() {
			allowed = append(allowed, int(x.Port))
		}
	}
	var found []int
	eventually(t, 30*time.Second, "the open ways close", func() error {
		found = openPorts(client, edgeAddr)
		for _, port := range found {
			if !slices.Contains(allowed, port) {
				return fmt.Errorf("strangers reach %v, not only %v", found, allowed)
			}
		}
		return nil
	})
	t.Logf("open to strangers on the server in Iran: %v", found)

	if len(config.CDNPorts) != 3 {
		t.Fatalf("ports behind the CDN: %v", config.CDNPorts)
	}
	clearRules(t)
	for _, address := range []string{edgeAddr, exitAddr} {
		for _, port := range config.CDNPorts {
			at := fmt.Sprintf("%s:%d", domain, port)
			if out, err := client.try("curl -sk --max-time 4 --resolve " + at + ":" + address + " https://" + at + "/"); err == nil {
				t.Errorf("%s answers around the CDN on port %d: %s", address, port, out)
			}
		}
	}
	if out, _ := iran.try("find /var/lib/rozaneh* /etc/rozaneh* /run/rozaneh* -type f -exec grep -l -e bench-token -e " + domain + " {} +"); strings.TrimSpace(out) != "" {
		t.Errorf("the server in Iran knows the token or its domain: %s", out)
	}

	addRecord(t, world, "A", "mail.hidden1.bench", edgeAddr)
	var leaks []struct{ Name string }
	p.do("GET", "/hiding/leaks?edge="+e.ID, nil, &leaks)
	if len(leaks) != 1 || leaks[0].Name != "mail.hidden1.bench" {
		t.Errorf("records that show the address: %v", leaks)
	}
	p.do("DELETE", "/hiding?edge="+e.ID, nil, nil)
	if len(shown("@"+domain)) > 0 || len(shown(edgeAddr)) == 0 {
		t.Error("the links do not follow after leaving the CDN")
	}
	rule(t, clientOnlyEdge)
	xrayClient(t, client, p.profile(u.ID, model.Reality, "Iran").Text)
	eventually(t, 30*time.Second, "the open way through Iran after leaving the CDN", func() error { return smallPage(client) })
	client.disconnect()
}
