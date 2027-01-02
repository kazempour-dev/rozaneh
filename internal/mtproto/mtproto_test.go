package mtproto

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/9seconds/mtg/v2/essentials"

	"github.com/kazempour-dev/rozaneh/internal/mtproto/mtprototest"
	"github.com/kazempour-dev/rozaneh/internal/netrule"
)

// lab leads every connection to Telegram to a centre on this computer.
type lab struct {
	network
	centre string
}

func (l lab) Dial(_, _ string) (essentials.Conn, error) {
	return l.network.Dial("tcp", l.centre)
}

type bench struct {
	t      *testing.T
	site   *httptest.Server
	path   string
	port   uint16
	config Config
}

func start(t *testing.T) *bench {
	t.Helper()
	site := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "the real site") }))
	t.Cleanup(site.Close)
	_, sitePort, _ := net.SplitHostPort(site.Listener.Addr().String())
	centre, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { centre.Close() })
	go func() {
		for {
			conn, err := centre.Accept()
			if err != nil {
				return
			}
			go func() { _ = mtprototest.ServeCentre(conn) }()
		}
	}()
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := free.Addr().(*net.TCPAddr).Port
	free.Close()
	dir := t.TempDir()
	b := &bench{t: t, site: site, port: uint16(port), path: filepath.Join(dir, "config.json"), config: Config{
		Control: filepath.Join(dir, "control.sock"), Site: "localhost:" + sitePort,
		Users: []User{{"ali", key()}, {"sara", key()}},
	}}
	b.write()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error)
	go func() { done <- run(ctx, b.port, b.path, lab{centre: centre.Addr().String()}) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	b.eventually("the proxy starts", func() bool {
		conn, err := net.Dial("unix", b.config.Control)
		if err == nil {
			conn.Close()
		}
		return err == nil
	})
	return b
}

func key() string {
	raw := make([]byte, 16)
	rand.Read(raw)
	return hex.EncodeToString(raw)
}

func (b *bench) write() {
	b.t.Helper()
	data, err := json.Marshal(b.config)
	if err != nil {
		b.t.Fatal(err)
	}
	if err := os.WriteFile(b.path, data, 0o600); err != nil {
		b.t.Fatal(err)
	}
}

func (b *bench) eventually(what string, ok func() bool) {
	b.t.Helper()
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if ok() {
			return
		}
	}
	b.t.Fatalf("it never happened: %s", what)
}

func (b *bench) link(user int) mtprototest.Link {
	raw, _ := hex.DecodeString(b.config.Users[user].Secret)
	host, _, _ := net.SplitHostPort(b.config.Site)
	return mtprototest.Link{Address: netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), b.port).String(), Key: raw, Site: host}
}

func (b *bench) usage() map[string]Usage {
	b.t.Helper()
	client := http.Client{Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", b.config.Control)
	}}}
	response, err := client.Get("http://proxy/usage")
	if err != nil {
		b.t.Fatal(err)
	}
	defer response.Body.Close()
	var usage map[string]Usage
	if err := json.NewDecoder(response.Body).Decode(&usage); err != nil {
		b.t.Fatal(err)
	}
	return usage
}

// talk sends data to the centre and expects the same back.
func talk(t *testing.T, conn net.Conn, size int) {
	t.Helper()
	_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
	sent := make([]byte, size)
	rand.Read(sent)
	go func() { _, _ = conn.Write(sent) }()
	got := make([]byte, size)
	if _, err := io.ReadFull(conn, got); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(sent, got) {
		t.Fatal("the centre got something else")
	}
}

func TestEveryUserReachesTelegram(t *testing.T) {
	b := start(t)
	conns := map[int]net.Conn{}
	for user, centre := range map[int]int16{0: 2, 1: -4} {
		conn, err := b.link(user).Dial(t.Context(), centre)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		asked := make([]byte, 2)
		if _, err := io.ReadFull(conn, asked); err != nil {
			t.Fatal(err)
		}
		if got := int16(uint16(asked[0]) | uint16(asked[1])<<8); got != centre {
			t.Errorf("the proxy asked for centre %d instead of %d", got, centre)
		}
		conns[user] = conn
	}
	const size = 300 << 10
	talk(t, conns[0], size)
	usage := b.usage()
	if u := usage["ali"]; u.Up < size || u.Down < size || u.Up > size*2 || len(u.Addresses) != 1 {
		t.Errorf("the traffic of the first user is %+v", u)
	}
	if u := usage["sara"]; u.Up == 0 || u.Up > 10<<10 {
		t.Errorf("the traffic of the second user is %+v", u)
	}
	if u := b.usage()["ali"]; u.Up+u.Down != 0 {
		t.Errorf("traffic is counted twice: %+v", u)
	}
	conns[0].Close()
	b.eventually("the address is forgotten", func() bool { return len(b.usage()["ali"].Addresses) == 0 })
}

