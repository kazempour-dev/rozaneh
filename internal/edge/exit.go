package edge

import (
	"context"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"sync"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/certs"
	"github.com/kazempour-dev/rozaneh/internal/code"
	"github.com/kazempour-dev/rozaneh/internal/core"
	"github.com/kazempour-dev/rozaneh/internal/release"
	"github.com/kazempour-dev/rozaneh/internal/secret"
	"github.com/kazempour-dev/rozaneh/internal/store"
)

const (
	// onlineLife is short, because the code is short.
	onlineLife = 15 * time.Minute
	// offlineLife leaves time to carry a file to a server without internet.
	offlineLife = 7 * 24 * time.Hour
	// maxWrong is how many wrong codes end all open invitations.
	maxWrong = 10

	kindOnline  = "online"
	kindOffline = "offline"
)

// Exit is the side of the server abroad.
type Exit struct {
	// Source and Releases serve the updates of edges.
	Source   release.Source
	Releases Releases

	core *core.Core

	mu      sync.Mutex
	wrong   int
	changed chan struct{}
	dialing map[string]context.CancelFunc
	wake    chan struct{}
	// updates and tests are the orders for each edge.
	updates, tests map[string]*pending
}

// NewExit returns the exit side. It learns about changes from the core.
func NewExit(c *core.Core) *Exit {
	e := &Exit{core: c, changed: make(chan struct{}), dialing: map[string]context.CancelFunc{}, wake: make(chan struct{}, 1), updates: map[string]*pending{}, tests: map[string]*pending{}}
	c.Changed = e.notify
	return e
}

func (e *Exit) notify() {
	e.mu.Lock()
	close(e.changed)
	e.changed = make(chan struct{})
	e.mu.Unlock()
	select {
	case e.wake <- struct{}{}:
	default:
	}
}

func (e *Exit) waiter() <-chan struct{} {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.changed
}

type pairingSecrets struct {
	Code   string `json:"code"`
	Number uint32 `json:"number"`
}

// Offer is an open invitation, as the panel shows it.
type Offer struct {
	ID        string
	Code      string
	ExpiresAt time.Time
}

// Invite opens an online invitation. Earlier ones end.
func (e *Exit) Invite(ctx context.Context) (Offer, error) {
	return e.offer(ctx, kindOnline, pairingSecrets{Code: code.NewPairing()}, onlineLife)
}

func (e *Exit) offer(ctx context.Context, kind string, secrets pairingSecrets, life time.Duration) (Offer, error) {
	raw, err := json.Marshal(secrets)
	if err != nil {
		return Offer{}, err
	}
	now := time.Now()
	p := store.Pairing{ID: secret.Token(18), Kind: kind, CreatedAt: now, ExpiresAt: now.Add(life), Secrets: raw}
	e.mu.Lock()
	e.wrong = 0
	e.mu.Unlock()
	return Offer{ID: p.ID, Code: secrets.Code, ExpiresAt: p.ExpiresAt}, e.core.Store.AddPairing(ctx, p)
}

// InviteOffline makes the invitation that travels inside an offline bundle.
func (e *Exit) InviteOffline(ctx context.Context) (Invitation, Offer, error) {
	secrets := pairingSecrets{Code: secret.Token(24), Number: randomNumber()}
	offer, err := e.offer(ctx, kindOffline, secrets, offlineLife)
	if err != nil {
		return Invitation{}, Offer{}, err
	}
	invitation := e.Invitation()
	invitation.Number, invitation.Secret = secrets.Number, secrets.Code
	return invitation, offer, nil
}

func randomNumber() uint32 {
	key := secret.NewKey()
	return uint32(key[0])<<24 | uint32(key[1])<<16 | uint32(key[2])<<8 | uint32(key[3])
}

// Invitation returns the public part that every invitation shares.
func (e *Exit) Invitation() Invitation {
	state := e.core.State()
	return Invitation{
		Exits:       []string{net.JoinHostPort(state.Address.String(), strconv.Itoa(int(state.Settings.Ports[core.PortControl])))},
		Certificate: state.ControlPair.Chain, Name: nameOf(state.ControlPair), Source: e.Source,
	}
}

func nameOf(p certs.Pair) string {
	leaf, err := p.Leaf()
	if err != nil {
		return ""
	}
	return leaf.Subject.CommonName
}

// find returns the open invitations that satisfy the test.
func (e *Exit) find(ctx context.Context, kind string, test func(pairingSecrets) bool) (store.Pairing, error) {
	list, err := e.core.Store.OpenPairings(ctx, kind, time.Now())
	if err != nil {
		return store.Pairing{}, err
	}
	for _, p := range list {
		var s pairingSecrets
		if err := json.Unmarshal(p.Secrets, &s); err != nil {
			return store.Pairing{}, err
		}
		if test(s) {
			return p, nil
		}
	}
	return store.Pairing{}, e.failed(ctx)
}

