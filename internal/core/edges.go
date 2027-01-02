package core

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/agent"
	"github.com/kazempour-dev/rozaneh/internal/certs"
	"github.com/kazempour-dev/rozaneh/internal/driver"
	"github.com/kazempour-dev/rozaneh/internal/driver/tunnel"
	"github.com/kazempour-dev/rozaneh/internal/relay"
	"github.com/kazempour-dev/rozaneh/internal/release"
	"github.com/kazempour-dev/rozaneh/internal/secret"
	"github.com/kazempour-dev/rozaneh/internal/store"
)

// EdgeSecrets are the sealed part of an edge.
type EdgeSecrets struct {
	Address netip.Addr
	// Key is the Ed25519 public key that identifies the edge.
	Key [32]byte
	// Control is the port on which an offline edge waits for the exit.
	Control uint16
	Token   relay.Token
	// Reverse is true when the exit opens the tunnels towards the edge.
	Reverse bool
	Tunnels map[tunnel.Kind]TunnelSecrets
	// Manual is the order and the settings that the owner has chosen. Without it, Rozaneh runs every tunnel and takes the best.
	Manual []TunnelChoice
	// Moved lists public ports that are taken on the edge, with their replacements.
	Moved map[uint16]uint16
	// Hidden is the edge's own domain behind a CDN. The edge never learns its token or its key.
	Hidden *Hidden
	// HiddenOnly closes every way that shows the address of the edge.
	HiddenOnly bool
}

// TunnelSecrets belong to one tunnel of one edge.
type TunnelSecrets struct {
	Port, Entry   uint16
	Secret, Path  string
	Exit, Edge    certs.Pair
	ExitName      string
	EdgeName      string
	NoisePrivate  string
	NoisePublic   string
	DomainOrdinal int
}

// Edge is a server in Iran with its secrets.
type Edge struct {
	store.Edge
	EdgeSecrets
}

// EdgeConfig is what an edge has to do. It holds no user names.
type EdgeConfig struct {
	Desired agent.Desired `json:"desired"`
	Relay   relay.Config  `json:"relay"`
	// Exits are the addresses under which the exit can be reached directly.
	Exits []string `json:"exits"`
}

// EdgeReport is what an edge says about itself. It holds no address of any user.
type EdgeReport struct {
	Version string         `json:"version"`
	Paths   []relay.Status `json:"paths"`
	// Taken lists public ports that another program uses.
	Taken   []relay.Port `json:"taken"`
	Problem string       `json:"problem"`
	// Guards is true when the edge can limit ports to the addresses of a CDN.
	Guards bool `json:"guards"`
	// Counts is true when the edge tells the devices of its clients apart.
	Counts bool `json:"counts"`
	// Kinds are the tunnels that the edge knows. Versions before the manual mode do not say it.
	Kinds []tunnel.Kind `json:"kinds,omitempty"`
	// Arch is the processor of an edge that takes orders. Versions before 0.3.0 do not say it.
	Arch   string        `json:"arch,omitempty"`
	Update *UpdateReport `json:"update,omitempty"`
	Test   *TestReport   `json:"test,omitempty"`
}

// UpdateReport tells how the update of an edge goes.
type UpdateReport struct {
	release.Status
	// Percent is how much of the new version has arrived.
	Percent int `json:"percent"`
}

// TestReport is a measurement of all tunnels that the owner has asked for.
type TestReport struct {
	At      time.Time      `json:"at"`
	Running bool           `json:"running"`
	Results []relay.Result `json:"results,omitempty"`
}

// Busy reports whether something goes on that the panel shows live.
func (r EdgeReport) Busy() bool {
	return (r.Test != nil && r.Test.Running) || (r.Update != nil && (r.Update.State == release.Downloading || r.Update.State == release.Switching))
}

// Edges returns all edges with their secrets.
func (c *Core) Edges(ctx context.Context) ([]Edge, error) {
	list, err := c.Store.Edges(ctx)
	if err != nil {
		return nil, err
	}
	edges := make([]Edge, len(list))
	for i, e := range list {
		edges[i].Edge = e
		if err := json.Unmarshal(e.Secrets, &edges[i].EdgeSecrets); err != nil {
			return nil, err
		}
	}
	return edges, nil
}

// Edge returns one edge.
func (c *Core) Edge(ctx context.Context, id string) (Edge, error) {
	edges, err := c.Edges(ctx)
	if err != nil {
		return Edge{}, err
	}
	i := slices.IndexFunc(edges, func(e Edge) bool { return e.ID == id })
	if i < 0 {
		return Edge{}, store.ErrNotFound
	}
	return edges[i], nil
}

