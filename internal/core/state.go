// Package core keeps the wanted state of the server. It turns settings, users
// and edges into one description for the agent, and into links for people.
package core

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"math/big"
	"net/netip"
	"slices"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/certs"
	"github.com/kazempour-dev/rozaneh/internal/driver"
	"github.com/kazempour-dev/rozaneh/internal/driver/awg"
	"github.com/kazempour-dev/rozaneh/internal/driver/xray"
	"github.com/kazempour-dev/rozaneh/internal/model"
	"github.com/kazempour-dev/rozaneh/internal/netrule"
	"github.com/kazempour-dev/rozaneh/internal/score"
	"github.com/kazempour-dev/rozaneh/internal/secret"
)

// Audience tells for whom the server is. It changes only the first suggestions.
type Audience string

// The audiences of the first run.
const (
	Family Audience = "family"
	Group  Audience = "group"
)

// Settings are what the administrator can change, preview and undo.
type Settings struct {
	Services map[model.ServiceID]bool `json:"services"`
	Ports    map[PortName]uint16      `json:"ports"`
	// RealityTarget is the site whose look REALITY borrows, as host:port.
	RealityTarget string        `json:"realityTarget"`
	Weights       score.Weights `json:"weights"`
	// ShutdownRate limits each heavy connection in shutdown mode, in bytes per second.
	ShutdownRate int  `json:"shutdownRate"`
	HiddenOnly   bool `json:"hiddenOnly"`
	// DirectLinks gives everybody links straight to this server, although a
	// server in Iran works. Without it, only chosen users get them.
	DirectLinks bool `json:"directLinks,omitempty"`
	// Brand stands in front of the name of every link, and Website is where people find its owner.
	Brand   string `json:"brand,omitempty"`
	Website string `json:"website,omitempty"`
	// Names replace the usual names of services in links.
	Names map[model.ServiceID]string `json:"names,omitempty"`
	// Configs tells whether users get the ready-made configurations, the owner's, or both.
	Configs ConfigMode  `json:"configs,omitempty" enum:"automatic,both,manual"`
	Own     []OwnConfig `json:"own,omitempty" maxItems:"20"`
	// IranByVPN sends Iranian sites through the VPN too. Without it, apps that get a whole configuration open them directly.
	IranByVPN bool `json:"iranByVPN,omitempty"`
	// Torrents allows BitTorrent, which brings complaints and can cost the server.
	Torrents bool `json:"torrents,omitempty"`
	// Filter refuses the names of harmful sites, or of advertisements as well.
	Filter netrule.Filter `json:"filter,omitempty" enum:"malware,ads"`
}

// PortName names a public port that can be changed.
type PortName string

// The public ports of the services.
const (
	PortReality      PortName = "reality"
	PortXHTTP        PortName = "xhttp"
	PortTrojan       PortName = "trojan"
	PortHysteria2    PortName = "hysteria2"
	PortAmneziaWG    PortName = "amneziawg"
	PortOpenConnect  PortName = "openconnect"
	PortShadowsocks  PortName = "shadowsocks"
	PortOpenVPNUDP   PortName = "openvpn-udp"
	PortOpenVPNTCP   PortName = "openvpn-tcp"
	PortTelegram     PortName = "telegram"
	PortXHTTPHidden  PortName = "xhttp-hidden"
	PortTrojanHidden PortName = "trojan-hidden"
	PortPageHidden   PortName = "page-hidden"
	PortControl      PortName = "control"
)

// PortNames lists the ports in the order in which the panel shows them.
var PortNames = []PortName{
	PortReality, PortXHTTP, PortTrojan, PortHysteria2, PortAmneziaWG, PortOpenConnect, PortShadowsocks, PortOpenVPNUDP, PortOpenVPNTCP, PortTelegram,
	PortXHTTPHidden, PortTrojanHidden, PortPageHidden, PortControl,
}

// CDNPorts are the ports on which Cloudflare reaches servers over HTTPS, without 443, which REALITY uses.
var CDNPorts = []uint16{2053, 2083, 2087, 2096, 8443}

// localPorts are used on the loopback interface only.
type localPorts struct {
	API, Fallback, Ingress, VayDNS, DNSTT, DNSProxy uint16
}

type networks struct {
	AmneziaWG, OpenConnect, OpenVPNUDP, OpenVPNTCP driver.Network
}

type realityKeys struct{ Private, Public, ShortID, ShortIDXHTTP string }

type noiseKeys struct{ Private, Public string }

// DNSDomain is one domain of the slow path, with the names that its owner must create.
type DNSDomain struct {
	Domain string `json:"domain"`
	// NameServer is the host with an A record, below Domain.
	NameServer string `json:"nameServer"`
	VayDNS     string `json:"vaydns"`
	DNSTT      string `json:"dnstt"`
}

