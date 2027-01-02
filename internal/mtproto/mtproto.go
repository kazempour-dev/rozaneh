// Package mtproto runs a proxy for the Telegram app. To others it looks like
// an HTTPS site: whoever has no secret is led to the real site. Every user has
// an own secret, so that one can be stopped without the others.
package mtproto

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/9seconds/mtg/v2/antireplay"
	"github.com/9seconds/mtg/v2/events"
	"github.com/9seconds/mtg/v2/ipblocklist"
	"github.com/9seconds/mtg/v2/logger"
	"github.com/9seconds/mtg/v2/mtglib"

	"github.com/kazempour-dev/rozaneh/internal/netrule"
)

// Config is the live file that the agent writes for the proxy.
type Config struct {
	Control string `json:"control"`
	// Site is the HTTPS site whose look the proxy borrows, as host:port.
	Site  string `json:"site"`
	Users []User `json:"users"`
}

// User is an account of the proxy. Secret is a key in hexadecimal.
type User struct {
	Name   string `json:"name"`
	Secret string `json:"secret"`
}

// SecretSize is the length of a key in bytes.
const SecretSize = mtglib.SecretKeyLength

// ParseSecret reads the key of a user.
func ParseSecret(text string) (key [SecretSize]byte, err error) {
	raw, err := hex.DecodeString(text)
	if err != nil || len(raw) != len(key) {
		return key, errors.New("invalid secret of the Telegram proxy")
	}
	return [SecretSize]byte(raw), nil
}

// Usage is the traffic of one user since it was last asked for.
type Usage struct {
	Up   int64 `json:"up"`
	Down int64 `json:"down"`
	// Addresses are those with an open connection, and when each has last sent
	// something. They stay in memory: the agent only counts them.
	Addresses map[netip.Addr]time.Time `json:"addresses,omitempty"`
}

const (
	helloTime = 30 * time.Second
	// clockError is how wrong the clock of a phone may be. The replay cache covers this time.
	clockError = 10 * time.Minute
	// perUser and strangers limit the open connections of one user, and of everybody without a secret together.
	perUser, strangers = 256, 512
	// raids are the visits to the site, a few times a day, that teach the proxy how its answers look.
	raids = 3
	// pool is for a part of the library that Rozaneh does not use.
	pool = 1
	// falseAlarms is how often the replay cache may take a new connection for an old one.
	falseAlarms = 0.0001
)

// account is a user, or everybody without a secret.
type account struct {
	up, down atomic.Int64
	key      [SecretSize]byte
	proxy    *mtglib.Proxy
	conns    map[*counted]struct{}
}

// retire ends all connections. It does not wait for them.
func (a *account) retire() {
	for conn := range a.conns {
		conn.Close()
	}
	if a.proxy != nil {
		go a.proxy.Shutdown()
		a.proxy = nil
	}
}

// keys are the secrets of the users by name.
type keys map[string][SecretSize]byte

// find returns the user who has made the ClientHello, or nothing for a stranger.
func (k keys) find(hello []byte) string {
	for name, key := range k {
		if proves(hello, key) {
			return name
		}
	}
	return ""
}

type server struct {
	path    string
	network mtglib.Network
	replays mtglib.AntiReplayCache
	keys    atomic.Pointer[keys]

	mu       sync.Mutex
	site     string
	accounts map[string]*account
	stranger *account
}

// Run serves the proxy on a port until the context ends. It reads its configuration
// again whenever the file changes.
func Run(ctx context.Context, port uint16, path string) error {
	return run(ctx, port, path, network{netrule.AllowPublicOnly})
}

func run(ctx context.Context, port uint16, path string, network mtglib.Network) error {
	s := &server{
		path: path, network: network, accounts: map[string]*account{},
		replays: antireplay.NewStableBloomFilter(antireplay.DefaultStableBloomFilterMaxSize, falseAlarms),
	}
	config, err := s.load()
	if err != nil {
		return err
	}
	listener, err := net.ListenTCP("tcp", &net.TCPAddr{Port: int(port)})
	if err != nil {
		return err
	}
	socket, err := net.Listen("unix", config.Control)
	if err != nil {
		return err
	}
	usage := &http.Server{Handler: http.HandlerFunc(s.serveUsage), ReadHeaderTimeout: helloTime}
	go func() { _ = usage.Serve(socket) }()
	go s.watch(ctx)
	go func() {
		<-ctx.Done()
		listener.Close()
		usage.Close()
	}()
	for {
		conn, err := listener.AcceptTCP()
		if ctx.Err() != nil {
			return nil
		}
		if errors.Is(err, net.ErrClosed) {
			return err
		}
		if err != nil {
			time.Sleep(50 * time.Millisecond)
			continue
		}
		go func() {
			defer conn.Close()
			s.handle(conn)
		}()
	}
}

