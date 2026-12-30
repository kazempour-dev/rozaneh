package agent

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/dnspath"
	"github.com/kazempour-dev/rozaneh/internal/driver"
	"github.com/kazempour-dev/rozaneh/internal/driver/awg"
	"github.com/kazempour-dev/rozaneh/internal/driver/dns"
	"github.com/kazempour-dev/rozaneh/internal/driver/ocserv"
	"github.com/kazempour-dev/rozaneh/internal/driver/openvpn"
	"github.com/kazempour-dev/rozaneh/internal/model"
)

// Usage is what one user has moved since the last question, and how many
// devices are connected now.
type Usage struct {
	Up      int64 `json:"up"`
	Down    int64 `json:"down"`
	Devices int   `json:"devices"`
}

// Traffic is what has moved since the last question.
type Traffic struct {
	Users    map[string]Usage          `json:"users"`
	Services map[model.ServiceID]int64 `json:"services"`
}

// counters turn growing totals of the cores into differences.
type counters struct {
	mu   sync.Mutex
	last map[string][2]int64
	sum  map[string]*Usage
	salt [32]byte
	seen map[string]map[[32]byte]struct{}
	// services sums up the traffic by service, without users.
	services map[model.ServiceID]int64
}

const countersFile = runDir + "counters.json"

func (c *counters) begin() {
	if c.last == nil {
		c.last = map[string][2]int64{}
		rand.Read(c.salt[:])
		// The file lives as long as the cores do: until the next start of the system.
		if data, err := os.ReadFile(countersFile); err == nil {
			_ = json.Unmarshal(data, &c.last)
		}
	}
	c.sum = map[string]*Usage{}
	c.seen = map[string]map[[32]byte]struct{}{}
	c.services = map[model.ServiceID]int64{}
}

func (c *counters) add(service model.ServiceID, alias string, up, down int64) {
	if service != "" {
		c.services[service] += up + down
	}
	u := c.sum[alias]
	if u == nil {
		u = &Usage{}
		c.sum[alias] = u
	}
	u.Up += up
	u.Down += down
}

// total takes a growing counter of one session.
func (c *counters) total(service model.ServiceID, key, alias string, up, down int64) {
	old := c.last[key]
	if up < old[0] || down < old[1] {
		old = [2]int64{}
	}
	c.last[key] = [2]int64{up, down}
	c.add(service, alias, up-old[0], down-old[1])
}

func (c *counters) device(alias, address string) {
	hash := sha256.Sum256(append(c.salt[:], address...))
	if c.seen[alias] == nil {
		c.seen[alias] = map[[32]byte]struct{}{}
	}
	c.seen[alias][hash] = struct{}{}
}

// Usage asks every running core. A core that does not answer is skipped until
// the next time; its counters go on meanwhile.
func (a *Agent) Usage(ctx context.Context) (Traffic, error) {
	a.mu.Lock()
	d := a.current
	a.mu.Unlock()
	c := &a.usage
	c.mu.Lock()
	defer c.mu.Unlock()
	c.begin()
	var errs []error
	if d.Xray != nil {
		errs = append(errs, c.readXray(ctx, d.Xray.APIPort), c.readXrayDevices(ctx, d.Xray.APIPort))
	}
	if d.AmneziaWG != nil {
		errs = append(errs, c.readAWG(ctx, d.AmneziaWG.Peers))
	}
	if d.OpenConnect != nil {
		errs = append(errs, c.readOcserv(ctx))
	}
	for _, p := range d.OpenVPN {
		errs = append(errs, c.readOpenVPN(ctx, p.UnitName()))
	}
	if d.DNS != nil {
		errs = append(errs, c.readProxy(ctx))
	}
	data, err := json.Marshal(c.last)
	if err == nil {
		err = writeFile(countersFile, data, 0o600, "")
	}
	errs = append(errs, err)

	result := make(map[string]Usage, len(c.sum))
	for alias, u := range c.sum {
		u.Devices = max(u.Devices, len(c.seen[alias]))
		result[alias] = *u
	}
	for alias, devices := range c.seen {
		if _, ok := result[alias]; !ok {
			result[alias] = Usage{Devices: len(devices)}
		}
	}
	return Traffic{Users: result, Services: c.services}, errors.Join(errs...)
}

