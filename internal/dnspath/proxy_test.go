package dnspath

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestEverybodyWhoMaySignInHasAnAccount(t *testing.T) {
	path := filepath.Join(t.TempDir(), "proxy.json")
	p := &proxy{path: path, accounts: map[string]*account{}}
	write := func(users int) {
		var c ProxyConfig
		for i := range users {
			c.Users = append(c.Users, ProxyUser{Name: strconv.Itoa(i)})
		}
		data, err := json.Marshal(c)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := p.load(); err != nil {
			t.Error(err)
		}
	}
	write(1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for n := range 200 {
			write(n + 1)
		}
	}()
	for {
		users := p.config.Load().Users
		p.mu.Lock()
		known := p.accounts[users[len(users)-1].Name] != nil
		p.mu.Unlock()
		if !known {
			t.Fatal("a user may sign in before the account exists")
		}
		select {
		case <-done:
			return
		default:
		}
	}
}

func TestLostAccessEndsConnections(t *testing.T) {
	path := filepath.Join(t.TempDir(), "proxy.json")
	p := &proxy{path: path, accounts: map[string]*account{}}
	write := func(users ...ProxyUser) {
		t.Helper()
		data, err := json.Marshal(ProxyConfig{Users: users})
		if err != nil {
			t.Fatal(err)
		}
		if err := errors.Join(os.WriteFile(path, data, 0o600), p.load()); err != nil {
			t.Fatal(err)
		}
	}
	a, b, renewed := ProxyUser{Name: "a", Hash: "1"}, ProxyUser{Name: "b", Hash: "1"}, ProxyUser{Name: "b", Hash: "2"}
	open := func(u ProxyUser) net.Conn {
		t.Helper()
		near, far := net.Pipe()
		t.Cleanup(func() { near.Close(); far.Close() })
		if account, _ := p.enter(u, near); account == nil {
			t.Fatalf("%s cannot connect", u.Name)
		}
		return far
	}
	ended := func(far net.Conn) bool {
		_ = far.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
		_, err := far.Read(make([]byte, 1))
		return errors.Is(err, io.EOF)
	}
	write(a, b)
	first, second := open(a), open(b)
	write(a, renewed)
	if ended(first) || !ended(second) {
		t.Error("a new password must end the connections of this user, and of nobody else")
	}
	if account, _ := p.enter(b, second); account != nil {
		t.Error("a sign-in with the old password still counts")
	}
	write(renewed)
	if !ended(first) {
		t.Error("a user without access is still connected")
	}
	if account, _ := p.enter(a, first); account != nil {
		t.Error("a user without access can enter")
	}
}
