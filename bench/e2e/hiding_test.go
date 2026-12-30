//go:build e2e

package e2e

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/api"
	"github.com/kazempour-dev/rozaneh/internal/core"
	"github.com/kazempour-dev/rozaneh/internal/model"
)

const hiddenDomain = "www.hidden1.bench"

func (p *panel) hide(domain, token string) *api.Problem {
	p.t.Helper()
	p.do("POST", "/hiding", map[string]string{"domain": domain, "token": token}, nil)
	var state api.Hiding
	eventually(p.t, 3*time.Minute, "hiding ends", func() error {
		if err := p.try("GET", "/hiding", nil, &state); err != nil {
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

	if problem := p.hide(hiddenDomain, "wrong-token"); problem == nil || problem.Code != "cloudflareToken" {
		t.Errorf("a wrong token: %v", problem)
	}
	if problem := p.hide("www.elsewhere.bench", "bench-token"); problem == nil || problem.Code != "cloudflareZone" {
		t.Errorf("a domain of somebody else: %v", problem)
	}
	start := time.Now()
	if problem := p.hide(hiddenDomain, "bench-token"); problem != nil {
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
