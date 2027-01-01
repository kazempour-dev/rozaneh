package agent

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/distro"
	"github.com/kazempour-dev/rozaneh/internal/driver"
	"github.com/kazempour-dev/rozaneh/internal/driver/awg"
	"github.com/kazempour-dev/rozaneh/internal/driver/xray"
)

// Folders of the agent.
const (
	StateDir = "/var/lib/rozaneh-agent/"
	unitDir  = "/etc/systemd/system/"
	runDir   = "/run/rozaneh-agent/"
	// LiveDir holds files that running cores read again.
	LiveDir = driver.LiveDir
)

const startTime = 10 * time.Second

// UnitReport tells how one service took the change.
type UnitReport struct {
	Unit string `json:"unit"`
	OK   bool   `json:"ok"`
	// Restored is true when the new state failed and the last good one runs again.
	Restored bool   `json:"restored"`
	Error    string `json:"error,omitempty"`
}

// Report sums up one change.
type Report struct {
	Units []UnitReport `json:"units"`
	Error string       `json:"error,omitempty"`
}

// OK reports whether everything runs as wanted.
func (r Report) OK() bool {
	return r.Error == "" && !slices.ContainsFunc(r.Units, func(u UnitReport) bool { return !u.OK })
}

// Agent keeps the services of this server in the wanted state.
type Agent struct {
	mu      sync.Mutex
	current Desired
	loaded  bool
	usage   counters
}

// New returns an agent that remembers the last good state.
func New() (*Agent, error) {
	for _, dir := range []string{StateDir + "units", runDir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
	}
	if err := os.MkdirAll(LiveDir, 0o711); err != nil {
		return nil, err
	}
	a := &Agent{}
	data, err := os.ReadFile(StateDir + "desired.json")
	if errors.Is(err, os.ErrNotExist) {
		return a, nil
	}
	if err != nil {
		return nil, err
	}
	a.loaded = true
	return a, json.Unmarshal(data, &a.current)
}

// Restore applies the last good state again, after a reboot or an update.
func (a *Agent) Restore(ctx context.Context) Report {
	a.mu.Lock()
	wanted, loaded := a.current, a.loaded
	a.mu.Unlock()
	if !loaded {
		return Report{}
	}
	return a.Apply(ctx, wanted)
}

// Apply makes the wanted state true. A service that does not start with its
// new configuration gets the last good one back; the others go on.
func (a *Agent) Apply(ctx context.Context, wanted Desired) Report {
	a.mu.Lock()
	defer a.mu.Unlock()
	plans, err := wanted.plans()
	if err != nil {
		return Report{Error: err.Error()}
	}
	if err := a.prepare(ctx, wanted, plans); err != nil {
		return Report{Error: err.Error()}
	}
	report := Report{Units: []UnitReport{}}
	for _, plan := range plans {
		r := UnitReport{Unit: plan.Unit.Name, OK: true}
		if err := a.applyPlan(ctx, wanted, plan); err != nil {
			r.OK, r.Error = false, err.Error()
			r.Restored = a.restorePlan(ctx, plan) == nil
		}
		report.Units = append(report.Units, r)
	}
	if err := errors.Join(removeOthers(ctx, plans), cutOff(ctx, a.current, wanted)); err != nil {
		report.Error = err.Error()
	}
	if !report.OK() {
		return report
	}
	a.current, a.loaded = wanted, true
	data, err := json.Marshal(wanted)
	if err == nil {
		err = writeFile(StateDir+"desired.json", data, 0o600, "")
	}
	if err != nil {
		report.Error = err.Error()
	}
	return report
}

func (a *Agent) prepare(ctx context.Context, wanted Desired, plans []driver.Plan) error {
	for _, plan := range plans {
		if err := InstallPackages(ctx, plan.Packages); err != nil {
			return err
		}
	}
	if err := CreateUsers(ctx, SystemUsers...); err != nil {
		return err
	}
	rules, err := wanted.rules().Render()
	if err != nil {
		return err
	}
	if _, err := run(ctx, rules, "nft", "-f", "-"); err != nil {
		return err
	}
	if err := useBBR(); err != nil {
		return err
	}
	if len(wanted.networks()) > 0 {
		if err := allowForwarding(); err != nil {
			return err
		}
	}
	return openHostFirewall(ctx, wanted, plans)
}

const forwarding = "/etc/sysctl.d/90-rozaneh.conf"

