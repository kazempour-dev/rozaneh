package core

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/netip"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/agent"
	"github.com/kazempour-dev/rozaneh/internal/certs"
	"github.com/kazempour-dev/rozaneh/internal/driver"
	"github.com/kazempour-dev/rozaneh/internal/model"
	"github.com/kazempour-dev/rozaneh/internal/release"
	"github.com/kazempour-dev/rozaneh/internal/store"
)

// Names of the sealed documents in the database.
const (
	stateDocument    = "server"
	previousDocument = "settings.previous"
)

// ErrNoUndo is returned when there is no change to undo.
var ErrNoUndo = errors.New("there is nothing to undo")

// Agent does what needs root.
type Agent interface {
	Apply(ctx context.Context, d agent.Desired) (agent.Report, error)
	Usage(ctx context.Context) (agent.Traffic, error)
	Services(ctx context.Context) (map[string]bool, error)
	Update(ctx context.Context, version string) error
	Rollback(ctx context.Context) error
	UpdateStatus(ctx context.Context) (release.Status, error)
}

// Config comes from the file that the installer writes.
type Config struct {
	// Listen is the port of the panel.
	Listen uint16 `json:"listen"`
	// Bind limits the panel to one address. Empty means all.
	Bind string `json:"bind,omitempty"`
	// Path hides the panel. It starts and ends with a slash.
	Path string `json:"path"`
	// Address is the public address of the server.
	Address netip.Addr `json:"address"`
	// Database is a PostgreSQL address, or empty for SQLite.
	Database string `json:"database,omitempty"`
	// ACME, Cloudflare, Telegram, Resolvers, RealityTargets and Releases replace public services, for tests and closed networks.
	ACME           certs.ACME `json:"acme,omitzero"`
	Cloudflare     string     `json:"cloudflare,omitempty"`
	Telegram       string     `json:"telegram,omitempty"`
	Resolvers      []string   `json:"resolvers,omitempty"`
	RealityTargets []string   `json:"realityTargets,omitempty"`
	Releases       string     `json:"releases,omitempty"`
}

// Core is the heart of the panel.
type Core struct {
	Store  *store.Store
	Config Config
	agent  Agent
	now    func() time.Time

	mu    sync.Mutex
	state State

	syncing sync.Mutex
	watch   watch
	// owed is traffic that could not be stored yet, by alias. Only poll uses it.
	owed map[string]int64
	kick chan struct{}
	// Changed is called after every change that edges must learn about.
	Changed func()
	hashes  sync.Map
	// behind lists the domains behind a CDN since the last Sync.
	behind atomic.Pointer[[]Hidden]
}

// watch is what the panel shows about the running services. It lives in memory only.
type watch struct {
	sync.Mutex
	report  agent.Report
	failure string
	// upkeep is why the last renewal of certificates and address ranges failed.
	upkeep  error
	running map[string]bool
	devices map[string]Connected
	// strikes counts how often in a row a user had too many devices.
	strikes map[string]int
	blocked map[string]time.Time
	lit     map[model.ServiceID]time.Time
	applied string
}

// New loads the state, or makes one on the first start.
func New(ctx context.Context, s *store.Store, config Config, a Agent) (*Core, error) {
	c := &Core{Store: s, Config: config, agent: a, now: time.Now, kick: make(chan struct{}, 1), owed: map[string]int64{}, Changed: func() {}}
	c.watch.devices, c.watch.strikes = map[string]Connected{}, map[string]int{}
	c.watch.blocked, c.watch.lit = map[string]time.Time{}, map[model.ServiceID]time.Time{}
	err := s.Get(ctx, stateDocument, &c.state)
	if errors.Is(err, store.ErrNotFound) {
		if c.state, err = newState(); err != nil {
			return nil, err
		}
		c.state.Address = config.Address
		err = s.Put(ctx, stateDocument, c.state)
	}
	if err != nil {
		return nil, err
	}
	if config.Address.IsValid() && config.Address != c.state.Address {
		if c.state.Ready {
			c.state.Moved = &Relocation{From: c.state.Address, To: config.Address}
		}
		c.state.Address = config.Address
	}
	c.state.Listen, c.state.Path = config.Listen, config.Path
	c.state.assignPorts()
	if err := c.offer(ctx, c.state.addMissing()); err != nil {
		return nil, err
	}
	c.state.Recommended.completePorts(c.state.Settings)
	return c, s.Put(ctx, stateDocument, c.state)
}

