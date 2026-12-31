package core

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/cdn"
	"github.com/kazempour-dev/rozaneh/internal/certs"
	"github.com/kazempour-dev/rozaneh/internal/model"
	"github.com/kazempour-dev/rozaneh/internal/secret"
)

// Errors of hiding that the panel explains in words.
var (
	ErrRoute  = errors.New("the domain does not lead to this server through the CDN yet")
	ErrRanges = errors.New("give the address ranges of the CDN")
	// ErrOldEdge means that the edge runs a version that cannot protect the ports behind a CDN.
	ErrOldEdge = errors.New("update the server in Iran first")
)

func (c *Core) cloudflare(token string) cdn.Cloudflare {
	client := cdn.Cloudflare{Token: token, Base: c.Config.Cloudflare}
	if c.Config.ACME.CA != "" {
		client.HTTP = &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{TLSClientConfig: c.roots()}}
	}
	return client
}

// roots trusts the public authorities, and the private one of a closed network.
func (c *Core) roots() *tls.Config {
	pool, err := x509.SystemCertPool()
	if err != nil {
		pool = x509.NewCertPool()
	}
	pool.AppendCertsFromPEM([]byte(c.Config.ACME.CA))
	return &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
}

// HideStep names a step of hiding, for live progress.
type HideStep string

// The steps in their order.
const (
	HideRecord      HideStep = "record"
	HideCertificate HideStep = "certificate"
	HideServices    HideStep = "services"
	HideRoute       HideStep = "route"
)

// Host names the server that a domain leads to: the ID of an edge, or Here.
type Host string

// Here is the server abroad itself.
const Here Host = ""

// target is a server that can stand behind a domain.
type target struct {
	hidden  *Hidden
	address netip.Addr
	// page is the port on which the CDN reaches the personal pages.
	page uint16
}

func (c *Core) target(ctx context.Context, host Host) (target, error) {
	s := c.State()
	if host == Here {
		return target{s.Hidden, s.Address, s.port(PortPageHidden)}, nil
	}
	e, err := c.Edge(ctx, string(host))
	if err != nil {
		return target{}, err
	}
	if !e.ParseReport().Guards {
		return target{}, ErrOldEdge
	}
	return target{e.Hidden, e.Address, e.port(&s, PortPageHidden)}, nil
}

// hiddenDomains returns every domain behind a CDN with its host.
func (c *Core) hiddenDomains(ctx context.Context) (map[Host]Hidden, error) {
	edges, err := c.Edges(ctx)
	if err != nil {
		return nil, err
	}
	domains := map[Host]Hidden{}
	if h := c.State().Hidden; h != nil {
		domains[Here] = *h
	}
	for _, e := range edges {
		if e.Hidden != nil {
			domains[Host(e.ID)] = *e.Hidden
		}
	}
	return domains, nil
}

// changeHidden edits the domain of a host, if it still has one.
func (c *Core) changeHidden(ctx context.Context, host Host, edit func(*Hidden)) error {
	if host != Here {
		return c.ChangeEdge(ctx, string(host), func(e *Edge) error {
			if e.Hidden != nil {
				edit(e.Hidden)
			}
			return nil
		})
	}
	err := c.change(ctx, func(s *State) error {
		if s.Hidden != nil {
			edit(s.Hidden)
		}
		return nil
	})
	c.SyncSoon()
	return err
}

// freeDomain returns the usual form of a domain that nothing else here uses.
func (c *Core) freeDomain(ctx context.Context, host Host, input string) (string, error) {
	domain, err := NormalizeDomain(input)
	if err != nil {
		return "", err
	}
	domains, err := c.hiddenDomains(ctx)
	if err != nil {
		return "", err
	}
	delete(domains, host)
	for _, h := range domains {
		if h.Domain == domain {
			return "", ErrDomain
		}
	}
	state := c.State()
	if domain == state.PanelDomain || slices.ContainsFunc(state.DNSDomains, func(d DNSDomain) bool { return d.Domain == domain }) {
		return "", ErrDomain
	}
	return domain, nil
}

// Hide puts a server behind Cloudflare and tests the whole route. Without a
// token, it takes the one that this server uses for its own domain.
func (c *Core) Hide(ctx context.Context, host Host, input, token string, progress func(HideStep)) error {
	domain, err := c.freeDomain(ctx, host, input)
	if err != nil {
		return err
	}
	to, err := c.target(ctx, host)
	if err != nil {
		return err
	}
	if own := c.State().Hidden; token == "" && own != nil {
		token = own.Token
	}
	if token == "" {
		return cdn.ErrToken
	}
	client := c.cloudflare(token)
	progress(HideRecord)
	zone, _, err := client.Zone(ctx, domain)
	if err != nil {
		return err
	}
	ranges, err := client.Ranges(ctx)
	if err != nil {
		return err
	}
	if err := client.SetProxied(ctx, zone, domain, to.address); err != nil {
		return err
	}
	progress(HideCertificate)
	pair, err := c.obtain(ctx, domain, certs.Pair{}, &cdn.Challenge{Client: client})
	if err != nil {
		return err
	}
	return c.finishHiding(ctx, host, Hidden{Domain: domain, Zone: zone, Token: token, Ranges: ranges, Certificate: pair}, progress)
}

