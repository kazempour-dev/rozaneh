// Package mtprototest plays the Telegram app and a data centre of Telegram, as
// far as a proxy sees them, so that tests need neither.
package mtprototest

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"slices"
	"time"
)

const (
	frameSize                       = 64
	keyOffset, ivOffset             = 8, 40
	kindOffset, centreOffset        = 56, 60
	helloRandom, randomSize         = 11, 32
	recordHello, recordData         = 0x16, 0x17
	recordChange                    = 0x14
	secretPrefix                    = 0xee
	secretSize                      = 16
	maxRecord                       = 16 << 10
	handshakeTime                   = 30 * time.Second
	secureKind               uint32 = 0xdddddddd
)

// ErrNotProxy is returned when the other side does not prove that it knows the secret.
var ErrNotProxy = errors.New("this is not the proxy")

// Link is what a person gets for the Telegram app.
type Link struct {
	Address string
	Key     []byte
	Site    string
}

// ParseLink reads a tg://proxy link.
func ParseLink(text string) (Link, error) {
	u, err := url.Parse(text)
	if err != nil {
		return Link{}, err
	}
	q := u.Query()
	raw, err := hex.DecodeString(q.Get("secret"))
	if err != nil || u.Scheme != "tg" || u.Host != "proxy" || len(raw) <= 1+secretSize || raw[0] != secretPrefix {
		return Link{}, fmt.Errorf("%q is no link of a proxy with a borrowed site", text)
	}
	return Link{net.JoinHostPort(q.Get("server"), q.Get("port")), raw[1 : 1+secretSize], string(raw[1+secretSize:])}, nil
}

// Dial connects through the proxy to a data centre, as the app does.
func (l Link) Dial(ctx context.Context, centre int16) (net.Conn, error) {
	conn, err := (&net.Dialer{Timeout: handshakeTime}).DialContext(ctx, "tcp", l.Address)
	if err != nil {
		return nil, err
	}
	tunnel, err := l.Greet(conn, centre, time.Now())
	if err != nil {
		conn.Close()
		return nil, err
	}
	return tunnel, nil
}

// Greet does the handshake of the app. The time is that of its clock.
func (l Link) Greet(conn net.Conn, centre int16, now time.Time) (net.Conn, error) {
	_ = conn.SetDeadline(time.Now().Add(handshakeTime))
	hello, err := l.Hello(now)
	if err != nil {
		return nil, err
	}
	if err := l.Ask(conn, hello); err != nil {
		return nil, err
	}
	if _, err := conn.Write([]byte{recordChange, 3, 3, 0, 1, 1}); err != nil {
		return nil, err
	}
	frame := make([]byte, frameSize)
	rand.Read(frame)
	binary.LittleEndian.PutUint32(frame[kindOffset:], secureKind)
	binary.LittleEndian.PutUint16(frame[centreOffset:], uint16(centre))
	send, receive := streams(frame, l.Key)
	plain := slices.Clone(frame)
	send.XORKeyStream(frame, frame)
	copy(frame[:kindOffset], plain)
	records := &recordConn{Conn: conn}
	if _, err := records.Write(frame); err != nil {
		return nil, err
	}
	_ = conn.SetDeadline(time.Time{})
	return &cipherConn{records, send, receive}, nil
}

// Ask sends the first message, and checks that the answer comes from somebody who knows the secret.
func (l Link) Ask(conn net.Conn, hello []byte) error {
	if _, err := conn.Write(hello); err != nil {
		return err
	}
	var answer []byte
	for _, kind := range []byte{recordHello, recordChange, recordData} {
		record, err := readRecord(conn)
		if err != nil {
			return err
		}
		if record[0] != kind {
			return ErrNotProxy
		}
		answer = append(answer, record...)
	}
	proof := slices.Clone(answer[helloRandom : helloRandom+randomSize])
	clear(answer[helloRandom : helloRandom+randomSize])
	mac := hmac.New(sha256.New, l.Key)
	mac.Write(hello[helloRandom : helloRandom+randomSize])
	mac.Write(answer)
	if !hmac.Equal(mac.Sum(nil), proof) {
		return ErrNotProxy
	}
	return nil
}