func allowForwarding() error {
	const settings = "net.ipv4.ip_forward = 1\nnet.ipv6.conf.all.forwarding = 1\nnet.ipv6.conf.all.accept_ra = 2\n"
	if err := writeFile(forwarding, []byte(settings), 0o644, ""); err != nil {
		return err
	}
	if err := os.WriteFile("/proc/sys/net/ipv4/ip_forward", []byte("1"), 0o644); err != nil {
		return err
	}
	// A server without IPv6 has no such file.
	_ = os.WriteFile("/proc/sys/net/ipv6/conf/all/accept_ra", []byte("2"), 0o644)
	_ = os.WriteFile("/proc/sys/net/ipv6/conf/all/forwarding", []byte("1"), 0o644)
	return nil
}

// packagesDir holds the packages of an offline installation, in one folder for each release of the distribution.
const packagesDir = "/opt/rozaneh/current/packages/"

// ownPackages names the packages that were missing before.
const ownPackages = StateDir + "packages"

// OwnPackages lists the packages that were installed for Rozaneh.
func OwnPackages() []string {
	data, _ := os.ReadFile(ownPackages)
	return strings.Fields(string(data))
}

// ErrPackages means that the distribution did not give a package.
var ErrPackages = errors.New("the package servers of the distribution gave no answer")

// known are all packages that Rozaneh can ask for.
var known = []string{"nftables", "openvpn", "ocserv"}

// InstallPackages gets missing packages from the offline bundle or from the distribution.
func InstallPackages(ctx context.Context, names []string) error {
	missing := slices.DeleteFunc(slices.Clone(known), func(name string) bool { return installed(ctx, name) })
	for _, name := range names {
		if installed(ctx, name) {
			continue
		}
		if err := installPackage(ctx, name); err != nil {
			return fmt.Errorf("install %s: %w", name, err)
		}
	}
	own := OwnPackages()
	defer forgetFailures(ctx)
	for _, name := range missing {
		if !installed(ctx, name) {
			continue
		}
		if err := disableStock(ctx, name); err != nil {
			return err
		}
		own = append(own, name)
	}
	if len(own) == 0 {
		return nil
	}
	return errors.Join(os.MkdirAll(StateDir, 0o700), os.WriteFile(ownPackages, []byte(strings.Join(own, "\n")+"\n"), 0o600))
}

func installed(ctx context.Context, name string) bool {
	state, err := run(ctx, "", "dpkg-query", "-W", "-f", "${db:Status-Status}", name)
	return err == nil && state == "installed"
}

func installPackage(ctx context.Context, name string) error {
	codename, err := distro.Codename()
	if err != nil {
		return err
	}
	bundled := installBundled(ctx, packagesDir+codename, name)
	if bundled == nil {
		return nil
	}
	// "apt-get update" reports success even when it reached no server, so only the installation tells.
	for _, pause := range []time.Duration{0, 5 * time.Second, 15 * time.Second, 30 * time.Second} {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(pause):
		}
		_, _ = run(ctx, "", "apt-get", "-o", "Acquire::Retries=3", "update")
		if err = aptInstall(ctx, nil, name); err == nil {
			return nil
		}
	}
	return errors.Join(ErrPackages, bundled, err)
}