// Hidden is a domain behind a CDN that leads to this server or to an edge.
type Hidden struct {
	Domain string
	Zone   string
	Token  string
	// Manual is true for a CDN that the owner sets up by hand.
	Manual bool
	Ranges []netip.Prefix
	// Certificate secures the way between the CDN and this server. Edges pass that way on without reading it.
	Certificate certs.Pair
}

// State is the sealed document behind the panel.
type State struct {
	Ready    bool
	Audience Audience
	Settings Settings
	// Recommended are the values that this server started with. The panel can return to them.
	Recommended Settings

	Address  netip.Addr
	Address6 netip.Addr

	Local    localPorts
	Networks networks

	Reality     realityKeys
	Paths       map[PortName]string
	Camouflage  string
	Obfuscation string

	// Decryption and Encryption are the two halves of VLESS Encryption.
	Decryption, Encryption string

	// ShadowsocksKey is the key of the server. Each user has another one.
	ShadowsocksKey []byte

	AWGKey         string
	AWGObfuscation awg.Obfuscation

	OpenVPNAuthority certs.Authority
	OpenVPNPair      certs.Pair
	OpenVPNCrypt     string

	VayDNS, DNSTT noiseKeys
	DNSDomains    []DNSDomain

	// ServiceName and ServicePair are the lasting identity of services that need TLS. Clients pin it.
	ServiceName string
	ServicePair certs.Pair

	// PanelDomain is empty while the panel is reached by address.
	PanelDomain string
	PanelPair   certs.Pair

	// ControlPair is the identity towards edges.
	ControlPair certs.Pair

	Hidden   *Hidden
	Shutdown bool

	UpdateCheck bool
	Backup      BackupPlan

	// Plans are nil on a server of an older version, and empty when the owner wants none.
	Plans []model.Plan

	Bot Bot

	// Listen and Path repeat the place of the panel, so that a backup can bring it back.
	Listen uint16
	Path   string

	// Moved is set until the owner has read what a new address means.
	Moved *Relocation

	// resolvers are filled in from the configuration for each edge.
	resolvers []string
	// now decides which edges count as working while links are made.
	now time.Time
}

// Relocation tells that the server has a new address, for example after a
// backup was restored elsewhere.
type Relocation struct {
	From netip.Addr `json:"from"`
	To   netip.Addr `json:"to"`
}

// BackupPlan says how often a backup is written.
type BackupPlan struct {
	Daily bool `json:"daily"`
	Keep  int  `json:"keep"`
	// Password encrypts scheduled backups.
	Password string `json:"password"`
}

func newState() (State, error) {
	s := State{
		Audience: Family,
		Settings: Settings{
			Services: map[model.ServiceID]bool{}, Ports: map[PortName]uint16{PortReality: 443},
			Weights: score.DefaultWeights, ShutdownRate: 50 << 10,
		},
		Paths: map[PortName]string{}, Camouflage: secret.Word(16), Obfuscation: secret.Token(18),
		AWGObfuscation: awg.NewObfuscation(), ServiceName: secret.Word(7) + ".net", UpdateCheck: true, Backup: BackupPlan{Keep: 7},
	}
	for _, service := range model.Catalogue {
		s.Settings.Services[service.ID] = service.OnByDefault
	}
	s.assignPorts()
	for _, name := range []PortName{PortXHTTP, PortXHTTPHidden, PortTrojanHidden} {
		s.Paths[name] = "/" + secret.Word(5) + "/" + secret.Word(8)
	}
	s.Recommended = s.Settings.clone()
	s.AWGKey, _ = awg.NewKeys()
	s.Networks = newNetworks()

	var err error
	keys := [4]noiseKeys{}
	for i := range keys {
		if keys[i], err = newX25519(); err != nil {
			return s, err
		}
	}
	short := make([]byte, 16)
	rand.Read(short)
	url := base64.RawURLEncoding.EncodeToString
	s.Reality = realityKeys{
		Private: url(mustHex(keys[0].Private)), Public: url(mustHex(keys[0].Public)),
		ShortID: hex.EncodeToString(short[:8]), ShortIDXHTTP: hex.EncodeToString(short[8:]),
	}
	s.Decryption = "mlkem768x25519plus.native.600s." + url(mustHex(keys[1].Private))
	s.Encryption = "mlkem768x25519plus.native.0rtt." + url(mustHex(keys[1].Public))
	s.VayDNS, s.DNSTT = keys[2], keys[3]

	if s.ServicePair, err = certs.SelfSigned(s.ServiceName); err != nil {
		return s, err
	}
	if s.ControlPair, err = certs.SelfSigned(secret.Word(7) + ".net"); err != nil {
		return s, err
	}
	if s.OpenVPNAuthority, err = certs.NewAuthority(secret.Word(8)); err != nil {
		return s, err
	}
	s.OpenVPNPair, err = s.OpenVPNAuthority.Issue(secret.Word(8) + ".net")
	s.OpenVPNCrypt = newCryptKey()
	return s, err
}

