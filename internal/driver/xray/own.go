package xray

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/kazempour-dev/rozaneh/internal/driver"
)

// Protocol is what a configuration made by hand speaks.
type Protocol string

// Transport carries the protocol.
type Transport string

// Security wraps the transport.
type Security string

// Cipher is an encryption method of Shadowsocks.
type Cipher string

// The parts of a configuration made by hand.
const (
	VLESS       Protocol = "vless"
	Trojan      Protocol = "trojan"
	Shadowsocks Protocol = "shadowsocks"

	Raw       Transport = "raw"
	WebSocket Transport = "websocket"
	GRPC      Transport = "grpc"
	Upgrade   Transport = "httpupgrade"
	XHTTPWay  Transport = "xhttp"

	WithReality Security = "reality"
	WithTLS     Security = "tls"

	AES128   Cipher = "2022-blake3-aes-128-gcm"
	AES256   Cipher = "2022-blake3-aes-256-gcm"
	ChaCha20 Cipher = "chacha20-ietf-poly1305"
)

const shadowsocks = string(Shadowsocks)

// KeySize is the length of the server key of Shadowsocks. A shorter cipher uses its beginning.
const KeySize = 32

// ErrOwn is returned for parts that do not fit together.
var ErrOwn = errors.New("these parts of the configuration do not fit together")

var ownPath = regexp.MustCompile(`^/[A-Za-z0-9._/-]{0,79}$`)

// Shape is the part of a configuration made by hand that decides whether it can work.
type Shape struct {
	Protocol  Protocol  `json:"protocol" enum:"vless,trojan,shadowsocks"`
	Transport Transport `json:"transport,omitempty" enum:"raw,websocket,grpc,httpupgrade,xhttp"`
	Security  Security  `json:"security,omitempty" enum:"reality,tls"`
	// Path hides the service. It is the service name of gRPC.
	Path string `json:"path,omitempty"`
	// Vision is the flow of VLESS that hides the pattern of TLS in TLS.
	Vision bool   `json:"vision,omitempty"`
	Cipher Cipher `json:"cipher,omitempty" enum:"2022-blake3-aes-128-gcm,2022-blake3-aes-256-gcm,chacha20-ietf-poly1305"`
}

// Validate refuses combinations that no app can use, and those without encryption.
func (s Shape) Validate() error {
	if s.Protocol == Shadowsocks {
		if !slices.Contains([]Cipher{AES128, AES256, ChaCha20}, s.Cipher) || s.Transport != "" || s.Security != "" || s.Path != "" || s.Vision {
			return ErrOwn
		}
		return nil
	}
	if (s.Protocol != VLESS && s.Protocol != Trojan) || s.Cipher != "" {
		return ErrOwn
	}
	switch s.Transport {
	case Raw:
		if s.Path != "" {
			return ErrOwn
		}
	case GRPC, XHTTPWay:
	case WebSocket, Upgrade:
		// REALITY offers HTTP/2, on which these two cannot start.
		if s.Security == WithReality {
			return ErrOwn
		}
	default:
		return ErrOwn
	}
	if s.Transport != Raw && !ownPath.MatchString(s.Path) {
		return ErrOwn
	}
	if s.Security != WithReality && s.Security != WithTLS {
		return ErrOwn
	}
	if s.Vision && (s.Protocol != VLESS || s.Transport != Raw) {
		return ErrOwn
	}
	return nil
}

// ALPN is what TLS offers for the transport.
func (s Shape) ALPN() []string {
	switch s.Transport {
	case WebSocket, Upgrade:
		return []string{"http/1.1"}
	case GRPC, XHTTPWay:
		return []string{"h2"}
	}
	return []string{"h2", "http/1.1"}
}

// SS is Shadowsocks over TCP and UDP.
type SS struct {
	Port   uint16 `json:"port"`
	Cipher Cipher `json:"cipher"`
	// Key belongs to the server. Every user has another one.
	Key []byte `json:"key"`
}

