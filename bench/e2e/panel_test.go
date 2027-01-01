//go:build e2e

package e2e

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/api"
	"github.com/kazempour-dev/rozaneh/internal/core"
	"github.com/kazempour-dev/rozaneh/internal/links"
	"github.com/kazempour-dev/rozaneh/internal/model"
)

// panel is an administrator in front of a browser.
type panel struct {
	t                  *testing.T
	machine            machine
	url                string
	username, password string
	fingerprint        string
	http               *http.Client
}

// writeSettings tells an installation about the bench's stand-ins for public services.
func writeSettings(t *testing.T, m machine) {
	t.Helper()
	ca, err := os.ReadFile(work + "/world/pebble.pem")
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(map[string]any{
		"acme":       map[string]string{"directory": "https://acme.bench:14000/dir", "ca": string(ca)},
		"cloudflare": "https://api.cdn.bench/client/v4", "telegram": "https://telegram.bench", "resolvers": []string{resolverAddr + ":53"}, "realityTargets": []string{"target.bench:443"},
	})
	if err != nil {
		t.Fatal(err)
	}
	m.write("/root/settings.json", data)
}

const fromMirror = "bash /share/install.sh --mirror https://site.bench/mirror --mirror-key /share/mirror.pub "

// installServer runs the one command and reads what it prints.
func installServer(t *testing.T, m machine, command, options string) *panel {
	t.Helper()
	writeSettings(t, m)
	out := m.sh(command + "--config /root/settings.json --address " + m.addr + " " + options)
	p := &panel{
		t: t, machine: m, url: printed(out, "Address"), username: printed(out, "Username"), password: printed(out, "Password"), fingerprint: printed(out, "Certificate fingerprint"),
	}
	if p.url == "" {
		t.Fatalf("the installer printed no address:\n%s", out)
	}
	p.connect()
	return p
}

func printed(out, name string) string {
	found := regexp.MustCompile(`(?m)/ ` + name + `: (\S+)$`).FindStringSubmatch(out)
	if found == nil {
		return ""
	}
	return found[1]
}

// connect trusts the public authority, or the certificate whose fingerprint the installer has shown.
func (p *panel) connect() {
	p.t.Helper()
	pool := x509.NewCertPool()
	root, err := os.ReadFile(work + "/world/acme-root.pem")
	if err != nil {
		p.t.Fatal(err)
	}
	pool.AppendCertsFromPEM(root)
	if p.fingerprint != "" {
		u, err := url.Parse(p.url)
		if err != nil {
			p.t.Fatal(err)
		}
		pem := p.machine.sh("echo | openssl s_client -connect " + u.Host + " 2>/dev/null | openssl x509")
		shown := p.machine.sh("echo | openssl s_client -connect " + u.Host + " 2>/dev/null | openssl x509 -noout -fingerprint -sha256")
		if got := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(shown[strings.Index(shown, "=")+1:]), ":", "")); got != p.fingerprint {
			p.t.Fatalf("the installer showed fingerprint %s, the panel has %s", p.fingerprint, got)
		}
		pool.AppendCertsFromPEM([]byte(pem))
	}
	jar, _ := cookiejar.New(nil)
	p.http = &http.Client{Jar: jar, Timeout: 5 * time.Minute, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}}
}

func (p *panel) try(method, path string, in, out any) error {
	var body io.Reader
	switch x := in.(type) {
	case nil:
	case []byte:
		body = bytes.NewReader(x)
	default:
		data, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	}
	request, err := http.NewRequest(method, p.url+"api"+path, body)
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(api.RequestHeader, "bench")
	response, err := p.http.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		return err
	}
	if response.StatusCode >= 300 {
		var problem api.Problem
		if json.Unmarshal(data, &problem) == nil && problem.Code != "" {
			return &problem
		}
		return fmt.Errorf("%s %s: %s", method, path, response.Status)
	}
	if raw, ok := out.(*[]byte); ok {
		*raw = data
		return nil
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(data, out)
}

func (p *panel) do(method, path string, in, out any) {
	p.t.Helper()
	if err := p.try(method, path, in, out); err != nil {
		p.t.Fatalf("%s %s: %v", method, path, err)
	}
}

