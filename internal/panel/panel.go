// Package panel is the web side of a server: the panel itself, the personal
// pages, the files for edges, and the ordinary website that strangers see.
package panel

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/api"
	"github.com/kazempour-dev/rozaneh/internal/auth"
	"github.com/kazempour-dev/rozaneh/internal/backup"
	"github.com/kazempour-dev/rozaneh/internal/bot"
	"github.com/kazempour-dev/rozaneh/internal/certs"
	"github.com/kazempour-dev/rozaneh/internal/connect"
	"github.com/kazempour-dev/rozaneh/internal/core"
	"github.com/kazempour-dev/rozaneh/internal/edge"
	"github.com/kazempour-dev/rozaneh/internal/handout"
	"github.com/kazempour-dev/rozaneh/internal/release"
	"github.com/kazempour-dev/rozaneh/internal/site"
)

// Server answers everything that reaches the panel's ports.
type Server struct {
	core  *core.Core
	auth  *auth.Service
	exit  *edge.Exit
	maker *handout.Maker
	pages *connect.Handler
	site  http.Handler
	admin http.Handler
	api   *api.API
	bot   *bot.Bot
	key   []byte

	mu    sync.Mutex
	cache map[string]*tls.Certificate
}

// Run serves until the context ends. The helper does what needs root.
func Run(ctx context.Context, dir string, config core.Config, helper core.Agent) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	database, key, err := backup.OpenStore(ctx, dir, config.Database)
	if err != nil {
		return err
	}
	defer database.Close()
	c, err := core.New(ctx, database, config, helper)
	if err != nil {
		return err
	}
	if err := c.EnsurePanelPair(ctx); err != nil {
		return err
	}
	source, err := release.LoadSource()
	if err != nil {
		return err
	}
	s := &Server{
		core: c, auth: auth.New(database), exit: edge.NewExit(c), key: key, cache: map[string]*tls.Certificate{},
		maker: &handout.Maker{Source: source, Cache: filepath.Join(dir, "cache")},
		pages: connect.New(c), site: site.Handler(c.SiteSeed(), time.Now().Year()),
	}
	s.exit.Source, s.exit.Releases = source, s.maker
	s.bot = bot.New(c, dir, func() string { return s.api.Latest() })
	s.api = &api.API{Bot: s.bot, Core: c, Auth: s.auth, Exit: s.exit, Source: source, Maker: s.maker, Dir: dir, Key: key, Restart: stop}
	if s.admin, err = s.adminHandler(); err != nil {
		return err
	}
	var wait sync.WaitGroup
	for _, job := range []func(context.Context){c.Run, c.Maintain, s.backUp, s.lookForUpdates, s.followDomain, s.servePages, s.bot.Run} {
		wait.Go(func() { job(ctx) })
	}
	failed := make(chan error, 3)
	go func() { failed <- s.serveMain(ctx) }()
	go func() { failed <- s.serveFallback(ctx) }()
	go func() { failed <- s.exit.Run(ctx) }()
	select {
	case <-ctx.Done():
	case err = <-failed:
		stop()
	}
	wait.Wait()
	return err
}

// quiet drops the messages of the HTTP server, because they name client addresses.
var quiet = log.New(io.Discard, "", 0)

func newServer(h http.Handler, certificate func(name string) (certs.Pair, error), s *Server) *http.Server {
	server := &http.Server{
		Handler: h, ErrorLog: quiet, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 32 << 10,
	}
	if certificate != nil {
		server.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12, GetCertificate: func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
			pair, err := certificate(hello.ServerName)
			if err != nil {
				return nil, err
			}
			return s.load(pair)
		}}
	}
	return server
}

// load parses a certificate once.
func (s *Server) load(pair certs.Pair) (*tls.Certificate, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c := s.cache[pair.Chain]; c != nil {
		return c, nil
	}
	c, err := pair.TLS()
	if err != nil {
		return nil, err
	}
	if len(s.cache) > 4 {
		clear(s.cache)
	}
	s.cache[pair.Chain] = &c
	return &c, nil
}

