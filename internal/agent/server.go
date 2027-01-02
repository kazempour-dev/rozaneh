package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/user"
	"strconv"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/release"
)

// Socket is where the agent listens. Only root and the panel's user can open it.
const (
	Socket     = "/run/rozaneh-agent.sock"
	PanelGroup = "rozaneh"
)

const (
	maxRequest  = 32 << 20
	requestTime = 10 * time.Minute
	keepEvery   = 20 * time.Second
)

// Operations beyond services, which the installer package provides.
type Operations interface {
	Update(ctx context.Context, version string) error
	// Receive updates to a version whose files the server abroad has sent.
	Receive(ctx context.Context, version string) error
	Rollback(ctx context.Context) error
}

type versionRequest struct {
	Version string `json:"version"`
}

// Serve answers typed requests until the context ends.
func (a *Agent) Serve(ctx context.Context, operations Operations) error {
	_ = os.Remove(Socket)
	listener, err := net.Listen("unix", Socket)
	if err != nil {
		return err
	}
	group, err := user.LookupGroup(PanelGroup)
	if err != nil {
		return err
	}
	gid, err := strconv.Atoi(group.Gid)
	if err != nil {
		return err
	}
	if err := errors.Join(os.Chown(Socket, 0, gid), os.Chmod(Socket, 0o660)); err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("PUT /desired", func(w http.ResponseWriter, r *http.Request) {
		var d Desired
		if !read(w, r, &d) {
			return
		}
		answer(w, a.Apply(context.WithoutCancel(r.Context()), d))
	})
	mux.HandleFunc("GET /usage", func(w http.ResponseWriter, r *http.Request) {
		// Counters were reset by reading them, so partial results are sent together with the error.
		usage, _ := a.Usage(r.Context())
		answer(w, usage)
	})
	mux.HandleFunc("POST /meetings", func(w http.ResponseWriter, r *http.Request) {
		var m Meeting
		if read(w, r, &m) {
			a.Meet(m)
			finish(w, nil)
		}
	})
	mux.HandleFunc("GET /services", func(w http.ResponseWriter, r *http.Request) { answer(w, a.Services(r.Context())) })
	mux.HandleFunc("POST /update", func(w http.ResponseWriter, r *http.Request) {
		var v versionRequest
		if read(w, r, &v) {
			finish(w, operations.Update(context.WithoutCancel(r.Context()), v.Version))
		}
	})
	mux.HandleFunc("POST /receive", func(w http.ResponseWriter, r *http.Request) {
		var v versionRequest
		if read(w, r, &v) {
			finish(w, operations.Receive(context.WithoutCancel(r.Context()), v.Version))
		}
	})
	mux.HandleFunc("POST /rollback", func(w http.ResponseWriter, r *http.Request) {
		finish(w, operations.Rollback(context.WithoutCancel(r.Context())))
	})
	mux.HandleFunc("GET /update", func(w http.ResponseWriter, _ *http.Request) { answer(w, release.ReadStatus()) })
	server := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go a.keep(ctx)
	go func() {
		<-ctx.Done()
		server.Close()
	}()
	if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func (a *Agent) keep(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(keepEvery):
			_ = a.KeepInterfaces(ctx)
		}
	}
}

func read(w http.ResponseWriter, r *http.Request, into any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequest))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(into); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return false
	}
	return true
}

func answer(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}

func finish(w http.ResponseWriter, err error) {
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Client talks to the agent of this server.
type Client struct{ http http.Client }

// NewClient returns a client for the local agent.
func NewClient() *Client {
	return &Client{http.Client{Timeout: requestTime, Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", Socket)
		},
	}}}
}

func (c *Client) do(ctx context.Context, method, path string, in, out any) error {
	var body bytes.Buffer
	if in != nil {
		if err := json.NewEncoder(&body).Encode(in); err != nil {
			return err
		}
	}
	request, err := http.NewRequestWithContext(ctx, method, "http://agent"+path, &body)
	if err != nil {
		return err
	}
	response, err := c.http.Do(request)
	if err != nil {
		return fmt.Errorf("the agent does not answer: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode >= 300 {
		var text [600]byte
		n, _ := response.Body.Read(text[:])
		return fmt.Errorf("agent: %s", bytes.TrimSpace(text[:n]))
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(response.Body).Decode(out)
}

// Apply asks the agent to make the wanted state true.
func (c *Client) Apply(ctx context.Context, d Desired) (Report, error) {
	var r Report
	err := c.do(ctx, http.MethodPut, "/desired", d, &r)
	return r, err
}

// Usage returns the traffic since the last question.
func (c *Client) Usage(ctx context.Context) (Traffic, error) {
	var u Traffic
	err := c.do(ctx, http.MethodGet, "/usage", nil, &u)
	return u, err
}

// Meet tells from where an app has opened the personal link of a user.
func (c *Client) Meet(ctx context.Context, m Meeting) error {
	return c.do(ctx, http.MethodPost, "/meetings", m, nil)
}

// Services tells which units run.
func (c *Client) Services(ctx context.Context) (map[string]bool, error) {
	var s map[string]bool
	err := c.do(ctx, http.MethodGet, "/services", nil, &s)
	return s, err
}

// Update installs another version. The panel restarts while this runs.
func (c *Client) Update(ctx context.Context, version string) error {
	return c.do(ctx, http.MethodPost, "/update", versionRequest{version}, nil)
}

// Receive installs a version that lies in the inbox of this server.
func (c *Client) Receive(ctx context.Context, version string) error {
	return c.do(ctx, http.MethodPost, "/receive", versionRequest{version}, nil)
}

// UpdateStatus tells how the last update went.
func (c *Client) UpdateStatus(ctx context.Context) (release.Status, error) {
	var s release.Status
	err := c.do(ctx, http.MethodGet, "/update", nil, &s)
	return s, err
}

// Rollback returns to the version before the last update.
func (c *Client) Rollback(ctx context.Context) error {
	return c.do(ctx, http.MethodPost, "/rollback", nil, nil)
}
