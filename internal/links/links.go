// Package links turns the settings of a server and the credentials of a user
// into what apps understand: share links, files and subscriptions.
package links

import (
	"encoding/base64"
	"encoding/hex"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/kazempour-dev/rozaneh/internal/driver/awg"
	"github.com/kazempour-dev/rozaneh/internal/driver/xray"
	"github.com/kazempour-dev/rozaneh/internal/model"
	"github.com/kazempour-dev/rozaneh/internal/slipnet"
)

// TLS says how clients recognise the server.
type TLS struct {
	ServerName string
	// Pin is the SHA-256 of a certificate that no public authority has signed.
	Pin string
	// Certificate is the PEM of a pinned certificate, for apps that need all of it.
	Certificate string
}

// Reality holds the public half of the REALITY settings.
type Reality struct {
	ServerName, PublicKey, ShortID string
}

// Hidden is a service behind a CDN.
type Hidden struct {
	// Label names the server behind the CDN. It is empty for the server abroad.
	Label      string
	Domain     string
	Port       uint16
	Path       string
	Encryption string
}

// Port tells where a service can be reached. Zero means that it is off.
type Port struct {
	Port uint16
	Reality
	TLS
	Path        string
	Obfuscation string
}

// Host is an address under which the open services can be reached.
type Host struct {
	// Label tells people which server this is. It is empty for the only one.
	Label   string
	Address string
	// Moved lists services that use another port here, by their usual port.
	Moved map[uint16]uint16
}

func (h Host) port(usual uint16) uint16 {
	if p, ok := h.Moved[usual]; ok {
		return p
	}
	return usual
}

// DNS describes the slow path.
type DNS struct {
	VayDNSDomain, VayDNSKey string
	DNSTTDomain, DNSTTKey   string
	Resolvers               []netip.AddrPort
}

// Server is everything that all users share.
type Server struct {
	// Brand stands in front of the name of every link, and Names replace the usual names of services.
	Brand string
	Names map[model.ServiceID]string
	// Hosts lists servers in Iran first: they are more likely to be reachable.
	Hosts         []Host
	Reality       Port
	XHTTP         Port
	Trojan        Port
	Hysteria2     Port
	XHTTPHidden   []Hidden
	TrojanHidden  []Hidden
	AmneziaWG     *awg.Params
	OpenConnect   *Port
	OpenVPN       map[string]uint16
	OpenVPNConfig func(network, address string, port uint16) string
	DNS           *DNS
	Shadowsocks   Shadowsocks
	Telegram      Telegram
	// Own are the configurations that the owner has put together by hand.
	Own []Own
	// OnlyOwn leaves out the ready-made services of the same core.
	OnlyOwn bool
}

// Shadowsocks tells where the ready-made Shadowsocks runs. Port zero means that it is off.
type Shadowsocks struct {
	Port   uint16
	Cipher xray.Cipher
	Key    []byte
}

// Telegram tells where the proxy of the Telegram app runs. Port zero means that it is off.
type Telegram struct {
	Port uint16
	Key  []byte
	// Site is the name that the app shows to whoever watches the line.
	Site string
}

// Kind tells what a profile is made of.
type Kind string

// The kinds of profiles.
const (
	KindLink  Kind = "link"
	KindFile  Kind = "file"
	KindLogin Kind = "login"
)

