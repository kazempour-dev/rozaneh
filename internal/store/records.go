package store

import (
	"context"
	"encoding/json"
	"time"
)

// Edge is a paired server in Iran.
type Edge struct {
	ID, Name, Alias     string
	CreatedAt, LastSeen time.Time
	// Report is what the edge said last about its paths.
	Report  json.RawMessage
	Secrets json.RawMessage
}

func (s *Store) readEdge(r scanner) (Edge, error) {
	var e Edge
	var created, seen int64
	var report, sealed string
	if err := r.Scan(&e.ID, &e.Name, &e.Alias, &created, &seen, &report, &sealed); err != nil {
		return e, err
	}
	e.CreatedAt, e.LastSeen, e.Report = moment(created), moment(seen), json.RawMessage(report)
	return e, s.box.Open("edges/"+e.ID, sealed, &e.Secrets)
}

const edgeColumns = "id, name, alias, created_at, last_seen, report, secrets"

// Edges returns all edges, oldest first.
func (s *Store) Edges(ctx context.Context) ([]Edge, error) {
	return list(ctx, s, s.readEdge, "SELECT "+edgeColumns+" FROM edges ORDER BY created_at, id")
}

// Edge returns one edge.
func (s *Store) Edge(ctx context.Context, id string) (Edge, error) {
	return one(ctx, s, s.readEdge, "SELECT "+edgeColumns+" FROM edges WHERE id = ?", id)
}

