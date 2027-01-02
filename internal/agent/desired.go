// Package agent is the only part of Rozaneh that runs as root. It accepts one
// typed description of the wanted services, checks it, and makes it true.
package agent

import (
	"errors"
	"net/netip"
	"slices"

	"github.com/kazempour-dev/rozaneh/internal/driver"
	"github.com/kazempour-dev/rozaneh/internal/driver/awg"
	"github.com/kazempour-dev/rozaneh/internal/driver/dns"
	"github.com/kazempour-dev/rozaneh/internal/driver/mtproto"
	"github.com/kazempour-dev/rozaneh/internal/driver/ocserv"
	"github.com/kazempour-dev/rozaneh/internal/driver/openvpn"
	"github.com/kazempour-dev/rozaneh/internal/driver/tunnel"
	"github.com/kazempour-dev/rozaneh/internal/driver/xray"
	"github.com/kazempour-dev/rozaneh/internal/firewall"
	"github.com/kazempour-dev/rozaneh/internal/netrule"
	"github.com/kazempour-dev/rozaneh/internal/relay"
	"github.com/kazempour-dev/rozaneh/internal/unit"
)

// Desired is the complete wanted state of a server. A missing part is off.
type Desired struct {
	Xray        *xray.Params         `json:"xray,omitempty"`
	AmneziaWG   *awg.Params          `json:"amneziawg,omitempty"`
	OpenConnect *ocserv.Params       `json:"openconnect,omitempty"`
	OpenVPN     []openvpn.Params     `json:"openvpn,omitempty"`
	Telegram    *mtproto.Params      `json:"telegram,omitempty"`
	DNS         *dns.Params          `json:"dns,omitempty"`
	Ingress     *relay.IngressConfig `json:"ingress,omitempty"`
	Tunnels     []tunnel.Params      `json:"tunnels,omitempty"`
	CDNPorts    []uint16             `json:"cdnPorts,omitempty"`
	CDNRanges   []netip.Prefix       `json:"cdnRanges,omitempty"`
	// OpenPorts are public ports that belong to other parts of Rozaneh, such as the panel.
	OpenPorts []driver.Endpoint `json:"openPorts,omitempty"`
	// NoTorrents stops BitTorrent of all services, and Filter answers their DNS queries from a resolver that refuses names.
	NoTorrents bool           `json:"noTorrents,omitempty"`
	Filter     netrule.Filter `json:"filter,omitempty"`
}

// Names of the ingress service.
const (
	IngressUnit = "rozaneh-ingress"
	IngressUser = "rozaneh-in"
)

// SystemUsers are created at installation, and by the agent after an update that brings a new one. They own nothing and cannot log in.
var SystemUsers = []string{xray.SystemUser, openvpn.SystemUser, dns.SystemUser, IngressUser, tunnel.BackPackUser, mtproto.SystemUser}

// plans checks every part and renders it.
func (d Desired) plans() ([]driver.Plan, error) {
	var services []driver.Service
	if d.Xray != nil {
		services = append(services, d.Xray)
	}
	if d.AmneziaWG != nil {
		services = append(services, d.AmneziaWG)
	}
	if d.OpenConnect != nil {
		services = append(services, d.OpenConnect)
	}
	for _, p := range d.OpenVPN {
		services = append(services, p)
	}
	if d.Telegram != nil {
		services = append(services, d.Telegram)
	}
	for _, p := range d.Tunnels {
		t, err := tunnel.New(p)
		if err != nil {
			return nil, err
		}
		services = append(services, t)
	}
	var plans []driver.Plan
	for _, s := range services {
		if err := s.Validate(); err != nil {
			return nil, err
		}
		plan, err := s.Render()
		if err != nil {
			return nil, err
		}
		plans = append(plans, plan)
	}
	if d.DNS != nil {
		if err := d.DNS.Validate(); err != nil {
			return nil, err
		}
		list, err := d.DNS.Render()
		if err != nil {
			return nil, err
		}
		plans = append(plans, list...)
	}
	if d.Ingress != nil {
		plan, err := ingressPlan(*d.Ingress)
		if err != nil {
			return nil, err
		}
		plans = append(plans, plan)
	}
	for i, p := range plans {
		if slices.ContainsFunc(plans[:i], func(q driver.Plan) bool { return q.Unit.Name == p.Unit.Name }) {
			return nil, errors.New("two services have the name " + p.Unit.Name)
		}
	}
	return plans, d.rules().Validate()
}

func ingressPlan(c relay.IngressConfig) (driver.Plan, error) {
	if !c.Listen.Addr().IsLoopback() {
		return driver.Plan{}, errors.New("the ingress must stay on the loopback interface")
	}
	for _, t := range c.Targets {
		if !t.Address.Addr().IsLoopback() || (t.Network != "tcp" && t.Network != "udp") {
			return driver.Plan{}, errors.New("the ingress leads to services of this server only")
		}
	}
	file, err := driver.JSON("ingress.json", true, c)
	if err != nil {
		return driver.Plan{}, err
	}
	return driver.Plan{
		Unit: unit.Unit{
			Name: IngressUnit, Description: "End of the tunnels", User: IngressUser,
			Exec: []unit.Arg{unit.Text(driver.Bin + "rozaneh"), unit.Text("ingress"), unit.Text(driver.LivePath(IngressUnit, file.Name))},
		},
		Files:  []driver.File{file},
		Listen: []driver.Endpoint{{Network: "tcp", Address: c.Listen}},
	}, nil
}

func (d Desired) rules() firewall.Rules {
	r := firewall.Rules{CDNPorts: d.CDNPorts, CDNRanges: d.CDNRanges, NoTorrents: d.NoTorrents, Filter: d.Filter}
	if d.Xray != nil {
		r.Confined = append(r.Confined, xray.SystemUser)
		r.LocalPorts = append(r.LocalPorts, d.Xray.FallbackPort)
	}
	if d.Telegram != nil {
		r.Confined = append(r.Confined, mtproto.SystemUser)
		r.PublicPorts = append(r.PublicPorts, d.Telegram.Port)
	}
	if d.DNS != nil {
		r.Confined = append(r.Confined, dns.SystemUser)
		if port := d.DNS.Proxy.Ingress.Port(); port != 0 {
			r.LocalPorts = append(r.LocalPorts, port)
		}
	}
	for _, t := range d.Tunnels {
		if t.Kind != tunnel.BackPack {
			continue
		}
		if r.Caged == nil {
			r.Caged = map[string][]netip.AddrPort{tunnel.BackPackUser: {}}
		}
		if remote, err := netip.ParseAddr(t.Remote); !t.OnEdge && err == nil {
			r.Caged[tunnel.BackPackUser] = append(r.Caged[tunnel.BackPackUser], netip.AddrPortFrom(remote.Unmap(), t.Port), driver.Local(t.Ingress))
		}
	}
	for _, n := range d.networks() {
		r.Networks = append(r.Networks, n.V4, n.V6)
	}
	return r
}

func (d Desired) networks() []driver.Network {
	var list []driver.Network
	if d.AmneziaWG != nil {
		list = append(list, d.AmneziaWG.Network)
	}
	if d.OpenConnect != nil {
		list = append(list, d.OpenConnect.Network)
	}
	for _, p := range d.OpenVPN {
		list = append(list, p.Network)
	}
	return list
}
