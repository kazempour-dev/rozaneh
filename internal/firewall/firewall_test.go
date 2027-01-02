package firewall

import (
	"net/netip"
	"strings"
	"testing"

	"github.com/kazempour-dev/rozaneh/internal/netrule"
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

// full switches everything on, so that the order of the rules can be seen together.
func full() Rules {
	return Rules{
		Networks: ranges("10.99.0.0/18", "fd00:1::/64"), Confined: []string{"alice"}, LocalPorts: []uint16{5000},
		NoTorrents: true, Filter: netrule.Ads, PublicPorts: []uint16{6000},
	}
}

// A phone with the VPN on comes to the proxy of the same server through the tunnel.
func TestPublicPorts(t *testing.T) {
	r := full()
	r.PublicPorts = []uint16{7000}
	text, err := r.Render()
	if err != nil {
		t.Fatal(err)
	}
	chain, _, _ := strings.Cut(text[strings.Index(text, "chain input"):], "}\n	chain")
	accept, drop := strings.Index(chain, "tcp dport { 7000, } accept"), strings.Index(chain, `iifname "rz*" drop`)
	if accept < 0 || drop < accept || strings.Count(chain, "7000") != 2 || !strings.Contains(chain, `ip daddr != { 0.0.0.0/8, 10.0.0.0/8`) {
		t.Errorf("wrong rules:\n%s", chain)
	}
}

func TestTorrentsAndFilter(t *testing.T) {
	text, err := full().Render()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`iifname "rz*" jump torrents`, `meta skuid { "alice", } jump torrents`,
		`iifname "rz*" meta nfproto ipv4 meta l4proto { tcp, udp } th dport 53 dnat ip to 94.140.14.14`,
		`oif != lo meta skuid { "alice", } meta nfproto ipv6 meta l4proto { tcp, udp } th dport 53 dnat ip6 to 2a10:50c0::ad1:ff`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("no rule %s in\n%s", want, text)
		}
	}
	// Connections that run already must meet the rule too.
	if !strings.Contains(text, "jump torrents\n\t\tct state != new") {
		t.Error("the torrents of confined users are checked too late")
	}
	text, err = Rules{Networks: full().Networks, Confined: []string{"alice"}}.Render()
	if err != nil || strings.Contains(text, "torrents") || strings.Contains(text, "dnat") {
		t.Errorf("rules that nobody asked for (%v):\n%s", err, text)
	}
	if _, err := (Rules{Filter: "other"}).Render(); err == nil {
		t.Error("an unknown filter is accepted")
	}
}
