package tunnel

import (
	"fmt"
	"net"
	"strconv"
	"strings"

	"github.com/kazempour-dev/rozaneh/internal/dnspath"
	"github.com/kazempour-dev/rozaneh/internal/driver"
	"github.com/kazempour-dev/rozaneh/internal/unit"
)

// renderRathole writes rathole's TOML. All values were validated: they contain
// no quotes or line breaks.
func renderRathole(p Params) (driver.Plan, error) {
	var b strings.Builder
	side, keyName := "server", "local_private_key"
	if p.OnEdge {
		fmt.Fprintf(&b, "[server]\nbind_addr = %q\nheartbeat_interval = 10\n", "[::]:"+strconv.Itoa(int(p.Port)))
	} else {
		side, keyName = "client", "remote_public_key"
		fmt.Fprintf(&b, "[client]\nremote_addr = %q\nheartbeat_timeout = 25\nretry_interval = 2\n",
			net.JoinHostPort(p.Remote, strconv.Itoa(int(p.Port))))
	}
	fmt.Fprintf(&b, "\n[%s.transport]\ntype = \"noise\"\n\n[%s.transport.noise]\npattern = \"Noise_NK_25519_ChaChaPoly_BLAKE2s\"\n%s = %q\n",
		side, side, keyName, p.NoiseKey)
	fmt.Fprintf(&b, "\n[%s.services.path]\ntoken = %q\n", side, p.Secret)
	if p.OnEdge {
		fmt.Fprintf(&b, "bind_addr = %q\n", p.EntryAddress())
	} else {
		fmt.Fprintf(&b, "local_addr = %q\n", driver.Local(p.Ingress))
	}
	return driver.Plan{
		Unit: unit.Unit{
			Exec:        core("rathole", unit.Text("--"+side), unit.Credential("rathole.toml")),
			JIT:         true,
			Environment: map[string]string{"RUST_LOG": "off"},
		},
		Files: []driver.File{{Name: "rathole.toml", Data: []byte(b.String())}},
	}, nil
}

// The types below mirror Hysteria's configuration, https://v2.hysteria.network/docs/.

type hysteriaServer struct {
	Listen string       `json:"listen"`
	TLS    hysteriaCert `json:"tls"`
	Obfs   hysteriaObfs `json:"obfs"`
	Auth   hysteriaAuth `json:"auth"`
	ACL    hysteriaACL  `json:"acl"`
}

type hysteriaCert struct {
	Cert     string `json:"cert"`
	Key      string `json:"key"`
	SNIGuard string `json:"sniGuard"`
}

type hysteriaObfs struct {
	Type       string             `json:"type"`
	Salamander hysteriaSalamander `json:"salamander"`
}

type hysteriaSalamander struct {
	Password string `json:"password"`
}

type hysteriaAuth struct {
	Type     string `json:"type"`
	Password string `json:"password"`
}

type hysteriaACL struct {
	Inline []string `json:"inline"`
}

type hysteriaClient struct {
	Server        string            `json:"server"`
	Auth          string            `json:"auth"`
	TLS           hysteriaVerify    `json:"tls"`
	Obfs          hysteriaObfs      `json:"obfs"`
	QUIC          hysteriaQUIC      `json:"quic"`
	TCPForwarding []hysteriaForward `json:"tcpForwarding"`
}

type hysteriaVerify struct {
	SNI string `json:"sni"`
	CA  string `json:"ca"`
}

type hysteriaQUIC struct {
	MaxIdleTimeout  string `json:"maxIdleTimeout"`
	KeepAlivePeriod string `json:"keepAlivePeriod"`
}

type hysteriaForward struct {
	Listen string `json:"listen"`
	Remote string `json:"remote"`
}

func renderHysteria(p Params) (driver.Plan, error) {
	obfs := hysteriaObfs{Type: "salamander", Salamander: hysteriaSalamander{Password: p.Secret}}
	ingress := driver.Local(p.Ingress)
	var config any
	side := "server"
	if p.OnEdge {
		side = "client"
		config = hysteriaClient{
			Server: net.JoinHostPort(p.Remote, strconv.Itoa(int(p.Port))), Auth: p.Secret, Obfs: obfs,
			TLS:           hysteriaVerify{SNI: p.ServerName, CA: p.credential("peer.pem")},
			QUIC:          hysteriaQUIC{MaxIdleTimeout: "10s", KeepAlivePeriod: "4s"},
			TCPForwarding: []hysteriaForward{{Listen: p.EntryAddress().String(), Remote: ingress.String()}},
		}
	} else {
		config = hysteriaServer{
			Listen: ":" + strconv.Itoa(int(p.Port)), Obfs: obfs,
			TLS:  hysteriaCert{Cert: p.credential("self.pem"), Key: p.credential("self.key"), SNIGuard: "disable"},
			Auth: hysteriaAuth{Type: "password", Password: p.Secret},
			ACL: hysteriaACL{Inline: []string{
				fmt.Sprintf("direct(%s, tcp/%d)", ingress.Addr(), ingress.Port()),
				"reject(all)",
			}},
		}
	}
	file, err := driver.JSON("hysteria.json", false, config)
	if err != nil {
		return driver.Plan{}, err
	}
	return driver.Plan{
		Unit: unit.Unit{
			Exec:        core("hysteria", unit.Text(side), unit.Text("--disable-update-check"), unit.Text("-c"), unit.Credential(file.Name)),
			Environment: map[string]string{"HYSTERIA_LOG_LEVEL": "error"},
			Netlink:     true,
		},
		Files: append(p.certificates(), file),
	}, nil
}

// renderDNS runs only on the edge: the exit's DNS path already serves it.
func renderDNS(p Params) (driver.Plan, error) {
	if !p.OnEdge {
		return driver.Plan{}, fmt.Errorf("the DNS path of the exit is not a tunnel unit")
	}
	config := dnspath.EntryConfig{
		Listen: p.EntryAddress(), Domain: p.Domain, Resolvers: p.Resolvers,
		User: p.Edge, Password: p.Secret, PublicKeyFile: p.credential("server.pub"),
		Client: driver.Bin + "cores/vaydns-client",
	}
	file, err := driver.JSON("entry.json", false, config)
	if err != nil {
		return driver.Plan{}, err
	}
	return driver.Plan{
		Unit: unit.Unit{Exec: []unit.Arg{unit.Text(driver.Bin + "rozaneh"), unit.Text("dns-entry"), unit.Credential(file.Name)}},
		Files: []driver.File{
			file,
			{Name: "server.pub", Data: []byte(p.NoiseKey + "\n")},
		},
	}, nil
}
