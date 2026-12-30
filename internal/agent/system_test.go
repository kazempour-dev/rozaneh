package agent

import (
	"net"
	"net/netip"
	"testing"
)

func TestParseSocket(t *testing.T) {
	for text, want := range map[string]string{
		"0100007F:0035":                         "127.0.0.1:53",
		"00000000:01BB":                         "0.0.0.0:443",
		"00000000000000000000000001000000:1F90": "[::1]:8080",
	} {
		if got, ok := parseSocket(text); !ok || got != netip.MustParseAddrPort(want) {
			t.Errorf("%s: got %v, want %s", text, got, want)
		}
	}
	if _, ok := parseSocket("local_address"); ok {
		t.Error("a heading was accepted")
	}
}

func TestListening(t *testing.T) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	own := l.Addr().(*net.TCPAddr).AddrPort()
	if !listening("tcp", own) {
		t.Error("the open port was not found")
	}
	if listening("tcp", netip.AddrPortFrom(netip.MustParseAddr("127.0.0.9"), own.Port())) {
		t.Error("another address on the same port was taken for ours")
	}
}
