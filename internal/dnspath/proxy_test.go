package dnspath

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"testing"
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