// installBundled uses the folder of the offline bundle as the only package source, so that apt
// takes from it what this server lacks and leaves everything else as it is.
func installBundled(ctx context.Context, folder, name string) error {
	if _, err := os.Stat(folder + "/Packages"); err != nil {
		return err
	}
	work, err := os.MkdirTemp("", "rozaneh-packages-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	lists, cache := filepath.Join(work, "lists"), filepath.Join(work, "cache")
	for _, folder := range []string{lists + "/partial", cache + "/archives/partial"} {
		if err := os.MkdirAll(folder, 0o700); err != nil {
			return err
		}
	}
	source := filepath.Join(work, "sources.list")
	if err := os.WriteFile(source, []byte("deb [trusted=yes] file:"+folder+" ./\n"), 0o600); err != nil {
		return err
	}
	options := []string{
		"-o", "Dir::Etc::sourcelist=" + source,
		"-o", "Dir::Etc::sourceparts=/dev/null",
		"-o", "Dir::State::lists=" + lists,
		"-o", "Dir::Cache=" + cache,
		"-o", "APT::Sandbox::User=root",
	}
	if _, err := run(ctx, "", "apt-get", append(slices.Clone(options), "update")...); err != nil {
		return err
	}
	return aptInstall(ctx, options, name)
}

// aptInstall waits for other programs that install something, such as the automatic updates of a new server.
func aptInstall(ctx context.Context, options []string, name string) error {
	args := slices.Concat(options, []string{"-o", "DPkg::Lock::Timeout=300", "-o", "Acquire::Retries=3", "install", "-y", "--no-install-recommends", name})
	_, err := run(ctx, "", "apt-get", args...)
	return err
}

// disableStock stops the service that a package starts by itself.
func disableStock(ctx context.Context, name string) error {
	for _, u := range []string{name + ".service", name + ".socket"} {
		if _, err := os.Stat("/lib/systemd/system/" + u); err == nil {
			if _, err := run(ctx, "", "systemctl", "disable", "--now", u); err != nil {
				return err
			}
		}
	}
	return nil
}

// forgetFailures clears the state of the services that came with our packages.
// They failed for want of settings before they were stopped, and would look
// like a problem of the server.
func forgetFailures(ctx context.Context) {
	for _, name := range OwnPackages() {
		_, _ = run(ctx, "", "systemctl", "reset-failed", name+".service")
	}
}

func unitFolder(name string) string { return StateDir + "units/" + name }

// fingerprint covers everything whose change needs a restart.
func fingerprint(plan driver.Plan, unitText string) string {
	h := sha256.New()
	h.Write([]byte(unitText))
	for _, f := range plan.Files {
		if !f.Live {
			fmt.Fprintf(h, "\x00%s\x00%d\x00", f.Name, len(f.Data))
			h.Write(f.Data)
		}
	}
	version, _ := os.Readlink(strings.TrimSuffix(driver.Bin, "/"))
	h.Write([]byte(version))
	return hex.EncodeToString(h.Sum(nil))
}

func (a *Agent) applyPlan(ctx context.Context, wanted Desired, plan driver.Plan) error {
	name, folder := plan.Unit.Name, unitFolder(plan.Unit.Name)
	text := plan.Unit.Render(folder)
	mark := fingerprint(plan, text)
	old, _ := os.ReadFile(folder + "/fingerprint")
	if string(old) == mark && active(ctx, name) {
		return a.applyLive(ctx, plan)
	}
	if name == xray.UnitName && a.changeUsers(ctx, wanted.Xray) == nil {
		return a.store(plan, folder, text, mark)
	}
	if err := checkConfig(ctx, plan); err != nil {
		return err
	}
	if err := backupFolder(folder); err != nil {
		return err
	}
	if err := a.store(plan, folder, text, mark); err != nil {
		return err
	}
	if err := start(ctx, plan); err != nil {
		return err
	}
	return a.applyLive(ctx, plan)
}

func (a *Agent) store(plan driver.Plan, folder, text, mark string) error {
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return err
	}
	if err := writeLive(plan); err != nil {
		return err
	}
	for _, f := range plan.Files {
		if !f.Live {
			if err := writeFile(folder+"/"+f.Name, f.Data, 0o600, ""); err != nil {
				return err
			}
		}
	}
	if err := writeFile(unitDir+plan.Unit.File(), []byte(text), 0o644, ""); err != nil {
		return err
	}
	if err := writeFile(folder+"/unit", []byte(text), 0o600, ""); err != nil {
		return err
	}
	return writeFile(folder+"/fingerprint", []byte(mark), 0o600, "")
}

func writeLive(plan driver.Plan) error {
	for _, f := range plan.Files {
		if !f.Live {
			continue
		}
		folder := driver.LiveDir + plan.Unit.Name
		if err := os.MkdirAll(folder, 0o711); err != nil {
			return err
		}
		if err := writeFile(folder+"/"+f.Name, f.Data, 0o640, plan.Unit.User); err != nil {
			return err
		}
	}
	return nil
}

func (a *Agent) applyLive(ctx context.Context, plan driver.Plan) error {
	if err := writeLive(plan); err != nil {
		return err
	}
	if plan.Interface == nil {
		return nil
	}
	return configureInterface(ctx, *plan.Interface, plan.Files)
}

func start(ctx context.Context, plan driver.Plan) error {
	name := plan.Unit.Name
	if _, err := run(ctx, "", "systemctl", "daemon-reload"); err != nil {
		return err
	}
	if _, err := run(ctx, "", "systemctl", "enable", "--quiet", name); err != nil {
		return err
	}
	if _, err := run(ctx, "", "systemctl", "restart", name); err != nil {
		return err
	}
	healthy := eventually(ctx, startTime, func() bool {
		if !active(ctx, name) {
			return false
		}
		return !slices.ContainsFunc(plan.Listen, func(e driver.Endpoint) bool { return !listening(e.Network, e.Address) })
	})
	if !healthy {
		return fmt.Errorf("%s does not run with the new settings", name)
	}
	time.Sleep(500 * time.Millisecond)
	if restarts, _ := run(ctx, "", "systemctl", "show", "-p", "NRestarts", "--value", name); strings.TrimSpace(restarts) != "0" {
		return fmt.Errorf("%s stops again and again", name)
	}
	return nil
}

