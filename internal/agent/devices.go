package agent

import (
	"bytes"
	"crypto/sha256"
	"net/netip"
	"regexp"
	"slices"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/device"
	"github.com/kazempour-dev/rozaneh/internal/model"
	"github.com/kazempour-dev/rozaneh/internal/relay"
)

// freshTime is how lately a device must have done something to count against
// the limit. A phone that changes from Wi-Fi to mobile data leaves an old
// connection behind for minutes, and must not count twice.
const freshTime = time.Minute

// family groups the ways to recognise a device.
type family int

const (
	// session is a login of a VPN, which stands for one device.
	session family = iota
	ipv4
	ipv6
)

// mark stands for an address or a session. It is a hash with a salt that
// exists in memory only.
type mark [sha256.Size]byte

// sighting is one connected device.
type sighting struct {
	family family
	ways   []device.Way
	since  time.Time
	// from is the mark of the address.
	from mark
	// says is how the app introduced itself to the service, if it did.
	says device.Kind
	// fresh devices have done something lately.
	fresh bool
	// relayed devices come through a server in Iran.
	relayed bool
	// last is when the newest connection of an address began.
	last time.Time
	// gone addresses have no open connection now. Apps open short ones all the
	// time, so an address still counts against the limit until freshTime is over.
	gone bool
}

// carry keeps the addresses that are too young to be forgotten.
func carry(seen map[string]map[mark]sighting) map[string]map[mark]sighting {
	kept := map[string]map[mark]sighting{}
	for alias, sightings := range seen {
		for hash, s := range sightings {
			if s.family == session || time.Since(s.last) >= freshTime {
				continue
			}
			if kept[alias] == nil {
				kept[alias] = map[mark]sighting{}
			}
			s.gone = true
			kept[alias][hash] = s
		}
	}
	return kept
}

// tally counts the devices of one user. The same phone can use IPv4 and IPv6
// at once, so only the larger group counts.
func tally(seen map[mark]sighting, counts func(sighting) bool) int {
	var n [3]int
	for _, s := range seen {
		if counts(s) {
			n[s.family]++
		}
	}
	return n[session] + max(n[ipv4], n[ipv6])
}

// mark makes the mark of a key.
func (c *counters) mark(key string) mark {
	return sha256.Sum256(append(c.salt[:], key...))
}

// remember adds a sighting to those of this time. One address can use several ways.
func (c *counters) remember(alias string, at mark, s sighting) {
	if c.seen[alias] == nil {
		c.seen[alias] = map[mark]sighting{}
	}
	s.since = time.Now()
	if old, known := c.before[alias][at]; known {
		s.since = old.since
	}
	if other, known := c.seen[alias][at]; known && !other.gone {
		for _, w := range other.ways {
			if !slices.Contains(s.ways, w) {
				s.ways = append(s.ways, w)
			}
		}
		s.fresh = s.fresh || other.fresh
		if other.last.After(s.last) {
			s.last = other.last
		}
	}
	c.seen[alias][at] = s
}

// session remembers a login of a VPN, which comes from the given peer.
func (c *counters) session(alias, key string, way model.ServiceID, peer string, says device.Kind) {
	s := sighting{fresh: true, ways: []device.Way{device.Way(way)}, says: says}
	if a := addressOf(peer); a.IsValid() {
		s.relayed = relay.Devices.Contains(a)
		s.from, _ = c.place(a)
	}
	c.remember(alias, c.mark(key), s)
}

// address remembers a device by where it comes from.
func (c *counters) address(alias string, way device.Way, a netip.Addr, last time.Time) {
	from, family := c.place(a)
	c.remember(alias, from, sighting{
		family: family, ways: []device.Way{way}, from: from, last: last,
		fresh: time.Since(last) < freshTime, relayed: relay.Devices.Contains(a.Unmap()),
	})
}

