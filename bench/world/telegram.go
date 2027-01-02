package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// botToken is the one that the stand-in for Telegram knows.
const botToken = "123456:bench-bot"

// telegram plays the calls of the Bot API that Rozaneh uses. A test says
// things to the bot at /say and reads at /heard what the bot has sent.
type telegram struct {
	mu      sync.Mutex
	updates []map[string]any
	// read is how many updates the bot has confirmed. Telegram forgets those.
	read  int
	heard []map[string]any
}

func (g *telegram) handler() http.Handler {
	mux := http.NewServeMux()
	reply := func(w http.ResponseWriter, result any) {
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": result})
	}
	mux.HandleFunc("POST /say", func(w http.ResponseWriter, r *http.Request) {
		var update map[string]any
		if json.NewDecoder(r.Body).Decode(&update) != nil {
			http.Error(w, "not JSON", http.StatusBadRequest)
			return
		}
		g.mu.Lock()
		defer g.mu.Unlock()
		update["update_id"] = len(g.updates) + 1
		g.updates = append(g.updates, update)
	})
	mux.HandleFunc("GET /heard", func(w http.ResponseWriter, _ *http.Request) {
		g.mu.Lock()
		defer g.mu.Unlock()
		_ = json.NewEncoder(w).Encode(append([]map[string]any{}, g.heard...))
	})
	mux.HandleFunc("POST /{bot}/{method}", func(w http.ResponseWriter, r *http.Request) {
		method := r.PathValue("method")
		switch {
		case r.PathValue("bot") != "bot"+botToken:
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error_code": http.StatusUnauthorized})
		case method == "getMe":
			reply(w, map[string]any{"id": 123456, "username": "bench_bot"})
		case method == "getUpdates":
			var in struct{ Offset, Timeout int }
			_ = json.NewDecoder(r.Body).Decode(&in)
			reply(w, g.wait(r, in.Offset, time.Duration(in.Timeout)*time.Second))
		default:
			g.hear(method, r)
			reply(w, true)
		}
	})
	return mux
}

// wait holds the question until there is something new, as Telegram does.
func (g *telegram) wait(r *http.Request, offset int, patience time.Duration) []map[string]any {
	for end := time.Now().Add(patience); ; {
		g.mu.Lock()
		g.read = min(max(offset-1, g.read), len(g.updates))
		fresh := append([]map[string]any{}, g.updates[g.read:]...)
		g.mu.Unlock()
		if len(fresh) > 0 || time.Now().After(end) || r.Context().Err() != nil {
			return fresh
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func (g *telegram) hear(method string, r *http.Request) {
	sent := map[string]any{}
	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		_ = json.NewDecoder(r.Body).Decode(&sent)
	} else if r.ParseMultipartForm(1<<20) == nil {
		for name, values := range r.MultipartForm.Value {
			sent[name] = values[0]
		}
		for name, files := range r.MultipartForm.File {
			file, err := files[0].Open()
			if err != nil {
				continue
			}
			data, _ := io.ReadAll(file)
			_ = file.Close()
			sent["file"], sent["kind"], sent["data"] = files[0].Filename, name, data
		}
	}
	sent["method"] = method
	g.mu.Lock()
	defer g.mu.Unlock()
	g.heard = append(g.heard, sent)
}
