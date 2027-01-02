package core

import (
	"cmp"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"maps"
	"net"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/driver"
	"github.com/kazempour-dev/rozaneh/internal/model"
	"github.com/kazempour-dev/rozaneh/internal/netrule"
	"github.com/kazempour-dev/rozaneh/internal/store"
)

// Errors that the panel explains in words.
var (
	ErrAlreadySetUp = errors.New("this server is already set up")
	ErrPort         = errors.New("this port cannot be used")
	ErrTarget       = errors.New("this site does not suit REALITY: it needs TLS 1.3 and HTTP/2")
	ErrNoTarget     = errors.New("no suitable site for REALITY could be reached")
	ErrWeights      = errors.New("the score settings are out of range")
	ErrNotHidden    = errors.New("hide the server behind a domain first")
	ErrNeedsDomain  = errors.New("this service needs a domain")
	ErrFilter       = errors.New("unknown filter")
)

// realityTargets are well-known sites with TLS 1.3 and HTTP/2 whose address is no secret.
var realityTargets = []string{
	"www.samsung.com:443", "www.asus.com:443", "www.nvidia.com:443", "www.amd.com:443", "www.cisco.com:443",
	"www.hp.com:443", "www.logitech.com:443", "www.sony.com:443",
}

// SetUp builds the first services after the three questions.
func (c *Core) SetUp(ctx context.Context, audience Audience) error {
	if c.State().Ready {
		return ErrAlreadySetUp
	}
	target, err := c.pickTarget(ctx)
	if err != nil {
		return err
	}
	err = c.change(ctx, func(s *State) error {
		s.Audience, s.Settings.RealityTarget, s.Ready = audience, target, true
		s.Recommended.RealityTarget = target
		return nil
	})
	if err != nil {
		return err
	}
	return c.Sync(ctx)
}

// pickTarget tries the candidates in random order, so that installations differ.
func (c *Core) pickTarget(ctx context.Context) (string, error) {
	list := slices.Clone(realityTargets)
	if len(c.Config.RealityTargets) > 0 {
		list = slices.Clone(c.Config.RealityTargets)
	}
	for len(list) > 0 {
		i := random(len(list))
		if err := checkTarget(ctx, list[i]); err == nil {
			return list[i], nil
		}
		list = slices.Delete(list, i, i+1)
	}
	return "", ErrNoTarget
}

// checkTarget makes sure that REALITY can borrow the handshake of the site.
func checkTarget(ctx context.Context, target string) error {
	host, port, err := net.SplitHostPort(target)
	if err != nil {
		return ErrTarget
	}
	if _, err := strconv.ParseUint(port, 10, 16); err != nil || driver.CheckDomain(host) != nil {
		return ErrTarget
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	// REALITY relies on the handshake of the site, not on its certificate, so the
	// ordinary check here keeps broken sites out.
	dialer := tls.Dialer{Config: &tls.Config{ServerName: host, MinVersion: tls.VersionTLS13, NextProtos: []string{"h2"}}}
	conn, err := dialer.DialContext(ctx, "tcp", target)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrTarget, err)
	}
	defer conn.Close()
	if state := conn.(*tls.Conn).ConnectionState(); state.NegotiatedProtocol != "h2" {
		return ErrTarget
	}
	return nil
}

// Effect is one consequence of a change, for the preview.
type Effect struct {
	// Kind is a key of the translations.
	Kind    EffectKind `json:"kind"`
	Service string     `json:"service,omitempty"`
}

// EffectKind names a consequence.
type EffectKind string

// The consequences that the panel can explain.
const (
	EffectOn         EffectKind = "on"
	EffectOff        EffectKind = "off"
	EffectNewLinks   EffectKind = "newLinks"
	EffectReconnect  EffectKind = "reconnect"
	EffectHiddenOnly EffectKind = "hiddenOnly"
	EffectExposed    EffectKind = "exposed"
	EffectEdges      EffectKind = "edges"
	EffectScores     EffectKind = "scores"
	EffectDirect     EffectKind = "direct"
	EffectOnlyIran   EffectKind = "onlyIran"
	EffectNames      EffectKind = "names"
	EffectAutomatic  EffectKind = "automatic"
	EffectBoth       EffectKind = "both"
	EffectManual     EffectKind = "manual"
	EffectOwn        EffectKind = "own"
	EffectIranDirect EffectKind = "iranDirect"
	EffectIranByVPN  EffectKind = "iranByVPN"
	EffectTorrents   EffectKind = "torrents"
	EffectNoTorrents EffectKind = "noTorrents"
	EffectFilter     EffectKind = "filter"
	EffectNoFilter   EffectKind = "noFilter"
)

