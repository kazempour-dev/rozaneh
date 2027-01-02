package edge

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/core"
	"github.com/kazempour-dev/rozaneh/internal/relay"
	"github.com/kazempour-dev/rozaneh/internal/release"
)

const (
	// receiveTime is for a whole version over a slow tunnel.
	receiveTime = 12 * time.Hour
	// patience ends a download that gets no further.
	patience   = 15 * time.Minute
	silence    = time.Minute
	retryAfter = 5 * time.Second
	// inboxSpace is for the archive. The agent looks for the rest.
	inboxSpace = 250 << 20
	partSuffix = ".part"
	// switchTime is more than the agent ever needs. An older step was cut off, for example by a power failure.
	switchTime = 30 * time.Minute
)

// obey takes an order and returns at once.
func (r *Runner) obey(ctx context.Context, x *Membership, path *relay.Relay, order Order) {
	r.mu.Lock()
	defer r.mu.Unlock()
	switch order.Kind {
	case OrderUpdate:
		if r.receiving {
			return
		}
		r.receiving = true
		go func() {
			err := r.receive(ctx, x, path, order.Version)
			r.mu.Lock()
			r.receiving = false
			r.mu.Unlock()
			if err != nil {
				r.tell(release.Status{State: release.Failed, Version: order.Version, Error: err.Error()}, 0)
			}
		}()
	case OrderTest:
		if x.test != nil && x.test.Running {
			return
		}
		x.test = &core.TestReport{At: time.Now().UTC(), Running: true}
		go func() {
			path.Test(ctx, func(result relay.Result) {
				r.changeTest(x, func(test *core.TestReport) {
					test.Results = append(test.Results[:len(test.Results):len(test.Results)], result)
				})
			})
			r.changeTest(x, func(test *core.TestReport) { test.Running = false })
		}()
	}
}

// changeTest puts a new report in place, because the old one may be on its way to the exit.
func (r *Runner) changeTest(x *Membership, change func(*core.TestReport)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	next := *x.test
	change(&next)
	x.test = &next
}

func (r *Runner) tell(s release.Status, percent int) {
	s.At = time.Now().UTC()
	r.mu.Lock()
	r.update = &core.UpdateReport{Status: s, Percent: percent}
	r.mu.Unlock()
}

// updating is what this process or the agent, whoever spoke last, says about the update.
func (r *Runner) updating(ctx context.Context) *core.UpdateReport {
	r.mu.Lock()
	own := r.update
	r.mu.Unlock()
	status, err := r.Agent.UpdateStatus(ctx)
	if err != nil || status.State == release.Idle || (own != nil && own.At.After(status.At)) {
		return own
	}
	if (status.State == release.Downloading || status.State == release.Switching) && time.Since(status.At) > switchTime {
		status.State, status.Error = release.Failed, "the update was interrupted"
	}
	return &core.UpdateReport{Status: status}
}

// receive brings a version through the tunnel and hands it to the agent, which
// trusts neither this process nor the exit, only the signature.
func (r *Runner) receive(ctx context.Context, x *Membership, path *relay.Relay, version string) error {
	ctx, cancel := context.WithTimeout(ctx, receiveTime)
	defer cancel()
	if err := release.CheckVersion(version); err != nil {
		return err
	}
	if !release.Newer(version, r.Version) {
		return release.ErrOlder
	}
	archive := release.ArchiveName(version, runtime.GOARCH)
	if err := clearInbox(r.Inbox, archive+partSuffix); err != nil {
		return err
	}
	if err := release.CheckSpace(r.Inbox, inboxSpace); err != nil {
		return err
	}
	status := release.Status{State: release.Downloading, Version: version}
	r.tell(status, 0)
	for _, name := range r.Source.Parts(version, runtime.GOARCH) {
		progress := func(int) {}
		if name == archive {
			progress = func(percent int) { r.tell(status, percent) }
		}
		if err := x.fetch(ctx, path, name, filepath.Join(r.Inbox, name), progress); err != nil {
			return err
		}
	}
	status.State = release.Switching
	r.tell(status, 100)
	return r.Agent.Receive(ctx, version)
}

// clearInbox removes everything but the beginning of the wanted archive.
func clearInbox(folder, keep string) error {
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return err
	}
	entries, err := os.ReadDir(folder)
	for _, entry := range entries {
		if entry.Name() != keep {
			err = errors.Join(err, os.RemoveAll(filepath.Join(folder, entry.Name())))
		}
	}
	return err
}

// fetch brings one file from the exit. When the way breaks, it goes on where it was.
func (x *Membership) fetch(ctx context.Context, path *relay.Relay, name, to string, progress func(percent int)) error {
	file, err := os.OpenFile(to+partSuffix, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer file.Close()
	moved := time.Now()
	for {
		before, err := file.Seek(0, io.SeekEnd)
		if err != nil {
			return err
		}
		err = x.fetchRest(ctx, path, name, file, before, progress)
		if err == nil {
			return errors.Join(file.Close(), os.Rename(to+partSuffix, to))
		}
		if info, missing := file.Stat(); missing == nil && info.Size() > before {
			moved = time.Now()
		}
		if errors.Is(err, errRefused) || time.Since(moved) > patience {
			return err
		}
		select {
		case <-ctx.Done():
			return errors.Join(ctx.Err(), err)
		case <-time.After(retryAfter):
		}
	}
}

// errRefused is an answer that will not change.
var errRefused = errors.New("the server abroad does not send the new version")

func (x *Membership) fetchRest(ctx context.Context, path *relay.Relay, name string, file *os.File, from int64, progress func(percent int)) error {
	conn, err := x.reach(ctx, path)
	if err != nil {
		return err
	}
	defer conn.Close()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://exit"+pathRelease+name, nil)
	if err != nil {
		return err
	}
	if from > 0 {
		request.Header.Set("Range", "bytes="+strconv.FormatInt(from, 10)+"-")
	}
	client := clientOn(conn)
	client.Timeout = 0
	// The exit may still have to get the files itself.
	_ = conn.SetReadDeadline(time.Now().Add(patience))
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusPartialContent:
	case http.StatusOK, http.StatusRequestedRangeNotSatisfiable:
		// The file starts again from its beginning.
		from = 0
		if err := file.Truncate(0); err != nil {
			return err
		}
		if _, err := file.Seek(0, io.SeekStart); err != nil {
			return err
		}
		if response.StatusCode != http.StatusOK {
			return errors.New("the exit has another file now")
		}
	case http.StatusForbidden, http.StatusNotFound:
		return fmt.Errorf("%w: %s", errRefused, strings.ToLower(response.Status))
	default:
		return fmt.Errorf("the exit answered %s", response.Status)
	}
	total := from + response.ContentLength
	buffer := make([]byte, 128<<10)
	for done := from; done < total; {
		_ = conn.SetReadDeadline(time.Now().Add(silence))
		n, err := response.Body.Read(buffer)
		if _, full := file.Write(buffer[:n]); full != nil {
			return full
		}
		done += int64(n)
		progress(int(100 * done / total))
		if err != nil && done < total {
			return err
		}
	}
	return nil
}

// reach opens a connection to the exit besides the one that waits for news. The tunnels come first, because big
// transfers over the bare way would stand out.
func (x *Membership) reach(ctx context.Context, path *relay.Relay) (net.Conn, error) {
	conn, err := path.Open(ctx, relay.ServiceControl)
	if err == nil {
		return dialTLS(ctx, conn, x.Identity, x.Invitation.Certificate, x.Invitation.Name)
	}
	if x.Waits {
		return nil, err
	}
	return x.dialExit(ctx, nil)
}
