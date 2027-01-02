package relay

import (
	"testing"

	"github.com/kazempour-dev/rozaneh/internal/score"
)

func TestTestMeasuresEveryPath(t *testing.T) {
	token := NewToken()
	entry, _ := ingress(t, &IngressConfig{Tokens: []Token{token}})
	gone, stop := ingress(t, &IngressConfig{})
	stop()
	r := New()
	config := Config{Token: token, Weights: score.DefaultWeights, Paths: []Path{{Name: "good", Entry: entry}, {Name: "dead", Entry: gone}, {Name: "slow", Entry: entry, LastResort: true}}}
	if err := r.Apply(t.Context(), config); err != nil {
		t.Fatal(err)
	}
	var results []Result
	r.Test(t.Context(), func(x Result) { results = append(results, x) })
	if len(results) != 3 {
		t.Fatalf("%d results", len(results))
	}
	for _, x := range []Result{results[0], results[2]} {
		if !x.Quality.Alive || x.Quality.Loss != 0 || x.Quality.RTT <= 0 || x.Down <= 0 || x.Up <= 0 {
			t.Errorf("a good path: %+v", x)
		}
	}
	if x := results[1]; x.Name != "dead" || x.Quality.Alive || x.Quality.Loss != 100 || x.Down != 0 || x.Up != 0 {
		t.Errorf("a dead path: %+v", x)
	}
}

func TestSpeedHasLimits(t *testing.T) {
	token := NewToken()
	entry, _ := ingress(t, &IngressConfig{Tokens: []Token{token}})
	if _, err := Speed(t.Context(), entry, token, directionDown, maxTest+1, probeTime); err == nil {
		t.Error("a test of any size was accepted")
	}
	if _, err := Speed(t.Context(), entry, NewToken(), directionDown, testSlow, probeTime); err == nil {
		t.Error("a stranger could start a test")
	}
}
