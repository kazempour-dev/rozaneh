package agent

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// run executes a program with fixed arguments and returns its output.
func run(ctx context.Context, stdin string, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = strings.NewReader(stdin)
	cmd.Env = append(os.Environ(), "LC_ALL=C", "DEBIAN_FRONTEND=noninteractive")
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		text := strings.TrimSpace(out.String())
		if len(text) > 600 {
			text = text[len(text)-600:]
		}
		return out.String(), fmt.Errorf("%s: %w: %s", filepath.Base(name), err, text)
	}
	return out.String(), nil
}

// writeFile replaces a file in one step, so that nobody sees half of it.
func writeFile(path string, data []byte, mode os.FileMode, owner string) error {
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, data) {
		return nil
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".new-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	if err := errors.Join(temp.Chmod(mode), chown(temp, owner)); err != nil {
		temp.Close()
		return err
	}
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return err
	}
	if err := errors.Join(temp.Sync(), temp.Close()); err != nil {
		return err
	}
	return os.Rename(temp.Name(), path)
}

func chown(f *os.File, group string) error {
	if group == "" {
		return nil
	}
	g, err := user.LookupGroup(group)
	if err != nil {
		return err
	}
	id, err := strconv.Atoi(g.Gid)
	if err != nil {
		return err
	}
	return f.Chown(0, id)
}

// listening reports whether a local socket waits on the address, from /proc.
func listening(network string, wanted netip.AddrPort) bool {
	for _, family := range []string{"", "6"} {
		data, err := os.ReadFile("/proc/net/" + network + family)
		if err != nil {
			continue
		}
		for line := range strings.Lines(string(data)) {
			fields := strings.Fields(line)
			// State 0A is LISTEN for TCP; an unconnected UDP socket has 07.
			if len(fields) < 4 || (fields[3] != "0A" && fields[3] != "07") {
				continue
			}
			socket, ok := parseSocket(fields[1])
			if ok && socket.Port() == wanted.Port() && (socket.Addr().IsUnspecified() || socket.Addr() == wanted.Addr()) {
				return true
			}
		}
	}
	return false
}

// parseSocket reads an address of /proc/net, which consists of 32-bit words in the byte order of the machine.
func parseSocket(text string) (netip.AddrPort, bool) {
	host, port, _ := strings.Cut(text, ":")
	raw, errHost := hex.DecodeString(host)
	number, errPort := strconv.ParseUint(port, 16, 16)
	if errHost != nil || errPort != nil || len(raw)%4 != 0 {
		return netip.AddrPort{}, false
	}
	for word := range slices.Chunk(raw, 4) {
		slices.Reverse(word)
	}
	addr, ok := netip.AddrFromSlice(raw)
	return netip.AddrPortFrom(addr.Unmap(), uint16(number)), ok
}

// eventually repeats the check until it holds or the time is over.
func eventually(ctx context.Context, limit time.Duration, check func() bool) bool {
	deadline := time.Now().Add(limit)
	for {
		if check() {
			return true
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			return false
		}
		time.Sleep(100 * time.Millisecond)
	}
}
