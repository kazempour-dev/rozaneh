//go:build e2e

package e2e

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/api"
	"github.com/kazempour-dev/rozaneh/internal/model"
	"github.com/kazempour-dev/rozaneh/internal/release"
)

const backupWords = "correct horse battery"

func (p *panel) versions() (api.Versions, error) {
	var v api.Versions
	return v, p.try("GET", "/versions", nil, &v)
}

func (p *panel) waitForVersion(want string, state release.State) {
	p.t.Helper()
	eventually(p.t, 3*time.Minute, "version "+want, func() error {
		v, err := p.versions()
		if err != nil {
			return err
		}
		if v.Current != want || v.Status.State != state {
			return fmt.Errorf("version %s, %+v", v.Current, v.Status)
		}
		return nil
	})
}

// TestLifecycle runs through the life of a server on every supported system.
func TestLifecycle(t *testing.T) {
	outside(t)
	for _, system := range []string{"jammy", "noble", "resolute", "bookworm"} {
		t.Run(system, func(t *testing.T) { lifecycle(t, system) })
	}
}

func lifecycle(t *testing.T, system string) {
	exit := boot(t, "exit", system, "abroad", exitAddr)
	client := boot(t, "client", "tools", "iran", clientAddr)
	before := exit.sh(traces)
	p := installServer(t, exit, fromMirror, "")
	p.setUp()
	p.switchOn(model.OpenConnect, model.OpenVPN)
	p.healthy()
	u := p.addUser("somebody", model.Reality)
	works := func(what string) {
		t.Helper()
		xrayClient(t, client, p.profile(u.ID, model.Reality, "").Text)
		must(t, client, what, socks, exitAddr)
		client.disconnect()
	}
	works("after the installation")

	again := exit.sh(fromMirror + "--address " + exitAddr)
	if printed(again, "Address") != p.url || printed(again, "Password") != "" {
		t.Errorf("repeating the command changed something:\n%s", again)
	}
	works("after repeating the command")

	p.do("POST", "/versions/update", map[string]string{"version": "90.0.0"}, nil)
	p.waitForVersion("90.0.0", release.Done)
	works("after the update")
	p.do("POST", "/versions/update", map[string]string{"version": "91.0.0"}, nil)
	p.waitForVersion("90.0.0", release.Returned)
	works("after a broken update returned by itself")
	p.do("POST", "/versions/rollback", nil, nil)
	p.waitForVersion(thisVersion(exit), release.Done)
	works("after returning to the earlier version")

	exit.sh("mkdir -p /var/cache/rozaneh; mount -t tmpfs -o size=1m tmpfs /var/cache/rozaneh")
	refused(t, exit, "an update without space", "rozaneh update --version 90.0.0")
	exit.sh("umount /var/cache/rozaneh")
	works("after an update that found no space")
	exit.sh(fromMirror + "--version 90.0.0")
	p.waitForVersion("90.0.0", release.Done)
	works("after an update with the installer")
	exit.sh("rozaneh rollback")
	p.waitForVersion(thisVersion(exit), release.Done)

	exit.sh("echo " + quote(backupWords) + " | rozaneh backup --to /root/all.backup")
	secretInBackup, _ := exit.try("grep -c somebody /root/all.backup")
	if strings.TrimSpace(secretInBackup) != "0" {
		t.Errorf("the backup is readable without its password")
	}
	copied, err := os.ReadFile(exit.path("/root/all.backup"))
	if err != nil {
		t.Fatal(err)
	}
	p.do("POST", "/users/actions", map[string]any{"action": "delete", "ids": []string{u.ID}}, nil)
	refused(t, exit, "a wrong backup password", "echo wrong-words-here | rozaneh restore --from /root/all.backup")
	exit.sh("echo " + quote(backupWords) + " | rozaneh restore --from /root/all.backup")
	eventually(t, 30*time.Second, "sign in", func() error {
		return p.try("POST", "/session", map[string]string{"username": p.username, "password": p.password}, nil)
	})
	works("after restoring the backup")

	nameInBackup, inBackup := p.username, p.password
	fromTheMenu(t, exit, p)
	works("after a new password")
	if out := atTerminal(exit, "7", "yes"); !strings.Contains(out, "are gone from this server") {
		t.Errorf("uninstalling from the menu:\n%s", out)
	}
	if after := exit.sh(traces); after != before {
		t.Errorf("uninstalling left something.\nbefore:\n%s\nafter:\n%s", before, after)
	}

	moved := boot(t, "exit2", system, "abroad", exit2Addr)
	defer moved.stop()
	moved.write("/root/all.backup", copied)
	writeSettings(t, moved)
	out := moved.sh("echo " + quote(backupWords) + " | " + fromMirror + "--config /root/settings.json --address " + exit2Addr + " --restore /root/all.backup")
	next := &panel{t: t, machine: moved, url: printed(out, "Address"), username: nameInBackup, password: inBackup, fingerprint: printed(out, "Certificate fingerprint")}
	if want := strings.Replace(p.url, exitAddr, exit2Addr, 1); next.url != want {
		t.Errorf("the panel moved to %s, not %s", next.url, want)
	}
	next.connect()
	next.signIn()
	next.healthy()
	var overview api.Overview
	next.do("GET", "/overview", nil, &overview)
	if overview.Moved == nil {
		t.Error("the panel does not tell that the address has changed")
	}
	xrayClient(t, client, next.profile(u.ID, model.Reality, "").Text)
	must(t, client, "on the new server", socks, exit2Addr)
	client.disconnect()
}

