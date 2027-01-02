//go:build e2e

package e2e

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/api"
	"github.com/kazempour-dev/rozaneh/internal/model"
	"github.com/kazempour-dev/rozaneh/internal/netrule"
)

// greet opens a connection, directly or through a SOCKS proxy, and says whether the site answers the first bytes.
const greet = `import socket, sys
proxy, words = sys.argv[1] == "proxy", bytes.fromhex(sys.argv[2])
c = socket.create_connection(("127.0.0.1", 1080) if proxy else ("` + worldAddr + `", 80), 10)
c.settimeout(8)
if proxy:
    c.sendall(b"\5\1\0"); assert c.recv(2) == b"\5\0"
    c.sendall(b"\5\1\0\1" + socket.inet_aton("` + worldAddr + `") + (80).to_bytes(2, "big")); assert c.recv(10)[1] == 0
c.sendall(words + b"\r\n\r\n")
try: print("answered" if c.recv(100) else "silence")
except OSError: print("silence")
`

// ask sends one UDP packet and says whether the same comes back.
const ask = `import socket, sys
s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM); s.settimeout(1)
words = bytes.fromhex(sys.argv[1])
for i in range(4):
    s.sendto(words, ("` + worldAddr + `", 7))
    try:
        if s.recv(200) == words: print("answered"); break
    except OSError: pass
else: print("silence")
`

// torrents checks the greeting of BitTorrent next to a harmless one of the same length.
func torrents(t *testing.T, client machine, proxy, allowed bool) {
	t.Helper()
	how := map[bool]string{true: "proxy", false: "direct"}[proxy]
	check := func(what, script, words string, pass bool) {
		t.Helper()
		want := map[bool]string{true: "answered", false: "silence"}[pass]
		if got := strings.TrimSpace(client.sh("python3 -c " + quote(script) + " " + words)); got != want {
			t.Errorf("%s: %s, not %s", what, got, want)
		}
	}
	check("an ordinary greeting", greet, how+" "+fmt.Sprintf("%x", "\x13NotTorrent protocol"+strings.Repeat("\x01", 48)), true)
	check("the greeting of BitTorrent", greet, how+" "+fmt.Sprintf("%x", "\x13BitTorrent protocol"+strings.Repeat("\x01", 48)), allowed)
	if !proxy {
		check("an ordinary packet", ask, fmt.Sprintf("%x", "d1:xd2:id20:"+strings.Repeat("a", 40)), true)
		check("a question of BitTorrent", ask, fmt.Sprintf("%x", "d1:ad2:id20:"+strings.Repeat("a", 40)), allowed)
	}
}

// opens returns the names among some that a proxy can reach.
func opens(client machine) string {
	var list []string
	for _, name := range []string{"secret-site", "harm", "ads"} {
		if _, err := client.tryFor(30*time.Second, "curl -fsS --max-time 15 -o /dev/null "+socks+"https://"+name+".bench/"); err == nil {
			list = append(list, name)
		}
	}
	return strings.Join(list, " ")
}

// resolves returns the names among some that a VPN client can look up at a resolver of its own choice.
func resolves(client machine) string {
	return strings.Join(strings.Fields(client.sh("for n in secret-site harm ads; do [ -z \"$(dig +short +tries=3 +time=3 @9.9.9.9 $n.bench)\" ] || echo $n; done")), " ")
}

// TestTraffic changes what the services let through, and looks from the side of clients.
func TestTraffic(t *testing.T) {
	for _, system := range []string{"jammy", "resolute"} {
		t.Run(system, func(t *testing.T) { traffic(t, system) })
	}
}

