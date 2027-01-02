package core

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/netip"
	"slices"

	"github.com/GehirnInc/crypt/sha256_crypt"

	"github.com/kazempour-dev/rozaneh/internal/agent"
	"github.com/kazempour-dev/rozaneh/internal/certs"
	"github.com/kazempour-dev/rozaneh/internal/distro"
	"github.com/kazempour-dev/rozaneh/internal/dnspath"
	"github.com/kazempour-dev/rozaneh/internal/driver"
	"github.com/kazempour-dev/rozaneh/internal/driver/awg"
	"github.com/kazempour-dev/rozaneh/internal/driver/dns"
	"github.com/kazempour-dev/rozaneh/internal/driver/mtproto"
	"github.com/kazempour-dev/rozaneh/internal/driver/ocserv"
	"github.com/kazempour-dev/rozaneh/internal/driver/openvpn"
	"github.com/kazempour-dev/rozaneh/internal/driver/tunnel"
	"github.com/kazempour-dev/rozaneh/internal/driver/xray"
	"github.com/kazempour-dev/rozaneh/internal/model"
	proxy "github.com/kazempour-dev/rozaneh/internal/mtproto"
	"github.com/kazempour-dev/rozaneh/internal/relay"
	"github.com/kazempour-dev/rozaneh/internal/secret"
)

func unitsOf(id model.ServiceID) []string {
	switch id {
	case model.AmneziaWG:
		return []string{awg.UnitName}
	case model.OpenConnect:
		return []string{ocserv.UnitName}
	case model.OpenVPN:
		return []string{openvpn.Params{Protocol: "udp"}.UnitName(), openvpn.Params{Protocol: "tcp"}.UnitName()}
	case model.Telegram:
		return []string{mtproto.UnitName}
	case model.DNS:
		return []string{dns.RouterUnit, dns.ProxyUnit, dns.VayDNSUnit}
	}
	return []string{xray.UnitName}
}

// panelPorts are open from the first minute. Port 80 answers the certificate authority.
func (c *Core) panelPorts() []driver.Endpoint {
	return []driver.Endpoint{endpoint("tcp", c.Config.Listen), endpoint("tcp", 80)}
}

type usersWith map[model.ServiceID][]model.User

// desired computes the complete wanted state, and a signature of the users in it.
func (c *Core) desired(ctx context.Context, s State) (agent.Desired, string, error) {
	all, err := c.Store.Users(ctx)
	if err != nil {
		return agent.Desired{}, "", err
	}
	bundles, err := c.bundles(ctx)
	if err != nil {
		return agent.Desired{}, "", err
	}
	edges, err := c.Edges(ctx)
	if err != nil {
		return agent.Desired{}, "", err
	}
	live := c.liveUsers(all)
	users := usersWith{}
	for _, u := range live {
		for _, service := range model.Catalogue {
			if u.Offers(bundles[u.BundleID], service.ID) {
				users[service.ID] = append(users[service.ID], u)
			}
		}
	}
	d := agent.Desired{OpenPorts: c.panelPorts(), NoTorrents: !s.Settings.Torrents, Filter: s.Settings.Filter}
	d.Xray = s.xray(live, users, edges)
	if s.open(model.AmneziaWG) {
		if d.AmneziaWG, err = s.amnezia(users[model.AmneziaWG]); err != nil {
			return d, "", err
		}
	}
	if s.open(model.OpenConnect) {
		d.OpenConnect = c.openConnect(s, users[model.OpenConnect])
	}
	if s.open(model.OpenVPN) {
		d.OpenVPN = s.openVPN(users[model.OpenVPN])
	}
	if s.open(model.Telegram) {
		d.Telegram = s.telegram(users[model.Telegram])
	}
	if s.dnsOn() {
		if d.DNS, err = s.dns(users[model.DNS], edges); err != nil {
			return d, "", err
		}
	}
	if len(s.domains(edges)) > 0 {
		for _, r := range relayedServices {
			if r.hidden && s.behind(r) {
				d.CDNPorts = append(d.CDNPorts, s.port(r.port))
			}
		}
		// Without a domain of this server, only the tunnels lead to these ports.
		if s.Hidden != nil {
			d.CDNRanges = s.Hidden.Ranges
			d.OpenPorts = append(d.OpenPorts, endpoint("tcp", s.port(PortPageHidden)))
		}
	}
	if len(edges) > 0 {
		d.OpenPorts = append(d.OpenPorts, endpoint("tcp", s.port(PortControl)))
		d.Ingress = s.ingress(edges)
		for _, e := range edges {
			d.Tunnels = append(d.Tunnels, e.tunnels(s, false)...)
		}
	}
	return d, signature(live), nil
}