func TestStrangersGetTheRealSite(t *testing.T) {
	b := start(t)
	address := b.link(0).Address
	visit := func() {
		t.Helper()
		client := b.site.Client()
		defer client.CloseIdleConnections()
		response, err := client.Get("https://" + address + "/")
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		if body, _ := io.ReadAll(response.Body); string(body) != "the real site" {
			t.Errorf("a browser got %q", body)
		}
	}
	visit()

	response, err := http.Get("http://" + address + "/")
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusBadRequest {
		t.Errorf("plain HTTP got %d, the site answers 400", response.StatusCode)
	}

	wrong := b.link(0)
	wrong.Key = make([]byte, 16)
	if conn, err := wrong.Dial(t.Context(), 2); err == nil {
		conn.Close()
		t.Error("a wrong secret opened the proxy")
	}
	late, err := net.Dial("tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	defer late.Close()
	if _, err := b.link(0).Greet(late, 2, time.Now().Add(-time.Hour)); err == nil {
		t.Error("an old ClientHello opened the proxy")
	}
	visit()
}

func TestReplayGetsTheRealSite(t *testing.T) {
	b := start(t)
	link := b.link(0)
	hello, err := link.Hello(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	ask := func() error {
		conn, err := net.Dial("tcp", link.Address)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
		return link.Ask(conn, hello)
	}
	if err := ask(); err != nil {
		t.Fatal(err)
	}
	if err := ask(); err == nil {
		t.Error("whoever repeats a recorded message learns that this is a proxy")
	}
}

func TestLosingAccessCutsConnections(t *testing.T) {
	b := start(t)
	open := func(user int) net.Conn {
		t.Helper()
		conn, err := b.link(user).Dial(t.Context(), 2)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.Close() })
		_, _ = io.ReadFull(conn, make([]byte, 2))
		talk(t, conn, 1000)
		return conn
	}
	ali, sara := open(0), open(1)
	old := b.link(0)
	b.config.Users = b.config.Users[1:]
	b.write()
	_ = ali.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := ali.Read(make([]byte, 1)); err == nil || strings.Contains(err.Error(), "timeout") {
		t.Errorf("the connection of a removed user lives on: %v", err)
	}
	if conn, err := old.Dial(t.Context(), 2); err == nil {
		conn.Close()
		t.Error("a removed user came back")
	}
	talk(t, sara, 1000)

	b.config.Users[0].Secret = key()
	b.write()
	_ = sara.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := sara.Read(make([]byte, 1)); err == nil || strings.Contains(err.Error(), "timeout") {
		t.Errorf("the connection with an old secret lives on: %v", err)
	}
	b.eventually("the new secret works", func() bool {
		conn, err := b.link(0).Dial(t.Context(), 2)
		if err == nil {
			conn.Close()
		}
		return err == nil
	})
}

func TestBrokenSecret(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"users":[{"name":"ali","secret":"short"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Run(t.Context(), 0, path); err == nil {
		t.Error("a broken secret was accepted")
	}
}

func TestPrivateNetworksStayClosed(t *testing.T) {
	site := httptest.NewServer(http.NotFoundHandler())
	defer site.Close()
	n := network{netrule.AllowPublicOnly}
	if _, err := n.Dial("tcp", site.Listener.Addr().String()); !errors.Is(err, netrule.ErrForbidden) {
		t.Errorf("the proxy reached this computer: %v", err)
	}
	if _, err := n.MakeHTTPClient(nil).Get(site.URL); !errors.Is(err, netrule.ErrForbidden) {
		t.Errorf("a visit reached this computer: %v", err)
	}
}