func serve(ctx context.Context, server *http.Server, address string) error {
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	stop := context.AfterFunc(ctx, func() { server.Close() })
	defer stop()
	if server.TLSConfig != nil {
		err = server.ServeTLS(listener, "", "")
	} else {
		err = server.Serve(listener)
	}
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func (s *Server) serveMain(ctx context.Context) error {
	pair := func(string) (certs.Pair, error) { return s.core.State().PanelPair, nil }
	return serve(ctx, newServer(http.HandlerFunc(s.main), pair, s), net.JoinHostPort(s.core.Config.Bind, strconv.Itoa(int(s.core.Config.Listen))))
}

// serveFallback shows the ordinary website to people whom Xray does not know.
func (s *Server) serveFallback(ctx context.Context) error {
	server := newServer(s.site, nil, s)
	server.Protocols = new(http.Protocols)
	server.Protocols.SetHTTP1(true)
	server.Protocols.SetUnencryptedHTTP2(true)
	return serve(ctx, server, net.JoinHostPort("127.0.0.1", strconv.Itoa(int(s.core.FallbackPort()))))
}

// servePages runs the listener behind the CDN whenever there is a domain for it.
func (s *Server) servePages(ctx context.Context) {
	var stop context.CancelFunc
	open := uint16(0)
	for {
		if port := s.core.PagePort(); port != open {
			if stop != nil {
				stop()
			}
			open = port
			if port != 0 {
				var serving context.Context
				serving, stop = context.WithCancel(ctx)
				go s.keepPages(serving, port)
			}
		}
		select {
		case <-ctx.Done():
			if stop != nil {
				stop()
			}
			return
		case <-time.After(300 * time.Millisecond):
		}
	}
}

func (s *Server) keepPages(ctx context.Context, port uint16) {
	for ctx.Err() == nil {
		_ = serve(ctx, newServer(http.HandlerFunc(s.behindCDN), s.core.PagePair, s), net.JoinHostPort(s.core.Config.Bind, strconv.Itoa(int(port))))
		select {
		case <-ctx.Done():
		case <-time.After(time.Second):
		}
	}
}

// behindCDN never shows the panel: whoever finds the domain finds only pages and the website.
func (s *Server) behindCDN(w http.ResponseWriter, r *http.Request) {
	if answer, ok := s.core.RouteAnswer(r.URL.Path); ok {
		w.Header().Set("Cache-Control", "no-store")
		_, _ = io.WriteString(w, answer)
		return
	}
	if !s.pages.Serve(w, r) {
		s.site.ServeHTTP(w, r)
	}
}

const backupCheck = time.Hour

// backUp writes the daily backup.
func (s *Server) backUp(ctx context.Context) {
	for {
		plan := s.core.State().Backup
		if plan.Daily && plan.Password != "" {
			files, err := backup.Files(s.api.BackupDir())
			if err == nil && (len(files) == 0 || time.Since(files[0].At) > 24*time.Hour-backupCheck/2) {
				file, err := backup.Save(ctx, s.api.BackupDir(), plan.Keep, s.core.Store, s.key, release.Version, plan.Password)
				if err == nil {
					_ = s.bot.SendBackup(ctx, filepath.Join(s.api.BackupDir(), file.Name))
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(backupCheck):
		}
	}
}

const updateCheck = 12 * time.Hour

// lookForUpdates makes the only automatic request to the project.
func (s *Server) lookForUpdates(ctx context.Context) {
	for {
		if s.core.State().UpdateCheck {
			_ = s.api.CheckForUpdate(ctx)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(updateCheck):
		}
	}
}

// followDomain switches passkeys on when the panel gets a trusted name.
func (s *Server) followDomain(ctx context.Context) {
	last := "-"
	for {
		state := s.core.State()
		domain := ""
		if state.PanelPair.Trusted {
			domain = state.PanelDomain
		}
		if domain != last {
			last = domain
			s.auth.SetOrigin(domain, s.core.PanelOrigin())
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}
