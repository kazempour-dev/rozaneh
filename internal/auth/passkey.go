package auth

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/kazempour-dev/rozaneh/internal/secret"
	"github.com/kazempour-dev/rozaneh/internal/store"
)

const maxCeremonies = 100

// SetOrigin turns passkeys on for a domain with a trusted certificate. An
// empty domain turns them off.
func (s *Service) SetOrigin(domain, origin string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.domain, s.origin = domain, origin
}

// PasskeysPossible reports whether browsers will offer passkeys here.
func (s *Service) PasskeysPossible() bool { return s.currentDomain() != "" }

func (s *Service) currentDomain() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.domain
}

func (s *Service) relyingParty() (*webauthn.WebAuthn, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.domain == "" {
		return nil, ErrNoPasskeys
	}
	return webauthn.New(&webauthn.Config{RPID: s.domain, RPDisplayName: s.domain, RPOrigins: []string{s.origin}})
}

// owner is the administrator in the terms of WebAuthn.
type owner struct {
	account
	keys []webauthn.Credential
}

func (o owner) WebAuthnID() []byte                         { return o.Handle }
func (o owner) WebAuthnName() string                       { return o.Username }
func (o owner) WebAuthnDisplayName() string                { return o.Username }
func (o owner) WebAuthnCredentials() []webauthn.Credential { return o.keys }

func (s *Service) owner(ctx context.Context) (owner, []storedPasskey, error) {
	a, err := s.account(ctx)
	if err != nil {
		return owner{}, nil, err
	}
	keys, err := s.passkeys(ctx)
	if err != nil {
		return owner{}, nil, err
	}
	o := owner{account: a}
	domain := s.currentDomain()
	for _, k := range keys {
		if k.Domain == domain {
			o.keys = append(o.keys, k.Credential)
		}
	}
	return o, keys, nil
}

// remember keeps the data of a started ceremony in memory and returns its name.
func (s *Service) remember(data *webauthn.SessionData) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	for id, c := range s.ceremonies {
		if now.After(c.Expires) || len(s.ceremonies) >= maxCeremonies {
			delete(s.ceremonies, id)
		}
	}
	data.Expires = now.Add(halfTime)
	id := secret.Token(16)
	s.ceremonies[id] = *data
	return id
}

func (s *Service) recall(id string) (webauthn.SessionData, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, ok := s.ceremonies[id]
	delete(s.ceremonies, id)
	if !ok || s.now().After(data.Expires) {
		return data, ErrWrong
	}
	return data, nil
}

// BeginPasskey starts adding a passkey. The options go to the browser as they are.
func (s *Service) BeginPasskey(ctx context.Context) (ceremony string, options any, err error) {
	party, err := s.relyingParty()
	if err != nil {
		return "", nil, err
	}
	o, _, err := s.owner(ctx)
	if err != nil {
		return "", nil, err
	}
	creation, data, err := party.BeginRegistration(o,
		webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
			ResidentKey: protocol.ResidentKeyRequirementRequired, UserVerification: protocol.VerificationRequired,
		}),
		webauthn.WithExclusions(webauthn.Credentials(o.keys).CredentialDescriptors()),
	)
	if err != nil {
		return "", nil, err
	}
	return s.remember(data), creation, nil
}

// FinishPasskey stores the passkey that the browser has made.
func (s *Service) FinishPasskey(ctx context.Context, ceremony, name string, response []byte) error {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 40 {
		return errors.New("give the passkey a name of up to 40 characters")
	}
	party, err := s.relyingParty()
	if err != nil {
		return err
	}
	data, err := s.recall(ceremony)
	if err != nil {
		return err
	}
	o, _, err := s.owner(ctx)
	if err != nil {
		return err
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(response)
	if err != nil {
		return ErrWrong
	}
	credential, err := party.CreateCredential(o, data, parsed)
	if err != nil {
		return ErrWrong
	}
	return s.savePasskey(ctx, store.Passkey{ID: secret.Token(12), Name: name, CreatedAt: s.now()}, *credential)
}

func (s *Service) savePasskey(ctx context.Context, p store.Passkey, c webauthn.Credential) error {
	var err error
	if p.Secrets, err = json.Marshal(passkeySecrets{Domain: s.currentDomain(), Credential: c}); err != nil {
		return err
	}
	return s.store.SavePasskey(ctx, p)
}

// RenamePasskey changes the name of a passkey.
func (s *Service) RenamePasskey(ctx context.Context, id, name string) error {
	keys, err := s.passkeys(ctx)
	if err != nil {
		return err
	}
	for _, k := range keys {
		if k.ID == id && strings.TrimSpace(name) != "" && utf8.RuneCountInString(name) <= 40 {
			k.Name = strings.TrimSpace(name)
			return s.store.SavePasskey(ctx, k.Passkey)
		}
	}
	return store.ErrNotFound
}

// RemovePasskey deletes a passkey. The password always remains as a way in.
func (s *Service) RemovePasskey(ctx context.Context, id string) error {
	return s.store.DeletePasskey(ctx, id)
}

// BeginPasskeyLogin starts a sign-in without a password.
func (s *Service) BeginPasskeyLogin() (ceremony string, options any, err error) {
	party, err := s.relyingParty()
	if err != nil {
		return "", nil, err
	}
	assertion, data, err := party.BeginDiscoverableLogin(webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		return "", nil, err
	}
	return s.remember(data), assertion, nil
}

// FinishPasskeyLogin checks the answer of the browser. A passkey with user
// verification is two factors in one, so no code follows.
func (s *Service) FinishPasskeyLogin(ctx context.Context, address, ceremony string, response []byte) (Login, error) {
	party, err := s.relyingParty()
	if err != nil {
		return Login{}, err
	}
	err = s.attempt(address, func() (bool, error) {
		data, err := s.recall(ceremony)
		if err != nil {
			return false, nil
		}
		parsed, err := protocol.ParseCredentialRequestResponseBytes(response)
		if err != nil {
			return false, nil
		}
		o, keys, err := s.owner(ctx)
		if err != nil {
			return false, err
		}
		credential, err := party.ValidateDiscoverableLogin(func(_, handle []byte) (webauthn.User, error) {
			if string(handle) != string(o.Handle) {
				return nil, ErrWrong
			}
			return o, nil
		}, data, parsed)
		if err != nil || credential.Authenticator.CloneWarning {
			return false, nil
		}
		for _, k := range keys {
			if string(k.Credential.ID) == string(credential.ID) {
				return true, s.savePasskey(ctx, k.Passkey, *credential)
			}
		}
		return false, nil
	})
	if err != nil {
		return Login{}, err
	}
	return s.open(ctx, true)
}

// Clock replaces the clock in tests.
func (s *Service) Clock(now func() time.Time) { s.now = now }
