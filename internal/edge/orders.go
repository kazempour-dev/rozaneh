package edge

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"slices"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/core"
	"github.com/kazempour-dev/rozaneh/internal/release"
	"github.com/kazempour-dev/rozaneh/internal/secret"
)

// Order is something that an edge does once, besides its configuration.
type Order struct {
	ID   string    `json:"id"`
	Kind OrderKind `json:"kind"`
	// Version is what the edge updates to.
	Version string `json:"version,omitempty"`
}

// OrderKind says what an order asks for.
type OrderKind string

// The orders. An edge refuses all others.
const (
	OrderUpdate OrderKind = "update"
	OrderTest   OrderKind = "test"
)

const (
	// orderLife ends an order that the edge has not taken, so that nothing happens there by surprise later.
	orderLife   = 2 * time.Minute
	prepareTime = time.Hour
	pathRelease = "/v1/release/"
)

// ErrAway is returned for an order to an edge that does not answer.
var ErrAway = errors.New("the server in Iran does not answer now")

// Releases brings the signed files of the present version.
type Releases interface {
	Release(ctx context.Context, arch string) (folder string, err error)
}

// pending is an order that the edge has not confirmed yet.
type pending struct {
	Order
	// state is that of an update before the edge knows about it.
	state release.State
	err   error
	since time.Time
}

func (p *pending) waits(now time.Time) bool {
	return p != nil && p.ID != "" && now.Sub(p.since) < orderLife
}

// Update sends the present version of this server to an edge. The edge checks its signature by itself.
func (e *Exit) Update(ctx context.Context, id string) error {
	x, arch, err := e.ready(ctx, id)
	if err != nil {
		return err
	}
	if !release.Newer(release.Version, x.ParseReport().Version) {
		return release.ErrOlder
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if p := e.updates[id]; p != nil && (p.state == release.Downloading || p.waits(time.Now())) {
		return nil
	}
	e.updates[id] = &pending{state: release.Downloading, since: time.Now()}
	preparing, cancel := context.WithTimeout(context.WithoutCancel(ctx), prepareTime)
	go func() {
		defer cancel()
		_, err := e.Releases.Release(preparing, arch)
		next := &pending{Order: Order{ID: secret.Word(12), Kind: OrderUpdate, Version: release.Version}, state: release.Waiting, since: time.Now()}
		if err != nil {
			next = &pending{state: release.Failed, err: err, since: time.Now()}
		}
		e.mu.Lock()
		e.updates[id] = next
		e.mu.Unlock()
		e.notify()
	}()
	return nil
}

// Test asks an edge to measure all of its tunnels.
func (e *Exit) Test(ctx context.Context, id string) error {
	if _, _, err := e.ready(ctx, id); err != nil {
		return err
	}
	e.mu.Lock()
	if !e.tests[id].waits(time.Now()) {
		e.tests[id] = &pending{Order: Order{ID: secret.Word(12), Kind: OrderTest}, since: time.Now()}
	}
	e.mu.Unlock()
	e.notify()
	return nil
}

// ready returns an edge that can take orders now.
func (e *Exit) ready(ctx context.Context, id string) (x core.Edge, arch string, err error) {
	if x, err = e.core.Edge(ctx, id); err != nil {
		return x, "", err
	}
	arch = x.ParseReport().Arch
	switch {
	case arch == "":
		return x, "", core.ErrOldEdge
	case !x.Online(time.Now()):
		return x, "", ErrAway
	}
	return x, arch, nil
}

// Updating tells how the update of an edge goes, from the button to its end.
func (e *Exit) Updating(x core.Edge) *core.UpdateReport {
	e.mu.Lock()
	defer e.mu.Unlock()
	p, report := e.updates[x.ID], x.ParseReport()
	if p == nil || !release.Newer(release.Version, report.Version) {
		return report.Update
	}
	status := release.Status{State: p.state, Version: release.Version, At: p.since}
	if p.err != nil {
		status.Error = p.err.Error()
	}
	if p.state == release.Waiting && !p.waits(time.Now()) {
		status.State, status.Error = release.Failed, ErrAway.Error()
	}
	return &core.UpdateReport{Status: status}
}

// Testing returns the last test of an edge. It runs already while the edge has not heard of it.
func (e *Exit) Testing(x core.Edge) *core.TestReport {
	e.mu.Lock()
	defer e.mu.Unlock()
	if p := e.tests[x.ID]; p.waits(time.Now()) {
		return &core.TestReport{At: p.since, Running: true}
	}
	return x.ParseReport().Test
}

// next returns the oldest order for an edge, after it has confirmed an earlier one.
func (e *Exit) next(id, received string) *Order {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, orders := range []map[string]*pending{e.updates, e.tests} {
		p := orders[id]
		if p != nil && received != "" && p.ID == received {
			delete(orders, id)
			continue
		}
		if p.waits(time.Now()) {
			order := p.Order
			return &order
		}
	}
	return nil
}

// release sends one file of the present version to an edge. It can go on where it has stopped.
func (e *Exit) release(w http.ResponseWriter, r *http.Request) {
	x, ok := e.known(w, r)
	if !ok {
		return
	}
	arch, name := x.ParseReport().Arch, r.PathValue("name")
	if arch == "" || !slices.Contains(e.Source.Parts(release.Version, arch), name) {
		http.NotFound(w, r)
		return
	}
	folder, err := e.Releases.Release(r.Context(), arch)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	http.ServeFile(w, r, filepath.Join(folder, name))
}
