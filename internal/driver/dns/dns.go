// Package dns runs the slow path inside DNS queries: VayDNS and DNSTT servers,
// a router that shares port 53 between them, and the proxy behind them.
package dns

import (
	"encoding/hex"
	"errors"
	"net/netip"
	"strconv"

	"github.com/kazempour-dev/rozaneh/internal/dnspath"
	"github.com/kazempour-dev/rozaneh/internal/driver"
	"github.com/kazempour-dev/rozaneh/internal/unit"
)

// Names of the units.
const (
	RouterUnit = "rozaneh-dns-router"
	ProxyUnit  = "rozaneh-dns-proxy"
	VayDNSUnit = "rozaneh-vaydns"
	DNSTTUnit  = "rozaneh-dnstt"
	// SystemUser runs the proxy, so that the firewall can recognise its connections.
	SystemUser = "rozaneh-dns"
	usersFile  = "proxy.json"
	keyFile    = "server.key"
)

// Tunnel is one DNS tunnel server with its domains.
type Tunnel struct {
	Port    uint16   `json:"port"`
	Domains []string `json:"domains"`
	// PrivateKey is a Noise key in hexadecimal.
	PrivateKey string `json:"privateKey"`
}

// Params describe the whole DNS path.
type Params struct {
	Listen    []netip.Addr        `json:"listen"`
	ProxyPort uint16              `json:"proxyPort"`
	Proxy     dnspath.ProxyConfig `json:"proxy"`
	VayDNS    *Tunnel             `json:"vaydns,omitempty"`
	DNSTT     *Tunnel             `json:"dnstt,omitempty"`
}

// Validate implements the checks for all parts.
func (p Params) Validate() error {
	errs := []error{driver.CheckPort(p.ProxyPort)}
	if len(p.Listen) == 0 {
		errs = append(errs, errors.New("the DNS path needs an address"))
	}
	for _, u := range p.Proxy.Users {
		errs = append(errs, driver.CheckAlias(u.Name))
	}
	if p.VayDNS == nil && p.DNSTT == nil {
		errs = append(errs, errors.New("the DNS path needs a domain"))
	}
	for _, t := range []*Tunnel{p.VayDNS, p.DNSTT} {
		if t == nil {
			continue
		}
		errs = append(errs, driver.CheckPort(t.Port))
		if raw, err := hex.DecodeString(t.PrivateKey); err != nil || len(raw) != 32 {
			errs = append(errs, errors.New("invalid DNS tunnel key"))
		}
		if len(t.Domains) == 0 || len(t.Domains) > maxDomains {
			errs = append(errs, errors.New("the DNS path takes 1 to 20 domains"))
		}
		for _, d := range t.Domains {
			errs = append(errs, driver.CheckDomain(d))
		}
	}
	return errors.Join(errs...)
}

// Render returns one plan for each unit.
func (p Params) Render() ([]driver.Plan, error) {
	var routes []dnspath.Route
	var plans []driver.Plan
	if t := p.VayDNS; t != nil {
		for i, domain := range t.Domains {
			plan, backend := p.vaydns(*t, i, domain)
			routes = append(routes, dnspath.Route{Domains: []string{domain}, Backend: backend})
			plans = append(plans, plan)
		}
	}
	if t := p.DNSTT; t != nil {
		routes = append(routes, dnspath.Route{Domains: t.Domains, Backend: driver.Local(t.Port)})
		plans = append(plans, p.dnstt(*t))
	}
	router, err := p.router(routes)
	if err != nil {
		return nil, err
	}
	proxy, err := p.proxy()
	if err != nil {
		return nil, err
	}
	return append(plans, proxy, router), nil
}

// maxDomains keeps the number of processes sensible.
const maxDomains = 20

// vaydns starts one process for each domain, because the released server
// accepts only one. Each has a loopback address of its own.
func (p Params) vaydns(t Tunnel, i int, domain string) (driver.Plan, netip.AddrPort) {
	name := VayDNSUnit
	if i > 0 {
		name += "-" + strconv.Itoa(i+1)
	}
	local := netip.AddrPortFrom(netip.AddrFrom4([4]byte{127, 0, 0, byte(i + 1)}), t.Port)
	return driver.Plan{
		Unit: unit.Unit{
			Name: name, Description: "DNS tunnel (VayDNS)",
			Exec: []unit.Arg{
				unit.Text(driver.Bin + "cores/vaydns-server"),
				unit.Text("-udp"), unit.Text(local.String()), unit.Text("-tcp"), unit.Text("none"),
				unit.Text("-privkey-file"), unit.Credential(keyFile),
				unit.Text("-domain"), unit.Text(domain),
				unit.Text("-upstream"), unit.Text(driver.Local(p.ProxyPort).String()),
				unit.Text("-log-level"), unit.Text("error"),
			},
			Credentials: []string{keyFile},
		},
		Files:  []driver.File{{Name: keyFile, Data: []byte(t.PrivateKey + "\n")}},
		Listen: []driver.Endpoint{{Network: "udp", Address: local}},
	}, local
}

// dnstt serves its first domain: one process of the original server has only one.
func (p Params) dnstt(t Tunnel) driver.Plan {
	return driver.Plan{
		Unit: unit.Unit{
			Name: DNSTTUnit, Description: "DNS tunnel (DNSTT)",
			Exec: []unit.Arg{
				unit.Text(driver.Bin + "cores/dnstt-server"),
				unit.Text("-udp"), unit.Text(driver.Local(t.Port).String()),
				unit.Text("-privkey-file"), unit.Credential(keyFile),
				unit.Text(t.Domains[0]), unit.Text(driver.Local(p.ProxyPort).String()),
			},
			Credentials: []string{keyFile},
		},
		Files:  []driver.File{{Name: keyFile, Data: []byte(t.PrivateKey + "\n")}},
		Listen: []driver.Endpoint{{Network: "udp", Address: driver.Local(t.Port)}},
	}
}

func (p Params) router(routes []dnspath.Route) (driver.Plan, error) {
	file, err := driver.JSON("router.json", false, dnspath.RouterConfig{Listen: p.Listen, Routes: routes})
	if err != nil {
		return driver.Plan{}, err
	}
	plan := driver.Plan{
		Unit: unit.Unit{
			Name: RouterUnit, Description: "DNS router",
			Exec:         []unit.Arg{unit.Text(driver.Bin + "rozaneh"), unit.Text("dns-router"), unit.Credential(file.Name)},
			Credentials:  []string{file.Name},
			Capabilities: []string{"CAP_NET_BIND_SERVICE"},
		},
		Files: []driver.File{file},
	}
	for _, addr := range p.Listen {
		plan.Listen = append(plan.Listen, driver.Endpoint{Network: "udp", Address: netip.AddrPortFrom(addr, 53)})
	}
	return plan, nil
}

func (p Params) proxy() (driver.Plan, error) {
	config := p.Proxy
	config.Listen = driver.Local(p.ProxyPort)
	config.Control = "/run/" + ProxyUnit + "/control.sock"
	file, err := driver.JSON(usersFile, true, config)
	if err != nil {
		return driver.Plan{}, err
	}
	return driver.Plan{
		Unit: unit.Unit{
			Name: ProxyUnit, Description: "Proxy behind the DNS path",
			Exec:    []unit.Arg{unit.Text(driver.Bin + "rozaneh"), unit.Text("dns-proxy"), unit.Text(driver.LivePath(ProxyUnit, usersFile))},
			User:    SystemUser,
			Runtime: ProxyUnit,
		},
		Files:  []driver.File{file},
		Listen: []driver.Endpoint{{Network: "tcp", Address: config.Listen}},
	}, nil
}
