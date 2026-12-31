package api

import (
	"context"
	"net/http"
	"net/netip"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/kazempour-dev/rozaneh/internal/cdn"
	"github.com/kazempour-dev/rozaneh/internal/connect"
	"github.com/kazempour-dev/rozaneh/internal/core"
	"github.com/kazempour-dev/rozaneh/internal/model"
	"github.com/kazempour-dev/rozaneh/internal/release"
)

// Overview is everything that the first page shows.
type Overview struct {
	Services []core.ServiceStatus `json:"services"`
	Edges    []Edge               `json:"edges"`
	// Problems are messages of the system, for people who look deeper.
	Problems []string         `json:"problems"`
	Shutdown bool             `json:"shutdown"`
	DNSReady bool             `json:"dnsReady"`
	Passkeys int              `json:"passkeys"`
	Domain   bool             `json:"domain"`
	Moved    *core.Relocation `json:"moved,omitempty"`
	Version  string           `json:"version"`
	// Update is a newer version, if one is known.
	Update string `json:"update,omitempty"`
}

// ServerSettings are the settings of experts.
type ServerSettings struct {
	core.Settings
	CanUndo bool `json:"canUndo"`
	// Recommended are the values that the panel offers to return to.
	Recommended core.Settings `json:"recommended"`
	// Address is the public address of the server.
	Address  string   `json:"address"`
	CDNPorts []uint16 `json:"cdnPorts"`
	// Order lists the names of the ports in the order of the page.
	Order []core.PortName `json:"order"`
}

// DNSPath is the state of the slow path.
type DNSPath struct {
	Domains []DNSDomain `json:"domains"`
	On      bool        `json:"on"`
}

// DNSDomain is one domain with the records that its owner creates.
type DNSDomain struct {
	Domain  string           `json:"domain"`
	Records []core.DNSRecord `json:"records"`
}

// Hiding is the state of the domain behind a CDN.
type Hiding struct {
	Domain     string `json:"domain,omitempty"`
	Manual     bool   `json:"manual"`
	HiddenOnly bool   `json:"hiddenOnly"`
	// Without counts the users whose services cannot run behind a domain.
	Without int `json:"without"`
	// Step and Error follow a running change.
	Step    core.HideStep `json:"step,omitempty"`
	Running bool          `json:"running"`
	Error   *Problem      `json:"error,omitempty"`
}

type hideJob struct {
	sync.Mutex
	host    core.Host
	running bool
	step    core.HideStep
	err     *Problem
}

type (
	switchService struct {
		ID   model.ServiceID `path:"id"`
		Body struct {
			On bool `json:"on"`
		}
	}
	onOff struct {
		Body struct {
			On bool `json:"on"`
		}
	}
	inputSettings struct{ Body core.Settings }
	preview       struct {
		Effects []core.Effect `json:"effects"`
	}
	inputDomain struct {
		Body struct {
			Domain string `json:"domain" maxLength:"260"`
		}
	}
	byDomain struct {
		Domain string `path:"domain" maxLength:"260"`
	}
	// OfHost says whose domain is meant: that of an edge, or of this server without one.
	OfHost struct {
		Edge core.Host `query:"edge" maxLength:"40"`
	}
	inputHiding struct {
		OfHost
		Body struct {
			Domain string `json:"domain" maxLength:"260"`
			// Token belongs to Cloudflare. Without it, Ranges names the addresses of another CDN.
			// Without both, an edge uses the token of this server's own domain.
			Token  string         `json:"token,omitempty" maxLength:"200"`
			Ranges []netip.Prefix `json:"ranges,omitempty" maxItems:"1000"`
			// HiddenOnly closes the ways that show the address of an edge, once the domain works.
			HiddenOnly bool `json:"hiddenOnly,omitempty"`
		}
	}
	panelAddress struct {
		Domain  string `json:"domain"`
		Trusted bool   `json:"trusted"`
		// Fingerprint lets people compare a certificate that no authority has signed.
		Fingerprint string    `json:"fingerprint"`
		Expires     time.Time `json:"expires"`
	}
)

func qr(text string) string { return string(connect.QR(text)) }

