package relay

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"github.com/kazempour-dev/rozaneh/internal/score"
)

// PortError is returned when another program already uses a public port.
type PortError struct{ Port Port }

func (e PortError) Error() string {
	return "port " + strconv.Itoa(int(e.Port.Port)) + "/" + e.Port.Network + " is in use"
}

// Path is one tunnel that leads to the exit.
type Path struct {
	Name  string
	Entry netip.AddrPort
	// LastResort paths carry traffic only when no other path is alive.
	LastResort bool
	UDP        bool
	// Rank is the order that the owner wants. It is the same for all paths when Rozaneh chooses.
	Rank int
}

// Port is a public port of the edge.
type Port struct {
	Service uint16 `json:"service"`
	Network string `json:"network"`
	Port    uint16 `json:"port"`
}

// Config is the wanted state of the edge side.
type Config struct {
	Token   Token
	Paths   []Path
	Ports   []Port
	Weights score.Weights
	// Devices is true when the exit understands which device a connection belongs to.
	Devices bool
	// Shutdown mode slows down heavy connections, so that messages get through.
	Shutdown       bool
	BytesPerSecond int
}

// Status describes one path for the panel.
type Status struct {
	Name    string        `json:"name"`
	Active  bool          `json:"active"`
	Quality score.Quality `json:"quality"`
	Cause   score.Cause   `json:"cause"`
}

const (
	openTime       = 4 * time.Second
	openTimeSlow   = 25 * time.Second
	probeTime      = 4 * time.Second
	pauseShort     = 5 * time.Second
	pauseLong      = 60 * time.Second
	pauseRetry     = time.Second
	lightBytes     = 256 << 10
	maxUDPSessions = 4096
)

// Relay accepts connections of users and sends each through the best path.
type Relay struct {
	mu        sync.Mutex
	config    Config
	paths     map[string]*pathState
	chooser   score.Chooser
	evidence  score.Evidence
	listeners map[Port]io.Closer
	disguise  disguise
	// Evidence looks at the network when a path fails. It may be nil.
	Evidence func(context.Context) score.Evidence
}

type pathState struct {
	Path
	samples score.Path
	quality score.Quality
	cancel  context.CancelFunc
	conns   map[net.Conn]struct{}
	// doubt asks for a measurement at once.
	doubt chan struct{}
}

// New returns a relay without paths or ports.
func New() *Relay {
	return &Relay{paths: map[string]*pathState{}, listeners: map[Port]io.Closer{}, disguise: newDisguise()}
}

// Apply changes the paths and ports. Whatever stays the same keeps running.
func (r *Relay) Apply(ctx context.Context, c Config) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.config = c
	r.chooser.Weights = c.Weights
	for name, state := range r.paths {
		if !slices.Contains(c.Paths, state.Path) {
			state.cancel()
			state.closeAll()
			delete(r.paths, name)
		}
	}
	for _, p := range c.Paths {
		if r.paths[p.Name] == nil {
			probing, cancel := context.WithCancel(ctx)
			state := &pathState{Path: p, cancel: cancel, conns: map[net.Conn]struct{}{}, doubt: make(chan struct{}, 1)}
			r.paths[p.Name] = state
			go r.probeLoop(probing, p, state.doubt)
		}
	}
	r.choose()
	return r.listen(ctx, c.Ports)
}

func (r *Relay) listen(ctx context.Context, ports []Port) error {
	for port, l := range r.listeners {
		if !slices.Contains(ports, port) {
			l.Close()
			delete(r.listeners, port)
		}
	}
	var errs []error
	for _, port := range ports {
		if r.listeners[port] != nil {
			continue
		}
		address := ":" + strconv.Itoa(int(port.Port))
		if port.Network == "udp" {
			conn, err := net.ListenPacket("udp", address)
			if err != nil {
				errs = append(errs, PortError{port})
				continue
			}
			r.listeners[port] = conn
			go r.serveUDP(ctx, conn, port.Service)
			continue
		}
		listener, err := net.Listen("tcp", address)
		if err != nil {
			errs = append(errs, PortError{port})
			continue
		}
		r.listeners[port] = listener
		go r.serveTCP(ctx, listener, port.Service)
	}
	return errors.Join(errs...)
}

