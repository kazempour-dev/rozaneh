// Command demo runs the real panel with invented users and without any service,
// for the browser tests and for pictures. It needs no root and stays on this computer.
//
// Usage: demo DIR PORT fresh|full
package main

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/agent"
	"github.com/kazempour-dev/rozaneh/internal/auth"
	"github.com/kazempour-dev/rozaneh/internal/backup"
	"github.com/kazempour-dev/rozaneh/internal/certs"
	"github.com/kazempour-dev/rozaneh/internal/core"
	"github.com/kazempour-dev/rozaneh/internal/device"
	"github.com/kazempour-dev/rozaneh/internal/driver/tunnel"
	"github.com/kazempour-dev/rozaneh/internal/model"
	"github.com/kazempour-dev/rozaneh/internal/panel"
	"github.com/kazempour-dev/rozaneh/internal/relay"
	"github.com/kazempour-dev/rozaneh/internal/release"
	"github.com/kazempour-dev/rozaneh/internal/score"
	"github.com/kazempour-dev/rozaneh/internal/store"
)

const (
	domain   = "panel.localhost"
	target   = "target.localhost"
	username = "admin"
	password = "correct horse battery"
	path     = "/demo/"
)

func main() {
	if len(os.Args) != 4 {
		fmt.Fprintln(os.Stderr, "usage: demo DIR PORT fresh|full")
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, os.Args[1], os.Args[2], os.Args[3] == "full"); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, dir, port string, full bool) error {
	listen, err := strconv.ParseUint(port, 10, 16)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	authority, err := certs.NewAuthority("Demo")
	if err != nil {
		return err
	}
	site, err := borrowedSite(ctx, dir, authority)
	if err != nil {
		return err
	}
	config := core.Config{
		Listen: uint16(listen), Bind: "127.0.0.1", Path: path, Address: netip.MustParseAddr("127.0.0.1"), RealityTargets: []string{site},
	}
	if full {
		config.Address = netip.MustParseAddr("203.0.113.10")
		if config.Telegram, err = messenger(ctx); err != nil {
			return err
		}
	}
	helper := &stage{}
	database, key, err := backup.OpenStore(ctx, dir, "")
	if err != nil {
		return err
	}
	defer database.Close()
	if err := auth.New(database).CreateAdmin(ctx, username, password); err != nil {
		return err
	}
	c, err := core.New(ctx, database, config, helper)
	if err != nil {
		return err
	}
	// The demo asks nobody for updates.
	if err := c.SetUpdateCheck(ctx, false); err != nil {
		return err
	}
	if full {
		if err := furnish(ctx, c, database, helper, authority, dir, key); err != nil {
			return err
		}
	}
	return panel.Run(ctx, dir, config, helper)
}

// borrowedSite is what REALITY imitates. Its authority becomes the only one that this process trusts.
func borrowedSite(ctx context.Context, dir string, authority certs.Authority) (string, error) {
	roots := filepath.Join(dir, "roots.pem")
	if err := os.WriteFile(roots, []byte(authority.Chain), 0o600); err != nil {
		return "", err
	}
	if err := os.Setenv("SSL_CERT_FILE", roots); err != nil {
		return "", err
	}
	pair, err := authority.Issue(target)
	if err != nil {
		return "", err
	}
	certificate, err := pair.TLS()
	if err != nil {
		return "", err
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	server := &http.Server{
		Handler: http.NotFoundHandler(), ReadHeaderTimeout: 5 * time.Second,
		TLSConfig: &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{certificate}},
	}
	context.AfterFunc(ctx, func() { server.Close() })
	go func() { _ = server.ServeTLS(listener, "", "") }()
	return net.JoinHostPort(target, strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)), nil
}

// messenger plays Telegram for a bot with any token that starts with digits. Nobody writes to it.
func messenger(ctx context.Context) (string, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	server := &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case !strings.HasPrefix(r.URL.Path, "/bot1"):
			fmt.Fprint(w, `{"ok":false,"error_code":401}`)
		case strings.HasSuffix(r.URL.Path, "/getMe"):
			fmt.Fprint(w, `{"ok":true,"result":{"id":1,"username":"my_rozaneh_bot"}}`)
		case strings.HasSuffix(r.URL.Path, "/getUpdates"):
			select {
			case <-r.Context().Done():
			case <-time.After(5 * time.Second):
			}
			fmt.Fprint(w, `{"ok":true,"result":[]}`)
		default:
			fmt.Fprint(w, `{"ok":true,"result":true}`)
		}
	})}
	context.AfterFunc(ctx, func() { server.Close() })
	go func() { _ = server.Serve(listener) }()
	return "http://" + listener.Addr().String(), nil
}

