// Package xray runs VLESS, Trojan, Shadowsocks and Hysteria 2 through one Xray-core process.
package xray

import (
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"github.com/kazempour-dev/rozaneh/internal/driver"
	"github.com/kazempour-dev/rozaneh/internal/netrule"
	"github.com/kazempour-dev/rozaneh/internal/unit"
)

// UnitName is the systemd service of Xray, and SystemUser runs it, so that the
// firewall can recognise its connections.
const (
	UnitName   = "rozaneh-xray"
	SystemUser = "rozaneh-xray"
	ConfigFile = "config.json"
)

// Tags of the inbounds, which also name them for the statistics API.
const (
	TagReality     = "reality"
	TagXHTTP       = "xhttp"
	TagXHTTPHidden = "xhttp-hidden"
	TagTrojan      = "trojan"
	TagTrojanWS    = "trojan-hidden"
	TagHysteria2   = "hysteria2"
	TagShadowsocks = "shadowsocks"
)

// Params describe the wanted state of Xray. A nil part is switched off.
type Params struct {
	APIPort      uint16   `json:"apiPort"`
	FallbackPort uint16   `json:"fallbackPort"`
	Users        []User   `json:"users"`
	Reality      *Reality `json:"reality,omitempty"`
	XHTTP        *XHTTP   `json:"xhttp,omitempty"`
	XHTTPHidden  *Hidden  `json:"xhttpHidden,omitempty"`
	Trojan       *TLS     `json:"trojan,omitempty"`
	TrojanHidden *Hidden  `json:"trojanHidden,omitempty"`
	Hysteria2    *Hy2     `json:"hysteria2,omitempty"`
	Shadowsocks  *SS      `json:"shadowsocks,omitempty"`
	// Own are the configurations that the owner has put together by hand.
	Own []Own `json:"own,omitempty"`
	// Filter makes Xray ask a resolver that refuses harmful names.
	Filter netrule.Filter `json:"filter,omitempty"`
}

// User is known to Xray by the alias only, never by the nickname.
type User struct {
	Alias    string   `json:"alias"`
	UUID     string   `json:"uuid"`
	Password string   `json:"password"`
	Tags     []string `json:"tags"`
}

// RealityKeys borrow the look of a real site.
type RealityKeys struct {
	Target     string `json:"target"`
	PrivateKey string `json:"privateKey"`
	ShortID    string `json:"shortId"`
}

// Reality is VLESS with Vision over TCP.
type Reality struct {
	Port uint16 `json:"port"`
	RealityKeys
}

// XHTTP is VLESS over ordinary-looking HTTP requests, inside REALITY.
type XHTTP struct {
	Port uint16 `json:"port"`
	Path string `json:"path"`
	RealityKeys
}

// Certificate is a certificate chain with its key, in PEM.
type Certificate struct {
	Chain string `json:"chain"`
	Key   string `json:"key"`
}

// Hidden is a service behind a CDN.
type Hidden struct {
	Port uint16 `json:"port"`
	Path string `json:"path"`
	// Certificates has one entry for each domain. The name that a client asks for decides.
	Certificates []Certificate `json:"certificates"`
	// Decryption is the server part of VLESS Encryption. Trojan has none.
	Decryption string `json:"decryption,omitempty"`
}

// TLS is Trojan with a fallback site.
type TLS struct {
	Port        uint16      `json:"port"`
	Certificate Certificate `json:"certificate"`
}

// Hy2 is Hysteria 2 with Salamander obfuscation.
type Hy2 struct {
	Port        uint16      `json:"port"`
	Obfuscation string      `json:"obfuscation"`
	Certificate Certificate `json:"certificate"`
}

// Validate implements driver.Service.
func (p Params) Validate() error {
	errs := []error{driver.CheckPort(p.APIPort), driver.CheckPort(p.FallbackPort)}
	for _, u := range p.Users {
		errs = append(errs, driver.CheckAlias(u.Alias), driver.CheckPassword(u.Password), driver.CheckSecret(u.UUID))
	}
	if p.Reality != nil {
		errs = append(errs, driver.CheckPort(p.Reality.Port), p.Reality.validate())
	}
	if p.XHTTP != nil {
		errs = append(errs, driver.CheckPort(p.XHTTP.Port), driver.CheckPath(p.XHTTP.Path), p.XHTTP.validate())
	}
	for _, h := range []*Hidden{p.XHTTPHidden, p.TrojanHidden} {
		if h != nil {
			errs = append(errs, driver.CheckPort(h.Port), driver.CheckPath(h.Path))
			if len(h.Certificates) == 0 {
				errs = append(errs, errors.New("certificate or key missing"))
			}
			for _, c := range h.Certificates {
				errs = append(errs, c.validate())
			}
		}
	}
	if p.XHTTPHidden != nil && p.XHTTPHidden.Decryption == "" {
		errs = append(errs, errors.New("VLESS behind a CDN needs VLESS Encryption"))
	}
	if p.Trojan != nil {
		errs = append(errs, driver.CheckPort(p.Trojan.Port), p.Trojan.Certificate.validate())
	}
	if p.Hysteria2 != nil {
		errs = append(errs, driver.CheckPort(p.Hysteria2.Port), driver.CheckSecret(p.Hysteria2.Obfuscation), p.Hysteria2.Certificate.validate())
	}
	if p.Shadowsocks != nil {
		errs = append(errs, p.Shadowsocks.validate())
	}
	for _, o := range p.Own {
		errs = append(errs, o.validate())
	}
	if !p.Filter.Known() {
		errs = append(errs, errors.New("unknown filter"))
	}
	return errors.Join(errs...)
}

