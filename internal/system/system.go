// Package system puts Rozaneh on a server and takes it off again: users,
// folders, units and the first administrator.
package system

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/agent"
	"github.com/kazempour-dev/rozaneh/internal/distro"
	"github.com/kazempour-dev/rozaneh/internal/netrule"
	"github.com/kazempour-dev/rozaneh/internal/release"
	"github.com/kazempour-dev/rozaneh/internal/unit"
)

// Places on a server.
const (
	ConfigDir  = "/etc/rozaneh/"
	ConfigFile = ConfigDir + "config.json"
	DataDir    = "/var/lib/rozaneh"
	// InboxDir is where an edge puts a version that the server abroad has sent.
	InboxDir = DataDir + "/inbox"
	unitDir  = "/etc/systemd/system/"
	account  = agent.PanelGroup
)

// Role is what this server does.
type Role string

// The roles. A standalone server becomes an exit when an edge joins it.
const (
	Server Role = "panel"
	Edge   Role = "edge"
	None   Role = ""
)

// Names of the own units.
const (
	AgentUnit = "rozaneh-agent"
	PanelUnit = "rozaneh-panel"
	EdgeUnit  = "rozaneh-edge"
)

// Errors that the commands explain in words.
var (
	ErrAddress = errors.New("the public address of this server is not known")
	ErrRole    = errors.New("this server already has another role")
)

// Current returns the role of this server.
func Current() Role {
	for _, r := range []Role{Server, Edge} {
		if _, err := os.Stat(unitDir + r.unit() + ".service"); err == nil {
			return r
		}
	}
	return None
}

// Present reports whether anything is installed here, even if the installation did not finish.
func Present() bool {
	_, err := os.Stat(release.Root)
	return err == nil || Current() != None
}

func (r Role) unit() string { return "rozaneh-" + string(r) }

// Units are the own units of a role.
func (r Role) Units() []string { return []string{AgentUnit, r.unit()} }

func run(ctx context.Context, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C", "DEBIAN_FRONTEND=noninteractive")
	if out, err := cmd.CombinedOutput(); err != nil {
		text := strings.TrimSpace(string(out))
		return fmt.Errorf("%s %s: %w: %s", name, args[0], err, text[max(0, len(text)-500):])
	}
	return nil
}

// Prepare checks the system and places the version that lies in a folder.
func Prepare(ctx context.Context, folder string, role Role) (string, error) {
	if _, err := distro.Codename(); err != nil {
		return "", err
	}
	if _, err := os.Stat("/run/systemd/system"); err != nil {
		return "", distro.ErrUnsupported
	}
	if now := Current(); now != None && now != role {
		return "", ErrRole
	}
	m, err := release.Place(folder)
	if err != nil {
		return "", err
	}
	version := m.Version
	old := release.Current()
	switch {
	case old != "" && release.Newer(old, version):
		version = old
	case old != "" && old != version && complete(role):
		// A running server gets a copy of its database first, and its old version back if the new one fails.
		if err := release.UpdatePlaced(ctx, version, Host{Role: role}); err != nil {
			return "", err
		}
	}
	if err := release.Activate(version); err != nil {
		return "", err
	}
	if err := agent.InstallPackages(ctx, []string{"nftables"}); err != nil {
		return "", err
	}
	return version, errors.Join(agent.CreateUsers(ctx, append([]string{account}, agent.SystemUsers...)...), createFolders())
}

// complete reports whether an earlier installation has finished here.
func complete(role Role) bool {
	if Current() != role {
		return false
	}
	_, err := os.Stat(ConfigFile)
	return role == Edge || err == nil
}

func createFolders() error {
	return errors.Join(os.MkdirAll(ConfigDir, 0o755), os.MkdirAll(DataDir, 0o700), Own(DataDir))
}

// Own gives everything below a path to the panel's user.
func Own(path string) error {
	u, err := user.Lookup(account)
	if err != nil {
		return err
	}
	uid, errU := strconv.Atoi(u.Uid)
	gid, errG := strconv.Atoi(u.Gid)
	if err := errors.Join(errU, errG); err != nil {
		return err
	}
	return filepath.WalkDir(path, func(name string, _ os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		return os.Lchown(name, uid, gid)
	})
}

// WriteConfig stores a file that the panel may read and only root may change.
func WriteConfig(path string, data []byte) error {
	g, err := user.LookupGroup(account)
	if err != nil {
		return err
	}
	gid, err := strconv.Atoi(g.Gid)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path+".new", data, 0o640); err != nil {
		return err
	}
	return errors.Join(os.Chown(path+".new", 0, gid), os.Rename(path+".new", path))
}

