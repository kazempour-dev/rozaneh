package agent

import (
	"context"
	"os"
	"strconv"
	"strings"

	"github.com/kazempour-dev/rozaneh/internal/driver"
)

// openHostFirewall adds our public ports to ufw when the owner uses it. It
// never removes or changes a rule of the owner.
func openHostFirewall(ctx context.Context, d Desired, plans []driver.Plan) error {
	if _, err := os.Stat("/usr/sbin/ufw"); err != nil {
		return nil
	}
	status, err := run(ctx, "", "ufw", "status")
	if err != nil || !strings.HasPrefix(status, "Status: active") {
		return nil
	}
	for _, e := range d.publicPorts(plans) {
		if _, err := run(ctx, "", "ufw", "allow", strconv.Itoa(int(e.Address.Port()))+"/"+e.Network, "comment", "rozaneh"); err != nil {
			return err
		}
	}
	for _, p := range plans {
		if p.Interface == nil {
			continue
		}
		if _, err := run(ctx, "", "ufw", "route", "allow", "in", "on", p.Interface.Name, "comment", "rozaneh"); err != nil {
			return err
		}
	}
	return nil
}

// closeHostFirewall removes the rules that carry our comment.
func closeHostFirewall(ctx context.Context) error {
	if _, err := os.Stat("/usr/sbin/ufw"); err != nil {
		return nil
	}
	for {
		status, err := run(ctx, "", "ufw", "status", "numbered")
		if err != nil || !strings.HasPrefix(status, "Status: active") {
			return nil
		}
		number := ""
		for line := range strings.Lines(status) {
			if strings.HasSuffix(strings.TrimSpace(line), "# rozaneh") {
				number = strings.TrimSpace(strings.Trim(strings.SplitN(line, "]", 2)[0], "["))
			}
		}
		if number == "" {
			return nil
		}
		if _, err := run(ctx, "", "ufw", "--force", "delete", number); err != nil {
			return err
		}
	}
}
