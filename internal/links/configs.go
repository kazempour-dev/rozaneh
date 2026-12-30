package links

import (
	"encoding/json"
	"errors"
)

// ErrNothing is returned when no service of the user fits the app.
var ErrNothing = errors.New("no service for this app")

// testURL is what the apps load to see whether a path moves data.
const testURL = "https://www.gstatic.com/generate_204"

const (
	automatic = "Auto"
	choose    = "Select"
)

// SingBox returns a complete configuration that tests all paths and switches by itself.
func SingBox(profiles []Profile) ([]byte, error) {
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
	return json.MarshalIndent(map[string]any{
		"log": map[string]any{"level": "error"},
		"dns": map[string]any{
			"servers": []map[string]any{
				{"type": "https", "tag": "remote", "server": "1.1.1.1", "detour": choose},
				{"type": "local", "tag": "local"},
			},
			"final": "remote",
		},
		"inbounds": []map[string]any{{
			"type": "tun", "tag": "tun", "address": []string{"172.19.0.1/30", "fdfe:dcba:9876::1/126"},
			"auto_route": true, "strict_route": true,
		}},
		"outbounds": all,
		"route": map[string]any{
			"rules": []map[string]any{
				{"action": "sniff"},
				{"protocol": "dns", "action": "hijack-dns"},
				{"ip_is_private": true, "outbound": "direct"},
			},
			"final": choose, "auto_detect_interface": true, "default_domain_resolver": "local",
		},
	}, "", "  ")
}

// Clash returns a complete configuration for apps with the mihomo core. JSON is valid YAML.
func Clash(profiles []Profile) ([]byte, error) {
	proxies, names := tested(profiles, func(p Profile) map[string]any { return p.clash }, "name")
	if len(proxies) == 0 {
		return nil, ErrNothing
	}
	return json.MarshalIndent(map[string]any{
		"mode": "rule", "log-level": "silent", "ipv6": true, "allow-lan": false, "unified-delay": true,
		"dns": map[string]any{
			"enable": true, "enhanced-mode": "fake-ip", "nameserver": []string{"https://1.1.1.1/dns-query#" + choose},
			"proxy-server-nameserver": []string{"system"},
		},
		"tun":     map[string]any{"enable": true, "stack": "mixed", "auto-route": true, "auto-detect-interface": true, "dns-hijack": []string{"any:53"}},
		"proxies": proxies,
		"proxy-groups": []map[string]any{
			{"name": choose, "type": "select", "proxies": append([]string{automatic}, names...)},
			{"name": automatic, "type": "url-test", "proxies": names, "url": testURL, "interval": 180, "tolerance": 100},
		},
		"rules": []string{"GEOIP,private,DIRECT,no-resolve", "MATCH," + choose},
	}, "", "  ")
}
