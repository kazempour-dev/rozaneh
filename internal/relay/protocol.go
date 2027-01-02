// Package relay carries connections between an edge and an exit. The edge side
// chooses a path for every new connection; the exit side, called ingress,
// leads it to the right service. Neither side can read what it carries.
//
// A connection starts with a header: version, token of the edge, number of the
// service and, since version 2, the device. The ingress answers with one byte. A path counts as working only
// after this byte has arrived.
package relay

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/score"
)

// Numbers of the built-in services. Those of users start at FirstService.
const (
	ServiceControl uint16 = 0
	ServiceProbe   uint16 = 1
	ServiceSpeed   uint16 = 2
	FirstService   uint16 = 16
)

const (
	// versionPlain has no device. Exits before 0.1.2 know only this one.
	versionPlain  = 1
	versionDevice = 2
	tokenSize     = 16
	ackOK         = 1
	ackDenied     = 2
	// maxFrame is the largest UDP packet inside a stream.
	maxFrame = 65535
	// Probes vary in size, so that they are no fingerprint.
	minProbe, maxProbe = 200, 4000
)

// ErrDenied is returned when the exit does not accept the edge or the service.
var ErrDenied = errors.New("the exit refused the connection")

// Token proves to the ingress which edge is speaking.
type Token [tokenSize]byte

// NewToken returns a random token.
func NewToken() Token {
	var t Token
	rand.Read(t[:])
	return t
}

// MarshalText writes the token in hexadecimal.
func (t Token) MarshalText() ([]byte, error) { return []byte(hex.EncodeToString(t[:])), nil }

// UnmarshalText reads a token in hexadecimal.
func (t *Token) UnmarshalText(text []byte) error {
	raw, err := hex.DecodeString(string(text))
	if err != nil || len(raw) != tokenSize {
		return errors.New("invalid token")
	}
	*t = Token(raw)
	return nil
}

// Dial opens a connection to a service of the exit through a tunnel entry.
func Dial(ctx context.Context, entry netip.AddrPort, token Token, service uint16, device Device) (net.Conn, error) {
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", entry.String())
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Unix(1, 0)) })
	err = greet(conn, token, service, device)
	if !stop() && err == nil {
		err = ctx.Err()
	}
	if err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}

func greet(conn net.Conn, token Token, service uint16, device Device) error {
	message := append([]byte{versionPlain}, token[:]...)
	message = binary.BigEndian.AppendUint16(message, service)
	if device != (Device{}) {
		message[0] = versionDevice
		message = append(message, device[:]...)
	}
	if _, err := conn.Write(message); err != nil {
		return err
	}
	var ack [1]byte
	if _, err := io.ReadFull(conn, ack[:]); err != nil {
		return err
	}
	if ack[0] != ackOK {
		return ErrDenied
	}
	return nil
}

type header struct {
	token   Token
	service uint16
	device  Device
}

func readHeader(r io.Reader) (header, error) {
	var raw [1 + tokenSize + 2]byte
	if _, err := io.ReadFull(r, raw[:]); err != nil {
		return header{}, err
	}
	h := header{token: Token(raw[1 : 1+tokenSize]), service: binary.BigEndian.Uint16(raw[1+tokenSize:])}
	switch raw[0] {
	case versionPlain:
		return h, nil
	case versionDevice:
		_, err := io.ReadFull(r, h.device[:])
		return h, err
	}
	return header{}, fmt.Errorf("unknown version %d", raw[0])
}

// Probe sends random data to the exit and back, and measures one round trip.
func Probe(ctx context.Context, entry netip.AddrPort, token Token) (score.Sample, error) {
	conn, err := Dial(ctx, entry, token, ServiceProbe, Device{})
	if err != nil {
		return score.Sample{}, err
	}
	defer conn.Close()
	defer context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Unix(1, 0)) })()

	up, down := randomSize(), randomSize()
	message := binary.BigEndian.AppendUint16(nil, up)
	message = binary.BigEndian.AppendUint16(message, down)
	body := make([]byte, up)
	rand.Read(body)
	start := time.Now()
	if _, err := conn.Write(append(message, body...)); err != nil {
		return score.Sample{}, err
	}
	echo := make([]byte, 8)
	if _, err := io.ReadFull(conn, echo); err != nil {
		return score.Sample{}, err
	}
	rtt := time.Since(start)
	if string(echo) != string(body[:8]) {
		return score.Sample{}, errors.New("the path changed the data")
	}
	if _, err := io.CopyN(io.Discard, conn, int64(down)); err != nil {
		return score.Sample{}, err
	}
	return score.Sample{OK: true, RTT: rtt}, nil
}

func randomSize() uint16 {
	var b [2]byte
	rand.Read(b[:])
	return minProbe + binary.BigEndian.Uint16(b[:])%(maxProbe-minProbe)
}

func answerProbe(conn net.Conn) error {
	var sizes [4]byte
	if _, err := io.ReadFull(conn, sizes[:]); err != nil {
		return err
	}
	up, down := binary.BigEndian.Uint16(sizes[:]), binary.BigEndian.Uint16(sizes[2:])
	if up < 8 || up > maxProbe || down > maxProbe {
		return errors.New("invalid probe")
	}
	body := make([]byte, up)
	if _, err := io.ReadFull(conn, body); err != nil {
		return err
	}
	answer := make([]byte, down)
	rand.Read(answer)
	_, err := conn.Write(append(body[:8:8], answer...))
	return err
}

func writeFrame(w io.Writer, packet []byte) error {
	frame := binary.BigEndian.AppendUint16(make([]byte, 0, 2+len(packet)), uint16(len(packet)))
	_, err := w.Write(append(frame, packet...))
	return err
}

func readFrame(r io.Reader, buffer []byte) (int, error) {
	var size [2]byte
	if _, err := io.ReadFull(r, size[:]); err != nil {
		return 0, err
	}
	n := int(binary.BigEndian.Uint16(size[:]))
	return io.ReadFull(r, buffer[:n])
}