func (k RealityKeys) validate() error {
	host, port, ok := strings.Cut(k.Target, ":")
	if !ok || k.PrivateKey == "" {
		return errors.New("incomplete REALITY settings")
	}
	if _, err := strconv.ParseUint(port, 10, 16); err != nil {
		return errors.New("invalid REALITY target")
	}
	return driver.CheckDomain(host)
}

func (c Certificate) validate() error {
	if !strings.HasPrefix(c.Chain, "-----BEGIN CERTIFICATE-----") || !strings.HasPrefix(c.Key, "-----BEGIN ") {
		return errors.New("certificate or key missing")
	}
	return nil
}

// Render implements driver.Service.
func (p Params) Render() (driver.Plan, error) {
	file, err := driver.JSON(ConfigFile, false, p.config())
	if err != nil {
		return driver.Plan{}, err
	}
	plan := driver.Plan{
		Unit: unit.Unit{
			Name:         UnitName,
			Description:  "Main proxy service",
			Exec:         []unit.Arg{unit.Text(driver.Bin + "cores/xray"), unit.Text("run"), unit.Text("-c"), unit.Credential(ConfigFile)},
			User:         SystemUser,
			Credentials:  []string{ConfigFile},
			Capabilities: []string{"CAP_NET_BIND_SERVICE"},
		},
		Files:  []driver.File{file},
		Check:  []string{driver.Bin + "cores/xray", "run", "-test", "-c", ConfigFile},
		Listen: []driver.Endpoint{{Network: "tcp", Address: driver.Local(p.APIPort)}},
	}
	for _, in := range p.inbounds() {
		networks := []string{"tcp"}
		switch in.Protocol {
		case "hysteria":
			networks = []string{"udp"}
		case shadowsocks:
			networks = []string{"tcp", "udp"}
		}
		for _, network := range networks {
			plan.Listen = append(plan.Listen, driver.Endpoint{Network: network, Address: netip.AddrPortFrom(netip.IPv6Unspecified(), in.Port)})
		}
	}
	return plan, nil
}

// UsersFile returns the configuration that adds one user to one inbound of a running Xray.
func (p Params) UsersFile(tag string, u User) (driver.File, error) {
	for _, in := range p.inbounds() {
		if in.Tag == tag {
			in.Settings.Users = []user{p.account(tag, u)}
			return driver.JSON("users.json", false, struct {
				Inbounds []inbound `json:"inbounds"`
			}{[]inbound{in}})
		}
	}
	return driver.File{}, fmt.Errorf("no inbound %q", tag)
}

// WithoutUsers returns the parameters that need a restart when they change.
func (p Params) WithoutUsers() Params {
	p.Users = nil
	return p
}

func (p Params) config() config {
	c := config{
		Log:    logConfig{Access: "none", Error: "none", LogLevel: "none", MaskAddress: "full"},
		API:    apiConfig{Tag: "api", Listen: driver.Local(p.APIPort).String(), Services: []string{"HandlerService", "StatsService"}},
		Policy: policy{Levels: map[string]level{"0": {StatsUserUplink: true, StatsUserDownlink: true, StatsUserOnline: true}}, System: systemPolicy{true, true}},
		Outbounds: []outbound{{
			Tag: "direct", Protocol: "direct",
			Settings: directSettings{Firewall: []firewallRule{
				{Action: "block", IP: privateNetworks(), LogLevel: "none"},
				{Action: "block", Network: "tcp", Port: smtpPorts(), LogLevel: "none"},
			}},
		}},
		Inbounds: p.inbounds(),
	}
	if resolvers := p.Filter.Resolvers(); len(resolvers) > 0 {
		c.DNS = &dnsConfig{Servers: []string{resolvers[0].String()}}
		c.Outbounds[0].TargetStrategy = "ForceIPv4v6"
	}
	return c
}

// behindCDN takes the address of the client from the CDN, so that devices are
// counted and not the servers of the CDN. Only the CDN reaches these ports.
var behindCDN = &socketSettings{TrustedXForwardedFor: []string{"X-Forwarded-For"}}

