// Package driver defines what a core or tunnel hands to the agent: files and
// units, computed from typed parameters. Drivers do no I/O.
package driver

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/netip"
	"regexp"

	"github.com/kazempour-dev/rozaneh/internal/unit"
)

// Bin is the folder of the running version, with Rozaneh and its cores.
const Bin = "/opt/rozaneh/current/"

// File is one configuration file. It belongs to root.
type File struct {
	Name string
	Data []byte
	// Live files are read again by the running core, so a change needs no restart.
	Live bool
}

// Plan is everything that one service needs to run.
type Plan struct {
	Unit  unit.Unit
	Files []File
	// Listen names the addresses that must accept connections or packets when the unit is healthy.
	Listen []Endpoint
	// Check is a command that tests the configuration before it is used.
	Check []string
	// Interface is the network interface that the core creates, if any.
	Interface *Interface
	// Packages come from the distribution.
	Packages []string
}

// Endpoint is a local address of a service.
type Endpoint struct {
	Network string         `json:"network"`
	Address netip.AddrPort `json:"address"`
}

// Interface is a VPN interface and its network.
type Interface struct {
	Name     string
	Prefixes []netip.Prefix
	MTU      int
	// AWG is set when the agent has to configure the interface through the core's socket.
	AWG string
}

// Service is implemented by the parameters of each core.
type Service interface {
	Validate() error
	Render() (Plan, error)
}

// JSON encodes a typed configuration.
func JSON(name string, live bool, config any) (File, error) {
	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return File{}, fmt.Errorf("encode %s: %w", name, err)
	}
	return File{Name: name, Data: data, Live: live}, nil
}

var (
	aliasPattern  = regexp.MustCompile(`^[a-z0-9]{1,32}$`)
	secretPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{16,64}$`)
	domainPattern = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]([a-z0-9-]{0,61}[a-z0-9])$`)
	// passwordPattern also allows passwords that an owner has thought up. It leaves out everything with a meaning in a file or a link.
	passwordPattern = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9_.@!+=-]{7,63}$`)
	pathPattern     = regexp.MustCompile(`^/[A-Za-z0-9/_-]{4,80}$`)
)

// CheckAlias accepts the names of users and edges, random or chosen.
func CheckAlias(s string) error { return check(aliasPattern, "name", s) }

// CheckSecret accepts generated passwords.
func CheckSecret(s string) error {
	if !secretPattern.MatchString(s) {
		return fmt.Errorf("invalid secret")
	}
	return nil
}

// CheckPassword accepts the passwords of users, generated or chosen.
func CheckPassword(s string) error {
	if !passwordPattern.MatchString(s) {
		return fmt.Errorf("invalid password")
	}
	return nil
}

// CheckDomain accepts lower-case domain names.
func CheckDomain(s string) error {
	if len(s) > 253 {
		return fmt.Errorf("invalid domain")
	}
	return check(domainPattern, "domain", s)
}

// CheckPath accepts the generated paths of HTTP services.
func CheckPath(s string) error { return check(pathPattern, "path", s) }

// CheckPort accepts every port but zero.
func CheckPort(p uint16) error {
	if p == 0 {
		return fmt.Errorf("port missing")
	}
	return nil
}

func check(p *regexp.Regexp, what, s string) error {
	if !p.MatchString(s) {
		return fmt.Errorf("invalid %s: %q", what, s)
	}
	return nil
}

// Local returns an address on the loopback interface.
func Local(port uint16) netip.AddrPort {
	return netip.AddrPortFrom(netip.AddrFrom4([4]byte{127, 0, 0, 1}), port)
}

// LiveDir holds the files that a running core reads again by itself.
const LiveDir = "/var/lib/rozaneh-live/"

// LivePath returns the path of a live file of the unit.
func LivePath(unitName, file string) string { return LiveDir + unitName + "/" + file }

// Network is the pair of private networks of one VPN service.
type Network struct {
	V4 netip.Prefix `json:"v4"`
	V6 netip.Prefix `json:"v6"`
}

// Validate checks that both networks are private, so that they cannot hide public addresses.
func (n Network) Validate() error {
	if !n.V4.IsValid() || !n.V6.IsValid() || !n.V4.Addr().Is4() || !n.V6.Addr().Is6() ||
		!n.V4.Addr().IsPrivate() || !n.V6.Addr().IsPrivate() || n.V4.Bits() > 28 || n.V6.Bits() > 112 {
		return fmt.Errorf("invalid VPN network")
	}
	return nil
}

// Server returns the server's own address in both networks.
func (n Network) Server() []netip.Prefix {
	return []netip.Prefix{
		netip.PrefixFrom(n.V4.Masked().Addr().Next(), n.V4.Bits()),
		netip.PrefixFrom(n.V6.Masked().Addr().Next(), n.V6.Bits()),
	}
}

// Host returns the addresses of the user with the given slot.
func (n Network) Host(slot int) (v4, v6 netip.Addr, err error) {
	if slot < 0 || slot+2 >= 1<<(32-n.V4.Bits())-1 {
		return v4, v6, fmt.Errorf("the VPN network is full")
	}
	four, six := n.V4.Masked().Addr().As4(), n.V6.Masked().Addr().As16()
	offset := uint32(slot + 2)
	binary.BigEndian.PutUint32(four[:], binary.BigEndian.Uint32(four[:])+offset)
	binary.BigEndian.PutUint32(six[12:], binary.BigEndian.Uint32(six[12:])+offset)
	return netip.AddrFrom4(four), netip.AddrFrom16(six), nil
}