// Status returns the state of all paths in the configured order.
func (r *Relay) Status() []Status {
	r.mu.Lock()
	defer r.mu.Unlock()
	var list []Status
	for _, p := range r.config.Paths {
		state := r.paths[p.Name]
		list = append(list, Status{
			Name: p.Name, Active: r.chooser.Active() == p.Name, Quality: state.quality,
			Cause: score.Estimate(p.UDP, state.quality, r.evidence),
		})
	}
	return list
}

// Open connects to a service of the exit through the best path that answers.
func (r *Relay) Open(ctx context.Context, service uint16) (net.Conn, error) {
	conn, _, err := r.open(ctx, service, nil)
	return conn, err
}

// open connects on behalf of a client, or of the edge itself when client is nil.
func (r *Relay) open(ctx context.Context, service uint16, client net.Addr) (net.Conn, string, error) {
	r.mu.Lock()
	token := r.config.Token
	var device Device
	if client != nil && r.config.Devices {
		device = r.disguise.device(client)
	}
	order := r.order()
	r.mu.Unlock()
	for _, p := range order {
		limit := openTime
		if p.LastResort {
			limit = openTimeSlow
		}
		attempt, cancel := context.WithTimeout(ctx, limit)
		conn, err := Dial(attempt, p.Entry, token, service, device)
		cancel()
		if err == nil {
			return conn, p.Name, nil
		}
		if ctx.Err() != nil {
			return nil, "", ctx.Err()
		}
		if errors.Is(err, ErrDenied) {
			return nil, "", err
		}
		r.failed(p.Name)
	}
	return nil, "", errors.New("no path to the exit works now")
}

// order lists the paths to try: the active one, living ones by rank and score, then the rest.
func (r *Relay) order() []Path {
	states := make([]*pathState, 0, len(r.paths))
	for _, p := range r.config.Paths {
		states = append(states, r.paths[p.Name])
	}
	active := r.chooser.Active()
	rank := func(s *pathState) int {
		switch {
		case s.Name == active:
			return 0
		case s.quality.Alive && !s.LastResort:
			return 1
		case !s.LastResort:
			return 2
		}
		return 3
	}
	slices.SortStableFunc(states, func(a, b *pathState) int {
		if d := rank(a) - rank(b); d != 0 {
			return d
		}
		if a.Rank != b.Rank {
			return a.Rank - b.Rank
		}
		if a.quality.Score < b.quality.Score {
			return -1
		}
		return 1
	})
	order := make([]Path, len(states))
	for i, s := range states {
		order[i] = s.Path
	}
	return order
}

// failed sends new connections elsewhere at once. The connections that already
// run on the path stay until a measurement confirms that it is dead, because
// one lost packet must not cut off everybody.
func (r *Relay) failed(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	state := r.paths[name]
	if state == nil {
		return
	}
	state.samples.Kill()
	state.quality = state.samples.Quality(r.config.Weights)
	r.choose()
	select {
	case state.doubt <- struct{}{}:
	default:
	}
}

// closeAll ends the connections of a dead path, so that apps connect again at once.
func (s *pathState) closeAll() {
	for conn := range s.conns {
		conn.Close()
	}
}

func (r *Relay) choose() {
	candidates := make([]score.Candidate, 0, len(r.paths))
	for _, p := range r.config.Paths {
		state := r.paths[p.Name]
		candidates = append(candidates, score.Candidate{Name: p.Name, Quality: state.quality, LastResort: p.LastResort, Rank: p.Rank})
	}
	r.chooser.Update(candidates)
}

func (r *Relay) probeLoop(ctx context.Context, p Path, doubt <-chan struct{}) {
	limit, pause := probeTime, pauseShort
	if p.LastResort {
		limit, pause = openTimeSlow, pauseLong
	}
	for {
		attempt, cancel := context.WithTimeout(ctx, limit)
		sample, err := Probe(attempt, p.Entry, r.token())
		cancel()
		if ctx.Err() != nil {
			return
		}
		wait := pause + time.Duration(randomSize())*pause/maxProbe
		if err != nil {
			wait = pauseRetry + wait/4
			r.look(ctx)
		}
		r.record(p.Name, sample)
		select {
		case <-ctx.Done():
			return
		case <-doubt:
		case <-time.After(wait):
		}
	}
}

func (r *Relay) token() Token {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.config.Token
}

func (r *Relay) look(ctx context.Context) {
	if r.Evidence == nil {
		return
	}
	evidence := r.Evidence(ctx)
	r.mu.Lock()
	r.evidence = evidence
	r.mu.Unlock()
}