// Preview checks new settings and tells what they change for people.
func (c *Core) Preview(ctx context.Context, wanted Settings) ([]Effect, error) {
	state := c.State()
	old := state.Settings
	if err := wanted.validate(state); err != nil {
		return nil, err
	}
	if err := errors.Join(c.checkFree(ctx, wanted, old), wanted.checkSites(ctx, old)); err != nil {
		return nil, err
	}
	effects := []Effect{}
	add := func(kind EffectKind, service model.ServiceID) {
		effects = append(effects, Effect{kind, string(service)})
	}
	for _, s := range model.Catalogue {
		switch {
		case wanted.Services[s.ID] && !old.Services[s.ID]:
			add(EffectOn, s.ID)
		case !wanted.Services[s.ID] && old.Services[s.ID]:
			add(EffectOff, s.ID)
		case wanted.Services[s.ID] && linksChange(old, wanted, s.ID):
			add(EffectNewLinks, s.ID)
		}
	}
	if mode := wanted.configs(); mode != old.configs() {
		add(map[ConfigMode]EffectKind{ConfigsAutomatic: EffectAutomatic, ConfigsBoth: EffectBoth, ConfigsManual: EffectManual}[mode], "")
	}
	if !slices.Equal(wanted.Own, old.Own) {
		add(EffectOwn, "")
	}
	if len(effects) > 0 || wanted.HiddenOnly != old.HiddenOnly {
		add(EffectReconnect, "")
	}
	if wanted.HiddenOnly && !old.HiddenOnly {
		add(EffectHiddenOnly, "")
	}
	if !wanted.HiddenOnly && old.HiddenOnly {
		add(EffectExposed, "")
	}
	if wanted.Ports[PortControl] != old.Ports[PortControl] {
		add(EffectEdges, "")
	}
	if wanted.Weights != old.Weights || wanted.ShutdownRate != old.ShutdownRate {
		add(EffectScores, "")
	}
	if wanted.DirectLinks != old.DirectLinks {
		kind := EffectOnlyIran
		if wanted.DirectLinks {
			kind = EffectDirect
		}
		add(kind, "")
	}
	if wanted.Brand != old.Brand || wanted.Website != old.Website || !maps.Equal(wanted.Names, old.Names) {
		add(EffectNames, "")
	}
	either := func(before, after bool, on, off EffectKind) {
		if after && !before {
			add(on, "")
		}
		if before && !after {
			add(off, "")
		}
	}
	either(old.IranByVPN, wanted.IranByVPN, EffectIranByVPN, EffectIranDirect)
	either(old.Torrents, wanted.Torrents, EffectTorrents, EffectNoTorrents)
	if wanted.Filter != old.Filter {
		kind := EffectFilter
		if wanted.Filter == netrule.NoFilter {
			kind = EffectNoFilter
		}
		add(kind, "")
	}
	return effects, nil
}

// listening lists the ports of ready-made services and of the owner's configurations.
func (s Settings) listening() []uint16 {
	list := slices.Collect(maps.Values(s.Ports))
	for _, o := range s.Own {
		list = append(list, o.Port)
	}
	return list
}

// checkFree refuses new ports that belong to the panel or to a tunnel. Xray could not start on them.
func (c *Core) checkFree(ctx context.Context, wanted, old Settings) error {
	edges, err := c.Edges(ctx)
	if err != nil {
		return err
	}
	taken := []uint16{c.Config.Listen}
	for _, e := range edges {
		for _, choice := range e.Choices() {
			taken = append(taken, choice.Port)
		}
	}
	before := old.listening()
	for _, p := range wanted.listening() {
		if slices.Contains(taken, p) && !slices.Contains(before, p) {
			return fmt.Errorf("%w: %d", ErrPort, p)
		}
	}
	return nil
}

func (s Settings) configs() ConfigMode { return cmp.Or(s.Configs, ConfigsAutomatic) }

// completePorts adds the ports of services that came with a later version.
func (s *Settings) completePorts(from Settings) {
	if s.Ports == nil {
		s.Ports = map[PortName]uint16{}
	}
	for name, port := range from.Ports {
		if s.Ports[name] == 0 {
			s.Ports[name] = port
		}
	}
}

var portsOf = map[model.ServiceID][]PortName{
	model.Reality: {PortReality}, model.XHTTP: {PortXHTTP, PortXHTTPHidden}, model.Trojan: {PortTrojan, PortTrojanHidden},
	model.Hysteria2: {PortHysteria2}, model.Shadowsocks: {PortShadowsocks}, model.AmneziaWG: {PortAmneziaWG}, model.OpenConnect: {PortOpenConnect},
	model.OpenVPN: {PortOpenVPNUDP, PortOpenVPNTCP}, model.Telegram: {PortTelegram},
}

func linksChange(old, wanted Settings, id model.ServiceID) bool {
	if (id == model.Reality || id == model.XHTTP || id == model.Telegram) && old.RealityTarget != wanted.RealityTarget {
		return true
	}
	return slices.ContainsFunc(portsOf[id], func(p PortName) bool { return old.Ports[p] != wanted.Ports[p] })
}

