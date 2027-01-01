// Package iran knows which sites belong to Iran, so that apps can open them without the VPN.
package iran

import (
	_ "embed"
	"net/netip"
	"strings"
)

// Domain is the ending of names that belong to Iran.
const Domain = "ir"

// The file comes from the public statistics of RIPE; tools/iran renews it.
//
//go:embed networks.txt
var file string

// Networks lists the address ranges of networks in Iran.
var Networks = read(file)

func read(text string) []netip.Prefix {
	var list []netip.Prefix
	for line := range strings.FieldsSeq(text) {
		list = append(list, netip.MustParsePrefix(line))
	}
	return list
}