func (s *server) load() (Config, error) {
	var c Config
	data, err := os.ReadFile(s.path)
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(data, &c); err != nil {
		return c, fmt.Errorf("read %s: %w", s.path, err)
	}
	known := make(keys, len(c.Users))
	for _, u := range c.Users {
		if known[u.Name], err = ParseSecret(u.Secret); err != nil {
			return c, err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	moved := s.site != c.Site
	s.site = c.Site
	for name, a := range s.accounts {
		if key, ok := known[name]; !ok || key != a.key || moved {
			a.retire()
			a.key = key
			if !ok {
				delete(s.accounts, name)
			}
		}
	}
	for name, key := range known {
		if s.accounts[name] == nil {
			s.accounts[name] = &account{key: key, conns: map[*counted]struct{}{}}
		}
	}
	if s.stranger == nil {
		s.stranger = &account{key: mtglib.GenerateSecret("").Key, conns: map[*counted]struct{}{}}
	} else if moved {
		s.stranger.retire()
	}
	s.keys.Store(&known)
	return c, nil
}

func (s *server) watch(ctx context.Context) {
	var last time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
		if info, err := os.Stat(s.path); err == nil && !info.ModTime().Equal(last) {
			last = info.ModTime()
			_, _ = s.load()
		}
	}
}

func (s *server) handle(conn *net.TCPConn) {
	_ = conn.SetDeadline(time.Now().Add(helloTime))
	hello := readHello(conn)
	_ = conn.SetDeadline(time.Time{})
	name := s.keys.Load().find(hello)
	proxy, client, leave := s.enter(conn, hello, name)
	if proxy == nil {
		return
	}
	defer leave()
	proxy.ServeConn(client)
}

// enter registers a connection. A user who was removed a moment ago is a stranger like all others.
func (s *server) enter(conn *net.TCPConn, hello []byte, name string) (proxy *mtglib.Proxy, client *counted, leave func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, limit := s.accounts[name], perUser
	if a == nil {
		a, limit = s.stranger, strangers
	}
	if len(a.conns) >= limit {
		return nil, nil, nil
	}
	if a.proxy == nil {
		proxy, err := s.newProxy(a.key)
		if err != nil {
			return nil, nil, nil
		}
		a.proxy = proxy
	}
	client = &counted{TCPConn: conn, first: hello, up: &a.up, down: &a.down}
	a.conns[client] = struct{}{}
	return a.proxy, client, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(a.conns, client)
	}
}

func (s *server) newProxy(key [SecretSize]byte) (*mtglib.Proxy, error) {
	host, port, err := net.SplitHostPort(s.site)
	if err != nil {
		return nil, err
	}
	number, err := strconv.ParseUint(port, 10, 16)
	if err != nil {
		return nil, err
	}
	return mtglib.NewProxy(mtglib.ProxyOpts{
		Secret: mtglib.Secret{Key: key, Host: host}, Network: s.network, AntiReplayCache: s.replays,
		IPBlocklist: ipblocklist.NewNoop(), IPAllowlist: ipblocklist.NewNoop(),
		EventStream: events.NewNoopStream(), Logger: logger.NewNoopLogger(),
		Concurrency: pool, HandshakeTimeout: helloTime, TolerateTimeSkewness: clockError, PreferIP: "prefer-ipv4",
		DomainFrontingPort: uint(number), AllowFallbackOnUnknownDC: true,
		DoppelGangerURLs: []string{"https://" + s.site + "/"}, DoppelGangerPerRaid: raids,
	})
}

func (s *server) serveUsage(w http.ResponseWriter, _ *http.Request) {
	usage := map[string]Usage{}
	s.mu.Lock()
	for name, a := range s.accounts {
		u := Usage{Up: a.up.Swap(0), Down: a.down.Swap(0), Addresses: map[netip.Addr]time.Time{}}
		for conn := range a.conns {
			client := conn.RemoteAddr().(*net.TCPAddr).AddrPort().Addr().Unmap()
			server := conn.LocalAddr().(*net.TCPAddr).AddrPort().Addr().Unmap()
			// A device that uses the VPN at the same time comes from the server itself or from its network, and is counted there.
			if client.IsPrivate() || (client == server && !client.IsLoopback()) {
				continue
			}
			if last := time.Unix(conn.active.Load(), 0); last.After(u.Addresses[client]) {
				u.Addresses[client] = last
			}
		}
		if u.Up+u.Down > 0 || len(u.Addresses) > 0 {
			usage[name] = u
		}
	}
	s.mu.Unlock()
	_ = json.NewEncoder(w).Encode(usage)
}