func (s Settings) validate(state State) error {
	seen := map[uint16]bool{53: true, 80: true, 22: true}
	for _, p := range []uint16{state.Local.API, state.Local.Fallback, state.Local.Ingress, state.Local.VayDNS, state.Local.DNSTT, state.Local.DNSProxy} {
		seen[p] = true
	}
	for _, name := range PortNames {
		p := s.Ports[name]
		if p == 0 || seen[p] {
			return fmt.Errorf("%w: %d", ErrPort, p)
		}
		seen[p] = true
		behindCDN := name == PortXHTTPHidden || name == PortTrojanHidden || name == PortPageHidden
		if behindCDN && !slices.Contains(CDNPorts, p) {
			return fmt.Errorf("%w: %d", ErrPort, p)
		}
	}
	if err := errors.Join(s.validateNames(), s.validateOwn(seen)); err != nil {
		return err
	}
	for id := range s.Services {
		if _, ok := model.FindService(id); !ok {
			return model.ErrService
		}
	}
	if !s.Filter.Known() {
		return ErrFilter
	}
	w := s.Weights
	if w.Jitter < 0 || w.Jitter > 100 || w.Loss < 0 || w.Loss > 1000 || w.Better < 0 || w.Better > 0.9 || w.Rounds < 1 || w.Rounds > 100 {
		return ErrWeights
	}
	if s.ShutdownRate < 1<<10 || s.ShutdownRate > 100<<20 {
		return ErrWeights
	}
	if s.HiddenOnly && state.Hidden == nil {
		return ErrNotHidden
	}
	return nil
}

// SaveSettings applies new settings and remembers the old ones for one undo.
func (c *Core) SaveSettings(ctx context.Context, wanted Settings) error {
	if _, err := c.Preview(ctx, wanted); err != nil {
		return err
	}
	old := c.State().Settings
	if err := c.change(ctx, func(s *State) error { s.Settings = wanted.numbered(old); return nil }); err != nil {
		return err
	}
	if err := c.Store.Put(ctx, previousDocument, old); err != nil {
		return err
	}
	return c.Sync(ctx)
}

// Switch turns one service on or off.
func (c *Core) Switch(ctx context.Context, id model.ServiceID, on bool) error {
	service, ok := model.FindService(id)
	if !ok {
		return model.ErrService
	}
	state := c.State()
	if on && service.NeedsDomain && len(state.DNSDomains) == 0 {
		return ErrNeedsDomain
	}
	settings := state.Settings
	settings.Services = maps.Clone(settings.Services)
	settings.Services[id] = on
	return c.SaveSettings(ctx, settings)
}

// CanUndo reports whether the last change of settings can be taken back.
func (c *Core) CanUndo(ctx context.Context) bool {
	var old Settings
	return c.Store.Get(ctx, previousDocument, &old) == nil
}

// Undo takes the last change of settings back.
func (c *Core) Undo(ctx context.Context) error {
	var old Settings
	err := c.Store.Get(ctx, previousDocument, &old)
	if errors.Is(err, store.ErrNotFound) {
		return ErrNoUndo
	}
	if err != nil {
		return err
	}
	old.completePorts(c.State().Settings)
	if err := old.validate(c.State()); err != nil {
		return err
	}
	if err := c.change(ctx, func(s *State) error { s.Settings = old; return nil }); err != nil {
		return err
	}
	if err := c.Store.Delete(ctx, previousDocument); err != nil {
		return err
	}
	return c.Sync(ctx)
}

// SetShutdown turns shutdown mode on or off. Nothing else ever does.
func (c *Core) SetShutdown(ctx context.Context, on bool) error {
	if err := c.change(ctx, func(s *State) error { s.Shutdown = on; return nil }); err != nil {
		return err
	}
	return c.Sync(ctx)
}

// SetUpdateCheck turns the only automatic request to the project on or off.
func (c *Core) SetUpdateCheck(ctx context.Context, on bool) error {
	return c.change(ctx, func(s *State) error { s.UpdateCheck = on; return nil })
}

// SetBackupPlan changes the scheduled backup.
func (c *Core) SetBackupPlan(ctx context.Context, plan BackupPlan) error {
	return c.change(ctx, func(s *State) error { s.Backup = plan; return nil })
}

// NormalizeDomain brings a typed domain into the usual form.
func NormalizeDomain(input string) (string, error) {
	domain := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(input), "."))
	domain = strings.TrimPrefix(domain, "https://")
	domain = strings.TrimSuffix(domain, "/")
	if err := driver.CheckDomain(domain); err != nil {
		return "", ErrDomain
	}
	return domain, nil
}

// ErrDomain is returned for text that is not a domain name.
var ErrDomain = errors.New("this is not a domain name")
