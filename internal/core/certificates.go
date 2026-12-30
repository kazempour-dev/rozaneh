package core

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/go-acme/lego/v5/challenge"

	"github.com/kazempour-dev/rozaneh/internal/cdn"
	"github.com/kazempour-dev/rozaneh/internal/certs"
)

// ErrCertificate is returned when the authority does not give a certificate.
var ErrCertificate = errors.New("the certificate authority could not confirm this address")

func (c *Core) obtain(ctx context.Context, host string, old certs.Pair, dns challenge.Provider) (certs.Pair, error) {
	pair, err := c.Config.ACME.Obtain(ctx, host, old, dns)
	if err != nil {
		return pair, fmt.Errorf("%w: %w", ErrCertificate, err)
	}
	return pair, nil
}

// EnsurePanelPair makes a self-signed certificate for the address when the panel has none.
func (c *Core) EnsurePanelPair(ctx context.Context) error {
	state := c.State()
	if leaf, err := state.PanelPair.Leaf(); err == nil && (state.PanelDomain != "" || leaf.VerifyHostname(state.Address.String()) == nil) {
		return nil
	}
	pair, err := certs.SelfSigned(state.Address.String())
	if err != nil {
		return err
	}
	return c.change(ctx, func(s *State) error { s.PanelPair, s.PanelDomain = pair, ""; return nil })
}

// TrustAddress asks for a short-lived public certificate for the bare address.
func (c *Core) TrustAddress(ctx context.Context) error {
	state := c.State()
	pair, err := c.obtain(ctx, state.Address.String(), state.PanelPair, nil)
	if err != nil {
		return err
	}
	return c.change(ctx, func(s *State) error { s.PanelPair, s.PanelDomain = pair, ""; return nil })
}

// SetPanelDomain gives the panel a name with a trusted certificate. The domain
// must lead to this server without a CDN.
func (c *Core) SetPanelDomain(ctx context.Context, input string) error {
	domain, err := NormalizeDomain(input)
	if err != nil {
		return err
	}
	state := c.State()
	if state.Hidden != nil && state.Hidden.Domain == domain {
		return ErrDomain
	}
	pair, err := c.obtain(ctx, domain, certs.Pair{}, nil)
	if err != nil {
		return err
	}
	if err := c.change(ctx, func(s *State) error { s.PanelPair, s.PanelDomain = pair, domain; return nil }); err != nil {
		return err
	}
	return c.Sync(ctx)
}

// RemovePanelDomain returns to the bare address.
func (c *Core) RemovePanelDomain(ctx context.Context) error {
	err := c.change(ctx, func(s *State) error { s.PanelPair, s.PanelDomain = certs.Pair{}, ""; return nil })
	if err != nil {
		return err
	}
	if err := c.EnsurePanelPair(ctx); err != nil {
		return err
	}
	return c.Sync(ctx)
}

// renew obtains certificates again before they end.
func (c *Core) renewCertificates(ctx context.Context) error {
	state := c.State()
	now := c.now()
	if state.PanelPair.Trusted && state.PanelPair.Due(now) {
		host := state.PanelDomain
		if host == "" {
			host = state.Address.String()
		}
		pair, err := c.obtain(ctx, host, state.PanelPair, nil)
		if err != nil {
			return err
		}
		if err := c.change(ctx, func(s *State) error { s.PanelPair = pair; return nil }); err != nil {
			return err
		}
		c.SyncSoon()
	}
	if h := state.Hidden; h != nil && !h.Manual && h.Certificate.Due(now) {
		pair, err := c.obtain(ctx, h.Domain, h.Certificate, &cdn.Challenge{Client: c.cloudflare(h.Token)})
		if err != nil {
			return err
		}
		err = c.change(ctx, func(s *State) error {
			if s.Hidden != nil {
				s.Hidden.Certificate = pair
			}
			return nil
		})
		if err != nil {
			return err
		}
		c.SyncSoon()
	}
	if state.OpenVPNPair.Due(now) {
		leaf, err := state.OpenVPNPair.Leaf()
		if err != nil {
			return err
		}
		pair, err := state.OpenVPNAuthority.Issue(leaf.Subject.CommonName)
		if err != nil {
			return err
		}
		if err := c.change(ctx, func(s *State) error { s.OpenVPNPair = pair; return nil }); err != nil {
			return err
		}
		c.SyncSoon()
	}
	return nil
}

// Maintain renews certificates and address ranges until the context ends.
func (c *Core) Maintain(ctx context.Context) {
	for {
		_ = c.renewCertificates(ctx)
		_ = c.refreshRanges(ctx)
		_ = c.followMove(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(6 * time.Hour):
		}
	}
}
