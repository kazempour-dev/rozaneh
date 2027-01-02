package relay

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/netip"
	"os"
	"sync/atomic"
	"time"
)

// Target is a service that edges can reach.
type Target struct {
	Network string         `json:"network"`
	Address netip.AddrPort `json:"address"`
}

// IngressConfig is the live file that the agent writes for the ingress.
type IngressConfig struct {
	Listen  netip.AddrPort    `json:"listen"`
	Tokens  []Token           `json:"tokens"`
	Targets map[uint16]Target `json:"targets"`
}

const (
	greetTime = 30 * time.Second
	dialTime  = 5 * time.Second
	// udpIdle ends a UDP session without packets.
	udpIdle = 3 * time.Minute
)

// RunIngress serves edges until the context ends. It reads its configuration
// again whenever the file changes.
func RunIngress(ctx context.Context, path string) error {
	var current atomic.Pointer[IngressConfig]
	load := func() error {
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var c IngressConfig
		if err := json.Unmarshal(data, &c); err != nil {
			return err
		}
		current.Store(&c)
		return nil
	}
	if err := load(); err != nil {
		return err
	}
	listener, err := net.Listen("tcp", current.Load().Listen.String())
	if err != nil {
		return err
	}
	go func() {
		<-ctx.Done()
		listener.Close()
	}()
	go watchFile(ctx, path, load)
	return ServeIngress(ctx, listener, current.Load)
}

func watchFile(ctx context.Context, path string, load func() error) {
	var last time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
		if info, err := os.Stat(path); err == nil && !info.ModTime().Equal(last) {
			last = info.ModTime()
			_ = load()
		}
	}
}

// ServeIngress accepts connections from the tunnels.
func ServeIngress(ctx context.Context, listener net.Listener, config func() *IngressConfig) error {
	for {
		conn, err := listener.Accept()
		if ctx.Err() != nil {
			return nil
		}
		if errors.Is(err, net.ErrClosed) {
			return err
		}
		if err != nil {
			time.Sleep(50 * time.Millisecond)
			continue
		}
		go func() {
			defer conn.Close()
			_ = serveIngress(ctx, conn, config())
		}()
	}
}

func serveIngress(ctx context.Context, conn net.Conn, config *IngressConfig) error {
	_ = conn.SetDeadline(time.Now().Add(greetTime))
	h, err := readHeader(conn)
	if err != nil {
		return err
	}
	target, known := config.Targets[h.service]
	if !config.knows(h.token) || (!known && h.service != ServiceProbe && h.service != ServiceSpeed) {
		_, err := conn.Write([]byte{ackDenied})
		return err
	}
	if h.service == ServiceProbe || h.service == ServiceSpeed {
		if _, err := conn.Write([]byte{ackOK}); err != nil {
			return err
		}
		if h.service == ServiceSpeed {
			return answerSpeed(conn)
		}
		return answerProbe(conn)
	}
	upstream, err := target.dial(ctx, h.device)
	if err != nil {
		_, _ = conn.Write([]byte{ackDenied})
		return err
	}
	defer upstream.Close()
	if _, err := conn.Write([]byte{ackOK}); err != nil {
		return err
	}
	_ = conn.SetDeadline(time.Time{})
	if target.Network == "udp" {
		packets(conn, upstream)
	} else {
		splice(conn, upstream)
	}
	return nil
}

// dial reaches the service from the loopback address of the device.
func (t Target) dial(ctx context.Context, device Device) (net.Conn, error) {
	dialer := net.Dialer{Timeout: dialTime}
	if source := device.source(); source.IsValid() {
		from := netip.AddrPortFrom(source, 0)
		if t.Network == "udp" {
			dialer.LocalAddr = net.UDPAddrFromAddrPort(from)
		} else {
			dialer.LocalAddr = net.TCPAddrFromAddrPort(from)
		}
	}
	return dialer.DialContext(ctx, t.Network, t.Address.String())
}

func (c *IngressConfig) knows(token Token) bool {
	for _, t := range c.Tokens {
		if t == token {
			return true
		}
	}
	return false
}

// splice copies both directions and passes on half-closed connections.
func splice(a, b net.Conn) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = io.Copy(a, b)
		closeWrite(a)
	}()
	_, _ = io.Copy(b, a)
	closeWrite(b)
	<-done
}

func closeWrite(conn net.Conn) {
	if half, ok := conn.(interface{ CloseWrite() error }); ok {
		_ = half.CloseWrite()
		return
	}
	conn.Close()
}

// packets joins a framed stream with a UDP socket.
func packets(stream, socket net.Conn) {
	go func() {
		defer stream.Close()
		buffer := make([]byte, maxFrame)
		for {
			_ = socket.SetReadDeadline(time.Now().Add(udpIdle))
			n, err := socket.Read(buffer)
			if err != nil {
				return
			}
			if writeFrame(stream, buffer[:n]) != nil {
				return
			}
		}
	}()
	reader := bufio.NewReader(stream)
	buffer := make([]byte, maxFrame)
	for {
		n, err := readFrame(reader, buffer)
		if err != nil {
			socket.Close()
			return
		}
		_, _ = socket.Write(buffer[:n])
	}
}
