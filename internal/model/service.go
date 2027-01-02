// Package model holds the concepts of Rozaneh: services, bundles, users and
// their limits. It has no I/O and knows nothing about HTTP, SQL or systemd.
package model

import "slices"

// ServiceID names a service as the administrator and users see it.
type ServiceID string

// The services of this release.
const (
	Reality     ServiceID = "reality"
	XHTTP       ServiceID = "xhttp"
	Trojan      ServiceID = "trojan"
	Hysteria2   ServiceID = "hysteria2"
	AmneziaWG   ServiceID = "amneziawg"
	OpenConnect ServiceID = "openconnect"
	Shadowsocks ServiceID = "shadowsocks"
	OpenVPN     ServiceID = "openvpn"
	Telegram    ServiceID = "telegram"
	DNS         ServiceID = "dns"
)

// Resistance is an editorial judgement of how hard a service is to block.
type Resistance string

// The three levels shown to people.
const (
	High   Resistance = "high"
	Medium Resistance = "medium"
	Low    Resistance = "low"
)

// Service describes one service of the catalogue.
type Service struct {
	ID         ServiceID
	Name       string
	Resistance Resistance
	// Hideable services can run behind a CDN, so that the server's address stays unknown.
	Hideable bool
	// NeedsDomain is true when the service cannot work without a domain name.
	NeedsDomain bool
	// OnByDefault services start with the first setup.
	OnByDefault bool
}

// Catalogue lists all services, from most to least resistant.
var Catalogue = []Service{
	{ID: Reality, Name: "VLESS REALITY", Resistance: High, OnByDefault: true},
	{ID: XHTTP, Name: "VLESS XHTTP", Resistance: High, Hideable: true, OnByDefault: true},
	{ID: Trojan, Name: "Trojan", Resistance: High, Hideable: true, OnByDefault: true},
	{ID: Hysteria2, Name: "Hysteria 2", Resistance: Medium, OnByDefault: true},
	{ID: AmneziaWG, Name: "AmneziaWG", Resistance: Medium, OnByDefault: true},
	{ID: Telegram, Name: "Telegram", Resistance: Medium, OnByDefault: true},
	{ID: OpenConnect, Name: "OpenConnect", Resistance: Medium},
	{ID: Shadowsocks, Name: "Shadowsocks", Resistance: Low},
	{ID: OpenVPN, Name: "OpenVPN", Resistance: Low},
	{ID: DNS, Name: "DNS", Resistance: High, NeedsDomain: true},
}

// FindService returns the catalogue entry of id.
func FindService(id ServiceID) (Service, bool) {
	i := slices.IndexFunc(Catalogue, func(s Service) bool { return s.ID == id })
	if i < 0 {
		return Service{}, false
	}
	return Catalogue[i], true
}

// Bundle is a named set of services that suits one purpose.
type Bundle struct {
	ID       string      `json:"id"`
	Name     string      `json:"name"`
	Builtin  bool        `json:"builtin"`
	All      bool        `json:"all"`
	Services []ServiceID `json:"services"`
}

// Includes reports whether the bundle offers the service.
func (b Bundle) Includes(id ServiceID) bool {
	return b.All || slices.Contains(b.Services, id)
}

// BuiltinBundles are present in every installation. Their names are translated
// in the panel; administrators can change what they contain.
func BuiltinBundles() []Bundle {
	return []Bundle{
		{ID: "everyday", Name: "everyday", Builtin: true, Services: []ServiceID{Reality, XHTTP, Trojan, AmneziaWG, Telegram, DNS}},
		{ID: "calls", Name: "calls", Builtin: true, Services: []ServiceID{Hysteria2, AmneziaWG, Reality, Telegram}},
		{ID: "hard", Name: "hard", Builtin: true, Services: []ServiceID{Reality, XHTTP, Trojan, Telegram, DNS}},
		{ID: "everything", Name: "everything", Builtin: true, All: true},
	}
}
