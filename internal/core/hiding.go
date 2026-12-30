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

// Hide puts the server behind Cloudflare and tests the whole route.
func (c *Core) Hide(ctx context.Context, input, token string, progress func(HideStep)) error {
	domain, err := NormalizeDomain(input)
	if err != nil {
		return err
	}
	state := c.State()
	if domain == state.PanelDomain || slices.ContainsFunc(state.DNSDomains, func(d DNSDomain) bool { return d.Domain == domain }) {
		return ErrDomain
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
	if err := client.SetProxied(ctx, zone, domain, state.Address); err != nil {
		return err
	}
	progress(HideCertificate)
	pair, err := c.obtain(ctx, domain, certs.Pair{}, &cdn.Challenge{Client: client})
	if err != nil {
		return err
	}
	return c.finishHiding(ctx, Hidden{Domain: domain, Zone: zone, Token: token, Ranges: ranges, Certificate: pair}, progress)
}

// HideByHand is for other CDNs: the owner has already created the record.
func (c *Core) HideByHand(ctx context.Context, input string, ranges []netip.Prefix, progress func(HideStep)) error {
	domain, err := NormalizeDomain(input)
	if err != nil {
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
	return c.finishHiding(ctx, Hidden{Domain: domain, Manual: true, Ranges: ranges, Certificate: pair}, progress)
}

func (c *Core) finishHiding(ctx context.Context, h Hidden, progress func(HideStep)) error {
	progress(HideServices)
	err := c.change(ctx, func(s *State) error {
		s.Hidden = &h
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
	return c.CheckRoute(ctx)
}

// Unhide leaves the CDN. The DNS record stays with its owner.
func (c *Core) Unhide(ctx context.Context) error {
	if err := c.change(ctx, func(s *State) error { s.Hidden, s.Settings.HiddenOnly = nil, false; return nil }); err != nil {
		return err
	}
	return c.Sync(ctx)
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
func (c *Core) CheckRoute(ctx context.Context) error {
	state := c.State()
	if state.Hidden == nil {
		return ErrNotHidden
	}
	challenge := secret.Word(32)
	want, _ := c.RouteAnswer(routePath + challenge)
	url := "https://" + net.JoinHostPort(state.Hidden.Domain, strconv.Itoa(int(state.port(PortPageHidden)))) + routePath + challenge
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

// Leaks looks for DNS records that still show the address of the server.
func (c *Core) Leaks(ctx context.Context) ([]cdn.Leak, error) {
	state := c.State()
	if state.Hidden == nil || state.Hidden.Manual {
		return nil, ErrNotHidden
	}
	return c.cloudflare(state.Hidden.Token).Leaks(ctx, state.Hidden.Zone, state.Address)
}

// refreshRanges follows the published address ranges of the CDN.
func (c *Core) refreshRanges(ctx context.Context) error {
	state := c.State()
	if state.Hidden == nil || state.Hidden.Manual {
		return nil
	}
	ranges, err := c.cloudflare(state.Hidden.Token).Ranges(ctx)
	if err != nil || slices.Equal(ranges, state.Hidden.Ranges) {
		return err
	}
	err = c.change(ctx, func(s *State) error {
		if s.Hidden != nil {
			s.Hidden.Ranges = ranges
		}
		return nil
	})
	if err != nil {
		return err
	}
	return c.Sync(ctx)
}
