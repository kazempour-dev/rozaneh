package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kazempour-dev/rozaneh/internal/agent"
	"github.com/kazempour-dev/rozaneh/internal/auth"
	"github.com/kazempour-dev/rozaneh/internal/bot"
	"github.com/kazempour-dev/rozaneh/internal/core"
	"github.com/kazempour-dev/rozaneh/internal/edge"
	"github.com/kazempour-dev/rozaneh/internal/secret"
	"github.com/kazempour-dev/rozaneh/internal/store"
)

type client struct {
	t       *testing.T
	handler http.Handler
	cookie  *http.Cookie
	token   string
	// stranger leaves out the header that only the panel's own page can send.
	stranger bool
}

func start(t *testing.T) *client {
	t.Helper()
	box, err := secret.NewBox(secret.NewKey())
	if err != nil {
		t.Fatal(err)
	}
	s, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"), box)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	// Nothing listens at the agent, so the services do not start. The panel must keep working.
	c, err := core.New(t.Context(), s, core.Config{Listen: 8443, Path: "/x/", Address: netip.MustParseAddr("203.0.113.10")}, agent.NewClient())
	if err != nil {
		t.Fatal(err)
	}
	if err := c.EnsurePanelPair(t.Context()); err != nil {
		t.Fatal(err)
	}
	a := &API{Core: c, Bot: bot.New(c, t.TempDir(), func() string { return "" }), Auth: auth.New(s), Exit: edge.NewExit(c), Dir: t.TempDir()}
	if err := a.Auth.CreateAdmin(t.Context(), "admin", "a long enough password"); err != nil {
		t.Fatal(err)
	}
	handler, _ := a.Handler()
	return &client{t: t, handler: handler}
}

// ask sends a request and fills into, which may be nil.
func (c *client) ask(method, path string, body, into any) (status int, code string) {
	c.t.Helper()
	var reader io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = bytes.NewReader(raw)
	}
	r := httptest.NewRequest(method, "/api"+path, reader)
	r.Header.Set("Content-Type", "application/json")
	if !c.stranger {
		r.Header.Set(RequestHeader, "panel")
	}
	if c.cookie != nil {
		r.AddCookie(c.cookie)
	}
	if c.token != "" {
		r.Header.Set("Authorization", "Bearer "+c.token)
	}
	w := httptest.NewRecorder()
	c.handler.ServeHTTP(w, r)
	for _, cookie := range w.Result().Cookies() {
		c.cookie = cookie
	}
	if w.Code >= http.StatusBadRequest {
		var p Problem
		_ = json.Unmarshal(w.Body.Bytes(), &p)
		return w.Code, p.Code
	}
	if into != nil {
		if err := json.Unmarshal(w.Body.Bytes(), into); err != nil {
			c.t.Fatalf("%s %s: %v", method, path, err)
		}
	}
	return w.Code, ""
}

func (c *client) signIn() {
	c.t.Helper()
	if status, code := c.ask("POST", "/session", map[string]string{"username": "admin", "password": "a long enough password"}, nil); code != "" {
		c.t.Fatalf("sign-in: %d %s", status, code)
	}
}

type fields = map[string]any

func newUser(name string) fields {
	return fields{"nickname": name, "bundle": "everyday", "services": []string{}, "quota": 0, "period": "monthly", "devices": 2}
}

func TestNothingWithoutSigningIn(t *testing.T) {
	c := start(t)
	a := &API{}
	_, description := a.Handler()
	for path, item := range description.Paths {
		if strings.HasPrefix(path, "/session") {
			continue
		}
		for method, operation := range map[string]any{"GET": item.Get, "POST": item.Post, "PUT": item.Put, "DELETE": item.Delete} {
			if raw, _ := json.Marshal(operation); string(raw) == "null" {
				continue
			}
			if status, code := c.ask(method, path, nil, nil); status != http.StatusUnauthorized || code != "signedOut" {
				t.Errorf("%s %s answers a stranger with %d %s", method, path, status, code)
			}
		}
	}
	for _, path := range []string{"/files/backups/x", "/files/edge/amd64"} {
		if status, _ := c.ask("GET", path, nil, nil); status != http.StatusUnauthorized {
			t.Errorf("%s answers a stranger with %d", path, status)
		}
	}
}

func TestOtherSitesCannotAct(t *testing.T) {
	c := start(t)
	c.signIn()
	if !c.cookie.HttpOnly || !c.cookie.Secure || c.cookie.SameSite != http.SameSiteStrictMode {
		t.Fatalf("the cookie is open to other sites: %v", c.cookie)
	}
	c.stranger = true
	if _, code := c.ask("POST", "/users", newUser("a"), nil); code != "foreign" {
		t.Fatalf("a request without the header of the panel: %q", code)
	}
}

