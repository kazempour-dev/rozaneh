//go:build e2e

// Package e2e tests Rozaneh as people use it, in a small internet of
// containers. It runs as root in a disposable machine; see bench/run.sh.
package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Addresses of the small internet. The networks are routed by the machine
// itself, so rules on it act like a filter between the two countries.
const (
	worldAddr    = "11.1.0.10"
	cdnAddr      = "11.1.0.20"
	exitAddr     = "11.1.0.2"
	exit2Addr    = "11.1.0.3"
	edgeAddr     = "11.2.0.2"
	edge2Addr    = "11.2.0.3"
	clientAddr   = "11.2.0.100"
	client2Addr  = "11.2.0.101"
	resolverAddr = "11.2.0.53"

	share = "/mnt/share"
	work  = "/var/bench"
)

type machine struct {
	name, addr string
	t          *testing.T
}

func host(t *testing.T, script string) string {
	t.Helper()
	out, err := tryHost(script)
	if err != nil {
		t.Fatalf("host: %s\n%v\n%s", script, err, out)
	}
	return out
}

func tryHost(script string) (string, error) {
	out, err := exec.Command("bash", "-ec", script).CombinedOutput()
	return string(out), err
}

const lanScript = `
for net in "abroad 11.1.0.1" "iran 11.2.0.1"; do
  set -- $net
  ip link show br-$1 >/dev/null 2>&1 || { ip link add br-$1 type bridge; ip addr add $2/24 dev br-$1; ip link set br-$1 up; }
done
sysctl -qw net.ipv4.ip_forward=1 net.bridge.bridge-nf-call-iptables=0 2>/dev/null || sysctl -qw net.ipv4.ip_forward=1
for a in 1.1.1.1 8.8.8.8 9.9.9.9 1.1.1.2 94.140.14.14 149.154.167.91; do ip route replace $a/32 via 11.1.0.10; done
nft list table ip bench-nat >/dev/null 2>&1 || nft -f - <<'N'
table ip bench-nat {
  chain post {
    type nat hook postrouting priority 100; policy accept;
    ip saddr 11.0.0.0/8 oifname != "br-*" masquerade
  }
}
N
`

// boot starts a clean container. The root file system is a layer over an unpacked base.
func boot(t *testing.T, name, rootfs, network, addr string, more ...string) machine {
	t.Helper()
	m := machine{name: name, addr: addr, t: t}
	m.stop()
	gateway := map[string]string{"abroad": "11.1.0.1", "iran": "11.2.0.1"}[network]
	script := lanScript + fmt.Sprintf(`
base=%[1]s/base/%[2]s; dir=%[1]s/m/%[3]s
[[ -d $base ]] || { mkdir -p $base.new; tar --zstd -xf %[4]s/rootfs/%[2]s.tar.zst -C $base.new; mv $base.new $base; }
rm -rf $dir; mkdir -p $dir/{upper,work,root}
mount -t overlay overlay -o lowerdir=$base,upperdir=$dir/upper,workdir=$dir/work $dir/root
echo %[3]s >$dir/root/etc/hostname
rm -f $dir/root/etc/resolv.conf $dir/root/etc/machine-id; echo "nameserver %[5]s" >$dir/root/etc/resolv.conf; touch $dir/root/etc/machine-id
[[ ! -f %[1]s/world/ca.pem ]] || cp %[1]s/world/ca.pem $dir/root/usr/local/share/ca-certificates/bench.crt
systemd-run --quiet --unit=bench-%[3]s --property=Delegate=yes --property=DeviceAllow='/dev/net/tun rw' \
  systemd-nspawn --quiet --boot --machine=%[3]s --directory=$dir/root --network-bridge=br-%[6]s --capability=CAP_NET_ADMIN,CAP_SYS_MODULE \
  --bind=/dev/net/tun --bind-ro=%[4]s:/share --bind=%[1]s/world:/srv/world --resolv-conf=off --timezone=off
`, work, rootfs, name, share, map[string]string{"abroad": "1.1.1.1", "iran": resolverAddr}[network], network)
	host(t, "mkdir -p "+work+"/world\n"+script)
	m.waitUp()
	m.sh("ip link set lo up; ip link set host0 up; ip addr add " + addr + "/24 dev host0; ip route add default via " + gateway)
	for _, a := range more {
		m.sh("ip addr add " + a + " dev host0")
	}
	m.sh("update-ca-certificates >/dev/null 2>&1 || true")
	return m
}

