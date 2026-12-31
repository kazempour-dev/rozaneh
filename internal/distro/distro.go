// Package distro knows the supported releases of Ubuntu and Debian.
package distro

import (
	"errors"
	"os"
	"slices"
	"strings"
)

// Supported lists the names of the releases.
var Supported = []string{"jammy", "noble", "resolute", "bookworm"}

// ErrUnsupported is returned on every other system.
var ErrUnsupported = errors.New("this needs Ubuntu 22.04, 24.04 or 26.04, or Debian 12, with systemd")

// Codename returns the name of this system's release.
func Codename() (string, error) {
	data, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return "", ErrUnsupported
	}
	return parse(string(data))
}

func parse(text string) (string, error) {
	for line := range strings.Lines(text) {
		if name, ok := strings.CutPrefix(strings.TrimSpace(line), "VERSION_CODENAME="); ok {
			if name = strings.Trim(name, `"`); slices.Contains(Supported, name) {
				return name, nil
			}
		}
	}
	return "", ErrUnsupported
}
