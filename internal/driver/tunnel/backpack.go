package tunnel

import (
	"fmt"
	"net"
	"strconv"
	"strings"

	"github.com/kazempour-dev/rozaneh/internal/driver"
	"github.com/kazempour-dev/rozaneh/internal/unit"
)

// carriers are the transports and disguises of BackPack.
var carriers = map[Carrier]struct{ transport, encryption string }{
	Stealth: {"tcpmux", "stealth+"},
	Upload:  {"tcpmux", "scrap"},
	Socket:  {"wssmux", "stealth+"},
}

// renderBackPack writes BackPack's TOML. All values were validated: they contain no quotes or line breaks.
//
// The end at the exit opens every address that the edge names. The unit therefore
// runs as a user whom the firewall lets reach the edge and the ingress only.
func renderBackPack(p Params) (driver.Plan, error) {
	look, ok := carriers[p.Carrier]
	if !ok {
		look = carriers[Stealth]
	}
	var b strings.Builder
	if p.OnEdge {
		fmt.Fprintf(&b, "[server]\nbind_addr = %q\nheartbeat = 10\nports = [%q]\n",
			":"+strconv.Itoa(int(p.Port)), p.EntryAddress().String()+"="+driver.Local(p.Ingress).String())
	} else {
		fmt.Fprintf(&b, "[client]\nremote_addr = %q\nconnection_pool = 4\nretry_interval = 2\ndial_timeout = 8\n",
			net.JoinHostPort(p.Remote, strconv.Itoa(int(p.Port))))
	}
	fmt.Fprintf(&b, "transport = %q\nencryption = %q\ntoken = %q\n", look.transport, look.encryption, p.Secret)
	b.WriteString("log_level = \"error\"\nskip_optz = true\nnodelay = true\nmux_version = 2\nweb_port = 0\nsniffer = false\n")
	return driver.Plan{
		Unit: unit.Unit{
			User: BackPackUser,
			Exec: core("backpack", unit.Text("-c"), unit.Credential("backpack.toml")),
		},
		Files: []driver.File{{Name: "backpack.toml", Data: []byte(b.String())}},
	}, nil
}
