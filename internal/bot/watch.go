package bot

import (
	"context"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"github.com/kazempour-dev/rozaneh/internal/core"
	"github.com/kazempour-dev/rozaneh/internal/model"
	"github.com/kazempour-dev/rozaneh/internal/release"
)

type edgeState string

const (
	edgeGood   edgeState = "good"
	edgeClosed edgeState = "closed"
	edgeAway   edgeState = "away"
)

type edgeLook struct {
	id, name string
	state    edgeState
	// tunnel is the one that carries traffic.
	tunnel string
}

type serviceLook struct {
	name string
	good bool
}

// look is everything that the status shows and that the alerts compare.
type look struct {
	shutdown bool
	services []serviceLook
	edges    []edgeLook
	users    []model.User
	states   map[string]model.State
	devices  int
	// free and size are bytes of the disk.
	free, size int64
}

func (b *Bot) look(ctx context.Context) (look, error) {
	now := b.now()
	l := look{shutdown: b.core.State().Shutdown, states: map[string]model.State{}}
	for _, s := range b.core.Status(ctx).Services {
		if s.On && !s.Closed && !s.NeedsDomain {
			l.services = append(l.services, serviceLook{s.Name, s.Running})
		}
	}
	edges, err := b.core.Edges(ctx)
	if err != nil {
		return l, err
	}
	for _, e := range edges {
		if e.Worked() {
			l.edges = append(l.edges, lookAt(e, now))
		}
	}
	if l.users, err = b.core.Store.Users(ctx); err != nil {
		return l, err
	}
	connected, _ := b.core.Devices()
	for _, u := range l.users {
		l.states[u.ID] = u.StateAt(now)
		l.devices += connected[u.Alias].Devices
	}
	var disk unix.Statfs_t
	if err := unix.Statfs(b.dir, &disk); err != nil {
		return l, err
	}
	l.free, l.size = int64(disk.Bavail)*disk.Bsize, int64(disk.Blocks)*disk.Bsize
	return l, nil
}

func lookAt(e core.Edge, now time.Time) edgeLook {
	l := edgeLook{id: e.ID, name: e.Name, state: edgeAway}
	if !e.Online(now) {
		return l
	}
	l.state = edgeClosed
	for _, p := range e.ParseReport().Paths {
		if p.Active && p.Quality.Alive {
			l.state, l.tunnel = edgeGood, p.Name
		}
	}
	return l
}

func (l look) describe(s speech) string {
	services, edges := []string{}, []string{}
	for _, x := range l.services {
		sign := "🔴 "
		if x.good {
			sign = "🟢 "
		}
		services = append(services, sign+x.name)
	}
	for _, e := range l.edges {
		tunnel := ""
		if e.tunnel != "" {
			tunnel = s.t("tunnel." + e.tunnel)
		}
		edges = append(edges, s.t("status.edge."+string(e.state), "name", e.name, "tunnel", tunnel))
	}
	if len(edges) == 0 {
		edges = append(edges, s.t("status.noEdges"))
	}
	active := 0
	for _, state := range l.states {
		if state == model.Active {
			active++
		}
	}
	text := s.t("status", "version", release.Version, "services", strings.Join(services, "\n"), "edges", strings.Join(edges, "\n"),
		"active", s.n(active), "users", s.n(len(l.users)), "devices", s.n(l.devices), "free", s.size(l.free))
	if l.shutdown {
		text += "\n\n" + s.t("status.shutdown")
	}
	return text
}

const (
	watchEvery = time.Minute
	// patient is how many looks in a row must show a fault before anybody is woken up.
	patient = 4
	// fullDisk is the part of the disk below which the owner should act.
	fullDisk  = 0.05
	mostNames = 20
	settling  = 20 * time.Second
)

// alert is a text that the admins get.
type alert struct {
	key    string
	values func(speech) []string
}

// memory is what the last looks have shown.
type memory struct {
	strikes map[string]int
	raised  map[string]bool
	states  map[string]model.State
}

func newMemory() *memory { return &memory{strikes: map[string]int{}, raised: map[string]bool{}} }

// follow counts a fault. It reports when the fault is certain, and when a certain one is over.
func (m *memory) follow(what string, bad bool) (began, ended bool) {
	if !bad {
		ended = m.raised[what]
		delete(m.raised, what)
		delete(m.strikes, what)
		return false, ended
	}
	m.strikes[what]++
	if m.strikes[what] < patient || m.raised[what] {
		return false, false
	}
	m.raised[what] = true
	return true, false
}

// compare returns what the admins should hear about a new look.
func (m *memory) compare(l look) []alert {
	var list []alert
	add := func(key string, values ...string) {
		list = append(list, alert{key, func(speech) []string { return values }})
	}
	for _, e := range l.edges {
		switch began, ended := m.follow("edge "+e.id, e.state != edgeGood); {
		case began:
			add("alert.edge."+string(e.state), "name", e.name)
		case ended:
			add("alert.edge.back", "name", e.name)
		}
	}
	for _, s := range l.services {
		switch began, ended := m.follow("service "+s.name, !s.good); {
		case began:
			add("alert.service.down", "name", s.name)
		case ended:
			add("alert.service.back", "name", s.name)
		}
	}
	switch began, ended := m.follow("disk", float64(l.free) < fullDisk*float64(l.size)); {
	case began:
		list = append(list, alert{"alert.disk", func(s speech) []string { return []string{"free", s.size(l.free)} }})
	case ended:
		add("alert.disk.back")
	}
	if over := m.over(l); len(over) > 0 {
		list = append(list, alert{"alert.users", func(s speech) []string { return []string{"names", names(s, over)} }})
	}
	return list
}

// over returns the users who could connect at the last look, and have run out of time or data since.
func (m *memory) over(l look) []model.User {
	var list []model.User
	for _, u := range l.users {
		if state := l.states[u.ID]; m.states[u.ID] == model.Active && (state == model.Expired || state == model.Exhausted) {
			list = append(list, u)
		}
	}
	m.states = l.states
	return list
}

func names(s speech, users []model.User) string {
	var lines []string
	for _, u := range users[:min(len(users), mostNames)] {
		lines = append(lines, "👤 "+u.Nickname)
	}
	if more := len(users) - mostNames; more > 0 {
		lines = append(lines, s.t("alert.more", "n", s.n(more)))
	}
	return strings.Join(lines, "\n")
}

// watch tells the admins what has changed for the worse or the better.
func (b *Bot) watch(ctx context.Context) {
	m := newMemory()
	// A server that has just started needs a moment before its services count.
	pause(ctx, settling)
	for ctx.Err() == nil {
		if state := b.core.State(); state.Bot.Alerts && state.Ready {
			b.alert(ctx, m)
		}
		pause(ctx, watchEvery)
	}
}

func (b *Bot) alert(ctx context.Context, m *memory) {
	l, err := b.look(ctx)
	if err != nil {
		return
	}
	for _, a := range m.compare(l) {
		b.sayIn(ctx, a.key, a.values)
	}
	state := b.core.State().Bot
	if version := b.latest(); version != "" && version != state.Told && len(state.Admins) > 0 {
		b.say(ctx, "alert.update", "version", version)
		_ = b.core.SetBot(ctx, func(s *core.Bot) { s.Told = version })
	}
}
