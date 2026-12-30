package tunnel

import (
	"net"
	"strconv"

	"github.com/kazempour-dev/rozaneh/internal/driver"
	"github.com/kazempour-dev/rozaneh/internal/unit"
)

// The types below mirror the parts of GOST's configuration that Rozaneh uses.
// See https://gost.run/en/reference/configuration/file/.

type gostConfig struct {
	Services []gostService `json:"services"`
	Chains   []gostChain   `json:"chains,omitempty"`
	Log      gostLog       `json:"log"`
}

type gostLog struct {
	Level string `json:"level"`
}

type gostService struct {
	Name      string         `json:"name"`
	Addr      string         `json:"addr"`
	Handler   gostEndpoint   `json:"handler"`
	Listener  gostEndpoint   `json:"listener"`
	Forwarder *gostForwarder `json:"forwarder,omitempty"`
}

type gostEndpoint struct {
	Type     string         `json:"type"`
	Chain    string         `json:"chain,omitempty"`
	Auth     *gostAuth      `json:"auth,omitempty"`
	TLS      *gostTLS       `json:"tls,omitempty"`
	Metadata map[string]any `json:"metadata,omitempty"`
}

type gostAuth struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type gostTLS struct {
	CertFile   string `json:"certFile"`
	KeyFile    string `json:"keyFile"`
	CAFile     string `json:"caFile"`
	Secure     bool   `json:"secure,omitempty"`
	ServerName string `json:"serverName,omitempty"`
}

type gostForwarder struct {
	Nodes []gostTarget `json:"nodes"`
}

type gostTarget struct {
	Name string `json:"name"`
	Addr string `json:"addr"`
}

type gostChain struct {
	Name string    `json:"name"`
	Hops []gostHop `json:"hops"`
}

type gostHop struct {
	Name  string     `json:"name"`
	Nodes []gostNode `json:"nodes"`
}

type gostNode struct {
	Name      string       `json:"name"`
	Addr      string       `json:"addr"`
	Connector gostEndpoint `json:"connector"`
	Dialer    gostEndpoint `json:"dialer"`
}

// renderGOST covers four cases. Usually the edge dials: it listens on the entry
// and the exit's relay leads to the ingress, whatever the client asks for. In
// reverse, the exit dials and asks the edge's relay to open the entry.
func renderGOST(p Params) (driver.Plan, error) {
	transport := "mtls"
	metadata := map[string]any{}
	if p.Kind == GOSTWS {
		transport = "mwss"
		metadata["path"] = p.Path
	}
	auth := &gostAuth{Username: p.Edge, Password: p.Secret}
	tls := &gostTLS{CertFile: p.credential("self.pem"), KeyFile: p.credential("self.key"), CAFile: p.credential("peer.pem")}
	config := gostConfig{Log: gostLog{Level: "fatal"}}
	entry, ingress := p.EntryAddress().String(), driver.Local(p.Ingress).String()
	target := &gostForwarder{Nodes: []gostTarget{{Name: "ingress", Addr: ingress}}}

	if p.listens() {
		relay := gostService{
			Name: "relay", Addr: ":" + strconv.Itoa(int(p.Port)),
			// Without nodelay, the reply waits for data that the other end only sends after the reply.
			Handler:  gostEndpoint{Type: "relay", Auth: auth, Metadata: map[string]any{"nodelay": true}},
			Listener: gostEndpoint{Type: transport, TLS: tls, Metadata: metadata},
		}
		if p.OnEdge {
			relay.Handler.Metadata["bind"] = true
		} else {
			relay.Forwarder = target
		}
		config.Services = []gostService{relay}
	} else {
		tls.Secure = true
		tls.ServerName = p.ServerName
		config.Chains = []gostChain{{Name: "peer", Hops: []gostHop{{Name: "peer", Nodes: []gostNode{{
			Name: "peer", Addr: net.JoinHostPort(p.Remote, strconv.Itoa(int(p.Port))),
			Connector: gostEndpoint{Type: "relay", Auth: auth},
			Dialer:    gostEndpoint{Type: transport, TLS: tls, Metadata: metadata},
		}}}}}}
		service := gostService{Name: "entry", Addr: entry}
		if p.OnEdge {
			service.Handler = gostEndpoint{Type: "tcp", Chain: "peer"}
			service.Listener = gostEndpoint{Type: "tcp"}
		} else {
			service.Handler = gostEndpoint{Type: "rtcp"}
			service.Listener = gostEndpoint{Type: "rtcp", Chain: "peer"}
			service.Forwarder = target
		}
		config.Services = []gostService{service}
	}
	file, err := driver.JSON("gost.json", false, config)
	if err != nil {
		return driver.Plan{}, err
	}
	return driver.Plan{
		Unit:  unit.Unit{Exec: core("gost", unit.Text("-C"), unit.Credential(file.Name)), Netlink: true},
		Files: append(p.certificates(), file),
	}, nil
}
