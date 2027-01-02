package edge

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/core"
	"github.com/kazempour-dev/rozaneh/internal/relay"
	"github.com/kazempour-dev/rozaneh/internal/release"
)

// shelf is a folder with the files of a version.
type shelf string

func (s shelf) Release(context.Context, string) (string, error) {
	if s == "" {
		return "", release.ErrSignature
	}
	return string(s), nil
}

const newVersion = "1.2.3"

// stock makes files of a version. Nobody checks them here: that is the work of the agent.
func stock(t *testing.T) (shelf, []byte) {
	t.Helper()
	folder, archive := t.TempDir(), make([]byte, 3<<20)
	rand.Read(archive)
	for _, name := range (release.Source{}).Parts(newVersion, runtime.GOARCH) {
		data := archive
		if name != release.ArchiveName(newVersion, runtime.GOARCH) {
			data = []byte(name)
		}
		if err := os.WriteFile(filepath.Join(folder, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return shelf(folder), archive
}

func pretend(t *testing.T, version string) {
	t.Helper()
	before := release.Version
	release.Version = version
	t.Cleanup(func() { release.Version = before })
}

// joined returns an exit with one edge that runs, and the edge's side.
func joined(t *testing.T, e *Exit, c *core.Core) (x core.Edge, r *Runner, a fakeAgent) {
	t.Helper()
	offer, err := e.Invite(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	m, err := join(t, e, offer.Code)
	if err != nil {
		t.Fatal(err)
	}
	a = newFake()
	r = &Runner{Memory: m, Agent: a, Version: "1.2.2", Inbox: filepath.Join(t.TempDir(), "inbox")}
	done := make(chan struct{})
	ctx, stop := context.WithCancel(t.Context())
	go func() { defer close(done); _ = r.Run(ctx) }()
	t.Cleanup(func() { stop(); <-done })
	soon(t, "the first report", func() bool {
		edges, err := c.Edges(t.Context())
		if err != nil || len(edges) != 1 {
			return false
		}
		x = edges[0]
		return x.ParseReport().Arch == runtime.GOARCH
	})
	return x, r, a
}

func soon(t *testing.T, what string, check func() bool) {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); !check(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("waited in vain for " + what)
		}
	}
}

func TestUpdateTravelsToTheEdge(t *testing.T) {
	pretend(t, newVersion)
	e, c := startExit(t)
	x, r, a := joined(t, e, c)
	state := func() release.Status {
		now, err := c.Edge(t.Context(), x.ID)
		if err != nil {
			t.Fatal(err)
		}
		if u := e.Updating(now); u != nil {
			return u.Status
		}
		return release.Status{}
	}

	e.Releases = shelf("")
	if err := e.Update(t.Context(), x.ID); err != nil {
		t.Fatal(err)
	}
	soon(t, "the failure of the exit", func() bool { s := state(); return s.State == release.Failed && s.Error != "" })

	files, archive := stock(t)
	e.Releases = files
	if err := e.Update(t.Context(), x.ID); err != nil {
		t.Fatal(err)
	}
	select {
	case version := <-a.received:
		if version != newVersion {
			t.Errorf("the agent got version %s", version)
		}
	case <-time.After(20 * time.Second):
		t.Fatalf("the agent got nothing: %+v", state())
	}
	for _, name := range r.Source.Parts(newVersion, runtime.GOARCH) {
		want := []byte(name)
		if name == release.ArchiveName(newVersion, runtime.GOARCH) {
			want = archive
		}
		if got, err := os.ReadFile(filepath.Join(r.Inbox, name)); err != nil || !bytes.Equal(got, want) {
			t.Errorf("%s arrived with %d bytes of %d: %v", name, len(got), len(want), err)
		}
	}
	soon(t, "the state of the edge", func() bool { return state().State == release.Switching })

	current, err := c.AddEdge(t.Context(), "current", core.EdgeSecrets{})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.SaveEdgeReport(t.Context(), current.ID, core.EdgeReport{Arch: runtime.GOARCH, Version: newVersion}); err != nil {
		t.Fatal(err)
	}
	if err := e.Update(t.Context(), current.ID); !errors.Is(err, release.ErrOlder) {
		t.Errorf("an update without a newer version: %v", err)
	}
}

func TestDownloadGoesOn(t *testing.T) {
	pretend(t, newVersion)
	e, c := startExit(t)
	files, archive := stock(t)
	e.Releases = files
	_, r, _ := joined(t, e, c)
	name := release.ArchiveName(newVersion, runtime.GOARCH)
	to := filepath.Join(t.TempDir(), name)
	first := -1
	fetch := func(begun []byte) {
		t.Helper()
		first = -1
		if err := os.WriteFile(to+partSuffix, begun, 0o600); err != nil {
			t.Fatal(err)
		}
		progress := func(percent int) {
			if first < 0 {
				first = percent
			}
		}
		if err := r.Memory.list[0].fetch(t.Context(), relay.New(), name, to, progress); err != nil {
			t.Fatal(err)
		}
		if got, err := os.ReadFile(to); err != nil || !bytes.Equal(got, archive) {
			t.Errorf("got %d bytes of %d: %v", len(got), len(archive), err)
		}
	}
	fetch(nil)
	if first > 20 {
		t.Errorf("a new download starts at %d%%", first)
	}
	fetch(archive[:len(archive)/2])
	if first < 50 {
		t.Errorf("a download that had begun starts at %d%%", first)
	}
	if err := r.Memory.list[0].fetch(t.Context(), relay.New(), "../rozaneh.db", to, func(int) {}); err == nil {
		t.Error("the exit sends any file")
	}
}

func TestOrderedTest(t *testing.T) {
	e, c := startExit(t)
	x, _, _ := joined(t, e, c)
	if err := e.Test(t.Context(), x.ID); err != nil {
		t.Fatal(err)
	}
	if report := e.Testing(x); report == nil || !report.Running {
		t.Errorf("right after the button: %+v", report)
	}
	soon(t, "the results", func() bool {
		now, err := c.Edge(t.Context(), x.ID)
		if err != nil {
			t.Fatal(err)
		}
		report := e.Testing(now)
		return report != nil && !report.Running && len(report.Results) > 0
	})
}

func TestOldOrSilentEdgeGetsNoOrders(t *testing.T) {
	e, c := startExit(t)
	old, err := c.AddEdge(t.Context(), "old", core.EdgeSecrets{})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Test(t.Context(), old.ID); !errors.Is(err, core.ErrOldEdge) {
		t.Errorf("a test on an old version: %v", err)
	}
	if err := c.SaveEdgeReport(t.Context(), old.ID, core.EdgeReport{Arch: "amd64", Version: "0.0.1"}); err != nil {
		t.Fatal(err)
	}
	e.updates[old.ID] = &pending{Order: Order{ID: "late", Kind: OrderUpdate}, state: release.Waiting, since: time.Now().Add(-orderLife)}
	if order := e.next(old.ID, ""); order != nil {
		t.Errorf("an order from long ago: %+v", order)
	}
}
