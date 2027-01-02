// Package device recognises the system and the app of a device by how the app
// introduces itself. Only names from a fixed list come out, never foreign text.
package device

import (
	"strings"
	"time"
)

// Kind is what is known about a device. Both parts may be empty.
type Kind struct {
	System string `json:"system" enum:",android,ios,windows,macos,linux"`
	App    string `json:"app"`
}

// Way is how a device is connected: the ID of a service, or Links for the
// services whose apps take links, because Xray does not tell these apart.
type Way string

// Links stands for REALITY, XHTTP, Trojan, Hysteria2 and Shadowsocks.
const Links Way = "links"

// Online is a connected device, as far as it can be known without keeping its address.
type Online struct {
	// Kinds are the apps, or else the browsers, that lately opened the personal
	// link from where the device connects. Devices behind one modem share them.
	Kinds []Kind `json:"kinds"`
	Ways  []Way  `json:"ways"`
	// Relayed devices come through a server in Iran.
	Relayed bool `json:"relayed"`
	// Since is when this connection was first seen.
	Since time.Time `json:"since"`
}

// Systems lists the systems in the order in which people choose them.
var Systems = []string{"android", "ios", "windows", "macos", "linux"}

// apps lists how apps begin their introduction. The system is empty for apps
// that exist on several; longer names stand before those that they contain.
var apps = []struct {
	sign string
	kind Kind
}{
	{"v2rayng", Kind{"android", "v2rayNG"}},
	{"v2rayn", Kind{"", "v2rayN"}},
	{"v2raytun", Kind{"", "v2RayTun"}},
	{"v2box", Kind{"", "V2Box"}},
	{"nekobox", Kind{"", "NekoBox"}},
	{"nekoray", Kind{"", "NekoRay"}},
	{"hiddify", Kind{"", "Hiddify"}},
	{"streisand", Kind{"", "Streisand"}},
	{"shadowrocket", Kind{"ios", "Shadowrocket"}},
	{"happ", Kind{"", "Happ"}},
	{"napsternetv", Kind{"", "NapsternetV"}},
	{"npv tunnel", Kind{"", "NPV Tunnel"}},
	{"karing", Kind{"", "Karing"}},
	{"sfa/", Kind{"android", "sing-box"}},
	{"sfi/", Kind{"ios", "sing-box"}},
	{"sfm/", Kind{"macos", "sing-box"}},
	{"sing-box", Kind{"", "sing-box"}},
	{"clash-verge", Kind{"", "Clash Verge"}},
	{"flclash", Kind{"", "FlClash"}},
	{"clashmetaforandroid", Kind{"android", "Clash Meta"}},
	{"clash", Kind{"", "Clash"}},
	{"mihomo", Kind{"", "Mihomo"}},
	{"cisco anyconnect", Kind{"", "AnyConnect"}},
	{"cisco secure client", Kind{"", "AnyConnect"}},
	{"anyconnect", Kind{"", "AnyConnect"}},
	{"openconnect", Kind{"", "OpenConnect"}},
	{"open anyconnect", Kind{"", "OpenConnect"}},
}

// Recognise reads the introduction of an app or a browser. A browser has no app name.
func Recognise(userAgent string) Kind {
	text := strings.ToLower(userAgent)
	var k Kind
	for _, a := range apps {
		if strings.HasPrefix(text, a.sign) {
			k = a.kind
			break
		}
	}
	if k.System == "" {
		k.System = systemOf(text)
	}
	return k
}

func systemOf(text string) string {
	for _, sign := range [][2]string{
		{"android", "android"}, {"iphone", "ios"}, {"ipad", "ios"}, {"windows", "windows"}, {"macintosh", "macos"}, {"macos", "macos"}, {"linux", "linux"},
	} {
		if strings.Contains(text, sign[0]) {
			return sign[1]
		}
	}
	return ""
}