// Profile is one way for one user to connect.
type Profile struct {
	Service model.ServiceID `json:"service"`
	Name    string          `json:"name"`
	Kind    Kind            `json:"kind"`
	// Text is a share link, or the content of a file.
	Text     string `json:"text"`
	FileName string `json:"fileName,omitempty"`
	// Address, Username and Password are for apps where people type them in.
	Address  string `json:"address,omitempty"`
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`

	singBox map[string]any
	clash   map[string]any
}

// Build returns the profiles of a user, from the most to the least resistant service.
func Build(s Server, u model.User, peer awg.Peer, offers func(model.ServiceID) bool) []Profile {
	b := builder{server: s, user: u, peer: peer, taken: map[string]bool{}}
	for _, o := range s.Own {
		b.eachHost(Port{Port: o.Port, Reality: o.Reality, TLS: o.TLS}, func(h Host, p Port) { b.own(o, h, p) })
	}
	for _, service := range model.Catalogue {
		if !offers(service.ID) || (s.OnlyOwn && sameCore(service.ID)) {
			continue
		}
		switch service.ID {
		case model.Reality:
			b.eachHost(s.Reality, b.reality)
		case model.XHTTP:
			for _, h := range s.XHTTPHidden {
				b.xhttpHidden(h)
			}
			b.eachHost(s.XHTTP, b.xhttp)
		case model.Trojan:
			for _, h := range s.TrojanHidden {
				b.trojanHidden(h)
			}
			b.eachHost(s.Trojan, b.trojan)
		case model.Hysteria2:
			b.eachHost(s.Hysteria2, b.hysteria2)
		case model.AmneziaWG:
			b.amnezia()
		case model.OpenConnect:
			if s.OpenConnect != nil {
				b.eachHost(*s.OpenConnect, b.openConnect)
			}
		case model.Shadowsocks:
			b.eachHost(Port{Port: s.Shadowsocks.Port}, func(h Host, p Port) {
				b.shadowsocks(b.title(model.Shadowsocks, "Shadowsocks", h.Label, false), h, p.Port, s.Shadowsocks.Cipher, s.Shadowsocks.Key)
			})
		case model.Telegram:
			b.eachHost(Port{Port: s.Telegram.Port}, b.telegram)
		case model.OpenVPN:
			b.openVPN()
		case model.DNS:
			b.dns()
		}
	}
	return b.profiles
}

type builder struct {
	server   Server
	user     model.User
	peer     awg.Peer
	profiles []Profile
	// taken are the names in use. Apps need a different name for every link.
	taken map[string]bool
}

// sameCore reports whether a service belongs to the kind that an owner can also put together by hand.
func sameCore(id model.ServiceID) bool {
	return slices.Contains([]model.ServiceID{model.Reality, model.XHTTP, model.Trojan, model.Hysteria2, model.Shadowsocks}, id)
}

func (b *builder) add(p Profile) { b.profiles = append(b.profiles, p) }

func (b *builder) eachHost(p Port, build func(Host, Port)) {
	if p.Port == 0 {
		return
	}
	for _, h := range b.server.Hosts {
		moved := p
		moved.Port = h.port(p.Port)
		build(h, moved)
	}
}

// title names a link: the brand, the name of the service, and the place where it leads.
func (b *builder) title(service model.ServiceID, usual, label string, cdn bool, variant ...string) string {
	name := usual
	if own := b.server.Names[service]; own != "" {
		name = own
	}
	return b.name(strings.Join(append([]string{name}, variant...), " "), label, cdn)
}

func (b *builder) name(name, label string, cdn bool) string {
	var place []string
	if label != "" {
		place = append(place, label)
	}
	if cdn {
		place = append(place, "CDN")
	}
	if len(place) > 0 {
		name += " (" + strings.Join(place, ", ") + ")"
	}
	if b.server.Brand != "" {
		name = b.server.Brand + " - " + name
	}
	free := name
	for i := 2; b.taken[free]; i++ {
		free = name + " " + strconv.Itoa(i)
	}
	b.taken[free] = true
	return free
}

func hostPort(host string, port uint16) string {
	return net.JoinHostPort(host, strconv.Itoa(int(port)))
}

func share(scheme, user, host string, port uint16, query url.Values, name string) string {
	u := url.URL{
		Scheme: scheme, User: url.User(user), Host: hostPort(host, port),
		RawQuery: query.Encode(), Fragment: name,
	}
	return u.String()
}

func (b *builder) reality(h Host, p Port) {
	name := b.title(model.Reality, "VLESS REALITY", h.Label, false)
	q := url.Values{
		"type": {"tcp"}, "encryption": {"none"}, "flow": {"xtls-rprx-vision"}, "security": {"reality"},
		"sni": {p.Reality.ServerName}, "pbk": {p.PublicKey}, "sid": {p.ShortID}, "fp": {"chrome"},
	}
	b.add(Profile{
		Service: model.Reality, Name: name, Kind: KindLink, Text: share("vless", b.user.Credentials.UUID, h.Address, p.Port, q, name),
		singBox: map[string]any{
			"type": "vless", "server": h.Address, "server_port": p.Port, "uuid": b.user.Credentials.UUID, "flow": "xtls-rprx-vision",
			"tls": map[string]any{
				"enabled": true, "server_name": p.Reality.ServerName, "utls": map[string]any{"enabled": true, "fingerprint": "chrome"},
				"reality": map[string]any{"enabled": true, "public_key": p.PublicKey, "short_id": p.ShortID},
			},
		},
		clash: map[string]any{
			"type": "vless", "server": h.Address, "port": p.Port, "uuid": b.user.Credentials.UUID, "flow": "xtls-rprx-vision", "udp": true,
			"network": "tcp", "tls": true, "servername": p.Reality.ServerName, "client-fingerprint": "chrome",
			"reality-opts": map[string]any{"public-key": p.PublicKey, "short-id": p.ShortID, "support-x25519mlkem768": true},
		},
	})
}

func (b *builder) xhttp(h Host, p Port) {
	name := b.title(model.XHTTP, "VLESS XHTTP", h.Label, false)
	q := url.Values{
		"type": {"xhttp"}, "encryption": {"none"}, "security": {"reality"}, "path": {p.Path}, "mode": {"auto"},
		"sni": {p.Reality.ServerName}, "pbk": {p.PublicKey}, "sid": {p.ShortID}, "fp": {"chrome"},
	}
	b.add(Profile{
		Service: model.XHTTP, Name: name, Kind: KindLink, Text: share("vless", b.user.Credentials.UUID, h.Address, p.Port, q, name),
		clash: map[string]any{
			"type": "vless", "server": h.Address, "port": p.Port, "uuid": b.user.Credentials.UUID, "udp": true, "network": "xhttp",
			"tls": true, "alpn": []string{"h2"}, "servername": p.Reality.ServerName, "client-fingerprint": "chrome", "encryption": "",
			"reality-opts": map[string]any{"public-key": p.PublicKey, "short-id": p.ShortID, "support-x25519mlkem768": true}, "xhttp-opts": map[string]any{"path": p.Path},
		},
	})
}

func (b *builder) xhttpHidden(h Hidden) {
	name := b.title(model.XHTTP, "VLESS XHTTP", h.Label, true)
	q := url.Values{
		"type": {"xhttp"}, "encryption": {h.Encryption}, "security": {"tls"}, "path": {h.Path}, "mode": {"auto"},
		"host": {h.Domain}, "sni": {h.Domain}, "fp": {"chrome"}, "alpn": {"h2"},
	}
	b.add(Profile{
		Service: model.XHTTP, Name: name, Kind: KindLink, Text: share("vless", b.user.Credentials.UUID, h.Domain, h.Port, q, name),
		clash: map[string]any{
			"type": "vless", "server": h.Domain, "port": h.Port, "uuid": b.user.Credentials.UUID, "udp": true, "network": "xhttp",
			"tls": true, "alpn": []string{"h2"}, "servername": h.Domain, "client-fingerprint": "chrome", "encryption": h.Encryption,
			"xhttp-opts": map[string]any{"path": h.Path, "host": h.Domain},
		},
	})
}

func (b *builder) trojan(h Host, p Port) {
	name := b.title(model.Trojan, "Trojan", h.Label, false)
	q := url.Values{"type": {"tcp"}, "security": {"tls"}, "sni": {p.TLS.ServerName}, "fp": {"chrome"}, "alpn": {"h2,http/1.1"}}
	if p.Pin != "" {
		q.Set("pcs", p.Pin)
	}
	b.add(Profile{
		Service: model.Trojan, Name: name, Kind: KindLink, Text: share("trojan", b.user.Credentials.Password, h.Address, p.Port, q, name),
		singBox: map[string]any{
			"type": "trojan", "server": h.Address, "server_port": p.Port, "password": b.user.Credentials.Password,
			"tls": p.singBox("h2", "http/1.1"),
		},
		clash: p.clash(map[string]any{
			"type": "trojan", "server": h.Address, "port": p.Port, "password": b.user.Credentials.Password, "udp": true,
			"alpn": []string{"h2", "http/1.1"}, "client-fingerprint": "chrome",
		}),
	})
}

func (b *builder) trojanHidden(h Hidden) {
	name := b.title(model.Trojan, "Trojan", h.Label, true)
	q := url.Values{
		"type": {"ws"}, "security": {"tls"}, "path": {h.Path}, "host": {h.Domain}, "sni": {h.Domain}, "fp": {"chrome"}, "alpn": {"http/1.1"},
	}
	b.add(Profile{
		Service: model.Trojan, Name: name, Kind: KindLink, Text: share("trojan", b.user.Credentials.Password, h.Domain, h.Port, q, name),
		singBox: map[string]any{
			"type": "trojan", "server": h.Domain, "server_port": h.Port, "password": b.user.Credentials.Password,
			"tls":       TLS{ServerName: h.Domain}.singBox("http/1.1"),
			"transport": map[string]any{"type": "ws", "path": h.Path, "headers": map[string]any{"Host": h.Domain}},
		},
		clash: map[string]any{
			"type": "trojan", "server": h.Domain, "port": h.Port, "password": b.user.Credentials.Password, "udp": true, "sni": h.Domain,
			"client-fingerprint": "chrome", "network": "ws", "ws-opts": map[string]any{"path": h.Path, "headers": map[string]any{"Host": h.Domain}},
		},
	})
}

func (b *builder) hysteria2(h Host, p Port) {
	name := b.title(model.Hysteria2, "Hysteria 2", h.Label, false)
	q := url.Values{"sni": {p.TLS.ServerName}, "obfs": {"salamander"}, "obfs-password": {p.Obfuscation}}
	if p.Pin != "" {
		q.Set("pinSHA256", p.Pin)
	}
	tls := p.singBox("h3")
	delete(tls, "utls")
	b.add(Profile{
		Service: model.Hysteria2, Name: name, Kind: KindLink, Text: share("hysteria2", b.user.Credentials.Password, h.Address, p.Port, q, name),
		singBox: map[string]any{
			"type": "hysteria2", "server": h.Address, "server_port": p.Port, "password": b.user.Credentials.Password, "tls": tls,
			"obfs": map[string]any{"type": "salamander", "password": p.Obfuscation},
		},
		clash: p.clash(map[string]any{
			"type": "hysteria2", "server": h.Address, "port": p.Port, "password": b.user.Credentials.Password,
			"alpn": []string{"h3"}, "obfs": "salamander", "obfs-password": p.Obfuscation,
		}),
	})
}

func (b *builder) amnezia() {
	p := b.server.AmneziaWG
	if p == nil {
		return
	}
	for _, h := range b.server.Hosts {
		name := b.title(model.AmneziaWG, "AmneziaWG", h.Label, false)
		endpoint := net.JoinHostPort(h.Address, strconv.Itoa(int(h.port(p.Port))))
		o := p.Obfuscation
		b.add(Profile{
			Service: model.AmneziaWG, Name: name, Kind: KindFile, FileName: "wg-" + fileLabel(h) + ".conf",
			Text: p.ClientConfig(b.peer, b.user.Credentials.AWGPrivateKey, endpoint),
			clash: map[string]any{
				"type": "wireguard", "server": h.Address, "port": h.port(p.Port), "ip": b.peer.Address4.String(), "ipv6": b.peer.Address6.String(),
				"private-key": b.user.Credentials.AWGPrivateKey, "public-key": p.PublicKey(), "udp": true, "mtu": awg.MTU,
				"allowed-ips": []string{"0.0.0.0/0", "::/0"},
				"amnezia-wg-option": map[string]any{
					"jc": o.Jc, "jmin": o.Jmin, "jmax": o.Jmax, "s1": o.S1, "s2": o.S2, "h1": o.H1, "h2": o.H2, "h3": o.H3, "h4": o.H4,
				},
			},
		})
	}
}

func fileLabel(h Host) string {
	i := strings.LastIndexByte(h.Label, ' ')
	if n := h.Label[i+1:]; n != "" && !strings.ContainsFunc(n, func(r rune) bool { return r < '0' || r > '9' }) {
		return n
	}
	return "0"
}

func (b *builder) openConnect(h Host, p Port) {
	address := "https://" + net.JoinHostPort(h.Address, strconv.Itoa(int(p.Port)))
	if p.Path != "" {
		address += "/?" + p.Path
	}
	b.add(Profile{
		Service: model.OpenConnect, Name: b.title(model.OpenConnect, "OpenConnect", h.Label, false), Kind: KindLogin, Text: address,
		Address: address, Username: b.user.Alias, Password: b.user.Credentials.Password,
	})
}

// borrowedSite marks a secret that carries the name of a site behind the key.
const borrowedSite = 0xee

func (b *builder) telegram(h Host, p Port) {
	t := b.server.Telegram
	secret := append(append([]byte{borrowedSite}, t.Key...), t.Site...)
	// The app wants this order and plain values.
	link := "tg://proxy?server=" + url.QueryEscape(h.Address) + "&port=" + strconv.Itoa(int(p.Port)) + "&secret=" + hex.EncodeToString(secret)
	b.add(Profile{Service: model.Telegram, Name: b.title(model.Telegram, "Telegram", h.Label, false), Kind: KindLink, Text: link})
}

func (b *builder) openVPN() {
	if b.server.OpenVPNConfig == nil {
		return
	}
	for _, network := range []string{"udp", "tcp"} {
		port := b.server.OpenVPN[network]
		if port == 0 {
			continue
		}
		for _, h := range b.server.Hosts {
			b.add(Profile{
				Service: model.OpenVPN, Name: b.title(model.OpenVPN, "OpenVPN", h.Label, false, strings.ToUpper(network)), Kind: KindFile,
				FileName: "vpn-" + network + "-" + fileLabel(h) + ".ovpn", Text: b.server.OpenVPNConfig(network, h.Address, h.port(port)),
			})
		}
	}
}

func (b *builder) dns() {
	d := b.server.DNS
	if d == nil {
		return
	}
	add := func(number string, transport slipnet.Transport, domain, key string) {
		if domain == "" {
			return
		}
		name := b.title(model.DNS, "DNS", "", false, number)
		p := slipnet.Profile{
			Transport: transport, Name: name, Domain: domain, PublicKey: key, Resolvers: d.Resolvers,
			Username: b.user.Alias, Password: b.user.Credentials.Password,
		}
		b.add(Profile{Service: model.DNS, Name: name, Kind: KindLink, Text: p.URI()})
	}
	add("1", slipnet.VayDNS, d.VayDNSDomain, d.VayDNSKey)
	add("2", slipnet.DNSTT, d.DNSTTDomain, d.DNSTTKey)
}

func (t TLS) singBox(alpn ...string) map[string]any {
	tls := map[string]any{
		"enabled": true, "server_name": t.ServerName, "alpn": alpn, "utls": map[string]any{"enabled": true, "fingerprint": "chrome"},
	}
	if t.Pin != "" {
		tls["certificate"] = strings.Split(strings.TrimSpace(t.Certificate), "\n")
	}
	return tls
}

func (t TLS) clash(proxy map[string]any) map[string]any {
	proxy["sni"] = t.ServerName
	if t.Pin != "" {
		proxy["fingerprint"] = t.Pin
	}
	return proxy
}

// Base64 returns the subscription that most apps understand: all share links, one in each line.
func Base64(profiles []Profile) string {
	var lines []string
	for _, p := range profiles {
		if p.Kind == KindLink && p.Service != model.DNS && p.Service != model.Telegram {
			lines = append(lines, p.Text)
		}
	}
	return base64.StdEncoding.EncodeToString([]byte(strings.Join(lines, "\n")))
}

// tested returns the profiles that have a form for one of the self-switching apps.
func tested(profiles []Profile, form func(Profile) map[string]any, nameKey string) (list []map[string]any, names []string) {
	for _, p := range profiles {
		entry := form(p)
		if entry == nil {
			continue
		}
		copied := map[string]any{nameKey: p.Name}
		for k, v := range entry {
			copied[k] = v
		}
		list = append(list, copied)
		names = append(names, p.Name)
	}
	return list, slices.Clip(names)
}