// failed counts wrong codes, so that nobody can guess one.
func (e *Exit) failed(ctx context.Context) error {
	e.mu.Lock()
	e.wrong++
	tooMany := e.wrong >= maxWrong
	if tooMany {
		e.wrong = 0
	}
	e.mu.Unlock()
	if tooMany {
		return errors.Join(ErrCode, e.core.Store.CancelPairings(ctx))
	}
	return ErrCode
}

// Accept takes the reply code of an offline edge. The exit dials in from then on.
func (e *Exit) Accept(ctx context.Context, input string) (core.Edge, error) {
	reply, err := code.ParseReply(input)
	if err != nil {
		return core.Edge{}, err
	}
	p, err := e.find(ctx, kindOffline, func(s pairingSecrets) bool {
		want := replyProof(s.Code, reply.PairingID, reply.Address, reply.Key)
		return s.Number == reply.PairingID && hmac.Equal(want[:], reply.Proof[:])
	})
	if err != nil {
		return core.Edge{}, err
	}
	return e.join(ctx, p, core.EdgeSecrets{Address: reply.Address.Addr(), Control: reply.Address.Port(), Key: reply.Key, Reverse: true})
}

// join spends the invitation first, so that it can never count twice.
func (e *Exit) join(ctx context.Context, p store.Pairing, s core.EdgeSecrets) (core.Edge, error) {
	if err := e.core.Store.UsePairing(ctx, p.ID, "", time.Now()); err != nil {
		return core.Edge{}, ErrCode
	}
	edges, err := e.core.Edges(ctx)
	if err != nil {
		return core.Edge{}, err
	}
	joined, err := e.core.AddEdge(ctx, strconv.Itoa(len(edges)+1), s)
	if err != nil {
		return joined, err
	}
	if err := e.core.Store.LinkPairing(ctx, p.ID, joined.ID); err != nil {
		return joined, err
	}
	e.core.SyncSoon()
	e.notify()
	return joined, nil
}

// tlsConfig lets a TLS server ask edges for their certificate.
func (e *Exit) tlsConfig() (*tls.Config, error) {
	pair, err := e.core.State().ControlPair.TLS()
	if err != nil {
		return nil, err
	}
	return &tls.Config{
		Certificates: []tls.Certificate{pair}, ClientAuth: tls.RequireAnyClientCert, MinVersion: tls.VersionTLS13, NextProtos: []string{"http/1.1"},
	}, nil
}

// Run serves the control port and keeps connections to offline edges until the context ends.
func (e *Exit) Run(ctx context.Context) error {
	config, err := e.tlsConfig()
	if err != nil {
		return err
	}
	server := &http.Server{
		Handler: e.handler(), TLSConfig: config, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute,
		// Failed handshakes would write client addresses to the log.
		ErrorLog: silent(),
	}
	go e.dialEdges(ctx)
	go func() {
		<-ctx.Done()
		server.Close()
	}()
	for ctx.Err() == nil {
		listener, err := net.Listen("tcp", net.JoinHostPort(e.core.Config.Bind, strconv.Itoa(int(e.core.State().Settings.Ports[core.PortControl]))))
		if err != nil {
			return err
		}
		port := e.core.State().Settings.Ports[core.PortControl]
		done := make(chan error, 1)
		go func() { done <- server.ServeTLS(listener, "", "") }()
		if err := e.serveWhile(ctx, port, done); err != nil {
			return err
		}
		listener.Close()
	}
	return nil
}

// serveWhile returns when the control port changes or the context ends.
func (e *Exit) serveWhile(ctx context.Context, port uint16, done <-chan error) error {
	for {
		waiter := e.waiter()
		if e.core.State().Settings.Ports[core.PortControl] != port {
			return nil
		}
		select {
		case <-ctx.Done():
			return nil
		case err := <-done:
			if ctx.Err() != nil {
				return nil
			}
			return err
		case <-waiter:
		}
	}
}

func (e *Exit) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+pathPair, e.pair)
	mux.HandleFunc("POST "+pathSync, e.sync)
	mux.HandleFunc("GET "+pathRelease+"{name}", e.release)
	return mux
}

func edgeKey(r *http.Request) (cert *x509.Certificate, key [32]byte, ok bool) {
	if r.TLS == nil || len(r.TLS.PeerCertificates) == 0 {
		return nil, key, false
	}
	cert = r.TLS.PeerCertificates[0]
	public, ok := cert.PublicKey.(ed25519.PublicKey)
	if !ok {
		return nil, key, false
	}
	return cert, [32]byte(public), true
}

