package certs

import (
	"crypto/ed25519"
	"crypto/x509"
	"testing"
	"time"
)

func TestSelfSignedIsItsOwnRoot(t *testing.T) {
	p, err := SelfSigned("www.example.com", "192.0.2.1")
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := p.Leaf()
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM([]byte(p.Chain))
	for _, host := range []string{"www.example.com", "192.0.2.1"} {
		if _, err := leaf.Verify(x509.VerifyOptions{Roots: pool, DNSName: host}); err != nil {
			t.Error(err)
		}
	}
	if p.Due(time.Now()) || !p.Due(leaf.NotAfter.Add(-24*time.Hour)) {
		t.Error("renewal is due in the last third of the lifetime")
	}
	if len(p.Fingerprint()) != 64 {
		t.Error("no fingerprint")
	}
}

func TestAuthority(t *testing.T) {
	a, err := NewAuthority("Network")
	if err != nil {
		t.Fatal(err)
	}
	p, err := a.Issue("server")
	if err != nil {
		t.Fatal(err)
	}
	leaf, _ := p.Leaf()
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM([]byte(a.Chain))
	if _, err := leaf.Verify(x509.VerifyOptions{Roots: pool, DNSName: "server"}); err != nil {
		t.Error(err)
	}
}

func TestAnchorAcceptsOneKeyOnly(t *testing.T) {
	const name = "edge.example.net"
	good, err := NewIdentity(name)
	if err != nil {
		t.Fatal(err)
	}
	other, err := NewIdentity(name)
	if err != nil {
		t.Fatal(err)
	}
	leaf, _ := good.Leaf()
	stranger, _ := other.Leaf()
	pool, err := Anchor(name, leaf.PublicKey.(ed25519.PublicKey))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := leaf.Verify(x509.VerifyOptions{Roots: pool, DNSName: name}); err != nil {
		t.Errorf("the right key was refused: %v", err)
	}
	if _, err := stranger.Verify(x509.VerifyOptions{Roots: pool, DNSName: name}); err == nil {
		t.Error("another key was accepted")
	}
}
