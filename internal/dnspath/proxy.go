package dnspath

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/time/rate"

	"github.com/kazempour-dev/rozaneh/internal/netrule"
)

// ProxyConfig is the live file that the agent writes for the proxy.
type ProxyConfig struct {
	Listen  netip.AddrPort `json:"listen"`
	Control string         `json:"control"`
	// Ingress is where the accounts of edges lead. They reach nothing else.
	Ingress netip.AddrPort `json:"ingress"`
	// Shutdown mode limits heavy traffic, so that messages get through.
	Shutdown bool `json:"shutdown"`
	// BytesPerSecond is the limit of each user in shutdown mode.
	BytesPerSecond int         `json:"bytesPerSecond"`
	Users          []ProxyUser `json:"users"`
}

// ProxyUser is an account of the proxy.
type ProxyUser struct {
	Name string `json:"name"`
	Hash string `json:"hash"`
	Edge bool   `json:"edge"`
}

// IngressHost is the name under which edges ask for the ingress.
const IngressHost = "ingress.invalid"

// HashPassword returns the stored form of a generated password.
func HashPassword(password string) string {
	sum := sha256.Sum256([]byte(password))
	return hex.EncodeToString(sum[:])
}

const (
	handshakeTime = 30 * time.Second
	idleTime      = 10 * time.Minute
	dialTime      = 15 * time.Second
	// lightBytes of every connection pass without a limit, enough for messages.
	lightBytes = 64 << 10
	// perUser limits the connections of one user.
	perUser = 256
)

// Usage is the traffic of one user since it was last asked for.
type Usage struct {
	Up   int64 `json:"up"`
	Down int64 `json:"down"`
	// Connected is true while the user has an open connection.
	Connected bool `json:"connected"`
}

type account struct {
	up, down atomic.Int64
	limiter  *rate.Limiter
	// hash is the password under which the connections were opened.
	hash  string
	conns map[net.Conn]struct{}
}

// cut ends all connections.
func (a *account) cut() {
	for conn := range a.conns {
		conn.Close()
	}
}

type proxy struct {
	path     string
	config   atomic.Pointer[ProxyConfig]
	mu       sync.Mutex
	accounts map[string]*account
}

// RunProxy serves SOCKS5 with passwords until the context ends. It reads its
// configuration again whenever the file changes.
func RunProxy(ctx context.Context, path string) error {
	p := &proxy{path: path, accounts: map[string]*account{}}
	if err := p.load(); err != nil {
		return err
	}
	config := p.config.Load()
	listener, err := net.Listen("tcp", config.Listen.String())
	if err != nil {
		return err
	}
	control, err := net.Listen("unix", config.Control)
	if err != nil {
		return err
	}
	server := &http.Server{Handler: http.HandlerFunc(p.serveUsage), ReadHeaderTimeout: handshakeTime}
	go func() { _ = server.Serve(control) }()
	go p.watch(ctx)
	go func() {
		<-ctx.Done()
		listener.Close()
		server.Close()
	}()
	for {
		conn, err := listener.Accept()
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
			p.handle(ctx, conn)
		}()
	}
}

func (p *proxy) load() error {
	data, err := os.ReadFile(p.path)
	if err != nil {
		return err
	}
	var c ProxyConfig
	if err := json.Unmarshal(data, &c); err != nil {
		return fmt.Errorf("read %s: %w", p.path, err)
	}
	limit, burst := rate.Inf, lightBytes
	if c.Shutdown && c.BytesPerSecond > 0 {
		limit = rate.Limit(c.BytesPerSecond)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	allowed := make(map[string]bool, len(c.Users))
	for _, u := range c.Users {
		allowed[u.Name] = true
		a := p.accounts[u.Name]
		if a == nil {
			a = &account{limiter: rate.NewLimiter(limit, burst), conns: map[net.Conn]struct{}{}}
			p.accounts[u.Name] = a
		}
		if a.hash != u.Hash {
			a.cut()
			a.hash = u.Hash
		}
		if u.Edge {
			a.limiter.SetLimit(rate.Inf)
		} else {
			a.limiter.SetLimit(limit)
		}
	}
	for name, a := range p.accounts {
		if !allowed[name] {
			a.cut()
			a.hash = ""
		}
	}
	// Only now, because everybody who may sign in needs an account.
	p.config.Store(&c)
	return nil
}

// enter registers a connection of a user who has signed in. It refuses users
// who have lost their access in the meantime or have too many connections.
func (p *proxy) enter(user ProxyUser, conn net.Conn) (a *account, leave func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	a = p.accounts[user.Name]
	if a.hash != user.Hash || len(a.conns) >= perUser {
		return nil, nil
	}
	a.conns[conn] = struct{}{}
	return a, func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		delete(a.conns, conn)
	}
}

func (p *proxy) watch(ctx context.Context) {
	var last time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
		if info, err := os.Stat(p.path); err == nil && !info.ModTime().Equal(last) {
			last = info.ModTime()
			_ = p.load()
		}
	}
}

func (p *proxy) serveUsage(w http.ResponseWriter, _ *http.Request) {
	usage := map[string]Usage{}
	p.mu.Lock()
	for name, a := range p.accounts {
		if u := (Usage{Up: a.up.Swap(0), Down: a.down.Swap(0), Connected: len(a.conns) > 0}); u != (Usage{}) {
			usage[name] = u
		}
	}
	p.mu.Unlock()
	_ = json.NewEncoder(w).Encode(usage)
}

