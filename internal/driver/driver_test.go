package driver

import (
	"net/netip"
	"testing"
)

func TestChecks(t *testing.T) {
	for name, err := range map[string]error{
		"alias":  CheckAlias("a b"),
		"secret": CheckSecret("short"),
		"domain": CheckDomain("example.com\nx"),
		"upper":  CheckDomain("Example.com"),
		"path":   CheckPath("/a b/c/d"),
	} {
		if err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if err := CheckDomain("t.example.com"); err != nil {
		t.Error(err)
	}
}

func TestNetworkHosts(t *testing.T) {
	n := Network{V4: netip.MustParsePrefix("10.7.0.0/18"), V6: netip.MustParsePrefix("fd12::/64")}
	if err := n.Validate(); err != nil {
		t.Fatal(err)
	}
	four, six, err := n.Host(300)
	if err != nil || four.String() != "10.7.1.46" || six.String() != "fd12::12e" {
		t.Errorf("got %s %s %v", four, six, err)
	}
	if _, _, err := n.Host(1 << 14); err == nil {
		t.Error("a slot outside of the network was accepted")
	}
	public := Network{V4: netip.MustParsePrefix("8.8.0.0/18"), V6: n.V6}
	if public.Validate() == nil {
		t.Error("a public network was accepted")
	}
}
