package edge

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/agent"
	"github.com/kazempour-dev/rozaneh/internal/certs"
	"github.com/kazempour-dev/rozaneh/internal/code"
	"github.com/kazempour-dev/rozaneh/internal/core"
	"github.com/kazempour-dev/rozaneh/internal/driver"
	"github.com/kazempour-dev/rozaneh/internal/driver/tunnel"
	"github.com/kazempour-dev/rozaneh/internal/relay"
	"github.com/kazempour-dev/rozaneh/internal/release"
	"github.com/kazempour-dev/rozaneh/internal/score"
)

// Membership is what an edge remembers about one exit. It names no user.
type Membership struct {
	Invitation Invitation `json:"invitation"`
	Identity   certs.Pair `json:"identity"`
	// Listen is where this edge accepts calls from the exit.
	Listen uint16 `json:"listen"`
	// Waits is true when the edge was set up offline and never calls by itself.
	Waits    bool             `json:"waits"`
	Revision string           `json:"revision"`
	Config   *core.EdgeConfig `json:"config,omitempty"`

	// mu guards the change of Config, which probes and downloads read at the same time.
	mu sync.Mutex
	// received is the last order, and test the last measurement. Both end with the process.
	received string
	test     *core.TestReport
}

func (x *Membership) config() *core.EdgeConfig {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.Config
}

// Memory is the file of an edge.
type Memory struct {
	path string
	mu   sync.Mutex
	list []*Membership
}

// OpenMemory reads the file of an edge. A missing file is an edge without exits.
func OpenMemory(path string) (*Memory, error) {
	m := &Memory{path: path}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &m.list); err != nil {
		return nil, err
	}
	for _, x := range m.list {
		if err := x.forgetForeign(); err != nil {
			return nil, err
		}
	}
	return m, nil
}

// forgetForeign asks for the configuration again when an earlier version has
// stored it. That version has left out whatever it did not know, but the exit
// would believe that this edge has everything.
func (x *Membership) forgetForeign() error {
	if x.Config == nil {
		return nil
	}
	revision, err := revisionOf(*x.Config)
	if err == nil && revision != x.Revision {
		x.Revision = ""
	}
	return err
}

func (m *Memory) save() error {
	data, err := json.Marshal(m.list)
	if err != nil {
		return err
	}
	temp := m.path + ".new"
	if err := os.WriteFile(temp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(temp, m.path)
}

// Exits returns how many exits this edge serves.
func (m *Memory) Exits() int { return len(m.list) }

// add replaces an earlier membership of the same exit.
func (m *Memory) add(x *Membership) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.list = slices.DeleteFunc(m.list, func(old *Membership) bool { return old.Invitation.Certificate == x.Invitation.Certificate })
	m.list = append(m.list, x)
	return m.save()
}

// Join proves an online code to the exit and stores the membership.
func (m *Memory) Join(ctx context.Context, invitation Invitation, input string, port uint16) error {
	pairing, err := code.ParsePairing(input)
	if err != nil {
		return err
	}
	_, identity, err := certs.NewNamedIdentity(edgeName)
	if err != nil {
		return err
	}
	x := &Membership{Invitation: invitation, Identity: identity, Listen: port}
	conn, err := x.dialExit(ctx, nil)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrNoReply, err)
	}
	defer conn.Close()
	own, err := identity.Leaf()
	if err != nil {
		return err
	}
	exit, err := certs.Pair{Chain: invitation.Certificate}.Leaf()
	if err != nil {
		return err
	}
	var answer pairAnswer
	if err := call(ctx, clientOn(conn), pathPair, pairRequest{Proof: proof("edge", pairing, own.Raw, exit.Raw), Listen: port}, &answer); err != nil {
		return err
	}
	if !hmac.Equal(answer.Proof, proof("exit", pairing, own.Raw, exit.Raw)) {
		return ErrProof
	}
	return m.add(x)
}

