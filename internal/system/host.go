package system

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/agent"
	"github.com/kazempour-dev/rozaneh/internal/core"
)

// ReadConfig reads the file that the installer has written.
func ReadConfig() (core.Config, error) {
	var c core.Config
	data, err := os.ReadFile(ConfigFile)
	if err != nil {
		return c, err
	}
	return c, json.Unmarshal(data, &c)
}

// Host implements release.Host for this server.
type Host struct{ Role Role }

// Restart starts the own services with the current version.
func (h Host) Restart(ctx context.Context) error { return Start(ctx, h.Role) }

const (
	healthyTime = 90 * time.Second
	// steady is how long everything must stay up to count as healthy.
	steady = 5 * time.Second
)

// Healthy waits until the agent answers, the panel accepts connections and every service runs.
func (h Host) Healthy(ctx context.Context) error {
	deadline := time.Now().Add(healthyTime)
	good := time.Time{}
	var last error
	for time.Now().Before(deadline) && ctx.Err() == nil {
		last = h.check(ctx)
		switch {
		case last != nil:
			good = time.Time{}
		case good.IsZero():
			good = time.Now()
		case time.Since(good) >= steady:
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	if last == nil {
		last = ctx.Err()
	}
	return fmt.Errorf("not healthy: %w", last)
}

func (h Host) check(ctx context.Context) error {
	for _, name := range h.Role.Units() {
		if !Running(ctx, name) {
			return fmt.Errorf("%s does not run", name)
		}
	}
	services, err := agent.NewClient().Services(ctx)
	if err != nil {
		return err
	}
	for name, running := range services {
		if !running {
			return fmt.Errorf("%s does not run", name)
		}
	}
	if h.Role != Server {
		return nil
	}
	config, err := ReadConfig()
	if err != nil {
		return err
	}
	conn, err := (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(int(config.Listen))))
	if err != nil {
		return err
	}
	return conn.Close()
}

const snapshotDir = agent.StateDir + "before-update"

// Snapshot copies the SQLite database. PostgreSQL has its own copies, and new
// versions only ever add to the schema.
func (h Host) Snapshot(ctx context.Context) error {
	if err := errors.Join(os.RemoveAll(snapshotDir), os.MkdirAll(snapshotDir, 0o700)); err != nil {
		return err
	}
	// Without the panel, the files on the disk are complete.
	if err := Stop(ctx, h.Role); err != nil {
		return err
	}
	return copyDatabase(DataDir, snapshotDir)
}

// Recover puts the copy back.
func (h Host) Recover(ctx context.Context) error {
	if err := Stop(ctx, h.Role); err != nil {
		return err
	}
	return errors.Join(copyDatabase(snapshotDir, DataDir), Own(DataDir))
}

func copyDatabase(from, to string) error {
	old, err := filepath.Glob(to + "/rozaneh.db*")
	if err != nil {
		return err
	}
	for _, path := range old {
		if err := os.Remove(path); err != nil {
			return err
		}
	}
	files, err := filepath.Glob(from + "/rozaneh.db*")
	if err != nil {
		return err
	}
	for _, path := range files {
		if err := copyFile(path, filepath.Join(to, filepath.Base(path))); err != nil {
			return err
		}
	}
	return nil
}

func copyFile(from, to string) error {
	source, err := os.Open(from)
	if err != nil {
		return err
	}
	defer source.Close()
	target, err := os.OpenFile(to, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(target, source)
	return errors.Join(err, target.Close())
}

// FreePort picks a random high port that nothing uses.
func FreePort(random func(int) int) uint16 {
	for {
		port := 20000 + random(40000)
		if listener, err := net.Listen("tcp", ":"+strconv.Itoa(port)); err == nil {
			listener.Close()
			return uint16(port)
		}
	}
}

// CleanPath brings a wished path of the panel into its form.
func CleanPath(path string) (string, error) {
	path = "/" + strings.Trim(path, "/") + "/"
	if len(path) < 6 || strings.ContainsAny(path, " \"'<>?#%\\") {
		return "", errors.New("the path needs at least 4 plain characters")
	}
	return path, nil
}
