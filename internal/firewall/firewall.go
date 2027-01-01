// Package firewall writes one nftables table of its own. It never changes
// other tables and has no rule that could close SSH or the panel.
package firewall

import (
	"errors"
	"net/netip"
	"slices"
	"strings"
	"text/template"

	"github.com/kazempour-dev/rozaneh/internal/netrule"
)

// Rules describe the wanted firewall.
type Rules struct {
	// Networks of the VPN services, whose clients reach the internet through this server.
	Networks []netip.Prefix
	// Confined system users may not open connections to private networks or SMTP.
	Confined []string
	// LocalPorts are the loopback ports that confined users need.
	LocalPorts []uint16
	// Caged system users may open connections to the listed places only.
	Caged map[string][]netip.AddrPort
	// CDNPorts accept connections from CDNRanges and from this server only.
	CDNPorts  []uint16
	CDNRanges []netip.Prefix
}

// Table is the name of the nftables table.
const Table = "rozaneh"

// untouchable is SSH, which a mistake must never close.
var untouchable = []uint16{22}

// Validate refuses rules that could lock the owner out.
func (r Rules) Validate() error {
	for _, p := range r.CDNPorts {
		if p == 0 || slices.Contains(untouchable, p) {
			return errors.New("this port cannot be limited to a CDN")
		}
	}
	for _, p := range r.CDNRanges {
		if !p.IsValid() || p.Bits() < 8 {
			return errors.New("invalid CDN address range")
		}
	}
	return nil
}

var script = template.Must(template.New("nft").Funcs(template.FuncMap{
	"v4": func(list []netip.Prefix) string { return join(list, true) },
	"v6": func(list []netip.Prefix) string { return join(list, false) },
}).Parse(`table inet rozaneh
delete table inet rozaneh
table inet rozaneh {
	chain input {
		type filter hook input priority filter - 5; policy accept;
		iifname "rz*" ct state established,related accept
		iifname "rz*" drop
{{- if .CDNPorts}}
		iif lo accept
		tcp dport { {{range .CDNPorts}}{{.}}, {{end}}} jump cdn
{{- end}}
	}
{{- if .CDNPorts}}
	chain cdn {
{{- with v4 .CDNRanges}}
		ip saddr { {{.}} } accept
{{- end}}
{{- with v6 .CDNRanges}}
		ip6 saddr { {{.}} } accept
{{- end}}
		drop
	}
{{- end}}
	chain forward {
		type filter hook forward priority filter - 5; policy accept;
		iifname "rz*" oifname "rz*" drop
		iifname "rz*" ip daddr { {{v4 .Private}} } drop
		iifname "rz*" ip6 daddr { {{v6 .Private}} } drop
		iifname "rz*" tcp dport { {{range .SMTP}}{{.}}, {{end}}} drop
		oifname "rz*" ct state new drop
		iifname "rz*" tcp flags syn tcp option maxseg size set rt mtu
	}
{{- if or .Confined .Caged}}
	chain output {
		type filter hook output priority filter - 5; policy accept;
		ct state != new accept
{{- range $user, $places := .Caged}}
{{- range $places}}
		meta skuid "{{$user}}" {{if .Addr.Is4}}ip{{else}}ip6{{end}} daddr {{.Addr}} tcp dport {{.Port}} accept
{{- end}}
		meta skuid "{{$user}}" reject
{{- end}}
{{- if .Confined}}
		meta skuid != { {{range .Confined}}"{{.}}", {{end}}} accept
		oif lo {{if .LocalPorts}}tcp dport { {{range .LocalPorts}}{{.}}, {{end}}} {{else}}tcp dport 53 {{end}}accept
		meta l4proto { tcp, udp } th dport 53 accept
		ip daddr { {{v4 .Private}} } reject
		ip6 daddr { {{v6 .Private}} } reject
		tcp dport { {{range .SMTP}}{{.}}, {{end}}} reject
{{- end}}
	}
{{- end}}
{{- if .Networks}}
	chain postrouting {
		type nat hook postrouting priority srcnat; policy accept;
		ip saddr { {{v4 .Networks}} } oifname != "rz*" masquerade
		ip6 saddr { {{v6 .Networks}} } oifname != "rz*" masquerade
	}
{{- end}}
}
`))

// Render returns the script for nft. It replaces the table in one step.
func (r Rules) Render() (string, error) {
	if err := r.Validate(); err != nil {
		return "", err
	}
	var b strings.Builder
	err := script.Execute(&b, struct {
		Rules
		Private []netip.Prefix
		SMTP    []uint16
	}{r, netrule.Private, netrule.SMTP})
	return b.String(), err
}

// join lists the ranges of one family. nft refuses ranges that overlap, so those inside another one are left out.
func join(list []netip.Prefix, v4 bool) string {
	var texts []string
	for i, p := range list {
		inside := func(j int, q netip.Prefix) bool {
			return q.Overlaps(p) && (q.Bits() < p.Bits() || (q.Bits() == p.Bits() && j < i))
		}
		covered := false
		for j, q := range list {
			covered = covered || inside(j, q)
		}
		if p.Addr().Is4() == v4 && !covered {
			texts = append(texts, p.Masked().String())
		}
	}
	return strings.Join(texts, ", ")
}
