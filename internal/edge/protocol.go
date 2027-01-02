// Package edge joins a server in Iran with a server abroad. The exit part
// hands out invitations and tells edges what to do; the edge part proves an
// invitation and follows the instructions.
package edge

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net"
	"net/netip"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/certs"
	"github.com/kazempour-dev/rozaneh/internal/core"
	"github.com/kazempour-dev/rozaneh/internal/release"
)

// Invitation is what the edge gets together with the program.
type Invitation struct {
	// Number names an offline invitation in the reply code.
	Number uint32 `json:"number"`
	// Exits are the addresses of the control server.
	Exits []string `json:"exits"`
	// Certificate and Name identify the control server.
	Certificate string `json:"certificate"`
	Name        string `json:"name"`
	// Secret is set in offline invitations. It is worth nothing after its first use.
	Secret string `json:"secret,omitempty"`
	// Source is the mirror that signs new versions, when the exit has one of its own.
	Source release.Source `json:"source,omitzero"`
}

// The requests between edge and exit. The edge always asks.
type (
	pairRequest struct {
		Proof []byte `json:"proof"`
		// Listen is where the exit can call the edge, for example after the exit has moved.
		Listen uint16 `json:"listen"`
	}
	pairAnswer struct {
		Proof []byte `json:"proof"`
	}
	syncRequest struct {
		// Revision is what the edge has applied.
		Revision string          `json:"revision"`
		Report   core.EdgeReport `json:"report"`
		// Received is the last order that the edge has taken.
		Received string `json:"received,omitempty"`
	}
	syncAnswer struct {
		Revision string           `json:"revision"`
		Config   *core.EdgeConfig `json:"config,omitempty"`
		Order    *Order           `json:"order,omitempty"`
	}
)

const (
	pathPair = "/v1/pair"
	pathSync = "/v1/sync"
	// holdTime is how long the exit waits for a change before it answers.
	holdTime = 15 * time.Second
	// holdBusy is the same while the panel shows how something goes on.
	holdBusy    = 3 * time.Second
	requestTime = 40 * time.Second
	maxBody     = 4 << 20
)

// Errors that both sides explain in words.
var (
	ErrCode    = errors.New("the code is wrong, used or too old")
	ErrProof   = errors.New("the other server could not prove that it knows the code")
	ErrNoReply = errors.New("the server abroad could not be reached")
)

// proof shows that a side knows the code, and ties it to both certificates, so
// that nobody in the middle can pass it on.
func proof(side, code string, edge, exit []byte) []byte {
	h := hmac.New(sha256.New, []byte(code))
	for _, part := range [][]byte{[]byte(side), edge, exit} {
		var size [4]byte
		binary.BigEndian.PutUint32(size[:], uint32(len(part)))
		h.Write(size[:])
		h.Write(part)
	}
	return h.Sum(nil)
}

// replyProof covers everything in a reply code.
func replyProof(secret string, number uint32, address netip.AddrPort, key [32]byte) [8]byte {
	var n [4]byte
	binary.BigEndian.PutUint32(n[:], number)
	return [8]byte(proof("reply "+address.String(), secret, key[:], n[:]))
}

// dialTLS turns a connection to the exit into one that only the two servers can read.
func dialTLS(ctx context.Context, conn net.Conn, self certs.Pair, peer, name string) (net.Conn, error) {
	own, err := self.TLS()
	if err != nil {
		return nil, err
	}
	return handshake(ctx, tls.Client(conn, &tls.Config{
		Certificates: []tls.Certificate{own}, RootCAs: certs.Pool(peer), ServerName: name,
		MinVersion: tls.VersionTLS13, NextProtos: []string{"http/1.1"},
	}))
}

func handshake(ctx context.Context, conn *tls.Conn) (net.Conn, error) {
	_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
	if err := conn.HandshakeContext(ctx); err != nil {
		conn.Close()
		return nil, err
	}
	return conn, conn.SetDeadline(time.Time{})
}

func revisionOf(c core.EdgeConfig) (string, error) {
	data, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	const hex = "0123456789abcdef"
	text := make([]byte, 0, 32)
	for _, b := range sum[:16] {
		text = append(text, hex[b>>4], hex[b&15])
	}
	return string(text), nil
}
