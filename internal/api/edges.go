package api

import (
	"cmp"
	"context"
	"encoding/base64"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/kazempour-dev/rozaneh/internal/core"
	"github.com/kazempour-dev/rozaneh/internal/driver/tunnel"
	"github.com/kazempour-dev/rozaneh/internal/relay"
	"github.com/kazempour-dev/rozaneh/internal/release"
	"github.com/kazempour-dev/rozaneh/internal/score"
	"github.com/kazempour-dev/rozaneh/internal/store"
)

// Edge is a server in Iran, as the panel shows it.
type Edge struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Address string `json:"address"`
	Online  bool   `json:"online"`
	// Reverse is true when the exit opens the tunnels.
	Reverse  bool      `json:"reverse"`
	LastSeen time.Time `json:"lastSeen"`
	Version  string    `json:"version"`
	Problem  string    `json:"problem,omitempty"`
	Paths    []Path    `json:"paths"`
	// Domain is the edge's own name behind a CDN.
	Domain     string `json:"domain,omitempty"`
	HiddenOnly bool   `json:"hiddenOnly"`
	// Counts is false for an old version that cannot tell devices apart.
	Counts bool `json:"counts"`
	// Manual is true when the owner has set the tunnels, and Selects when the edge is new enough for it.
	Manual  bool                `json:"manual"`
	Selects bool                `json:"selects"`
	Tunnels []core.TunnelChoice `json:"tunnels"`
	// Behind is true when the edge runs an older version than this server, and Obeys when it can update and test its tunnels by itself.
	Behind bool        `json:"behind"`
	Obeys  bool        `json:"obeys"`
	Update *EdgeUpdate `json:"update,omitempty"`
	Test   *EdgeTest   `json:"test,omitempty"`
}

// EdgeUpdate tells how the update of an edge goes.
type EdgeUpdate struct {
	State   release.State `json:"state" enum:"idle,waiting,downloading,switching,done,returned,failed"`
	Version string        `json:"version"`
	Percent int           `json:"percent"`
	Error   string        `json:"error,omitempty"`
}

// EdgeTest is the last measurement of all tunnels, the best one first.
type EdgeTest struct {
	At      time.Time    `json:"at"`
	Running bool         `json:"running"`
	Results []TestResult `json:"results"`
}

// TestResult is what was measured on one tunnel.
type TestResult struct {
	ID    tunnel.Kind `json:"id"`
	Alive bool        `json:"alive"`
	// RTT is in milliseconds, Loss in percent, Down and Up in bytes per second.
	RTT  int64 `json:"rtt"`
	Loss int64 `json:"loss"`
	Down int64 `json:"down"`
	Up   int64 `json:"up"`
}

// Path is one window of the wall.
type Path struct {
	ID tunnel.Kind `json:"id"`
	// State is lit, ready, weak, closed, waiting or unknown.
	State PathState `json:"state" enum:"lit,ready,weak,closed,waiting,unknown"`
	// RTT is in milliseconds, Loss in percent.
	RTT   int64       `json:"rtt"`
	Loss  int64       `json:"loss"`
	Cause score.Cause `json:"cause,omitempty"`
}

// PathState says how a window looks.
type PathState string

// The looks of a window.
const (
	Lit     PathState = "lit"
	Ready   PathState = "ready"
	Weak    PathState = "weak"
	Closed  PathState = "closed"
	Waiting PathState = "waiting"
	Unknown PathState = "unknown"
)