// Belongs reports whether the exit of the invitation still knows this edge.
func (m *Memory) Belongs(ctx context.Context, invitation Invitation) bool {
	for _, x := range m.list {
		if x.Invitation.Certificate != invitation.Certificate || x.Waits {
			continue
		}
		conn, err := x.dialExit(ctx, nil)
		if err != nil {
			return false
		}
		defer conn.Close()
		var answer syncAnswer
		return call(ctx, clientOn(conn), pathSync, syncRequest{}, &answer) == nil
	}
	return false
}

// JoinOffline prepares the edge for a call from the exit and returns the reply code.
func (m *Memory) JoinOffline(invitation Invitation, address netip.Addr, port uint16) (string, error) {
	if invitation.Secret == "" || !address.IsValid() || port == 0 {
		return "", ErrCode
	}
	key, identity, err := certs.NewNamedIdentity(edgeName)
	if err != nil {
		return "", err
	}
	x := &Membership{Invitation: invitation, Identity: identity, Listen: port, Waits: true}
	reply := code.Reply{PairingID: invitation.Number, Address: netip.AddrPortFrom(address, port), Key: key}
	reply.Proof = replyProof(invitation.Secret, reply.PairingID, reply.Address, key)
	x.Invitation.Secret = ""
	return reply.String(), m.add(x)
}

func (x *Membership) dialExit(ctx context.Context, r *relay.Relay) (net.Conn, error) {
	addresses := x.Invitation.Exits
	if config := x.config(); config != nil && len(config.Exits) > 0 {
		addresses = config.Exits
	}
	var errs []error
	for _, address := range addresses {
		conn, err := (&net.Dialer{Timeout: 8 * time.Second}).DialContext(ctx, "tcp", address)
		if err == nil {
			var secured net.Conn
			if secured, err = dialTLS(ctx, conn, x.Identity, x.Invitation.Certificate, x.Invitation.Name); err == nil {
				return secured, nil
			}
		}
		errs = append(errs, err)
	}
	if r == nil {
		return nil, errors.Join(errs...)
	}
	// The tunnels lead to the same control server when the direct way is closed.
	conn, err := r.Open(ctx, relay.ServiceControl)
	if err != nil {
		return nil, errors.Join(append(errs, err)...)
	}
	return dialTLS(ctx, conn, x.Identity, x.Invitation.Certificate, x.Invitation.Name)
}

func call(ctx context.Context, client *http.Client, path string, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://exit"+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusOK:
		return json.NewDecoder(response.Body).Decode(out)
	case http.StatusForbidden:
		return ErrCode
	}
	return fmt.Errorf("the exit answered %s", response.Status)
}

// Runner keeps all memberships of an edge alive.
type Runner struct {
	Memory  *Memory
	Agent   Agent
	Version string
	// Source tells which files prove a version, and Inbox is where they wait for the agent.
	Source release.Source
	Inbox  string

	mu      sync.Mutex
	problem string
	// failed is true when the agent did not take the last instructions. The firewall may be missing then.
	failed    bool
	receiving bool
	update    *core.UpdateReport
}

// Agent is what an edge needs from its local agent.
type Agent interface {
	Apply(ctx context.Context, d agent.Desired) (agent.Report, error)
	Receive(ctx context.Context, version string) error
	UpdateStatus(ctx context.Context) (release.Status, error)
}

// Run works with the last good configuration at once and follows all exits until the context ends.
func (r *Runner) Run(ctx context.Context) error {
	// Whatever lies in the inbox belongs to an update that has ended.
	if err := clearInbox(r.Inbox, ""); err != nil {
		return err
	}
	r.apply(ctx)
	var wait sync.WaitGroup
	for _, x := range r.Memory.list {
		wait.Go(func() { r.follow(ctx, x) })
	}
	wait.Wait()
	return nil
}

