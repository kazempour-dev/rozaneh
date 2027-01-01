// Package openvpn runs OpenVPN over UDP and TCP. It is widely supported and
// easy to block.
package openvpn

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"net/netip"
	"strings"

	"github.com/kazempour-dev/rozaneh/internal/driver"
	"github.com/kazempour-dev/rozaneh/internal/unit"
)

// SystemUser runs OpenVPN. It needs no root, only the right to manage its interface.
const SystemUser = "rozaneh-vpn"

// AuthCommand is the subcommand of rozaneh that checks logins for OpenVPN.
const AuthCommand = "openvpn-auth"

// User logs in with an alias and a password.
type User struct {
	Alias string `json:"alias"`
	// Hash is the SHA-256 of the password. A slow hash would add nothing: whoever reads
	// this file also reads the passwords in the configuration of Xray.
	Hash string `json:"hash"`
}

// Hash returns the form in which a password is stored for OpenVPN.
func Hash(password string) string {
	sum := sha256.Sum256([]byte(password))
	return hex.EncodeToString(sum[:])
}

// Params describe one OpenVPN server.
type Params struct {
	// Protocol is "udp" or "tcp".
	Protocol string `json:"protocol"`
	Port     uint16 `json:"port"`
	CA       string `json:"ca"`
	Chain    string `json:"chain"`
	Key      string `json:"key"`
	// CryptKey is the server key of tls-crypt-v2.
	CryptKey string         `json:"cryptKey"`
	Network  driver.Network `json:"network"`
	Users    []User         `json:"users"`
}

// UnitName is the systemd service of this protocol.
func (p Params) UnitName() string { return "rozaneh-openvpn-" + p.Protocol }

// Interface is the network interface of this protocol.
func (p Params) Interface() string { return "rzovpn" + p.Protocol[:1] }

// Control is the management socket.
func Control(unitName string) string { return "/run/" + unitName + "/control.sock" }

// Validate implements driver.Service.
func (p Params) Validate() error {
	if p.Protocol != "udp" && p.Protocol != "tcp" {
		return errors.New("OpenVPN runs over udp or tcp")
	}
	errs := []error{driver.CheckPort(p.Port), p.Network.Validate()}
	for _, pem := range []string{p.CA, p.Chain, p.Key, p.CryptKey} {
		if !strings.HasPrefix(pem, "-----BEGIN ") {
			errs = append(errs, errors.New("OpenVPN key material missing"))
		}
	}
	for _, u := range p.Users {
		errs = append(errs, driver.CheckAlias(u.Alias))
		if raw, err := hex.DecodeString(u.Hash); err != nil || len(raw) != sha256.Size {
			errs = append(errs, errors.New("invalid password hash"))
		}
	}
	return errors.Join(errs...)
}

// Render implements driver.Service.
func (p Params) Render() (driver.Plan, error) {
	name := p.UnitName()
	plan := driver.Plan{
		Unit: unit.Unit{
			Name:         name,
			Description:  "OpenVPN over " + strings.ToUpper(p.Protocol),
			Exec:         []unit.Arg{unit.Text("/usr/sbin/openvpn"), unit.Text("--config"), unit.Credential("server.conf")},
			User:         SystemUser,
			Credentials:  []string{"server.conf", "ca.pem", "chain.pem", "key.pem", "crypt.key"},
			Capabilities: []string{"CAP_NET_ADMIN", "CAP_NET_BIND_SERVICE"},
			Tun:          true,
			Runtime:      name,
		},
		Files: []driver.File{
			{Name: "server.conf", Data: []byte(p.config())},
			{Name: "ca.pem", Data: []byte(p.CA)},
			{Name: "chain.pem", Data: []byte(p.Chain)},
			{Name: "key.pem", Data: []byte(p.Key)},
			{Name: "crypt.key", Data: []byte(p.CryptKey)},
			{Name: "users", Data: []byte(p.users()), Live: true},
		},
		Packages: []string{"openvpn"},
	}
	plan.Listen = []driver.Endpoint{{Network: p.Protocol, Address: netip.AddrPortFrom(netip.IPv6Unspecified(), p.Port)}}
	return plan, nil
}

func (p Params) config() string {
	credentials := "/run/credentials/" + p.UnitName() + ".service/"
	protocol := "udp6"
	if p.Protocol == "tcp" {
		protocol = "tcp6-server"
	}
	lines := []string{
		"mode server",
		"tls-server",
		"port " + fmt.Sprint(p.Port),
		"proto " + protocol,
		"dev " + p.Interface(),
		"dev-type tun",
		"topology subnet",
		fmt.Sprintf("server %s %s", p.Network.V4.Masked().Addr(), mask(p.Network.V4)),
		"server-ipv6 " + p.Network.V6.String(),
		"ca " + credentials + "ca.pem",
		"cert " + credentials + "chain.pem",
		"key " + credentials + "key.pem",
		"dh none",
		"tls-crypt-v2 " + credentials + "crypt.key",
		"tls-version-min 1.2",
		"data-ciphers AES-256-GCM:CHACHA20-POLY1305",
		"verify-client-cert none",
		"username-as-common-name",
		// Without this, a second device of a user would throw out the first one.
		"duplicate-cn",
		"script-security 2",
		fmt.Sprintf(`auth-user-pass-verify "%srozaneh %s %s" via-file`, driver.Bin, AuthCommand, driver.LivePath(p.UnitName(), "users")),
		"tmp-dir /run/" + p.UnitName(),
		"management " + Control(p.UnitName()) + " unix",
		"keepalive 10 60",
		"persist-key",
		"persist-tun",
		"push \"redirect-gateway def1 ipv6 bypass-dhcp\"",
		"push \"dhcp-option DNS 1.1.1.1\"",
		"push \"dhcp-option DNS 9.9.9.9\"",
		"verb 0",
	}
	return strings.Join(lines, "\n") + "\n"
}

func (p Params) users() string {
	var b strings.Builder
	for _, u := range p.Users {
		fmt.Fprintf(&b, "%s:%s\n", u.Alias, u.Hash)
	}
	return b.String()
}

// CheckLogin looks for the user in the content of the live users file.
func CheckLogin(users, alias, password string) bool {
	want := alias + ":" + Hash(password)
	found := 0
	for line := range strings.Lines(users) {
		found |= subtle.ConstantTimeCompare([]byte(strings.TrimSuffix(line, "\n")), []byte(want))
	}
	return found == 1
}

func mask(p netip.Prefix) string {
	bits := ^uint32(0) << (32 - p.Bits())
	return netip.AddrFrom4([4]byte{byte(bits >> 24), byte(bits >> 16), byte(bits >> 8), byte(bits)}).String()
}

// ClientConfig returns a complete .ovpn file.
func (p Params) ClientConfig(address string, port uint16, alias, password, cryptKey string) string {
	return fmt.Sprintf(`client
dev tun
proto %s
remote %s %d
resolv-retry infinite
nobind
persist-tun
remote-cert-tls server
data-ciphers AES-256-GCM:CHACHA20-POLY1305
verb 1
<auth-user-pass>
%s
%s
</auth-user-pass>
<ca>
%s
</ca>
<tls-crypt-v2>
%s
</tls-crypt-v2>
`, p.Protocol, address, port, alias, password, strings.TrimSpace(p.CA), strings.TrimSpace(cryptKey))
}