// AddEdge stores a server that has proved its pairing code.
func (c *Core) AddEdge(ctx context.Context, name string, s EdgeSecrets) (Edge, error) {
	s.Token, s.Moved = relay.NewToken(), map[uint16]uint16{}
	s.Tunnels = map[tunnel.Kind]TunnelSecrets{}
	state := c.State()
	if err := s.addTunnels(state.Settings); err != nil {
		return Edge{}, err
	}
	e := Edge{EdgeSecrets: s, Edge: store.Edge{ID: secret.Word(12), Name: name, Alias: secret.Word(10), CreatedAt: c.now(), LastSeen: c.now(), Report: json.RawMessage("{}")}}
	if err := c.saveEdge(ctx, e); err != nil {
		return Edge{}, err
	}
	return e, nil
}

// addTunnels makes the secrets of every tunnel that has none yet.
func (s *EdgeSecrets) addTunnels(settings Settings) error {
	used := map[uint16]bool{}
	for _, p := range settings.Ports {
		used[p] = true
	}
	for _, o := range settings.Own {
		used[o.Port] = true
	}
	for _, t := range s.Tunnels {
		used[t.Port], used[t.Entry] = true, true
	}
	for _, kind := range tunnel.Kinds {
		if _, ok := s.Tunnels[kind]; ok {
			continue
		}
		t, err := newTunnel(used)
		if err != nil {
			return err
		}
		s.Tunnels[kind] = t
	}
	return nil
}

func newTunnel(used map[uint16]bool) (TunnelSecrets, error) {
	port := func() uint16 {
		for {
			if p := uint16(10000 + random(22000)); !used[p] {
				used[p] = true
				return p
			}
		}
	}
	t := TunnelSecrets{
		Port: port(), Entry: port(), Secret: secret.Token(24), Path: "/" + secret.Word(10),
		ExitName: secret.Word(7) + ".net", EdgeName: secret.Word(7) + ".net", DomainOrdinal: random(1000),
	}
	noise, err := newX25519()
	if err != nil {
		return t, err
	}
	t.NoisePrivate, t.NoisePublic = base64Key(noise.Private), base64Key(noise.Public)
	if t.Exit, err = certs.SelfSigned(t.ExitName); err != nil {
		return t, err
	}
	t.Edge, err = certs.SelfSigned(t.EdgeName)
	return t, err
}

func (c *Core) saveEdge(ctx context.Context, e Edge) error {
	e.Secrets = encode(e.EdgeSecrets)
	return c.Store.SaveEdge(ctx, e.Edge)
}

// ChangeEdge edits an edge and brings both servers to the new state.
func (c *Core) ChangeEdge(ctx context.Context, id string, edit func(*Edge) error) error {
	c.syncing.Lock()
	e, err := c.Edge(ctx, id)
	if err == nil {
		err = edit(&e)
	}
	if err == nil {
		err = c.saveEdge(ctx, e)
	}
	c.syncing.Unlock()
	c.SyncSoon()
	return err
}

// RemoveEdge forgets an edge. Its keys are worthless from then on.
func (c *Core) RemoveEdge(ctx context.Context, id string) error {
	if err := c.Store.DeleteEdge(ctx, id); err != nil {
		return err
	}
	return c.Sync(ctx)
}

// tunnels returns the parameters of all tunnels for one end.
func (e Edge) tunnels(s State, onEdge bool) []tunnel.Params {
	var list []tunnel.Params
	for _, choice := range e.Choices() {
		kind := choice.Kind
		secrets, ok := e.Tunnels[kind]
		if !ok || !choice.On {
			continue
		}
		p := tunnel.Params{
			Kind: kind, Edge: e.Alias, OnEdge: onEdge, Reverse: choice.Reverse && kind.Reversible(), Carrier: choice.Carrier,
			Port: choice.Port, Entry: secrets.Entry, Ingress: s.Local.Ingress, Secret: secrets.Secret,
		}
		dialledByExit := p.Reverse || kind.ByExit()
		if dialledByExit {
			p.Remote, p.ServerName = e.Address.String(), secrets.EdgeName
		} else {
			p.Remote, p.ServerName = s.Address.String(), secrets.ExitName
		}
		if onEdge {
			p.Self, p.Peer = identityFor(secrets.Edge), secrets.Exit.Chain
		} else {
			p.Self, p.Peer = identityFor(secrets.Exit), secrets.Edge.Chain
		}
		switch kind {
		case tunnel.GOSTWS:
			p.Path = secrets.Path
		case tunnel.Rathole:
			p.NoiseKey = secrets.NoisePublic
			if onEdge {
				p.NoiseKey = secrets.NoisePrivate
			}
		case tunnel.DNS:
			if !onEdge || !s.dnsOn() {
				continue
			}
			p.NoiseKey = s.VayDNS.Public
			p.Domain = s.DNSDomains[secrets.DomainOrdinal%len(s.DNSDomains)].VayDNS
			p.Resolvers = s.resolvers
		}
		list = append(list, p)
	}
	return list
}

