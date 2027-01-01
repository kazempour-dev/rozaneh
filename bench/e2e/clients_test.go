//go:build e2e

package e2e

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/links"
)

const socks = "--socks5-hostname 127.0.0.1:1080 "

// browse fetches a personal page as a browser does. Anything else gets the links for apps.
const browse = "curl -fsS --cacert /srv/world/acme-root.pem -A Mozilla/5.0 -H 'Accept: text/html' "

// visit loads the hidden page and a larger file through a way and checks where it comes out.
func visit(client machine, how, from string) error {
	out, err := client.tryFor(40*time.Second, "curl -fsS --max-time 15 "+how+"https://secret-site.bench/ip")
	if err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(out))
	}
	if got := strings.TrimSpace(out); got != from {
		return fmt.Errorf("the site saw %s, not %s", got, from)
	}
	out, err = client.tryFor(60*time.Second, "curl -fsS --max-time 40 "+how+"https://secret-site.bench/bytes/3000000 | wc -c")
	if err != nil || strings.TrimSpace(out) != "3000000" {
		return fmt.Errorf("the larger file: %w %s", err, strings.TrimSpace(out))
	}
	return nil
}

// must waits until the way works.
func must(t *testing.T, client machine, name, how, from string) {
	t.Helper()
	took := eventually(t, 25*time.Second, name, func() error { return visit(client, how, from) })
	t.Logf("%s moves data (after %s)", name, took.Round(100*time.Millisecond))
}

// xrayClient starts Xray with one of our links. It has no importer of its own, so the parts are placed by hand.
func xrayClient(t *testing.T, client machine, link string) {
	t.Helper()
	u, err := url.Parse(link)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	port, _ := strconv.Atoi(u.Port())
	stream := map[string]any{"network": map[string]string{"tcp": "raw", "": "raw"}[q.Get("type")], "security": q.Get("security")}
	if q.Get("type") != "tcp" && q.Get("type") != "" {
		stream["network"] = q.Get("type")
	}
	switch q.Get("security") {
	case "reality":
		stream["realitySettings"] = map[string]any{"serverName": q.Get("sni"), "publicKey": q.Get("pbk"), "shortId": q.Get("sid"), "fingerprint": q.Get("fp")}
	case "tls":
		tls := map[string]any{"serverName": q.Get("sni"), "fingerprint": q.Get("fp")}
		if q.Get("alpn") != "" {
			tls["alpn"] = strings.Split(q.Get("alpn"), ",")
		}
		if q.Get("pcs") != "" {
			tls["pinnedPeerCertSha256"] = q.Get("pcs")
		}
		// Xray brings its own list of public authorities, which cannot know the one of the bench.
		tls["certificates"] = []any{map[string]string{"usage": "verify", "certificateFile": "/srv/world/ca.pem"}}
		stream["tlsSettings"] = tls
	}
	switch q.Get("type") {
	case "xhttp":
		stream["xhttpSettings"] = map[string]any{"path": q.Get("path"), "host": q.Get("host"), "mode": q.Get("mode")}
	case "ws":
		stream["wsSettings"] = map[string]any{"path": q.Get("path"), "host": q.Get("host")}
	case "httpupgrade":
		stream["httpupgradeSettings"] = map[string]any{"path": q.Get("path"), "host": q.Get("host")}
	case "grpc":
		stream["grpcSettings"] = map[string]any{"serviceName": q.Get("serviceName")}
	}
	outbound := map[string]any{"streamSettings": stream}
	switch u.Scheme {
	case "vless":
		outbound["protocol"] = "vless"
		outbound["settings"] = map[string]any{"address": u.Hostname(), "port": port, "id": u.User.Username(), "encryption": q.Get("encryption"), "flow": q.Get("flow")}
	case "trojan":
		outbound["protocol"] = "trojan"
		outbound["settings"] = map[string]any{"address": u.Hostname(), "port": port, "password": u.User.Username()}
	case "ss":
		method, password := u.User.Username(), ""
		if secret, ok := u.User.Password(); ok {
			password = secret
		} else if raw, err := base64.RawURLEncoding.DecodeString(method); err == nil {
			method, password, _ = strings.Cut(string(raw), ":")
		}
		delete(outbound, "streamSettings")
		outbound["protocol"] = "shadowsocks"
		outbound["settings"] = map[string]any{"address": u.Hostname(), "port": port, "method": method, "password": password}
	default:
		t.Fatalf("no Xray client for %s", u.Scheme)
	}
	config, err := json.Marshal(map[string]any{
		"log":      map[string]string{"loglevel": "warning"},
		"inbounds": []any{map[string]any{"listen": "127.0.0.1", "port": 1080, "protocol": "socks", "settings": map[string]bool{"udp": true}}}, "outbounds": []any{outbound},
	})
	if err != nil {
		t.Fatal(err)
	}
	client.write("/root/xray.json", config)
	client.daemon("vpn", "/share/release/cores/xray run -c /root/xray.json")
}

