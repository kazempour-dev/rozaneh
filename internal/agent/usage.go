package agent

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/device"
	"github.com/kazempour-dev/rozaneh/internal/dnspath"
	"github.com/kazempour-dev/rozaneh/internal/driver"
	"github.com/kazempour-dev/rozaneh/internal/driver/awg"
	"github.com/kazempour-dev/rozaneh/internal/driver/dns"
	"github.com/kazempour-dev/rozaneh/internal/driver/mtproto"
	"github.com/kazempour-dev/rozaneh/internal/driver/ocserv"
	"github.com/kazempour-dev/rozaneh/internal/driver/openvpn"
	"github.com/kazempour-dev/rozaneh/internal/model"
	proxy "github.com/kazempour-dev/rozaneh/internal/mtproto"
)

// Usage is what one user has moved since the last question, and how many
// devices are connected now.
type Usage struct {
	Up      int64 `json:"up"`
	Down    int64 `json:"down"`
	Devices int   `json:"devices"`
	// Fresh devices have done something lately. Only they count against the limit.
	Fresh int `json:"fresh"`
	// Relayed devices come through a server in Iran.
	Relayed int `json:"relayed"`
	// List describes each of them.
	List []device.Online `json:"list,omitempty"`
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
	// told lists the counters that have answered this time.
	told map[string]bool
	// heard is when the user of a session has sent something.
	heard map[string]time.Time
	sum   map[string]*Usage
	salt  [32]byte
	seen  map[string]map[mark]sighting
	// before is what was seen the last time.
	before map[string]map[mark]sighting
	met    meetings
	// services sums up the traffic by service, without users.
	services map[model.ServiceID]int64
}

const countersFile = runDir + "counters.json"

func (c *counters) start() {
	if c.met != nil {
		return
	}
	c.met = meetings{}
	rand.Read(c.salt[:])
}