// furnish fills the panel with a week of invented life.
func furnish(ctx context.Context, c *core.Core, s *store.Store, helper *stage, authority certs.Authority, dir string, key []byte) error {
	if err := c.SetUp(ctx, core.Family); err != nil {
		return err
	}
	if _, err := c.AddDNSDomain(ctx, "t.example.net"); err != nil {
		return err
	}
	if err := addUsers(ctx, c, s, helper); err != nil {
		return err
	}
	if err := addEdge(ctx, c, s); err != nil {
		return err
	}
	if _, err := backup.Save(ctx, filepath.Join(dir, "backups"), 7, s, key, release.Version, password); err != nil {
		return err
	}
	for _, action := range []string{"setUp", "dnsAdd", "userAdd", "edgeInvite", "backup"} {
		c.Audit(ctx, username, action, "")
	}
	return trustPanel(ctx, s, authority, dir)
}

func addUsers(ctx context.Context, c *core.Core, s *store.Store, helper *stage) error {
	const gigabyte = 1 << 30
	month := time.Now().AddDate(0, 0, 24)
	seen := map[string]time.Time{}
	for _, u := range []struct {
		core.UserInput
		used    int64
		devices int
		// away is how long ago the user was last connected.
		away   time.Duration
		paused bool
	}{
		{UserInput: core.UserInput{Nickname: "نسترن", BundleID: "everyday", Quota: 50 * gigabyte, Period: model.Monthly, Devices: 3, Expires: month}, used: 21 * gigabyte, devices: 2},
		{UserInput: core.UserInput{Nickname: "سپیدار", BundleID: "calls", Period: model.Monthly, Devices: 2}, used: 9 * gigabyte, devices: 1},
		{UserInput: core.UserInput{Nickname: "Poplar", BundleID: "everything", Quota: 20 * gigabyte, Period: model.Weekly, Devices: 5}, used: 20 * gigabyte, away: 5 * time.Hour},
		{UserInput: core.UserInput{Nickname: "ستاره", BundleID: "hard", Period: model.Monthly, Devices: 1, Expires: time.Now().Add(time.Second)}, used: 3 * gigabyte, away: 3 * 24 * time.Hour},
		{UserInput: core.UserInput{Nickname: "یاس", BundleID: "everyday", Quota: 50 * gigabyte, Period: model.Once, Devices: 2, Lasts: 30}},
		{UserInput: core.UserInput{Nickname: "باران", BundleID: "everyday", Period: model.Monthly, Devices: 2}, paused: true},
	} {
		made, err := c.AddUser(ctx, u.UserInput)
		if err != nil {
			return err
		}
		if err := s.AddUsage(ctx, made.Alias, u.used); err != nil {
			return err
		}
		helper.connect(made.Alias, u.devices)
		if u.away > 0 {
			seen[made.ID] = time.Now().Add(-u.away)
		}
		if u.paused {
			if err := c.Act(ctx, core.Pause, []string{made.ID}, 0, ""); err != nil {
				return err
			}
		}
	}
	return s.Put(ctx, "seen", seen)
}

func addEdge(ctx context.Context, c *core.Core, s *store.Store) error {
	e, err := c.AddEdge(ctx, "تهران", core.EdgeSecrets{Address: netip.MustParseAddr("198.51.100.20")})
	if err != nil {
		return err
	}
	now := time.Now()
	for ago := 24 * time.Hour; ago > 0; ago -= 15 * time.Minute {
		for _, p := range paths(ago) {
			sample := store.Sample{
				EdgeID: e.ID, Path: p.Name, At: now.Add(-ago), Alive: p.Quality.Alive, Active: p.Active,
				RTT: p.Quality.RTT.Milliseconds(), Loss: int64(p.Quality.Loss), Cause: string(p.Cause),
			}
			if err := s.AddSample(ctx, sample); err != nil {
				return err
			}
		}
	}
	report := core.EdgeReport{
		Version: release.Version, Arch: "amd64", Paths: paths(0), Guards: true, Counts: true, Kinds: tunnel.Kinds,
		Test: &core.TestReport{At: now.Add(-20 * time.Minute), Results: measured()},
	}
	if err := c.SaveEdgeReport(ctx, e.ID, report); err != nil {
		return err
	}
	go func() {
		for ctx.Err() == nil {
			_ = c.SaveEdgeReport(ctx, e.ID, report)
			select {
			case <-ctx.Done():
			case <-time.After(10 * time.Second):
			}
		}
	}()
	return nil
}

