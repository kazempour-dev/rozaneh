package slipnet

import (
	"encoding/base64"
	"net/netip"
	"strings"
	"testing"
)

func TestURI(t *testing.T) {
	p := Profile{
		Transport: VayDNS, Name: "a|b", Domain: "t.example.com", PublicKey: "ab12",
		Resolvers: []netip.AddrPort{netip.MustParseAddrPort("192.0.2.1:53"), netip.MustParseAddrPort("192.0.2.2:5353")},
		Username:  "user", Password: "secret",
	}
	encoded, ok := strings.CutPrefix(p.URI(), "slipnet://")
	if !ok {
		t.Fatal("wrong scheme")
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	want := "24|vaydns|ab|t.example.com|192.0.2.1:53:0,192.0.2.2:5353:0|0|5000|bbr|1080|127.0.0.1|0|ab12|user|secret|0|||22|0|127.0.0.1|0||udp|password||||0|443|||0||0|0||0||0|0|1080|0|txt|101|0.0|0|0|0|0|0|0|||8080||0|/|1|||roundrobin|3"
	if string(raw) != want {
		t.Errorf("got  %s\nwant %s", raw, want)
	}
}
