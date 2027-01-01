package links

import (
	"encoding/base64"
	"net/url"
	"strings"

	"github.com/kazempour-dev/rozaneh/internal/driver/xray"
	"github.com/kazempour-dev/rozaneh/internal/model"
)

// Own is a configuration that the owner has put together by hand.
type Own struct {
	Name string
	Port uint16
	xray.Shape
	Reality
	TLS
	// Fingerprint is the browser whose handshake apps imitate.
	Fingerprint string
	// Key is the server key of Shadowsocks.
	Key []byte
}

// service is the ready-made service that the same apps support.
func (o Own) service() model.ServiceID {
	switch {
	case o.Protocol == xray.Shadowsocks:
		return model.Shadowsocks
	case o.Protocol == xray.Trojan:
		return model.Trojan
	case o.Transport == xray.XHTTPWay:
		return model.XHTTP
	}
	return model.Reality
}

func (b *builder) own(o Own, h Host, p Port) {
	name := b.name(o.Name, h.Label, false)
	if o.Protocol == xray.Shadowsocks {
		b.shadowsocks(name, h, p.Port, o.Cipher, o.Key)
		return
	}
	id := b.user.Credentials.UUID
	if o.Protocol == xray.Trojan {
		id = b.user.Credentials.Password
	}
	b.add(Profile{
		Service: o.service(), Name: name, Kind: KindLink, Text: share(string(o.Protocol), id, h.Address, p.Port, o.query(), name),
		singBox: o.singBox(h.Address, p.Port, id), clash: o.clash(h.Address, p.Port, id),
	})
}

// shareTypes are the names of transports in share links.
var shareTypes = map[xray.Transport]string{
	xray.Raw: "tcp", xray.WebSocket: "ws", xray.GRPC: "grpc", xray.Upgrade: "httpupgrade", xray.XHTTPWay: "xhttp",
}

func (o Own) query() url.Values {
	q := url.Values{"type": {shareTypes[o.Transport]}, "security": {string(o.Security)}, "fp": {o.Fingerprint}}
	if o.Protocol == xray.VLESS {
		q.Set("encryption", "none")
	}
	if o.Vision {
		q.Set("flow", "xtls-rprx-vision")
	}
	switch o.Transport {
	case xray.GRPC:
		q.Set("serviceName", o.grpcName())
		q.Set("mode", "gun")
	case xray.XHTTPWay:
		q.Set("mode", "auto")
		q.Set("path", o.Path)
	case xray.WebSocket, xray.Upgrade:
		q.Set("path", o.Path)
	}
	if o.Security == xray.WithReality {
		q.Set("sni", o.Reality.ServerName)
		q.Set("pbk", o.PublicKey)
		q.Set("sid", o.ShortID)
		return q
	}
	q.Set("sni", o.TLS.ServerName)
	q.Set("alpn", strings.Join(o.ALPN(), ","))
	if o.Pin != "" {
		q.Set("pcs", o.Pin)
	}
	return q
}

func (o Own) grpcName() string { return strings.Trim(o.Path, "/") }

// singBox returns nil for XHTTP, which sing-box does not know.
func (o Own) singBox(address string, port uint16, id string) map[string]any {
	out := map[string]any{"type": string(o.Protocol), "server": address, "server_port": port}
	if o.Protocol == xray.Trojan {
		out["password"] = id
	} else {
		out["uuid"] = id
	}
	if o.Vision {
		out["flow"] = "xtls-rprx-vision"
	}
	switch o.Transport {
	case xray.XHTTPWay:
		return nil
	case xray.WebSocket:
		out["transport"] = map[string]any{"type": "ws", "path": o.Path}
	case xray.Upgrade:
		out["transport"] = map[string]any{"type": "httpupgrade", "path": o.Path}
	case xray.GRPC:
		out["transport"] = map[string]any{"type": "grpc", "service_name": o.grpcName()}
	}
	if o.Security == xray.WithReality {
		out["tls"] = map[string]any{
			"enabled": true, "server_name": o.Reality.ServerName, "reality": map[string]any{"enabled": true, "public_key": o.PublicKey, "short_id": o.ShortID},
			"utls": map[string]any{"enabled": true, "fingerprint": o.Fingerprint},
		}
		return out
	}
	tls := o.TLS.singBox(o.ALPN()...)
	tls["utls"] = map[string]any{"enabled": true, "fingerprint": o.Fingerprint}
	out["tls"] = tls
	return out
}

func (o Own) clash(address string, port uint16, id string) map[string]any {
	out := map[string]any{"type": string(o.Protocol), "server": address, "port": port, "udp": true, "client-fingerprint": o.Fingerprint}
	if o.Protocol == xray.Trojan {
		out["password"] = id
	} else {
		out["uuid"], out["tls"] = id, true
	}
	if o.Vision {
		out["flow"] = "xtls-rprx-vision"
	}
	switch o.Transport {
	case xray.Raw:
		out["network"] = "tcp"
	case xray.WebSocket:
		out["network"], out["ws-opts"] = "ws", map[string]any{"path": o.Path}
	case xray.Upgrade:
		out["network"], out["ws-opts"] = "ws", map[string]any{"path": o.Path, "v2ray-http-upgrade": true}
	case xray.GRPC:
		out["network"], out["grpc-opts"] = "grpc", map[string]any{"grpc-service-name": o.grpcName()}
	case xray.XHTTPWay:
		out["network"], out["alpn"], out["xhttp-opts"] = "xhttp", []string{"h2"}, map[string]any{"path": o.Path}
	}
	name := "servername"
	if o.Protocol == xray.Trojan {
		name = "sni"
	}
	if o.Security == xray.WithReality {
		out[name] = o.Reality.ServerName
		out["reality-opts"] = map[string]any{"public-key": o.PublicKey, "short-id": o.ShortID, "support-x25519mlkem768": true}
		return out
	}
	out[name], out["alpn"] = o.TLS.ServerName, o.ALPN()
	if o.Pin != "" {
		out["fingerprint"] = o.Pin
	}
	return out
}

func (b *builder) shadowsocks(name string, h Host, port uint16, cipher xray.Cipher, key []byte) {
	password := cipher.ClientPassword(key, b.user.Credentials.Password)
	// SIP002: the old ciphers hide method and password in Base64, the new ones write them as they are.
	user := base64.RawURLEncoding.EncodeToString([]byte(string(cipher) + ":" + password))
	link := share("ss", user, h.Address, port, nil, name)
	if cipher != xray.ChaCha20 {
		link = shareLogin("ss", string(cipher), password, h.Address, port, name)
	}
	b.add(Profile{
		Service: model.Shadowsocks, Name: name, Kind: KindLink, Text: link,
		singBox: map[string]any{"type": "shadowsocks", "server": h.Address, "server_port": port, "method": string(cipher), "password": password},
		clash:   map[string]any{"type": "ss", "server": h.Address, "port": port, "cipher": string(cipher), "password": password, "udp": true},
	})
}

func shareLogin(scheme, user, password, host string, port uint16, name string) string {
	return scheme + "://" + user + ":" + url.QueryEscape(password) + "@" + hostPort(host, port) + "#" + url.PathEscape(name)
}
