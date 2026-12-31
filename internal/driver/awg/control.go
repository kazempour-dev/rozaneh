package awg

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

// Configure brings a running interface to the wanted settings. Peers that stay
// keep their sessions and counters.
func Configure(ctx context.Context, socket, settings string) error {
	current, err := ask(ctx, socket, "get=1\n\n")
	if err != nil {
		return err
	}
	have := split(current)
	want := split(settings)
	var b strings.Builder
	b.WriteString("set=1\n")
	if value(current, "private_key") != value(settings, "private_key") || value(current, "listen_port") != value(settings, "listen_port") {
		head, _, _ := strings.Cut(strings.TrimPrefix(settings, "set=1\n"), "replace_peers=true\n")
		b.WriteString(head)
	}
	for key := range have {
		if _, keep := want[key]; !keep {
			fmt.Fprintf(&b, "public_key=%s\nremove=true\n", key)
		}
	}
	for key, block := range want {
		if _, exists := have[key]; !exists {
			fmt.Fprintf(&b, "public_key=%s\n%s", key, block)
		}
	}
	b.WriteString("\n")
	_, err = ask(ctx, socket, b.String())
	return err
}

// split returns the settings of each peer by its key.
func split(text string) map[string]string {
	peers := map[string]string{}
	key := ""
	for line := range strings.Lines(text) {
		if k, ok := strings.CutPrefix(line, "public_key="); ok {
			key = strings.TrimSpace(k)
			peers[key] = ""
		} else if key != "" && strings.Contains(line, "=") && !strings.HasPrefix(line, "errno=") {
			peers[key] += line
		}
	}
	return peers
}

func value(text, key string) string {
	for line := range strings.Lines(text) {
		if v, ok := strings.CutPrefix(line, key+"="); ok {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func ask(ctx context.Context, socket, request string) (string, error) {
	var conn net.Conn
	var err error
	for range 50 {
		if conn, err = (&net.Dialer{}).DialContext(ctx, "unix", socket); err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil {
		return "", err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := conn.Write([]byte(request)); err != nil {
		return "", err
	}
	var b strings.Builder
	scanner := bufio.NewScanner(conn)
	for scanner.Scan() {
		line := scanner.Text()
		if code, ok := strings.CutPrefix(line, "errno="); ok {
			if code != "0" {
				return "", fmt.Errorf("AmneziaWG refused the settings (error %s)", code)
			}
			return b.String(), nil
		}
		b.WriteString(line + "\n")
	}
	return "", fmt.Errorf("AmneziaWG did not answer: %w", scanner.Err())
}

// Counter is the traffic of one peer since the interface started.
type Counter struct {
	// Up is what the server received from the user.
	Up, Down int64
	// Handshake is the time of the last handshake.
	Handshake time.Time
	// Endpoint is where the peer speaks from.
	Endpoint string
}

// Counters returns the traffic by public key.
func Counters(ctx context.Context, socket string) (map[string]Counter, error) {
	text, err := ask(ctx, socket, "get=1\n\n")
	if err != nil {
		return nil, err
	}
	peers := split(text)
	result := make(map[string]Counter, len(peers))
	for key, block := range peers {
		raw, err := hex.DecodeString(key)
		if err != nil {
			continue
		}
		number := func(name string) int64 {
			n, _ := strconv.ParseInt(value(block, name), 10, 64)
			return n
		}
		result[base64.StdEncoding.EncodeToString(raw)] = Counter{
			Up: number("rx_bytes"), Down: number("tx_bytes"), Handshake: time.Unix(number("last_handshake_time_sec"), 0),
			Endpoint: value(block, "endpoint"),
		}
	}
	return result, nil
}
