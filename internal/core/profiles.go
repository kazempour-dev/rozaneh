package core

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/kazempour-dev/rozaneh/internal/driver/awg"
	"github.com/kazempour-dev/rozaneh/internal/driver/xray"
	"github.com/kazempour-dev/rozaneh/internal/links"
	"github.com/kazempour-dev/rozaneh/internal/model"
	"github.com/kazempour-dev/rozaneh/internal/store"
)

// Profiles returns all ways for a user to connect.
func (c *Core) Profiles(ctx context.Context, u model.User) ([]links.Profile, error) {
	s := c.State()
	s.resolvers, s.now = c.resolvers(), c.now()
	if !s.Ready {
		return nil, nil
	}
	bundles, err := c.bundles(ctx)
	if err != nil {
		return nil, err
	}
	edges, err := c.Edges(ctx)
	if err != nil {
		return nil, err
	}
	server, err := s.links(u, edges)
	if err != nil {
		return nil, err
	}
	offers := func(id model.ServiceID) bool { return u.Offers(bundles[u.BundleID], id) }
	if s.open(model.OpenVPN) && offers(model.OpenVPN) {
		key, err := c.cryptKey(ctx, s, u)
		if err == nil {
			server.OpenVPNConfig = s.openVPNConfig(u, key)
		} else if !errors.Is(err, exec.ErrNotFound) {
			return nil, err
		}
	}
	peer, err := s.peer(u)
	if err != nil {
		return nil, err
	}
	if s.Settings.DirectLinks || u.Direct || !slices.ContainsFunc(edges, Edge.Worked) {
		return links.Build(server, u, peer, offers), nil
	}
	relayed := server
	relayed.Hosts = slices.DeleteFunc(slices.Clone(server.Hosts), func(h links.Host) bool { return h.Label == directLabel })
	if profiles := links.Build(relayed, u, peer, offers); slices.ContainsFunc(profiles, fast) {
		return profiles, nil
	}
	// Nothing that this user may use passes the servers in Iran. A direct link is better than none.
	return links.Build(server, u, peer, offers), nil
}

// directLabel marks the links straight to this server, once there is another way.
const directLabel = "Direct"

// fast reports whether a way carries everything at full speed: not the path for emergencies, and not the proxy of a single app.
func fast(p links.Profile) bool { return p.Service != model.DNS && p.Service != model.Telegram }

func edgeLabel(i int) string { return "Iran " + strconv.Itoa(i+1) }

// hidden lists the domains that lead to a service through a CDN.
func (s *State) hidden(edges []Edge, name PortName) []links.Hidden {
	var list []links.Hidden
	if h := s.Hidden; h != nil {
		list = append(list, links.Hidden{Domain: h.Domain, Port: s.port(name), Path: s.Paths[name]})
	}
	for _, i := range s.healthy(edges) {
		e := edges[i]
		if e.behindCDN() {
			list = append(list, links.Hidden{Label: edgeLabel(i), Domain: e.Hidden.Domain, Port: e.port(s, name), Path: s.Paths[name]})
		}
	}
	return list
}

