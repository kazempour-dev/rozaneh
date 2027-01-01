package netrule

import "net/netip"

// Filter says which names a public resolver refuses for everybody.
type Filter string

// The filters. Cloudflare keeps the list of harmful sites, and AdGuard the one with advertisements too.
const (
	NoFilter Filter = ""
	Malware  Filter = "malware"
	Ads      Filter = "ads"
)

// Resolvers returns the addresses of the resolver, IPv4 first, or nothing without a filter.
func (f Filter) Resolvers() []netip.Addr {
	switch f {
	case Malware:
		return []netip.Addr{netip.MustParseAddr("1.1.1.2"), netip.MustParseAddr("2606:4700:4700::1112")}
	case Ads:
		return []netip.Addr{netip.MustParseAddr("94.140.14.14"), netip.MustParseAddr("2a10:50c0::ad1:ff")}
	case NoFilter:
	}
	return nil
}

// Known reports whether the filter exists.
func (f Filter) Known() bool { return f == NoFilter || len(f.Resolvers()) > 0 }
