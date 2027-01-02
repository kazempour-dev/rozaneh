package panel

import (
	"bytes"
	"compress/gzip"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
)

// static serves the files of the panel. Text goes out compressed, because the
// way to the panel can be slow. Every file is compressed once, on first use.
type static struct {
	files  fs.FS
	plain  http.Handler
	mu     sync.Mutex
	packed map[string][]byte
}

func newStatic(files fs.FS) *static {
	return &static{files: files, plain: http.FileServerFS(files), packed: map[string][]byte{}}
}

var compressible = map[string]bool{".js": true, ".css": true, ".svg": true}

func (s *static) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if !compressible[path.Ext(name)] {
		s.plain.ServeHTTP(w, r)
		return
	}
	w.Header().Add("Vary", "Accept-Encoding")
	if !takesGzip(r) {
		s.plain.ServeHTTP(w, r)
		return
	}
	data, err := s.pack(name)
	if err != nil {
		s.plain.ServeHTTP(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Type", mime.TypeByExtension(path.Ext(name)))
	h.Set("Content-Encoding", "gzip")
	h.Set("Content-Length", strconv.Itoa(len(data)))
	if r.Method != http.MethodHead {
		_, _ = w.Write(data)
	}
}

func takesGzip(r *http.Request) bool {
	for part := range strings.SplitSeq(r.Header.Get("Accept-Encoding"), ",") {
		if name, quality, _ := strings.Cut(strings.TrimSpace(part), ";"); name == "gzip" {
			return strings.TrimSpace(quality) != "q=0"
		}
	}
	return false
}

func (s *static) pack(name string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if data, ok := s.packed[name]; ok {
		return data, nil
	}
	plain, err := fs.ReadFile(s.files, name)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	to, err := gzip.NewWriterLevel(&out, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err := to.Write(plain); err != nil {
		return nil, err
	}
	if err := to.Close(); err != nil {
		return nil, err
	}
	s.packed[name] = out.Bytes()
	return out.Bytes(), nil
}
