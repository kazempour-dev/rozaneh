// Package backup writes and reads encrypted copies of everything that a server
// needs to come back to life somewhere else.
package backup

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"filippo.io/age"

	"github.com/kazempour-dev/rozaneh/internal/secret"
	"github.com/kazempour-dev/rozaneh/internal/store"
)

// Errors that the panel explains in words.
var (
	ErrPassword = errors.New("the password is wrong, or this is not a backup of Rozaneh")
	ErrShort    = errors.New("the password of a backup needs at least 12 characters")
	ErrDamaged  = errors.New("the backup is damaged")
)

const (
	format      = 1
	minPassword = 12
	// workFactor makes guessing slow. A small server needs about a second.
	workFactor = 16
	maxPlain   = 512 << 20
	extension  = ".backup"
)

// Content is what a backup holds.
type Content struct {
	Format  int                    `json:"format"`
	Version string                 `json:"version"`
	At      time.Time              `json:"at"`
	Key     []byte                 `json:"key"`
	Tables  map[string]store.Table `json:"tables"`
}

// Write encrypts a copy of the database and its key with a password.
func Write(ctx context.Context, to io.Writer, s *store.Store, key []byte, version, password string) error {
	if len([]rune(password)) < minPassword {
		return ErrShort
	}
	tables, err := s.Dump(ctx)
	if err != nil {
		return err
	}
	recipient, err := age.NewScryptRecipient(password)
	if err != nil {
		return err
	}
	recipient.SetWorkFactor(workFactor)
	sealed, err := age.Encrypt(to, recipient)
	if err != nil {
		return err
	}
	zipped := gzip.NewWriter(sealed)
	err = json.NewEncoder(zipped).Encode(Content{Format: format, Version: version, At: time.Now().UTC(), Key: key, Tables: tables})
	return errors.Join(err, zipped.Close(), sealed.Close())
}

// Read decrypts a backup and checks that its parts belong together.
func Read(from io.Reader, password string) (Content, error) {
	var c Content
	identity, err := age.NewScryptIdentity(password)
	if err != nil {
		return c, ErrPassword
	}
	identity.SetMaxWorkFactor(workFactor + 2)
	plain, err := age.Decrypt(from, identity)
	if err != nil {
		return c, ErrPassword
	}
	return parse(plain)
}

func parse(plain io.Reader) (Content, error) {
	var c Content
	zipped, err := gzip.NewReader(plain)
	if err != nil {
		return c, ErrDamaged
	}
	decoder := json.NewDecoder(io.LimitReader(zipped, maxPlain))
	decoder.UseNumber()
	if err := decoder.Decode(&c); err != nil {
		return c, ErrDamaged
	}
	if c.Format != format {
		return c, fmt.Errorf("%w: unknown format %d", ErrDamaged, c.Format)
	}
	box, err := secret.NewBox(c.Key)
	if err != nil {
		return c, ErrDamaged
	}
	return c, c.check(box)
}

// check opens the main document with the key of the backup, and turns numbers
// into the integers that the database expects.
func (c Content) check(box *secret.Box) error {
	opened := false
	for _, table := range c.Tables {
		for _, row := range table.Rows {
			for i, value := range row {
				switch v := value.(type) {
				case json.Number:
					n, err := v.Int64()
					if err != nil {
						return ErrDamaged
					}
					row[i] = n
				case string:
				default:
					return ErrDamaged
				}
			}
		}
	}
	for _, row := range c.Tables["kv"].Rows {
		if len(row) == 2 && row[0] == "server" {
			sealed, _ := row[1].(string)
			var state json.RawMessage
			opened = box.Open("kv/server", sealed, &state) == nil
		}
	}
	if !opened {
		return ErrDamaged
	}
	return nil
}

// KeyFile and nextKey hold the master key. During a restore, both exist for a moment.
const (
	KeyFile = "master.key"
	nextKey = "master.key.next"
)