// Hello makes the first message, which proves that the app knows the secret.
func (l Link) Hello(now time.Time) ([]byte, error) {
	recorder := &recorder{}
	_ = tls.Client(recorder, &tls.Config{ServerName: l.Site, MinVersion: tls.VersionTLS12}).HandshakeContext(context.Background())
	hello := recorder.written.Bytes()
	if len(hello) < helloRandom+randomSize {
		return nil, errors.New("no ClientHello")
	}
	random := hello[helloRandom : helloRandom+randomSize]
	clear(random)
	mac := hmac.New(sha256.New, l.Key)
	mac.Write(hello)
	copy(random, mac.Sum(nil))
	last := random[randomSize-4:]
	binary.LittleEndian.PutUint32(last, binary.LittleEndian.Uint32(last)^uint32(now.Unix()))
	return hello, nil
}

// ServeCentre plays a data centre: it sends everything back, with the number of the asked centre in front.
func ServeCentre(conn net.Conn) error {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(handshakeTime))
	frame := make([]byte, frameSize)
	if _, err := io.ReadFull(conn, frame); err != nil {
		return err
	}
	receive, send := streams(frame, nil)
	receive.XORKeyStream(frame, frame)
	if binary.LittleEndian.Uint32(frame[kindOffset:]) != secureKind {
		return errors.New("unknown transport")
	}
	_ = conn.SetDeadline(time.Time{})
	plain := &cipherConn{conn, send, receive}
	if _, err := plain.Write(frame[centreOffset : centreOffset+2]); err != nil {
		return err
	}
	_, err := io.Copy(plain, plain)
	return err
}

// streams derives both ciphers from the first frame: one for what its sender
// sends, and one for the answers, whose key is the same bytes backwards.
func streams(frame, secret []byte) (forth, back cipher.Stream) {
	derive := func(bytes []byte) cipher.Stream {
		key := bytes[:ivOffset-keyOffset]
		if len(secret) > 0 {
			sum := sha256.Sum256(append(slices.Clone(key), secret...))
			key = sum[:]
		}
		block, err := aes.NewCipher(key)
		if err != nil {
			panic(err)
		}
		return cipher.NewCTR(block, bytes[ivOffset-keyOffset:])
	}
	secrets := slices.Clone(frame[keyOffset:kindOffset])
	forth = derive(secrets)
	slices.Reverse(secrets)
	return forth, derive(secrets)
}

type cipherConn struct {
	net.Conn
	send, receive cipher.Stream
}

func (c *cipherConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	c.receive.XORKeyStream(p[:n], p[:n])
	return n, err
}

func (c *cipherConn) Write(p []byte) (int, error) {
	hidden := make([]byte, len(p))
	c.send.XORKeyStream(hidden, p)
	return c.Conn.Write(hidden)
}

// recordConn carries bytes in records of TLS.
type recordConn struct {
	net.Conn
	rest []byte
}

func (c *recordConn) Read(p []byte) (int, error) {
	for len(c.rest) == 0 {
		record, err := readRecord(c.Conn)
		if err != nil {
			return 0, err
		}
		if record[0] == recordData {
			c.rest = record[5:]
		}
	}
	n := copy(p, c.rest)
	c.rest = c.rest[n:]
	return n, nil
}

func (c *recordConn) Write(p []byte) (int, error) {
	for part := range slices.Chunk(p, maxRecord) {
		if _, err := c.Conn.Write(append([]byte{recordData, 3, 3, byte(len(part) >> 8), byte(len(part))}, part...)); err != nil {
			return 0, err
		}
	}
	return len(p), nil
}

func readRecord(r io.Reader) ([]byte, error) {
	record := make([]byte, 5)
	if _, err := io.ReadFull(r, record); err != nil {
		return nil, err
	}
	record = append(record, make([]byte, binary.BigEndian.Uint16(record[3:]))...)
	_, err := io.ReadFull(r, record[5:])
	return record, err
}

// recorder keeps the first message of a handshake that leads nowhere.
type recorder struct {
	net.Conn
	written bytes.Buffer
}

func (r *recorder) Write(p []byte) (int, error)    { return r.written.Write(p) }
func (*recorder) Read([]byte) (int, error)         { return 0, io.EOF }
func (*recorder) Close() error                     { return nil }
func (*recorder) SetDeadline(time.Time) error      { return nil }
func (*recorder) SetReadDeadline(time.Time) error  { return nil }
func (*recorder) SetWriteDeadline(time.Time) error { return nil }