func (a *API) serverOperations(h huma.API) {
	register(h, person, http.MethodPost, "/setup", "setUp", func(ctx context.Context, in *setUpAnswers) (*body[User], error) {
		if err := a.Core.SetUp(ctx, in.Body.Audience); err != nil {
			return nil, err
		}
		a.audit(ctx, "setUp", "")
		u, err := a.firstUser(ctx, in.Body.Audience)
		return reply(a.show(u), err)
	})
	register(h, read, http.MethodGet, "/overview", "getOverview", func(ctx context.Context, _ *none) (*body[Overview], error) {
		return reply(a.overview(ctx))
	})
	register(h, admin, http.MethodPut, "/services/{id}", "switchService", func(ctx context.Context, in *switchService) (*none, error) {
		return a.done(ctx, onAction("service", in.Body.On), string(in.ID), a.Core.Switch(ctx, in.ID, in.Body.On))
	})
	register(h, admin, http.MethodPut, "/shutdown", "setShutdown", func(ctx context.Context, in *onOff) (*none, error) {
		return a.done(ctx, onAction("shutdown", in.Body.On), "", a.Core.SetShutdown(ctx, in.Body.On))
	})
	register(h, read, http.MethodGet, "/settings", "getSettings", func(ctx context.Context, _ *none) (*body[ServerSettings], error) {
		s := a.Core.State()
		return reply(ServerSettings{
			Settings: s.Settings, CanUndo: a.Core.CanUndo(ctx), Recommended: s.Recommended, Address: s.Address.String(), CDNPorts: core.CDNPorts, Order: core.PortNames,
		}, nil)
	})
	register(h, admin, http.MethodPost, "/settings/preview", "previewSettings", func(ctx context.Context, in *inputSettings) (*body[preview], error) {
		effects, err := a.Core.Preview(ctx, in.Body)
		return reply(preview{effects}, err)
	})
	register(h, admin, http.MethodPut, "/settings", "saveSettings", func(ctx context.Context, in *inputSettings) (*none, error) {
		return a.done(ctx, "settings", "", a.Core.SaveSettings(ctx, in.Body))
	})
	register(h, admin, http.MethodPost, "/settings/undo", "undoSettings", func(ctx context.Context, _ *none) (*none, error) {
		return a.done(ctx, "undo", "", a.Core.Undo(ctx))
	})
	a.dnsOperations(h)
	a.hidingOperations(h)
	a.panelOperations(h)
}

func onAction(name string, on bool) string {
	if on {
		return name + "On"
	}
	return name + "Off"
}

func (a *API) overview(ctx context.Context) (Overview, error) {
	state := a.Core.State()
	status := a.Core.Status(ctx)
	edges, err := a.edges(ctx)
	if err != nil {
		return Overview{}, err
	}
	security, err := a.Auth.Security(ctx)
	if err != nil {
		return Overview{}, err
	}
	return Overview{
		Services: status.Services, Problems: status.Problems, Edges: edges, Shutdown: state.Shutdown, DNSReady: len(state.DNSDomains) > 0,
		Passkeys: len(security.Passkeys), Domain: a.Auth.PasskeysPossible(), Moved: state.Moved, Version: release.Version, Update: a.latest.newer(),
	}, nil
}

func (a *API) dnsOperations(h huma.API) {
	show := func(d core.DNSDomain) DNSDomain {
		return DNSDomain{d.Domain, d.Records(a.Core.State().Address.String())}
	}
	register(h, read, http.MethodGet, "/dns", "getDNSPath", func(context.Context, *none) (*body[DNSPath], error) {
		s := a.Core.State()
		path := DNSPath{Domains: []DNSDomain{}, On: s.Settings.Services[model.DNS]}
		for _, d := range s.DNSDomains {
			path.Domains = append(path.Domains, show(d))
		}
		return reply(path, nil)
	})
	register(h, admin, http.MethodPost, "/dns", "addDNSDomain", func(ctx context.Context, in *inputDomain) (*body[DNSDomain], error) {
		d, err := a.Core.AddDNSDomain(ctx, in.Body.Domain)
		if err == nil {
			a.audit(ctx, "dnsAdd", d.Domain)
		}
		return reply(show(d), err)
	})
	register(h, admin, http.MethodDelete, "/dns/{domain}", "removeDNSDomain", func(ctx context.Context, in *byDomain) (*none, error) {
		return a.done(ctx, "dnsRemove", in.Domain, a.Core.RemoveDNSDomain(ctx, in.Domain))
	})
	register(h, admin, http.MethodPost, "/dns/{domain}/check", "checkDNSDomain", func(ctx context.Context, in *byDomain) (*body[[]core.ResolverCheck], error) {
		return reply(a.Core.CheckDNSDomain(ctx, in.Domain))
	})
}

func (a *API) hidingState(ctx context.Context, host core.Host) (Hiding, error) {
	s := a.Core.State()
	hidden, only := s.Hidden, s.Settings.HiddenOnly
	if host != core.Here {
		e, err := a.Core.Edge(ctx, string(host))
		if err != nil {
			return Hiding{}, err
		}
		hidden, only = e.Hidden, e.HiddenOnly
	}
	without, err := a.Core.WithoutDomain(ctx)
	if err != nil {
		return Hiding{}, err
	}
	state := Hiding{HiddenOnly: only, Without: without}
	if hidden != nil {
		state.Domain, state.Manual = hidden.Domain, hidden.Manual
	}
	a.hiding.Lock()
	defer a.hiding.Unlock()
	if a.hiding.host == host {
		state.Running, state.Step, state.Error = a.hiding.running, a.hiding.step, a.hiding.err
	}
	return state, nil
}

