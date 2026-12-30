package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"sync"
	"time"
)

// limiter slows down guessing. It knows addresses only as salted hashes, in
// memory, and forgets them after the window.
type limiter struct {
	mu     sync.Mutex
	salt   [32]byte
	window time.Duration
	each   int
	all    int
	fails  map[[32]byte][]time.Time
	total  []time.Time
}

func newLimiter(window time.Duration, each, all int) *limiter {
	l := &limiter{window: window, each: each, all: all, fails: map[[32]byte][]time.Time{}}
	rand.Read(l.salt[:])
	return l
}

func (l *limiter) key(address string) [32]byte { return sha256.Sum256(append(l.salt[:], address...)) }

// allowed reports whether the address may try again now.
func (l *limiter) allowed(address string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for k, list := range l.fails {
		if list = recent(list, now.Add(-l.window)); len(list) == 0 {
			delete(l.fails, k)
		} else {
			l.fails[k] = list
		}
	}
	l.total = recent(l.total, now.Add(-l.window))
	return len(l.fails[l.key(address)]) < l.each && len(l.total) < l.all
}

func (l *limiter) failed(address string, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	k := l.key(address)
	l.fails[k] = append(l.fails[k], now)
	l.total = append(l.total, now)
}

func recent(list []time.Time, since time.Time) []time.Time {
	for len(list) > 0 && list[0].Before(since) {
		list = list[1:]
	}
	return list
}