func traffic(t *testing.T, system string) {
	p, _, u := server(t, system)
	client := boot(t, "client", "tools", "iran", clientAddr)
	page := p.links(u.ID).Page
	through := func(proxy, vpn func()) {
		t.Helper()
		client.disconnect()
		xrayClient(t, client, p.profile(u.ID, model.Reality, "").Text)
		must(t, client, "VLESS REALITY", socks, exitAddr)
		proxy()
		client.disconnect()
		singBoxClient(t, client, page, p.profile(u.ID, model.Hysteria2, "").Name)
		must(t, client, "Hysteria 2", socks, exitAddr)
		proxy()
		client.disconnect()
		amneziaClient(t, client, p.profile(u.ID, model.AmneziaWG, "").Text)
		must(t, client, "AmneziaWG", "", exitAddr)
		vpn()
		client.disconnect()
		openConnectClient(t, client, p.profile(u.ID, model.OpenConnect, ""), page)
		must(t, client, "OpenConnect", "", exitAddr)
		vpn()
		client.disconnect()
	}
	set := func(torrents bool, filter netrule.Filter) {
		t.Helper()
		s := p.settings()
		s.Torrents, s.Filter = torrents, filter
		p.do("PUT", "/settings", s, nil)
		p.healthy()
	}
	cases := []struct {
		torrents bool
		filter   netrule.Filter
		names    string
	}{
		{false, netrule.NoFilter, "secret-site harm ads"},
		{true, netrule.Malware, "secret-site ads"},
		{false, netrule.Ads, "secret-site"},
		{true, netrule.NoFilter, "secret-site harm ads"},
	}
	for i, c := range cases {
		if i > 0 {
			set(c.torrents, c.filter)
		} else if s := p.settings(); s.Torrents || s.Filter != netrule.NoFilter {
			t.Fatalf("a new server has torrents %v and filter %q", s.Torrents, s.Filter)
		}
		names := func(got string) {
			t.Helper()
			if got != c.names {
				t.Errorf("with filter %q these open: %q, not %q", c.filter, got, c.names)
			}
		}
		through(func() {
			t.Helper()
			torrents(t, client, true, c.torrents)
			names(opens(client))
		}, func() {
			t.Helper()
			torrents(t, client, false, c.torrents)
			names(resolves(client))
		})
		t.Logf("torrents %v, filter %q: as wished", c.torrents, c.filter)
	}
}

// person is somebody in Telegram.
type person struct {
	t     *testing.T
	world machine
	id    int
}

func (x person) send(update map[string]any) {
	x.t.Helper()
	data, err := json.Marshal(update)
	if err != nil {
		x.t.Fatal(err)
	}
	x.world.sh("curl -fsS --cacert /srv/world/ca.pem -d " + quote(string(data)) + " https://telegram.bench/say")
}

func (x person) writes(text string) {
	x.t.Helper()
	x.send(map[string]any{"message": map[string]any{
		"message_id": 1, "text": text, "from": map[string]any{"id": x.id, "first_name": "Somebody"}, "chat": map[string]any{"id": x.id, "type": "private"},
	}})
}

func (x person) taps(data string) {
	x.t.Helper()
	x.send(map[string]any{"callback_query": map[string]any{
		"id": "1", "data": data, "from": map[string]any{"id": x.id}, "message": map[string]any{"message_id": 2, "chat": map[string]any{"id": x.id, "type": "private"}},
	}})
}

// heard returns what the bot has sent to this person so far.
func (x person) heard() []map[string]any {
	x.t.Helper()
	var all, mine []map[string]any
	if err := json.Unmarshal([]byte(x.world.sh("curl -fsS --cacert /srv/world/ca.pem https://telegram.bench/heard")), &all); err != nil {
		x.t.Fatal(err)
	}
	for _, sent := range all {
		if fmt.Sprint(sent["chat_id"]) == fmt.Sprint(x.id) {
			mine = append(mine, sent)
		}
	}
	return mine
}

// gets waits for a message that contains some words.
func (x person) gets(words string) map[string]any {
	x.t.Helper()
	var found map[string]any
	eventually(x.t, 20*time.Second, "a message with "+words, func() error {
		list := x.heard()
		for _, sent := range list {
			if text := fmt.Sprint(sent["text"], sent["caption"]); strings.Contains(text, words) {
				found = sent
				return nil
			}
		}
		return fmt.Errorf("%d messages without it", len(list))
	})
	return found
}