// SOCKS5 replies, from RFC 1928.
const (
	replyOK          = 0
	replyFailure     = 1
	replyForbidden   = 2
	replyUnreachable = 4
	replyCommand     = 7
)

func (p *proxy) handle(ctx context.Context, conn net.Conn) {
	_ = conn.SetDeadline(time.Now().Add(handshakeTime))
	user, err := p.authenticate(conn)
	if err != nil {
		return
	}
	a, leave := p.enter(user, conn)
	if a == nil {
		return
	}
	defer leave()

	host, port, reply := readRequest(conn)
	var target net.Conn
	if reply == replyOK {
		target, reply = p.dial(ctx, user, host, port)
	}
	if _, err := conn.Write([]byte{5, reply, 0, 1, 0, 0, 0, 0, 0, 0}); err != nil || reply != replyOK {
		if target != nil {
			target.Close()
		}
		return
	}
	defer target.Close()
	_ = conn.SetDeadline(time.Time{})
	go func() {
		copyCounted(ctx, target, conn, &a.up, a.limiter)
		if half, ok := target.(*net.TCPConn); ok {
			_ = half.CloseWrite()
		}
	}()
	copyCounted(ctx, conn, target, &a.down, a.limiter)
}

func (p *proxy) authenticate(conn net.Conn) (ProxyUser, error) {
	methods, err := readBlock(conn, 5)
	if err != nil {
		return ProxyUser{}, err
	}
	if !slices.Contains(methods, 2) {
		_, _ = conn.Write([]byte{5, 0xff})
		return ProxyUser{}, errors.New("password login missing")
	}
	if _, err := conn.Write([]byte{5, 2}); err != nil {
		return ProxyUser{}, err
	}
	name, err := readBlock(conn, 1)
	if err != nil {
		return ProxyUser{}, err
	}
	password, err := readString(conn)
	if err != nil {
		return ProxyUser{}, err
	}
	hash := HashPassword(string(password))
	for _, u := range p.config.Load().Users {
		if u.Name == string(name) && subtle.ConstantTimeCompare([]byte(u.Hash), []byte(hash)) == 1 {
			_, err := conn.Write([]byte{1, 0})
			return u, err
		}
	}
	_, _ = conn.Write([]byte{1, 1})
	return ProxyUser{}, errors.New("wrong login")
}

// readBlock reads a version byte and a string with its length.
func readBlock(r io.Reader, version byte) ([]byte, error) {
	var head [1]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return nil, err
	}
	if head[0] != version {
		return nil, errors.New("unknown version")
	}
	return readString(r)
}

func readString(r io.Reader) ([]byte, error) {
	var size [1]byte
	if _, err := io.ReadFull(r, size[:]); err != nil {
		return nil, err
	}
	text := make([]byte, size[0])
	_, err := io.ReadFull(r, text)
	return text, err
}

func readRequest(r io.Reader) (host string, port uint16, reply byte) {
	var head [4]byte
	if _, err := io.ReadFull(r, head[:]); err != nil || head[0] != 5 {
		return "", 0, replyFailure
	}
	switch head[3] {
	case 1, 4:
		raw := make([]byte, 4)
		if head[3] == 4 {
			raw = make([]byte, 16)
		}
		if _, err := io.ReadFull(r, raw); err != nil {
			return "", 0, replyFailure
		}
		addr, _ := netip.AddrFromSlice(raw)
		host = addr.String()
	case 3:
		name, err := readString(r)
		if err != nil || len(name) == 0 {
			return "", 0, replyFailure
		}
		host = string(name)
	default:
		return "", 0, replyFailure
	}
	var raw [2]byte
	if _, err := io.ReadFull(r, raw[:]); err != nil {
		return "", 0, replyFailure
	}
	if head[1] != 1 {
		return "", 0, replyCommand
	}
	return host, binary.BigEndian.Uint16(raw[:]), replyOK
}

// dial connects to an allowed destination. The check runs on the address that
// is really used, after the name was resolved.
func (p *proxy) dial(ctx context.Context, user ProxyUser, host string, port uint16) (net.Conn, byte) {
	ctx, cancel := context.WithTimeout(ctx, dialTime)
	defer cancel()
	if user.Edge {
		if host != IngressHost {
			return nil, replyForbidden
		}
		conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", p.config.Load().Ingress.String())
		if err != nil {
			return nil, replyUnreachable
		}
		return conn, replyOK
	}
	dialer := net.Dialer{Control: netrule.AllowPublicOnly}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(int(port))))
	switch {
	case errors.Is(err, netrule.ErrForbidden):
		return nil, replyForbidden
	case err != nil:
		return nil, replyUnreachable
	}
	return conn, replyOK
}

func copyCounted(ctx context.Context, dst, src net.Conn, counter *atomic.Int64, limiter *rate.Limiter) {
	buffer := make([]byte, 16<<10)
	light := lightBytes
	for {
		_ = src.SetReadDeadline(time.Now().Add(idleTime))
		n, err := src.Read(buffer)
		if n > 0 {
			counter.Add(int64(n))
			if light > 0 {
				light -= n
			} else if limiter.WaitN(ctx, n) != nil {
				return
			}
			if _, err := dst.Write(buffer[:n]); err != nil {
				return
			}
		}
		if err != nil {
			return
		}
	}
}
