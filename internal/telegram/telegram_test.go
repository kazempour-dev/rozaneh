package telegram

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestErrorsHideTheToken(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	broken := Client{Base: server.URL, Token: "123:hidden"}
	_, err := broken.Me(t.Context())
	server.Close()
	_, gone := broken.Me(t.Context())
	for _, err := range []error{err, gone} {
		if !errors.Is(err, ErrUnreachable) || strings.Contains(err.Error(), "hidden") {
			t.Errorf("got %v", err)
		}
	}
}

func TestPatience(t *testing.T) {
	asked := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if asked++; asked == 1 {
			_, _ = w.Write([]byte(`{"ok":false,"error_code":429,"parameters":{"retry_after":1}}`))
			return
		}
		_, _ = w.Write([]byte(`{"ok":true,"result":{"username":"x"}}`))
	}))
	defer server.Close()
	began := time.Now()
	me, err := Client{Base: server.URL, Token: "t"}.Me(t.Context())
	if err != nil || me.Username != "x" || time.Since(began) < time.Second {
		t.Errorf("got %+v, %v after %s", me, err, time.Since(began))
	}
}