// offer puts the services of a new version into the bundles that had them from
// the start in that version, so that people need nothing but their old page.
func (c *Core) offer(ctx context.Context, fresh []model.ServiceID) error {
	if len(fresh) == 0 {
		return nil
	}
	stored, err := c.bundles(ctx)
	if err != nil {
		return err
	}
	for _, usual := range model.BuiltinBundles() {
		b, ok := stored[usual.ID]
		for _, id := range fresh {
			if ok && !usual.All && usual.Includes(id) && !b.Includes(id) {
				b.Services = append(b.Services, id)
			}
		}
		if ok && len(b.Services) > len(stored[usual.ID].Services) {
			if err := c.Store.SaveBundle(ctx, b); err != nil {
				return err
			}
		}
	}
	return nil
}

// State returns a copy of the state.
func (c *Core) State() State {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state.clone()
}

func (s State) clone() State {
	s.Settings, s.Recommended = s.Settings.clone(), s.Recommended.clone()
	s.Paths = maps.Clone(s.Paths)
	s.DNSDomains = append([]DNSDomain(nil), s.DNSDomains...)
	s.Plans, s.Bot.Admins = slices.Clone(s.Plans), slices.Clone(s.Bot.Admins)
	if s.Hidden != nil {
		hidden := *s.Hidden
		s.Hidden = &hidden
	}
	return s
}

func (s Settings) clone() Settings {
	s.Services, s.Ports, s.Names, s.Own = maps.Clone(s.Services), maps.Clone(s.Ports), maps.Clone(s.Names), slices.Clone(s.Own)
	return s
}

// change edits the state in one step and stores it.
func (c *Core) change(ctx context.Context, edit func(*State) error) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	next := c.state.clone()
	if err := edit(&next); err != nil {
		return err
	}
	if err := c.Store.Put(ctx, stateDocument, next); err != nil {
		return err
	}
	c.state = next
	return nil
}

// Audit notes what an administrator has done.
func (c *Core) Audit(ctx context.Context, actor, action, subject string) {
	_ = c.Store.Audit(ctx, store.AuditEntry{At: c.now(), Actor: actor, Action: action, Subject: subject})
}

// Sync brings the server to the wanted state.
func (c *Core) Sync(ctx context.Context) error {
	c.syncing.Lock()
	defer c.syncing.Unlock()
	state := c.State()
	desired := agent.Desired{OpenPorts: c.panelPorts()}
	live := ""
	if state.Ready {
		var err error
		if desired, live, err = c.desired(ctx, state); err != nil {
			return err
		}
	}
	edges, err := c.Edges(ctx)
	if err != nil {
		return err
	}
	report, err := c.agent.Apply(ctx, desired)
	// The firewall protects the pages before they open.
	domains := state.domains(edges)
	c.behind.Store(&domains)
	c.watch.Lock()
	c.watch.report, c.watch.failure = report, ""
	if err != nil {
		// The next poll sees that nothing was applied and tries again.
		c.watch.failure, c.watch.applied = err.Error(), "-"
	} else {
		c.watch.applied = live
	}
	c.watch.Unlock()
	c.Changed()
	if err == nil {
		err = problems(report)
	}
	if err != nil {
		return fmt.Errorf("%w: %w", ErrServices, err)
	}
	return nil
}

// ErrServices is returned when a change is stored but a service does not follow.
var ErrServices = errors.New("the change is stored, but the services did not follow")