func (e *Exit) pair(w http.ResponseWriter, r *http.Request) {
	cert, key, ok := edgeKey(r)
	var request pairRequest
	if !ok || !read(w, r, &request) {
		http.Error(w, ErrCode.Error(), http.StatusForbidden)
		return
	}
	own, err := e.core.State().ControlPair.Leaf()
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	known := ""
	p, err := e.find(r.Context(), kindOnline, func(s pairingSecrets) bool {
		known = s.Code
		return hmac.Equal(request.Proof, proof("edge", s.Code, cert.Raw, own.Raw))
	})
	if err != nil {
		http.Error(w, ErrCode.Error(), http.StatusForbidden)
		return
	}
	from, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if _, err := e.join(r.Context(), p, core.EdgeSecrets{Address: from.Addr().Unmap(), Control: request.Listen, Key: key}); err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	write(w, pairAnswer{Proof: proof("exit", known, cert.Raw, own.Raw)})
}

// known returns the edge that asks. Everybody else gets an answer here.
func (e *Exit) known(w http.ResponseWriter, r *http.Request) (core.Edge, bool) {
	_, key, ok := edgeKey(r)
	edges, err := e.core.Edges(r.Context())
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return core.Edge{}, false
	}
	for _, x := range edges {
		if ok && x.Key == key {
			return x, true
		}
	}
	http.Error(w, "unknown", http.StatusForbidden)
	return core.Edge{}, false
}

func (e *Exit) sync(w http.ResponseWriter, r *http.Request) {
	x, ok := e.known(w, r)
	var request syncRequest
	if !ok || !read(w, r, &request) {
		return
	}
	id := x.ID
	if err := e.core.SaveEdgeReport(r.Context(), id, request.Report); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	wait := holdTime
	if request.Report.Busy() {
		wait = holdBusy
	}
	hold := time.NewTimer(wait)
	defer hold.Stop()
	for {
		waiter := e.waiter()
		config, err := e.core.EdgeConfig(r.Context(), id)
		if err != nil {
			http.Error(w, "unknown", http.StatusForbidden)
			return
		}
		revision, err := revisionOf(config)
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		answer := syncAnswer{Revision: revision, Order: e.next(id, request.Received)}
		if revision != request.Revision {
			answer.Config = &config
		}
		if answer.Config != nil || answer.Order != nil {
			write(w, answer)
			return
		}
		select {
		case <-waiter:
		case <-hold.C:
			write(w, answer)
			return
		case <-r.Context().Done():
			return
		}
	}
}

// dialEdges keeps one connection to every edge that cannot reach the exit by itself.
func (e *Exit) dialEdges(ctx context.Context) {
	for {
		edges, err := e.core.Edges(ctx)
		if err == nil {
			wanted := map[string]bool{}
			for _, x := range edges {
				// Edges call by themselves. When one is silent, for example because this exit has moved, the exit calls it.
				if x.Control == 0 || (!x.Reverse && x.Online(time.Now())) {
					continue
				}
				wanted[x.ID] = true
				if e.dialing[x.ID] == nil {
					dialing, cancel := context.WithCancel(ctx)
					e.dialing[x.ID] = cancel
					go e.keepDialing(dialing, x)
				}
			}
			for id, cancel := range e.dialing {
				if !wanted[id] {
					cancel()
					delete(e.dialing, id)
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-e.wake:
		case <-time.After(20 * time.Second):
		}
	}
}

// edgeName follows from the key, so that a reply code does not have to carry it.
func edgeName(key [32]byte) string {
	return "w" + hex.EncodeToString(key[:5]) + ".net"
}

func (e *Exit) keepDialing(ctx context.Context, x core.Edge) {
	for ctx.Err() == nil {
		if conn, err := e.dial(ctx, x); err == nil {
			serveOne(ctx, conn, e.handler())
		}
		select {
		case <-ctx.Done():
		case <-time.After(3 * time.Second):
		}
	}
}

func (e *Exit) dial(ctx context.Context, x core.Edge) (*tls.Conn, error) {
	config, err := e.tlsConfig()
	if err != nil {
		return nil, err
	}
	if config.RootCAs, err = certs.Anchor(edgeName(x.Key), x.Key[:]); err != nil {
		return nil, err
	}
	config.ServerName = edgeName(x.Key)
	dialer := tls.Dialer{NetDialer: &net.Dialer{Timeout: 10 * time.Second}, Config: config}
	conn, err := dialer.DialContext(ctx, "tcp", netip.AddrPortFrom(x.Address, x.Control).String())
	if err != nil {
		return nil, err
	}
	return conn.(*tls.Conn), nil
}
