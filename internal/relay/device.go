package relay

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"net"
	"net/netip"
)

// Device stands for one client of an edge, so that the exit can count devices
// without learning any address. The zero value means unknown.
type Device [3]byte

// Devices are the loopback addresses from which the ingress speaks for the
// clients of edges. A service sees a different one for each device.
var Devices = netip.MustParsePrefix("127.64.0.0/10")

// source returns the loopback address of a device, or an invalid one for an unknown device.
func (d Device) source() netip.Addr {
	if d == (Device{}) {
		return netip.Addr{}
	}
	return netip.AddrFrom4([4]byte{127, 64 | d[0]&63, d[1], d[2]})
}

// disguise turns client addresses into devices. Its key exists in memory only
// and changes with every start, so nobody can turn a device back into an address.
type disguise [sha256.Size]byte

func newDisguise() disguise {
	var key disguise
	rand.Read(key[:])
	return key
}

func (key disguise) device(client net.Addr) Device {
	at, err := netip.ParseAddrPort(client.String())
	if err != nil {
		return Device{}
	}
	address := at.Addr().Unmap().WithZone("")
	if address.Is6() {
		// A device changes the second half of its address all the time.
		prefix, _ := address.Prefix(64)
		address = prefix.Addr()
	}
	mac := hmac.New(sha256.New, key[:])
	mac.Write(address.AsSlice())
	d := Device(mac.Sum(nil)[:3])
	d[0] = d[0]&63 | 64
	return d
}
