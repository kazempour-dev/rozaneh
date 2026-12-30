package dnspath

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// Check sends real data through one public resolver to the tunnel server of
// the domain and back. It proves that the DNS records work.
func Check(ctx context.Context, client, domain, publicKey, resolver string) error {
	dir, err := os.MkdirTemp("", "dns-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	key := filepath.Join(dir, "key")
	if err := os.WriteFile(key, []byte(publicKey+"\n"), 0o600); err != nil {
		return err
	}
	local, err := freePort()
	if err != nil {
		return err
	}
	running, stop := context.WithCancel(ctx)
	defer stop()
	cmd := exec.CommandContext(running, client,
		"-udp", resolver, "-domain", domain, "-pubkey-file", key, "-listen", local, "-log-level", "error")
	if err := cmd.Start(); err != nil {
		return err
	}
	defer func() {
		stop()
		_ = cmd.Wait()
	}()
	for ctx.Err() == nil {
		if greet(local) == nil {
			return nil
		}
		time.Sleep(time.Second)
	}
	return errors.New("no answer came back through " + resolver)
}

// greet opens a SOCKS5 dialogue and expects the proxy to ask for a password.
func greet(address string) error {
	conn, err := net.DialTimeout("tcp", address, time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(12 * time.Second))
	if _, err := conn.Write([]byte{5, 1, 2}); err != nil {
		return err
	}
	var answer [2]byte
	if _, err := io.ReadFull(conn, answer[:]); err != nil {
		return err
	}
	if answer != [2]byte{5, 2} {
		return errors.New("unexpected answer")
	}
	return nil
}
