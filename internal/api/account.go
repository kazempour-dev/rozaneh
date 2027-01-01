package api

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/kazempour-dev/rozaneh/internal/auth"
	"github.com/kazempour-dev/rozaneh/internal/secret"
	"github.com/kazempour-dev/rozaneh/internal/store"
)

// Session tells the panel what to show first.
type Session struct {
	SignedIn  bool `json:"signedIn"`
	NeedsCode bool `json:"needsCode"`
	// Ready is false until the three questions are answered. It is told to signed-in browsers only.
	Ready    bool `json:"ready"`
	Passkeys bool `json:"passkeys"`
}

type signedIn struct {
	SetCookie http.Cookie `header:"Set-Cookie"`
	Body      Session
}

const cookieLife = 30 * 24 * time.Hour

func (a *API) cookie(token string, life time.Duration) http.Cookie {
	return http.Cookie{ //nolint:gosec // All attributes are set below.
		Name: CookieName, Value: token, Path: a.Core.Config.Path, MaxAge: int(life.Seconds()), Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode,
	}
}

func (a *API) signedIn(login auth.Login, err error) (*signedIn, error) {
	if err != nil {
		return nil, err
	}
	if !login.NeedsCode {
		a.Bot.SignedIn()
	}
	return &signedIn{
		SetCookie: a.cookie(login.Token, cookieLife),
		Body: Session{
			SignedIn: !login.NeedsCode, NeedsCode: login.NeedsCode, Ready: !login.NeedsCode && a.Core.State().Ready, Passkeys: a.Auth.PasskeysPossible(),
		},
	}, nil
}

type (
	credentials struct {
		Body struct {
			Username string `json:"username" maxLength:"100"`
			Password string `json:"password" maxLength:"1000"`
		}
	}
	oneCode struct {
		Body struct {
			Code string `json:"code" maxLength:"100"`
		}
	}
	recovery struct {
		Body struct {
			Username string `json:"username" maxLength:"100"`
			Code     string `json:"code" maxLength:"100"`
		}
	}
	ceremony struct {
		Ceremony string `json:"ceremony"`
		// Options go to the browser's WebAuthn functions as they are.
		Options any `json:"options"`
	}
	ceremonyAnswer struct {
		Body struct {
			Ceremony string          `json:"ceremony" maxLength:"100"`
			Name     string          `json:"name,omitempty" maxLength:"60"`
			Response json.RawMessage `json:"response"`
		}
	}
	// ByID is exported, because fields of embedded private types are not read.
	ByID struct {
		ID string `path:"id" maxLength:"100"`
	}
	rename struct {
		ByID
		Body struct {
			Name string `json:"name" minLength:"1" maxLength:"60"`
		}
	}
	passwordChange struct {
		Body struct {
			Old string `json:"old" maxLength:"1000"`
			New string `json:"new" maxLength:"1000"`
		}
	}
	usernameChange struct {
		Body struct {
			Password string `json:"password" maxLength:"1000"`
			Username string `json:"username" maxLength:"100"`
		}
	}
	codes struct {
		Codes []string `json:"codes"`
	}
	authenticator struct {
		Key string `json:"key"`
		URI string `json:"uri"`
		QR  string `json:"qr"`
	}
	newToken struct {
		Body struct {
			Name  string `json:"name" minLength:"1" maxLength:"40"`
			Scope string `json:"scope" enum:"read,users,admin"`
		}
	}
	createdToken struct {
		store.Token
		// Secret is shown once.
		Secret string `json:"secret"`
	}
)

func (a *API) accountOperations(h huma.API) {
	register(h, open, http.MethodGet, "/session", "getSession", func(ctx context.Context, _ *none) (*body[Session], error) {
		s := Session{SignedIn: a.Auth.Check(ctx, who(ctx).token) == nil, Passkeys: a.Auth.PasskeysPossible()}
		s.Ready = s.SignedIn && a.Core.State().Ready
		return reply(s, nil)
	})
	register(h, open, http.MethodPost, "/session", "signIn", func(ctx context.Context, in *credentials) (*signedIn, error) {
		return a.signedIn(a.Auth.SignIn(ctx, who(ctx).address, in.Body.Username, in.Body.Password))
	})
	register(h, open, http.MethodPost, "/session/code", "signInCode", func(ctx context.Context, in *oneCode) (*signedIn, error) {
		return a.signedIn(a.Auth.SignInCode(ctx, who(ctx).address, who(ctx).token, in.Body.Code))
	})
	register(h, open, http.MethodPost, "/session/recovery", "recover", func(ctx context.Context, in *recovery) (*signedIn, error) {
		return a.signedIn(a.Auth.Recover(ctx, who(ctx).address, in.Body.Username, in.Body.Code))
	})
	register(h, open, http.MethodPost, "/session/passkey", "beginPasskeySignIn", func(context.Context, *none) (*body[ceremony], error) {
		id, options, err := a.Auth.BeginPasskeyLogin()
		return reply(ceremony{id, options}, err)
	})
	register(h, open, http.MethodPost, "/session/passkey/finish", "finishPasskeySignIn", func(ctx context.Context, in *ceremonyAnswer) (*signedIn, error) {
		return a.signedIn(a.Auth.FinishPasskeyLogin(ctx, who(ctx).address, in.Body.Ceremony, in.Body.Response))
	})
	type signedOut struct {
		SetCookie http.Cookie `header:"Set-Cookie"`
	}
	register(h, person, http.MethodDelete, "/session", "signOut", func(ctx context.Context, _ *none) (*signedOut, error) {
		return &signedOut{a.cookie("", -time.Second)}, a.Auth.SignOut(ctx, who(ctx).token)
	})
	a.securityOperations(h)
	a.tokenOperations(h)
}

