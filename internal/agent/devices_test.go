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

	"github.com/kazempour-dev/rozaneh/internal/driver/xray"
	"github.com/kazempour-dev/rozaneh/internal/model"
)

func TestTally(t *testing.T) {
	c := &counters{seen: map[string]map[[32]byte]sighting{}}
	at := func(address string, fresh bool) {
		last := time.Now()
		if !fresh {
			last = last.Add(-freshTime)
		}
		c.address("u", netip.MustParseAddr(address), last)
	}
	at("203.0.113.1", true)
	at("::ffff:203.0.113.1", true)
	at("127.70.1.2", true)
	at("127.70.1.3", false)
	at("2001:db8::1", true)
	at("2001:db8::2", true)
	c.device("u", "ocserv/1", sighting{fresh: true, relayed: relayed("127.64.0.9")})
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
	c.address("u", netip.MustParseAddr("203.0.113.1"), time.Now())
	c.address("u", netip.MustParseAddr("203.0.113.2"), time.Now().Add(-freshTime))
	c.device("u", "awg", sighting{fresh: true})
	c.begin()
	if len(c.seen["u"]) != 1 {
		t.Fatalf("remembered: %v", c.seen["u"])
	}
	for _, s := range c.seen["u"] {
		if !s.gone || !s.fresh {
			t.Errorf("a connection that has just ended: %+v", s)
		}
	}
	c.address("u", netip.MustParseAddr("203.0.113.1"), time.Now())
	if n := tally(c.seen["u"], func(s sighting) bool { return !s.gone }); n != 1 {
		t.Errorf("%d open addresses, want 1", n)
	}
}

func TestRelayed(t *testing.T) {
	for peer, want := range map[string]bool{
		"127.64.1.2:4000": true, "::ffff:127.127.255.255": true, "udp6:[::ffff:127.99.1.2]:7": true,
		"127.0.0.1:4000": false, "203.0.113.4:1": false, "2001:db8::1": false, "": false,
	} {
		if relayed(peer) != want {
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