// TCPPorts lists the ports on which users connect over TCP.
func (p Params) TCPPorts() []uint16 {
	var list []uint16
	for _, in := range p.inbounds() {
		if in.Protocol != "hysteria" {
			list = append(list, in.Port)
		}
	}
	return list
}

func (p Params) inbounds() []inbound {
	var list []inbound
	add := func(tag, protocol string, port uint16, s settings, stream streamSettings) {
		s.Users = p.accounts(tag)
		list = append(list, inbound{Tag: tag, Listen: "::", Port: port, Protocol: protocol, Settings: s, StreamSettings: stream})
	}
	if r := p.Reality; r != nil {
		add(TagReality, "vless", r.Port, settings{Decryption: "none"},
			streamSettings{Method: "raw", Security: "reality", Reality: r.settings()})
	}
	if x := p.XHTTP; x != nil {
		add(TagXHTTP, "vless", x.Port, settings{Decryption: "none"},
			streamSettings{Method: "xhttp", Security: "reality", Reality: x.settings(), XHTTP: &pathSettings{x.Path}})
	}
	if h := p.XHTTPHidden; h != nil {
		add(TagXHTTPHidden, "vless", h.Port, settings{Decryption: h.Decryption},
			streamSettings{Method: "xhttp", Security: "tls", TLS: tlsFor(h.Certificates, "h2", "http/1.1"), XHTTP: &pathSettings{h.Path}, Socket: behindCDN})
	}
	if t := p.Trojan; t != nil {
		add(TagTrojan, "trojan", t.Port, settings{Fallbacks: []fallback{{Dest: driver.Local(p.FallbackPort).String()}}},
			streamSettings{Method: "raw", Security: "tls", TLS: tlsFor([]Certificate{t.Certificate}, "h2", "http/1.1")})
	}
	if h := p.TrojanHidden; h != nil {
		add(TagTrojanWS, "trojan", h.Port, settings{},
			streamSettings{Method: "websocket", Security: "tls", TLS: tlsFor(h.Certificates, "http/1.1"), WebSocket: &pathSettings{h.Path}, Socket: behindCDN})
	}
	if h := p.Hysteria2; h != nil {
		add(TagHysteria2, "hysteria", h.Port, settings{Version: 2},
			streamSettings{
				Method: "hysteria", Security: "tls", TLS: tlsFor([]Certificate{h.Certificate}, "h3"),
				Hysteria:  &hysteriaSettings{Version: 2, Masquerade: masquerade{Type: "proxy", URL: "http://" + driver.Local(p.FallbackPort).String()}},
				FinalMask: &finalMask{UDP: []mask{{Type: "salamander", Settings: maskSettings{h.Obfuscation}}}},
			})
	}
	if s := p.Shadowsocks; s != nil {
		add(TagShadowsocks, shadowsocks, s.Port, s.settings(), streamSettings{})
	}
	for _, o := range p.Own {
		protocol, settings, stream := o.parts(p.FallbackPort)
		add(o.Tag(), protocol, o.Port, settings, stream)
	}
	return list
}

func (p Params) accounts(tag string) []user {
	list := []user{}
	for _, u := range p.Users {
		if slices.Contains(u.Tags, tag) {
			list = append(list, p.account(tag, u))
		}
	}
	return list
}

func (p Params) account(tag string, u User) user {
	for _, o := range p.Own {
		if o.Tag() == tag {
			return o.account(u)
		}
	}
	switch tag {
	case TagReality:
		return user{ID: u.UUID, Flow: "xtls-rprx-vision", Email: u.Alias}
	case TagXHTTP, TagXHTTPHidden:
		return user{ID: u.UUID, Email: u.Alias}
	case TagHysteria2:
		return user{Auth: u.Password, Email: u.Alias}
	case TagShadowsocks:
		return p.Shadowsocks.account(u)
	}
	return user{Password: u.Password, Email: u.Alias}
}

func (k RealityKeys) settings() *realitySettings {
	host, _, _ := strings.Cut(k.Target, ":")
	return &realitySettings{Target: k.Target, ServerNames: []string{host}, PrivateKey: k.PrivateKey, ShortIDs: []string{k.ShortID}}
}

func tlsFor(list []Certificate, alpn ...string) *tlsSettings {
	s := &tlsSettings{ALPN: alpn, MinVersion: "1.2"}
	for _, c := range list {
		s.Certificates = append(s.Certificates, certificate{Certificate: lines(c.Chain), Key: lines(c.Key)})
	}
	return s
}

func lines(pem string) []string { return strings.Split(strings.TrimSpace(pem), "\n") }

func privateNetworks() []string {
	list := make([]string, len(netrule.Private))
	for i, p := range netrule.Private {
		list[i] = p.String()
	}
	return list
}

func smtpPorts() string {
	list := make([]string, len(netrule.SMTP))
	for i, p := range netrule.SMTP {
		list[i] = strconv.Itoa(int(p))
	}
	return strings.Join(list, ",")
}