// port returns the public port of a service on the edge.
func (e Edge) port(s *State, name PortName) uint16 {
	if moved, ok := e.Moved[s.port(name)]; ok {
		return moved
	}
	return s.port(name)
}

// relays reports whether the edge offers a service of this server.
func (e Edge) relays(s *State, r relayed) bool {
	if r.hidden {
		return e.behindCDN() && s.behind(r)
	}
	return !e.HiddenOnly && s.opens(r)
}

// Worked reports whether the edge has ever answered.
func (e Edge) Worked() bool { return e.ParseReport().Version != "" }

// Carries reports whether a tunnel of the edge, other than the slow DNS path, moves data now.
func (e Edge) Carries(now time.Time) bool {
	return e.Online(now) && slices.ContainsFunc(e.ParseReport().Paths, func(p relay.Status) bool {
		return p.Quality.Alive && tunnel.Kind(p.Name) != tunnel.DNS
	})
}

// behindCDN reports whether the edge has a domain and can protect the ports behind it.
func (e Edge) behindCDN() bool { return e.Hidden != nil && e.ParseReport().Guards }

// EdgeConfig computes what an edge has to do.
func (c *Core) EdgeConfig(ctx context.Context, id string) (EdgeConfig, error) {
	e, err := c.Edge(ctx, id)
	if err != nil {
		return EdgeConfig{}, err
	}
	s := c.State()
	s.resolvers = c.resolvers()
	config := EdgeConfig{
		Desired: agent.Desired{Tunnels: e.tunnels(s, true)},
		Relay:   relay.Config{Token: e.Token, Weights: s.Settings.Weights, Shutdown: s.Shutdown, BytesPerSecond: s.Settings.ShutdownRate, Devices: true},
		Exits:   []string{net.JoinHostPort(s.Address.String(), strconv.Itoa(int(s.port(PortControl))))},
	}
	for i, t := range config.Desired.Tunnels {
		path := relay.Path{Name: string(t.Kind), Entry: t.EntryAddress(), LastResort: t.Kind == tunnel.DNS, UDP: t.Kind.UDP()}
		if len(e.Manual) > 0 {
			path.Rank = i
		}
		config.Relay.Paths = append(config.Relay.Paths, path)
	}
	for _, r := range s.relayed() {
		if !e.relays(&s, r) {
			continue
		}
		port := e.port(&s, r.port)
		config.Relay.Ports = append(config.Relay.Ports, relay.Port{Service: r.number, Network: r.network, Port: port})
		config.Desired.OpenPorts = append(config.Desired.OpenPorts, endpoint(r.network, port))
		if r.hidden {
			config.Desired.CDNPorts = append(config.Desired.CDNPorts, port)
			config.Desired.CDNRanges = e.Hidden.Ranges
		}
	}
	if e.Control != 0 {
		config.Desired.OpenPorts = append(config.Desired.OpenPorts, endpoint("tcp", e.Control))
	}
	return config, nil
}

// publicResolvers answer in most networks. An edge also asks the resolvers of its own network.
var publicResolvers = []string{"1.1.1.1:53", "8.8.8.8:53", "9.9.9.9:53"}

func (c *Core) resolvers() []string {
	if len(c.Config.Resolvers) > 0 {
		return c.Config.Resolvers
	}
	return publicResolvers
}

