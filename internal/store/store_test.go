package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/model"
	"github.com/kazempour-dev/rozaneh/internal/secret"
)

// open uses SQLite, and PostgreSQL when ROZANEH_TEST_POSTGRES names a server.
func open(t *testing.T) (*Store, string) {
	t.Helper()
	box, err := secret.NewBox(secret.NewKey())
	if err != nil {
		t.Fatal(err)
	}
	address := os.Getenv("ROZANEH_TEST_POSTGRES")
	if address == "" {
		address = filepath.Join(t.TempDir(), "test.db")
	}
	s, err := Open(t.Context(), address, box)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, table := range []string{"kv", "users", "pairings", "samples", "edges"} {
			_, _ = s.db.Exec("DELETE FROM " + table)
		}
		s.Close()
	})
	return s, address
}

func user(name string) *model.User {
	return &model.User{
		ID: name, Alias: name, Nickname: "نام " + name, BundleID: "everyday", Period: model.Monthly, Devices: 1,
		PeriodStart: time.Unix(1000, 0).UTC(), CreatedAt: time.Unix(1000, 0).UTC(),
		Credentials: model.Credentials{Password: "very-secret-" + name, LinkToken: "link-" + name},
	}
}

func TestUsers(t *testing.T) {
	s, _ := open(t)
	ctx := t.Context()
	for _, name := range []string{"a", "b", "c"} {
		if err := s.AddUser(ctx, user(name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.DeleteUser(ctx, "b"); err != nil {
		t.Fatal(err)
	}
	d := user("d")
	if err := s.AddUser(ctx, d); err != nil || d.Slot != 1 {
		t.Errorf("the free slot was not used again: %d, %v", d.Slot, err)
	}
	if err := s.AddUsage(ctx, "a", 50); err != nil {
		t.Fatal(err)
	}
	got, err := s.UserByLink(ctx, "link-a")
	if err != nil || got.UsedBytes != 50 || got.Credentials.Password != "very-secret-a" {
		t.Errorf("got %+v, %v", got, err)
	}
	got.Paused = true
	if err := s.SaveUser(ctx, got); err != nil {
		t.Fatal(err)
	}
	if again, _ := s.User(ctx, "a"); !again.Paused || again.UsedBytes != 50 {
		t.Errorf("got %+v", again)
	}
	if _, err := s.UserByLink(ctx, "link-b"); !errors.Is(err, ErrNotFound) {
		t.Errorf("got %v", err)
	}
}

func TestPairingIsUsedOnce(t *testing.T) {
	s, _ := open(t)
	ctx, now := t.Context(), time.Now()
	add := func(id string, expires time.Time) {
		if err := s.AddPairing(ctx, Pairing{ID: id, Kind: "online", CreatedAt: now, ExpiresAt: expires, Secrets: []byte(`"x"`)}); err != nil {
			t.Fatal(err)
		}
	}
	add("good", now.Add(time.Minute))
	add("old", now.Add(-time.Minute))
	if err := s.UsePairing(ctx, "good", "edge", now); err != nil {
		t.Error(err)
	}
	for _, id := range []string{"good", "old", "unknown"} {
		if err := s.UsePairing(ctx, id, "edge", now); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s: %v", id, err)
		}
	}
}

func TestSecretsAreSealedOnDisk(t *testing.T) {
	s, path := open(t)
	if s.postgres {
		t.Skip("looks into the SQLite file")
	}
	if err := errors.Join(s.AddUser(t.Context(), user("a")), s.Put(t.Context(), "server", "hidden-value")); err != nil {
		t.Fatal(err)
	}
	copied := filepath.Join(t.TempDir(), "copy.db")
	if err := s.Snapshot(t.Context(), copied); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{path, path + "-wal", copied} {
		data, _ := os.ReadFile(file)
		for _, text := range []string{"very-secret", "hidden-value", "link-a"} {
			if strings.Contains(string(data), text) {
				t.Errorf("%s shows %q", filepath.Base(file), text)
			}
		}
	}
}