func (m machine) waitUp() {
	m.t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for {
		if out, err := m.try("systemctl is-system-running || true"); err == nil && (strings.Contains(out, "running") || strings.Contains(out, "degraded")) {
			return
		} else if time.Now().After(deadline) {
			m.t.Fatalf("%s did not start: %v %s", m.name, err, out)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// stop throws the container away.
func (m machine) stop() {
	_, _ = tryHost(fmt.Sprintf("set +e; exec 2>/dev/null; systemctl stop bench-%[1]s; systemctl reset-failed bench-%[1]s; while mountpoint -q %[2]s/m/%[1]s/root; do umount -l %[2]s/m/%[1]s/root; done",
		m.name, work))
}

// path returns where a file of the container lies on the host.
func (m machine) path(file string) string { return filepath.Join(work, "m", m.name, "root", file) }

func (m machine) try(script string) (string, error) {
	return m.tryFor(10*time.Minute, script)
}

func (m machine) tryFor(limit time.Duration, script string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, "systemd-run", "--machine="+m.name, "--wait", "--pipe", "--quiet", "--collect", "--service-type=exec",
		"--setenv=HOME=/root", "--setenv=LC_ALL=C.UTF-8", "--working-directory=/root", "bash", "-c", script)
	cmd.WaitDelay = time.Second
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	return out.String(), err
}

// sh runs a script as root in the container.
func (m machine) sh(script string) string {
	m.t.Helper()
	out, err := m.try("set -e; " + script)
	if err != nil {
		m.t.Fatalf("%s: %s\n%v\n%s", m.name, script, err, out)
	}
	return out
}

func (m machine) write(file string, data []byte) {
	m.t.Helper()
	path := m.path(file)
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, data, 0o644)); err != nil {
		m.t.Fatal(err)
	}
}

func (m machine) read(file string) string {
	m.t.Helper()
	data, err := os.ReadFile(m.path(file))
	if err != nil {
		m.t.Fatal(err)
	}
	return string(data)
}

// daemon starts a program that runs until the container ends or the unit is stopped.
func (m machine) daemon(unit, command string) {
	m.t.Helper()
	_, _ = m.try("systemctl stop " + unit + " 2>/dev/null; systemctl reset-failed " + unit + " 2>/dev/null")
	m.sh("systemd-run --quiet --collect --unit=" + unit + " bash -c " + quote("exec "+command))
}

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func eventually(t *testing.T, limit time.Duration, what string, check func() error) time.Duration {
	t.Helper()
	start := time.Now()
	for {
		err := check()
		if err == nil {
			return time.Since(start)
		}
		if time.Since(start) > limit {
			t.Fatalf("%s: not within %s: %v", what, limit, err)
		}
		time.Sleep(300 * time.Millisecond)
	}
}

const unboundConfig = `server:
  interface: %s
  access-control: 0.0.0.0/0 allow
  module-config: "iterator"
  use-syslog: no
  do-ip6: no
  username: ""
  chroot: ""
  pidfile: ""
  cache-max-negative-ttl: 1
  root-hints: "/srv/world/root.hints"
forward-zone:
  name: "ubuntu.com"
  forward-addr: 10.0.2.3
forward-zone:
  name: "cdn.cloudflare.net"
  forward-addr: 10.0.2.3
forward-zone:
  name: "debian.org"
  forward-addr: 10.0.2.3
forward-zone:
  name: "debian.map.fastlydns.net"
  forward-addr: 10.0.2.3
`

const pebbleConfig = `{"pebble":{"listenAddress":"` + worldAddr + `:14000","managementListenAddress":"` + worldAddr + `:15000",
"certificate":"/srv/world/pebble.pem","privateKey":"/srv/world/pebble.key","httpPort":80,"tlsPort":443,"ocspResponderURL":"",
"externalAccountBindingRequired":false,"profiles":{"default":{"description":"90 days","validityPeriod":7776000},"shortlived":{"description":"6 days","validityPeriod":518400}}}}`