func (c *counters) readAWG(ctx context.Context, peers []awg.Peer) error {
	list, err := awg.Counters(ctx, awg.Socket)
	if err != nil {
		return err
	}
	for _, p := range peers {
		counter, ok := list[p.PublicKey]
		if !ok {
			continue
		}
		c.total(model.AmneziaWG, "awg/"+p.Alias, p.Alias, counter.Up, counter.Down)
		if time.Since(counter.Handshake) < 3*time.Minute {
			c.device(p.Alias, "awg")
		}
	}
	return nil
}

func (c *counters) readOcserv(ctx context.Context) error {
	out, err := run(ctx, "", "occtl", "-s", ocserv.Control, "--json", "show", "users")
	if err != nil {
		return err
	}
	var sessions []struct {
		ID       int    `json:"ID"`
		Username string `json:"Username"`
		RX       string `json:"RX"`
		TX       string `json:"TX"`
	}
	if strings.TrimSpace(out) == "" {
		return nil
	}
	if err := json.Unmarshal([]byte(out), &sessions); err != nil {
		return fmt.Errorf("read the sessions of ocserv: %w", err)
	}
	for _, s := range sessions {
		up, _ := strconv.ParseInt(s.RX, 10, 64)
		down, _ := strconv.ParseInt(s.TX, 10, 64)
		session := "ocserv/" + strconv.Itoa(s.ID)
		c.total(model.OpenConnect, session, s.Username, up, down)
		c.device(s.Username, session)
	}
	return nil
}

func (c *counters) readOpenVPN(ctx context.Context, unitName string) error {
	conn, err := (&net.Dialer{}).DialContext(ctx, "unix", openvpn.Control(unitName))
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := conn.Write([]byte("status 3\nquit\n")); err != nil {
		return err
	}
	scanner := bufio.NewScanner(conn)
	for scanner.Scan() {
		// CLIENT_LIST, name, address, IPv4, IPv6, received, sent, since, since, user, client ID, ...
		f := strings.Split(scanner.Text(), "\t")
		if len(f) < 11 || f[0] != "CLIENT_LIST" {
			continue
		}
		up, _ := strconv.ParseInt(f[5], 10, 64)
		down, _ := strconv.ParseInt(f[6], 10, 64)
		session := unitName + "/" + f[10]
		c.total(model.OpenVPN, session, f[9], up, down)
		c.device(f[9], session)
	}
	return scanner.Err()
}

func (c *counters) readProxy(ctx context.Context) error {
	client := http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", "/run/"+dns.ProxyUnit+"/control.sock")
		},
	}}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://proxy/usage", nil)
	if err != nil {
		return err
	}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	var usage map[string]dnspath.Usage
	if err := json.NewDecoder(response.Body).Decode(&usage); err != nil {
		return err
	}
	for name, u := range usage {
		c.add(model.DNS, name, u.Up, u.Down)
	}
	return nil
}

// Services tells which units run now.
func (a *Agent) Services(ctx context.Context) map[string]bool {
	a.mu.Lock()
	plans, err := a.current.plans()
	a.mu.Unlock()
	state := map[string]bool{}
	if err != nil {
		return state
	}
	for _, p := range plans {
		healthy := active(ctx, p.Unit.Name)
		for _, e := range p.Listen {
			healthy = healthy && listening(e.Network, e.Address)
		}
		state[p.Unit.Name] = healthy
	}
	return state
}

// KeepInterfaces repairs an interface whose core was restarted by systemd.
func (a *Agent) KeepInterfaces(ctx context.Context) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.current.AmneziaWG == nil {
		return nil
	}
	plan, err := a.current.AmneziaWG.Render()
	if err != nil {
		return err
	}
	return configureInterface(ctx, *plan.Interface, plan.Files)
}

// HostFirewall is the port list that a cloud provider's firewall must allow.
func (d Desired) publicPorts(plans []driver.Plan) []driver.Endpoint {
	list := append([]driver.Endpoint(nil), d.OpenPorts...)
	for _, p := range plans {
		for _, e := range p.Listen {
			if !e.Address.Addr().IsLoopback() {
				list = append(list, e)
			}
		}
	}
	if d.OpenConnect != nil {
		list = append(list, driver.Endpoint{Network: "udp", Address: driver.Local(d.OpenConnect.Port)}, driver.Endpoint{Network: "tcp", Address: driver.Local(d.OpenConnect.Port)})
	}
	if d.AmneziaWG != nil {
		list = append(list, driver.Endpoint{Network: "udp", Address: driver.Local(d.AmneziaWG.Port)})
	}
	return list
}
