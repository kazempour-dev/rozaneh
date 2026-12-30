// Package awg runs AmneziaWG, a WireGuard whose packets do not look like WireGuard.
package awg

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"net/netip"
	"strings"

	"github.com/kazempour-dev/rozaneh/internal/driver"
	"github.com/kazempour-dev/rozaneh/internal/unit"
)

// Names of the service and its interface.
const (
	UnitName  = "rozaneh-awg"
	Interface = "rzawg0"
	Socket    = "/run/amneziawg/" + Interface + ".sock"
	MTU       = 1280
)

// Obfuscation holds the values that both ends must share. They are random for
// every server, so that no two installations look alike.
type Obfuscation struct {
	Jc, Jmin, Jmax int
	S1, S2         int
	H1, H2, H3, H4 uint32
}

// NewObfuscation picks values within the ranges that the AmneziaWG documentation recommends.
func NewObfuscation() Obfuscation {
	o := Obfuscation{Jc: between(4, 12), Jmin: between(40, 80), S1: between(15, 150)}
	o.Jmax = o.Jmin + between(200, 700)
	// Handshake messages have 148 and 92 bytes. After padding they must differ in length.
	for o.S2 = between(15, 150); o.S1+148 == o.S2+92; {
		o.S2 = between(15, 150)
	}
	seen := map[uint32]bool{}
	for _, h := range []*uint32{&o.H1, &o.H2, &o.H3, &o.H4} {
		// Values 1 to 4 are those of plain WireGuard.
		for *h < 5 || seen[*h] {
			*h = random32() & 0x7fffffff
		}
		seen[*h] = true
	}
	return o
}

func random32() uint32 {
	var b [4]byte
	rand.Read(b[:])
	return binary.BigEndian.Uint32(b[:])
}

func between(low, high int) int { return low + int(random32()%uint32(high-low+1)) }

// Peer is one user.
type Peer struct {
	Alias     string     `json:"alias"`
	PublicKey string     `json:"publicKey"`
	Address4  netip.Addr `json:"address4"`
	Address6  netip.Addr `json:"address6"`
}

// Params describe the wanted state of the interface.
type Params struct {
	Port        uint16         `json:"port"`
	PrivateKey  string         `json:"privateKey"`
	Obfuscation Obfuscation    `json:"obfuscation"`
	Network     driver.Network `json:"network"`
	Peers       []Peer         `json:"peers"`
}

// NewKeys returns a private and a public key in WireGuard's base64 form.
func NewKeys() (private, public string) {
	raw := make([]byte, 32)
	rand.Read(raw)
	// WireGuard stores keys with these bits fixed, so that both forms compare equal.
	raw[0] &= 248
	raw[31] = raw[31]&127 | 64
	key, err := ecdh.X25519().NewPrivateKey(raw)
	if err != nil {
		panic(err)
	}
	return base64.StdEncoding.EncodeToString(key.Bytes()), base64.StdEncoding.EncodeToString(key.PublicKey().Bytes())
}

// Validate implements driver.Service.
func (p Params) Validate() error {
	if _, err := hexKey(p.PrivateKey); err != nil {
		return err
	}
	if err := p.Network.Validate(); err != nil {
		return err
	}
	for _, peer := range p.Peers {
		if _, err := hexKey(peer.PublicKey); err != nil {
			return err
		}
		if !p.Network.V4.Contains(peer.Address4) || !p.Network.V6.Contains(peer.Address6) {
			return fmt.Errorf("address of %s is outside of the network", peer.Alias)
		}
	}
	return driver.CheckPort(p.Port)
}

// Render implements driver.Service.
func (p Params) Render() (driver.Plan, error) {
	settings, err := p.uapi()
	if err != nil {
		return driver.Plan{}, err
	}
	return driver.Plan{
		Unit: unit.Unit{
			Name:         UnitName,
			Description:  "AmneziaWG",
			Exec:         []unit.Arg{unit.Text(driver.Bin + "cores/amneziawg-go"), unit.Text("-f"), unit.Text(Interface)},
			Environment:  map[string]string{"LOG_LEVEL": "silent"},
			Root:         true,
			Capabilities: []string{"CAP_NET_ADMIN"},
			Tun:          true,
			Runtime:      "amneziawg",
		},
		Files: []driver.File{{Name: "settings", Data: []byte(settings), Live: true}},
		Interface: &driver.Interface{
			Name: Interface, MTU: MTU, AWG: Socket,
			Prefixes: p.Network.Server(),
		},
	}, nil
}

// uapi writes the settings in the text protocol of WireGuard's control socket.
func (p Params) uapi() (string, error) {
	var b strings.Builder
	line := func(key string, value any) { fmt.Fprintf(&b, "%s=%v\n", key, value) }
	key, err := hexKey(p.PrivateKey)
	if err != nil {
		return "", err
	}
	o := p.Obfuscation
	b.WriteString("set=1\n")
	line("private_key", key)
	line("listen_port", p.Port)
	line("jc", o.Jc)
	line("jmin", o.Jmin)
	line("jmax", o.Jmax)
	line("s1", o.S1)
	line("s2", o.S2)
	line("h1", o.H1)
	line("h2", o.H2)
	line("h3", o.H3)
	line("h4", o.H4)
	line("replace_peers", "true")
	for _, peer := range p.Peers {
		key, err := hexKey(peer.PublicKey)
		if err != nil {
			return "", err
		}
		line("public_key", key)
		line("replace_allowed_ips", "true")
		line("allowed_ip", peer.Address4.String()+"/32")
		line("allowed_ip", peer.Address6.String()+"/128")
	}
	b.WriteString("\n")
	return b.String(), nil
}

func hexKey(text string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(text)
	if err != nil || len(raw) != 32 {
		return "", errors.New("invalid AmneziaWG key")
	}
	return hex.EncodeToString(raw), nil
}

// ClientConfig returns the file that the AmneziaVPN and AmneziaWG apps import.
func (p Params) ClientConfig(peer Peer, privateKey, endpoint string) string {
	o := p.Obfuscation
	return fmt.Sprintf(`[Interface]
PrivateKey = %s
Address = %s/32, %s/128
DNS = 1.1.1.1, 9.9.9.9
MTU = %d
Jc = %d
Jmin = %d
Jmax = %d
S1 = %d
S2 = %d
H1 = %d
H2 = %d
H3 = %d
H4 = %d

[Peer]
PublicKey = %s
Endpoint = %s
AllowedIPs = 0.0.0.0/0, ::/0
PersistentKeepalive = 25
`, privateKey, peer.Address4, peer.Address6, MTU, o.Jc, o.Jmin, o.Jmax, o.S1, o.S2, o.H1, o.H2, o.H3, o.H4,
		p.PublicKey(), endpoint)
}

// PublicKey returns the server's public key.
func (p Params) PublicKey() string {
	raw, _ := base64.StdEncoding.DecodeString(p.PrivateKey)
	key, err := ecdh.X25519().NewPrivateKey(raw)
	if err != nil {
		return ""
	}
	return base64.StdEncoding.EncodeToString(key.PublicKey().Bytes())
}
