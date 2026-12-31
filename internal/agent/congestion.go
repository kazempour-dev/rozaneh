package agent

import (
	"os"
	"strings"
)

const (
	congestion    = "/proc/sys/net/ipv4/tcp_congestion_control"
	oldCongestion = StateDir + "congestion"
	bbr           = "bbr"
)

// useBBR lets TCP judge a route by its real speed. The usual method takes every
// lost packet for a traffic jam and becomes very slow on international routes.
// A kernel without BBR keeps its own method.
func useBBR() error {
	old, err := os.ReadFile(congestion)
	if err != nil || strings.TrimSpace(string(old)) == bbr {
		return nil
	}
	if os.WriteFile(congestion, []byte(bbr), 0o644) != nil {
		return nil
	}
	return writeFile(oldCongestion, old, 0o600, "")
}

// leaveBBR brings back what the server used before.
func leaveBBR() {
	if old, err := os.ReadFile(oldCongestion); err == nil {
		_ = os.WriteFile(congestion, old, 0o644)
	}
}
