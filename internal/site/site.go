// Package site is the ordinary website that strangers see. Its look and words
// follow from a seed, so that two servers do not show the same page.
package site

import (
	"crypto/sha256"
	_ "embed"
	"encoding/binary"
	"html/template"
	"math/rand/v2"
	"net/http"
	"strings"
)

//go:embed site.html
var page string

var layout = template.Must(template.New("site").Parse(page))

type content struct {
	Name, Colour, Background, Font, Title, Line string
	Posts                                       []post
	Year                                        int
	Missing                                     bool
}

type post struct{ Path, Title, Date, Text string }

var (
	first   = []string{"Alder", "Birch", "Cedar", "Harbour", "Juniper", "Lantern", "Maple", "Meadow", "North", "Orchard", "Pine", "Quarry", "River", "Stone", "Willow"}
	second  = []string{"Bakery", "Books", "Ceramics", "Garden Club", "Joinery", "Kitchen", "Letterpress", "Notes", "Pottery", "Studio", "Walks", "Workshop"}
	colours = []string{"#2f5d50", "#7a3b2e", "#34506b", "#5b4a7a", "#6b5a1e", "#3c6e47", "#8a4a5b"}
	grounds = []string{"#ffffff", "#faf8f4", "#f6f8f9", "#fbfaf7"}
	fonts   = []string{"Georgia, serif", "system-ui, sans-serif", "Palatino, 'Book Antiqua', serif", "Verdana, sans-serif"}
	lines   = []string{
		"Small things, made slowly.", "Open on weekdays, closed when it rains too hard.", "A quiet corner for people who like to make things.",
		"News from our small team.", "Made by hand since a long time ago.",
	}
	titles = []string{
		"What we did this month", "A new shelf for the window", "Opening hours in the holidays", "Thank you for coming", "Three things we learned",
		"The old tools still work", "A visit from the school", "Notes on patience", "Before the summer", "Repairing instead of replacing",
	}
	texts = []string{
		"It took longer than planned, but the result is worth it. Come by and have a look.",
		"We are a small group and we answer every letter ourselves, so please give us a few days.",
		"Many of you asked for this. Here it is, with thanks to everybody who helped.",
		"There will be tea. If you bring something to show, even better.",
		"We wrote down what worked and what did not, mostly for ourselves.",
	}
	months = []string{"January", "March", "April", "June", "August", "September", "November"}
)

func pick(r *rand.Rand, list []string) string { return list[r.IntN(len(list))] }

// Handler returns the website for a seed.
func Handler(seed string, year int) http.Handler {
	sum := sha256.Sum256([]byte(seed))
	r := rand.New(rand.NewPCG(binary.LittleEndian.Uint64(sum[:8]), binary.LittleEndian.Uint64(sum[8:16])))
	c := content{
		Name: pick(r, first) + " " + pick(r, second), Colour: pick(r, colours), Background: pick(r, grounds), Font: pick(r, fonts),
		Line: pick(r, lines), Year: year,
	}
	for _, i := range r.Perm(len(titles))[:3+r.IntN(3)] {
		title := titles[i]
		c.Posts = append(c.Posts, post{
			Path: "/" + strings.ReplaceAll(strings.ToLower(title), " ", "-"), Title: title,
			Date: pick(r, months), Text: pick(r, texts),
		})
	}
	pages := map[string]content{}
	home := c
	home.Title = c.Name
	pages["/"] = home
	for _, p := range c.Posts {
		single := c
		single.Title, single.Posts = p.Title, []post{p}
		pages[p.Path] = single
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		shown, ok := pages[r.URL.Path]
		if !ok {
			shown = c
			shown.Title, shown.Missing, shown.Posts = "Page not found", true, nil
			w.WriteHeader(http.StatusNotFound)
		}
		_ = layout.Execute(w, shown)
	})
}