// place returns the mark of an address.
func (c *counters) place(a netip.Addr) (mark, family) {
	a = a.Unmap().WithZone("")
	if a.Is6() {
		// A device changes the second half of its IPv6 address all the time.
		prefix, _ := a.Prefix(64)
		return c.mark(prefix.Addr().String()), ipv6
	}
	return c.mark(a.String()), ipv4
}

var dotted = regexp.MustCompile(`\d+\.\d+\.\d+\.\d+`)

// addressOf reads the address of a peer. The cores write addresses in many
// forms, but those of the ingress are always IPv4 inside.
func addressOf(peer string) netip.Addr {
	if a, err := netip.ParseAddr(dotted.FindString(peer)); err == nil {
		return a
	}
	if a, err := netip.ParseAddrPort(peer); err == nil {
		return a.Addr()
	}
	a, _ := netip.ParseAddr(peer)
	return a
}

// list describes the connected devices of one user, in the order in which they came.
func (c *counters) list(alias string) []device.Online {
	group := ipv4
	only := func(f family) func(sighting) bool {
		return func(s sighting) bool { return s.family == f && !s.gone }
	}
	if tally(c.seen[alias], only(ipv6)) > tally(c.seen[alias], only(ipv4)) {
		group = ipv6
	}
	type entry struct {
		at mark
		device.Online
	}
	var entries []entry
	for at, s := range c.seen[alias] {
		if s.gone || (s.family != session && s.family != group) {
			continue
		}
		ways := slices.Sorted(slices.Values(s.ways))
		kinds := c.met.at(alias, s.from)
		if s.says != (device.Kind{}) {
			kinds = []device.Kind{s.says}
		}
		entries = append(entries, entry{at, device.Online{Kinds: kinds, Ways: ways, Relayed: s.relayed, Since: s.since.UTC().Truncate(time.Second)}})
	}
	slices.SortFunc(entries, func(a, b entry) int {
		if d := a.Since.Compare(b.Since); d != 0 {
			return d
		}
		return bytes.Compare(a.at[:], b.at[:])
	})
	devices := make([]device.Online, len(entries))
	for i, e := range entries {
		devices[i] = e.Online
	}
	return devices
}

const (
	// metTime is how long an app is remembered. Apps ask for their links twice a day.
	metTime = 48 * time.Hour
	// metMost is how many apps of one user are remembered.
	metMost = 30
)

// meeting is an app or a browser that has opened a personal link.
type meeting struct {
	from mark
	kind device.Kind
	last time.Time
}

// meetings keep the apps of each user, in memory only.
type meetings map[string][]meeting

func (m meetings) add(alias string, x meeting) {
	list := slices.DeleteFunc(m[alias], func(old meeting) bool {
		return time.Since(old.last) > metTime || (old.from == x.from && old.kind == x.kind)
	})
	if len(list) >= metMost {
		list = list[1:]
	}
	m[alias] = append(list, x)
}

// at returns the apps that were met at a place, or the browsers if there was no app.
func (m meetings) at(alias string, from mark) []device.Kind {
	apps, browsers := []device.Kind{}, []device.Kind{}
	for _, x := range m[alias] {
		switch {
		case x.from != from || time.Since(x.last) > metTime:
		case x.kind.App != "":
			apps = append(apps, x.kind)
		default:
			browsers = append(browsers, x.kind)
		}
	}
	if len(apps) > 0 {
		return apps
	}
	return browsers
}

// Meeting tells the agent from where an app has opened the personal link of a user.
type Meeting struct {
	Alias   string      `json:"alias"`
	Address netip.Addr  `json:"address"`
	Kind    device.Kind `json:"kind"`
}

// Meet remembers the kind of a device. The address is turned into a mark at once.
func (a *Agent) Meet(m Meeting) {
	c := &a.usage
	c.mu.Lock()
	defer c.mu.Unlock()
	c.start()
	from, _ := c.place(m.Address)
	c.met.add(m.Alias, meeting{from, m.Kind, time.Now()})
}