// startHiding runs in the background, because records and certificates take minutes.
func (a *API) startHiding(ctx context.Context, host core.Host, job func(context.Context, func(core.HideStep)) error) error {
	if host != core.Here {
		if _, err := a.Core.Edge(ctx, string(host)); err != nil {
			return err
		}
	}
	a.hiding.Lock()
	defer a.hiding.Unlock()
	if a.hiding.running {
		return errRunning
	}
	a.hiding.host, a.hiding.running, a.hiding.err, a.hiding.step = host, true, nil, core.HideRecord
	ctx = context.WithoutCancel(ctx)
	go func() {
		err := job(ctx, func(step core.HideStep) {
			a.hiding.Lock()
			a.hiding.step = step
			a.hiding.Unlock()
		})
		a.hiding.Lock()
		defer a.hiding.Unlock()
		a.hiding.running = false
		if err != nil {
			a.hiding.err = explain(err)
		}
	}()
	return nil
}

func (a *API) hidingOperations(h huma.API) {
	register(h, read, http.MethodGet, "/hiding", "getHiding", func(ctx context.Context, in *OfHost) (*body[Hiding], error) {
		return reply(a.hidingState(ctx, in.Edge))
	})
	register(h, admin, http.MethodPost, "/hiding", "hide", func(ctx context.Context, in *inputHiding) (*body[Hiding], error) {
		b := in.Body
		domain, err := core.NormalizeDomain(b.Domain)
		if err != nil {
			return nil, err
		}
		err = a.startHiding(ctx, in.Edge, func(ctx context.Context, progress func(core.HideStep)) error {
			var err error
			if len(b.Ranges) > 0 {
				err = a.Core.HideByHand(ctx, in.Edge, domain, b.Ranges, progress)
			} else {
				err = a.Core.Hide(ctx, in.Edge, domain, b.Token, progress)
			}
			if err != nil || in.Edge == core.Here || !b.HiddenOnly {
				return err
			}
			return a.Core.ShowOnlyDomain(ctx, in.Edge)
		})
		if err != nil {
			return nil, err
		}
		a.audit(ctx, "hide", domain)
		return reply(a.hidingState(ctx, in.Edge))
	})
	register(h, admin, http.MethodPost, "/hiding/check", "checkHiding", func(ctx context.Context, in *OfHost) (*body[Hiding], error) {
		err := a.startHiding(ctx, in.Edge, func(ctx context.Context, progress func(core.HideStep)) error {
			progress(core.HideRoute)
			return a.Core.CheckRoute(ctx, in.Edge)
		})
		if err != nil {
			return nil, err
		}
		return reply(a.hidingState(ctx, in.Edge))
	})
	register(h, admin, http.MethodDelete, "/hiding", "unhide", func(ctx context.Context, in *OfHost) (*none, error) {
		return a.done(ctx, "unhide", "", a.Core.Unhide(ctx, in.Edge))
	})
	register(h, admin, http.MethodGet, "/hiding/leaks", "findLeaks", func(ctx context.Context, in *OfHost) (*body[[]cdn.Leak], error) {
		return reply(a.Core.Leaks(ctx, in.Edge))
	})
}

func (a *API) panelOperations(h huma.API) {
	register(h, read, http.MethodGet, "/panel", "getPanelAddress", func(context.Context, *none) (*body[panelAddress], error) {
		s := a.Core.State()
		leaf, err := s.PanelPair.Leaf()
		if err != nil {
			return nil, err
		}
		return reply(panelAddress{s.PanelDomain, s.PanelPair.Trusted, s.PanelPair.Fingerprint(), leaf.NotAfter}, nil)
	})
	register(h, person, http.MethodPut, "/panel/domain", "setPanelDomain", func(ctx context.Context, in *inputDomain) (*none, error) {
		return a.done(ctx, "panelDomain", in.Body.Domain, a.Core.SetPanelDomain(ctx, in.Body.Domain))
	})
	register(h, person, http.MethodDelete, "/panel/domain", "removePanelDomain", func(ctx context.Context, _ *none) (*none, error) {
		return a.done(ctx, "panelDomain", "", a.Core.RemovePanelDomain(ctx))
	})
	register(h, person, http.MethodPost, "/panel/certificate", "trustAddress", func(ctx context.Context, _ *none) (*none, error) {
		return a.done(ctx, "panelCertificate", "", a.Core.TrustAddress(ctx))
	})
	register(h, person, http.MethodDelete, "/panel/moved", "dismissMove", func(ctx context.Context, _ *none) (*none, error) {
		return &none{}, a.Core.DismissMove(ctx)
	})
}
