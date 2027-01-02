package panel

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestStatic(t *testing.T) {
	script := strings.Repeat("const window = 1;\n", 500)
	s := newStatic(fstest.MapFS{"assets/a.js": {Data: []byte(script)}, "assets/a.png": {Data: []byte("picture")}})
	get := func(method, path, accept string) *http.Response {
		r := httptest.NewRequest(method, path, nil)
		r.Header.Set("Accept-Encoding", accept)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w.Result()
	}
	for _, accept := range []string{"gzip, deflate, br", "br;q=1.0, gzip;q=0.8"} {
		r := get(http.MethodGet, "/assets/a.js", accept)
		if r.Header.Get("Content-Encoding") != "gzip" || !strings.Contains(r.Header.Get("Content-Type"), "javascript") || r.ContentLength > int64(len(script)/10) {
			t.Fatalf("with %q: %v", accept, r.Header)
		}
		unpacked, err := gzip.NewReader(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		if data, err := io.ReadAll(unpacked); err != nil || string(data) != script {
			t.Fatalf("the script has changed: %v", err)
		}
	}
	for _, x := range []struct{ path, accept string }{{"/assets/a.js", ""}, {"/assets/a.js", "gzip;q=0"}, {"/assets/a.png", "gzip"}} {
		r := get(http.MethodGet, x.path, x.accept)
		if r.StatusCode != http.StatusOK || r.Header.Get("Content-Encoding") != "" {
			t.Errorf("%s with %q: %d, %v", x.path, x.accept, r.StatusCode, r.Header)
		}
	}
	if r := get(http.MethodHead, "/assets/a.js", "gzip"); r.ContentLength <= 0 {
		t.Errorf("HEAD tells no length: %v", r.Header)
	}
	if r := get(http.MethodGet, "/assets/../../secret.js", "gzip"); r.StatusCode == http.StatusOK || r.Header.Get("Content-Encoding") != "" {
		t.Errorf("a file that does not exist: %d, %v", r.StatusCode, r.Header)
	}
}
