package netrule

import (
	"errors"
	"net/netip"
	"testing"
)

func TestIsPrivate(t *testing.T) {
	for addr, want := range map[string]bool{
		"127.0.0.1": true, "169.254.169.254": true, "10.1.2.3": true, "100.100.100.200": true,
		"::1": true, "::ffff:127.0.0.1": true, "fd00::1": true, "fe80::1%eth0": true,
		"64:ff9b::a9fe:a9fe": true, "2002:7f00:1::": true, "0.0.0.0": true, "::": true,
		"1.1.1.1": false, "2606:4700::1111": false, "64:ff9b::101:101": false,
	} {
		if got := IsPrivate(netip.MustParseAddr(addr)); got != want {
			t.Errorf("%s: got %v", addr, got)
		}
	}
}

func TestAllowPublicOnly(t *testing.T) {
	for address, allowed := range map[string]bool{
		"1.1.1.1:443": true, "[2606:4700::1111]:443": true,
		"127.0.0.1:80": false, "1.1.1.1:25": false, "[::1]:22": false, "nonsense": false,
	} {
		if err := AllowPublicOnly("tcp", address, nil); errors.Is(err, ErrForbidden) == allowed {
			t.Errorf("%s: %v", address, err)
		}
	}
}
