package core

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/kazempour-dev/rozaneh/internal/driver"
	"github.com/kazempour-dev/rozaneh/internal/driver/xray"
	"github.com/kazempour-dev/rozaneh/internal/links"
	"github.com/kazempour-dev/rozaneh/internal/model"
	"github.com/kazempour-dev/rozaneh/internal/relay"
	"github.com/kazempour-dev/rozaneh/internal/secret"
)

// ConfigMode tells which configurations users get.
type ConfigMode string

// The modes. An empty one is ConfigsAutomatic.
const (
	// ConfigsAutomatic leaves everything to Rozaneh.
	ConfigsAutomatic ConfigMode = "automatic"
	// ConfigsBoth adds those of the owner.
	ConfigsBoth ConfigMode = "both"
	// ConfigsManual gives the owner's in place of the ready-made ones of the same kind.
	ConfigsManual ConfigMode = "manual"
)

// OwnConfig is a configuration that the owner puts together by hand.
type OwnConfig struct {
	// ID and Slot are given by the server.
	ID   string `json:"id,omitempty"`
	Slot uint16 `json:"slot,omitempty"`
	Name string `json:"name"`
	On   bool   `json:"on"`
	Port uint16 `json:"port"`
	xray.Shape
	// Site is the host whose look REALITY borrows, as host:port.
	Site string `json:"site,omitempty"`
	// Fingerprint is the browser whose handshake apps imitate.
	Fingerprint string `json:"fingerprint,omitempty" enum:"chrome,firefox,safari,edge,ios"`
}

const (
	maxOwn     = 20
	maxName    = 40
	maxWebsite = 200
)

// Errors that the panel explains in words.
var (
	ErrName    = errors.New("a name has at most 40 characters on one line, without |")
	ErrWebsite = errors.New("the address of the website must start with https://")
	ErrOwnNone = errors.New("switch at least one own configuration on")
)

var fingerprints = []string{"chrome", "firefox", "safari", "edge", "ios"}

func (o OwnConfig) portName() PortName { return PortName("own-" + o.ID) }

func (o OwnConfig) network() []string {
	if o.Protocol == xray.Shadowsocks {
		return []string{"tcp", "udp"}
	}
	return []string{"tcp"}
}

func (s Settings) ownConfig(name PortName) (OwnConfig, bool) {
	id, ok := strings.CutPrefix(string(name), "own-")
	if !ok {
		return OwnConfig{}, false
	}
	i := slices.IndexFunc(s.Own, func(o OwnConfig) bool { return o.ID == id })
	if i < 0 {
		return OwnConfig{}, false
	}
	return s.Own[i], true
}

// numbered gives new configurations an identity, and keeps that of the others.
func (s Settings) numbered(old Settings) Settings {
	s = s.clone()
	used := map[uint16]bool{}
	for i := range s.Own {
		o := &s.Own[i]
		if was, ok := old.ownConfig(o.portName()); ok {
			o.Slot = was.Slot
			used[o.Slot] = true
		} else {
			o.ID = ""
		}
	}
	for i := range s.Own {
		o := &s.Own[i]
		if o.ID != "" {
			continue
		}
		o.ID = secret.Word(8)
		for used[o.Slot] {
			o.Slot++
		}
		used[o.Slot] = true
	}
	return s
}

func checkName(name string) error {
	if !model.OneLine(name, maxName) || strings.Contains(name, "|") {
		return ErrName
	}
	return nil
}

func (s Settings) validateNames() error {
	errs := []error{checkName(s.Brand)}
	for id, name := range s.Names {
		if _, ok := model.FindService(id); !ok {
			return model.ErrService
		}
		errs = append(errs, checkName(name))
	}
	if s.Website != "" {
		u, err := url.Parse(s.Website)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || len(s.Website) > maxWebsite || strings.ContainsAny(s.Website, " \r\n") {
			errs = append(errs, ErrWebsite)
		}
	}
	return errors.Join(errs...)
}

// validateOwn checks the configurations of the owner. Their ports join those that are seen.
func (s Settings) validateOwn(seen map[uint16]bool) error {
	if len(s.Own) > maxOwn || !slices.Contains([]ConfigMode{"", ConfigsAutomatic, ConfigsBoth, ConfigsManual}, s.Configs) {
		return xray.ErrOwn
	}
	on := false
	for _, o := range s.Own {
		if o.Name == "" {
			return ErrName
		}
		if err := errors.Join(checkName(o.Name), o.Validate()); err != nil {
			return err
		}
		if o.Port == 0 || seen[o.Port] {
			return fmt.Errorf("%w: %d", ErrPort, o.Port)
		}
		seen[o.Port] = true
		if o.Protocol != xray.Shadowsocks && !slices.Contains(fingerprints, o.Fingerprint) {
			return xray.ErrOwn
		}
		if (o.Security == xray.WithReality) != (o.Site != "") {
			return ErrTarget
		}
		on = on || o.On
	}
	if s.Configs == ConfigsManual && !on {
		return ErrOwnNone
	}
	return nil
}

