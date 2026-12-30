// Package importer reads users from the backup of a 3x-ui panel. The file is
// treated as hostile: only names, credentials, quotas and dates are taken.
package importer

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	_ "modernc.org/sqlite" // SQLite driver

	"github.com/kazempour-dev/rozaneh/internal/model"
)

// ErrFile is returned for a file that is not a backup of 3x-ui.
var ErrFile = errors.New("this is not a backup of 3x-ui")

const (
	// MaxFile is the largest backup that is read.
	MaxFile  = 64 << 20
	maxUsers = 20000
	timeout  = 20 * time.Second
)

// User is what is taken from one client of 3x-ui.
type User struct {
	Name     string    `json:"name"`
	UUID     string    `json:"-"`
	Password string    `json:"-"`
	Quota    int64     `json:"quota"`
	Used     int64     `json:"used"`
	Expires  time.Time `json:"expires"`
	// NewPassword is true when the old password is too weak or has an unusual form.
	NewPassword bool `json:"newPassword"`
}

// client has the fields that both generations of 3x-ui share.
type client struct {
	ID         string `json:"id"`
	Password   string `json:"password"`
	Email      string `json:"email"`
	TotalGB    int64  `json:"totalGB"`
	ExpiryTime int64  `json:"expiryTime"`
}

// Read returns the clients in a backup file.
func Read(ctx context.Context, path string, now time.Time) ([]User, error) {
	if err := checkFile(path); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	// The file cannot change, cannot run its own functions and cannot be written to.
	address := url.URL{Scheme: "file", Path: path, RawQuery: "mode=ro&immutable=1&_pragma=trusted_schema(0)&_pragma=query_only(1)&_pragma=cell_size_check(1)"}
	db, err := sql.Open("sqlite", address.String())
	if err != nil {
		return nil, ErrFile
	}
	defer db.Close()
	tables, err := tableNames(ctx, db)
	if err != nil {
		return nil, ErrFile
	}
	var clients []client
	if tables["clients"] {
		clients, err = readClients(ctx, db)
	} else if tables["inbounds"] {
		clients, err = readInbounds(ctx, db)
	} else {
		return nil, ErrFile
	}
	if err != nil {
		return nil, ErrFile
	}
	used := map[string]int64{}
	if tables["client_traffics"] {
		if used, err = readTraffic(ctx, db); err != nil {
			return nil, ErrFile
		}
	}
	return convert(clients, used, now), nil
}

func checkFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	var head [16]byte
	if _, err := f.Read(head[:]); err != nil || string(head[:]) != "SQLite format 3\x00" || info.Size() > MaxFile {
		return ErrFile
	}
	return nil
}

// tableNames lists real tables. Views could hide other queries, so they do not count.
func tableNames(ctx context.Context, db *sql.DB) (map[string]bool, error) {
	names, err := query(ctx, db, func(r *sql.Rows) (string, error) {
		var name string
		return name, r.Scan(&name)
	}, "SELECT name FROM sqlite_master WHERE type = 'table' AND sql LIKE 'CREATE TABLE%'")
	set := map[string]bool{}
	for _, n := range names {
		set[n] = true
	}
	return set, err
}

func query[T any](ctx context.Context, db *sql.DB, read func(*sql.Rows) (T, error), text string) ([]T, error) {
	rows, err := db.QueryContext(ctx, text+" LIMIT 20000")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []T
	for rows.Next() {
		item, err := read(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

func readClients(ctx context.Context, db *sql.DB) ([]client, error) {
	return query(ctx, db, func(r *sql.Rows) (client, error) {
		var c client
		return c, r.Scan(&c.ID, &c.Password, &c.Email, &c.TotalGB, &c.ExpiryTime)
	}, "SELECT COALESCE(uuid, ''), COALESCE(password, ''), email, COALESCE(total_gb, 0), COALESCE(expiry_time, 0) FROM clients")
}

func readInbounds(ctx context.Context, db *sql.DB) ([]client, error) {
	settings, err := query(ctx, db, func(r *sql.Rows) (string, error) {
		var text string
		return text, r.Scan(&text)
	}, "SELECT settings FROM inbounds WHERE protocol IN ('vless', 'vmess', 'trojan') AND length(settings) < 33554432")
	if err != nil {
		return nil, err
	}
	var all []client
	for _, text := range settings {
		var s struct {
			Clients []client `json:"clients"`
		}
		if json.Unmarshal([]byte(text), &s) == nil {
			all = append(all, s.Clients...)
		}
	}
	return all, nil
}

func readTraffic(ctx context.Context, db *sql.DB) (map[string]int64, error) {
	type row struct {
		email string
		bytes int64
	}
	rows, err := query(ctx, db, func(r *sql.Rows) (row, error) {
		var x row
		return x, r.Scan(&x.email, &x.bytes)
	}, "SELECT email, MAX(0, COALESCE(up, 0)) + MAX(0, COALESCE(down, 0)) FROM client_traffics")
	used := map[string]int64{}
	for _, x := range rows {
		used[x.email] = x.bytes
	}
	return used, err
}

var goodPassword = regexp.MustCompile(`^[A-Za-z0-9_-]{16,64}$`)

func convert(clients []client, used map[string]int64, now time.Time) []User {
	list := []User{}
	seen := map[string]int{}
	for _, c := range clients {
		name := cleanName(c.Email)
		if name == "" || len(list) == maxUsers {
			continue
		}
		var u User
		if i, ok := seen[c.Email]; ok {
			// One person can be a client of several inbounds.
			u = list[i]
		} else {
			u = User{Name: name, Quota: clamp(c.TotalGB), Used: clamp(used[c.Email]), Expires: expiry(c.ExpiryTime, now)}
		}
		if id, err := uuid.Parse(c.ID); err == nil && u.UUID == "" {
			u.UUID = id.String()
		}
		if c.Password != "" && u.Password == "" {
			if goodPassword.MatchString(c.Password) {
				u.Password, u.NewPassword = c.Password, false
			} else {
				u.NewPassword = true
			}
		}
		if i, ok := seen[c.Email]; ok {
			list[i] = u
			continue
		}
		seen[c.Email] = len(list)
		list = append(list, u)
	}
	return list
}

func cleanName(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f || (r >= 0x200b && r <= 0x200f) || (r >= 0x202a && r <= 0x202e) || r == 0xfffd {
			return -1
		}
		return r
	}, s)
	runes := []rune(strings.TrimSpace(s))
	return strings.TrimSpace(string(runes[:min(len(runes), model.MaxNickname)]))
}

func clamp(n int64) int64 { return max(0, min(n, model.MaxQuota)) }

// expiry reads milliseconds. A negative number counts from the first use.
func expiry(ms int64, now time.Time) time.Time {
	const longest = int64(10 * 365 * 24 * time.Hour / time.Millisecond)
	switch {
	case ms == 0:
		return time.Time{}
	case ms < 0:
		return now.Add(time.Duration(min(-max(ms, -longest), longest)) * time.Millisecond).UTC()
	}
	return time.UnixMilli(min(ms, now.UnixMilli()+longest)).UTC()
}
