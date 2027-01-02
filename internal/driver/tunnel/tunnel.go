// Package tunnel holds the drivers that join an edge and an exit. Each driver
// offers a local TCP entry on the edge which ends at the ingress of the exit.
package tunnel

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"

	"github.com/kazempour-dev/rozaneh/internal/driver"
	"github.com/kazempour-dev/rozaneh/internal/score"
	"github.com/kazempour-dev/rozaneh/internal/unit"
)

// Kind names a tunnel driver.
type Kind string

// The tunnel drivers of this release.
const (
	Rathole   Kind = "rathole"
	GOST      Kind = "gost"
	GOSTWS    Kind = "gost-ws"
	Hysteria2 Kind = "hysteria2"
	BackPack  Kind = "backpack"
	DNS       Kind = "dns"
)

// Carrier is what a BackPack tunnel looks like from outside.
type Carrier string

// The carriers. An empty one is Stealth.
const (
	// Stealth looks like noise without a pattern.
	Stealth Carrier = "stealth"
	// Upload looks like a long upload over HTTP, and answers strangers like a web server.
	Upload Carrier = "http"
	// Socket is a WebSocket inside TLS.
	Socket Carrier = "websocket"
)

// Carriers lists them in the order in which the panel shows them.
var Carriers = []Carrier{Stealth, Upload, Socket}

// BackPackUser runs BackPack. The firewall knows it by this name and lets it reach nothing but its tunnels.
const BackPackUser = "rozaneh-bp"

// Kinds lists all drivers in the order in which the panel shows them.
var Kinds = []Kind{GOST, GOSTWS, Rathole, BackPack, Hysteria2, DNS}

// UDP reports whether the tunnel runs over UDP.
func (k Kind) UDP() bool { return k == Hysteria2 }

// Reversible reports whether the exit can open the tunnel towards the edge.
func (k Kind) Reversible() bool { return k == Rathole || k == GOST || k == GOSTWS }

// ByExit reports whether only the exit can open the tunnel.
func (k Kind) ByExit() bool { return k == Rathole || k == BackPack }

// Host applies and removes plans. The agent implements it.
type Host interface {
	Apply(ctx context.Context, plan driver.Plan) error
	Remove(ctx context.Context, unitName string) error
}

// Prober moves real data through the entry of a tunnel.
type Prober func(ctx context.Context, entry netip.AddrPort) (score.Sample, error)

// Driver is one end of one tunnel.
type Driver interface {
	Validate() error
	Render() (driver.Plan, error)
	Apply(ctx context.Context, host Host) error
	Probe(ctx context.Context, probe Prober) (score.Sample, error)
	Remove(ctx context.Context, host Host) error
}

// Identity is the key pair of one end, with a self-signed certificate.
type Identity struct {
	Certificate string `json:"certificate"`
	Key         string `json:"key"`
}

// Params describe one end of a tunnel. They are the typed form that the exit
// sends to its own agent and to the edge.
type Params struct {
	Kind Kind `json:"kind"`
	// Edge is the random alias of the edge.
	Edge string `json:"edge"`
	// OnEdge is true for the end that runs on the edge.
	OnEdge bool `json:"onEdge"`
	// Reverse is true when the exit opens the connection.
	Reverse bool `json:"reverse"`
	// Remote is the address of the listening end, for the end that dials.
	Remote string `json:"remote"`
	// Port is where the listening end accepts connections.
	Port uint16 `json:"port"`
	// Entry is the local port on the edge.
	Entry uint16 `json:"entry"`
	// Ingress is the local port on the exit.
	Ingress uint16 `json:"ingress"`

	Self Identity `json:"self"`
	// Peer is the pinned certificate of the other end, and ServerName the name inside the certificate of the listening end.
	Peer       string `json:"peer"`
	ServerName string `json:"serverName"`
	// Secret is shared by both ends of this tunnel only.
	Secret string `json:"secret"`
	// Path hides the WebSocket.
	Path string `json:"path,omitempty"`
	// NoiseKey is the private key of the listening end and the public key for the dialling end.
	NoiseKey string `json:"noiseKey,omitempty"`

	Carrier Carrier `json:"carrier,omitempty"`

	Domain    string   `json:"domain,omitempty"`
	Resolvers []string `json:"resolvers,omitempty"`
}

// UnitPrefix begins the names of all units that run tunnels.
const UnitPrefix = "rozaneh-tunnel-"

// UnitName is the systemd service of this end.
func (p Params) UnitName() string { return UnitPrefix + string(p.Kind) + "-" + p.Edge }