// singBoxClient uses the file that the connect page offers, with a local entry instead of a tunnel interface.
func singBoxClient(t *testing.T, client machine, page, tag string) {
	t.Helper()
	raw := host(t, "curl -fsS --cacert "+work+"/world/acme-root.pem "+quote(page+"sing-box"))
	var config map[string]any
	if err := json.Unmarshal([]byte(raw), &config); err != nil {
		t.Fatal(err)
	}
	config["inbounds"] = []any{map[string]any{"type": "mixed", "tag": "in", "listen": "127.0.0.1", "listen_port": 1080}}
	config["route"] = map[string]any{"final": tag}
	delete(config, "dns")
	delete(config, "experimental")
	data, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	client.write("/root/sing-box.json", data)
	client.daemon("vpn", "/share/clients/sing-box run -c /root/sing-box.json")
}

// mihomoClient uses the Clash file of the connect page.
func mihomoClient(t *testing.T, client machine, page, name string) {
	t.Helper()
	client.sh("rm -rf /root/mihomo; mkdir -p /root/mihomo; curl -fsS --cacert /srv/world/acme-root.pem " + quote(page+"clash") + " -o /root/mihomo/full.yaml")
	var config map[string]any
	if err := json.Unmarshal([]byte(client.read("/root/mihomo/full.yaml")), &config); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(map[string]any{"mixed-port": 1080, "mode": "rule", "log-level": "warning", "proxies": config["proxies"], "rules": []string{"MATCH," + name}})
	if err != nil {
		t.Fatal(err)
	}
	client.write("/root/mihomo/config.yaml", data)
	client.daemon("vpn", "/share/clients/mihomo -d /root/mihomo")
}

// amneziaClient configures the official program through its socket, as the app does.
func amneziaClient(t *testing.T, client machine, file string) {
	t.Helper()
	settings := map[string]string{}
	for line := range strings.Lines(file) {
		if key, value, ok := strings.Cut(strings.TrimSpace(line), " = "); ok {
			settings[key] = value
		}
	}
	key := func(name string) string {
		raw, err := base64.StdEncoding.DecodeString(settings[name])
		if err != nil {
			t.Fatal(err)
		}
		return hex.EncodeToString(raw)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "set=1\nprivate_key=%s\n", key("PrivateKey"))
	for _, name := range []string{"Jc", "Jmin", "Jmax", "S1", "S2", "S3", "S4", "H1", "H2", "H3", "H4", "I1", "I2", "I3", "I4", "I5"} {
		if v := settings[name]; v != "" {
			fmt.Fprintf(&b, "%s=%s\n", strings.ToLower(name), v)
		}
	}
	fmt.Fprintf(&b, "replace_peers=true\npublic_key=%s\n", key("PublicKey"))
	if settings["PresharedKey"] != "" {
		fmt.Fprintf(&b, "preshared_key=%s\n", key("PresharedKey"))
	}
	fmt.Fprintf(&b, "endpoint=%s\npersistent_keepalive_interval=5\nreplace_allowed_ips=true\nallowed_ip=0.0.0.0/0\n\n", settings["Endpoint"])
	client.write("/root/awg.uapi", []byte(b.String()))
	client.daemon("vpn", "/share/release/cores/amneziawg-go -f vpn0")
	server, _, _ := strings.Cut(settings["Endpoint"], ":")
	v4, _, _ := strings.Cut(settings["Address"], ",")
	client.sh(`for i in $(seq 50); do [ -S /var/run/amneziawg/vpn0.sock ] && break; sleep 0.1; done
answer=$(python3 -c '
import socket
s = socket.socket(socket.AF_UNIX); s.connect("/var/run/amneziawg/vpn0.sock")
s.sendall(open("/root/awg.uapi","rb").read()); print(s.recv(4096).decode())')
case "$answer" in *errno=0*) ;; *) echo "$answer"; exit 1;; esac
ip addr add ` + v4 + ` dev vpn0; ip link set vpn0 mtu 1280 up
` + abroadRoute(server) + `ip route replace 0.0.0.0/1 dev vpn0; ip route replace 128.0.0.0/1 dev vpn0`)
}