func TestEditingReachesTheRightOne(t *testing.T) {
	c := start(t)
	c.signIn()
	var first, second User
	c.ask("POST", "/users", newUser("first"), &first)
	c.ask("POST", "/users", newUser("second"), &second)
	changed := newUser("renamed")
	changed["devices"] = 9
	// The change is stored, and the answer says that the services did not follow.
	if status, code := c.ask("PUT", "/users/"+second.ID, changed, nil); code != "services" {
		t.Fatalf("editing: %d %s", status, code)
	}
	c.ask("GET", "/users/"+first.ID, nil, &first)
	c.ask("GET", "/users/"+second.ID, nil, &second)
	if first.Nickname != "first" || second.Nickname != "renamed" || second.Devices != 9 {
		t.Fatalf("editing changed %+v and %+v", first, second)
	}
	for path, want := range map[string]string{"/users/nobody": "missing", "/edges/nobody": "missing"} {
		body := newUser("x")
		if strings.HasPrefix(path, "/edges") {
			body = fields{"name": "x", "reverse": false}
		}
		if _, code := c.ask("PUT", path, body, nil); code != want {
			t.Errorf("PUT %s: %q", path, code)
		}
	}
	bad := newUser("a\u202eb")
	if _, code := c.ask("POST", "/users", bad, nil); code != "nickname" {
		t.Errorf("a name that turns the text around: %q", code)
	}
}

func TestTokensKeepToTheirScope(t *testing.T) {
	c := start(t)
	c.signIn()
	secrets := map[string]string{}
	for _, scope := range []string{"read", "users", "admin"} {
		var made struct{ Secret string }
		if _, code := c.ask("POST", "/tokens", fields{"name": scope, "scope": scope}, &made); code != "" {
			t.Fatal(code)
		}
		secrets[scope] = made.Secret
	}
	program := &client{t: t, handler: c.handler, stranger: true}
	for _, x := range []struct {
		scope, method, path string
		body                any
		want                string
	}{
		{"read", "GET", "/users", nil, ""},
		{"read", "POST", "/users", newUser("a"), "scope"},
		{"read", "GET", "/backups", nil, "scope"},
		{"users", "POST", "/users", newUser("a"), ""},
		{"users", "PUT", "/shutdown", fields{"on": true}, "scope"},
		{"admin", "PUT", "/versions/check", fields{"on": false}, ""},
		{"admin", "POST", "/security/password", fields{"old": "a", "new": "b"}, "scope"},
		{"admin", "POST", "/backups", fields{"password": "a long enough password"}, "scope"},
		{"admin", "POST", "/tokens", fields{"name": "x", "scope": "admin"}, "scope"},
	} {
		program.token = secrets[x.scope]
		if _, code := program.ask(x.method, x.path, x.body, nil); code != x.want {
			t.Errorf("%s token: %s %s gives %q, want %q", x.scope, x.method, x.path, code, x.want)
		}
	}
	program.token = "invented"
	if _, code := program.ask("GET", "/users", nil, nil); code != "signedOut" {
		t.Errorf("an invented token: %q", code)
	}
}

func TestAuditNamesTheActor(t *testing.T) {
	c := start(t)
	c.signIn()
	c.ask("POST", "/users", newUser("private name"), nil)
	var log []store.AuditEntry
	c.ask("GET", "/audit", nil, &log)
	if len(log) != 1 || log[0].Action != "userAdd" || log[0].Actor != "admin" {
		t.Fatalf("the log says %+v", log)
	}
	if strings.Contains(log[0].Subject, "private") {
		t.Fatal("the log holds the name of a user")
	}
}

// Every operation about hiding must know which server is meant.
func TestHidingNamesTheServer(t *testing.T) {
	c := start(t)
	c.signIn()
	body := map[string]any{"domain": "www.example.com", "token": "x"}
	for _, request := range [][2]string{{"GET", "/hiding"}, {"POST", "/hiding"}, {"POST", "/hiding/check"}, {"DELETE", "/hiding"}, {"GET", "/hiding/leaks"}} {
		if status, code := c.ask(request[0], request[1]+"?edge=nobody", body, nil); status != http.StatusNotFound || code != "missing" {
			t.Errorf("%s %s for an unknown server: %d %s", request[0], request[1], status, code)
		}
	}
	var here Hiding
	if status, _ := c.ask("GET", "/hiding", nil, &here); status != http.StatusOK || here.Running || here.Error != nil || here.Domain != "" {
		t.Errorf("a request for an edge changed this server: %+v", here)
	}
}