// thisVersion is the version under test.
func thisVersion(m machine) string { return strings.TrimSpace(m.sh("cat /share/mirror/VERSION")) }

// atTerminal opens the menu as a person does, and types the lines.
func atTerminal(m machine, lines ...string) string {
	m.t.Helper()
	return m.sh("(for line in " + strings.Join(lines, " ") + "; do sleep 2; echo $line; done; sleep 20) | script -qec 'stty cols 400; rozaneh' /dev/null | tr -d '\\r'")
}

// fromTheMenu looks up the username and makes a new password in the terminal.
func fromTheMenu(t *testing.T, exit machine, p *panel) {
	t.Helper()
	if out := atTerminal(exit, "1", "2", "no", "0"); printed(out, "Address") != p.url || printed(out, "Username") != p.username || printed(out, "Password") != "" {
		t.Errorf("the status in the menu:\n%s", out)
	}
	// Enter alone takes a random password.
	out := atTerminal(exit, "2", "yes", "''", "0")
	if printed(out, "Username") != p.username || printed(out, "Password") == p.password || printed(out, "Password") == "" {
		t.Errorf("the new password:\n%s", out)
	}
	if err := p.try("GET", "/users", nil, nil); err == nil {
		t.Error("an old session outlives the new password")
	}
	p.password = printed(out, "Password")
	p.signIn()

	const chosen = "my-own-long-password"
	out = atTerminal(exit, "3", "yes", "chief", "short", chosen, "another-password", chosen, chosen, "0")
	if printed(out, "Username") != "chief" || printed(out, "Password") != "" || strings.Contains(out, chosen) {
		t.Errorf("the chosen name and password:\n%s", out)
	}
	p.username, p.password = "chief", chosen
	p.signIn()
}

// traces lists what an installation could leave behind.
const traces = `find /etc/systemd /usr/local/bin /opt /var/lib /etc /run -maxdepth 2 -name '*rozaneh*' 2>/dev/null | sort
grep -c rozaneh /etc/passwd /etc/group || true
{ nft list tables 2>/dev/null || true; } | grep rozaneh || true
systemctl list-units --all --plain --no-legend 'rozaneh*' | awk '{print $1}'
ls /proc/sys/net/ipv4/conf | grep rz || true
sysctl -n net.ipv4.ip_forward net.ipv4.tcp_congestion_control
`

// TestOfflineInstallation installs every service from one file, on a server without any network.
func TestOfflineInstallation(t *testing.T) {
	outside(t)
	for _, system := range []string{"jammy", "noble", "resolute", "bookworm"} {
		t.Run(system, func(t *testing.T) {
			exit := boot(t, "exit", system, "abroad", exitAddr)
			version := thisVersion(exit)
			exit.sh("cp /share/mirror/v" + version + "/rozaneh-" + version + "-offline-linux-amd64.tar.gz all.tar.gz; mkdir all; tar -xzf all.tar.gz -C all --strip-components=1; ip route del default; echo nameserver 127.0.0.9 >/etc/resolv.conf")
			p := installServer(t, exit, "bash all/install.sh ", "--self-signed")
			if p.fingerprint == "" {
				t.Error("the installer shows no fingerprint of its own certificate")
			}
			p.signIn()
			t.Logf("installed without internet; the fingerprint matches")
			// Without a route there is no site for REALITY, so the way opens before the setup.
			exit.sh("ip route add default via 11.1.0.1; echo nameserver 1.1.1.1 >/etc/resolv.conf; mv /etc/apt /etc/apt.away")
			p.setUp()
			p.switchOn(model.OpenConnect, model.OpenVPN)
			p.healthy()
		})
	}
}
