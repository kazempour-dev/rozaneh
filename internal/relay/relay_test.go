package relay

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/score"
)

func echoServer(t *testing.T) netip.AddrPort {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				_, _ = io.Copy(c, c)
			}()
		}
	}()
	return netip.MustParseAddrPort(l.Addr().String())
}

func udpEchoServer(t *testing.T) netip.AddrPort {
	t.Helper()
	c, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	go func() {
		b := make([]byte, 2000)
		for {
			n, a, err := c.ReadFrom(b)
			if err != nil {
				return
			}
			_, _ = c.WriteTo(b[:n], a)
		}
	}()
	return netip.MustParseAddrPort(c.LocalAddr().String())
}

func ingress(t *testing.T, c *IngressConfig) (entry netip.AddrPort, stop func()) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() { _ = ServeIngress(t.Context(), l, func() *IngressConfig { return c }) }()
	return netip.MustParseAddrPort(l.Addr().String()), func() { l.Close() }
}

// silent accepts connections and never answers: "connected but no data".
func silent(t *testing.T) netip.AddrPort {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	return netip.MustParseAddrPort(l.Addr().String())
}

func freePort(t *testing.T, network string) uint16 {
	t.Helper()
	if network == "udp" {
		c, err := net.ListenPacket("udp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		return netip.MustParseAddrPort(c.LocalAddr().String()).Port()
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return netip.MustParseAddrPort(l.Addr().String()).Port()
}

func exchange(t *testing.T, network string, port uint16, limit time.Duration) error {
	t.Helper()
	c, err := net.Dial(network, fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return err
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(limit))
	if _, err := c.Write([]byte("hello")); err != nil {
		return err
	}
	b := make([]byte, 5)
	if _, err := io.ReadFull(c, b); err != nil {
		return err
	}
	if string(b) != "hello" {
		return fmt.Errorf("got %q", b)
	}
	return nil
}

func TestRelayCarriesTCPAndUDP(t *testing.T) {
	token := NewToken()
	entry, _ := ingress(t, &IngressConfig{Tokens: []Token{token}, Targets: map[uint16]Target{
		16: {Network: "tcp", Address: echoServer(t)}, 17: {Network: "udp", Address: udpEchoServer(t)},
	}})
	tcp, udp := freePort(t, "tcp"), freePort(t, "udp")
	r := New()
	if err := r.Apply(t.Context(), Config{
		Token: token, Weights: score.DefaultWeights, Paths: []Path{{Name: "a", Entry: entry}},
		Ports: []Port{{16, "tcp", tcp}, {17, "udp", udp}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := exchange(t, "tcp", tcp, 5*time.Second); err != nil {
		t.Error("tcp:", err)
	}
	if err := exchange(t, "udp", udp, 5*time.Second); err != nil {
		t.Error("udp:", err)
	}
}

func TestRelayAvoidsPathWithoutData(t *testing.T) {
	token := NewToken()
	good, _ := ingress(t, &IngressConfig{Tokens: []Token{token}, Targets: map[uint16]Target{16: {Network: "tcp", Address: echoServer(t)}}})
	port := freePort(t, "tcp")
	r := New()
	if err := r.Apply(t.Context(), Config{
		Token: token, Weights: score.DefaultWeights, Ports: []Port{{16, "tcp", port}},
		Paths: []Path{{Name: "silent", Entry: silent(t)}, {Name: "good", Entry: good}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := exchange(t, "tcp", port, 3*openTime); err != nil {
		t.Fatal(err)
	}
	for _, s := range r.Status() {
		if s.Active != (s.Name == "good") {
			t.Errorf("%+v", s)
		}
	}
}

func TestIngressDeniesStrangers(t *testing.T) {
	entry, _ := ingress(t, &IngressConfig{Tokens: []Token{NewToken()}, Targets: map[uint16]Target{}})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if _, err := Dial(ctx, entry, NewToken(), ServiceProbe); !errors.Is(err, ErrDenied) {
		t.Errorf("got %v", err)
	}
}

func TestProbeMeasures(t *testing.T) {
	token := NewToken()
	entry, _ := ingress(t, &IngressConfig{Tokens: []Token{token}})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	s, err := Probe(ctx, entry, token)
	if err != nil || !s.OK || s.RTT <= 0 {
		t.Errorf("got %+v, %v", s, err)
	}
	if _, err := Probe(ctx, entry, NewToken()); err == nil {
		t.Error("a stranger can probe")
	}
}