// abroadRoute keeps the way to a server outside of the tunnel. A neighbour needs none.
func abroadRoute(server string) string {
	if strings.HasPrefix(server, "11.2.0.") {
		return ""
	}
	return "ip route replace " + server + " via 11.2.0.1; "
}

func openVPNClient(client machine, file string) {
	client.write("/root/client.ovpn", []byte(file))
	client.daemon("vpn", "openvpn --config /root/client.ovpn --verb 1")
}

// openConnectClient compares the certificate with the fingerprint on the connect page before it signs in, as people do.
func openConnectClient(t *testing.T, client machine, p links.Profile, page string) {
	t.Helper()
	u, err := url.Parse(p.Address)
	if err != nil {
		t.Fatal(err)
	}
	pin := client.sh(`openssl s_client -connect ` + u.Host + ` </dev/null 2>/dev/null | openssl x509 >oc.pem
print=$(openssl x509 -in oc.pem -noout -fingerprint -sha256 | cut -d= -f2 | tr -d : | tr A-F a-f)
for way in 0 1 2 3 4 5 6 7 8; do ` + browse + quote(page) + `"?device=windows&way=$way"; done >page.html
tr -d ': \n' <page.html | grep -qi "$print" || { echo "the page does not show $print"; exit 1; }
openssl x509 -in oc.pem -noout -pubkey | openssl pkey -pubin -outform der | openssl dgst -sha256 -binary | base64`)
	client.write("/root/oc-pass", []byte(p.Password+"\n"))
	client.daemon("vpn", "openconnect --protocol=anyconnect --non-inter --passwd-on-stdin --servercert pin-sha256:"+strings.TrimSpace(pin)+
		" --user "+p.Username+" "+quoteDouble(p.Address)+" < /root/oc-pass")
}

func quoteDouble(s string) string { return `"` + s + `"` }

// slipnetClient loads a page through SlipNet's own command-line program.
func slipnetClient(client machine, link string) {
	client.write("/root/slipnet", []byte(link))
	client.daemon("vpn", `/share/clients/slipnet "$(cat /root/slipnet)"`)
}

func (m machine) disconnect() {
	m.sh("systemctl stop vpn 2>/dev/null || true; ip route del 0.0.0.0/1 2>/dev/null || true; ip route del 128.0.0.0/1 2>/dev/null || true; for i in vpn0 tun0; do ip link del $i 2>/dev/null || true; done")
}

// stream loads a file that takes minutes, over one connection. It is fast enough
// to empty all buffers soon after the connection has ended.
func (m machine) stream(how string) {
	m.daemon("stream", "curl -fsS --no-keepalive --limit-rate 2M -o /root/stream "+how+"https://secret-site.bench/bytes/1000000000")
	m.sh("sleep 3; systemctl is-active --quiet stream")
}

func (m machine) streams() bool {
	before, _ := m.try("stat -c %s /root/stream")
	time.Sleep(3 * time.Second)
	after, _ := m.try("systemctl is-active --quiet stream && stat -c %s /root/stream")
	return after != "" && after != before
}