// outside starts the internet: websites, DNS, certificate authority and CDN, and a resolver in Iran.
func outside(t *testing.T) (world, resolver machine) {
	t.Helper()
	clearRules(t)
	host(t, "rm -rf "+work+"/world")
	world = boot(t, "world", "tools", "abroad", worldAddr, cdnAddr+"/24", "1.1.1.1/32", "8.8.8.8/32", "9.9.9.9/32", "1.1.1.2/32", "94.140.14.14/32", "149.154.167.91/32")
	world.sh("systemctl disable --now unbound 2>/dev/null || true")
	world.daemon("world", "/share/world")
	eventually(t, 10*time.Second, "authority", func() error { _, err := os.Stat(work + "/world/ca.pem"); return err })
	hints := ". 3600 IN NS ns.bench.\nns.bench. 3600 IN A " + worldAddr + "\n"
	if err := os.WriteFile(work+"/world/root.hints", []byte(hints), 0o644); err != nil {
		t.Fatal(err)
	}
	listen := strings.Join([]string{"1.1.1.1", "8.8.8.8", "9.9.9.9"}, "\n  interface: ")
	world.write("/etc/bench-unbound.conf", fmt.Appendf(nil, unboundConfig, listen))
	world.daemon("dns", "unbound -d -c /etc/bench-unbound.conf")
	for address, names := range map[string][]string{"1.1.1.2": {"harm.bench"}, "94.140.14.14": {"harm.bench", "ads.bench"}} {
		refusing := address
		for _, name := range names {
			refusing += "\n  local-zone: \"" + name + ".\" always_nxdomain"
		}
		world.write("/etc/bench-"+address+".conf", fmt.Appendf(nil, unboundConfig, refusing))
		world.daemon("dns-"+address, "unbound -d -c /etc/bench-"+address+".conf")
	}
	world.sh(`cd /srv/world; openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 30 -subj /CN=acme.bench \
  -addext subjectAltName=DNS:acme.bench,IP:` + worldAddr + ` -keyout pebble.key -out pebble.pem 2>/dev/null; chmod 644 pebble.key`)
	world.write("/etc/pebble.json", []byte(pebbleConfig))
	world.daemon("acme", "env PEBBLE_VA_NOSLEEP=1 PEBBLE_WFE_NONCEREJECT=0 /share/clients/pebble -config /etc/pebble.json -dnsserver "+worldAddr+":53")
	eventually(t, 15*time.Second, "acme", func() error {
		_, err := world.try("curl -fsS --cacert /srv/world/pebble.pem https://acme.bench:15000/roots/0 --resolve acme.bench:15000:" + worldAddr + " -o /srv/world/acme-root.pem")
		return err
	})
	resolver = boot(t, "resolver", "tools", "iran", resolverAddr)
	resolver.sh("systemctl disable --now unbound 2>/dev/null || true")
	resolver.write("/etc/bench-unbound.conf", fmt.Appendf(nil, unboundConfig, resolverAddr))
	resolver.daemon("dns", "unbound -d -c /etc/bench-unbound.conf")
	eventually(t, 15*time.Second, "resolver", func() error {
		out, err := resolver.try("dig +short @" + resolverAddr + " site.bench")
		if err == nil && strings.TrimSpace(out) != worldAddr {
			err = fmt.Errorf("answer %q", out)
		}
		return err
	})
	return world, resolver
}

// addRecord does what the owner of a domain does by hand.
func addRecord(t *testing.T, world machine, kind, name, content string) {
	t.Helper()
	data, err := json.Marshal(map[string]any{"type": kind, "name": name, "content": content})
	if err != nil {
		t.Fatal(err)
	}
	world.sh("curl -fsS --cacert /srv/world/ca.pem -d " + quote(string(data)) + " https://api.cdn.bench/records >/dev/null")
}

// Conditions of the way between the two countries. Rules act on forwarded packets only.
func clearRules(t *testing.T) {
	t.Helper()
	host(t, "nft delete table inet bench 2>/dev/null || true; for d in br-iran br-abroad; do tc qdisc del dev $d root 2>/dev/null || true; done")
}

// rule drops or rejects what crosses the border.
func rule(t *testing.T, rules ...string) {
	t.Helper()
	host(t, "nft delete table inet bench 2>/dev/null || true; nft -f - <<'N'\ntable inet bench { chain border { type filter hook forward priority 0; policy accept;\n"+
		strings.Join(rules, "\n")+"\n}\n}\nN")
}

// line changes what crosses the border, in both directions. Servers abroad keep
// good connections to one another: everything that the host sends to Iran comes
// from abroad, but some of what it sends abroad comes from there too.
func line(t *testing.T, netem string) {
	t.Helper()
	host(t, "tc qdisc replace dev br-iran root netem "+netem+`
tc qdisc del dev br-abroad root 2>/dev/null || true
tc qdisc add dev br-abroad root handle 1: prio bands 4
tc qdisc add dev br-abroad parent 1:4 netem `+netem+`
tc filter add dev br-abroad parent 1: protocol ip u32 match ip src 11.2.0.0/24 flowid 1:4`)
}
