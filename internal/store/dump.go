package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// Table is the content of one table in a backup.
type Table struct {
	Columns []string `json:"columns"`
	Rows    [][]any  `json:"rows"`
}

// lasting lists what a backup holds, with its columns. Sessions, open
// invitations and measurements do not survive a move.
var lasting = []struct{ name, columns string }{
	{"kv", "name, value"},
	{"bundles", "id, name, builtin, every, services, position"},
	{"users", userColumns + ", link_hash"},
	{"edges", "id, name, alias, created_at, last_seen, report, secrets"},
	{"passkeys", "id, name, created_at, secrets"},
	{"tokens", "id, name, hash, scope, created_at"},
	{"audit", "at, actor, action, subject"},
}

func columnsOf(list string) []string {
	columns := strings.Split(list, ",")
	for i, c := range columns {
		columns[i] = strings.TrimSpace(c)
	}
	return columns
}

// Dump reads all lasting tables in one moment. Secrets stay sealed.
func (s *Store) Dump(ctx context.Context) (map[string]Table, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	tables := map[string]Table{}
	for _, t := range lasting {
		table := Table{Columns: columnsOf(t.columns), Rows: [][]any{}}
		rows, err := tx.QueryContext(ctx, "SELECT "+t.columns+" FROM "+t.name)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			row := make([]any, len(table.Columns))
			targets := make([]any, len(row))
			for i := range row {
				targets[i] = &row[i]
			}
			if err := rows.Scan(targets...); err != nil {
				rows.Close()
				return nil, err
			}
			table.Rows = append(table.Rows, row)
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return nil, err
		}
		tables[t.name] = table
	}
	return tables, nil
}

// Load replaces everything in the database with the content of a backup, in
// one step. Unknown tables and columns are refused.
func (s *Store) Load(ctx context.Context, tables map[string]Table) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, name := range []string{"sessions", "pairings", "samples"} {
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+name); err != nil {
			return err
		}
	}
	for _, t := range lasting {
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+t.name); err != nil {
			return err
		}
		columns := columnsOf(t.columns)
		table, ok := tables[t.name]
		if !ok || strings.Join(table.Columns, ",") != strings.Join(columns, ",") {
			return fmt.Errorf("the backup has another form of the table %s", t.name)
		}
		insert := s.q("INSERT INTO " + t.name + " (" + t.columns + ") VALUES (?" + strings.Repeat(", ?", len(columns)-1) + ")")
		for _, row := range table.Rows {
			if len(row) != len(columns) {
				return fmt.Errorf("a row of %s is incomplete", t.name)
			}
			if _, err := tx.ExecContext(ctx, insert, row...); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}