func (a *API) securityOperations(h huma.API) {
	register(h, person, http.MethodGet, "/security", "getSecurity", func(ctx context.Context, _ *none) (*body[auth.Security], error) {
		return reply(a.Auth.Security(ctx))
	})
	register(h, person, http.MethodPost, "/security/password", "changePassword", func(ctx context.Context, in *passwordChange) (*none, error) {
		x := who(ctx)
		return a.done(ctx, "password", "", a.Auth.ChangePassword(ctx, x.address, x.token, in.Body.Old, in.Body.New))
	})
	register(h, person, http.MethodPost, "/security/username", "changeUsername", func(ctx context.Context, in *usernameChange) (*none, error) {
		return a.done(ctx, "username", "", a.Auth.ChangeUsername(ctx, who(ctx).address, in.Body.Password, in.Body.Username))
	})
	register(h, person, http.MethodPost, "/security/totp", "beginAuthenticator", func(ctx context.Context, _ *none) (*body[authenticator], error) {
		key, uri, err := a.Auth.BeginTOTP(ctx)
		return reply(authenticator{key, uri, qr(uri)}, err)
	})
	register(h, person, http.MethodPost, "/security/totp/confirm", "confirmAuthenticator", func(ctx context.Context, in *oneCode) (*body[codes], error) {
		list, err := a.Auth.ConfirmTOTP(ctx, in.Body.Code)
		if err == nil {
			a.audit(ctx, "totpOn", "")
		}
		return reply(codes{list}, err)
	})
	register(h, person, http.MethodDelete, "/security/totp", "removeAuthenticator", func(ctx context.Context, _ *none) (*none, error) {
		return a.done(ctx, "totpOff", "", a.Auth.DisableTOTP(ctx))
	})
	register(h, person, http.MethodPost, "/security/recovery", "newRecoveryCodes", func(ctx context.Context, _ *none) (*body[codes], error) {
		list, err := a.Auth.NewRecoveryCodes(ctx)
		if err == nil {
			a.audit(ctx, "recoveryCodes", "")
		}
		return reply(codes{list}, err)
	})
	register(h, person, http.MethodPost, "/security/passkeys", "beginPasskey", func(ctx context.Context, _ *none) (*body[ceremony], error) {
		id, options, err := a.Auth.BeginPasskey(ctx)
		return reply(ceremony{id, options}, err)
	})
	register(h, person, http.MethodPost, "/security/passkeys/finish", "finishPasskey", func(ctx context.Context, in *ceremonyAnswer) (*none, error) {
		return a.done(ctx, "passkeyAdd", in.Body.Name, a.Auth.FinishPasskey(ctx, in.Body.Ceremony, in.Body.Name, in.Body.Response))
	})
	register(h, person, http.MethodPut, "/security/passkeys/{id}", "renamePasskey", func(ctx context.Context, in *rename) (*none, error) {
		return a.done(ctx, "passkeyRename", in.Body.Name, a.Auth.RenamePasskey(ctx, in.ID, in.Body.Name))
	})
	register(h, person, http.MethodDelete, "/security/passkeys/{id}", "removePasskey", func(ctx context.Context, in *ByID) (*none, error) {
		return a.done(ctx, "passkeyRemove", "", a.Auth.RemovePasskey(ctx, in.ID))
	})
}

func (a *API) tokenOperations(h huma.API) {
	register(h, person, http.MethodGet, "/tokens", "listTokens", func(ctx context.Context, _ *none) (*body[[]store.Token], error) {
		return reply(a.Core.Store.Tokens(ctx))
	})
	register(h, person, http.MethodPost, "/tokens", "addToken", func(ctx context.Context, in *newToken) (*body[createdToken], error) {
		text := secret.Token(32)
		t := store.Token{ID: secret.Word(12), Name: in.Body.Name, Scope: in.Body.Scope, CreatedAt: time.Now().UTC()}
		if err := a.Core.Store.AddToken(ctx, t, secret.Hash(text)); err != nil {
			return nil, err
		}
		a.audit(ctx, "tokenAdd", t.Name)
		return reply(createdToken{t, text}, nil)
	})
	register(h, person, http.MethodDelete, "/tokens/{id}", "removeToken", func(ctx context.Context, in *ByID) (*none, error) {
		return a.done(ctx, "tokenRemove", "", a.Core.Store.DeleteToken(ctx, in.ID))
	})
}
