package core

import (
	"context"
	"net"
	"strconv"

	"github.com/kazempour-dev/rozaneh/internal/certs"
	"github.com/kazempour-dev/rozaneh/internal/connect"
	"github.com/kazempour-dev/rozaneh/internal/links"
	"github.com/kazempour-dev/rozaneh/internal/model"
	"github.com/kazempour-dev/rozaneh/internal/release"
	"github.com/kazempour-dev/rozaneh/internal/store"
)

// Place returns the port and path of the panel that a database belongs to.
func Place(ctx context.Context, s *store.Store) (listen uint16, path string, err error) {
	var state State
	err = s.Get(ctx, stateDocument, &state)
	return state.Listen, state.Path, err
}

// PanelHost is the name or address under which the panel answers.
func (s State) PanelHost() string {
	if s.PanelDomain != "" {
		return s.PanelDomain
	}
	return s.Address.String()
}

// PanelOrigin is the public address of the panel's port, without a path.
func (c *Core) PanelOrigin() string { return origin(c.State().PanelHost(), c.Config.Listen) }

func origin(host string, port uint16) string {
	if port == 443 {
		return "https://" + host
	}
	return "https://" + net.JoinHostPort(host, strconv.Itoa(int(port)))
}

// PageAddress is the personal page of a user. It uses the hidden domain when there is one.
func (c *Core) PageAddress(u model.User) string {
	s := c.State()
	if s.Hidden != nil {
		return origin(s.Hidden.Domain, s.port(PortPageHidden)) + "/" + u.Credentials.LinkToken + "/"
	}
	return c.PanelOrigin() + "/" + u.Credentials.LinkToken + "/"
}

// PagePort is where CDNs fetch personal pages, or 0 without a domain behind one.
func (c *Core) PagePort() uint16 {
	if domains := c.behind.Load(); domains == nil || len(*domains) == 0 {
		return 0
	}
	s := c.State()
	return s.port(PortPageHidden)
}

// PagePair returns the certificate for one of the domains behind a CDN.
func (c *Core) PagePair(domain string) (certs.Pair, error) {
	domains := c.behind.Load()
	if domains == nil || len(*domains) == 0 {
		return certs.Pair{}, ErrNotHidden
	}
	for _, h := range *domains {
		if h.Domain == domain {
			return h.Certificate, nil
		}
	}
	return (*domains)[0].Certificate, nil
}

// ConnectPage implements connect.Source.
func (c *Core) ConnectPage(ctx context.Context, token string) (connect.Page, error) {
	u, err := c.Store.UserByLink(ctx, token)
	if err != nil {
		return connect.Page{}, err
	}
	profiles, err := c.Profiles(ctx, u)
	if err != nil {
		return connect.Page{}, err
	}
	s := c.State()
	page := connect.Page{User: u, Profiles: profiles, Trusted: s.PanelPair.Trusted || s.Hidden != nil, Brand: s.Settings.Brand, Website: s.Settings.Website}
	page.Ways = links.Ways{IranDirect: !s.Settings.IranByVPN, Filter: s.Settings.Filter}
	connected, _ := c.Devices()
	page.Online = connected[u.Alias].List
	if pair, _ := s.identity(); !pair.Trusted {
		page.Fingerprint = pair.Fingerprint()
	}
	return page, nil
}

// DismissMove forgets the notice about a new address.
func (c *Core) DismissMove(ctx context.Context) error {
	return c.change(ctx, func(s *State) error { s.Moved = nil; return nil })
}

// followMove points the hidden domain to the new address of the server.
func (c *Core) followMove(ctx context.Context) error {
	s := c.State()
	if s.Moved == nil || s.Hidden == nil || s.Hidden.Manual {
		return nil
	}
	return c.cloudflare(s.Hidden.Token).SetProxied(ctx, s.Hidden.Zone, s.Hidden.Domain, s.Address)
}

// Update installs another version.
func (c *Core) Update(ctx context.Context, version string) error {
	if err := release.CheckVersion(version); err != nil {
		return err
	}
	if !release.Newer(version, release.Version) {
		return release.ErrOlder
	}
	return c.agent.Update(ctx, version)
}

// Rollback returns to the version before the last update.
func (c *Core) Rollback(ctx context.Context) error {
	if release.Previous() == "" {
		return release.ErrNoPrevious
	}
	return c.agent.Rollback(ctx)
}

// UpdateStatus tells how the last update went.
func (c *Core) UpdateStatus(ctx context.Context) (release.Status, error) {
	return c.agent.UpdateStatus(ctx)
}

// FallbackPort is the local port of the ordinary website, to which the services send strangers.
func (c *Core) FallbackPort() uint16 { return c.State().Local.Fallback }

// SiteSeed decides how the ordinary website looks.
func (c *Core) SiteSeed() string { return c.State().ServiceName }
