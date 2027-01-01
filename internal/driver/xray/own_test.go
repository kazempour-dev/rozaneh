package xray

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/certs"
)

func TestShape(t *testing.T) {
	good := []Shape{
		{Protocol: VLESS, Transport: Raw, Security: WithReality, Vision: true},
		{Protocol: VLESS, Transport: XHTTPWay, Security: WithReality, Path: "/a"},
		{Protocol: VLESS, Transport: GRPC, Security: WithReality, Path: "/a"},
		{Protocol: VLESS, Transport: WebSocket, Security: WithTLS, Path: "/a"},
		{Protocol: Trojan, Transport: Raw, Security: WithTLS},
		{Protocol: Trojan, Transport: Upgrade, Security: WithTLS, Path: "/a"},
		{Protocol: Shadowsocks, Cipher: ChaCha20},
	}
	for _, s := range good {
		if err := s.Validate(); err != nil {
			t.Errorf("%+v: %v", s, err)
		}
	}
	bad := map[string]Shape{
		"no encryption":               {Protocol: VLESS, Transport: Raw},
		"WebSocket inside REALITY":    {Protocol: VLESS, Transport: WebSocket, Security: WithReality, Path: "/a"},
		"Vision in Trojan":            {Protocol: Trojan, Transport: Raw, Security: WithTLS, Vision: true},
		"Vision over XHTTP":           {Protocol: VLESS, Transport: XHTTPWay, Security: WithTLS, Path: "/a", Vision: true},
		"a path with a quote":         {Protocol: VLESS, Transport: GRPC, Security: WithTLS, Path: `/a"`},
		"no path":                     {Protocol: VLESS, Transport: GRPC, Security: WithTLS},
		"a cipher in VLESS":           {Protocol: VLESS, Transport: Raw, Security: WithTLS, Cipher: AES128},
		"Shadowsocks with TLS":        {Protocol: Shadowsocks, Cipher: AES128, Security: WithTLS},
		"Shadowsocks without cipher":  {Protocol: Shadowsocks},
		"an unknown protocol":         {Protocol: "vmess", Transport: Raw, Security: WithTLS},
		"an unknown transport":        {Protocol: VLESS, Transport: "quic", Security: WithTLS, Path: "/a"},
		"an old, weak Shadowsocks":    {Protocol: Shadowsocks, Cipher: "rc4-md5"},
		"a path where there can't be": {Protocol: VLESS, Transport: Raw, Security: WithTLS, Path: "/a"},
	}
	for name, s := range bad {
		if !errors.Is(s.Validate(), ErrOwn) {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestShadowsocksKeys(t *testing.T) {
	key := []byte(strings.Repeat("k", KeySize))
	one, two := AES128.ClientPassword(key, "password-1"), AES128.ClientPassword(key, "password-2")
	if one == two || strings.Count(one, ":") != 1 || strings.Contains(one, "password") {
		t.Errorf("keys of two users: %s and %s", one, two)
	}
	if got := ChaCha20.ClientPassword(key, "password-1"); got != "password-1" {
		t.Errorf("an old cipher uses the password itself, not %s", got)
	}
}

// every returns a server with all sensible shapes.
func every(t *testing.T) Params {
	t.Helper()
	pair, err := certs.SelfSigned("www.example.com")
	if err != nil {
		t.Fatal(err)
	}
	certificate := Certificate{Chain: pair.Chain, Key: pair.Key}
	key := []byte(strings.Repeat("k", KeySize))
	reality := RealityKeys{Target: "www.example.org:443", PrivateKey: base64.RawURLEncoding.EncodeToString([]byte(strings.Repeat("r", 32))), ShortID: "0123456789abcdef"}
	p := Params{APIPort: 27001, FallbackPort: 27002, Shadowsocks: &SS{Port: 27003, Cipher: AES128, Key: key}}
	port := uint16(27004)
	add := func(s Shape) {
		if s.Validate() != nil {
			return
		}
		p.Own = append(p.Own, Own{ID: fmt.Sprintf("o%d", port), Port: port, Shape: s, RealityKeys: reality, Certificate: certificate, Key: key})
		port++
	}
	for _, c := range []Cipher{AES128, AES256, ChaCha20} {
		add(Shape{Protocol: Shadowsocks, Cipher: c})
	}
	for _, protocol := range []Protocol{VLESS, Trojan} {
		for _, transport := range []Transport{Raw, WebSocket, GRPC, Upgrade, XHTTPWay} {
			for _, security := range []Security{WithReality, WithTLS} {
				s := Shape{Protocol: protocol, Transport: transport, Security: security}
				if transport != Raw {
					s.Path = "/way"
				}
				add(s)
				s.Vision = true
				add(s)
			}
		}
	}
	tags := []string{TagShadowsocks}
	for _, o := range p.Own {
		tags = append(tags, o.Tag())
	}
	p.Users = []User{{Alias: "ali", UUID: "5783a3e7-e373-51cd-8642-c83782b807c5", Password: "my.Pass@1", Tags: tags}}
	return p
}

// TestRealXray starts the real core with every shape, and changes users while it runs.
func TestRealXray(t *testing.T) {
	p := every(t)
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	plan, err := p.Render()
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid(plan.Files[0].Data) {
		t.Fatal("the configuration is not JSON")
	}
	core := filepath.Join(os.Getenv("ROZANEH_TEST_CORES"), "xray")
	if _, err := os.Stat(core); err != nil {
		t.Log("xray is not here to check the file")
		return
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "config.json")
	if err := os.WriteFile(file, plan.Files[0].Data, 0o600); err != nil {
		t.Fatal(err)
	}
	server := exec.Command(core, "run", "-c", file)
	var said strings.Builder
	server.Stdout, server.Stderr = &said, &said
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = server.Process.Kill(); _ = server.Wait() }()
	api := func(args ...string) string {
		out, err := exec.Command(core, append([]string{"api", args[0], "--server=127.0.0.1:27001"}, args[1:]...)...).CombinedOutput()
		if err != nil {
			return string(out) + err.Error()
		}
		return string(out)
	}
	for range 50 {
		if !strings.Contains(api("statsquery"), "refused") {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	for _, tag := range p.Users[0].Tags {
		other := User{Alias: "other", UUID: "5783a3e7-e373-51cd-8642-c83782b807c6", Password: "other.Pass@2"}
		file, err := p.UsersFile(tag, other)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, file.Name)
		if err := os.WriteFile(path, file.Data, 0o600); err != nil {
			t.Fatal(err)
		}
		if out := api("adu", path); !strings.Contains(out, "Added 1 user") {
			t.Errorf("%s does not take a user: %s", tag, out)
		}
		if out := api("rmu", "-tag="+tag, "ali"); !strings.Contains(out, "Removed 1 user") {
			t.Errorf("%s does not lose a user: %s", tag, out)
		}
	}
	if t.Failed() {
		t.Log(said.String())
	}
}
