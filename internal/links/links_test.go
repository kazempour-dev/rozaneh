package links

import (
	"encoding/base64"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/kazempour-dev/rozaneh/internal/certs"
	"github.com/kazempour-dev/rozaneh/internal/driver"
	"github.com/kazempour-dev/rozaneh/internal/driver/awg"
	"github.com/kazempour-dev/rozaneh/internal/driver/xray"
	"github.com/kazempour-dev/rozaneh/internal/model"
	"github.com/kazempour-dev/rozaneh/internal/netrule"
)

func sample(t *testing.T, edit ...func(*Server)) []Profile {
	t.Helper()
	cert, err := certs.SelfSigned("www.example.com")
	if err != nil {
		t.Fatal(err)
	}
	tls := TLS{ServerName: "www.example.com", Pin: cert.Fingerprint(), Certificate: cert.Chain}
	private, _ := awg.NewKeys()
	userPrivate, userPublic := awg.NewKeys()
	reality := Reality{ServerName: "www.example.org", PublicKey: "jNXHt1yRo0vDuchQlIP6Z0ZvjT3KtzVI-T4E7RoLJS0", ShortID: "0123456789abcdef"}
	key := []byte(strings.Repeat("k", xray.KeySize))
	s := Server{
		Hosts:         []Host{{Label: "Iran 1", Address: "192.0.2.9"}, {Address: "2001:db8::1"}},
		Reality:       Port{Port: 443, Reality: reality},
		XHTTP:         Port{Port: 8001, Reality: reality, Path: "/abcd/ef"},
		Trojan:        Port{Port: 8002, TLS: tls},
		Hysteria2:     Port{Port: 8003, TLS: tls, Obfuscation: "obfuscation-secret"},
		XHTTPHidden:   []Hidden{{Domain: "cdn.example.com", Port: 8443, Path: "/hidden", Encryption: "mlkem768x25519plus.native.0rtt.LFg2wAPMiHtR8IeEGTWyajDZkAGVXKke_vfUAMIJphw"}},
		TrojanHidden:  []Hidden{{Domain: "cdn.example.com", Port: 2053, Path: "/hidden2"}},
		AmneziaWG:     &awg.Params{Port: 8004, PrivateKey: private, Obfuscation: awg.NewObfuscation(), Network: driver.Network{}},
		OpenConnect:   &Port{Port: 8005, Path: "camouflage"},
		OpenVPN:       map[string]uint16{"udp": 8006, "tcp": 8007},
		OpenVPNConfig: func(network, address string, _ uint16) string { return network + " " + address },
		Shadowsocks:   Shadowsocks{Port: 8008, Cipher: xray.AES128, Key: key},
		Telegram:      Telegram{Port: 8009, Key: []byte("0123456789abcdef"), Site: "www.example.org"},
		DNS:           &DNS{VayDNSDomain: "t.example.com", VayDNSKey: "ab", Resolvers: []netip.AddrPort{netip.MustParseAddrPort("1.1.1.1:53")}},
	}
	for _, f := range edit {
		f(&s)
	}
	u := model.User{Alias: "abc", Nickname: "secret name", Credentials: model.Credentials{
		UUID: "5783a3e7-e373-51cd-8642-c83782b807c5", Password: "pass-word-1234567890", AWGPrivateKey: userPrivate, AWGPublicKey: userPublic,
	}}
	peer := awg.Peer{Alias: "abc", PublicKey: userPublic, Address4: netip.MustParseAddr("10.7.0.2"), Address6: netip.MustParseAddr("fd00::2")}
	return Build(s, u, peer, func(model.ServiceID) bool { return true })
}

func TestBuildCoversEveryServiceInOrder(t *testing.T) {
	var order []model.ServiceID
	for _, p := range sample(t) {
		if len(order) == 0 || order[len(order)-1] != p.Service {
			order = append(order, p.Service)
		}
		if strings.Contains(p.Text+p.Name+p.FileName, "secret name") {
			t.Errorf("%s contains the nickname", p.Name)
		}
	}
	if len(order) != len(model.Catalogue) {
		t.Fatalf("got %v", order)
	}
	for i, s := range model.Catalogue {
		if order[i] != s.ID {
			t.Errorf("place %d: got %s, want %s", i, order[i], s.ID)
		}
	}
}