// Restore replaces the database. The program has to start again afterwards,
// because the master key is another one.
func Restore(ctx context.Context, s *store.Store, dir string, c Content) error {
	if err := os.WriteFile(filepath.Join(dir, nextKey), c.Key, 0o600); err != nil {
		return err
	}
	if err := s.Load(ctx, c.Tables); err != nil {
		return errors.Join(err, os.Remove(filepath.Join(dir, nextKey)))
	}
	return os.Rename(filepath.Join(dir, nextKey), filepath.Join(dir, KeyFile))
}

// OpenStore opens the database with the key that fits. After a crash in the
// middle of a restore, that can be the next key.
func OpenStore(ctx context.Context, dir, address string) (*store.Store, []byte, error) {
	if address == "" {
		address = filepath.Join(dir, "rozaneh.db")
	}
	next := filepath.Join(dir, nextKey)
	if key, err := os.ReadFile(next); err == nil {
		if s, err := open(ctx, address, key); err == nil {
			var state json.RawMessage
			if s.Get(ctx, "server", &state) == nil {
				return s, key, os.Rename(next, filepath.Join(dir, KeyFile))
			}
			s.Close()
		}
		if err := os.Remove(next); err != nil {
			return nil, nil, err
		}
	}
	key, err := secret.OpenKeyFile(filepath.Join(dir, KeyFile))
	if err != nil {
		return nil, nil, err
	}
	s, err := open(ctx, address, key)
	return s, key, err
}

func open(ctx context.Context, address string, key []byte) (*store.Store, error) {
	box, err := secret.NewBox(key)
	if err != nil {
		return nil, err
	}
	return store.Open(ctx, address, box)
}

// File is a backup that lies on the server.
type File struct {
	Name string    `json:"name"`
	Size int64     `json:"size"`
	At   time.Time `json:"at"`
}

// Files lists the backups in a folder, newest first.
func Files(dir string) ([]File, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return []File{}, nil
	}
	if err != nil {
		return nil, err
	}
	files := []File{}
	for _, e := range entries {
		if info, err := e.Info(); err == nil && strings.HasSuffix(e.Name(), extension) {
			files = append(files, File{e.Name(), info.Size(), info.ModTime().UTC()})
		}
	}
	slices.SortFunc(files, func(a, b File) int { return strings.Compare(b.Name, a.Name) })
	return files, nil
}

// Save writes a backup into the folder and keeps only the newest ones.
func Save(ctx context.Context, dir string, keep int, s *store.Store, key []byte, version, password string) (File, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return File{}, err
	}
	var b bytes.Buffer
	if err := Write(ctx, &b, s, key, version, password); err != nil {
		return File{}, err
	}
	name := time.Now().UTC().Format("2006-01-02-150405") + extension
	if err := writeWhole(filepath.Join(dir, name), b.Bytes()); err != nil {
		return File{}, err
	}
	files, err := Files(dir)
	if err != nil {
		return File{}, err
	}
	for _, old := range files[min(len(files), max(keep, 1)):] {
		if err := os.Remove(filepath.Join(dir, old.Name)); err != nil {
			return File{}, err
		}
	}
	return files[0], nil
}

// writeWhole gives a file its name only when it is complete on the disk, so that
// half a backup never looks like a good one.
func writeWhole(path string, data []byte) error {
	temp, err := os.CreateTemp(filepath.Dir(path), ".new-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return err
	}
	if err := errors.Join(temp.Sync(), temp.Close()); err != nil {
		return err
	}
	return os.Rename(temp.Name(), path)
}

// Path returns the path of a listed backup. Other names are refused.
func Path(dir, name string) (string, error) {
	files, err := Files(dir)
	if err != nil {
		return "", err
	}
	if !slices.ContainsFunc(files, func(f File) bool { return f.Name == name }) {
		return "", os.ErrNotExist
	}
	return filepath.Join(dir, name), nil
}
