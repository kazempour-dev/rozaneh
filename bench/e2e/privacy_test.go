//go:build e2e

package e2e

import (
	"strings"
	"testing"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/model"
)

// onlyResolvers leaves nothing but the DNS resolver of the network.
var onlyResolvers = []string{
	"ip saddr 11.2.0.0/24 ip saddr != " + resolverAddr + " ip daddr != 11.2.0.0/24 drop",
	"ip daddr 11.2.0.0/24 ip daddr != " + resolverAddr + " drop",
}

// TestOnlyDNS opens a page through SlipNet when nothing but a resolver answers.
func TestOnlyDNS(t *testing.T) {
	p, _, u := server(t, "noble")
	client := boot(t, "client", "tools", "iran", clientAddr)
	rule(t, onlyResolvers...)
	defer clearRules(t)
	if out, err := client.try("curl -sS --max-time 5 https://secret-site.bench/"); err == nil {
		t.Fatalf("the network is not closed: %s", out)
	}
	for _, kind := range []string{"DNS 1", "DNS 2"} {
		slipnetClient(client, p.profile(u.ID, model.DNS, kind).Text)
		took := eventually(t, 60*time.Second, kind, func() error { return smallPage(client) })
		t.Logf("%s opens a small page %s after its start", kind, took.Round(100*time.Millisecond))
		client.disconnect()
	}
}

// TestPrivacy uses every service and then searches the whole server for the
// address of the client and the name of the site.
func TestPrivacy(t *testing.T) {
	p, _, u := server(t, "noble")
	client := boot(t, "client", "tools", "iran", clientAddr)
	link := func(id model.ServiceID, match string) string { return p.profile(u.ID, id, match).Text }
	page := p.links(u.ID).Page
	client.sh(browse + quote(page) + " >/dev/null")
	proxies := []func(){
		func() { xrayClient(t, client, link(model.Reality, "")) },
		func() { xrayClient(t, client, link(model.XHTTP, "")) },
		func() { xrayClient(t, client, link(model.Trojan, "")) },
		func() { singBoxClient(t, client, page, p.profile(u.ID, model.Hysteria2, "").Name) },
	}
	for _, connect := range proxies {
		connect()
		must(t, client, "a proxy", socks, exitAddr)
		client.disconnect()
	}
	vpns := []func(){
		func() { amneziaClient(t, client, link(model.AmneziaWG, "")) },
		func() { openVPNClient(client, link(model.OpenVPN, "UDP")) },
		func() { openVPNClient(client, link(model.OpenVPN, "TCP")) },
		func() { openConnectClient(t, client, p.profile(u.ID, model.OpenConnect, ""), page) },
	}
	for _, connect := range vpns {
		connect()
		must(t, client, "a VPN", "", exitAddr)
		client.disconnect()
	}
	if err := telegramApp(client, p.telegramLink(u.ID, ""), 10000); err != nil {
		t.Error(err)
	}
	slipnetClient(client, link(model.DNS, "DNS 1"))
	eventually(t, 60*time.Second, "DNS", func() error { return smallPage(client) })
	client.disconnect()
	// Wrong passwords and scanners are what programs like to log.
	client.sh("curl -sk --max-time 5 https://" + exitAddr + "/ >/dev/null || true; curl -sk --max-time 5 " + quote(p.url+"wrong") + " >/dev/null || true")
	time.Sleep(70 * time.Second)

	p.machine.write("/root/words", []byte(clientAddr+"\nsecret-site\n"))
	where := "/var /etc /run /tmp /opt/rozaneh /root/.[a-z]*"
	out, _ := p.machine.try("sync; grep -raloFf /root/words " + where + " --exclude-dir=cache 2>/dev/null; journalctl --no-pager -o export | grep -aoFf /root/words | sort | uniq -c")
	if strings.TrimSpace(out) != "" {
		t.Errorf("the server remembers:\n%s", out)
	}
	control, _ := p.machine.try("grep -ralF " + quote(u.ID) + " /var/lib/rozaneh")
	if !strings.Contains(control, "rozaneh.db") {
		t.Errorf("the search does not find what must be there: %q", control)
	}
}

// TestPostgreSQL runs a server on the other database, with a backup and its return.
func TestPostgreSQL(t *testing.T) {
	outside(t)
	exit := boot(t, "exit", "noble", "abroad", exitAddr)
	client := boot(t, "client", "tools", "iran", clientAddr)
	exit.sh(`apt-get update -qq; DEBIAN_FRONTEND=noninteractive apt-get install -qqy postgresql >/dev/null 2>&1
su postgres -c "psql -qc \"create user rozaneh password 'bench'\" -c 'create database rozaneh owner rozaneh'"`)
	p := installServer(t, exit, fromMirror, "--database 'postgres://rozaneh:bench@127.0.0.1:5432/rozaneh?sslmode=disable'")
	first := p.setUp()
	exit.sh("echo " + quote(backupWords) + " | rozaneh backup --to /root/all.backup")
	p.do("POST", "/users/actions", map[string]any{"action": "delete", "ids": []string{first.ID}}, nil)
	exit.sh("echo " + quote(backupWords) + " | rozaneh restore --from /root/all.backup")
	eventually(t, 30*time.Second, "sign in", func() error {
		return p.try("POST", "/session", map[string]string{"username": p.username, "password": p.password}, nil)
	})
	xrayClient(t, client, p.profile(first.ID, model.Reality, "").Text)
	must(t, client, "with PostgreSQL after a restore", socks, exitAddr)
	tables := exit.sh(`su postgres -c "psql -Atc 'select count(*) from users' rozaneh"; ls /var/lib/rozaneh`)
	if !strings.HasPrefix(tables, "1") || strings.Contains(tables, "rozaneh.db") {
		t.Errorf("the data is not in PostgreSQL: %s", tables)
	}
}
