// Package mtproto runs Rozaneh's own proxy for the Telegram app.
package mtproto

import (
	"errors"
	"net"
	"net/netip"
	"strconv"

	"github.com/kazempour-dev/rozaneh/internal/driver"
	"github.com/kazempour-dev/rozaneh/internal/mtproto"
	"github.com/kazempour-dev/rozaneh/internal/unit"
)

const (
	// UnitName is the name of the systemd unit.
	UnitName = "rozaneh-telegram"
	// SystemUser runs the proxy, so that the firewall can recognise its connections.
	SystemUser = "rozaneh-tg"
	// Control is the socket on which the proxy tells the traffic of its users.
	Control    = "/run/" + UnitName + "/control.sock"
	configFile = "telegram.json"
)

// Params describe the proxy.
type Params struct {
	Port  uint16         `json:"port"`
	Site  string         `json:"site"`
	Users []mtproto.User `json:"users"`
}

// Validate implements driver.Service.
func (p Params) Validate() error {
	errs := []error{driver.CheckPort(p.Port)}
	host, port, err := net.SplitHostPort(p.Site)
	if err != nil {
		return err
	}
	if number, err := strconv.ParseUint(port, 10, 16); err != nil || number == 0 {
		errs = append(errs, errors.New("the site of the Telegram proxy has no port"))
	}
	errs = append(errs, driver.CheckDomain(host))
	for _, u := range p.Users {
		_, err := mtproto.ParseSecret(u.Secret)
		errs = append(errs, driver.CheckAlias(u.Name), err)
	}
	return errors.Join(errs...)
}

// Render implements driver.Service.
func (p Params) Render() (driver.Plan, error) {
	file, err := driver.JSON(configFile, true, mtproto.Config{Control: Control, Site: p.Site, Users: p.Users})
	if err != nil {
		return driver.Plan{}, err
	}
	return driver.Plan{
		Unit: unit.Unit{
			Name: UnitName, Description: "Proxy for Telegram", User: SystemUser, Runtime: UnitName,
			Exec: []unit.Arg{
				unit.Text(driver.Bin + "rozaneh"), unit.Text("telegram-proxy"), unit.Text(strconv.Itoa(int(p.Port))),
				unit.Text(driver.LivePath(UnitName, file.Name)),
			},
			Capabilities: []string{"CAP_NET_BIND_SERVICE"},
		},
		Files:  []driver.File{file},
		Listen: []driver.Endpoint{{Network: "tcp", Address: netip.AddrPortFrom(netip.IPv6Unspecified(), p.Port)}},
	}, nil
}
