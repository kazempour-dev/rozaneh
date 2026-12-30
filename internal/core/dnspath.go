package core

import (
	"context"
	"errors"
	"net"
	"slices"
	"sync"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/dnspath"
	"github.com/kazempour-dev/rozaneh/internal/driver"
	"github.com/kazempour-dev/rozaneh/internal/model"
	"github.com/kazempour-dev/rozaneh/internal/secret"
)

// ErrDNSDomain is returned for a domain that is already in use for the DNS path or for the panel.
var ErrDNSDomain = errors.New("the DNS path needs a domain of its own")

// DNSRecord is a record that the owner has to create.
type DNSRecord struct {
	Type  string `json:"type"`
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Records lists what the owner of the domain has to create.
func (d DNSDomain) Records(address string) []DNSRecord {
	return []DNSRecord{
		{"A", d.NameServer, address}, {"NS", d.VayDNS, d.NameServer}, {"NS", d.DNSTT, d.NameServer},
	}
}

// AddDNSDomain prepares a domain for the slow path and switches the path on.
func (c *Core) AddDNSDomain(ctx context.Context, input string) (DNSDomain, error) {
	domain, err := NormalizeDomain(input)
	if err != nil {
		return DNSDomain{}, err
	}
	words := map[string]bool{}
	for len(words) < 3 {
		words[secret.Word(2)] = true
	}
	var labels []string
	for w := range words {
		labels = append(labels, w)
	}
	d := DNSDomain{Domain: domain, NameServer: labels[0] + "." + domain, VayDNS: labels[1] + "." + domain, DNSTT: labels[2] + "." + domain}
	err = c.change(ctx, func(s *State) error {
		used := slices.ContainsFunc(s.DNSDomains, func(x DNSDomain) bool { return x.Domain == domain })
		if used || domain == s.PanelDomain || (s.Hidden != nil && domain == s.Hidden.Domain) {
			return ErrDNSDomain
		}
		s.DNSDomains = append(s.DNSDomains, d)
		s.Settings.Services[model.DNS] = true
		return nil
	})
	if err != nil {
		return d, err
	}
	return d, c.Sync(ctx)
}

// RemoveDNSDomain stops using a domain.
func (c *Core) RemoveDNSDomain(ctx context.Context, domain string) error {
	err := c.change(ctx, func(s *State) error {
		s.DNSDomains = slices.DeleteFunc(s.DNSDomains, func(d DNSDomain) bool { return d.Domain == domain })
		return nil
	})
	if err != nil {
		return err
	}
	return c.Sync(ctx)
}

// ResolverCheck tells whether the path works through one public resolver.
type ResolverCheck struct {
	Resolver string `json:"resolver"`
	// Address is true when the resolver knows the right address of the name server.
	Address bool `json:"address"`
	// Data is true when real data came back through the resolver.
	Data bool `json:"data"`
}

// CheckDNSDomain tests the records of a domain from public resolvers.
func (c *Core) CheckDNSDomain(ctx context.Context, domain string) ([]ResolverCheck, error) {
	state := c.State()
	i := slices.IndexFunc(state.DNSDomains, func(d DNSDomain) bool { return d.Domain == domain })
	if i < 0 {
		return nil, ErrDomain
	}
	d := state.DNSDomains[i]
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	resolvers := c.resolvers()
	results := make([]ResolverCheck, len(resolvers))
	var wait sync.WaitGroup
	for i, resolver := range resolvers {
		results[i].Resolver = resolver
		wait.Go(func() {
			results[i].Address = resolves(ctx, resolver, d.NameServer, state.Address.String())
			results[i].Data = dnspath.Check(ctx, driver.Bin+"cores/vaydns-client", d.VayDNS, state.VayDNS.Public, resolver) == nil
		})
	}
	wait.Wait()
	return results, nil
}

func resolves(ctx context.Context, server, name, want string) bool {
	r := net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, network, server)
	}}
	addresses, err := r.LookupHost(ctx, name)
	return err == nil && slices.Contains(addresses, want)
}