// newCryptKey returns a server key of tls-crypt-v2: 128 random bytes in OpenVPN's PEM form.
func newCryptKey() string {
	raw := make([]byte, 128)
	rand.Read(raw)
	text := base64.StdEncoding.EncodeToString(raw)
	pem := "-----BEGIN OpenVPN tls-crypt-v2 server key-----\n"
	for line := range slices.Chunk([]byte(text), 64) {
		pem += string(line) + "\n"
	}
	return pem + "-----END OpenVPN tls-crypt-v2 server key-----\n"
}

func newX25519() (noiseKeys, error) {
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return noiseKeys{}, err
	}
	return noiseKeys{Private: hex.EncodeToString(key.Bytes()), Public: hex.EncodeToString(key.PublicKey().Bytes())}, nil
}

func mustHex(s string) []byte {
	raw, err := hex.DecodeString(s)
	if err != nil {
		panic("core: own key is not hexadecimal")
	}
	return raw
}

func random(n int) int {
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		panic(err)
	}
	return int(v.Int64())
}

// addMissing makes the secrets and lists that an older version did not know. It
// returns the services that are new here and belong to the first setup.
func (s *State) addMissing() (fresh []model.ServiceID) {
	if len(s.ShadowsocksKey) == 0 {
		s.ShadowsocksKey = make([]byte, xray.KeySize)
		rand.Read(s.ShadowsocksKey)
	}
	if s.Plans == nil {
		s.Plans = model.UsualPlans()
	}
	for _, service := range model.Catalogue {
		if _, known := s.Settings.Services[service.ID]; known || !service.OnByDefault {
			continue
		}
		for _, settings := range []*Settings{&s.Settings, &s.Recommended} {
			if settings.Services == nil {
				settings.Services = map[model.ServiceID]bool{}
			}
			settings.Services[service.ID] = true
		}
		fresh = append(fresh, service.ID)
	}
	return fresh
}

// assignPorts gives every service without a port a free random one.
func (s *State) assignPorts() {
	ports := s.Settings.Ports
	used := map[uint16]bool{53: true, 80: true}
	for _, p := range ports {
		used[p] = true
	}
	free := func() uint16 {
		for {
			// Below the range from which the system takes ports for outgoing connections.
			if p := uint16(10000 + random(22000)); !used[p] {
				used[p] = true
				return p
			}
		}
	}
	behindCDN := slices.Clone(CDNPorts)
	for _, name := range PortNames {
		if ports[name] != 0 {
			continue
		}
		switch name {
		case PortXHTTPHidden, PortTrojanHidden, PortPageHidden:
			behindCDN = slices.DeleteFunc(behindCDN, func(p uint16) bool { return used[p] })
			i := random(len(behindCDN))
			ports[name] = behindCDN[i]
			used[behindCDN[i]] = true
		default:
			ports[name] = free()
		}
	}
	for _, p := range []*uint16{&s.Local.API, &s.Local.Fallback, &s.Local.Ingress, &s.Local.VayDNS, &s.Local.DNSTT, &s.Local.DNSProxy} {
		if *p == 0 {
			*p = free()
		}
	}
}

// newNetworks picks private networks that home routers rarely use.
func newNetworks() networks {
	second := byte(64 + random(180))
	six := make([]byte, 16)
	rand.Read(six[1:6])
	six[0] = 0xfd
	network := func(third, sixth byte) driver.Network {
		six[7] = sixth
		return driver.Network{
			V4: netip.PrefixFrom(netip.AddrFrom4([4]byte{10, second, third, 0}), 18),
			V6: netip.PrefixFrom(netip.AddrFrom16([16]byte(six)), 64),
		}
	}
	return networks{
		AmneziaWG: network(0, 1), OpenConnect: network(64, 2),
		OpenVPNUDP: network(128, 3), OpenVPNTCP: network(192, 4),
	}
}

func (s *State) on(id model.ServiceID) bool { return s.Settings.Services[id] }

func (s *State) port(name PortName) uint16 {
	if own, ok := s.Settings.ownConfig(name); ok {
		return own.Port
	}
	return s.Settings.Ports[name]
}

// open reports whether a service that shows the server's address runs.
func (s *State) open(id model.ServiceID) bool { return s.on(id) && !s.Settings.HiddenOnly }

func (s *State) dnsOn() bool { return s.open(model.DNS) && len(s.DNSDomains) > 0 }

// identity returns the certificate of Trojan, Hysteria 2 and OpenConnect, and the name in it.
func (s *State) identity() (certs.Pair, string) {
	if s.PanelDomain != "" && s.PanelPair.Trusted {
		return s.PanelPair, s.PanelDomain
	}
	return s.ServicePair, s.ServiceName
}
