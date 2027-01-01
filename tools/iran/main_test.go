package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestNetworks(t *testing.T) {
	list, err := read(strings.NewReader(strings.Join([]string{
		"2|ripencc|1798757999|168566|19700101|20261231|+0100",
		"ripencc|IR|ipv4|192.0.2.0|128|20100101|allocated",
		"ripencc|IR|ipv4|192.0.2.128|128|20100101|assigned",
		"ripencc|DE|ipv4|198.51.100.0|256|20100101|allocated",
		"ripencc|IR|ipv4|203.0.113.0|192|20100101|allocated",
		"ripencc|IR|asn|64496|1|20100101|allocated",
		"ripencc|IR|ipv6|2001:db8::|33|20100101|allocated",
		"ripencc|IR|ipv6|2001:db8:8000::|33|20100101|allocated",
	}, "\n")))
	if err != nil {
		t.Fatal(err)
	}
	want := "[192.0.2.0/24 203.0.113.0/25 203.0.113.128/26 2001:db8::/32]"
	if got := fmt.Sprint(merge(list)); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestEmptyFile(t *testing.T) {
	if _, err := read(strings.NewReader("")); err == nil {
		t.Error("an empty list would send everything through the VPN without a word")
	}
}
