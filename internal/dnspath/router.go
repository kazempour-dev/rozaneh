// Package dnspath holds the two small servers around the DNS tunnels: a router
// that shares port 53 between tunnel servers by domain, and the authenticated
// proxy that the tunnels lead to.
package dnspath

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/netip"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

// RouterConfig is the file that the agent writes for the router.
type RouterConfig struct {
	Listen []netip.Addr `json:"listen"`
	Routes []Route      `json:"routes"`
}

// Route sends the queries below some domains to one tunnel server.
type Route struct {
	Domains []string       `json:"domains"`
	Backend netip.AddrPort `json:"backend"`
}

const (
	dnsPort        = 53
	maxMessage     = 4096
	queryLifetime  = 15 * time.Second
	maxConnections = 512
)

// RunRouter serves DNS over UDP and TCP until the context ends.
func RunRouter(ctx context.Context, config RouterConfig) error {
	r := router{routes: config.Routes}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	failed := make(chan error, 2*len(config.Listen))
	for _, addr := range config.Listen {
		at := net.TCPAddrFromAddrPort(netip.AddrPortFrom(addr, dnsPort))
		packets, err := net.ListenUDP("udp", (*net.UDPAddr)(at))
		if err != nil {
			return err
		}
		defer packets.Close()
		connections, err := net.ListenTCP("tcp", at)
		if err != nil {
			return err
		}
		defer connections.Close()
		go func() { failed <- r.serveUDP(ctx, packets) }()
		go func() { failed <- r.serveTCP(connections) }()
	}
	select {
	case <-ctx.Done():
		return nil
	case err := <-failed:
		return err
	}
}

type router struct{ routes []Route }

// backend returns the tunnel server for a query, or false for foreign names.
func (r router) backend(query []byte) (netip.AddrPort, bool) {
	var p dnsmessage.Parser
	if _, err := p.Start(query); err != nil {
		return netip.AddrPort{}, false
	}
	q, err := p.Question()
	if err != nil {
		return netip.AddrPort{}, false
	}
	name := strings.ToLower(strings.TrimSuffix(q.Name.String(), "."))
	for _, route := range r.routes {
		for _, domain := range route.Domains {
			if name == domain || strings.HasSuffix(name, "."+domain) {
				return route.Backend, true
			}
		}
	}
	return netip.AddrPort{}, false
}

// refuse turns a query into the answer of a server that does not know the name.
func refuse(query []byte) []byte {
	if len(query) < 12 || query[2]&0x80 != 0 {
		return nil
	}
	answer := append([]byte(nil), query[:12]...)
	answer[2] = answer[2]&0x79 | 0x80
	answer[3] = byte(dnsmessage.RCodeRefused)
	clear(answer[4:12])
	return answer
}

func (r router) serveUDP(ctx context.Context, conn *net.UDPConn) error {
	relays := map[netip.AddrPort]*udpRelay{}
	for _, route := range r.routes {
		relay, err := newUDPRelay(conn, route.Backend)
		if err != nil {
			return err
		}
		defer relay.upstream.Close()
		relays[route.Backend] = relay
		go relay.answers()
	}
	buffer := make([]byte, maxMessage)
	for {
		n, client, err := conn.ReadFromUDPAddrPort(buffer)
		if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
			return err
		}
		if err != nil {
			continue
		}
		if backend, ok := r.backend(buffer[:n]); ok {
			relays[backend].forward(buffer[:n], client)
		} else if answer := refuse(buffer[:n]); answer != nil {
			_, _ = conn.WriteToUDPAddrPort(answer, client)
		}
	}
}

// udpRelay sends the queries of all clients through one socket. It gives each
// query a new ID, by which it finds the client of the answer.
type udpRelay struct {
	clients  *net.UDPConn
	upstream *net.UDPConn
	mu       sync.Mutex
	next     uint16
	pending  map[uint16]pendingQuery
}

type pendingQuery struct {
	client  netip.AddrPort
	id      uint16
	expires time.Time
}

func newUDPRelay(clients *net.UDPConn, backend netip.AddrPort) (*udpRelay, error) {
	upstream, err := net.DialUDP("udp", nil, net.UDPAddrFromAddrPort(backend))
	if err != nil {
		return nil, err
	}
	_ = upstream.SetReadBuffer(1 << 20)
	return &udpRelay{clients: clients, upstream: upstream, pending: map[uint16]pendingQuery{}}, nil
}

func (u *udpRelay) forward(query []byte, client netip.AddrPort) {
	now := time.Now()
	u.mu.Lock()
	u.next++
	id := u.next
	if old, taken := u.pending[id]; taken && now.Before(old.expires) {
		u.mu.Unlock()
		return
	}
	u.pending[id] = pendingQuery{client: client, id: binary.BigEndian.Uint16(query), expires: now.Add(queryLifetime)}
	u.mu.Unlock()
	binary.BigEndian.PutUint16(query, id)
	_, _ = u.upstream.Write(query)
}

func (u *udpRelay) answers() {
	buffer := make([]byte, maxMessage)
	for {
		n, err := u.upstream.Read(buffer)
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil || n < 12 {
			continue
		}
		id := binary.BigEndian.Uint16(buffer)
		u.mu.Lock()
		query, ok := u.pending[id]
		delete(u.pending, id)
		u.mu.Unlock()
		if ok {
			binary.BigEndian.PutUint16(buffer, query.id)
			_, _ = u.clients.WriteToUDPAddrPort(buffer[:n], query.client)
		}
	}
}

func (r router) serveTCP(listener *net.TCPListener) error {
	slots := make(chan struct{}, maxConnections)
	for {
		conn, err := listener.Accept()
		if errors.Is(err, net.ErrClosed) {
			return err
		}
		if err != nil {
			time.Sleep(50 * time.Millisecond)
			continue
		}
		slots <- struct{}{}
		go func() {
			defer func() { <-slots }()
			defer conn.Close()
			r.handleTCP(conn)
		}()
	}
}

// handleTCP answers the queries of one connection over UDP to the tunnel servers.
func (r router) handleTCP(conn net.Conn) {
	upstreams := map[netip.AddrPort]net.Conn{}
	defer func() {
		for _, u := range upstreams {
			u.Close()
		}
	}()
	buffer := make([]byte, 2+maxMessage)
	for {
		_ = conn.SetDeadline(time.Now().Add(queryLifetime))
		if _, err := io.ReadFull(conn, buffer[:2]); err != nil {
			return
		}
		size := int(binary.BigEndian.Uint16(buffer))
		if size < 12 || size > maxMessage {
			return
		}
		if _, err := io.ReadFull(conn, buffer[2:2+size]); err != nil {
			return
		}
		answer := refuse(buffer[2 : 2+size])
		if backend, ok := r.backend(buffer[2 : 2+size]); ok {
			upstream := upstreams[backend]
			if upstream == nil {
				var err error
				if upstream, err = net.Dial("udp", backend.String()); err != nil {
					return
				}
				upstreams[backend] = upstream
			}
			if _, err := upstream.Write(buffer[2 : 2+size]); err != nil {
				return
			}
			_ = upstream.SetReadDeadline(time.Now().Add(queryLifetime))
			n, err := upstream.Read(buffer[2:])
			if err != nil {
				return
			}
			answer = buffer[2 : 2+n]
		}
		if answer == nil {
			return
		}
		message := binary.BigEndian.AppendUint16(nil, uint16(len(answer)))
		if _, err := conn.Write(append(message, answer...)); err != nil {
			return
		}
	}
}
