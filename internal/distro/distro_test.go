package distro

import (
	"errors"
	"testing"
)

func TestParse(t *testing.T) {
	for text, want := range map[string]string{
		"NAME=\"Ubuntu\"\nVERSION_CODENAME=noble\n": "noble",
		"VERSION_CODENAME=resolute\nID=ubuntu":      "resolute",
		"VERSION_CODENAME=\"bookworm\"\nID=debian":  "bookworm",
	} {
		if got, err := parse(text); err != nil || got != want {
			t.Errorf("%q: %q, %v", text, got, err)
		}
	}
	for _, text := range []string{"", "VERSION_CODENAME=plucky", "ID=fedora"} {
		if _, err := parse(text); !errors.Is(err, ErrUnsupported) {
			t.Errorf("%q was accepted", text)
		}
	}
}