func (s *State) reality(shortID string) xray.RealityKeys {
	return xray.RealityKeys{Target: s.Settings.RealityTarget, PrivateKey: s.Reality.Private, ShortID: shortID}
}

// domains lists the domains behind a CDN that end at this server, with its own first.
func (s *State) domains(edges []Edge) []Hidden {
	var list []Hidden
	if s.Hidden != nil {
		list = append(list, *s.Hidden)
	}
	for _, e := range edges {
		if e.Hidden != nil {
			list = append(list, *e.Hidden)
		}
	}
	return list
}

func (s *State) xray(live []model.User, users usersWith, edges []Edge) *xray.Params {
	p := xray.Params{APIPort: s.Local.API, FallbackPort: s.Local.Fallback, Filter: s.Settings.Filter}
	identity, _ := s.identity()
	certificate := xray.Certificate{Chain: identity.Chain, Key: identity.Key}
	tags := map[model.ServiceID][]string{}
	add := func(id model.ServiceID, tag string) { tags[id] = append(tags[id], tag) }
	if s.open(model.Reality) {
		p.Reality = &xray.Reality{Port: s.port(PortReality), RealityKeys: s.reality(s.Reality.ShortID)}
		add(model.Reality, xray.TagReality)
	}
	if s.open(model.XHTTP) {
		p.XHTTP = &xray.XHTTP{Port: s.port(PortXHTTP), Path: s.Paths[PortXHTTP], RealityKeys: s.reality(s.Reality.ShortIDXHTTP)}
		add(model.XHTTP, xray.TagXHTTP)
	}
	if s.open(model.Trojan) {
		p.Trojan = &xray.TLS{Port: s.port(PortTrojan), Certificate: certificate}
		add(model.Trojan, xray.TagTrojan)
	}
	if s.open(model.Hysteria2) {
		p.Hysteria2 = &xray.Hy2{Port: s.port(PortHysteria2), Obfuscation: s.Obfuscation, Certificate: certificate}
		add(model.Hysteria2, xray.TagHysteria2)
	}
	if s.open(model.Shadowsocks) {
		p.Shadowsocks = &xray.SS{Port: s.port(PortShadowsocks), Cipher: xray.AES128, Key: s.ShadowsocksKey}
		add(model.Shadowsocks, xray.TagShadowsocks)
	}
	p.Own = s.ownParams(certificate)
	if domains := s.domains(edges); len(domains) > 0 {
		behind := make([]xray.Certificate, len(domains))
		for i, h := range domains {
			behind[i] = xray.Certificate{Chain: h.Certificate.Chain, Key: h.Certificate.Key}
		}
		if s.on(model.XHTTP) {
			p.XHTTPHidden = &xray.Hidden{Port: s.port(PortXHTTPHidden), Path: s.Paths[PortXHTTPHidden], Certificates: behind, Decryption: s.Decryption}
			add(model.XHTTP, xray.TagXHTTPHidden)
		}
		if s.on(model.Trojan) {
			p.TrojanHidden = &xray.Hidden{Port: s.port(PortTrojanHidden), Path: s.Paths[PortTrojanHidden], Certificates: behind}
			add(model.Trojan, xray.TagTrojanWS)
		}
	}
	if len(tags) == 0 && len(p.Own) == 0 {
		return nil
	}
	allowed := map[string][]string{}
	for _, o := range p.Own {
		for _, u := range live {
			allowed[u.Alias] = append(allowed[u.Alias], o.Tag())
		}
	}
	for id, list := range tags {
		for _, u := range users[id] {
			allowed[u.Alias] = append(allowed[u.Alias], list...)
		}
	}
	p.Users = []xray.User{}
	for _, u := range live {
		if tags := allowed[u.Alias]; len(tags) > 0 {
			p.Users = append(p.Users, xray.User{Alias: u.Alias, UUID: u.Credentials.UUID, Password: u.Credentials.Password, Tags: tags})
		}
	}
	return &p
}

func (s *State) peer(u model.User) (awg.Peer, error) {
	v4, v6, err := s.Networks.AmneziaWG.Host(u.Slot)
	return awg.Peer{Alias: u.Alias, PublicKey: u.Credentials.AWGPublicKey, Address4: v4, Address6: v6}, err
}

func (s *State) amnezia(users []model.User) (*awg.Params, error) {
	p := awg.Params{Port: s.port(PortAmneziaWG), PrivateKey: s.AWGKey, Obfuscation: s.AWGObfuscation, Network: s.Networks.AmneziaWG, Peers: []awg.Peer{}}
	for _, u := range users {
		peer, err := s.peer(u)
		if err != nil {
			return nil, err
		}
		p.Peers = append(p.Peers, peer)
	}
	return &p, nil
}