func problems(r agent.Report) error {
	var errs []error
	if r.Error != "" {
		errs = append(errs, errors.New(r.Error))
	}
	for _, u := range r.Units {
		if !u.OK {
			errs = append(errs, fmt.Errorf("%s: %s", u.Unit, u.Error))
		}
	}
	return errors.Join(errs...)
}

// SyncSoon asks for a Sync in the background.
func (c *Core) SyncSoon() {
	select {
	case c.kick <- struct{}{}:
	default:
	}
}

const (
	pollEvery = 20 * time.Second
	// strikesToBlock is how many polls in a row must show too many devices. It
	// lasts longer than an old connection counts after a phone has changed its network.
	strikesToBlock = 5
	blockTime      = 5 * time.Minute
	litTime        = 90 * time.Second
)

// Run follows traffic, quotas and expiry until the context ends.
func (c *Core) Run(ctx context.Context) {
	c.SyncSoon()
	ticker := time.NewTicker(pollEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.kick:
			_ = c.Sync(ctx)
		case <-ticker.C:
			c.poll(ctx)
		}
	}
}

func (c *Core) poll(ctx context.Context) {
	if !c.State().Ready {
		return
	}
	traffic, err := c.agent.Usage(ctx)
	if err != nil {
		c.failed(err)
		return
	}
	running, _ := c.agent.Services(ctx)
	seen, err := c.storeUsage(ctx, traffic.Users)
	if err != nil {
		c.failed(err)
		return
	}
	users, err := c.Store.Users(ctx)
	if err != nil {
		c.failed(err)
		return
	}
	now := c.now()
	for i := range users {
		if users[i].RollPeriod(now) {
			_ = c.Store.SavePeriod(ctx, users[i])
		}
		if seen[users[i].Alias] && users[i].Begin(now.UTC()) {
			if err := c.Store.SaveUser(ctx, users[i]); err != nil {
				c.failed(err)
				return
			}
		}
	}
	c.watch.Lock()
	c.watch.failure = ""
	c.watch.running = running
	for service, bytes := range traffic.Services {
		if bytes > 0 {
			c.watch.lit[service] = now
		}
	}
	c.countDevices(users, traffic.Users)
	applied := c.watch.applied
	c.watch.Unlock()
	if signature(c.liveUsers(users)) != applied {
		_ = c.Sync(ctx)
	}
}

// failed shows a problem in the overview until the next poll that works.
func (c *Core) failed(err error) {
	c.watch.Lock()
	defer c.watch.Unlock()
	c.watch.failure = err.Error()
}

// storeUsage adds up the traffic of the users. The agent tells it only once, so
// whatever cannot be stored, for example on a full disk, waits for the next time.
// It returns who has moved data.
func (c *Core) storeUsage(ctx context.Context, usage map[string]agent.Usage) (map[string]bool, error) {
	for alias, u := range usage {
		if moved := u.Up + u.Down; moved > 0 {
			c.owed[alias] += moved
		}
	}
	seen := map[string]bool{}
	for alias, bytes := range c.owed {
		if err := c.Store.AddUsage(ctx, alias, bytes); err != nil {
			return nil, err
		}
		seen[alias] = true
		delete(c.owed, alias)
	}
	return seen, nil
}

func (c *Core) countDevices(users []model.User, usage map[string]agent.Usage) {
	clear(c.watch.devices)
	for _, u := range users {
		now := usage[u.Alias]
		c.watch.devices[u.Alias] = Connected{Devices: now.Devices, Relayed: now.Relayed}
		if now.Fresh <= u.Devices {
			delete(c.watch.strikes, u.Alias)
			continue
		}
		c.watch.strikes[u.Alias]++
		if c.watch.strikes[u.Alias] >= strikesToBlock {
			c.watch.blocked[u.Alias] = c.now().Add(blockTime)
			delete(c.watch.strikes, u.Alias)
		}
	}
}

