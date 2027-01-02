package mtproto

import (
	"context"
	"net"
	"net/http"
	"syscall"
	"time"

	"github.com/9seconds/mtg/v2/essentials"
)

const dialTime = 15 * time.Second

// network opens the connections of the proxy. The control function sees every final address.
type network struct {
	control func(network, address string, c syscall.RawConn) error
}

func (n network) NativeDialer() *net.Dialer {
	return &net.Dialer{Timeout: dialTime, Control: n.control}
}

func (n network) Dial(network, address string) (essentials.Conn, error) {
	return n.DialContext(context.Background(), network, address)
}

func (n network) DialContext(ctx context.Context, network, address string) (essentials.Conn, error) {
	conn, err := n.NativeDialer().DialContext(ctx, network, address)
	if err != nil {
		return nil, err
	}
	return essentials.WrapNetConn(conn), nil
}

func (n network) MakeHTTPClient(dial func(ctx context.Context, network, address string) (essentials.Conn, error)) *http.Client {
	if dial == nil {
		dial = n.DialContext
	}
	return &http.Client{
		Timeout: dialTime,
		Transport: &http.Transport{DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			return dial(ctx, network, address)
		}},
	}
}
