//go:build e2e

package e2e

import (
	"reflect"
	"strings"
	"testing"

	"github.com/kazempour-dev/rozaneh/internal/api"
	"github.com/kazempour-dev/rozaneh/internal/model"
	"github.com/kazempour-dev/rozaneh/internal/netrule"
	"github.com/kazempour-dev/rozaneh/internal/release"
)

// TestUpgrade brings a server and its edge from the published version to the present one, and the server back.
func TestUpgrade(t *testing.T) {
	outside(t)
	exit := boot(t, "exit", "noble", "abroad", exitAddr)
	earlier := strings.TrimSpace(exit.sh("cat /share/mirror/EARLIER"))
	p := installServer(t, exit, fromMirror, "--version "+earlier)
	family := p.setUp()
	p.switchOn(model.OpenConnect, model.OpenVPN)
	if v, err := p.versions(); err != nil || v.Current != earlier {
		t.Fatalf("the server has version %q, not %s: %v", v.Current, earlier, err)
	}
	iran := bootEdge(t, "edge", "noble", edgeAddr)
	client := boot(t, "client", "tools", "iran", clientAddr)
	iran.sh("set -o pipefail; " + asRoot(p.invite().Command))
	p.waitForPaths(t, edgeAddr)
	u := p.addUser("somebody", model.Reality, model.AmneziaWG)
	before := p.links(u.ID)
	direct, throughIran, vpn := p.profile(u.ID, model.Reality, "").Text, p.profile(u.ID, model.Reality, "Iran").Text, p.profile(u.ID, model.AmneziaWG, "").Text

	works := func(when string) {
		t.Helper()
		p.healthy()
		xrayClient(t, client, direct)
		must(t, client, "the old link "+when, socks, exitAddr)
		client.disconnect()
		amneziaClient(t, client, vpn)
		must(t, client, "the old file "+when, "", exitAddr)
		client.disconnect()
		rule(t, clientOnlyEdge)
		defer clearRules(t)
		xrayClient(t, client, throughIran)
		must(t, client, "the old link through Iran "+when, socks, exitAddr)
		client.disconnect()
	}
	works("in version " + earlier)

	update := func(what string) {
		t.Helper()
		p.do("POST", "/versions/update", map[string]string{"version": thisVersion(exit)}, nil)
		p.waitForVersion(thisVersion(exit), release.Done)
		works(what)
	}
	update("after the update")
	after := p.links(u.ID)
	if len(before.Telegram) != 0 || len(after.Telegram) != 0 {
		t.Errorf("a user with chosen services has %d proxy links before and %d after", len(before.Telegram), len(after.Telegram))
	}
	after.Telegram = before.Telegram
	if !reflect.DeepEqual(after, before) {
		t.Errorf("the links changed:\n%+v\n%+v", before, after)
	}
	if err := telegramApp(client, p.telegramLink(family.ID, "Iran"), 10000); err != nil {
		t.Errorf("the proxy of an everyday user after the update: %v", err)
	}
	if s := p.settings(); s.Torrents || s.IranByVPN || s.Filter != netrule.NoFilter {
		t.Errorf("the new settings are %+v", s)
	}
	var plans []model.Plan
	p.do("GET", "/plans", nil, &plans)
	if len(plans) != len(model.UsualPlans()) {
		t.Errorf("there are %d plans", len(plans))
	}
	iran.sh("set -o pipefail; " + asRoot(p.invite().Command))
	works("after the update of the edge")

	var waiting []api.NewUser
	p.do("POST", "/users/batch", map[string]any{"user": map[string]any{
		"nickname": "waiting", "bundle": "everyday", "services": []string{}, "quota": 0, "period": "once", "devices": 1, "lasts": 30,
	}, "count": 3}, &waiting)
	if len(waiting) != 3 {
		t.Fatalf("%d users, not 3", len(waiting))
	}
	p.do("POST", "/versions/rollback", nil, nil)
	p.waitForVersion(earlier, release.Done)
	works("after the return")
	xrayClient(t, client, p.profile(waiting[0].ID, model.Reality, "").Text)
	must(t, client, "a waiting user in version "+earlier, socks, exitAddr)
	client.disconnect()
	update("after the second update")
}