// liveUsers returns the users who may connect now.
func (c *Core) liveUsers(all []model.User) []model.User {
	now := c.now()
	c.watch.Lock()
	defer c.watch.Unlock()
	var live []model.User
	for _, u := range all {
		until, blocked := c.watch.blocked[u.Alias]
		if blocked && now.After(until) {
			delete(c.watch.blocked, u.Alias)
			blocked = false
		}
		if u.StateAt(now) == model.Active && !blocked {
			live = append(live, u)
		}
	}
	return live
}

func signature(users []model.User) string {
	text := ""
	for _, u := range users {
		text += u.Alias + " "
	}
	return text
}

// ServiceStatus is one line of the overview.
type ServiceStatus struct {
	ID         model.ServiceID  `json:"id"`
	Name       string           `json:"name"`
	Resistance model.Resistance `json:"resistance"`
	On         bool             `json:"on"`
	// Running is true when all units of the service are healthy.
	Running bool `json:"running"`
	// Busy is true when the service has moved data in the last moments.
	Busy bool `json:"busy"`
	// NeedsDomain is true when the service waits for a domain.
	NeedsDomain bool `json:"needsDomain"`
	Hidden      bool `json:"hidden"`
	Exposed     bool `json:"exposed"`
	// Closed is true when the service would show the address of a hidden server, and so rests.
	Closed bool `json:"closed"`
}

// Status sums up the running services.
type Status struct {
	Services []ServiceStatus `json:"services"`
	Problems []string        `json:"problems"`
}

// Status returns what the panel knows about the services now.
func (c *Core) Status(ctx context.Context) Status {
	state := c.State()
	running, err := c.agent.Services(ctx)
	c.watch.Lock()
	defer c.watch.Unlock()
	result := Status{Problems: []string{}}
	for _, s := range model.Catalogue {
		status := ServiceStatus{ID: s.ID, Name: s.Name, Resistance: s.Resistance, On: state.on(s.ID)}
		status.Hidden = s.Hideable && state.Hidden != nil && status.On
		status.Exposed = state.open(s.ID)
		status.NeedsDomain = s.NeedsDomain && len(state.DNSDomains) == 0
		status.Closed = status.On && !status.Hidden && !status.Exposed
		status.Running = status.On && (status.Hidden || status.Exposed) && !status.NeedsDomain && allRunning(running, unitsOf(s.ID))
		status.Busy = status.Running && c.now().Sub(c.watch.lit[s.ID]) < litTime
		result.Services = append(result.Services, status)
	}
	if err != nil {
		result.Problems = append(result.Problems, err.Error())
	}
	if c.watch.failure != "" {
		result.Problems = append(result.Problems, c.watch.failure)
	}
	if c.watch.upkeep != nil {
		result.Problems = append(result.Problems, c.watch.upkeep.Error())
	}
	if err := problems(c.watch.report); err != nil {
		result.Problems = append(result.Problems, err.Error())
	}
	return result
}

func allRunning(running map[string]bool, units []string) bool {
	for _, u := range units {
		if !running[u] {
			return false
		}
	}
	return true
}

// Connected tells how many devices of a user are connected now.
type Connected struct {
	Devices int
	// Relayed is how many of them come through a server in Iran.
	Relayed int
}

// Devices returns the connected devices of each user, by alias, and who is held back for having too many.
func (c *Core) Devices() (connected map[string]Connected, blocked map[string]bool) {
	c.watch.Lock()
	defer c.watch.Unlock()
	blocked = map[string]bool{}
	for alias, until := range c.watch.blocked {
		blocked[alias] = c.now().Before(until)
	}
	return maps.Clone(c.watch.devices), blocked
}

func endpoint(network string, port uint16) driver.Endpoint {
	return driver.Endpoint{Network: network, Address: netip.AddrPortFrom(netip.IPv4Unspecified(), port)}
}