func (r *Relay) record(name string, sample score.Sample) {
	r.mu.Lock()
	defer r.mu.Unlock()
	state := r.paths[name]
	if state == nil {
		return
	}
	state.samples.Add(sample)
	state.quality = state.samples.Quality(r.config.Weights)
	if !state.quality.Alive {
		state.closeAll()
	}
	r.choose()
	r.evidence.TCPAlive, r.evidence.UDPAlive, r.evidence.DNSAlive = false, false, false
	for _, s := range r.paths {
		switch {
		case !s.quality.Alive:
		case s.LastResort:
			r.evidence.DNSAlive = true
		case s.UDP:
			r.evidence.UDPAlive = true
		default:
			r.evidence.TCPAlive = true
		}
	}
}

func (r *Relay) track(name string, conn net.Conn) (release func()) {
	r.mu.Lock()
	defer r.mu.Unlock()
	state := r.paths[name]
	if state == nil {
		return func() {}
	}
	state.conns[conn] = struct{}{}
	return func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		delete(state.conns, conn)
	}
}

func (r *Relay) serveTCP(ctx context.Context, listener net.Listener, service uint16) {
	for {
		conn, err := listener.Accept()
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			time.Sleep(50 * time.Millisecond)
			continue
		}
		go func() {
			defer conn.Close()
			upstream, path, err := r.open(ctx, service, conn.RemoteAddr())
			if err != nil {
				return
			}
			defer upstream.Close()
			defer r.track(path, upstream)()
			splice(conn, r.shaped(ctx, upstream))
		}()
	}
}

// shaped limits heavy connections in shutdown mode.
func (r *Relay) shaped(ctx context.Context, conn net.Conn) net.Conn {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.config.Shutdown || r.config.BytesPerSecond <= 0 {
		return conn
	}
	return &slowConn{Conn: conn, ctx: ctx, light: lightBytes, limiter: rate.NewLimiter(rate.Limit(r.config.BytesPerSecond), 32<<10)}
}

type slowConn struct {
	net.Conn
	ctx     context.Context
	light   int
	limiter *rate.Limiter
}

func (c *slowConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p[:min(len(p), c.limiter.Burst())])
	if c.light > 0 {
		c.light -= n
	} else if n > 0 {
		if wait := c.limiter.WaitN(c.ctx, n); wait != nil {
			return n, wait
		}
	}
	return n, err
}

func (c *slowConn) CloseWrite() error {
	closeWrite(c.Conn)
	return nil
}

// serveUDP keeps one stream to the exit for each client address. Addresses
// live in memory only, for as long as the session does.
func (r *Relay) serveUDP(ctx context.Context, conn net.PacketConn, service uint16) {
	var mu sync.Mutex
	sessions := map[string]chan []byte{}
	buffer := make([]byte, maxFrame)
	for {
		n, client, err := conn.ReadFrom(buffer)
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			continue
		}
		key := client.String()
		mu.Lock()
		queue := sessions[key]
		if queue == nil && len(sessions) < maxUDPSessions {
			queue = make(chan []byte, 256)
			sessions[key] = queue
			go func() {
				r.session(ctx, conn, client, service, queue)
				mu.Lock()
				delete(sessions, key)
				mu.Unlock()
			}()
		}
		mu.Unlock()
		select {
		case queue <- slices.Clone(buffer[:n]):
		default:
		}
	}
}

func (r *Relay) session(ctx context.Context, conn net.PacketConn, client net.Addr, service uint16, queue <-chan []byte) {
	stream, path, err := r.open(ctx, service, client)
	if err != nil {
		return
	}
	defer stream.Close()
	defer r.track(path, stream)()
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		reader := bufio.NewReader(stream)
		buffer := make([]byte, maxFrame)
		for {
			n, err := readFrame(reader, buffer)
			if err != nil {
				return
			}
			_, _ = conn.WriteTo(buffer[:n], client)
		}
	}()
	idle := time.NewTimer(udpIdle)
	defer idle.Stop()
	for {
		select {
		case packet := <-queue:
			if writeFrame(stream, packet) != nil {
				return
			}
			idle.Reset(udpIdle)
		case <-ended:
			return
		case <-idle.C:
			return
		case <-ctx.Done():
			return
		}
	}
}
