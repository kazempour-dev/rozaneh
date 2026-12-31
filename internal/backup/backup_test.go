package backup

import (
	"bytes"
	"compress/gzip"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/model"
	"github.com/kazempour-dev/rozaneh/internal/store"
)

const password = "correct horse battery"

func filled(t *testing.T) (*store.Store, []byte, string) {
	t.Helper()
	dir := t.TempDir()
	s, key, err := OpenStore(t.Context(), dir, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	u := model.User{ID: "u1", Nickname: "Lamp", Alias: "abc", BundleID: "everyday", Devices: 2, Period: model.Once, CreatedAt: time.Now()}
	u.Credentials.LinkToken = "token"
	if err := errors.Join(s.Put(t.Context(), "server", map[string]string{"a": "b"}), s.AddUser(t.Context(), &u), s.AddUsage(t.Context(), "abc", 77)); err != nil {
		t.Fatal(err)
	}
	return s, key, dir
}

func TestMoveToANewServer(t *testing.T) {
	old, key, _ := filled(t)
	var file bytes.Buffer
	if err := Write(t.Context(), &file, old, key, "1.0.0", password); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(file.Bytes(), []byte("Lamp")) {
		t.Error("the backup shows a nickname")
	}
	if _, err := Read(bytes.NewReader(file.Bytes()), "wrong password"); !errors.Is(err, ErrPassword) {
		t.Errorf("a wrong password: %v", err)
	}
	content, err := Read(bytes.NewReader(file.Bytes()), password)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	fresh, _, err := OpenStore(t.Context(), dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(Restore(t.Context(), fresh, dir, content), fresh.Close()); err != nil {
		t.Fatal(err)
	}
	again, _, err := OpenStore(t.Context(), dir, "")
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	u, err := again.UserByLink(t.Context(), "token")
	if err != nil || u.Nickname != "Lamp" || u.UsedBytes != 77 {
		t.Errorf("got %+v, %v", u, err)
	}
}

func TestCrashInTheMiddleOfARestore(t *testing.T) {
	old, key, _ := filled(t)
	tables, err := old.Dump(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	fresh, _, err := OpenStore(t.Context(), dir, "")
	if err != nil {
		t.Fatal(err)
	}
	next := os.WriteFile(filepath.Join(dir, nextKey), key, 0o600)
	if err := errors.Join(next, fresh.Load(t.Context(), tables), fresh.Close()); err != nil {
		t.Fatal(err)
	}
	again, _, err := OpenStore(t.Context(), dir, "")
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if _, err := again.UserByLink(t.Context(), "token"); err != nil {
		t.Error(err)
	}
}

func TestSaveKeepsTheNewest(t *testing.T) {
	s, key, _ := filled(t)
	dir := filepath.Join(t.TempDir(), "backups")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"2020-01-01-000000", "2020-01-02-000000"} {
		if err := os.WriteFile(filepath.Join(dir, name+extension), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Save(t.Context(), dir, 2, s, key, "1.0.0", password); err != nil {
		t.Fatal(err)
	}
	files, err := Files(dir)
	if err != nil || len(files) != 2 || strings.HasPrefix(files[1].Name, "2020-01-01") {
		t.Errorf("got %v, %v", files, err)
	}
	if _, err := Path(dir, "../"+files[0].Name); err == nil {
		t.Error("a path outside of the folder was accepted")
	}
}

func FuzzParse(f *testing.F) {
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	_, _ = z.Write([]byte(`{"format":1,"key":"AAAA","tables":{"kv":{"columns":["name"],"rows":[["server","x"]]}}}`))
	_ = z.Close()
	f.Add(b.Bytes())
	f.Fuzz(func(_ *testing.T, data []byte) { _, _ = parse(bytes.NewReader(data)) })
}

func TestHalfABackupIsNoBackup(t *testing.T) {
	folder := t.TempDir()
	path := filepath.Join(folder, "a"+extension)
	// A folder with this name stops the last step.
	if err := os.MkdirAll(filepath.Join(path, "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := writeWhole(path, []byte("data")); err == nil {
		t.Fatal("writing did not fail")
	}
	if entries, err := os.ReadDir(folder); err != nil || len(entries) != 1 {
		t.Errorf("left behind: %v %v", entries, err)
	}
}
