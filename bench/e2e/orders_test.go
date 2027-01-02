//go:build e2e

package e2e

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/api"
	"github.com/kazempour-dev/rozaneh/internal/core"
	"github.com/kazempour-dev/rozaneh/internal/driver/tunnel"
	"github.com/kazempour-dev/rozaneh/internal/model"
	"github.com/kazempour-dev/rozaneh/internal/release"
)

const nextVersion = "90.0.0"

// TestEdgeOrders tests and updates a server in Iran from the panel, while the
// tunnels are the only way between the two servers.
func TestEdgeOrders(t *testing.T) {
	p, _, u := server(t, "noble")
	iran := bootEdge(t, "edge", "noble", edgeAddr)
	client := boot(t, "client", "tools", "iran", clientAddr)
	iran.sh("set -o pipefail; " + asRoot(p.invite().Command))
	p.waitForPaths(t, edgeAddr, tunnel.GOST, tunnel.GOSTWS, tunnel.Rathole, tunnel.BackPack, tunnel.Hysteria2)
	control := p.settings().Ports[core.PortControl]
	border := []string{clientOnlyEdge, "ip saddr " + edgeAddr + " ip daddr != { " + exitAddr + ", " + clientAddr + ", " + resolverAddr + " } drop", betweenServers + fmt.Sprintf("tcp dport %d drop", control)}
	rule(t, border...)
	defer clearRules(t)
	works := func(what string) {
		t.Helper()
		xrayClient(t, client, p.profile(u.ID, model.Reality, "Iran").Text)
		must(t, client, what, socks, exitAddr)
		client.disconnect()
	}
	works("before everything")

	t.Run("test", func(t *testing.T) { testTunnels(t, p) })
	works("after the test")

	old := thisVersion(p.machine)
	p.do("POST", "/versions/update", map[string]string{"version": nextVersion}, nil)
	p.waitForVersion(nextVersion, release.Done)
	eventually(t, time.Minute, "the edge is behind", func() error {
		e, err := p.edge(edgeAddr)
		if err != nil || !e.Online || !e.Behind || !e.Obeys {
			return fmt.Errorf("online %v, behind %v, obeys %v: %w", e.Online, e.Behind, e.Obeys, err)
		}
		return nil
	})

	shelf := "/var/lib/rozaneh/cache/release-" + nextVersion + "-amd64"
	p.machine.sh("mkdir -p " + shelf + "; cp /share/mirror/v" + nextVersion + "/SHA256SUMS* /share/mirror/v" + nextVersion + "/" + release.ArchiveName(nextVersion, "amd64") + " " + shelf +
		"; echo changed >>" + shelf + "/" + release.ArchiveName(nextVersion, "amd64") + "; chown -R rozaneh: " + shelf)
	p.orderUpdate(t, edgeAddr, release.Failed)
	if v := strings.TrimSpace(iran.sh("rozaneh version")); v != old {
		t.Errorf("a changed archive brought version %s", v)
	}
	works("after a changed archive was refused")

	p.machine.sh("rm -r " + shelf)
	line(t, "rate 40mbit")
	lost := time.AfterFunc(12*time.Second, func() {
		// A few seconds without any way, in the middle of the download.
		rule(t, append(slices.Clone(border), betweenServers+"drop")...)
		time.Sleep(20 * time.Second)
		rule(t, border...)
	})
	p.orderUpdate(t, edgeAddr, release.Done)
	if lost.Stop() {
		t.Error("the update was over before the way was cut")
	}
	if v := strings.TrimSpace(iran.sh("rozaneh version")); v != nextVersion {
		t.Errorf("the edge runs version %s", v)
	}
	if left := strings.TrimSpace(iran.sh("ls /var/lib/rozaneh/inbox")); left != "" {
		t.Errorf("files stay in the inbox: %s", left)
	}
	p.waitForPaths(t, edgeAddr, tunnel.GOST, tunnel.GOSTWS, tunnel.Rathole, tunnel.BackPack, tunnel.Hysteria2)
	works("after the update")

	e, err := p.edge(edgeAddr)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.try("POST", "/edges/"+e.ID+"/update", nil, nil); problemCode(err) != "older" {
		t.Errorf("an update without a newer version: %v", err)
	}
}

func problemCode(err error) string {
	if problem, ok := errors.AsType[*api.Problem](err); ok {
		return problem.Code
	}
	return ""
}

func testTunnels(t *testing.T, p *panel) {
	e, err := p.edge(edgeAddr)
	if err != nil {
		t.Fatal(err)
	}
	p.do("POST", "/edges/"+e.ID+"/test", nil, nil)
	took := eventually(t, 4*time.Minute, "the test of the tunnels", func() error {
		if e, err = p.edge(edgeAddr); err != nil {
			return err
		}
		if e.Test == nil || e.Test.Running {
			return errors.New("it still runs")
		}
		return nil
	})
	t.Logf("the test took %s", took.Round(time.Second))
	if len(e.Test.Results) != len(tunnel.Kinds) {
		t.Errorf("%d results", len(e.Test.Results))
	}
	for _, r := range e.Test.Results {
		t.Logf("%s: %d ms, %d%% lost, %d KB/s to Iran, %d KB/s from Iran", r.ID, r.RTT, r.Loss, r.Down>>10, r.Up>>10)
		if !r.Alive || r.Down == 0 || r.Up == 0 {
			t.Errorf("%s: %+v", r.ID, r)
		}
	}
}

// orderUpdate presses the button and waits for the end of the update.
func (p *panel) orderUpdate(t *testing.T, address string, want release.State) {
	t.Helper()
	e, err := p.edge(address)
	if err != nil {
		t.Fatal(err)
	}
	p.do("POST", "/edges/"+e.ID+"/update", nil, nil)
	took := eventually(t, 5*time.Minute, "the update of the edge", func() error {
		e, err := p.edge(address)
		if err != nil {
			return err
		}
		if e.Update == nil || e.Update.State != want || (want == release.Done && e.Behind) {
			return fmt.Errorf("version %s, %+v", e.Version, e.Update)
		}
		return nil
	})
	t.Logf("the update ended as %s after %s", want, took.Round(time.Second))
}