// HideByHand is for other CDNs: the owner has already created the record.
func (c *Core) HideByHand(ctx context.Context, host Host, input string, ranges []netip.Prefix, progress func(HideStep)) error {
	domain, err := c.freeDomain(ctx, host, input)
	if err != nil {
		return err
	}
	if _, err := c.target(ctx, host); err != nil {
		return err
	}
	if len(ranges) == 0 || slices.ContainsFunc(ranges, func(p netip.Prefix) bool { return !p.IsValid() || p.Bits() < 8 }) {
		return ErrRanges
	}
	progress(HideCertificate)
	pair, err := certs.SelfSigned(domain)
	if err != nil {
		return err
	}
	return c.finishHiding(ctx, host, Hidden{Domain: domain, Manual: true, Ranges: ranges, Certificate: pair}, progress)
}

func (c *Core) finishHiding(ctx context.Context, host Host, h Hidden, progress func(HideStep)) error {
	progress(HideServices)
	if host != Here {
		if err := c.ChangeEdge(ctx, string(host), func(e *Edge) error { e.Hidden = &h; return nil }); err != nil {
			return err
		}
	}
	err := c.change(ctx, func(s *State) error {
		if host == Here {
			s.Hidden = &h
		}
		s.Settings.Services[model.XHTTP], s.Settings.Services[model.Trojan] = true, true
		return nil
	})
	if err != nil {
		return err
	}
	if err := c.Sync(ctx); err != nil {
		return err
	}
	progress(HideRoute)
	return c.CheckRoute(ctx, host)
}

// Unhide leaves the CDN. The DNS record stays with its owner.
func (c *Core) Unhide(ctx context.Context, host Host) error {
	var err error
	if host == Here {
		err = c.change(ctx, func(s *State) error { s.Hidden, s.Settings.HiddenOnly = nil, false; return nil })
	} else {
		err = c.ChangeEdge(ctx, string(host), func(e *Edge) error { e.Hidden, e.HiddenOnly = nil, false; return nil })
	}
	if err != nil {
		return err
	}
	return c.Sync(ctx)
}

// ShowOnlyDomain takes the address of an edge out of all links.
func (c *Core) ShowOnlyDomain(ctx context.Context, host Host) error {
	return c.ChangeEdge(ctx, string(host), func(e *Edge) error { return e.SetHiddenOnly(true) })
}

// WithoutDomain counts the users who get no link with a domain, because their
// services cannot run behind a CDN.
func (c *Core) WithoutDomain(ctx context.Context) (int, error) {
	users, err := c.Store.Users(ctx)
	if err != nil {
		return 0, err
	}
	bundles, err := c.bundles(ctx)
	n := 0
	for _, u := range users {
		if !slices.ContainsFunc(model.Catalogue, func(s model.Service) bool { return s.Hideable && u.Offers(bundles[u.BundleID], s.ID) }) {
			n++
		}
	}
	return n, err
}

// SetHiddenOnly closes or opens the ways that show the address of the edge.
func (e *Edge) SetHiddenOnly(only bool) error {
	if only && e.Hidden == nil {
		return ErrNotHidden
	}
	e.HiddenOnly = only
	return nil
}

const (
	routePath = "/.well-known/route-"
	routeTime = 2 * time.Minute
)

// RouteAnswer replies to CheckRoute when it comes back to this very server.
func (c *Core) RouteAnswer(path string) (string, bool) {
	challenge, ok := strings.CutPrefix(path, routePath)
	if !ok || len(challenge) != 32 {
		return "", false
	}
	return secret.Hash(challenge + c.State().Local.key())[:32], true
}

func (p localPorts) key() string { return fmt.Sprint(p) }

// CheckRoute asks the CDN for a page that only this server can answer.
func (c *Core) CheckRoute(ctx context.Context, host Host) error {
	to, err := c.target(ctx, host)
	if err != nil {
		return err
	}
	if to.hidden == nil {
		return ErrNotHidden
	}
	challenge := secret.Word(32)
	want, _ := c.RouteAnswer(routePath + challenge)
	url := "https://" + net.JoinHostPort(to.hidden.Domain, strconv.Itoa(int(to.page))) + routePath + challenge
	client := http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{TLSClientConfig: c.roots(), DisableKeepAlives: true}}
	ctx, cancel := context.WithTimeout(ctx, routeTime)
	defer cancel()
	var last error
	for ctx.Err() == nil {
		got, err := fetch(ctx, &client, url)
		if err == nil && got == want {
			return nil
		}
		last = err
		select {
		case <-ctx.Done():
		case <-time.After(3 * time.Second):
		}
	}
	if last != nil {
		return fmt.Errorf("%w: %w", ErrRoute, last)
	}
	return ErrRoute
}

func fetch(ctx context.Context, client *http.Client, url string) (string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	response, err := client.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<10))
	return string(body), err
}

// Leaks looks for DNS records that still show the address of a server.
func (c *Core) Leaks(ctx context.Context, host Host) ([]cdn.Leak, error) {
	to, err := c.target(ctx, host)
	if err != nil {
		return nil, err
	}
	if to.hidden == nil || to.hidden.Manual {
		return nil, ErrNotHidden
	}
	return c.cloudflare(to.hidden.Token).Leaks(ctx, to.hidden.Zone, to.address)
}

// refreshRanges follows the published address ranges of the CDN.
func (c *Core) refreshRanges(ctx context.Context) error {
	domains, err := c.hiddenDomains(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for host, h := range domains {
		if h.Manual {
			continue
		}
		ranges, err := c.cloudflare(h.Token).Ranges(ctx)
		if err == nil && !slices.Equal(ranges, h.Ranges) {
			err = c.changeHidden(ctx, host, func(h *Hidden) { h.Ranges = ranges })
		}
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}
