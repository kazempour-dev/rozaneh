// Package ocserv runs OpenConnect, a VPN over TLS that many official apps speak.
package ocserv

import (
	"errors"
	"fmt"
	"strings"

	"github.com/kazempour-dev/rozaneh/internal/driver"
	"github.com/kazempour-dev/rozaneh/internal/unit"
)

// Names of the service.
const (
	UnitName  = "rozaneh-ocserv"
	Interface = "rzocs"
	Control   = "/run/" + UnitName + "/occtl.sock"
)

// User logs in with an alias and a hashed password.
type User struct {
	Alias string `json:"alias"`
	// Hash is in the form of crypt(3).
	Hash string `json:"hash"`
}

// Params describe the wanted state of ocserv.
type Params struct {
	Port    uint16         `json:"port"`
	Chain   string         `json:"chain"`
	Key     string         `json:"key"`
	Network driver.Network `json:"network"`
	// Camouflage is a secret in the address. Without it, the server answers like an
	// ordinary website. ocserv has it since version 1.2.
	Camouflage string `json:"camouflage"`
	Users      []User `json:"users"`
}

// Validate implements driver.Service.
func (p Params) Validate() error {
	errs := []error{driver.CheckPort(p.Port), p.Network.Validate()}
	if !strings.HasPrefix(p.Chain, "-----BEGIN CERTIFICATE-----") || !strings.HasPrefix(p.Key, "-----BEGIN ") {
		errs = append(errs, errors.New("certificate or key missing"))
	}
	if p.Camouflage != "" {
		errs = append(errs, driver.CheckSecret(p.Camouflage))
	}
	for _, u := range p.Users {
		errs = append(errs, driver.CheckAlias(u.Alias))
		if !strings.HasPrefix(u.Hash, "$") || strings.ContainsAny(u.Hash, ":\n") {
			errs = append(errs, errors.New("invalid password hash"))
		}
	}
	return errors.Join(errs...)
}

// Render implements driver.Service.
func (p Params) Render() (driver.Plan, error) {
	return driver.Plan{
		Unit: unit.Unit{
			Name:        UnitName,
			Description: "OpenConnect",
			Exec: []unit.Arg{
				unit.Text("/usr/sbin/ocserv"), unit.Text("--foreground"), unit.Text("--config"), unit.Credential("ocserv.conf"),
			},
			Root:        true,
			Credentials: []string{"ocserv.conf", "chain.pem", "key.pem"},
			Capabilities: []string{
				"CAP_NET_ADMIN", "CAP_NET_BIND_SERVICE", "CAP_SETUID", "CAP_SETGID", "CAP_SYS_CHROOT",
				"CAP_CHOWN", "CAP_FOWNER", "CAP_DAC_OVERRIDE", "CAP_KILL",
			},
			Tun:     true,
			Runtime: UnitName, Passable: true,
		},
		Files: []driver.File{
			{Name: "ocserv.conf", Data: []byte(p.config())},
			{Name: "chain.pem", Data: []byte(p.Chain)},
			{Name: "key.pem", Data: []byte(p.Key)},
			{Name: "passwd", Data: []byte(p.passwd()), Live: true},
		},
		Listen:   []driver.Endpoint{{Network: "tcp", Address: driver.Local(p.Port)}},
		Packages: []string{"ocserv"},
	}, nil
}

func (p Params) config() string {
	const credentials = "/run/credentials/" + UnitName + ".service/"
	options := [][2]string{
		{"auth", `"plain[passwd=` + driver.LivePath(UnitName, "passwd") + `]"`},
		{"tcp-port", fmt.Sprint(p.Port)},
		{"udp-port", fmt.Sprint(p.Port)},
		{"run-as-user", "nobody"},
		{"run-as-group", "nogroup"},
		{"socket-file", "/run/" + UnitName + "/socket"},
		{"occtl-socket-file", Control},
		{"use-occtl", "true"},
		{"pid-file", "/run/" + UnitName + "/pid"},
		{"server-cert", credentials + "chain.pem"},
		{"server-key", credentials + "key.pem"},
		{"isolate-workers", "false"},
		{"log-level", "0"},
		{"max-clients", "0"},
		{"max-same-clients", "0"},
		{"rate-limit-ms", "50"},
		{"keepalive", "300"},
		{"dpd", "60"},
		{"mobile-dpd", "300"},
		{"switch-to-tcp-timeout", "25"},
		{"try-mtu-discovery", "true"},
		{"tls-priorities", `"NORMAL:%SERVER_PRECEDENCE:-VERS-ALL:+VERS-TLS1.3:+VERS-TLS1.2:+VERS-DTLS1.2"`},
		{"auth-timeout", "60"},
		{"max-ban-score", "0"},
		{"cookie-timeout", "300"},
		{"deny-roaming", "false"},
		{"rekey-time", "172800"},
		{"rekey-method", "ssl"},
		{"device", Interface},
		{"predictable-ips", "true"},
		{"ipv4-network", p.Network.V4.String()},
		{"ipv6-network", p.Network.V6.String()},
		{"ipv6-subnet-prefix", "128"},
		{"dns", "1.1.1.1"},
		{"dns", "9.9.9.9"},
		{"tunnel-all-dns", "true"},
		{"ping-leases", "false"},
		{"cisco-client-compat", "true"},
		{"dtls-legacy", "false"},
	}
	if p.Camouflage != "" {
		options = append(options,
			[2]string{"camouflage", "true"},
			[2]string{"camouflage_secret", `"` + p.Camouflage + `"`},
			[2]string{"camouflage_realm", `"Restricted"`})
	}
	var b strings.Builder
	for _, o := range options {
		fmt.Fprintf(&b, "%s = %s\n", o[0], o[1])
	}
	return b.String()
}

func (p Params) passwd() string {
	var b strings.Builder
	for _, u := range p.Users {
		fmt.Fprintf(&b, "%s:*:%s\n", u.Alias, u.Hash)
	}
	return b.String()
}