// SaveEdge creates or changes an edge.
func (s *Store) SaveEdge(ctx context.Context, e Edge) error {
	sealed, err := s.box.Seal("edges/"+e.ID, e.Secrets)
	if err != nil {
		return err
	}
	return s.exec(ctx, `INSERT INTO edges (`+edgeColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET name = excluded.name, secrets = excluded.secrets`,
		e.ID, e.Name, e.Alias, stamp(e.CreatedAt), stamp(e.LastSeen), encode(e.Report), sealed)
}

// SaveReport notes that an edge has spoken.
func (s *Store) SaveReport(ctx context.Context, id string, at time.Time, report json.RawMessage) error {
	return s.change(ctx, "UPDATE edges SET last_seen = ?, report = ? WHERE id = ?", stamp(at), string(report), id)
}

// DeleteEdge forgets an edge and its history.
func (s *Store) DeleteEdge(ctx context.Context, id string) error {
	if err := s.exec(ctx, "DELETE FROM samples WHERE edge_id = ?", id); err != nil {
		return err
	}
	return s.change(ctx, "DELETE FROM edges WHERE id = ?", id)
}

// Pairing is an invitation for one edge.
type Pairing struct {
	ID, Kind             string
	CreatedAt, ExpiresAt time.Time
	Used                 bool
	EdgeID               string
	Secrets              json.RawMessage
}

func (s *Store) readPairing(r scanner) (Pairing, error) {
	var p Pairing
	var created, expires, used int64
	var sealed string
	if err := r.Scan(&p.ID, &p.Kind, &created, &expires, &used, &p.EdgeID, &sealed); err != nil {
		return p, err
	}
	p.CreatedAt, p.ExpiresAt, p.Used = moment(created), moment(expires), used != 0
	return p, s.box.Open("pairings/"+p.ID, sealed, &p.Secrets)
}

const pairingColumns = "id, kind, created_at, expires_at, used, edge_id, secrets"

// AddPairing stores a new invitation.
func (s *Store) AddPairing(ctx context.Context, p Pairing) error {
	sealed, err := s.box.Seal("pairings/"+p.ID, p.Secrets)
	if err != nil {
		return err
	}
	return s.exec(ctx, "INSERT INTO pairings ("+pairingColumns+") VALUES (?, ?, ?, ?, 0, '', ?)",
		p.ID, p.Kind, stamp(p.CreatedAt), stamp(p.ExpiresAt), sealed)
}

// Pairing returns one invitation.
func (s *Store) Pairing(ctx context.Context, id string) (Pairing, error) {
	return one(ctx, s, s.readPairing, "SELECT "+pairingColumns+" FROM pairings WHERE id = ?", id)
}

// OpenPairings returns the invitations of a kind that can still be used.
func (s *Store) OpenPairings(ctx context.Context, kind string, now time.Time) ([]Pairing, error) {
	return list(ctx, s, s.readPairing, "SELECT "+pairingColumns+" FROM pairings WHERE kind = ? AND used = 0 AND expires_at > ?", kind, stamp(now))
}

// LinkPairing notes which edge came from an invitation.
func (s *Store) LinkPairing(ctx context.Context, id, edgeID string) error {
	return s.change(ctx, "UPDATE pairings SET edge_id = ? WHERE id = ?", edgeID, id)
}

// UsePairing spends an invitation. Of two attempts at the same time, one gets ErrNotFound.
func (s *Store) UsePairing(ctx context.Context, id, edgeID string, now time.Time) error {
	return s.change(ctx, "UPDATE pairings SET used = 1, edge_id = ? WHERE id = ? AND used = 0 AND expires_at > ?", edgeID, id, stamp(now))
}

// CancelPairings ends all open invitations.
func (s *Store) CancelPairings(ctx context.Context) error {
	return s.exec(ctx, "UPDATE pairings SET expires_at = 1 WHERE used = 0")
}

// Session is a signed-in browser. Only the hash of its cookie is stored.
type Session struct {
	Hash                 string
	CreatedAt, ExpiresAt time.Time
	// Strong is false between the password and the second factor.
	Strong bool
}

// AddSession stores a session.
func (s *Store) AddSession(ctx context.Context, x Session) error {
	return s.exec(ctx, "INSERT INTO sessions (hash, created_at, expires_at, strong) VALUES (?, ?, ?, ?)",
		x.Hash, stamp(x.CreatedAt), stamp(x.ExpiresAt), number(x.Strong))
}

// Session returns a session that has not ended.
func (s *Store) Session(ctx context.Context, hash string, now time.Time) (Session, error) {
	return one(ctx, s, func(r scanner) (Session, error) {
		var x Session
		var created, expires, strong int64
		err := r.Scan(&x.Hash, &created, &expires, &strong)
		x.CreatedAt, x.ExpiresAt, x.Strong = moment(created), moment(expires), strong != 0
		return x, err
	}, "SELECT hash, created_at, expires_at, strong FROM sessions WHERE hash = ? AND expires_at > ?", hash, stamp(now))
}

// DeleteSession signs one browser out.
func (s *Store) DeleteSession(ctx context.Context, hash string) error {
	return s.exec(ctx, "DELETE FROM sessions WHERE hash = ?", hash)
}

// DeleteSessions signs everybody out but the session with this hash.
func (s *Store) DeleteSessions(ctx context.Context, except string) error {
	return s.exec(ctx, "DELETE FROM sessions WHERE hash <> ?", except)
}

// Passkey is a WebAuthn credential of the administrator.
type Passkey struct {
	ID, Name  string
	CreatedAt time.Time
	Secrets   json.RawMessage
}

// Passkeys returns all passkeys, oldest first.
func (s *Store) Passkeys(ctx context.Context) ([]Passkey, error) {
	return list(ctx, s, func(r scanner) (Passkey, error) {
		var p Passkey
		var created int64
		var sealed string
		if err := r.Scan(&p.ID, &p.Name, &created, &sealed); err != nil {
			return p, err
		}
		p.CreatedAt = moment(created)
		return p, s.box.Open("passkeys/"+p.ID, sealed, &p.Secrets)
	}, "SELECT id, name, created_at, secrets FROM passkeys ORDER BY created_at, id")
}

// SavePasskey creates or changes a passkey.
func (s *Store) SavePasskey(ctx context.Context, p Passkey) error {
	sealed, err := s.box.Seal("passkeys/"+p.ID, p.Secrets)
	if err != nil {
		return err
	}
	return s.exec(ctx, `INSERT INTO passkeys (id, name, created_at, secrets) VALUES (?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET name = excluded.name, secrets = excluded.secrets`, p.ID, p.Name, stamp(p.CreatedAt), sealed)
}

// DeletePasskey removes one passkey.
func (s *Store) DeletePasskey(ctx context.Context, id string) error {
	return s.change(ctx, "DELETE FROM passkeys WHERE id = ?", id)
}

// DeletePasskeys removes all passkeys.
func (s *Store) DeletePasskeys(ctx context.Context) error { return s.exec(ctx, "DELETE FROM passkeys") }

// Token gives a program limited access to the API.
type Token struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Scope     string    `json:"scope"`
	CreatedAt time.Time `json:"createdAt"`
}

func readToken(r scanner) (Token, error) {
	var t Token
	var created int64
	err := r.Scan(&t.ID, &t.Name, &t.Scope, &created)
	t.CreatedAt = moment(created)
	return t, err
}

// Tokens returns all API tokens.
func (s *Store) Tokens(ctx context.Context) ([]Token, error) {
	return list(ctx, s, readToken, "SELECT id, name, scope, created_at FROM tokens ORDER BY created_at, id")
}

// TokenByHash finds a token by the hash of its text.
func (s *Store) TokenByHash(ctx context.Context, hash string) (Token, error) {
	return one(ctx, s, readToken, "SELECT id, name, scope, created_at FROM tokens WHERE hash = ?", hash)
}

// AddToken stores a token by its hash.
func (s *Store) AddToken(ctx context.Context, t Token, hash string) error {
	return s.exec(ctx, "INSERT INTO tokens (id, name, hash, scope, created_at) VALUES (?, ?, ?, ?, ?)", t.ID, t.Name, hash, t.Scope, stamp(t.CreatedAt))
}

// DeleteToken removes a token.
func (s *Store) DeleteToken(ctx context.Context, id string) error {
	return s.change(ctx, "DELETE FROM tokens WHERE id = ?", id)
}

// AuditEntry is one action of an administrator.
type AuditEntry struct {
	At      time.Time `json:"at"`
	Actor   string    `json:"actor"`
	Action  string    `json:"action"`
	Subject string    `json:"subject"`
}

const auditKept = 180 * 24 * time.Hour

// Audit notes an action and forgets old ones.
func (s *Store) Audit(ctx context.Context, e AuditEntry) error {
	if err := s.exec(ctx, "DELETE FROM audit WHERE at < ?", stamp(e.At.Add(-auditKept))); err != nil {
		return err
	}
	return s.exec(ctx, "INSERT INTO audit (at, actor, action, subject) VALUES (?, ?, ?, ?)", stamp(e.At), e.Actor, e.Action, e.Subject)
}

// AuditLog returns the newest actions.
func (s *Store) AuditLog(ctx context.Context, limit int) ([]AuditEntry, error) {
	return list(ctx, s, func(r scanner) (AuditEntry, error) {
		var e AuditEntry
		var at int64
		err := r.Scan(&at, &e.Actor, &e.Action, &e.Subject)
		e.At = moment(at)
		return e, err
	}, "SELECT at, actor, action, subject FROM audit ORDER BY at DESC LIMIT ?", limit)
}

// Sample is the state of one path at one moment.
type Sample struct {
	EdgeID string    `json:"edgeId"`
	Path   string    `json:"path"`
	At     time.Time `json:"at"`
	Alive  bool      `json:"alive"`
	Active bool      `json:"active"`
	RTT    int64     `json:"rtt"`
	Loss   int64     `json:"loss"`
	Cause  string    `json:"cause"`
}

const samplesKept = 7 * 24 * time.Hour

// AddSample stores a measurement and forgets old ones.
func (s *Store) AddSample(ctx context.Context, x Sample) error {
	if err := s.exec(ctx, "DELETE FROM samples WHERE at < ?", stamp(x.At.Add(-samplesKept))); err != nil {
		return err
	}
	return s.exec(ctx, "INSERT INTO samples (edge_id, path, at, alive, active, rtt_ms, loss, cause) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
		x.EdgeID, x.Path, stamp(x.At), number(x.Alive), number(x.Active), x.RTT, x.Loss, x.Cause)
}

// Samples returns the measurements since a moment, oldest first.
func (s *Store) Samples(ctx context.Context, since time.Time) ([]Sample, error) {
	return list(ctx, s, func(r scanner) (Sample, error) {
		var x Sample
		var at, alive, active int64
		err := r.Scan(&x.EdgeID, &x.Path, &at, &alive, &active, &x.RTT, &x.Loss, &x.Cause)
		x.At, x.Alive, x.Active = moment(at), alive != 0, active != 0
		return x, err
	}, "SELECT edge_id, path, at, alive, active, rtt_ms, loss, cause FROM samples WHERE at >= ? ORDER BY at", stamp(since))
}
