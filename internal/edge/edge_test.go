package edge

import (
	"context"
	"errors"
	"net/netip"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/agent"
	"github.com/kazempour-dev/rozaneh/internal/core"
	"github.com/kazempour-dev/rozaneh/internal/driver/tunnel"
	"github.com/kazempour-dev/rozaneh/internal/relay"
	"github.com/kazempour-dev/rozaneh/internal/release"
	"github.com/kazempour-dev/rozaneh/internal/secret"
	"github.com/kazempour-dev/rozaneh/internal/store"
)

type fakeAgent struct {
	applied  chan agent.Desired
	received chan string
}

func (f fakeAgent) Apply(_ context.Context, d agent.Desired) (agent.Report, error) {
	select {
	case f.applied <- d:
	default:
	}
	return agent.Report{}, nil
}
func (fakeAgent) Meet(context.Context, agent.Meeting) error         { return nil }
func (fakeAgent) Usage(context.Context) (agent.Traffic, error)      { return agent.Traffic{}, nil }
func (fakeAgent) Services(context.Context) (map[string]bool, error) { return nil, nil }
func (fakeAgent) Update(context.Context, string) error              { return nil }
func (fakeAgent) Rollback(context.Context) error                    { return nil }
func (fakeAgent) UpdateStatus(context.Context) (release.Status, error) {
	return release.Status{State: release.Idle}, nil
}
func (f fakeAgent) Receive(_ context.Context, version string) error {
	f.received <- version
	return nil
}
func newFake() fakeAgent { return fakeAgent{make(chan agent.Desired, 10), make(chan string, 1)} }
func memory(t *testing.T) *Memory {
	t.Helper()
	m, err := OpenMemory(filepath.Join(t.TempDir(), "edge.json"))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func startExit(t *testing.T) (*Exit, *core.Core) {
	t.Helper()
	box, err := secret.NewBox(secret.NewKey())
	if err != nil {
		t.Fatal(err)
	}
	s, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "db"), box)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	c, err := core.New(t.Context(), s, core.Config{Listen: 1, Address: netip.MustParseAddr("127.0.0.1")}, newFake())
	if err != nil {
		t.Fatal(err)
	}
	e := NewExit(c)
	go func() {
		if err := e.Run(t.Context()); err != nil {
			t.Error(err)
		}
	}()
	return e, c
}

func join(t *testing.T, e *Exit, code string) (*Memory, error) {
	t.Helper()
	m := memory(t)
	var err error
	for range 50 {
		if err = m.Join(t.Context(), e.Invitation(), code, 39126); !errors.Is(err, ErrNoReply) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	return m, err
}

func TestOnlinePairing(t *testing.T) {
	e, c := startExit(t)
	offer, err := e.Invite(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := join(t, e, "RZ-1000-0000-0000"); err == nil {
		t.Error("a code with a typing error was accepted")
	}
	m, err := join(t, e, strings.ToLower(offer.Code))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := join(t, e, offer.Code); !errors.Is(err, ErrCode) {
		t.Errorf("a used code: %v", err)
	}
	local := newFake()
	go func() { _ = (&Runner{Memory: m, Agent: local, Version: "test", Inbox: t.TempDir()}).Run(t.Context()) }()
	waitForTunnels(t, local)
	edges, err := c.Edges(t.Context())
	if err != nil || len(edges) != 1 || edges[0].Address.String() != "127.0.0.1" || edges[0].Reverse {
		t.Errorf("got %+v, %v", edges, err)
	}
}

func waitForTunnels(t *testing.T, a fakeAgent) agent.Desired {
	t.Helper()
	for {
		select {
		case d := <-a.applied:
			if len(d.Tunnels) == 0 {
				continue
			}
			for _, p := range d.Tunnels {
				driver, err := tunnel.New(p)
				if err != nil {
					t.Fatal(err)
				}
				if err := driver.Validate(); err != nil || !p.OnEdge {
					t.Errorf("%s: %v", p.Kind, err)
				}
			}
			return d
		case <-time.After(10 * time.Second):
			t.Fatal("the edge got no instructions")
		}
	}
}

func TestExpiredCode(t *testing.T) {
	e, _ := startExit(t)
	offer, err := e.offer(t.Context(), kindOnline, pairingSecrets{Code: "RZ-1K4M-92QX-7T0B"}, -time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := join(t, e, offer.Code); err == nil {
		t.Error("an expired code was accepted")
	}
}

func TestGuessingEndsAllInvitations(t *testing.T) {
	e, _ := startExit(t)
	offer, err := e.Invite(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for range maxWrong {
		_ = e.failed(t.Context())
	}
	if _, err := join(t, e, offer.Code); !errors.Is(err, ErrCode) {
		t.Errorf("the code still works after %d wrong ones: %v", maxWrong, err)
	}
}

func TestOfflinePairing(t *testing.T) {
	e, c := startExit(t)
	invitation, _, err := e.InviteOffline(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	m := memory(t)
	reply, err := m.JoinOffline(invitation, netip.MustParseAddr("127.0.0.1"), 39127)
	if err != nil {
		t.Fatal(err)
	}
	last := reply[len(reply)-1]
	wrong := reply[:len(reply)-1] + string("AB"[btoi(last == 'A')])
	if _, err := e.Accept(t.Context(), wrong); err == nil {
		t.Error("a reply code with a typing error was accepted")
	}
	local := newFake()
	go func() { _ = (&Runner{Memory: m, Agent: local, Version: "test", Inbox: t.TempDir()}).Run(t.Context()) }()
	joined, err := e.Accept(t.Context(), reply)
	if err != nil || !joined.Reverse {
		t.Fatal(joined.Reverse, err)
	}
	if _, err := e.Accept(t.Context(), reply); !errors.Is(err, ErrCode) {
		t.Errorf("a used reply code: %v", err)
	}
	waitForTunnels(t, local)
	if err := c.RemoveEdge(t.Context(), joined.ID); err != nil {
		t.Error(err)
	}
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

func TestUpdatedEdgeAsksAgain(t *testing.T) {
	config := core.EdgeConfig{Relay: relay.Config{Devices: true}}
	revision, err := revisionOf(config)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "edge.json")
	reopened := func(config core.EdgeConfig) *Membership {
		t.Helper()
		if err := (&Memory{path: path}).add(&Membership{Revision: revision, Config: &config}); err != nil {
			t.Fatal(err)
		}
		m, err := OpenMemory(path)
		if err != nil {
			t.Fatal(err)
		}
		return m.list[0]
	}
	if x := reopened(config); x.Revision != revision {
		t.Error("a complete configuration is fetched again")
	}
	// The earlier version did not know this field.
	config.Relay.Devices = false
	if x := reopened(config); x.Revision != "" || x.Config == nil {
		t.Errorf("an incomplete configuration counts as the newest: %q", x.Revision)
	}
}