// Invitation is the command for the server in Iran.
type Invitation struct {
	ID        string    `json:"id"`
	Code      string    `json:"code"`
	Command   string    `json:"command"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// JoinProgress follows an invitation live.
type JoinProgress struct {
	Used    bool  `json:"used"`
	Expired bool  `json:"expired"`
	Edge    *Edge `json:"edge,omitempty"`
}

func (a *API) showEdge(e core.Edge, now time.Time) Edge {
	report := e.ParseReport()
	shown := Edge{
		ID: e.ID, Name: e.Name, Address: e.Address.String(), Online: e.Online(now), Reverse: e.Reverse, LastSeen: e.LastSeen,
		Version: report.Version, Problem: report.Problem, Paths: []Path{}, HiddenOnly: e.HiddenOnly, Counts: report.Counts,
		Manual: len(e.Manual) > 0, Selects: e.Selects(), Tunnels: e.Choices(),
		Behind: report.Version != "" && release.Newer(release.Version, report.Version), Obeys: report.Arch != "", Test: showTest(a.Exit.Testing(e)),
	}
	if u := a.Exit.Updating(e); u != nil {
		shown.Update = &EdgeUpdate{State: u.State, Version: u.Version, Percent: u.Percent, Error: u.Error}
	}
	if e.Hidden != nil {
		shown.Domain = e.Hidden.Domain
	}
	for _, p := range report.Paths {
		path := Path{ID: tunnel.Kind(p.Name), RTT: p.Quality.RTT.Milliseconds(), Loss: int64(p.Quality.Loss + 0.5), Cause: p.Cause}
		switch {
		case !shown.Online || !p.Quality.Known:
			path.State = Unknown
		case p.Active:
			path.State = Lit
		case path.ID == tunnel.DNS:
			path.State = Waiting
		case !p.Quality.Alive:
			path.State = Closed
		case p.Quality.Weak:
			path.State = Weak
		default:
			path.State = Ready
		}
		shown.Paths = append(shown.Paths, path)
	}
	return shown
}

func showTest(t *core.TestReport) *EdgeTest {
	if t == nil {
		return nil
	}
	results := slices.Clone(t.Results)
	// DNS comes last, as in every choice of tunnels: it carries traffic only when nothing else does.
	last := func(r relay.Result) int {
		if tunnel.Kind(r.Name) == tunnel.DNS {
			return 1
		}
		return 0
	}
	slices.SortStableFunc(results, func(x, y relay.Result) int {
		return cmp.Or(last(x)-last(y), cmp.Compare(score.Cost(x.Quality, x.Down), score.Cost(y.Quality, y.Down)))
	})
	shown := EdgeTest{At: t.At, Running: t.Running, Results: make([]TestResult, len(results))}
	for i, r := range results {
		shown.Results[i] = TestResult{
			ID: tunnel.Kind(r.Name), Alive: r.Quality.Alive, RTT: r.Quality.RTT.Milliseconds(), Loss: int64(r.Quality.Loss + 0.5), Down: r.Down, Up: r.Up,
		}
	}
	return &shown
}

func (a *API) edges(ctx context.Context) ([]Edge, error) {
	list, err := a.Core.Edges(ctx)
	shown := make([]Edge, len(list))
	for i, e := range list {
		shown[i] = a.showEdge(e, time.Now())
	}
	return shown, err
}

type (
	editEdge struct {
		ByID
		Body struct {
			Name    string `json:"name" minLength:"1" maxLength:"40"`
			Reverse bool   `json:"reverse"`
			// HiddenOnly needs a domain of the edge. Without it, nothing changes.
			HiddenOnly *bool `json:"hiddenOnly,omitempty"`
		}
	}
	chooseTunnels struct {
		ByID
		Body struct {
			// Tunnels are in the order of the owner. An empty list leaves the choice to Rozaneh.
			Tunnels []core.TunnelChoice `json:"tunnels" maxItems:"10"`
		}
	}
	replyCode struct {
		Body struct {
			Code string `json:"code" maxLength:"1024"`
		}
	}
	historyQuery struct {
		Hours int `query:"hours" minimum:"1" maximum:"168" default:"24"`
	}
)

func (a *API) edgeOperations(h huma.API) {
	register(h, read, http.MethodGet, "/edges", "listEdges", func(ctx context.Context, _ *none) (*body[[]Edge], error) { return reply(a.edges(ctx)) })
	register(h, admin, http.MethodPut, "/edges/{id}", "editEdge", func(ctx context.Context, in *editEdge) (*none, error) {
		return a.done(ctx, "edgeEdit", in.Body.Name, a.Core.ChangeEdge(ctx, in.ID, func(e *core.Edge) error {
			e.Name, e.Reverse = in.Body.Name, in.Body.Reverse
			if in.Body.HiddenOnly == nil {
				return nil
			}
			return e.SetHiddenOnly(*in.Body.HiddenOnly)
		}))
	})
	register(h, admin, http.MethodPut, "/edges/{id}/tunnels", "chooseTunnels", func(ctx context.Context, in *chooseTunnels) (*none, error) {
		return a.done(ctx, "edgeTunnels", in.ID, a.Core.ChooseTunnels(ctx, in.ID, in.Body.Tunnels))
	})
	register(h, person, http.MethodPost, "/edges/{id}/update", "updateEdge", func(ctx context.Context, in *ByID) (*none, error) {
		return a.done(ctx, "edgeUpdate", in.ID, a.Exit.Update(ctx, in.ID))
	})
	register(h, admin, http.MethodPost, "/edges/{id}/test", "testEdge", func(ctx context.Context, in *ByID) (*none, error) {
		return a.done(ctx, "edgeTest", in.ID, a.Exit.Test(ctx, in.ID))
	})
	register(h, admin, http.MethodDelete, "/edges/{id}", "removeEdge", func(ctx context.Context, in *ByID) (*none, error) {
		return a.done(ctx, "edgeRemove", "", a.Core.RemoveEdge(ctx, in.ID))
	})
	register(h, admin, http.MethodPost, "/edges/invitations", "inviteEdge", func(ctx context.Context, _ *none) (*body[Invitation], error) {
		offer, err := a.Exit.Invite(ctx)
		if err != nil {
			return nil, err
		}
		a.audit(ctx, "edgeInvite", "")
		return reply(Invitation{ID: offer.ID, Code: offer.Code, Command: a.joinCommand(offer.ID, offer.Code), ExpiresAt: offer.ExpiresAt}, nil)
	})
	register(h, admin, http.MethodGet, "/edges/invitations/{id}", "followInvitation", func(ctx context.Context, in *ByID) (*body[JoinProgress], error) {
		return reply(a.follow(ctx, in.ID))
	})
	register(h, admin, http.MethodPost, "/edges/replies", "acceptReply", func(ctx context.Context, in *replyCode) (*body[Edge], error) {
		e, err := a.Exit.Accept(ctx, in.Body.Code)
		if err == nil {
			a.audit(ctx, "edgeAccept", e.Name)
		}
		return reply(a.showEdge(e, time.Now()), err)
	})
	register(h, read, http.MethodGet, "/history", "getHistory", func(ctx context.Context, in *historyQuery) (*body[[]PathHistory], error) {
		return reply(a.history(ctx, time.Duration(in.Hours)*time.Hour))
	})
}

// joinCommand is what the owner pastes. Without a public certificate, the
// command itself carries the one to trust.
func (a *API) joinCommand(id, code string) string {
	state := a.Core.State()
	trust := ""
	if !state.PanelPair.Trusted {
		trust = "--cacert <(echo " + base64.StdEncoding.EncodeToString([]byte(strings.TrimSpace(state.PanelPair.Chain)+"\n")) + " | base64 -d) "
	}
	return "curl -fsSL " + trust + a.Core.PanelOrigin() + "/" + id + "/join | sudo bash -s -- " + code
}

func (a *API) follow(ctx context.Context, id string) (JoinProgress, error) {
	p, err := a.Core.Store.Pairing(ctx, id)
	if err != nil {
		return JoinProgress{}, err
	}
	progress := JoinProgress{Used: p.Used, Expired: !p.Used && time.Now().After(p.ExpiresAt)}
	if p.EdgeID != "" {
		if e, err := a.Core.Edge(ctx, p.EdgeID); err == nil {
			shown := a.showEdge(e, time.Now())
			progress.Edge = &shown
		}
	}
	return progress, nil
}

// PathHistory is one path over time.
type PathHistory struct {
	EdgeID string         `json:"edgeId"`
	Path   string         `json:"path"`
	Points []HistoryPoint `json:"points"`
}

// HistoryPoint sums up a short span of time.
type HistoryPoint struct {
	At time.Time `json:"at"`
	// Alive is the share of good measurements in percent.
	Alive  int64  `json:"alive"`
	Active bool   `json:"active"`
	RTT    int64  `json:"rtt"`
	Loss   int64  `json:"loss"`
	Cause  string `json:"cause,omitempty"`
}

const historyPoints = 48

func (a *API) history(ctx context.Context, span time.Duration) ([]PathHistory, error) {
	now := time.Now()
	samples, err := a.Core.Store.Samples(ctx, now.Add(-span))
	if err != nil {
		return nil, err
	}
	step := span / historyPoints
	type key struct {
		edge, path string
		slot       int64
	}
	groups := map[key][]store.Sample{}
	for _, s := range samples {
		k := key{s.EdgeID, s.Path, s.At.UnixNano() / int64(step)}
		groups[k] = append(groups[k], s)
	}
	paths := map[[2]string]*PathHistory{}
	for k, group := range groups {
		id := [2]string{k.edge, k.path}
		if paths[id] == nil {
			paths[id] = &PathHistory{EdgeID: k.edge, Path: k.path}
		}
		paths[id].Points = append(paths[id].Points, sum(group, time.Unix(0, k.slot*int64(step)).UTC()))
	}
	list := []PathHistory{}
	for _, p := range paths {
		slices.SortFunc(p.Points, func(x, y HistoryPoint) int { return x.At.Compare(y.At) })
		list = append(list, *p)
	}
	slices.SortFunc(list, func(x, y PathHistory) int { return strings.Compare(x.EdgeID+x.Path, y.EdgeID+y.Path) })
	return list, nil
}

func sum(group []store.Sample, at time.Time) HistoryPoint {
	p := HistoryPoint{At: at}
	var alive int64
	for _, s := range group {
		p.Loss += s.Loss
		p.Active = p.Active || s.Active
		if s.Alive {
			alive++
			p.RTT += s.RTT
		}
		if s.Cause != "" {
			p.Cause = s.Cause
		}
	}
	n := int64(len(group))
	p.Alive, p.Loss = alive*100/n, p.Loss/n
	if alive > 0 {
		p.RTT /= alive
	}
	return p
}
