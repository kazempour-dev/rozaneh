package agent

import (
	"bufio"
	"io"
	"net"
	"net/netip"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/device"
	"github.com/kazempour-dev/rozaneh/internal/driver/xray"
	"github.com/kazempour-dev/rozaneh/internal/model"
	"github.com/kazempour-dev/rozaneh/internal/relay"
)

func TestTally(t *testing.T) {
	c := &counters{seen: map[string]map[mark]sighting{}}
	at := func(address string, fresh bool) {
		last := time.Now()
		if !fresh {
			last = last.Add(-freshTime)
		}
		c.address("u", device.Links, netip.MustParseAddr(address), last)
	}
	at("203.0.113.1", true)
	at("::ffff:203.0.113.1", true)
	at("127.70.1.2", true)
	at("127.70.1.3", false)
	at("2001:db8::1", true)
	at("2001:db8::2", true)
	c.session("u", "ocserv/1", model.OpenConnect, "127.64.0.9", device.Kind{})
	count := func(which func(sighting) bool) int { return tally(c.seen["u"], which) }
	if n := count(func(sighting) bool { return true }); n != 4 {
		t.Errorf("%d devices, want 4", n)
	}
	if n := count(func(s sighting) bool { return s.fresh }); n != 3 {
		t.Errorf("%d fresh devices, want 3", n)
	}
	if n := count(func(s sighting) bool { return s.relayed }); n != 3 {
		t.Errorf("%d devices through Iran, want 3", n)
	}
}

func TestShortConnectionsCount(t *testing.T) {
	c := &counters{}
	c.begin()
	c.address("u", device.Links, netip.MustParseAddr("203.0.113.1"), time.Now())
	c.address("u", device.Links, netip.MustParseAddr("203.0.113.2"), time.Now().Add(-freshTime))
	c.session("u", "awg", model.AmneziaWG, "", device.Kind{})
	c.begin()
	if len(c.seen["u"]) != 1 {
		t.Fatalf("remembered: %v", c.seen["u"])
	}
	for _, s := range c.seen["u"] {
		if !s.gone || !s.fresh {
			t.Errorf("a connection that has just ended: %+v", s)
		}
	}
	c.address("u", device.Links, netip.MustParseAddr("203.0.113.1"), time.Now())
	if n := tally(c.seen["u"], func(s sighting) bool { return !s.gone }); n != 1 {
		t.Errorf("%d open addresses, want 1", n)
	}
}

func TestConnectedDevices(t *testing.T) {
	a := &Agent{}
	c := &a.usage
	home, mobile, edge := netip.MustParseAddr("203.0.113.1"), netip.MustParseAddr("203.0.113.2"), netip.MustParseAddr("127.64.0.9")
	phone, laptop := device.Kind{System: "android", App: "v2rayNG"}, device.Kind{System: "windows"}
	for _, m := range []Meeting{{"u", home, phone}, {"u", home, phone}, {"u", home, laptop}, {"u", mobile, laptop}, {"other", edge, phone}} {
		a.Meet(m)
	}
	c.begin()
	c.address("u", device.Links, home, time.Now())
	c.address("u", device.Way(model.Telegram), home, time.Now())
	c.session("u", "ovpn/1", model.OpenVPN, "203.0.113.2:4000", device.Kind{})
	c.session("u", "ocserv/1", model.OpenConnect, "127.64.0.9", device.Recognise("AnyConnect Darwin_i386 4.1"))
	for i := range c.seen["u"] {
		s := c.seen["u"][i]
		if slices.Contains(s.ways, device.Links) {
			s.since = s.since.Add(-time.Hour)
			c.seen["u"][i] = s
		}
	}
	c.begin()
	c.address("u", device.Links, home, time.Now())
	c.address("u", device.Way(model.Telegram), home, time.Now())
	c.session("u", "ovpn/1", model.OpenVPN, "203.0.113.2:4000", device.Kind{})
	c.session("u", "ocserv/1", model.OpenConnect, "127.64.0.9", device.Recognise("AnyConnect Darwin_i386 4.1"))
	list := c.list("u")
	if len(list) != 3 {
		t.Fatalf("%d devices, want 3: %+v", len(list), list)
	}
	first := list[0]
	if !slices.Equal(first.Ways, []device.Way{device.Links, "telegram"}) || !slices.Equal(first.Kinds, []device.Kind{phone}) || time.Since(first.Since) < time.Hour-time.Minute {
		t.Errorf("the phone at home: %+v", first)
	}
	for _, d := range list[1:] {
		switch d.Ways[0] {
		case "openvpn":
			if d.Relayed || !slices.Equal(d.Kinds, []device.Kind{laptop}) {
				t.Errorf("the laptop: %+v", d)
			}
		case "openconnect":
			if !d.Relayed || !slices.Equal(d.Kinds, []device.Kind{{App: "AnyConnect"}}) {
				t.Errorf("through Iran: %+v", d)
			}
		default:
			t.Errorf("unexpected: %+v", d)
		}
	}
}

