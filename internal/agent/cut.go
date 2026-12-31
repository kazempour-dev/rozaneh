package agent

import (
	"context"
	"errors"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"github.com/kazempour-dev/rozaneh/internal/driver/ocserv"
	"github.com/kazempour-dev/rozaneh/internal/driver/xray"
)

// errCut names no address, unlike the message of the program.
var errCut = errors.New("the open connections of a user could not be closed")

// cutOff ends the open connections of everybody who may no longer connect or
// has new secrets. The cores check users only when a connection begins.
// AmneziaWG and the proxy of the DNS path do this by themselves.
func cutOff(ctx context.Context, old, wanted Desired) error {
	var errs []error
	if old.Xray != nil && wanted.Xray != nil {
		errs = append(errs, cutXray(ctx, *wanted.Xray, lostXray(old.Xray.Users, wanted.Xray.Users)))
	}
	if old.OpenConnect != nil && wanted.OpenConnect != nil {
		before, after := map[string]string{}, map[string]string{}
		for _, u := range old.OpenConnect.Users {
			before[u.Alias] = u.Hash
		}
		for _, u := range wanted.OpenConnect.Users {
			after[u.Alias] = u.Hash
		}
		errs = append(errs, cutOcserv(ctx, lost(before, after)))
	}
	for _, p := range wanted.OpenVPN {
		for _, q := range old.OpenVPN {
			if q.Protocol != p.Protocol {
				continue
			}
			before, after := map[string]string{}, map[string]string{}
			for _, u := range q.Users {
				before[u.Alias] = u.Hash
			}
			for _, u := range p.Users {
				after[u.Alias] = u.Hash
			}
			errs = append(errs, cutOpenVPN(ctx, p.UnitName(), lost(before, after)))
		}
	}
	return errors.Join(errs...)
}

// lost lists who is gone or has another secret.
func lost(before, after map[string]string) []string {
	var list []string
	for alias, secret := range before {
		if after[alias] != secret {
			list = append(list, alias)
		}
	}
	return list
}

// lostXray lists who has lost a way or has other secrets.
func lostXray(before, after []xray.User) []string {
	now := byAlias(after)
	var list []string
	for _, u := range before {
		next, stays := now[u.Alias]
		if !stays || next.UUID != u.UUID || next.Password != u.Password ||
			slices.ContainsFunc(u.Tags, func(tag string) bool { return !slices.Contains(next.Tags, tag) }) {
			list = append(list, u.Alias)
		}
	}
	return list
}

// cutXray closes the TCP connections that come from the addresses of the users.
// Others behind the same address connect again by themselves. Xray itself ends
// Hysteria 2 when it removes a user.
func cutXray(ctx context.Context, p xray.Params, aliases []string) error {
	if len(aliases) == 0 {
		return nil
	}
	online, err := onlineInXray(ctx, p.APIPort)
	if err != nil {
		return err
	}
	var from, ports []string
	for _, u := range online {
		if !slices.Contains(aliases, u.Alias) {
			continue
		}
		for _, x := range u.IPs {
			if a, err := netip.ParseAddr(strings.Trim(x.IP, "[]")); err == nil {
				from = append(from, "dst = ["+a.Unmap().String()+"]")
			}
		}
	}
	for _, port := range p.TCPPorts() {
		ports = append(ports, "sport = :"+strconv.Itoa(int(port)))
	}
	if len(from) == 0 || len(ports) == 0 {
		return nil
	}
	_, err = run(ctx, "", "ss", "--kill", "--no-header", "--numeric", "--tcp",
		"( "+strings.Join(ports, " or ")+" ) and ( "+strings.Join(from, " or ")+" )")
	if err != nil {
		return errCut
	}
	return nil
}

func cutOcserv(ctx context.Context, aliases []string) error {
	if len(aliases) == 0 {
		return nil
	}
	sessions, err := ocservSessions(ctx)
	if err != nil {
		return err
	}
	for _, s := range sessions {
		if !slices.Contains(aliases, s.Username) {
			continue
		}
		if _, err := run(ctx, "", "occtl", "-s", ocserv.Control, "disconnect", "id", strconv.Itoa(s.ID)); err != nil {
			return errCut
		}
	}
	return nil
}

func cutOpenVPN(ctx context.Context, unitName string, aliases []string) error {
	if len(aliases) == 0 {
		return nil
	}
	commands := make([]string, len(aliases))
	for i, alias := range aliases {
		// Each client has its alias as the common name. OpenVPN answers with an error when nobody has it.
		commands[i] = "kill " + alias
	}
	_, err := manageOpenVPN(ctx, unitName, commands...)
	return err
}
