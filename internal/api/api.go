// Package api defines the HTTP API of the panel. Its Go types are the schema:
// the OpenAPI description and the TypeScript client are generated from them.
package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/kazempour-dev/rozaneh/internal/auth"
	"github.com/kazempour-dev/rozaneh/internal/bot"
	"github.com/kazempour-dev/rozaneh/internal/core"
	"github.com/kazempour-dev/rozaneh/internal/edge"
	"github.com/kazempour-dev/rozaneh/internal/handout"
	"github.com/kazempour-dev/rozaneh/internal/release"
	"github.com/kazempour-dev/rozaneh/internal/secret"
)

// Prefix is where the API lives below the path of the panel.
const Prefix = "/api"

// CookieName is the session cookie. Its name says nothing about the program.
const CookieName = "id"

// RequestHeader must come with every change that a browser asks for. Other
// sites cannot send it.
const RequestHeader = "X-Requested-With"

// API answers the requests of the panel and of programs with a token.
type API struct {
	Core   *core.Core
	Auth   *auth.Service
	Exit   *edge.Exit
	Source release.Source
	Maker  *handout.Maker
	// Dir holds backups and caches, Key is the master key.
	Dir string
	Key []byte
	Bot *bot.Bot
	// Restart ends the program, so that systemd starts it with a restored database.
	Restart func()

	hiding  hideJob
	imports pendingImports
	latest  latestVersion
}

// scope says who may call an operation.
type scope string

const (
	// open operations work without signing in.
	open  scope = "open"
	read  scope = "read"
	users scope = "users"
	admin scope = "admin"
	// person operations need a signed-in browser. Tokens cannot do them.
	person scope = "person"
)

const scopeKey = "scope"

// Handler returns the HTTP handler and the description of the API.
func (a *API) Handler() (http.Handler, *huma.OpenAPI) {
	mux := http.NewServeMux()
	config := huma.DefaultConfig("Rozaneh", release.Version)
	config.DocsPath, config.SchemasPath, config.OpenAPIPath = "", "", ""
	config.CreateHooks = nil
	config.Servers = []*huma.Server{{URL: "."}}
	h := humago.NewWithPrefix(mux, Prefix, config)
	h.UseMiddleware(a.authorize(h))
	a.accountOperations(h)
	a.userOperations(h)
	a.serverOperations(h)
	a.edgeOperations(h)
	a.careOperations(h)
	a.botOperations(h)
	mux.HandleFunc(Prefix+"/", func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "not found", http.StatusNotFound) })
	a.files(mux)
	return mux, h.OpenAPI()
}

type actorKey struct{}

type actor struct {
	// name goes to the audit log.
	name    string
	token   string
	address string
}

func who(ctx context.Context) actor {
	x, _ := ctx.Value(actorKey{}).(actor)
	return x
}

func (a *API) authorize(h huma.API) func(huma.Context, func(huma.Context)) {
	return func(c huma.Context, next func(huma.Context)) {
		need, _ := c.Operation().Metadata[scopeKey].(scope)
		r, _ := humago.Unwrap(c)
		x, err := a.identify(r, need)
		if err != nil {
			problem := explain(err)
			_ = huma.WriteErr(h, c, problem.GetStatus(), problem.Error(), problem)
			return
		}
		next(huma.WithValue(c, actorKey{}, x))
	}
}

// identify checks who is asking, and whether they may.
func (a *API) identify(r *http.Request, need scope) (actor, error) {
	x := actor{address: address(r)}
	if cookie, err := r.Cookie(CookieName); err == nil {
		x.token = cookie.Value
	}
	if r.Method != http.MethodGet && r.Header.Get("Authorization") == "" && r.Header.Get(RequestHeader) == "" {
		return x, errForeign
	}
	if need == open {
		return x, nil
	}
	if bearer, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
		token, err := a.Core.Store.TokenByHash(r.Context(), secret.Hash(bearer))
		if err != nil {
			return x, auth.ErrSignedOut
		}
		if !allows(scope(token.Scope), need) {
			return x, errScope
		}
		x.name = "token " + token.Name
		return x, nil
	}
	if err := a.Auth.Check(r.Context(), x.token); err != nil {
		return x, err
	}
	x.name = "admin"
	return x, nil
}

func allows(has, need scope) bool {
	switch need {
	case read:
		return has == read || has == users || has == admin
	case users:
		return has == users || has == admin
	case admin:
		return has == admin
	}
	return false
}

func address(r *http.Request) string {
	host, _, _ := strings.Cut(r.RemoteAddr, "%")
	if i := strings.LastIndexByte(host, ':'); i > 0 {
		host = host[:i]
	}
	return host
}

// register adds one operation. Every operation has a scope and a name for the generated client.
func register[I, O any](h huma.API, need scope, method, path, id string, handler func(context.Context, *I) (*O, error)) {
	huma.Register(h, huma.Operation{
		OperationID: id, Method: method, Path: path, Metadata: map[string]any{scopeKey: need},
		MaxBodyBytes: 1 << 20,
	}, func(ctx context.Context, in *I) (*O, error) {
		out, err := handler(ctx, in)
		if err != nil {
			return nil, explain(err)
		}
		return out, nil
	})
}

type none struct{}

type body[T any] struct{ Body T }

func reply[T any](value T, err error) (*body[T], error) {
	if err != nil {
		return nil, err
	}
	return &body[T]{value}, nil
}

func (a *API) audit(ctx context.Context, action, subject string) {
	a.Core.Audit(context.WithoutCancel(ctx), who(ctx).name, action, subject)
}

// done notes a successful change and returns an empty answer.
func (a *API) done(ctx context.Context, action, subject string, err error) (*none, error) {
	if err != nil {
		return nil, err
	}
	a.audit(ctx, action, subject)
	return &none{}, nil
}

var (
	errForeign = errors.New("the request did not come from the panel")
	errScope   = errors.New("this token may not do that")
	errMissing = errors.New("this does not exist")
	errRunning = errors.New("this is already running")
)

// Problem is the form of every error. The panel explains Code in words.
type Problem struct {
	Status int    `json:"status"`
	Code   string `json:"code"`
	Detail string `json:"detail"`
}

func (p *Problem) Error() string { return p.Detail }

// GetStatus implements huma.StatusError.
func (p *Problem) GetStatus() int { return p.Status }

var setErrorForm = sync.OnceFunc(func() {
	huma.NewError = func(status int, message string, errs ...error) huma.StatusError {
		for _, err := range errs {
			if p, ok := errors.AsType[*Problem](err); ok {
				return p
			}
		}
		code := "input"
		if status >= http.StatusInternalServerError {
			code = "internal"
		}
		for _, err := range errs {
			message += "; " + err.Error()
		}
		return &Problem{Status: status, Code: code, Detail: message}
	}
})

func init() { setErrorForm() }
