// Package score rates the paths between two servers, decides when to switch,
// and estimates why a path fails. It works on measurements and has no I/O.
package score

import (
	"math"
	"time"
)

// Sample is one probe that moved real data, or failed to.
type Sample struct {
	OK  bool
	RTT time.Duration
}

// Weights configure the score: mean RTT + Jitter x jitter + Loss x loss percent.
type Weights struct {
	Jitter float64 `json:"jitter"`
	Loss   float64 `json:"loss"`
	// Better is the share by which another path must win, such as 0.15.
	Better float64 `json:"better"`
	// Rounds is how many times in a row it must win.
	Rounds int `json:"rounds"`
}

// DefaultWeights are the values of the design.
var DefaultWeights = Weights{Jitter: 2, Loss: 20, Better: 0.15, Rounds: 3}

const (
	window = 20
	// deadAfter failures in a row mean that a path is dead.
	deadAfter = 2
	// weakLoss is the loss, in percent, from which a path counts as weak.
	weakLoss = 10
)

// Quality sums up the recent samples of a path.
type Quality struct {
	RTT    time.Duration `json:"rtt"`
	Jitter time.Duration `json:"jitter"`
	Loss   float64       `json:"loss"`
	Alive  bool          `json:"alive"`
	Weak   bool          `json:"weak"`
	Known  bool          `json:"known"`
	// Score is not part of the JSON form: a dead path has an infinite one.
	Score float64 `json:"-"`
}

// Path collects the samples of one path.
type Path struct {
	samples []Sample
	fails   int
}

// Add records a sample and forgets the oldest.
func (p *Path) Add(s Sample) {
	if s.OK {
		p.fails = 0
	} else {
		p.fails++
	}
	p.samples = append(p.samples, s)
	if len(p.samples) > window {
		p.samples = p.samples[1:]
	}
}

// Kill marks the path as dead at once, after a real connection failed on it.
func (p *Path) Kill() { p.fails = max(p.fails, deadAfter) }

// Quality rates the path.
func (p *Path) Quality(w Weights) Quality {
	q := Quality{Known: len(p.samples) > 0, Score: math.Inf(1)}
	var sum, jitter float64
	var previous time.Duration
	good := 0
	for _, s := range p.samples {
		if !s.OK {
			continue
		}
		if good > 0 {
			jitter += math.Abs(float64(s.RTT - previous))
		}
		previous = s.RTT
		sum += float64(s.RTT)
		good++
	}
	if q.Known {
		q.Loss = 100 * float64(len(p.samples)-good) / float64(len(p.samples))
	}
	q.Alive = good > 0 && p.fails < deadAfter
	q.Weak = q.Alive && q.Loss >= weakLoss
	if good == 0 {
		return q
	}
	q.RTT = time.Duration(sum / float64(good))
	if good > 1 {
		q.Jitter = time.Duration(jitter / float64(good-1))
	}
	if q.Alive {
		q.Score = milliseconds(q.RTT) + w.Jitter*milliseconds(q.Jitter) + w.Loss*q.Loss
	}
	return q
}

func milliseconds(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }

const (
	// typical is the size of a page with pictures. Opening it takes some round trips first.
	typical    = 1 << 20
	roundTrips = 4
)

// Cost estimates the seconds that a typical page needs over a tested path. Loss
// counts more than its share, because every lost packet makes the others wait.
func Cost(q Quality, bytesPerSecond int64) float64 {
	if !q.Alive || bytesPerSecond <= 0 {
		return math.Inf(1)
	}
	return (roundTrips*q.RTT.Seconds() + typical/float64(bytesPerSecond)) * (1 + q.Loss/10)
}

// Candidate is a path that the chooser can pick.
type Candidate struct {
	Name    string
	Quality Quality
	// LastResort paths, such as DNS, carry traffic only when nothing else is alive.
	LastResort bool
	// Rank is the order that the owner wants. The lowest living one wins, whatever its score is.
	Rank int
}

func (c Candidate) betterThan(d Candidate) bool {
	if c.LastResort != d.LastResort {
		return d.LastResort
	}
	if c.Rank != d.Rank {
		return c.Rank < d.Rank
	}
	return c.Quality.Score < d.Quality.Score
}

// Chooser remembers the active path and who has been beating it.
type Chooser struct {
	Weights    Weights
	active     string
	challenger string
	wins       int
}

// Active returns the name of the path for new connections, or "" without any.
func (c *Chooser) Active() string { return c.active }

// Update takes one round of measurements and returns the active path.
func (c *Chooser) Update(paths []Candidate) string {
	best, current := pick(paths), find(paths, c.active)
	switch {
	case best == nil:
		c.set("")
	case current == nil || !current.Quality.Alive || (current.LastResort && !best.LastResort):
		c.set(best.Name)
	case best.Name == c.active || (best.Rank == current.Rank && best.Quality.Score > current.Quality.Score*(1-c.Weights.Better)):
		c.challenger, c.wins = "", 0
	case best.Name != c.challenger:
		c.challenger, c.wins = best.Name, 1
	default:
		c.wins++
	}
	if c.challenger != "" && c.wins >= c.Weights.Rounds {
		c.set(c.challenger)
	}
	return c.active
}

func (c *Chooser) set(name string) { c.active, c.challenger, c.wins = name, "", 0 }

func pick(paths []Candidate) *Candidate {
	var best *Candidate
	for i := range paths {
		p := &paths[i]
		if !p.Quality.Alive {
			continue
		}
		if best == nil || p.betterThan(*best) {
			best = p
		}
	}
	return best
}

func find(paths []Candidate, name string) *Candidate {
	for i := range paths {
		if paths[i].Name == name {
			return &paths[i]
		}
	}
	return nil
}
