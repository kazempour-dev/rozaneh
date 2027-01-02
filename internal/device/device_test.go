package device

import "testing"

func TestRecognise(t *testing.T) {
	for agent, want := range map[string]Kind{
		"v2rayNG/1.10.5": {"android", "v2rayNG"},
		"v2rayN/7.1":     {"", "v2rayN"},
		"HiddifyNext/2.0.5 (android) like ClashMeta v2ray sing-box":   {"android", "Hiddify"},
		"SFI/1.11 (iPhone; sing-box 1.11)":                            {"ios", "sing-box"},
		"Mozilla/5.0 (Linux; Android 15; Pixel 9) AppleWebKit/537.36": {"android", ""},
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X)":      {"ios", ""},
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64)":                   {"windows", ""},
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)":             {"macos", ""},
		"Cisco AnyConnect VPN Agent for Windows 4.10":                 {"windows", "AnyConnect"},
		"Open AnyConnect VPN Agent v9.12":                             {"", "OpenConnect"},
		"<script>alert(1)</script>":                                   {},
		"":                                                            {},
	} {
		if got := Recognise(agent); got != want {
			t.Errorf("%q: %+v, want %+v", agent, got, want)
		}
	}
}
