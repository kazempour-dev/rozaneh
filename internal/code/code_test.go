package code

import (
	"errors"
	"net/netip"
	"strings"
	"testing"
)

func TestPairingRoundTrip(t *testing.T) {
	seen := map[string]bool{}
	for range 200 {
		c := NewPairing()
		if seen[c] {
			t.Fatal("a code came twice")
		}
		seen[c] = true
		sloppy := " " + strings.ToLower(strings.ReplaceAll(c, "-", " ")) + "\n"
		got, err := ParsePairing(sloppy)
		if err != nil || got != c {
			t.Fatalf("%q: got %q, %v", sloppy, got, err)
		}
	}
}

func TestPairingTypingErrors(t *testing.T) {
	c := NewPairing()
	missed := 0
	total := 0
	for i := len(pairingPrefix); i < len(c); i++ {
		if c[i] == '-' {
			continue
		}
		for _, r := range []byte(alphabet) {
			if r == c[i] {
				continue
			}
			total++
			if _, err := ParsePairing(c[:i] + string(r) + c[i+1:]); err == nil {
				missed++
			}
		}
	}
	if missed*200 > total {
		t.Errorf("%d of %d typing errors went unnoticed", missed, total)
	}
}

func TestPairingRejects(t *testing.T) {
	next := string(version+1) + "ABCDEFGHJ"
	tests := map[string]error{
		"":                            ErrFormat,
		"RZ-":                         ErrFormat,
		"RZ-1234":                     ErrFormat,
		"XX-1234-5678-9ABC":           ErrFormat,
		"RZ-1234-5678-9AB؟":           ErrFormat,
		"RZ-" + next + checksum(next): ErrVersion,
	}
	for in, want := range tests {
		if _, err := ParsePairing(in); !errors.Is(err, want) {
			t.Errorf("%q: got %v, want %v", in, err, want)
		}
	}
}

func TestReplyRoundTrip(t *testing.T) {
	for _, addr := range []string{"192.0.2.7:4433", "[2001:db8::5]:65535"} {
		want := Reply{PairingID: 7, Address: netip.MustParseAddrPort(addr), Key: [32]byte{1, 2, 31: 9}, Proof: [8]byte{7: 1}}
		got, err := ParseReply(strings.ToLower(want.String()))
		if err != nil || got != want {
			t.Errorf("got %+v, %v", got, err)
		}
	}
	if _, err := ParseReply(Reply{Address: netip.MustParseAddrPort("0.0.0.0:1")}.String()); !errors.Is(err, ErrFormat) {
		t.Errorf("unspecified address: %v", err)
	}
}

func FuzzParsePairing(f *testing.F) {
	f.Add(NewPairing())
	f.Add("RZ-")
	f.Fuzz(func(t *testing.T, in string) {
		if c, err := ParsePairing(in); err == nil {
			if again, err := ParsePairing(c); err != nil || again != c {
				t.Fatalf("%q is not canonical", c)
			}
		}
	})
}

func FuzzParseReply(f *testing.F) {
	f.Add(Reply{Address: netip.MustParseAddrPort("192.0.2.7:4433")}.String())
	f.Add("RY-1")
	f.Fuzz(func(t *testing.T, in string) {
		if r, err := ParseReply(in); err == nil {
			if again, err := ParseReply(r.String()); err != nil || again != r {
				t.Fatalf("%+v does not survive a round trip", r)
			}
		}
	})
}
