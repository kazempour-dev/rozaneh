package dnspath

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"strconv"
	"sync/atomic"
	"time"
)

// EntryConfig describes the edge's end of the DNS path between two servers.
type EntryConfig struct {
	Listen        netip.AddrPort `json:"listen"`
	Domain        string         `json:"domain"`
	Resolvers     []string       `json:"resolvers"`
	User          string         `json:"user"`
	Password      string         `json:"password"`
	PublicKeyFile string         `json:"publicKeyFile"`
	// Client is the path of vaydns-client.
	Client string `json:"client"`
}

// RunEntry keeps one VayDNS client for each resolver and opens every
// connection through the first client that answers.
func RunEntry(ctx context.Context, path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var c EntryConfig
	if err := json.Unmarshal(data, &c); err != nil {
		return err
	}
	if len(c.Resolvers) == 0 {
		return errors.New("no resolver given")
	}
	e := entry{config: c}
	for _, resolver := range c.Resolvers {
		local, err := freePort()
		if err != nil {
			return err
		}
		e.clients = append(e.clients, local)
		go e.keepClient(ctx, resolver, local)
	}
	listener, err := net.Listen("tcp", c.Listen.String())
	if err != nil {
		return err
	}
	go func() {
		<-ctx.Done()
		listener.Close()
	}()
	for {
		conn, err := listener.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		go e.handle(conn)
	}
}

func freePort() (string, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	defer l.Close()
	return l.Addr().String(), nil
}

type entry struct {
	config  EntryConfig
	clients []string
	// good is the number of the client that worked last.
	good atomic.Int32
}

func (e *entry) keepClient(ctx context.Context, resolver, local string) {
	for ctx.Err() == nil {
		cmd := exec.CommandContext(ctx, e.config.Client,
			"-udp", resolver, "-domain", e.config.Domain, "-pubkey-file", e.config.PublicKeyFile,
			"-listen", local, "-log-level", "error")
		_ = cmd.Run()
		select {
		case <-ctx.Done():
		case <-time.After(2 * time.Second):
		}
	}
}

func (e *entry) handle(conn net.Conn) {
	defer conn.Close()
	start := int(e.good.Load())
	for i := range e.clients {
		n := (start + i) % len(e.clients)
		upstream, err := e.open(e.clients[n])
		if err != nil {
			continue
		}
		defer upstream.Close()
		e.good.Store(int32(n))
		go func() {
			_, _ = io.Copy(upstream, conn)
			upstream.Close()
		}()
		_, _ = io.Copy(conn, upstream)
		return
	}
}

// open logs in to the proxy at the far end and asks for the ingress.
func (e *entry) open(client string) (net.Conn, error) {
	conn, err := net.DialTimeout("tcp", client, time.Second)
	if err != nil {
		return nil, err
	}
	if err := connectIngress(conn, e.config.User, e.config.Password); err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}

// connectIngress sends the whole SOCKS5 dialogue at once, because every round
// trip through DNS is slow.
func connectIngress(conn net.Conn, user, password string) error {
	request := []byte{5, 1, 2, 1, byte(len(user))}
	request = append(request, user...)
	request = append(request, byte(len(password)))
	request = append(request, password...)
	request = append(request, 5, 1, 0, 3, byte(len(IngressHost)))
	request = append(request, IngressHost...)
	request = append(request, 0, 1)
	_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
	if _, err := conn.Write(request); err != nil {
		return err
	}
	var answer [2 + 2 + 10]byte
	if _, err := io.ReadFull(conn, answer[:]); err != nil {
		return err
	}
	if answer[1] != 2 || answer[3] != 0 || answer[5] != replyOK {
		return errors.New("the DNS path refused the edge, reply " + strconv.Itoa(int(answer[5])))
	}
	return conn.SetDeadline(time.Time{})
}