// healthy returns the places of the edges in the list, those with a fast living tunnel first.
func (s *State) healthy(edges []Edge) []int {
	order := make([]int, len(edges))
	for i := range order {
		order[i] = i
	}
	rank := func(i int) int {
		if edges[i].Carries(s.now) {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(order, func(x, y int) int { return rank(x) - rank(y) })
	return order
}

func (s *State) hosts(edges []Edge) []links.Host {
	var hosts []links.Host
	for _, i := range s.healthy(edges) {
		e := edges[i]
		if !e.HiddenOnly {
			hosts = append(hosts, links.Host{Label: edgeLabel(i), Address: e.Address.String(), Moved: e.Moved})
		}
	}
	direct := links.Host{Address: s.Address.String()}
	if len(edges) > 0 {
		direct.Label = directLabel
	}
	return append(hosts, direct)
}

func (s *State) links(u model.User, edges []Edge) (links.Server, error) {
	target, _, err := net.SplitHostPort(s.Settings.RealityTarget)
	if err != nil {
		return links.Server{}, err
	}
	pair, name := s.identity()
	tls := links.TLS{ServerName: name}
	if !pair.Trusted {
		tls.Pin, tls.Certificate = pair.Fingerprint(), pair.Chain
	}
	reality := func(port PortName, short string) links.Port {
		return links.Port{Port: s.port(port), Path: s.Paths[port], Reality: links.Reality{ServerName: target, PublicKey: s.Reality.Public, ShortID: short}}
	}
	result := links.Server{
		Hosts: s.hosts(edges), Brand: s.Settings.Brand, Names: s.Settings.Names,
		Own: s.ownLinks(tls), OnlyOwn: s.Settings.Configs == ConfigsManual && len(s.own()) > 0,
	}
	if s.open(model.Reality) {
		result.Reality = reality(PortReality, s.Reality.ShortID)
	}
	if s.open(model.XHTTP) {
		result.XHTTP = reality(PortXHTTP, s.Reality.ShortIDXHTTP)
	}
	if s.open(model.Trojan) {
		result.Trojan = links.Port{Port: s.port(PortTrojan), TLS: tls}
	}
	if s.open(model.Hysteria2) {
		result.Hysteria2 = links.Port{Port: s.port(PortHysteria2), TLS: tls, Obfuscation: s.Obfuscation}
	}
	if s.open(model.Shadowsocks) {
		result.Shadowsocks = links.Shadowsocks{Port: s.port(PortShadowsocks), Cipher: xray.AES128, Key: s.ShadowsocksKey}
	}
	if s.on(model.XHTTP) {
		result.XHTTPHidden = s.hidden(edges, PortXHTTPHidden)
		for i := range result.XHTTPHidden {
			result.XHTTPHidden[i].Encryption = s.Encryption
		}
	}
	if s.on(model.Trojan) {
		result.TrojanHidden = s.hidden(edges, PortTrojanHidden)
	}
	if s.open(model.Telegram) {
		result.Telegram = links.Telegram{Port: s.port(PortTelegram), Key: telegramKey(u), Site: target}
	}
	if s.open(model.AmneziaWG) {
		result.AmneziaWG = &awg.Params{Port: s.port(PortAmneziaWG), PrivateKey: s.AWGKey, Obfuscation: s.AWGObfuscation, Network: s.Networks.AmneziaWG}
	}
	if s.open(model.OpenConnect) {
		result.OpenConnect = &links.Port{Port: s.port(PortOpenConnect), Path: s.camouflage(), TLS: tls}
	}
	if s.open(model.OpenVPN) {
		result.OpenVPN = map[string]uint16{"udp": s.port(PortOpenVPNUDP), "tcp": s.port(PortOpenVPNTCP)}
	}
	if s.dnsOn() {
		// Users are spread across the domains, so that a blocked one does not stop everybody.
		domain := s.DNSDomains[u.Slot%len(s.DNSDomains)]
		result.DNS = &links.DNS{
			VayDNSDomain: domain.VayDNS, VayDNSKey: s.VayDNS.Public, DNSTTDomain: s.DNSDomains[0].DNSTT, DNSTTKey: s.DNSTT.Public,
			Resolvers: parseResolvers(s.resolvers),
		}
	}
	return result, nil
}

func parseResolvers(list []string) []netip.AddrPort {
	var result []netip.AddrPort
	for _, r := range list {
		if a, err := netip.ParseAddrPort(r); err == nil {
			result = append(result, a)
		}
	}
	return result
}

func (s *State) openVPNConfig(u model.User, key string) func(network, address string, port uint16) string {
	servers := s.openVPN(nil)
	return func(network, address string, port uint16) string {
		for _, p := range servers {
			if p.Protocol == network {
				return p.ClientConfig(address, port, u.Alias, u.Credentials.Password, key)
			}
		}
		return ""
	}
}

func cryptKeyDocument(user string) string { return "openvpn." + user }

// cryptKey returns the user's own tls-crypt-v2 key. OpenVPN itself makes it.
func (c *Core) cryptKey(ctx context.Context, s State, u model.User) (string, error) {
	var key string
	err := c.Store.Get(ctx, cryptKeyDocument(u.ID), &key)
	if !errors.Is(err, store.ErrNotFound) {
		return key, err
	}
	program, err := exec.LookPath("openvpn")
	if err != nil {
		return "", exec.ErrNotFound
	}
	dir, err := os.MkdirTemp("", "key-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	server, client := filepath.Join(dir, "server"), filepath.Join(dir, "client")
	if err := os.WriteFile(server, []byte(s.OpenVPNCrypt), 0o600); err != nil {
		return "", err
	}
	if out, err := exec.CommandContext(ctx, program, "--tls-crypt-v2", server, "--genkey", "tls-crypt-v2-client", client).CombinedOutput(); err != nil {
		return "", errors.New("openvpn could not make a key: " + string(out))
	}
	raw, err := os.ReadFile(client)
	if err != nil {
		return "", err
	}
	key = string(raw)
	return key, c.Store.Put(ctx, cryptKeyDocument(u.ID), key)
}
