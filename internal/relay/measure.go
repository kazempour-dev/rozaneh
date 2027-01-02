package relay

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/netip"
	"slices"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/score"
)

// Result is what a test has found out about one path.
type Result struct {
	Name    string        `json:"name"`
	Quality score.Quality `json:"quality"`
	// Down and Up are in bytes per second, seen from the edge.
	Down int64 `json:"down"`
	Up   int64 `json:"up"`
}

const (
	testProbes, testProbesSlow = 10, 3
	// A test ends after its bytes or its time, whatever comes first. So a slow path costs little traffic, and a fast one little time.
	testTime              = 5 * time.Second
	testDown, testUp      = 10 << 20, 5 << 20
	testSlow              = 32 << 10
	maxTest               = 16 << 20
	directionDown    byte = 1
	directionUp      byte = 2
)

// Test measures all paths, one after another so that none disturbs the next.
// It tells every finished result at once.
func (r *Relay) Test(ctx context.Context, tell func(Result)) {
	r.mu.Lock()
	paths, token, weights := slices.Clone(r.config.Paths), r.config.Token, r.config.Weights
	r.mu.Unlock()
	for _, p := range paths {
		if ctx.Err() != nil {
			return
		}
		tell(p.test(ctx, token, weights))
	}
}

func (p Path) test(ctx context.Context, token Token, weights score.Weights) Result {
	probes, limit, down, up := testProbes, probeTime, testDown, testUp
	if p.LastResort {
		probes, limit, down, up = testProbesSlow, openTimeSlow, testSlow, testSlow
	}
	var samples score.Path
	for i := range probes {
		attempt, cancel := context.WithTimeout(ctx, limit)
		sample, _ := Probe(attempt, p.Entry, token)
		cancel()
		samples.Add(sample)
		if q := samples.Quality(weights); i > 0 && q.Loss == 100 {
			return Result{Name: p.Name, Quality: q}
		}
	}
	result := Result{Name: p.Name, Quality: samples.Quality(weights)}
	// A path that fails here still keeps its other numbers.
	result.Down, _ = Speed(ctx, p.Entry, token, directionDown, down, limit)
	result.Up, _ = Speed(ctx, p.Entry, token, directionUp, up, limit)
	return result
}

// Speed moves random data in one direction and returns the bytes per second.
func Speed(ctx context.Context, entry netip.AddrPort, token Token, direction byte, size int, open time.Duration) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*open+testTime)
	defer cancel()
	conn, err := Dial(ctx, entry, token, ServiceSpeed, Device{})
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	defer context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Unix(1, 0)) })()
	if _, err := conn.Write(binary.BigEndian.AppendUint32([]byte{direction}, uint32(size))); err != nil {
		return 0, err
	}
	if direction == directionDown {
		n, took := receive(conn, size)
		return perSecond(n, took)
	}
	// The other side stops reading when its time is over, so this may fail without harm.
	go func() { _, _ = io.CopyN(conn, rand.Reader, int64(size)) }()
	var answer [16]byte
	if _, err := io.ReadFull(conn, answer[:]); err != nil {
		return 0, err
	}
	return perSecond(int64(binary.BigEndian.Uint64(answer[:])), time.Duration(binary.BigEndian.Uint64(answer[8:])))
}

// receive counts what arrives until the size or the time is reached. The clock
// starts with the first bytes, unless they are all there is.
func receive(conn net.Conn, size int) (int64, time.Duration) {
	buffer := make([]byte, 64<<10)
	asked := time.Now()
	first, err := conn.Read(buffer)
	if err != nil {
		return 0, 0
	}
	if first >= size {
		return int64(first), time.Since(asked)
	}
	start := time.Now()
	_ = conn.SetReadDeadline(start.Add(testTime))
	n, _ := io.CopyBuffer(struct{ io.Writer }{io.Discard}, io.LimitReader(conn, int64(size-first)), buffer)
	return n, time.Since(start)
}

func perSecond(n int64, took time.Duration) (int64, error) {
	if n <= 0 || took <= 0 {
		return 0, errors.New("the path moved no data")
	}
	return int64(float64(n) / took.Seconds()), nil
}

func answerSpeed(conn net.Conn) error {
	var request [5]byte
	if _, err := io.ReadFull(conn, request[:]); err != nil {
		return err
	}
	size := binary.BigEndian.Uint32(request[1:])
	if size == 0 || size > maxTest {
		return errors.New("invalid test")
	}
	_ = conn.SetDeadline(time.Now().Add(greetTime + 2*testTime))
	switch request[0] {
	case directionDown:
		_, err := io.CopyN(conn, rand.Reader, int64(size))
		return err
	case directionUp:
		n, took := receive(conn, int(size))
		answer := binary.BigEndian.AppendUint64(nil, uint64(n))
		if _, err := conn.Write(binary.BigEndian.AppendUint64(answer, uint64(took))); err != nil {
			return err
		}
		// Closing with unread data would take the answer away again.
		_, err := io.Copy(io.Discard, conn)
		return err
	}
	return errors.New("unknown direction")
}
