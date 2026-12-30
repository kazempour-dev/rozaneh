package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"slices"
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

// begin counts an attempt before it is checked, so that many attempts at the
// same moment cannot pass together. It returns false when there were too many.
func (l *limiter) begin(address string, now time.Time) bool {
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
	k := l.key(address)
	if len(l.fails[k]) >= l.each || len(l.total) >= l.all {
		return false
	}
	l.fails[k] = append(l.fails[k], now)
	l.total = append(l.total, now)
	return true
}

// forgive takes back an attempt that was not a wrong guess.
func (l *limiter) forgive(address string, began time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	k := l.key(address)
	l.fails[k] = without(l.fails[k], began)
	l.total = without(l.total, began)
}

func without(list []time.Time, moment time.Time) []time.Time {
	if i := slices.IndexFunc(list, moment.Equal); i >= 0 {
		return slices.Delete(slices.Clone(list), i, i+1)
	}
	return list
}

func recent(list []time.Time, since time.Time) []time.Time {
	for len(list) > 0 && list[0].Before(since) {
		list = list[1:]
	}
	return list
}