func (c *Core) openConnect(s State, users []model.User) *ocserv.Params {
	identity, _ := s.identity()
	p := ocserv.Params{
		Port: s.port(PortOpenConnect), Chain: identity.Chain, Key: identity.Key, Network: s.Networks.OpenConnect,
		Camouflage: s.camouflage(), Users: []ocserv.User{},
	}
	for _, u := range users {
		p.Users = append(p.Users, ocserv.User{Alias: u.Alias, Hash: c.crypt(u)})
	}
	return &p
}

// crypt hashes a password in the form that ocserv reads. The salt follows from
// the password's own hash, so that the file changes only with its users.
func (c *Core) crypt(u model.User) string {
	if hash, ok := c.hashes.Load(u.Credentials.Password); ok {
		return hash.(string)
	}
	salt := "$5$rounds=5000$" + secret.Hash(u.Alias + u.Credentials.Password)[:16]
	hash, err := sha256_crypt.New().Generate([]byte(u.Credentials.Password), []byte(salt))
	if err != nil {
		panic(err)
	}
	c.hashes.Store(u.Credentials.Password, hash)
	return hash
}

// camouflage returns the secret when the ocserv of this system knows the option.
func (s *State) camouflage() string {
	if name, err := distro.Codename(); err != nil || !slices.Contains([]string{"noble", "resolute"}, name) {
		return ""
	}
	return s.Camouflage
}

func (s *State) openVPN(users []model.User) []openvpn.Params {
	accounts := []openvpn.User{}
	for _, u := range users {
		accounts = append(accounts, openvpn.User{Alias: u.Alias, Hash: openvpn.Hash(u.Credentials.Password)})
	}
	server := func(protocol string, port uint16, network driver.Network) openvpn.Params {
		return openvpn.Params{
			Protocol: protocol, Port: port, CA: s.OpenVPNAuthority.Chain, Chain: s.OpenVPNPair.Chain, Key: s.OpenVPNPair.Key,
			CryptKey: s.OpenVPNCrypt, Network: network, Users: accounts,
		}
	}
	return []openvpn.Params{
		server("udp", s.port(PortOpenVPNUDP), s.Networks.OpenVPNUDP),
		server("tcp", s.port(PortOpenVPNTCP), s.Networks.OpenVPNTCP),
	}
}

func (s *State) telegram(users []model.User) *mtproto.Params {
	p := mtproto.Params{Port: s.port(PortTelegram), Site: s.Settings.RealityTarget, Users: []proxy.User{}}
	for _, u := range users {
		p.Users = append(p.Users, proxy.User{Name: u.Alias, Secret: hex.EncodeToString(telegramKey(u))})
	}
	return &p
}

// telegramKey follows from the password, so that a new link also ends the old proxy.
func telegramKey(u model.User) []byte {
	sum := sha256.Sum256([]byte("telegram" + u.Credentials.Password))
	return sum[:proxy.SecretSize]
}

func (s *State) dns(users []model.User, edges []Edge) (*dns.Params, error) {
	listen, err := publicInterfaces(s.Networks)
	if err != nil {
		return nil, err
	}
	p := dns.Params{
		Listen: listen, ProxyPort: s.Local.DNSProxy,
		Proxy:  dnspath.ProxyConfig{Shutdown: s.Shutdown, BytesPerSecond: s.Settings.ShutdownRate, Users: []dnspath.ProxyUser{}},
		VayDNS: &dns.Tunnel{Port: s.Local.VayDNS, PrivateKey: s.VayDNS.Private},
		DNSTT:  &dns.Tunnel{Port: s.Local.DNSTT, PrivateKey: s.DNSTT.Private, Domains: []string{s.DNSDomains[0].DNSTT}},
	}
	for _, d := range s.DNSDomains {
		p.VayDNS.Domains = append(p.VayDNS.Domains, d.VayDNS)
	}
	for _, u := range users {
		p.Proxy.Users = append(p.Proxy.Users, dnspath.ProxyUser{Name: u.Alias, Hash: dnspath.HashPassword(u.Credentials.Password)})
	}
	if len(edges) > 0 {
		p.Proxy.Ingress = driver.Local(s.Local.Ingress)
	}
	for _, e := range edges {
		if t, ok := e.Tunnels[tunnel.DNS]; ok {
			p.Proxy.Users = append(p.Proxy.Users, dnspath.ProxyUser{Name: e.Alias, Hash: dnspath.HashPassword(t.Secret), Edge: true})
		}
	}
	return &p, nil
}

