package importer

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const id = "5783a3e7-e373-51cd-8642-c83782b807c5"

func file(t testing.TB, statements ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "x-ui.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, s := range statements {
		if _, err := db.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

const traffic = "CREATE TABLE client_traffics (email TEXT, up INTEGER, down INTEGER)"

func TestOldForm(t *testing.T) {
	path := file(t, "CREATE TABLE inbounds (protocol TEXT, settings TEXT, listen TEXT)", traffic,
		`INSERT INTO inbounds VALUES ('vless', '{"clients":[{"id":"`+id+`","email":"lamp","totalGB":1000,"expiryTime":1900000000000}]}', '/etc/passwd')`,
		`INSERT INTO inbounds VALUES ('trojan', '{"clients":[{"password":"abcdefgh12345678","email":"lamp"},{"password":"weak","email":"boat","expiryTime":-86400000}]}', '')`, // gitleaks:allow
		`INSERT INTO inbounds VALUES ('trojan', 'not json', '')`,
		"INSERT INTO client_traffics VALUES ('lamp', 30, 12)")
	now := time.Unix(1800000000, 0)
	users, err := Read(t.Context(), path, now)
	if err != nil || len(users) != 2 {
		t.Fatalf("got %+v, %v", users, err)
	}
	lamp, boat := users[0], users[1]
	if lamp.UUID != id || lamp.Password != "abcdefgh12345678" || lamp.Quota != 1000 || lamp.Used != 42 || lamp.Expires.Unix() != 1900000000 {
		t.Errorf("got %+v", lamp)
	}
	if !boat.NewPassword || boat.Password != "" || !boat.Expires.Equal(now.Add(24*time.Hour)) {
		t.Errorf("got %+v", boat)
	}
}

func TestNewForm(t *testing.T) {
	path := file(t, "CREATE TABLE clients (uuid TEXT, password TEXT, email TEXT, total_gb INTEGER, expiry_time INTEGER)", traffic,
		"INSERT INTO clients VALUES ('"+id+"', NULL, 'a'||char(8238)||'b', -5, 0)")
	users, err := Read(t.Context(), path, time.Now())
	if err != nil || len(users) != 1 || users[0].Name != "ab" || users[0].Quota != 0 || !users[0].Expires.IsZero() {
		t.Errorf("got %+v, %v", users, err)
	}
}

func TestHostileFiles(t *testing.T) {
	view := file(t, "CREATE TABLE t (x TEXT)", "CREATE VIEW clients AS SELECT x AS uuid, x AS password, x AS email, 0 AS total_gb, 0 AS expiry_time FROM t")
	text := filepath.Join(t.TempDir(), "text")
	if err := os.WriteFile(text, []byte("SQLite format 3 but not really"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{view, text} {
		if _, err := Read(t.Context(), path, time.Now()); !errors.Is(err, ErrFile) {
			t.Errorf("%s: %v", path, err)
		}
	}
}

func FuzzRead(f *testing.F) {
	data, err := os.ReadFile(file(f, "CREATE TABLE clients (uuid TEXT, password TEXT, email TEXT, total_gb INTEGER, expiry_time INTEGER)",
		"INSERT INTO clients VALUES ('a', 'b', 'c', 1, 2)"))
	if err != nil {
		f.Fatal(err)
	}
	f.Add(data)
	f.Fuzz(func(t *testing.T, data []byte) {
		path := filepath.Join(t.TempDir(), "x")
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		users, _ := Read(t.Context(), path, time.Now())
		for _, u := range users {
			if u.Name == "" || u.Quota < 0 || u.Used < 0 {
				t.Errorf("got %+v", u)
			}
		}
	})
}
