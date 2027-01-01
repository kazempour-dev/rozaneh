package links

import (
	"encoding/json"
	"errors"

	"github.com/kazempour-dev/rozaneh/internal/iran"
	"github.com/kazempour-dev/rozaneh/internal/netrule"
)

// ErrNothing is returned when no service of the user fits the app.
var ErrNothing = errors.New("no service for this app")

// testURL is what the apps load to see whether a path moves data.
const testURL = "https://www.gstatic.com/generate_204"

const (
	automatic = "Auto"
	choose    = "Select"
)

// Ways are choices of the owner that only whole configurations can follow. A single link has no place for them.
type Ways struct {
	// IranDirect opens Iranian sites without the VPN.
	IranDirect bool
	Filter     netrule.Filter
}

func (w Ways) resolver() string {
	if list := w.Filter.Resolvers(); len(list) > 0 {
		return list[0].String()
	}
	return "1.1.1.1"
}

// SingBox returns a complete configuration that tests all paths and switches by itself.
func SingBox(profiles []Profile, w Ways) ([]byte, error) {
	outbounds, names := tested(profiles, func(p Profile) map[string]any { return p.singBox }, "tag")
	if len(outbounds) == 0 {
		return nil, ErrNothing
	}
	for _, o := range outbounds {
		o["domain_resolver"] = "local"
	}
	all := append([]map[string]any{
		{"type": "selector", "tag": choose, "outbounds": append([]string{automatic}, names...), "default": automatic},
		{"type": "urltest", "tag": automatic, "outbounds": names, "url": testURL, "interval": "3m", "tolerance": 100},
	}, outbounds...)
	all = append(all, map[string]any{"type": "direct", "tag": "direct"})
	rules := []map[string]any{
		{"action": "sniff"},
		{"protocol": "dns", "action": "hijack-dns"},
		{"ip_is_private": true, "outbound": "direct"},
	}
	dnsRules := []map[string]any{}
	if w.IranDirect {
		networks := make([]string, len(iran.Networks))
		for i, n := range iran.Networks {
			networks[i] = n.String()
		}
		dnsRules = append(dnsRules, map[string]any{"domain_suffix": []string{iran.Domain}, "server": "local"})
		rules = append(rules, map[string]any{"domain_suffix": []string{iran.Domain}, "outbound": "direct"}, map[string]any{"ip_cidr": networks, "outbound": "direct"})
	}
	return json.MarshalIndent(map[string]any{
		"log": map[string]any{"level": "error"},
		"dns": map[string]any{
			"servers": []map[string]any{
				{"type": "https", "tag": "remote", "server": w.resolver(), "detour": choose},
				{"type": "local", "tag": "local"},
			},
			"rules": dnsRules,
			"final": "remote",
		},
		"inbounds": []map[string]any{{
			"type": "tun", "tag": "tun", "address": []string{"172.19.0.1/30", "fdfe:dcba:9876::1/126"},
			"auto_route": true, "strict_route": true,
		}},
		"outbounds": all,
		"route": map[string]any{
			"rules": rules,
			"final": choose, "auto_detect_interface": true, "default_domain_resolver": "local",
		},
	}, "", "  ")
}

// Clash returns a complete configuration for apps with the mihomo core. JSON is valid YAML.
func Clash(profiles []Profile, w Ways) ([]byte, error) {
	proxies, names := tested(profiles, func(p Profile) map[string]any { return p.clash }, "name")
	if len(proxies) == 0 {
		return nil, ErrNothing
	}
	rules := []string{"GEOIP,private,DIRECT,no-resolve"}
	dns := map[string]any{
		"enable": true, "enhanced-mode": "fake-ip", "nameserver": []string{"https://" + w.resolver() + "/dns-query#" + choose},
		"proxy-server-nameserver": []string{"system"}, "direct-nameserver": []string{"system"},
	}
	if w.IranDirect {
		rules = append(rules, "DOMAIN-SUFFIX,"+iran.Domain+",DIRECT")
		for _, n := range iran.Networks {
			kind := "IP-CIDR"
			if n.Addr().Is6() {
				kind = "IP-CIDR6"
			}
			rules = append(rules, kind+","+n.String()+",DIRECT")
		}
	}
	return json.MarshalIndent(map[string]any{
		"mode": "rule", "log-level": "silent", "ipv6": true, "allow-lan": false, "unified-delay": true,
		"dns":     dns,
		"tun":     map[string]any{"enable": true, "stack": "mixed", "auto-route": true, "auto-detect-interface": true, "dns-hijack": []string{"any:53"}},
		"proxies": proxies,
		"proxy-groups": []map[string]any{
			{"name": choose, "type": "select", "proxies": append([]string{automatic}, names...)},
			{"name": automatic, "type": "url-test", "proxies": names, "url": testURL, "interval": 180, "tolerance": 100},
		},
		"rules": append(rules, "MATCH,"+choose),
	}, "", "  ")
}