func (c *counters) begin() {
	c.start()
	if c.last == nil {
		c.last, c.heard = map[string][2]int64{}, map[string]time.Time{}
		// The file lives as long as the cores do: until the next start of the system.
		if data, err := os.ReadFile(countersFile); err == nil {
			_ = json.Unmarshal(data, &c.last)
		}
	}
	c.sum = map[string]*Usage{}
	c.told = map[string]bool{}
	c.before, c.seen = c.seen, carry(c.seen)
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

// total takes a growing counter of one session and reports whether the user has
// sent something lately. Apps send a sign of life while they are connected, but
// the cores keep a session for minutes after its app is gone.
func (c *counters) total(service model.ServiceID, key, alias string, up, down int64) (alive bool) {
	old, known := c.last[key]
	if up < old[0] || down < old[1] {
		old, known = [2]int64{}, false
	}
	if !known || up > old[0] {
		c.heard[key] = time.Now()
	}
	c.last[key], c.told[key] = [2]int64{up, down}, true
	c.add(service, alias, up-old[0], down-old[1])
	return time.Since(c.heard[key]) < freshTime
}

// forget drops the counters of sessions that have ended.
func (c *counters) forget(prefix string) {
	for key := range c.last {
		if strings.HasPrefix(key, prefix) && !c.told[key] {
			delete(c.last, key)
			delete(c.heard, key)
		}
	}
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
	if d.Telegram != nil {
		errs = append(errs, c.readTelegram(ctx))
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
		result[alias] = *u
	}
	for alias, seen := range c.seen {
		u := result[alias]
		u.Devices = tally(seen, func(s sighting) bool { return !s.gone })
		u.Fresh = tally(seen, func(s sighting) bool { return s.fresh })
		u.Relayed = tally(seen, func(s sighting) bool { return s.relayed && !s.gone })
		u.List = c.list(alias)
		result[alias] = u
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
		alive := c.total(model.AmneziaWG, "awg/"+p.Alias, p.Alias, counter.Up, counter.Down)
		if alive && time.Since(counter.Handshake) < 3*time.Minute {
			c.session(p.Alias, "awg", model.AmneziaWG, counter.Endpoint, device.Kind{})
		}
	}
	c.forget("awg/")
	return nil
}

type ocservSession struct {
	ID       int    `json:"ID"`
	Username string `json:"Username"`
	From     string `json:"Remote IP"`
	App      string `json:"User-Agent"`
	RX       string `json:"RX"`
	TX       string `json:"TX"`
}

func ocservSessions(ctx context.Context) ([]ocservSession, error) {
	out, err := run(ctx, "", "occtl", "-s", ocserv.Control, "--json", "show", "users")
	if err != nil || strings.TrimSpace(out) == "" {
		return nil, err
	}
	var sessions []ocservSession
	if err := json.Unmarshal([]byte(out), &sessions); err != nil {
		return nil, fmt.Errorf("read the sessions of ocserv: %w", err)
	}
	return sessions, nil
}

func (c *counters) readOcserv(ctx context.Context) error {
	sessions, err := ocservSessions(ctx)
	if err != nil {
		return err
	}
	for _, s := range sessions {
		up, _ := strconv.ParseInt(s.RX, 10, 64)
		down, _ := strconv.ParseInt(s.TX, 10, 64)
		key := "ocserv/" + strconv.Itoa(s.ID)
		if c.total(model.OpenConnect, key, s.Username, up, down) {
			c.session(s.Username, key, model.OpenConnect, s.From, device.Recognise(s.App))
		}
	}
	c.forget("ocserv/")
	return nil
}

// manageOpenVPN sends commands to the management socket and returns the answers.
func manageOpenVPN(ctx context.Context, unitName string, commands ...string) ([]string, error) {
	conn, err := (&net.Dialer{}).DialContext(ctx, "unix", openvpn.Control(unitName))
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	return converse(conn, commands)
}

// converse waits for the end of each answer, because OpenVPN drops what it has
// not sent yet when the other side leaves.
func converse(conn io.ReadWriter, commands []string) ([]string, error) {
	var lines []string
	scanner := bufio.NewScanner(conn)
	for _, command := range commands {
		if _, err := io.WriteString(conn, command+"\n"); err != nil {
			return nil, err
		}
		for {
			if !scanner.Scan() {
				return nil, errors.Join(io.ErrUnexpectedEOF, scanner.Err())
			}
			line := scanner.Text()
			if line == "END" || strings.HasPrefix(line, "SUCCESS:") || strings.HasPrefix(line, "ERROR:") {
				break
			}
			lines = append(lines, line)
		}
	}
	return lines, nil
}

func (c *counters) readOpenVPN(ctx context.Context, unitName string) error {
	lines, err := manageOpenVPN(ctx, unitName, "status 3")
	if err != nil {
		return err
	}
	for _, line := range lines {
		// CLIENT_LIST, name, address, IPv4, IPv6, received, sent, since, since, user, client ID, ...
		f := strings.Split(line, "\t")
		if len(f) < 11 || f[0] != "CLIENT_LIST" {
			continue
		}
		up, _ := strconv.ParseInt(f[5], 10, 64)
		down, _ := strconv.ParseInt(f[6], 10, 64)
		key := unitName + "/" + f[10]
		if c.total(model.OpenVPN, key, f[9], up, down) {
			c.session(f[9], key, model.OpenVPN, f[2], device.Kind{})
		}
	}
	c.forget(unitName + "/")
	return nil
}

// askUsage reads what one of Rozaneh's own proxies tells on its socket.
func askUsage(ctx context.Context, socket string, usage any) error {
	client := http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socket)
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
	return json.NewDecoder(response.Body).Decode(usage)
}

func (c *counters) readTelegram(ctx context.Context) error {
	var usage map[string]proxy.Usage
	if err := askUsage(ctx, mtproto.Control, &usage); err != nil {
		return err
	}
	for name, u := range usage {
		c.add(model.Telegram, name, u.Up, u.Down)
		for address, last := range u.Addresses {
			c.address(name, device.Way(model.Telegram), address, last)
		}
	}
	return nil
}

func (c *counters) readProxy(ctx context.Context) error {
	var usage map[string]dnspath.Usage
	if err := askUsage(ctx, "/run/"+dns.ProxyUnit+"/control.sock", &usage); err != nil {
		return err
	}
	for name, u := range usage {
		c.add(model.DNS, name, u.Up, u.Down)
		// Resolvers hide who asks, so all devices on this path count as one.
		if u.Connected {
			c.session(name, "dns", model.DNS, "", device.Kind{})
		}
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
