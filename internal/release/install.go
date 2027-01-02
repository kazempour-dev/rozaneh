package release

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"golang.org/x/mod/semver"
	"golang.org/x/sys/unix"
)

// Folders of an installation.
const (
	Root       = "/opt/rozaneh/"
	versions   = Root + "versions/"
	current    = Root + "current"
	previous   = Root + "previous"
	Command    = "/usr/local/bin/rozaneh"
	cacheDir   = "/var/cache/rozaneh/"
	statusFile = "/var/lib/rozaneh-agent/update.json"
)

// ErrNoPrevious is returned when there is no version to go back to.
var ErrNoPrevious = errors.New("there is no earlier version to return to")

// ErrOlder is returned for an update that would go back.
var ErrOlder = errors.New("this version is not newer than the installed one")

// ErrSpace is returned before anything changes when the disk is too full.
var ErrSpace = errors.New("the disk has not enough free space")

// updateSpace holds the archive and two unpacked copies, with some room to spare.
const updateSpace = 600 << 20

// CheckSpace makes sure that a folder has room for this many bytes.
func CheckSpace(folder string, bytes int64) error {
	var disk unix.Statfs_t
	if err := unix.Statfs(folder, &disk); err != nil {
		return err
	}
	if free := int64(disk.Bavail) * disk.Bsize; free < bytes {
		return fmt.Errorf("%w: %d MB are free, %d MB are needed", ErrSpace, free>>20, bytes>>20)
	}
	return nil
}

// Newer reports whether version a comes after b.
func Newer(a, b string) bool { return semver.Compare("v"+a, "v"+b) > 0 }

// Place copies an unpacked version to its folder after checking it. Placing a
// version twice changes nothing.
func Place(from string) (Manifest, error) {
	m, err := Check(from)
	if err != nil {
		return m, err
	}
	if m.Arch != runtime.GOARCH {
		return m, fmt.Errorf("this release is for %s, but this server is %s", m.Arch, runtime.GOARCH)
	}
	to := versions + m.Version
	if from == to {
		return m, nil
	}
	if _, err := Check(to); err == nil {
		return m, nil
	}
	// A copy that did not finish must not keep a full disk full.
	defer os.RemoveAll(to + ".new")
	if err := errors.Join(os.RemoveAll(to+".new"), os.MkdirAll(versions, 0o755), os.CopyFS(to+".new", os.DirFS(from))); err != nil {
		return m, err
	}
	if err := errors.Join(os.Chmod(Root, 0o755), os.Chmod(versions, 0o755), openToAll(to+".new")); err != nil {
		return m, err
	}
	return m, errors.Join(os.RemoveAll(to), os.Rename(to+".new", to))
}

// openToAll lets the users of the services read and run the files, whatever
// umask was in force when they were unpacked.
func openToAll(folder string) error {
	return filepath.WalkDir(folder, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		mode := fs.FileMode(0o644)
		if info.Mode()&0o100 != 0 {
			mode = 0o755
		}
		return os.Chmod(path, mode)
	})
}

// Current returns the installed version, or "" before the first installation.
func Current() string { return target(current) }

// Previous returns the version before the last update, or "".
func Previous() string { return target(previous) }

func target(link string) string {
	path, err := os.Readlink(link)
	if err != nil {
		return ""
	}
	return filepath.Base(path)
}

// Activate makes a placed version the running one and remembers the old one.
func Activate(version string) error {
	old := Current()
	if old == version {
		return point(Command, current+"/rozaneh")
	}
	if old != "" {
		if err := point(previous, versions+old); err != nil {
			return err
		}
	}
	return errors.Join(point(current, versions+version), point(Command, current+"/rozaneh"))
}

// point replaces a link in one step.
func point(link, to string) error {
	_ = os.Remove(link + ".new")
	if err := os.Symlink(to, link+".new"); err != nil {
		return err
	}
	return os.Rename(link+".new", link)
}

// clean removes the versions that neither run nor wait for a rollback.
func clean() error {
	keep := []string{Current(), Previous()}
	entries, err := os.ReadDir(versions)
	if err != nil {
		return err
	}
	var errs []error
	for _, e := range entries {
		if !slices.Contains(keep, e.Name()) {
			errs = append(errs, os.RemoveAll(versions+e.Name()))
		}
	}
	return errors.Join(errs...)
}

// Status tells how the last update went.
type Status struct {
	State   State     `json:"state"`
	Version string    `json:"version"`
	Error   string    `json:"error,omitempty"`
	At      time.Time `json:"at"`
}

// State is a step of an update.
type State string

// The steps of an update.
const (
	Idle        State = "idle"
	Downloading State = "downloading"
	Switching   State = "switching"
	Done        State = "done"
	// Returned means that the new version did not become healthy and the old one runs again.
	Returned State = "returned"
	Failed   State = "failed"
	// Waiting means that another server has not taken the order yet.
	Waiting State = "waiting"
)

// States lists all steps.
var States = []State{Idle, Waiting, Downloading, Switching, Done, Returned, Failed}

// ReadStatus returns the state of the last update.
func ReadStatus() Status {
	s := Status{State: Idle}
	if data, err := os.ReadFile(statusFile); err == nil {
		_ = json.Unmarshal(data, &s)
	}
	return s
}