// checkSites makes sure that REALITY can borrow the handshake of every new site.
func (s Settings) checkSites(ctx context.Context, old Settings) error {
	known := []string{old.RealityTarget}
	for _, o := range old.Own {
		known = append(known, o.Site)
	}
	for _, site := range append([]string{s.RealityTarget}, sites(s.Own)...) {
		if slices.Contains(known, site) {
			continue
		}
		if err := checkTarget(ctx, site); err != nil {
			return err
		}
		known = append(known, site)
	}
	return nil
}

func sites(list []OwnConfig) []string {
	var result []string
	for _, o := range list {
		if o.Site != "" {
			result = append(result, o.Site)
		}
	}
	return result
}

// own lists the configurations of the owner that run now.
func (s *State) own() []OwnConfig {
	if s.Settings.HiddenOnly || (s.Settings.Configs != ConfigsBoth && s.Settings.Configs != ConfigsManual) {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(s.Settings.Own), func(o OwnConfig) bool { return !o.On })
}

func (s *State) ownParams(certificate xray.Certificate) []xray.Own {
	var list []xray.Own
	for _, o := range s.own() {
		p := xray.Own{ID: o.ID, Port: o.Port, Shape: o.Shape}
		switch {
		case o.Protocol == xray.Shadowsocks:
			p.Key = s.ShadowsocksKey
		case o.Security == xray.WithReality:
			p.RealityKeys = xray.RealityKeys{Target: o.Site, PrivateKey: s.Reality.Private, ShortID: s.Reality.ShortID}
		default:
			p.Certificate = certificate
		}
		list = append(list, p)
	}
	return list
}

func (s *State) ownLinks(tls links.TLS) []links.Own {
	var list []links.Own
	for _, o := range s.own() {
		p := links.Own{Name: o.Name, Port: o.Port, Shape: o.Shape, Fingerprint: o.Fingerprint, TLS: tls, Key: s.ShadowsocksKey}
		host, _, _ := strings.Cut(o.Site, ":")
		p.Reality = links.Reality{ServerName: host, PublicKey: s.Reality.Public, ShortID: s.Reality.ShortID}
		list = append(list, p)
	}
	return list
}

// firstOwn leaves room for more ready-made services. Every own configuration has two numbers, for TCP and UDP.
const firstOwn = relay.FirstService + 100

// relayed lists everything that edges can offer: the ready-made services and the running ones of the owner.
func (s *State) relayed() []relayed {
	list := slices.Clone(relayedServices)
	for _, o := range s.own() {
		for i, network := range o.network() {
			list = append(list, relayed{number: firstOwn + 2*o.Slot + uint16(i), network: network, port: o.portName(), own: true})
		}
	}
	return list
}

// opens reports whether this server offers a service under its own address.
func (s *State) opens(r relayed) bool { return r.own || s.open(r.service) }

// Errors of a username or password that cannot be used.
var (
	ErrUsername = errors.New("a username has 1 to 32 lower-case English letters and digits")
	ErrPassword = errors.New("a password has 8 to 64 English letters, digits and the signs _ . @ ! + = -")
	ErrTaken    = errors.New("another user has this username or password")
)

// login puts the chosen username and password in place. An empty one changes nothing.
func (c *Core) login(ctx context.Context, u *model.User, username, password string) error {
	if username != "" && driver.CheckAlias(username) != nil {
		return ErrUsername
	}
	if password != "" && driver.CheckPassword(password) != nil {
		return ErrPassword
	}
	if username == "" && password == "" {
		return nil
	}
	users, err := c.Store.Users(ctx)
	if err != nil {
		return err
	}
	for _, other := range users {
		if other.ID != u.ID && ((username != "" && other.Alias == username) || (password != "" && other.Credentials.Password == password)) {
			return ErrTaken
		}
	}
	edges, err := c.Edges(ctx)
	if err != nil {
		return err
	}
	if username != "" && slices.ContainsFunc(edges, func(e Edge) bool { return e.Alias == username }) {
		return ErrTaken
	}
	if username != "" {
		u.Alias = username
	}
	if password != "" {
		u.Credentials.Password = password
	}
	return nil
}