func mainUnit(role Role) unit.Unit {
	return unit.Unit{
		Name: role.unit(), Description: "Rozaneh",
		Exec: []unit.Arg{unit.Text(release.Root + "current/rozaneh"), unit.Text(string(role))},
		User: account, Capabilities: []string{"CAP_NET_BIND_SERVICE"}, Netlink: true, Writable: []string{DataDir}, Log: true, After: []string{AgentUnit + ".service"},
	}
}

// The agent installs packages and manages units, so its sandbox leaves the system writable.
const agentText = `[Unit]
Description=Rozaneh agent
After=network-online.target
Wants=network-online.target
StartLimitIntervalSec=0

[Service]
Type=exec
ExecStart=/opt/rozaneh/current/rozaneh agent
Restart=always
RestartSec=2
ProtectHome=yes
PrivateTmp=yes
ProtectClock=yes
ProtectKernelLogs=yes
RestrictAddressFamilies=AF_UNIX AF_INET AF_INET6 AF_NETLINK
RestrictRealtime=yes
LockPersonality=yes
SystemCallArchitectures=native
CapabilityBoundingSet=~CAP_SYS_BOOT CAP_SYS_TIME CAP_MAC_ADMIN CAP_MAC_OVERRIDE CAP_SYS_PTRACE CAP_SYSLOG CAP_AUDIT_CONTROL

[Install]
WantedBy=multi-user.target
`

// WriteSource remembers who signs new versions. Without a mirror, it is the project.
func WriteSource(s release.Source) error {
	if s.Mirror == "" {
		return os.RemoveAll(release.SourceFile)
	}
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return WriteConfig(release.SourceFile, data)
}

// Start writes the own units and starts them again.
func Start(ctx context.Context, role Role) error {
	main := mainUnit(role)
	err := errors.Join(
		os.WriteFile(unitDir+AgentUnit+".service", []byte(agentText), 0o644),
		os.WriteFile(unitDir+main.File(), []byte(main.Render("")), 0o644),
	)
	if err != nil {
		return err
	}
	if err := run(ctx, "systemctl", "daemon-reload"); err != nil {
		return err
	}
	if err := run(ctx, "systemctl", append([]string{"enable", "--quiet"}, role.Units()...)...); err != nil {
		return err
	}
	return run(ctx, "systemctl", append([]string{"restart"}, role.Units()...)...)
}

// Stop ends the main service of a role.
func Stop(ctx context.Context, role Role) error { return run(ctx, "systemctl", "stop", role.unit()) }

// Running reports whether a unit is active.
func Running(ctx context.Context, name string) bool {
	return run(ctx, "systemctl", "is-active", "--quiet", name) == nil
}

// Uninstall removes everything but the packages of the distribution, whose
// names it returns.
// One step that fails does not stop the others: nobody should be left with half
// an installation.
func Uninstall(ctx context.Context) ([]string, error) {
	paths := []string{
		ConfigDir, DataDir, agent.StateDir, agent.LiveDir, "/run/rozaneh-agent", agent.Socket, "/var/cache/rozaneh", release.Command, release.Root,
	}
	for _, name := range []string{PanelUnit, EdgeUnit, AgentUnit} {
		_ = run(ctx, "systemctl", "disable", "--now", name)
		paths = append(paths, unitDir+name+".service")
	}
	packages := agent.OwnPackages()
	err := agent.RemoveAll(ctx)
	for _, path := range paths {
		err = errors.Join(err, os.RemoveAll(path))
	}
	for _, name := range append([]string{account}, agent.SystemUsers...) {
		if _, missing := user.Lookup(name); missing == nil {
			err = errors.Join(err, run(ctx, "userdel", name))
		}
	}
	return packages, errors.Join(err, run(ctx, "systemctl", "daemon-reload"))
}

// PublicAddress finds the address under which others reach this server.
func PublicAddress(ctx context.Context) (netip.Addr, error) {
	// Connecting a UDP socket sends nothing; it only asks the routing table.
	if conn, err := net.Dial("udp4", "1.1.1.1:53"); err == nil {
		local := conn.LocalAddr().(*net.UDPAddr).AddrPort().Addr().Unmap()
		conn.Close()
		if !netrule.IsPrivate(local) {
			return local, nil
		}
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://1.1.1.1/cdn-cgi/trace", nil)
	if err != nil {
		return netip.Addr{}, err
	}
	response, err := (&http.Client{Timeout: 10 * time.Second}).Do(request)
	if err != nil {
		return netip.Addr{}, ErrAddress
	}
	defer response.Body.Close()
	lines := bufio.NewScanner(response.Body)
	for lines.Scan() {
		if text, ok := strings.CutPrefix(lines.Text(), "ip="); ok {
			if addr, err := netip.ParseAddr(text); err == nil && addr.Is4() {
				return addr, nil
			}
		}
	}
	return netip.Addr{}, ErrAddress
}
