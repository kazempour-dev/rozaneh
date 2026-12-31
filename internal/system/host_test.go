package system

import (
	"os"
	"path/filepath"
	"testing"
)

func files(t *testing.T, content map[string]string) string {
	t.Helper()
	folder := t.TempDir()
	for name, text := range content {
		if err := os.WriteFile(filepath.Join(folder, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return folder
}

func holds(t *testing.T, folder string, want map[string]string) {
	t.Helper()
	entries, err := os.ReadDir(folder)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != len(want) {
		t.Errorf("%d files, want %d: %v", len(entries), len(want), entries)
	}
	for name, text := range want {
		if data, err := os.ReadFile(filepath.Join(folder, name)); err != nil || string(data) != text {
			t.Errorf("%s holds %q (%v), want %q", name, data, err, text)
		}
	}
}

func TestReplaceDatabase(t *testing.T) {
	now := map[string]string{"rozaneh.db": "changed", "rozaneh.db-wal": "newer", "key": "k"}
	to := files(t, now)
	if err := replaceDatabase(to, files(t, map[string]string{"rozaneh.db": "good"})); err != nil {
		t.Fatal(err)
	}
	holds(t, to, map[string]string{"rozaneh.db": "good", "key": "k"})
}

func TestWithoutACopyTheDatabaseStays(t *testing.T) {
	now := map[string]string{"rozaneh.db": "only one", "rozaneh.db-wal": "log"}
	to := files(t, now)
	if err := replaceDatabase(to, files(t, nil)); err != nil {
		t.Fatal(err)
	}
	holds(t, to, now)
}

func TestACopyThatFailsLeavesTheDatabase(t *testing.T) {
	now := map[string]string{"rozaneh.db": "only one"}
	to, from := files(t, now), files(t, map[string]string{"rozaneh.db": "half"})
	// A folder in place of a file stops the copy in the middle.
	if err := os.Mkdir(filepath.Join(from, "rozaneh.db-wal"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := replaceDatabase(to, from); err == nil {
		t.Fatal("the copy did not fail")
	}
	holds(t, to, now)
}
