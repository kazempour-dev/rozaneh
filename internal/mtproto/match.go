package mtproto

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"io"
	"net"
	"sync/atomic"
	"time"
)

// The first message of an app looks like the ClientHello of a browser. Its
// random field proves the secret and holds the time in its last bytes.
const (
	recordHeader  = 5
	recordType    = 0x16
	maxRecord     = 16 << 10
	randomOffset  = 11
	randomSize    = 32
	timestampSize = 4
)

// readHello reads the first TLS record. It returns what it got even if that is something else.
func readHello(r io.Reader) []byte {
	hello := make([]byte, recordHeader)
	n, err := io.ReadFull(r, hello[:1])
	if err != nil || hello[0] != recordType {
		return hello[:n]
	}
	if n, err = io.ReadFull(r, hello[1:]); err != nil {
		return hello[:1+n]
	}
	size := int(binary.BigEndian.Uint16(hello[3:]))
	if size > maxRecord {
		return hello
	}
	hello = append(hello, make([]byte, size)...)
	n, _ = io.ReadFull(r, hello[recordHeader:])
	return hello[:recordHeader+n]
}

// proves reports whether the ClientHello was made with the secret.
func proves(hello []byte, key [SecretSize]byte) bool {
	if len(hello) < randomOffset+randomSize {
		return false
	}
	mac := hmac.New(sha256.New, key[:])
	mac.Write(hello[:randomOffset])
	mac.Write(make([]byte, randomSize))
	mac.Write(hello[randomOffset+randomSize:])
	const proof = randomSize - timestampSize
	return subtle.ConstantTimeCompare(mac.Sum(nil)[:proof], hello[randomOffset:randomOffset+proof]) == 1
}

// counted gives back what was read already, and counts the traffic of a user.
type counted struct {
	*net.TCPConn
	first    []byte
	up, down *atomic.Int64
	active   atomic.Int64
}

func (c *counted) Read(p []byte) (n int, err error) {
	if len(c.first) > 0 {
		n = copy(p, c.first)
		c.first = c.first[n:]
	} else {
		n, err = c.TCPConn.Read(p)
	}
	c.up.Add(int64(n))
	if n > 0 {
		c.active.Store(time.Now().Unix())
	}
	return n, err
}

func (c *counted) Write(p []byte) (int, error) {
	n, err := c.TCPConn.Write(p)
	c.down.Add(int64(n))
	return n, err
}