// Own is a configuration that the owner has put together.
type Own struct {
	ID   string `json:"id"`
	Port uint16 `json:"port"`
	Shape
	RealityKeys
	Certificate Certificate `json:"certificate,omitzero"`
	// Key is the server key of Shadowsocks.
	Key []byte `json:"key,omitempty"`
}

// Tag names the inbound of the configuration.
func (o Own) Tag() string { return "own-" + o.ID }

func (s SS) validate() error {
	return errors.Join(driver.CheckPort(s.Port), Shape{Protocol: Shadowsocks, Cipher: s.Cipher}.Validate(), checkKey(s.Key))
}

func checkKey(key []byte) error {
	if len(key) != KeySize {
		return errors.New("the key of Shadowsocks has a wrong size")
	}
	return nil
}

func (o Own) validate() error {
	errs := []error{driver.CheckAlias(o.ID), driver.CheckPort(o.Port), o.Validate()}
	switch {
	case o.Protocol == Shadowsocks:
		errs = append(errs, checkKey(o.Key))
	case o.Security == WithReality:
		errs = append(errs, o.RealityKeys.validate())
	default:
		errs = append(errs, o.Certificate.validate())
	}
	return errors.Join(errs...)
}

func (c Cipher) modern() bool { return strings.HasPrefix(string(c), "2022-") }

func (c Cipher) encode(key []byte) string {
	if c == AES128 {
		key = key[:16]
	}
	return base64.StdEncoding.EncodeToString(key)
}

// UserPassword is what the core calls the password of one user.
func (c Cipher) UserPassword(password string) string {
	if !c.modern() {
		return password
	}
	key := sha256.Sum256([]byte("shadowsocks " + password))
	return c.encode(key[:])
}

// ClientPassword is what an app needs: modern ciphers join the keys of the server and the user.
func (c Cipher) ClientPassword(serverKey []byte, password string) string {
	if !c.modern() {
		return password
	}
	return c.encode(serverKey) + ":" + c.UserPassword(password)
}

func (s SS) settings() settings {
	result := settings{Network: "tcp,udp"}
	if s.Cipher.modern() {
		result.Method, result.Password = string(s.Cipher), s.Cipher.encode(s.Key)
	}
	return result
}

func (s SS) account(u User) user {
	a := user{Password: s.Cipher.UserPassword(u.Password), Email: u.Alias}
	if !s.Cipher.modern() {
		a.Method = string(s.Cipher)
	}
	return a
}

func (o Own) shadowsocks() SS { return SS{Port: o.Port, Cipher: o.Cipher, Key: o.Key} }

func (o Own) account(u User) user {
	switch o.Protocol {
	case Shadowsocks:
		return o.shadowsocks().account(u)
	case Trojan:
		return user{Password: u.Password, Email: u.Alias}
	}
	a := user{ID: u.UUID, Email: u.Alias}
	if o.Vision {
		a.Flow = "xtls-rprx-vision"
	}
	return a
}

// parts returns the protocol, its settings and the stream of the inbound.
func (o Own) parts(fallbackPort uint16) (string, settings, streamSettings) {
	if o.Protocol == Shadowsocks {
		return shadowsocks, o.shadowsocks().settings(), streamSettings{}
	}
	s, stream := settings{}, streamSettings{Method: string(o.Transport), Security: string(o.Security)}
	if o.Protocol == VLESS {
		s.Decryption = "none"
	}
	path := &pathSettings{o.Path}
	switch o.Transport {
	case XHTTPWay:
		stream.XHTTP = path
	case WebSocket:
		stream.WebSocket = path
	case Upgrade:
		stream.Upgrade = path
	case GRPC:
		stream.GRPC = &grpcSettings{strings.Trim(o.Path, "/")}
	}
	if o.Security == WithReality {
		stream.Reality = o.settings()
		return string(o.Protocol), s, stream
	}
	stream.TLS = tlsFor([]Certificate{o.Certificate}, o.ALPN()...)
	if o.Transport == Raw {
		s.Fallbacks = []fallback{{Dest: driver.Local(fallbackPort).String()}}
	}
	return string(o.Protocol), s, stream
}
