package panel

import (
	"io"
	"io/fs"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/api"
	"github.com/kazempour-dev/rozaneh/internal/handout"
	"github.com/kazempour-dev/rozaneh/web"
)

// main answers on the port of the panel. Whoever does not know a secret path
// or comes with another host name sees the ordinary website.
func (s *Server) main(w http.ResponseWriter, r *http.Request) {
	state := s.core.State()
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if host != state.Address.String() && (state.PanelDomain == "" || host != state.PanelDomain) {
		s.site.ServeHTTP(w, r)
		return
	}
	if path := s.core.Config.Path; strings.HasPrefix(r.URL.Path, path) {
		http.StripPrefix(strings.TrimSuffix(path, "/"), s.admin).ServeHTTP(w, r)
		return
	}
	if s.pages.Serve(w, r) || s.join(w, r) {
		return
	}
	s.site.ServeHTTP(w, r)
}

const panelPolicy = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; connect-src 'self'; " +
	"manifest-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'"

// adminHandler serves the panel's files and its API below the secret path.
func (s *Server) adminHandler() (http.Handler, error) {
	files, err := fs.Sub(web.Files, "dist")
	if err != nil {
		return nil, err
	}
	operations, _ := s.api.Handler()
	static := http.FileServerFS(files)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", panelPolicy)
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Robots-Tag", "noindex, nofollow, noarchive")
		h.Set("Cache-Control", "no-store")
		if strings.HasPrefix(r.URL.Path, api.Prefix+"/") {
			operations.ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			// Names of assets hold their checksum.
			h.Set("Cache-Control", "private, max-age=31536000, immutable")
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		static.ServeHTTP(w, r)
	}), nil
}

var joinPath = regexp.MustCompile(`^/([A-Za-z0-9_-]{24})/(join|files/(amd64|arm64))$`)

// join gives the script and the program to a server whose owner has an open invitation.
func (s *Server) join(w http.ResponseWriter, r *http.Request) bool {
	parts := joinPath.FindStringSubmatch(r.URL.Path)
	if parts == nil || r.Method != http.MethodGet {
		return false
	}
	pairing, err := s.core.Store.Pairing(r.Context(), parts[1])
	if err != nil || pairing.Used || time.Now().After(pairing.ExpiresAt) {
		return false
	}
	w.Header().Set("Cache-Control", "no-store")
	if parts[2] != "join" {
		path, err := s.maker.Archive(r.Context(), parts[3])
		if err != nil {
			http.Error(w, "the files are not available", http.StatusBadGateway)
			return true
		}
		http.ServeFile(w, r, path)
		return true
	}
	state := s.core.State()
	certificate := ""
	if !state.PanelPair.Trusted {
		certificate = strings.TrimSpace(state.PanelPair.Chain)
	}
	script, err := handout.Script(s.core.PanelOrigin()+"/"+parts[1], certificate, s.exit.Invitation())
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return true
	}
	w.Header().Set("Content-Type", "text/x-shellscript; charset=utf-8")
	_, _ = io.WriteString(w, script)
	return true
}