// apply merges what all exits want. The kinds of instructions are checked here
// too: an exit can order tunnels, open ports and limit its own ports to a CDN, and nothing else.
func (r *Runner) apply(ctx context.Context) {
	r.Memory.mu.Lock()
	merged := agent.Desired{}
	for _, x := range r.Memory.list {
		// The exit may call before there is any configuration.
		merged.OpenPorts = append(merged.OpenPorts, driver.Endpoint{Network: "tcp", Address: netip.AddrPortFrom(netip.IPv4Unspecified(), x.Listen)})
		if x.Config != nil {
			merged.Tunnels = append(merged.Tunnels, x.Config.Desired.Tunnels...)
			merged.OpenPorts = append(merged.OpenPorts, x.Config.Desired.OpenPorts...)
			merged.CDNPorts = append(merged.CDNPorts, x.hiddenPorts()...)
			merged.CDNRanges = append(merged.CDNRanges, x.Config.Desired.CDNRanges...)
		}
	}
	r.Memory.mu.Unlock()
	merged.Tunnels = slices.DeleteFunc(merged.Tunnels, func(p tunnel.Params) bool { return !p.OnEdge })
	report, err := r.Agent.Apply(ctx, merged)
	problem := report.Error
	for _, u := range report.Units {
		if !u.OK {
			problem = u.Unit + ": " + u.Error
		}
	}
	if err != nil {
		problem = err.Error()
	}
	r.mu.Lock()
	r.problem, r.failed = problem, err != nil || report.Error != ""
	r.mu.Unlock()
}

// hiddenPorts are the ports of this exit that only a CDN may reach.
func (x *Membership) hiddenPorts() []uint16 {
	return slices.DeleteFunc(slices.Clone(x.Config.Desired.CDNPorts), func(p uint16) bool {
		return !slices.ContainsFunc(x.Config.Relay.Ports, func(open relay.Port) bool { return open.Port == p })
	})
}

func (r *Runner) unprotected() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.failed
}

func (r *Runner) follow(ctx context.Context, x *Membership) {
	path := relay.New()
	path.Evidence = x.evidence
	taken := r.relay(ctx, path, x)
	calls := make(chan net.Conn)
	go x.answer(ctx, calls)
	for ctx.Err() == nil {
		if r.unprotected() {
			r.apply(ctx)
			taken = r.relay(ctx, path, x)
		}
		conn, err := x.connect(ctx, path, calls)
		if err == nil {
			client := clientOn(conn)
			for err == nil && ctx.Err() == nil {
				var changed bool
				changed, err = r.exchange(ctx, client, x, path, taken)
				if changed || r.unprotected() {
					r.apply(ctx)
					taken = r.relay(ctx, path, x)
				}
			}
			conn.Close()
		}
		select {
		case <-ctx.Done():
		case <-time.After(3 * time.Second):
		}
	}
}

// callWait is how long an edge listens for a call before it calls again itself.
const callWait = 10 * time.Second

