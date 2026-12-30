package site

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func get(h http.Handler, path string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	return w
}

func TestSiteLooksOrdinaryAndDiffers(t *testing.T) {
	bodies := map[string]bool{}
	for _, seed := range []string{"a", "b", "c", "d"} {
		h := Handler(seed, 2026)
		home := get(h, "/")
		if home.Code != http.StatusOK || strings.Contains(strings.ToLower(home.Body.String()), "rozaneh") {
			t.Errorf("seed %s: %d", seed, home.Code)
		}
		if home.Body.String() != get(h, "/").Body.String() {
			t.Error("the site changes between visits")
		}
		if get(h, "/admin").Code != http.StatusNotFound {
			t.Error("an unknown page exists")
		}
		bodies[home.Body.String()] = true
	}
	if len(bodies) != 4 {
		t.Error("two servers show the same site")
	}
}
