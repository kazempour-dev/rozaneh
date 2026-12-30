// Package slipnet writes profiles for SlipNet, an Android app that carries
// traffic inside DNS queries. The format was implemented from the description
// in the app's ConfigExporter.kt: base64 of 62 fields, separated by "|".
//
// Version 24 of the format is used, because current versions of the app read
// it and it has every field that a DNS profile needs.
package slipnet

import (
	"encoding/base64"
	"net/netip"
	"strconv"
	"strings"
)

// Transport is the kind of DNS tunnel.
type Transport string

// The transports that Rozaneh's servers offer.
const (
	VayDNS Transport = "vaydns"
	DNSTT  Transport = "dnstt"
)

// Profile is one way to reach a server through DNS.
type Profile struct {
	Transport Transport
	Name      string
	Domain    string
	// PublicKey is the Noise key of the server, in hexadecimal.
	PublicKey string
	Resolvers []netip.AddrPort
	Username  string
	Password  string
}

const (
	formatVersion = "24"
	fieldCount    = 62
	scheme        = "slipnet://"
)

// Positions of the fields that differ from the app's defaults.
const (
	fieldVersion = iota
	fieldTransport
	fieldName
	fieldDomain
	fieldResolvers
	fieldAuthoritative
	fieldKeepAlive
	fieldCongestion
	fieldListenPort
	fieldListenHost
	fieldGSO
	fieldPublicKey
	fieldUsername
	fieldPassword
	fieldSSH
)

// defaults hold what the app itself writes for a profile that changes nothing.
var defaults = map[int]string{
	fieldAuthoritative: "0", fieldKeepAlive: "5000", fieldCongestion: "bbr",
	fieldListenPort: "1080", fieldListenHost: "127.0.0.1", fieldGSO: "0", fieldSSH: "0",
	17: "22", 18: "0", 19: "127.0.0.1", 20: "0", 22: "udp", 23: "password",
	27: "0", 28: "443", 31: "0", 33: "0", 34: "0", 36: "0", 38: "0", 39: "0", 40: "1080",
	41: "0", 42: "txt", 43: "101", 44: "0.0", 45: "0", 46: "0", 47: "0", 48: "0", 49: "0",
	50: "0", 53: "8080", 55: "0", 56: "/", 57: "1", 60: "roundrobin", 61: "3",
}

// URI returns the profile as a slipnet:// link.
func (p Profile) URI() string {
	fields := make([]string, fieldCount)
	for i, v := range defaults {
		fields[i] = v
	}
	resolvers := make([]string, len(p.Resolvers))
	for i, r := range p.Resolvers {
		resolvers[i] = r.Addr().String() + ":" + strconv.Itoa(int(r.Port())) + ":0"
	}
	fields[fieldVersion] = formatVersion
	fields[fieldTransport] = string(p.Transport)
	fields[fieldName] = sanitize(p.Name)
	fields[fieldDomain] = sanitize(p.Domain)
	fields[fieldResolvers] = strings.Join(resolvers, ",")
	fields[fieldPublicKey] = sanitize(p.PublicKey)
	fields[fieldUsername] = sanitize(p.Username)
	fields[fieldPassword] = sanitize(p.Password)
	return scheme + base64.StdEncoding.EncodeToString([]byte(strings.Join(fields, "|")))
}

// sanitize drops the separator, as the app does, so that no value can move the others.
func sanitize(value string) string { return strings.ReplaceAll(value, "|", "") }
