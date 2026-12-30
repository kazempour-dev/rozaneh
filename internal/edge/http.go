package edge

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"sync"
	"time"
)

func silent() *log.Logger { return log.New(io.Discard, "", 0) }

func read(w http.ResponseWriter, r *http.Request, into any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(into); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return false
	}
	return true
}

func write(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}

// serveOne answers HTTP requests on one connection that this side has opened.
func serveOne(ctx context.Context, conn net.Conn, handler http.Handler) {
	l := &single{conn: conn, closed: make(chan struct{})}
	server := &http.Server{Handler: handler, ReadHeaderTimeout: requestTime, ErrorLog: silent(), ConnState: func(_ net.Conn, s http.ConnState) {
		if s == http.StateClosed || s == http.StateHijacked {
			l.Close()
		}
	}}
	stop := context.AfterFunc(ctx, func() { server.Close() })
	defer stop()
	_ = server.Serve(l)
	conn.Close()
}

// single is a listener that accepts one connection and then waits for its end.
type single struct {
	conn   net.Conn
	once   sync.Once
	end    sync.Once
	closed chan struct{}
}

func (l *single) Accept() (net.Conn, error) {
	var conn net.Conn
	l.once.Do(func() { conn = l.conn })
	if conn != nil {
		return conn, nil
	}
	<-l.closed
	return nil, net.ErrClosed
}

func (l *single) Close() error {
	l.end.Do(func() { close(l.closed) })
	return nil
}

func (l *single) Addr() net.Addr { return l.conn.LocalAddr() }

// clientOn returns an HTTP client that uses one existing connection.
func clientOn(conn net.Conn) *http.Client {
	var once sync.Once
	return &http.Client{Timeout: requestTime, Transport: &http.Transport{
		MaxConnsPerHost: 1, IdleConnTimeout: 2 * time.Minute,
		DialContext: func(context.Context, string, string) (net.Conn, error) {
			var first net.Conn
			once.Do(func() { first = conn })
			if first == nil {
				return nil, net.ErrClosed
			}
			return first, nil
		},
	}}
}