// paths invents what an edge measured some time ago.
func paths(ago time.Duration) []relay.Status {
	good := func(ms int) score.Quality {
		return score.Quality{Known: true, Alive: true, RTT: time.Duration(ms) * time.Millisecond}
	}
	hysteria := relay.Status{Name: "hysteria2", Quality: good(105)}
	if ago < 5*time.Hour {
		hysteria.Quality.Weak, hysteria.Quality.Loss, hysteria.Cause = true, 18, score.CauseSlowed
	}
	gostWS := relay.Status{Name: "gost-ws", Quality: good(131)}
	if ago > 9*time.Hour && ago < 11*time.Hour {
		gostWS.Quality.Alive, gostWS.Quality.Loss, gostWS.Cause = false, 100, score.CauseReset
	}
	return []relay.Status{
		{Name: "gost", Active: true, Quality: good(92)}, {Name: "rathole", Quality: good(118)}, {Name: "backpack", Quality: good(97)}, gostWS, hysteria, {Name: "dns", Quality: good(640)},
	}
}

// measured invents a test of all tunnels.
func measured() []relay.Result {
	speeds := map[string][2]int64{"gost": {5 << 20, 4 << 20}, "gost-ws": {7 << 20, 6 << 20}, "rathole": {8 << 20, 8 << 20}, "backpack": {12 << 20, 9 << 20}, "hysteria2": {3 << 20, 2 << 20}, "dns": {6 << 10, 3 << 10}}
	var results []relay.Result
	for _, p := range paths(0) {
		results = append(results, relay.Result{Name: p.Name, Quality: p.Quality, Down: speeds[p.Name][0], Up: speeds[p.Name][1]})
	}
	return results
}

// trustPanel gives the panel a name with a certificate, as if an authority had signed it.
func trustPanel(ctx context.Context, s *store.Store, authority certs.Authority, dir string) error {
	var state core.State
	if err := s.Get(ctx, "server", &state); err != nil {
		return err
	}
	pair, err := authority.Issue(domain)
	if err != nil {
		return err
	}
	pair.Trusted = true
	state.PanelDomain, state.PanelPair = domain, pair
	if err := s.Put(ctx, "server", state); err != nil {
		return err
	}
	leaf, err := pair.Leaf()
	if err != nil {
		return err
	}
	pin := sha256.Sum256(leaf.RawSubjectPublicKeyInfo)
	return os.WriteFile(filepath.Join(dir, "pin"), []byte(base64.StdEncoding.EncodeToString(pin[:])), 0o600)
}

// stage plays the part of the agent, which needs root on a real server.
type stage struct {
	sync.Mutex
	devices map[string]int
}

// shown are the devices of a user. Who has only one gets the first.
func shown(n int) []device.Online {
	return []device.Online{
		{Kinds: []device.Kind{{System: "android", App: "v2rayNG"}}, Ways: []device.Way{device.Links}, Relayed: true, Since: time.Now().Add(-3*time.Hour - time.Minute)},
		{Kinds: []device.Kind{{System: "windows", App: "OpenConnect"}}, Ways: []device.Way{"openconnect"}, Since: time.Now().Add(-25 * time.Minute)},
	}[:n]
}

func (s *stage) connect(alias string, devices int) {
	s.Lock()
	defer s.Unlock()
	if s.devices == nil {
		s.devices = map[string]int{}
	}
	s.devices[alias] = devices
}

func (s *stage) Apply(context.Context, agent.Desired) (agent.Report, error) {
	return agent.Report{}, nil
}

func (s *stage) Usage(context.Context) (agent.Traffic, error) {
	s.Lock()
	defer s.Unlock()
	users := map[string]agent.Usage{}
	for alias, n := range s.devices {
		users[alias] = agent.Usage{Down: int64(n) << 10, Devices: n, Fresh: n, Relayed: min(n, 1), List: shown(n)}
	}
	return agent.Traffic{Users: users, Services: map[model.ServiceID]int64{model.Reality: 1}}, nil
}

func (s *stage) Meet(context.Context, agent.Meeting) error { return nil }

func (s *stage) Services(context.Context) (map[string]bool, error) {
	running := map[string]bool{}
	for _, unit := range core.Units() {
		running[unit] = true
	}
	return running, nil
}

func (s *stage) Update(context.Context, string) error { return nil }
func (s *stage) Rollback(context.Context) error       { return nil }
func (s *stage) UpdateStatus(context.Context) (release.Status, error) {
	return release.Status{State: release.Idle}, nil
}
