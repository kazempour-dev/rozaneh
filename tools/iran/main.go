// Command iran turns the address statistics of RIPE into the list of networks in Iran:
//
//	go run ./tools/iran delegated-ripencc-latest internal/iran/networks.txt
package main

import (
	"bufio"
	"fmt"
	"io"
	"log"
	"math/big"
	"net/netip"
	"os"
	"slices"
	"strconv"
	"strings"
)

func main() {
	if len(os.Args) != 3 {
		log.Fatal("usage: iran <statistics of RIPE> <output>")
	}
	if err := run(os.Args[1], os.Args[2]); err != nil {
		log.Fatal(err)
	}
}

func run(from, to string) error {
	file, err := os.Open(from)
	if err != nil {
		return err
	}
	defer file.Close()
	list, err := read(file)
	if err != nil {
		return err
	}
	var b strings.Builder
	for _, p := range merge(list) {
		b.WriteString(p.String() + "\n")
	}
	return os.WriteFile(to, []byte(b.String()), 0o644) //nolint:gosec // A public list.
}

// read takes the lines registry|country|type|start|value|date|status. The value
// counts addresses for IPv4 and is the length of the prefix for IPv6.
func read(r io.Reader) ([]netip.Prefix, error) {
	var list []netip.Prefix
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		f := strings.Split(scanner.Text(), "|")
		if len(f) < 7 || f[1] != "IR" || (f[2] != "ipv4" && f[2] != "ipv6") {
			continue
		}
		start, err := netip.ParseAddr(f[3])
		if err != nil {
			return nil, err
		}
		value, err := strconv.ParseUint(f[4], 10, 32)
		if err != nil {
			return nil, err
		}
		if f[2] == "ipv6" {
			list = append(list, netip.PrefixFrom(start, int(value)).Masked()) //nolint:gosec // At most 128 in this file.
			continue
		}
		list = append(list, split(start, value)...)
	}
	if len(list) == 0 {
		return nil, fmt.Errorf("no network of Iran in the file")
	}
	return list, scanner.Err()
}

// split covers a run of addresses with the largest networks that fit.
func split(start netip.Addr, count uint64) []netip.Prefix {
	var list []netip.Prefix
	for count > 0 {
		bits := 32
		for bits > 0 {
			wider := netip.PrefixFrom(start, bits-1)
			if wider.Masked().Addr() != start || uint64(1)<<(32-bits+1) > count {
				break
			}
			bits--
		}
		list = append(list, netip.PrefixFrom(start, bits))
		count -= uint64(1) << (32 - bits)
		start = after(start, uint(32-bits)) //nolint:gosec // Between 0 and 32.
	}
	return list
}

func after(a netip.Addr, shift uint) netip.Addr {
	n := new(big.Int).SetBytes(a.AsSlice())
	n.Add(n, new(big.Int).Lsh(big.NewInt(1), shift))
	raw := make([]byte, a.BitLen()/8)
	next, _ := netip.AddrFromSlice(n.FillBytes(raw))
	return next
}

// merge sorts the networks and joins neighbours that fill a larger one.
func merge(list []netip.Prefix) []netip.Prefix {
	slices.SortFunc(list, func(a, b netip.Prefix) int {
		if c := a.Addr().Compare(b.Addr()); c != 0 {
			return c
		}
		return a.Bits() - b.Bits()
	})
	var merged []netip.Prefix
	for _, p := range list {
		if n := len(merged); n > 0 && merged[n-1].Overlaps(p) {
			continue
		}
		merged = append(merged, p)
		for n := len(merged); n > 1; n = len(merged) {
			a, b := merged[n-2], merged[n-1]
			wider := netip.PrefixFrom(a.Addr(), a.Bits()-1).Masked()
			if a.Bits() != b.Bits() || wider.Addr() != a.Addr() || !wider.Contains(b.Addr()) {
				break
			}
			merged = append(merged[:n-2], wider)
		}
	}
	return merged
}
