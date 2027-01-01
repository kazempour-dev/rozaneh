package firewall

import (
	"net/netip"
	"strings"
	"testing"
)

func ranges(list ...string) []netip.Prefix {
	var result []netip.Prefix
	for _, p := range list {
		result = append(result, netip.MustParsePrefix(p))
	}
	return result
}

func TestCDNPorts(t *testing.T) {
	for name, c := range map[string]struct {
		ranges []netip.Prefix
		want   string
	}{
		"nobody":           {nil, "drop"},
		"one range":        {ranges("192.0.2.0/24"), "ip saddr { 192.0.2.0/24 } accept drop"},
		"only IPv6":        {ranges("2001:db8::/32"), "ip6 saddr { 2001:db8::/32 } accept drop"},
		"overlapping ones": {ranges("192.0.2.0/25", "192.0.2.0/24", "198.51.100.7/24", "198.51.100.0/24"), "ip saddr { 192.0.2.0/24, 198.51.100.0/24 } accept drop"},
	} {
		text, err := Rules{CDNPorts: []uint16{8443, 2053}, CDNRanges: c.ranges}.Render()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !strings.Contains(text, "tcp dport { 8443, 2053, } jump cdn") {
			t.Errorf("%s: the ports are open:\n%s", name, text)
		}
		_, chain, _ := strings.Cut(text, "chain cdn {")
		chain, _, _ = strings.Cut(chain, "\n\t}")
		if got := strings.Join(strings.Fields(chain), " "); got != c.want {
			t.Errorf("%s: %q, not %q", name, got, c.want)
		}
	}
}

func TestSSHStaysOpen(t *testing.T) {
	if _, err := (Rules{CDNPorts: []uint16{22}}).Render(); err == nil {
		t.Fatal("SSH can be limited to a CDN")
	}
}

func TestCage(t *testing.T) {
	text, err := Rules{Caged: map[string][]netip.AddrPort{
		"caged": {netip.MustParseAddrPort("192.0.2.9:4000"), netip.MustParseAddrPort("127.0.0.1:5000"), netip.MustParseAddrPort("[2001:db8::9]:4000")},
	}}.Render()
	if err != nil {
		t.Fatal(err)
	}
	_, chain, _ := strings.Cut(text, "chain output {")
	chain, _, _ = strings.Cut(chain, "\n\t}")
	want := `type filter hook output priority filter - 5; policy accept; ct state != new accept ` +
		`meta skuid "caged" ip daddr 192.0.2.9 tcp dport 4000 accept ` +
		`meta skuid "caged" ip daddr 127.0.0.1 tcp dport 5000 accept ` +
		`meta skuid "caged" ip6 daddr 2001:db8::9 tcp dport 4000 accept ` +
		`meta skuid "caged" reject`
	if got := strings.Join(strings.Fields(chain), " "); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