func (x *Membership) connect(ctx context.Context, path *relay.Relay, calls <-chan net.Conn) (net.Conn, error) {
	wait := callWait
	if x.Waits {
		wait = time.Hour
	} else if conn, err := x.dialExit(ctx, path); err == nil {
		return conn, nil
	}
	select {
	case conn := <-calls:
		return conn, nil
	case <-time.After(wait):
		return nil, ErrNoReply
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// answer accepts calls from the exit. Strangers fail at the handshake.
func (x *Membership) answer(ctx context.Context, calls chan<- net.Conn) {
	pair, err := x.Identity.TLS()
	if err != nil {
		return
	}
	config := &tls.Config{
		Certificates: []tls.Certificate{pair}, ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: certs.Pool(x.Invitation.Certificate),
		MinVersion: tls.VersionTLS13, NextProtos: []string{"http/1.1"},
	}
	for ctx.Err() == nil {
		listener, err := net.Listen("tcp", ":"+strconv.Itoa(int(x.Listen)))
		if err != nil {
			time.Sleep(5 * time.Second)
			continue
		}
		stop := context.AfterFunc(ctx, func() { listener.Close() })
		x.accept(ctx, listener, config, calls)
		stop()
		listener.Close()
	}
}

// maxHandshakes bounds what strangers can occupy.
const maxHandshakes = 16

func (x *Membership) accept(ctx context.Context, listener net.Listener, config *tls.Config, calls chan<- net.Conn) {
	slots := make(chan struct{}, maxHandshakes)
	for {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		slots <- struct{}{}
		go func() {
			defer func() { <-slots }()
			secured, err := handshake(ctx, tls.Server(conn, config))
			if err != nil {
				return
			}
			select {
			case calls <- secured:
			case <-ctx.Done():
				secured.Close()
			case <-time.After(callWait):
				// The edge already talks to the exit.
				secured.Close()
			}
		}()
	}
}

// exchange reports to the exit and takes a new configuration when there is one.
func (r *Runner) exchange(ctx context.Context, client *http.Client, x *Membership, path *relay.Relay, taken []relay.Port) (bool, error) {
	updating := r.updating(ctx)
	r.mu.Lock()
	request := syncRequest{Revision: x.Revision, Received: x.received, Report: core.EdgeReport{
		Version: r.Version, Arch: runtime.GOARCH, Paths: path.Status(), Taken: taken, Problem: r.problem,
		Guards: true, Counts: true, Kinds: tunnel.Kinds, Update: updating, Test: x.test,
	}}
	r.mu.Unlock()
	var answer syncAnswer
	if err := call(ctx, client, pathSync, request, &answer); err != nil {
		return false, err
	}
	if answer.Order != nil && answer.Order.ID != x.received {
		x.received = answer.Order.ID
		r.obey(ctx, x, path, *answer.Order)
	}
	if answer.Config == nil {
		return false, nil
	}
	r.Memory.mu.Lock()
	defer r.Memory.mu.Unlock()
	x.mu.Lock()
	x.Revision, x.Config = answer.Revision, answer.Config
	x.mu.Unlock()
	return true, r.Memory.save()
}

// relay brings the public ports and paths up to date and returns the ports that are taken.
func (r *Runner) relay(ctx context.Context, path *relay.Relay, x *Membership) []relay.Port {
	if x.Config == nil {
		return nil
	}
	config := x.Config.Relay
	if r.unprotected() {
		hidden := x.hiddenPorts()
		config.Ports = slices.DeleteFunc(slices.Clone(config.Ports), func(p relay.Port) bool { return slices.Contains(hidden, p.Port) })
	}
	return takenPorts(path.Apply(ctx, config))
}

func takenPorts(err error) []relay.Port {
	var joined interface{ Unwrap() []error }
	if !errors.As(err, &joined) {
		return nil
	}
	var ports []relay.Port
	for _, e := range joined.Unwrap() {
		var busy relay.PortError
		if errors.As(e, &busy) {
			ports = append(ports, busy.Port)
		}
	}
	return ports
}

// abroad are well-connected hosts. A plain connection to them tells whether the
// international route is open at all.
var abroad = []string{"1.1.1.1:443", "8.8.8.8:443", "9.9.9.9:443"}

func (x *Membership) evidence(ctx context.Context) score.Evidence {
	var e score.Evidence
	try := func(address string) bool {
		conn, err := (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "tcp", address)
		if err != nil {
			return false
		}
		conn.Close()
		return true
	}
	if config := x.config(); config != nil {
		e.Connects = slices.ContainsFunc(config.Exits, try)
		for _, t := range config.Desired.Tunnels {
			e.HasUDP = e.HasUDP || t.Kind.UDP()
			e.HasDNS = e.HasDNS || t.Kind == tunnel.DNS
		}
	}
	e.OtherHosts = slices.ContainsFunc(abroad, try)
	return e
}

// DefaultMemory is where an edge keeps its memberships.
func DefaultMemory(dir string) string { return filepath.Join(dir, "edge.json") }