func TestTelegramLink(t *testing.T) {
	var got []string
	for _, p := range sample(t) {
		if p.Service == model.Telegram {
			got = append(got, p.Text)
		}
	}
	const secret = "&port=8009&secret=ee303132333435363738396162636465667777772e6578616d706c652e6f7267"
	if want := []string{"tg://proxy?server=192.0.2.9" + secret, "tg://proxy?server=2001%3Adb8%3A%3A1" + secret}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestBase64Subscription(t *testing.T) {
	raw, err := base64.StdEncoding.DecodeString(Base64(sample(t)))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(raw), "\n")
	if len(lines) != 12 {
		t.Errorf("got %d links", len(lines))
	}
	for _, want := range []string{
		"vless://5783a3e7-e373-51cd-8642-c83782b807c5@192.0.2.9:443?", "@[2001:db8::1]:8002?", "pcs=", "pinSHA256=", "#VLESS%20REALITY%20(Iran%201)",
	} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("%q is missing in\n%s", want, raw)
		}
	}
	if strings.Contains(string(raw), "nsecure") {
		t.Error("a link switches the certificate check off")
	}
}

// own adds every sensible configuration made by hand.
func own(s *Server) {
	s.Brand, s.Names = "کانال من", map[model.ServiceID]string{model.Trojan: "سریع"}
	for _, protocol := range []xray.Protocol{xray.VLESS, xray.Trojan, xray.Shadowsocks} {
		for _, transport := range []xray.Transport{"", xray.Raw, xray.WebSocket, xray.GRPC, xray.Upgrade, xray.XHTTPWay} {
			for _, security := range []xray.Security{"", xray.WithReality, xray.WithTLS} {
				o := Own{Name: "My way", Port: 9000, Shape: xray.Shape{Protocol: protocol, Transport: transport, Security: security}}
				if transport != xray.Raw && transport != "" {
					o.Path = "/way"
				}
				if protocol == xray.Shadowsocks {
					o.Cipher = xray.ChaCha20
				}
				if o.Validate() == nil {
					o.Reality, o.TLS, o.Fingerprint, o.Key = s.Reality.Reality, s.Trojan.TLS, "firefox", s.Shadowsocks.Key
					s.Own = append(s.Own, o)
				}
			}
		}
	}
}

func TestNames(t *testing.T) {
	names := map[string]bool{}
	for _, p := range sample(t, own) {
		if names[p.Name] {
			t.Errorf("two links are called %s", p.Name)
		}
		names[p.Name] = true
		if !strings.HasPrefix(p.Name, "کانال من - ") {
			t.Errorf("%s lacks the brand", p.Name)
		}
		if u, err := url.Parse(p.Text); p.Kind == KindLink && p.Service != model.DNS && p.Service != model.Telegram && (err != nil || u.Fragment != p.Name) {
			t.Errorf("the link of %s carries another name: %v", p.Name, err)
		}
	}
	for _, want := range []string{"کانال من - سریع (Iran 1)", "کانال من - My way", "کانال من - My way 2", "کانال من - DNS 1"} {
		if !names[want] {
			t.Errorf("%s is missing in %v", want, names)
		}
	}
}

func TestOnlyOwn(t *testing.T) {
	for _, p := range sample(t, own, func(s *Server) { s.OnlyOwn = true }) {
		if sameCore(p.Service) && !strings.Contains(p.Name, "My way") {
			t.Errorf("%s was not made by hand", p.Name)
		}
	}
}

// TestRealApps lets the real cores check our configurations when they are installed.
func TestRealApps(t *testing.T) {
	profiles := sample(t, own)
	for _, app := range []struct {
		name  string
		build func([]Profile, Ways) ([]byte, error)
		args  func(file string) []string
	}{
		{"sing-box", SingBox, func(f string) []string { return []string{"check", "-c", f} }},
		{"mihomo", Clash, func(f string) []string { return []string{"-t", "-d", filepath.Dir(f), "-f", f} }},
	} {
		for name, ways := range map[string]Ways{"plain": {}, "all": {IranDirect: true, Filter: netrule.Ads}} {
			config, err := app.build(profiles, ways)
			if err != nil {
				t.Fatal(err)
			}
			for _, sign := range []string{`"185.160.104.0/22"`, "IP-CIDR,185.160.104.0/22,DIRECT"} {
				if strings.Contains(string(config), sign) && !ways.IranDirect {
					t.Errorf("%s, %s: Iranian networks leave the VPN", app.name, name)
				}
			}
			if all := strings.Contains(string(config), "185.160.104.0/22") && strings.Contains(string(config), "94.140.14.14"); all != ways.IranDirect {
				t.Errorf("%s, %s: the choices of the owner are not followed", app.name, name)
			}
			path := filepath.Join(os.Getenv("ROZANEH_TEST_CORES"), app.name)
			if _, err := os.Stat(path); err != nil {
				t.Logf("%s is not here to check the file", app.name)
				continue
			}
			file := filepath.Join(t.TempDir(), "config.json")
			if err := os.WriteFile(file, config, 0o600); err != nil {
				t.Fatal(err)
			}
			if out, err := exec.Command(path, app.args(file)...).CombinedOutput(); err != nil {
				t.Errorf("%s, %s: %v\n%s", app.name, name, err, out)
			}
		}
	}
}