func (p *panel) signIn() {
	p.t.Helper()
	p.do("POST", "/session", map[string]string{"username": p.username, "password": p.password}, nil)
}

// setUp answers the three questions and returns the first user.
func (p *panel) setUp() api.User {
	p.t.Helper()
	p.signIn()
	var first api.User
	p.do("POST", "/setup", map[string]string{"audience": "family"}, &first)
	return first
}

func (p *panel) switchOn(services ...model.ServiceID) {
	p.t.Helper()
	for _, id := range services {
		p.do("PUT", "/services/"+string(id), map[string]bool{"on": true}, nil)
	}
}

// healthy fails when a service that is on does not run.
func (p *panel) healthy() {
	p.t.Helper()
	eventually(p.t, 40*time.Second, "all services run", func() error {
		var o api.Overview
		if err := p.try("GET", "/overview", nil, &o); err != nil {
			return err
		}
		if len(o.Problems) > 0 {
			return fmt.Errorf("problems: %v", o.Problems)
		}
		for _, s := range o.Services {
			if s.On && !s.Closed && !s.Running {
				return fmt.Errorf("%s does not run", s.ID)
			}
		}
		return nil
	})
}

func (p *panel) addUser(name string, services ...model.ServiceID) api.User {
	p.t.Helper()
	var u api.User
	p.do("POST", "/users", map[string]any{"nickname": name, "bundle": "everyday", "services": append([]model.ServiceID{}, services...), "quota": 0, "period": "once", "devices": 3}, &u)
	return u
}

func (p *panel) links(id string) api.UserLinks {
	p.t.Helper()
	var l api.UserLinks
	p.do("GET", "/users/"+id+"/links", nil, &l)
	return l
}

func (p *panel) profile(id string, service model.ServiceID, match string) links.Profile {
	p.t.Helper()
	for _, x := range p.links(id).Profiles {
		if x.Service == service && strings.Contains(x.Name, match) {
			return x
		}
	}
	p.t.Fatalf("user has no profile for %s with %q", service, match)
	return links.Profile{}
}

func (p *panel) settings() core.Settings {
	p.t.Helper()
	var s api.ServerSettings
	p.do("GET", "/settings", nil, &s)
	return s.Settings
}

// shows waits until the panel counts the devices of a user.
func (p *panel) shows(t *testing.T, id, what string, connected, relayed int) {
	t.Helper()
	took := eventually(t, 60*time.Second, what, func() error {
		var u api.User
		if err := p.try("GET", "/users/"+id, nil, &u); err != nil {
			return err
		}
		if u.Connected != connected || u.Relayed != relayed {
			return fmt.Errorf("the panel shows %d devices, %d of them through Iran", u.Connected, u.Relayed)
		}
		return nil
	})
	t.Logf("%s: %d devices, %d through Iran (after %s)", what, connected, relayed, took.Round(time.Second))
}

func (p *panel) act(action string, users ...api.User) {
	p.t.Helper()
	ids := make([]string, len(users))
	for i, u := range users {
		ids[i] = u.ID
	}
	p.do("POST", "/users/actions", map[string]any{"action": action, "ids": ids}, nil)
}

// waitForNobody lets the cores forget the clients of an earlier step. A session
// without a sign of life counts for a minute, and the panel asks every 20 seconds.
func (p *panel) waitForNobody(t *testing.T, id string) {
	t.Helper()
	// Before the next question, the panel shows an older count.
	time.Sleep(25 * time.Second)
	eventually(t, 2*time.Minute, "nobody is connected", func() error {
		var u api.User
		if err := p.try("GET", "/users/"+id, nil, &u); err != nil {
			return err
		}
		if u.Connected != 0 {
			return fmt.Errorf("%d devices", u.Connected)
		}
		return nil
	})
}

// total is the traffic of a user since the beginning.
func (p *panel) total(id string) int64 {
	p.t.Helper()
	var u api.User
	p.do("GET", "/users/"+id, nil, &u)
	return u.Total
}