// TestBot runs a server from Telegram: an invitation, a user from a plan whose
// days begin with the first connection, and a backup that restores.
func TestBot(t *testing.T) {
	world, _ := outside(t)
	exit := boot(t, "exit", "noble", "abroad", exitAddr)
	p := installServer(t, exit, fromMirror, "")
	p.setUp()
	client := boot(t, "client", "tools", "iran", clientAddr)
	owner, stranger := person{t, world, 555001}, person{t, world, 555002}

	if p.try("PUT", "/bot", map[string]string{"token": "123456:wrong", "language": "en"}, nil) == nil {
		t.Fatal("a wrong token is accepted")
	}
	p.do("PUT", "/bot", map[string]string{"token": "123456:bench-bot", "language": "en"}, nil)
	var invitation api.BotInvitation
	p.do("POST", "/bot/invitations", nil, &invitation)
	_, code, _ := strings.Cut(invitation.Link, "start=")
	stranger.writes("hello")
	owner.writes("/start " + code)
	owner.gets("this bot answers you")
	stranger.writes("/start " + code)
	stranger.gets("wrong or too old")
	stranger.taps("list:0")

	owner.taps("plan:month-50")
	owner.gets("write a nickname")
	owner.writes("from-telegram")
	made := owner.gets("“from-telegram” is ready")
	var users []api.User
	p.do("GET", "/users", nil, &users)
	var u api.User
	for _, x := range users {
		if x.Nickname == "from-telegram" {
			u = x
		}
	}
	if u.Lasts != 30 || u.ExpiresAt != nil || u.Quota != 50<<30 || u.Devices != 2 {
		t.Fatalf("the plan gave %+v", u)
	}
	if page := p.links(u.ID).Page; !strings.Contains(fmt.Sprint(made["caption"]), page) {
		t.Errorf("the message has no personal link: %v", made["caption"])
	}
	xrayClient(t, client, p.profile(u.ID, model.Reality, "").Text)
	must(t, client, "a user from Telegram", socks, exitAddr)
	eventually(t, 60*time.Second, "the days begin", func() error {
		var now api.User
		if err := p.try("GET", "/users/"+u.ID, nil, &now); err != nil {
			return err
		}
		if now.Lasts != 0 || now.ExpiresAt == nil {
			return fmt.Errorf("still %d days to come", now.Lasts)
		}
		if left := time.Until(*now.ExpiresAt); left < 29*24*time.Hour || left > 31*24*time.Hour {
			t.Fatalf("the user ends in %s", left)
		}
		return nil
	})
	owner.taps("telegram:" + u.ID)
	if sent, link := owner.gets("The Telegram proxy of"), p.telegramLink(u.ID, ""); !strings.Contains(fmt.Sprint(sent["text"]), strings.TrimPrefix(link, "tg://")) {
		t.Errorf("the bot says %v, the panel %s", sent["text"], link)
	}
	owner.taps("pause:" + u.ID)
	eventually(t, 30*time.Second, "a pause from Telegram", func() error {
		if visit(client, socks, exitAddr) == nil {
			return fmt.Errorf("still connected")
		}
		return nil
	})
	owner.taps("status")
	owner.gets("Servers in Iran:")

	p.do("PUT", "/bot/settings", map[string]any{"language": "en", "alerts": true, "backups": true}, nil)
	p.do("POST", "/backups", map[string]string{"password": backupWords}, nil)
	file := owner.gets("An encrypted backup")
	var state api.Bot
	eventually(t, 20*time.Second, "the panel knows that the backup arrived", func() error {
		if err := p.try("GET", "/bot", nil, &state); err != nil {
			return err
		}
		if state.SentAt == nil {
			return fmt.Errorf("nothing was sent")
		}
		return nil
	})
	exit.write("/root/from-telegram.json", fmt.Appendf(nil, `{"data":%q}`, file["data"]))
	exit.sh("sed 's/.*:\"//; s/\"}//' /root/from-telegram.json | base64 -d >/root/from-telegram.backup")
	p.act("delete", u)
	exit.sh("echo " + quote(backupWords) + " | rozaneh restore --from /root/from-telegram.backup")
	eventually(t, 30*time.Second, "sign in", func() error {
		return p.try("POST", "/session", map[string]string{"username": p.username, "password": p.password}, nil)
	})
	p.profile(u.ID, model.Reality, "")
	before := len(owner.heard())
	eventually(t, 60*time.Second, "the bot answers after a restore", func() error {
		owner.writes("from-tele")
		time.Sleep(3 * time.Second)
		if len(owner.heard()) == before {
			return fmt.Errorf("silence")
		}
		return nil
	})
	if list := stranger.heard(); len(list) != 1 {
		t.Errorf("a stranger got %d answers: %v", len(list), list)
	}
	// The journal and /run also hold the commands of this test, so the pattern does not match itself.
	if out, _ := exit.try("grep -ral 'bench-bo[t]' /var/lib/rozaneh /etc/rozaneh /run; journalctl --no-pager -u 'rozaneh*' | grep 'bench-bo[t]'"); strings.TrimSpace(out) != "" {
		t.Errorf("the token lies readable on the server: %s", out)
	}
	p.do("DELETE", "/bot", nil, nil)
}