// publicInterfaces lists the own addresses that can receive DNS queries. The
// stub resolver of the system keeps its loopback address.
func publicInterfaces(own networks) ([]netip.Addr, error) {
	addresses, err := net.InterfaceAddrs()
	if err != nil {
		return nil, err
	}
	var list []netip.Addr
	for _, a := range addresses {
		prefix, err := netip.ParsePrefix(a.String())
		if err != nil {
			continue
		}
		addr := prefix.Addr()
		if addr.IsLoopback() || addr.IsLinkLocalUnicast() || own.contain(addr) {
			continue
		}
		list = append(list, addr)
	}
	return list, nil
}

func (n networks) contain(a netip.Addr) bool {
	for _, x := range []driver.Network{n.AmneziaWG, n.OpenConnect, n.OpenVPNUDP, n.OpenVPNTCP} {
		if x.V4.Contains(a) || x.V6.Contains(a) {
			return true
		}
	}
	return false
}

// relayed is a service that edges offer under their own address.
type relayed struct {
	number uint16
	// service is empty for the personal pages.
	service model.ServiceID
	network string
	port    PortName
	// hidden services are reached through a CDN only.
	hidden bool
	// own belongs to a configuration that the owner has put together.
	own bool
}

var relayedServices = []relayed{
	{number: relay.FirstService, service: model.Reality, network: "tcp", port: PortReality},
	{number: relay.FirstService + 1, service: model.XHTTP, network: "tcp", port: PortXHTTP},
	{number: relay.FirstService + 2, service: model.Trojan, network: "tcp", port: PortTrojan},
	{number: relay.FirstService + 3, service: model.Hysteria2, network: "udp", port: PortHysteria2},
	{number: relay.FirstService + 4, service: model.AmneziaWG, network: "udp", port: PortAmneziaWG},
	{number: relay.FirstService + 5, service: model.OpenConnect, network: "tcp", port: PortOpenConnect},
	{number: relay.FirstService + 6, service: model.OpenConnect, network: "udp", port: PortOpenConnect},
	{number: relay.FirstService + 7, service: model.OpenVPN, network: "udp", port: PortOpenVPNUDP},
	{number: relay.FirstService + 8, service: model.OpenVPN, network: "tcp", port: PortOpenVPNTCP},
	{number: relay.FirstService + 9, service: model.XHTTP, network: "tcp", port: PortXHTTPHidden, hidden: true},
	{number: relay.FirstService + 10, service: model.Trojan, network: "tcp", port: PortTrojanHidden, hidden: true},
	{number: relay.FirstService + 11, network: "tcp", port: PortPageHidden, hidden: true},
	{number: relay.FirstService + 12, service: model.Shadowsocks, network: "tcp", port: PortShadowsocks},
	{number: relay.FirstService + 13, service: model.Shadowsocks, network: "udp", port: PortShadowsocks},
	{number: relay.FirstService + 14, service: model.Telegram, network: "tcp", port: PortTelegram},
}

// behind reports whether a service runs for the domains behind a CDN.
func (s *State) behind(r relayed) bool { return r.service == "" || s.on(r.service) }

func (s *State) ingress(edges []Edge) *relay.IngressConfig {
	c := relay.IngressConfig{
		Listen:  driver.Local(s.Local.Ingress),
		Targets: map[uint16]relay.Target{relay.ServiceControl: {Network: "tcp", Address: driver.Local(s.port(PortControl))}},
	}
	hidden := false
	for _, e := range edges {
		c.Tokens = append(c.Tokens, e.Token)
		hidden = hidden || e.Hidden != nil
	}
	for _, r := range s.relayed() {
		if (r.hidden && hidden && s.behind(r)) || (!r.hidden && s.opens(r)) {
			c.Targets[r.number] = relay.Target{Network: r.network, Address: driver.Local(s.port(r.port))}
		}
	}
	return &c
}

func (c *Core) bundles(ctx context.Context) (map[string]model.Bundle, error) {
	list, err := c.Store.Bundles(ctx)
	bundles := make(map[string]model.Bundle, len(list))
	for _, b := range list {
		bundles[b.ID] = b
	}
	return bundles, err
}

// identityFor turns a pair into the form of the tunnels.
func identityFor(p certs.Pair) tunnel.Identity {
	return tunnel.Identity{Certificate: p.Chain, Key: p.Key}
}

func base64Key(hexadecimal string) string {
	raw, _ := hex.DecodeString(hexadecimal)
	return base64.StdEncoding.EncodeToString(raw)
}

func encode(v any) json.RawMessage {
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return raw
}

// Units names the units of all services.
func Units() []string {
	units := []string{}
	for _, s := range model.Catalogue {
		units = append(units, unitsOf(s.ID)...)
	}
	return units
}
