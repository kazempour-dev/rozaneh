package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/device"
	"github.com/kazempour-dev/rozaneh/internal/driver"
	"github.com/kazempour-dev/rozaneh/internal/driver/xray"
	"github.com/kazempour-dev/rozaneh/internal/model"
)

func xrayAPI(ctx context.Context, port uint16, command string, args ...string) (string, error) {
	return run(ctx, "", driver.Bin+"cores/xray", append([]string{"api", command, "--server=" + driver.Local(port).String()}, args...)...)
}

// updateXrayUsers removes and adds users one by one in the running core.
func updateXrayUsers(ctx context.Context, old, wanted xray.Params) error {
	dir, err := os.MkdirTemp(runDir, "users-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	before, after := byAlias(old.Users), byAlias(wanted.Users)
	for alias, u := range before {
		if now, stays := after[alias]; stays && reflect.DeepEqual(u, now) {
			continue
		}
		for _, tag := range u.Tags {
			out, err := xrayAPI(ctx, old.APIPort, "rmu", "-tag="+tag, alias)
			if err != nil {
				return err
			}
			if !strings.Contains(out, "Removed 1 user") {
				return fmt.Errorf("xray kept a user of %s", tag)
			}
		}
	}
	for alias, u := range after {
		if was, had := before[alias]; had && reflect.DeepEqual(u, was) {
			continue
		}
		for _, tag := range u.Tags {
			file, err := wanted.UsersFile(tag, u)
			if err != nil {
				return err
			}
			path := filepath.Join(dir, file.Name)
			if err := os.WriteFile(path, file.Data, 0o600); err != nil {
				return err
			}
			out, err := xrayAPI(ctx, old.APIPort, "adu", path)
			if err != nil {
				return err
			}
			if !strings.Contains(out, "Added 1 user") {
				return fmt.Errorf("xray did not take a user of %s", tag)
			}
		}
	}
	return nil
}

func byAlias(users []xray.User) map[string]xray.User {
	m := make(map[string]xray.User, len(users))
	for _, u := range users {
		slices.Sort(u.Tags)
		m[u.Alias] = u
	}
	return m
}

var xrayServices = map[string]model.ServiceID{
	xray.TagReality: model.Reality, xray.TagXHTTP: model.XHTTP, xray.TagXHTTPHidden: model.XHTTP,
	xray.TagTrojan: model.Trojan, xray.TagTrojanWS: model.Trojan, xray.TagHysteria2: model.Hysteria2,
}

// number accepts the two forms that protobuf's JSON uses for 64-bit integers.
type number int64

func (n *number) UnmarshalJSON(data []byte) error {
	v, err := strconv.ParseInt(strings.Trim(string(data), `"`), 10, 64)
	*n = number(v)
	return err
}

func (c *counters) readXray(ctx context.Context, port uint16) error {
	out, err := xrayAPI(ctx, port, "statsquery", "-pattern=>>>traffic>>>", "-reset=true")
	if err != nil {
		return err
	}
	var stats struct {
		Stat []struct {
			Name  string `json:"name"`
			Value number `json:"value"`
		} `json:"stat"`
	}
	if err := json.Unmarshal([]byte(out), &stats); err != nil {
		return err
	}
	for _, s := range stats.Stat {
		// user>>>ALIAS>>>traffic>>>uplink or inbound>>>TAG>>>traffic>>>uplink
		parts := strings.Split(s.Name, ">>>")
		if len(parts) != 4 {
			continue
		}
		switch {
		case parts[0] == "inbound":
			if service, ok := xrayServices[parts[1]]; ok {
				c.services[service] += int64(s.Value)
			}
		case parts[0] == "user" && parts[3] == "uplink":
			c.add("", parts[1], int64(s.Value), 0)
		case parts[0] == "user":
			c.add("", parts[1], 0, int64(s.Value))
		}
	}
	return nil
}

// onlineUser is a user of Xray with the addresses of the open connections.
type onlineUser struct {
	Alias string `json:"email"`
	IPs   []struct {
		IP       string `json:"ip"`
		LastSeen number `json:"lastSeen"`
	} `json:"ips"`
}

func onlineInXray(ctx context.Context, port uint16) ([]onlineUser, error) {
	out, err := xrayAPI(ctx, port, "statsonlineiplist", "-all")
	if err != nil {
		return nil, err
	}
	var online struct {
		Users []onlineUser `json:"users"`
	}
	if err := json.Unmarshal([]byte(out), &online); err != nil {
		return nil, err
	}
	return online.Users, nil
}

// readXrayDevices counts addresses. They are hashed at once with a salt that
// exists in memory only, and never leave this function.
func (c *counters) readXrayDevices(ctx context.Context, port uint16) error {
	online, err := onlineInXray(ctx, port)
	if err != nil {
		return err
	}
	for _, u := range online {
		for _, x := range u.IPs {
			if a, err := netip.ParseAddr(strings.Trim(x.IP, "[]")); err == nil {
				c.address(u.Alias, device.Links, a, time.Unix(int64(x.LastSeen), 0))
			}
		}
	}
	return nil
}
