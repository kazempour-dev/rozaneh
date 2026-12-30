// Package store keeps Rozaneh's data in SQLite or PostgreSQL. Secrets are
// sealed before they reach the database.
package store

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib" // PostgreSQL driver
	_ "modernc.org/sqlite"             // SQLite driver

	"github.com/kazempour-dev/rozaneh/internal/model"
	"github.com/kazempour-dev/rozaneh/internal/secret"
)

//go:embed schema.sql
var schema string

// ErrNotFound is returned when a row does not exist.
var ErrNotFound = errors.New("not found")

// Store is the database.
type Store struct {
	db       *sql.DB
	box      *secret.Box
	postgres bool
}

// Open connects to PostgreSQL when the address starts with postgres://, and
// otherwise to the SQLite file with this path.
func Open(ctx context.Context, address string, box *secret.Box) (*Store, error) {
	s := &Store{box: box, postgres: strings.HasPrefix(address, "postgres://")}
	var err error
	if s.postgres {
		s.db, err = sql.Open("pgx", address)
	} else {
		s.db, err = sql.Open("sqlite", "file:"+address+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(10000)&_pragma=synchronous(NORMAL)&_txlock=immediate")
	}
	if err != nil {
		return nil, err
	}
	if !s.postgres {
		s.db.SetMaxOpenConns(1)
	}
	for statement := range strings.SplitSeq(schema, ";\n") {
		if strings.TrimSpace(statement) == "" {
			continue
		}
		if _, err := s.db.ExecContext(ctx, statement); err != nil {
			s.db.Close()
			return nil, fmt.Errorf("prepare the database: %w", err)
		}
	}
	return s, s.addBundles(ctx)
}

// Close ends all connections.
func (s *Store) Close() error { return s.db.Close() }

// Snapshot writes a consistent copy of a SQLite database to a new file.
func (s *Store) Snapshot(ctx context.Context, path string) error {
	if s.postgres {
		return errors.New("use pg_dump to back up PostgreSQL")
	}
	_, err := s.db.ExecContext(ctx, "VACUUM INTO ?", path)
	return err
}

// q writes the placeholders in the form of the database.
func (s *Store) q(query string) string {
	if !s.postgres {
		return query
	}
	var b strings.Builder
	n := 0
	for _, r := range query {
		if r == '?' {
			n++
			b.WriteString("$" + strconv.Itoa(n))
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func (s *Store) exec(ctx context.Context, query string, args ...any) error {
	_, err := s.db.ExecContext(ctx, s.q(query), args...)
	return err
}

// change runs a statement that must touch a row.
func (s *Store) change(ctx context.Context, query string, args ...any) error {
	result, err := s.db.ExecContext(ctx, s.q(query), args...)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n == 0 {
		return errors.Join(err, ErrNotFound)
	}
	return nil
}

type scanner interface{ Scan(...any) error }

func list[T any](ctx context.Context, s *Store, read func(scanner) (T, error), query string, args ...any) ([]T, error) {
	rows, err := s.db.QueryContext(ctx, s.q(query), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []T{}
	for rows.Next() {
		item, err := read(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func one[T any](ctx context.Context, s *Store, read func(scanner) (T, error), query string, args ...any) (T, error) {
	item, err := read(s.db.QueryRowContext(ctx, s.q(query), args...))
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return item, err
}

// Get reads a sealed setting.
func (s *Store) Get(ctx context.Context, name string, into any) error {
	sealed, err := one(ctx, s, func(r scanner) (v string, err error) { return v, r.Scan(&v) }, "SELECT value FROM kv WHERE name = ?", name)
	if err != nil {
		return err
	}
	return s.box.Open("kv/"+name, sealed, into)
}

// Put seals and writes a setting.
func (s *Store) Put(ctx context.Context, name string, value any) error {
	sealed, err := s.box.Seal("kv/"+name, value)
	if err != nil {
		return err
	}
	return s.exec(ctx, "INSERT INTO kv (name, value) VALUES (?, ?) ON CONFLICT (name) DO UPDATE SET value = excluded.value", name, sealed)
}

// Delete removes a setting.
func (s *Store) Delete(ctx context.Context, name string) error {
	return s.exec(ctx, "DELETE FROM kv WHERE name = ?", name)
}

func (s *Store) addBundles(ctx context.Context) error {
	for i, b := range model.BuiltinBundles() {
		if err := s.exec(ctx, "INSERT INTO bundles (id, name, builtin, every, services, position) VALUES (?, ?, 1, ?, ?, ?) ON CONFLICT (id) DO NOTHING",
			b.ID, b.Name, number(b.All), encode(b.Services), i); err != nil {
			return err
		}
	}
	return nil
}

func readBundle(r scanner) (model.Bundle, error) {
	var b model.Bundle
	var builtin, every int64
	var services string
	if err := r.Scan(&b.ID, &b.Name, &builtin, &every, &services); err != nil {
		return b, err
	}
	b.Builtin, b.All = builtin != 0, every != 0
	return b, json.Unmarshal([]byte(services), &b.Services)
}

// Bundles returns all bundles in their order.
func (s *Store) Bundles(ctx context.Context) ([]model.Bundle, error) {
	return list(ctx, s, readBundle, "SELECT id, name, builtin, every, services FROM bundles ORDER BY position, name")
}

// SaveBundle creates or changes a bundle.
func (s *Store) SaveBundle(ctx context.Context, b model.Bundle) error {
	return s.exec(ctx, `INSERT INTO bundles (id, name, builtin, every, services, position) VALUES (?, ?, ?, ?, ?, 100)
		ON CONFLICT (id) DO UPDATE SET name = excluded.name, every = excluded.every, services = excluded.services`,
		b.ID, b.Name, number(b.Builtin), number(b.All), encode(b.Services))
}

// DeleteBundle removes a bundle that the administrator made.
func (s *Store) DeleteBundle(ctx context.Context, id string) error {
	return s.change(ctx, "DELETE FROM bundles WHERE id = ? AND builtin = 0", id)
}

func encode(v any) string {
	data, err := json.Marshal(v)
	if err != nil || string(data) == "null" {
		return "[]"
	}
	return string(data)
}

func number(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

func stamp(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.Unix()
}

func moment(n int64) time.Time {
	if n == 0 {
		return time.Time{}
	}
	return time.Unix(n, 0).UTC()
}