// EntryAddress is where the relay on the edge enters the tunnel.
func (p Params) EntryAddress() netip.AddrPort { return driver.Local(p.Entry) }

// listens reports whether this end accepts the connection between the servers.
func (p Params) listens() bool { return p.OnEdge == p.dialledByExit() }

func (p Params) dialledByExit() bool { return p.Kind.ByExit() || p.Reverse }

// New returns the driver for the parameters.
func New(p Params) (Driver, error) {
	switch p.Kind {
	case Rathole:
		return base{p, renderRathole}, nil
	case BackPack:
		return base{p, renderBackPack}, nil
	case GOST, GOSTWS:
		return base{p, renderGOST}, nil
	case Hysteria2:
		return base{p, renderHysteria}, nil
	case DNS:
		return base{p, renderDNS}, nil
	}
	return nil, fmt.Errorf("unknown tunnel %q", p.Kind)
}

// base gives every driver the same life cycle around its own configuration.
type base struct {
	Params
	render func(Params) (driver.Plan, error)
}

func (d base) Validate() error {
	p := d.Params
	errs := []error{driver.CheckAlias(p.Edge), driver.CheckSecret(p.Secret)}
	if p.Reverse && !p.Kind.Reversible() {
		errs = append(errs, fmt.Errorf("%s cannot be opened by the exit", p.Kind))
	}
	if p.OnEdge {
		errs = append(errs, driver.CheckPort(p.Entry))
	} else {
		errs = append(errs, driver.CheckPort(p.Ingress))
	}
	if p.Kind == DNS {
		errs = append(errs, driver.CheckDomain(p.Domain))
		for _, r := range p.Resolvers {
			if _, err := netip.ParseAddrPort(r); err != nil {
				errs = append(errs, errors.New("invalid resolver"))
			}
		}
		return errors.Join(errs...)
	}
	errs = append(errs, driver.CheckPort(p.Port), driver.CheckDomain(p.ServerName))
	if !p.listens() && net.ParseIP(p.Remote) == nil {
		errs = append(errs, driver.CheckDomain(p.Remote))
	}
	if p.Path != "" {
		errs = append(errs, driver.CheckPath(p.Path))
	}
	if p.Carrier != "" && (p.Kind != BackPack || !slices.Contains(Carriers, p.Carrier)) {
		errs = append(errs, errors.New("unknown carrier"))
	}
	// The firewall lets BackPack reach one address, so it needs to know it.
	if p.Kind == BackPack && !p.OnEdge && net.ParseIP(p.Remote) == nil {
		errs = append(errs, errors.New("BackPack needs the address of the edge"))
	}
	if !p.Kind.ByExit() && (!isPEM(p.Self.Certificate) || !isPEM(p.Self.Key) || !isPEM(p.Peer)) {
		errs = append(errs, errors.New("tunnel certificates missing"))
	}
	return errors.Join(errs...)
}

func isPEM(s string) bool { return strings.HasPrefix(s, "-----BEGIN ") }

func (d base) Render() (driver.Plan, error) {
	plan, err := d.render(d.Params)
	if err != nil {
		return driver.Plan{}, err
	}
	plan.Unit.Name = d.UnitName()
	plan.Unit.Description = "Tunnel " + string(d.Kind)
	if d.listens() && d.Port < 1024 {
		plan.Unit.Capabilities = []string{"CAP_NET_BIND_SERVICE"}
	}
	for _, f := range plan.Files {
		plan.Unit.Credentials = append(plan.Unit.Credentials, f.Name)
	}
	return plan, nil
}

func (d base) Apply(ctx context.Context, host Host) error {
	if err := d.Validate(); err != nil {
		return err
	}
	plan, err := d.Render()
	if err != nil {
		return err
	}
	return host.Apply(ctx, plan)
}

func (d base) Probe(ctx context.Context, probe Prober) (score.Sample, error) {
	if !d.OnEdge {
		return score.Sample{}, errors.New("tunnels are probed from the edge")
	}
	return probe(ctx, d.EntryAddress())
}

func (d base) Remove(ctx context.Context, host Host) error { return host.Remove(ctx, d.UnitName()) }

func (p Params) credential(name string) string {
	return "/run/credentials/" + p.UnitName() + ".service/" + name
}

func (p Params) certificates() []driver.File {
	return []driver.File{
		{Name: "self.pem", Data: []byte(p.Self.Certificate)},
		{Name: "self.key", Data: []byte(p.Self.Key)},
		{Name: "peer.pem", Data: []byte(p.Peer)},
	}
}

func core(name string, args ...unit.Arg) []unit.Arg {
	return append([]unit.Arg{unit.Text(driver.Bin + "cores/" + name)}, args...)
}