func TestMeetingsAreFew(t *testing.T) {
	m := meetings{}
	for i := range 2 * metMost {
		m.add("u", meeting{from: mark{byte(i)}, kind: device.Kind{System: "ios"}, last: time.Now()})
	}
	if len(m["u"]) != metMost || len(m.at("u", mark{0})) != 0 || len(m.at("u", mark{2*metMost - 1})) != 1 {
		t.Errorf("remembered %d", len(m["u"]))
	}
	m.add("v", meeting{kind: device.Kind{System: "ios"}, last: time.Now().Add(-metTime - time.Minute)})
	if len(m.at("v", mark{})) != 0 {
		t.Error("an old meeting still counts")
	}
}

func TestRelayed(t *testing.T) {
	for peer, want := range map[string]bool{
		"127.64.1.2:4000": true, "::ffff:127.127.255.255": true, "udp6:[::ffff:127.99.1.2]:7": true,
		"127.0.0.1:4000": false, "203.0.113.4:1": false, "2001:db8::1": false, "": false,
	} {
		if a := addressOf(peer); a.IsValid() && relay.Devices.Contains(a.Unmap()) != want || !a.IsValid() && want {
			t.Errorf("%q: not %v", peer, want)
		}
	}
}

func TestCountersForgetEndedSessions(t *testing.T) {
	c := &counters{last: map[string][2]int64{"ocserv/1": {5, 5}, "awg/u": {7, 7}}, heard: map[string]time.Time{}}
	c.begin()
	if !c.total(model.OpenConnect, "ocserv/2", "u", 1, 1) {
		t.Error("a new session does not count")
	}
	c.heard["ocserv/2"] = time.Now().Add(-freshTime)
	if c.total(model.OpenConnect, "ocserv/2", "u", 1, 9) {
		t.Error("a session counts although its app sends nothing")
	}
	if !c.total(model.OpenConnect, "ocserv/2", "u", 2, 9) {
		t.Error("a session does not count although its app speaks again")
	}
	c.forget("ocserv/")
	if _, old := c.last["ocserv/1"]; old || len(c.last) != 2 {
		t.Errorf("remembered: %v", c.last)
	}
}

func TestWhoIsCutOff(t *testing.T) {
	user := func(alias, secret string, tags ...string) xray.User {
		return xray.User{Alias: alias, UUID: secret, Password: secret, Tags: tags}
	}
	before := []xray.User{user("same", "1", "a"), user("gone", "1", "a"), user("renewed", "1", "a"), user("less", "1", "a", "b"), user("more", "1", "a")}
	after := []xray.User{user("same", "1", "a"), user("renewed", "2", "a"), user("less", "1", "a"), user("more", "1", "b", "a"), user("new", "1", "a")}
	got := lostXray(before, after)
	slices.Sort(got)
	if want := []string{"gone", "less", "renewed"}; !slices.Equal(got, want) {
		t.Errorf("cut off %v, want %v", got, want)
	}
	if got := lost(map[string]string{"a": "1", "b": "1", "c": "1"}, map[string]string{"a": "1", "b": "2"}); len(got) != 2 || slices.Contains(got, "a") {
		t.Errorf("cut off %v", got)
	}
}

// openVPN answers like the management interface: slowly, and never after the other side has left.
func openVPN(t *testing.T, conn net.Conn) {
	t.Helper()
	answers := map[string]string{
		"status 3":  "TITLE\tOpenVPN\r\nCLIENT_LIST\tu\t127.64.1.2:5\t\t\t10\t20\t\t\tu\t7\r\nEND\r\n",
		"kill gone": "ERROR: common name 'gone' not found\r\n",
		"kill u":    "SUCCESS: common name 'u' found, 1 client(s) killed\r\n",
	}
	_, _ = io.WriteString(conn, ">INFO:OpenVPN Management Interface\r\n")
	lines := bufio.NewScanner(conn)
	for lines.Scan() {
		time.Sleep(10 * time.Millisecond)
		_, _ = io.WriteString(conn, answers[lines.Text()])
	}
}

func TestConverseWaitsForAnswers(t *testing.T) {
	// A real socket, because a pipe has no buffer and both sides speak first.
	listener, err := net.Listen("unix", filepath.Join(t.TempDir(), "control.sock"))
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	near, err := net.Dial("unix", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer near.Close()
	_ = near.SetDeadline(time.Now().Add(10 * time.Second))
	far, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	go openVPN(t, far)
	lines, err := converse(near, []string{"kill gone", "status 3", "kill u"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(lines, func(line string) bool { return strings.HasPrefix(line, "CLIENT_LIST\tu\t") }) {
		t.Errorf("the answer is lost: %q", lines)
	}
	far.Close()
	if _, err := converse(near, []string{"status 3"}); err == nil {
		t.Error("no answer counts as one")
	}
}
