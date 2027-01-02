package score

import (
	"math"
	"testing"
	"time"
)

func path(ms ...int) *Path {
	p := &Path{}
	for _, v := range ms {
		p.Add(Sample{OK: v > 0, RTT: time.Duration(v) * time.Millisecond})
	}
	return p
}

func TestScoreFormula(t *testing.T) {
	q := path(100, 120, 100, -1, 100).Quality(DefaultWeights)
	// Mean 105, jitter (20+20+0)/3, loss 20 percent.
	want := 105 + 2*40.0/3 + 20*20
	if math.Abs(q.Score-want) > 0.01 || !q.Alive || !q.Weak {
		t.Errorf("got %+v, want score %.2f", q, want)
	}
}

func TestAliveAndDead(t *testing.T) {
	if (&Path{}).Quality(DefaultWeights).Alive {
		t.Error("a path without samples is not alive")
	}
	if !path(50, -1).Quality(DefaultWeights).Alive {
		t.Error("one failure is not death")
	}
	if path(50, -1, -1).Quality(DefaultWeights).Alive {
		t.Error("two failures in a row are")
	}
	p := path(50, 50)
	p.Kill()
	if p.Quality(DefaultWeights).Alive {
		t.Error("a failed connection kills the path")
	}
	p.Add(Sample{OK: true, RTT: time.Millisecond})
	if !p.Quality(DefaultWeights).Alive {
		t.Error("a good probe revives it")
	}
}

func candidate(name string, p *Path) Candidate {
	return Candidate{Name: name, Quality: p.Quality(DefaultWeights), LastResort: name == "dns"}
}

func TestChooserSwitchesAfterThreeWins(t *testing.T) {
	c := Chooser{Weights: DefaultWeights}
	slow, fast, near := path(100, 100), path(50, 50), path(90, 90)
	if got := c.Update([]Candidate{candidate("a", slow)}); got != "a" {
		t.Fatalf("got %q", got)
	}
	for range 10 {
		if got := c.Update([]Candidate{candidate("a", slow), candidate("b", near)}); got != "a" {
			t.Fatal("ten percent better is not enough")
		}
	}
	for round, want := range []string{"a", "a", "b"} {
		if got := c.Update([]Candidate{candidate("a", slow), candidate("b", fast)}); got != want {
			t.Errorf("round %d: got %q, want %q", round, got, want)
		}
	}
}

func TestChooserNeedsWinsInARow(t *testing.T) {
	c := Chooser{Weights: DefaultWeights}
	slow, fast := candidate("a", path(100)), candidate("b", path(50))
	c.Update([]Candidate{slow})
	c.Update([]Candidate{slow, fast})
	c.Update([]Candidate{slow, fast})
	c.Update([]Candidate{slow, candidate("b", path(100))})
	if got := c.Update([]Candidate{slow, fast}); got != "a" {
		t.Errorf("a lost round starts the count again, got %q", got)
	}
}

func TestChooserLeavesDeadPathAtOnce(t *testing.T) {
	c := Chooser{Weights: DefaultWeights}
	c.Update([]Candidate{candidate("a", path(50)), candidate("b", path(500))})
	if got := c.Update([]Candidate{candidate("a", path(50, -1, -1)), candidate("b", path(500))}); got != "b" {
		t.Errorf("got %q", got)
	}
}

func TestLastResort(t *testing.T) {
	c := Chooser{Weights: DefaultWeights}
	dead, dns := candidate("a", path(-1, -1)), candidate("dns", path(10))
	if got := c.Update([]Candidate{dead, dns}); got != "dns" {
		t.Errorf("got %q", got)
	}
	if got := c.Update([]Candidate{candidate("a", path(900)), dns}); got != "a" {
		t.Errorf("any ordinary path is better than DNS, got %q", got)
	}
	if got := c.Update([]Candidate{dead}); got != "" {
		t.Errorf("got %q", got)
	}
}

func TestEstimate(t *testing.T) {
	dead, weak, good := path(-1, -1).Quality(DefaultWeights), path(9, -1, 9, 9).Quality(DefaultWeights), path(9).Quality(DefaultWeights)
	tests := map[string]struct {
		udp  bool
		q    Quality
		e    Evidence
		want Cause
	}{
		"fine":            {false, good, Evidence{}, CauseNone},
		"slowed":          {true, weak, Evidence{}, CauseSlowed},
		"udp blocked":     {true, dead, Evidence{TCPAlive: true, Connects: true}, CauseUDPBlocked},
		"address blocked": {false, dead, Evidence{OtherHosts: true}, CauseAddress},
		"nothing works":   {false, dead, Evidence{}, CauseNoRoute},
		"reset":           {false, dead, Evidence{Connects: true, Resets: true, OtherHosts: true}, CauseReset},
		"no data":         {false, dead, Evidence{Connects: true, OtherHosts: true}, CauseNoData},
		"never probed":    {false, Quality{}, Evidence{}, CauseUnspecified},
	}
	for name, tt := range tests {
		if got := Estimate(tt.udp, tt.q, tt.e); got != tt.want {
			t.Errorf("%s: got %q, want %q", name, got, tt.want)
		}
	}
}

func TestRank(t *testing.T) {
	fast, slow := Quality{Alive: true, Score: 10}, Quality{Alive: true, Score: 500}
	dead := Quality{Score: math.Inf(1)}
	c := Chooser{Weights: DefaultWeights}
	paths := func(first, second Quality) []Candidate {
		return []Candidate{{Name: "first", Quality: first, Rank: 0}, {Name: "second", Quality: second, Rank: 1}, {Name: "dns", Quality: fast, LastResort: true, Rank: 2}}
	}
	if got := c.Update(paths(slow, fast)); got != "first" {
		t.Fatalf("the order of the owner lost to speed: %s", got)
	}
	if got := c.Update(paths(dead, fast)); got != "second" {
		t.Fatalf("a dead path stays: %s", got)
	}
	for round := 1; round < DefaultWeights.Rounds; round++ {
		if got := c.Update(paths(slow, fast)); got != "second" {
			t.Fatalf("round %d: one good measurement is too little to go back to %s", round, got)
		}
	}
	if got := c.Update(paths(slow, fast)); got != "first" {
		t.Fatalf("the first path works again, but %s is used", got)
	}
}

func TestCost(t *testing.T) {
	good := Quality{Alive: true, RTT: 100 * time.Millisecond}
	far, lossy := good, good
	far.RTT, lossy.Loss = 400*time.Millisecond, 20
	best := Cost(good, 5<<20)
	for name, worse := range map[string]float64{
		"farther": Cost(far, 5<<20), "with loss": Cost(lossy, 5<<20), "slower": Cost(good, 1<<20), "dead": Cost(Quality{}, 5<<20), "without data": Cost(good, 0),
	} {
		if worse <= best {
			t.Errorf("a path that is %s costs %v, the good one %v", name, worse, best)
		}
	}
	if Cost(far, 50<<20) >= Cost(good, 100<<10) {
		t.Error("a very slow path wins because it is near")
	}
}