func active(ctx context.Context, name string) bool {
	_, err := run(ctx, "", "systemctl", "is-active", "--quiet", name)
	return err == nil
}

// checkConfig lets the core test its configuration before the running one is touched.
func checkConfig(ctx context.Context, plan driver.Plan) error {
	if len(plan.Check) == 0 {
		return nil
	}
	dir, err := os.MkdirTemp(runDir, "check-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	for _, f := range plan.Files {
		if err := os.WriteFile(filepath.Join(dir, f.Name), f.Data, 0o600); err != nil {
			return err
		}
	}
	args := slices.Clone(plan.Check[1:])
	for i, word := range args {
		if slices.ContainsFunc(plan.Files, func(f driver.File) bool { return f.Name == word }) {
			args[i] = filepath.Join(dir, word)
		}
	}
	_, err = run(ctx, "", plan.Check[0], args...)
	return err
}

func backupFolder(folder string) error {
	backup := folder + ".good"
	if _, err := os.Stat(folder + "/fingerprint"); err != nil {
		return nil
	}
	if err := os.RemoveAll(backup); err != nil {
		return err
	}
	return os.CopyFS(backup, os.DirFS(folder))
}

// restorePlan brings back the files of the last good state.
func (a *Agent) restorePlan(ctx context.Context, plan driver.Plan) error {
	folder := unitFolder(plan.Unit.Name)
	backup := folder + ".good"
	text, err := os.ReadFile(backup + "/unit")
	if err != nil {
		_, _ = run(ctx, "", "systemctl", "disable", "--now", plan.Unit.Name)
		return errors.New("there is no earlier state")
	}
	if err := errors.Join(os.RemoveAll(folder), os.Rename(backup, folder)); err != nil {
		return err
	}
	if err := writeFile(unitDir+plan.Unit.File(), text, 0o644, ""); err != nil {
		return err
	}
	previous := plan
	previous.Listen = nil
	return start(ctx, previous)
}

func removeOthers(ctx context.Context, plans []driver.Plan) error {
	entries, err := os.ReadDir(StateDir + "units")
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	var errs []error
	for _, e := range entries {
		name := e.Name()
		if strings.HasSuffix(name, ".good") || slices.ContainsFunc(plans, func(p driver.Plan) bool { return p.Unit.Name == name }) {
			continue
		}
		errs = append(errs, removeUnit(ctx, name))
	}
	return errors.Join(errs...)
}

func removeUnit(ctx context.Context, name string) error {
	_, err := run(ctx, "", "systemctl", "disable", "--now", name)
	if err != nil && active(ctx, name) {
		return err
	}
	err = errors.Join(
		os.RemoveAll(unitDir+name+".service"),
		os.RemoveAll(unitFolder(name)),
		os.RemoveAll(unitFolder(name)+".good"),
		os.RemoveAll(driver.LiveDir+name),
	)
	_, reload := run(ctx, "", "systemctl", "daemon-reload")
	return errors.Join(err, reload)
}

// RemoveAll stops and deletes every service. Uninstalling uses it.
func RemoveAll(ctx context.Context) error {
	err := removeOthers(ctx, nil)
	_, _ = run(ctx, "", "nft", "delete", "table", "inet", "rozaneh")
	leaveBBR()
	return errors.Join(err, os.RemoveAll(forwarding), closeHostFirewall(ctx))
}

// changeUsers updates a running Xray without a restart, so that nobody loses a
// connection. It fails when more than the users changed.
func (a *Agent) changeUsers(ctx context.Context, wanted *xray.Params) error {
	old := a.current.Xray
	if old == nil || wanted == nil || !active(ctx, xray.UnitName) || !sameJSON(old.WithoutUsers(), wanted.WithoutUsers()) {
		return errors.New("a restart is needed")
	}
	return updateXrayUsers(ctx, *old, *wanted)
}

func sameJSON(a, b any) bool {
	x, errX := json.Marshal(a)
	y, errY := json.Marshal(b)
	return errX == nil && errY == nil && string(x) == string(y)
}

func configureInterface(ctx context.Context, i driver.Interface, files []driver.File) error {
	if i.AWG != "" {
		if err := awg.Configure(ctx, i.AWG, string(files[0].Data)); err != nil {
			return err
		}
	}
	for _, p := range i.Prefixes {
		if _, err := run(ctx, "", "ip", "address", "replace", p.String(), "dev", i.Name); err != nil && p.Addr().Is4() {
			return err
		}
	}
	_, err := run(ctx, "", "ip", "link", "set", i.Name, "mtu", fmt.Sprint(i.MTU), "up")
	return err
}