func note(state State, version string, err error) {
	s := Status{State: state, Version: version, At: time.Now().UTC()}
	if err != nil {
		s.Error = err.Error()
	}
	if data, err := json.Marshal(s); err == nil {
		_ = os.WriteFile(statusFile, data, 0o600)
	}
}

// Host restarts and checks the services of Rozaneh itself.
type Host interface {
	Restart(ctx context.Context) error
	Healthy(ctx context.Context) error
	// Snapshot copies the database before a new version touches it.
	Snapshot(ctx context.Context) error
	// Recover puts that copy back, when the new version did not become healthy.
	Recover(ctx context.Context) error
}

// Update fetches a version, switches to it and returns to the old one if it
// does not become healthy.
func Update(ctx context.Context, s Source, version string, host Host) error {
	if err := CheckVersion(version); err != nil {
		return err
	}
	if !Newer(version, Current()) {
		return ErrOlder
	}
	return updateWith(ctx, version, host, func() (string, error) { return s.Fetch(ctx, version, runtime.GOARCH, cacheDir) })
}

// UpdateReceived does the same with files that the server abroad has sent to
// this one. They need the same signature as a download.
func UpdateReceived(ctx context.Context, s Source, version, from string, host Host) error {
	if err := CheckVersion(version); err != nil {
		return err
	}
	if !Newer(version, Current()) {
		return ErrOlder
	}
	return updateWith(ctx, version, host, func() (string, error) { return s.Accept(version, runtime.GOARCH, from, cacheDir) })
}

func updateWith(ctx context.Context, version string, host Host, fetch func() (string, error)) error {
	note(Downloading, version, nil)
	if err := fetchAndPlace(version, fetch); err != nil {
		note(Failed, version, err)
		return err
	}
	return switchTo(ctx, version, host)
}

// UpdateFrom switches to the version in an archive that the owner has brought and checked.
func UpdateFrom(ctx context.Context, archive string, host Host) (string, error) {
	folder := cacheDir + "unpacked"
	if err := errors.Join(os.RemoveAll(cacheDir), os.MkdirAll(cacheDir, 0o700)); err != nil {
		return "", err
	}
	defer os.RemoveAll(cacheDir)
	if err := roomForUpdate(); err != nil {
		return "", err
	}
	if err := Unpack(archive, folder); err != nil {
		return "", err
	}
	m, err := ReadManifest(folder)
	if err != nil {
		return "", err
	}
	if !Newer(m.Version, Current()) {
		return m.Version, ErrOlder
	}
	if _, err := Place(folder); err != nil {
		return m.Version, err
	}
	return m.Version, switchTo(ctx, m.Version, host)
}

func roomForUpdate() error {
	return errors.Join(CheckSpace(cacheDir, updateSpace), CheckSpace(versions, updateSpace))
}

// UpdatePlaced switches to a version that already lies in its folder. The
// installer uses it, so that the new version and not the old one does the work.
func UpdatePlaced(ctx context.Context, version string, host Host) error {
	if !Newer(version, Current()) {
		return ErrOlder
	}
	return switchTo(ctx, version, host)
}

func fetchAndPlace(version string, fetch func() (string, error)) error {
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		return err
	}
	defer os.RemoveAll(cacheDir)
	if err := roomForUpdate(); err != nil {
		return err
	}
	archive, err := fetch()
	if err != nil {
		return err
	}
	folder := cacheDir + "unpacked"
	if err := Unpack(archive, folder); err != nil {
		return err
	}
	m, err := Place(folder)
	if err == nil && m.Version != version {
		err = ErrChecksum
	}
	return err
}

func switchTo(ctx context.Context, version string, host Host) error {
	old, earlier := Current(), Previous()
	note(Switching, version, nil)
	if err := host.Snapshot(ctx); err != nil {
		// Half a copy must never replace the database, which nothing has touched yet.
		err = errors.Join(err, host.Restart(ctx), clean())
		note(Failed, version, err)
		return err
	}
	err := Activate(version)
	if err == nil {
		err = errors.Join(host.Restart(ctx), host.Healthy(ctx))
	}
	if err == nil {
		note(Done, version, nil)
		return clean()
	}
	if back := errors.Join(giveBack(old, earlier), host.Recover(ctx), host.Restart(ctx)); back != nil {
		note(Failed, version, errors.Join(err, back))
		return errors.Join(err, back)
	}
	note(Returned, version, err)
	return fmt.Errorf("version %s did not become healthy, so %s runs again: %w", version, old, err)
}

// giveBack restores both links after a failed switch, so that a rollback still
// leads to the version that worked before.
func giveBack(old, earlier string) error {
	err := Activate(old)
	if earlier == "" {
		return errors.Join(err, os.Remove(previous), clean())
	}
	return errors.Join(err, point(previous, versions+earlier), clean())
}

// Rollback returns to the version before the last update.
func Rollback(ctx context.Context, host Host) error {
	version := Previous()
	if version == "" || version == Current() {
		return ErrNoPrevious
	}
	return switchTo(ctx, version, host)
}

// Detach runs a command of Rozaneh outside of the calling service, because the
// service itself restarts during an update.
func Detach(ctx context.Context, args ...string) error {
	command := append([]string{"--unit=rozaneh-update", "--collect", "--quiet", Command}, args...)
	out, err := exec.CommandContext(ctx, "systemd-run", command...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("start the update: %s", strings.TrimSpace(string(out)))
	}
	return nil
}
