// Package netrule knows which destinations VPN clients must never reach.
package netrule

import (
	"errors"
	"net/netip"
	"slices"
	"syscall"
)

// ErrForbidden is returned for destinations that clients must not reach.
var ErrForbidden = errors.New("this destination is not allowed")

// AllowPublicOnly is a net.Dialer control function. It sees the final address,
// so a name that resolves to a private address does not get through.
func AllowPublicOnly(_, address string, _ syscall.RawConn) error {
	target, err := netip.ParseAddrPort(address)
	if err != nil || IsPrivate(target.Addr()) || slices.Contains(SMTP, target.Port()) {
		return ErrForbidden
	}
	return nil
}

// Private lists the networks that VPN clients must never reach: the server
// itself, private and shared networks, link-local addresses with the metadata
// services of clouds, and ranges that are not for ordinary traffic.
var Private = prefixes(
	"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12",
	"192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "192.168.0.0/16", "198.18.0.0/15",
	"198.51.100.0/24", "203.0.113.0/24", "224.0.0.0/4", "240.0.0.0/4",
	"::/127", "64:ff9b:1::/48", "100::/64", "2001:db8::/32", "fc00::/7", "fe80::/10", "ff00::/8",
)

// mapped networks carry an IPv4 address inside an IPv6 address.
var mapped = prefixes("::ffff:0:0/96", "64:ff9b::/96", "2002::/16")

// SMTP lists the ports that are blocked against spam.
var SMTP = []uint16{25, 465, 587}

// IsPrivate reports whether a VPN client must not reach the address.
func IsPrivate(addr netip.Addr) bool {
	addr = addr.Unmap().WithZone("")
	for _, p := range Private {
		if p.Contains(addr) {
			return true
		}
	}
	if !addr.Is6() {
		return false
	}
	raw := addr.As16()
	switch {
	case mapped[1].Contains(addr):
		return IsPrivate(netip.AddrFrom4([4]byte(raw[12:])))
	case mapped[2].Contains(addr):
		return IsPrivate(netip.AddrFrom4([4]byte(raw[2:6])))
	}
	return false
}

func prefixes(texts ...string) []netip.Prefix {
	list := make([]netip.Prefix, len(texts))
	for i, t := range texts {
		list[i] = netip.MustParsePrefix(t)
	}
	return list
}