// SaveEdgeReport stores what an edge has measured, and moves ports that are taken there.
func (c *Core) SaveEdgeReport(ctx context.Context, id string, report EdgeReport) error {
	now := c.now()
	report = report.limited()
	before, err := c.Edge(ctx, id)
	if err != nil {
		return err
	}
	if err := c.Store.SaveReport(ctx, id, now, encode(report)); err != nil {
		return err
	}
	if !slices.Equal(before.ParseReport().Kinds, report.Kinds) {
		// This server must open its end of the tunnels that the edge knows now.
		c.SyncSoon()
	}
	for _, p := range report.Paths {
		if !p.Quality.Known {
			continue
		}
		sample := store.Sample{
			EdgeID: id, Path: p.Name, At: now, Alive: p.Quality.Alive, Active: p.Active,
			RTT: p.Quality.RTT.Milliseconds(), Loss: int64(p.Quality.Loss + 0.5), Cause: string(p.Cause),
		}
		if err := c.Store.AddSample(ctx, sample); err != nil {
			return err
		}
	}
	if err := c.completeTunnels(ctx, id, report.Kinds); err != nil || len(report.Taken) == 0 {
		return err
	}
	return c.ChangeEdge(ctx, id, func(e *Edge) error {
		state := c.State()
		if e.Moved == nil {
			e.Moved = map[uint16]uint16{}
		}
		for _, taken := range report.Taken {
			for _, r := range state.relayed() {
				usual := state.port(r.port)
				if r.number == taken.Service && e.port(&state, r.port) == taken.Port {
					e.Moved[usual] = e.otherPort(&state, r)
				}
			}
		}
		return nil
	})
}

// completeTunnels gives an edge the secrets of tunnels that came with an update. The
// edge learns about a new tunnel only after it has said that it knows the kind.
func (c *Core) completeTunnels(ctx context.Context, id string, kinds []tunnel.Kind) error {
	e, err := c.Edge(ctx, id)
	if err != nil || !slices.ContainsFunc(kinds, func(k tunnel.Kind) bool { _, ok := e.Tunnels[k]; return !ok }) {
		return err
	}
	return c.ChangeEdge(ctx, id, func(e *Edge) error { return e.addTunnels(c.State().Settings) })
}

// otherPort picks a new public port for a service whose port is taken on the edge.
func (e Edge) otherPort(s *State, r relayed) uint16 {
	if !r.hidden {
		return uint16(10000 + random(22000))
	}
	free := slices.DeleteFunc(slices.Clone(CDNPorts), func(p uint16) bool {
		return slices.ContainsFunc(relayedServices, func(x relayed) bool { return x.hidden && e.port(s, x.port) == p })
	})
	return free[random(len(free))]
}

const (
	maxProblem = 1000
	maxVersion = 40
)

// limited keeps what an edge can truly say. An edge that somebody has taken over cannot fill the database.
func (r EdgeReport) limited() EdgeReport {
	known := func(name string) bool { return slices.Contains(tunnel.Kinds, tunnel.Kind(name)) }
	r.Paths = slices.DeleteFunc(slices.Clone(r.Paths), func(p relay.Status) bool { return !known(p.Name) })
	r.Paths = r.Paths[:min(len(r.Paths), len(tunnel.Kinds))]
	r.Taken = r.Taken[:min(len(r.Taken), len(relayedServices)+2*maxOwn)]
	r.Kinds = slices.DeleteFunc(slices.Clone(r.Kinds), func(k tunnel.Kind) bool { return !known(string(k)) })
	r.Kinds = r.Kinds[:min(len(r.Kinds), len(tunnel.Kinds))]
	r.Problem = strings.ToValidUTF8(r.Problem[:min(len(r.Problem), maxProblem)], "")
	r.Version = strings.ToValidUTF8(r.Version[:min(len(r.Version), maxVersion)], "")
	if r.Arch != "amd64" && r.Arch != "arm64" {
		r.Arch = ""
	}
	if r.Update != nil {
		u := *r.Update
		u.Version = strings.ToValidUTF8(u.Version[:min(len(u.Version), maxVersion)], "")
		u.Error = strings.ToValidUTF8(u.Error[:min(len(u.Error), maxProblem)], "")
		if !slices.Contains(release.States, u.State) {
			u.State = release.Failed
		}
		r.Update = &u
	}
	if r.Test != nil {
		t := *r.Test
		t.Results = slices.DeleteFunc(slices.Clone(t.Results), func(x relay.Result) bool { return !known(x.Name) })
		t.Results = t.Results[:min(len(t.Results), len(tunnel.Kinds))]
		r.Test = &t
	}
	return r
}

// ParseReport reads the last report of an edge.
func (e Edge) ParseReport() EdgeReport {
	var r EdgeReport
	_ = json.Unmarshal(e.Report, &r)
	return r
}

// Online reports whether the edge has spoken lately.
func (e Edge) Online(now time.Time) bool { return now.Sub(e.LastSeen) < 90*time.Second }

// ErrEdgeName is returned for an empty or too long name.
var ErrEdgeName = errors.New("a server name must have 1 to 40 characters")

// OpenPort is the endpoint of the control server.
func (c *Core) OpenPort() driver.Endpoint {
	s := c.State()
	return endpoint("tcp", s.port(PortControl))
}
