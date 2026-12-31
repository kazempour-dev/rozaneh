package agent

import (
	"crypto/sha256"
	"net/netip"
	"regexp"
	"time"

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

// sighting is one connected device.
type sighting struct {
	family family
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
func carry(seen map[string]map[[sha256.Size]byte]sighting) map[string]map[[sha256.Size]byte]sighting {
	kept := map[string]map[[sha256.Size]byte]sighting{}
	for alias, sightings := range seen {
		for hash, s := range sightings {
			if s.family == session || time.Since(s.last) >= freshTime {
				continue
			}
			if kept[alias] == nil {
				kept[alias] = map[[sha256.Size]byte]sighting{}
			}
			s.gone = true
			kept[alias][hash] = s
		}
	}
	return kept
}

// tally counts the devices of one user. The same phone can use IPv4 and IPv6
// at once, so only the larger group counts.
func tally(seen map[[sha256.Size]byte]sighting, counts func(sighting) bool) int {
	var n [3]int
	for _, s := range seen {
		if counts(s) {
			n[s.family]++
		}
	}
	return n[session] + max(n[ipv4], n[ipv6])
}

// device remembers a device under a salted hash of its key.
func (c *counters) device(alias, key string, s sighting) {
	hash := sha256.Sum256(append(c.salt[:], key...))
	if c.seen[alias] == nil {
		c.seen[alias] = map[[sha256.Size]byte]sighting{}
	}
	c.seen[alias][hash] = s
}

// address remembers a device by where it comes from.
func (c *counters) address(alias string, a netip.Addr, last time.Time) {
	a = a.Unmap()
	s := sighting{family: ipv4, fresh: time.Since(last) < freshTime, relayed: relay.Devices.Contains(a), last: last}
	if a.Is6() {
		// A device changes the second half of its IPv6 address all the time.
		prefix, _ := a.Prefix(64)
		a, s.family = prefix.Addr(), ipv6
	}
	c.device(alias, a.String(), s)
}

var dotted = regexp.MustCompile(`\d+\.\d+\.\d+\.\d+`)

// relayed finds out whether a peer comes through an edge. The cores write
// addresses in many forms, but those of the ingress are always IPv4 inside.
func relayed(peer string) bool {
	a, err := netip.ParseAddr(dotted.FindString(peer))
	return err == nil && relay.Devices.Contains(a)
}
