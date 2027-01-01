package main

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/miekg/dns"
)

type record struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Name    string `json:"name"`
	Content string `json:"content"`
	Proxied bool   `json:"proxied"`
	TTL     int    `json:"ttl"`
}

// records is the whole DNS tree of the bench. The API of the CDN edits it.
type records struct {
	mu    sync.Mutex
	list  []record
	next  int
	self  string
	front string
}

func newRecords(self, front string) *records {
	d := &records{self: self, front: front}
	d.add(record{Type: "NS", Name: "", Content: "ns.bench"})
	for _, name := range []string{"ns.bench", "site.bench", "secret-site.bench", "target.bench", "api.cdn.bench", "acme.bench", "telegram.bench", "ads.bench", "harm.bench"} {
		d.add(record{Type: "A", Name: name, Content: self})
	}
	return d
}

func (d *records) add(r record) record {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.next++
	r.ID = strconv.Itoa(d.next)
	d.list = append(d.list, r)
	return r
}

func (d *records) find(match func(record) bool) []record {
	d.mu.Lock()
	defer d.mu.Unlock()
	var found []record
	for _, r := range d.list {
		if match(r) {
			found = append(found, r)
		}
	}
	return found
}

func (d *records) serveDNS(network string) error {
	return (&dns.Server{Addr: d.self + ":53", Net: network, Handler: dns.HandlerFunc(d.answer)}).ListenAndServe()
}

// answer plays the root, all registries and all ordinary name servers at once.
func (d *records) answer(w dns.ResponseWriter, q *dns.Msg) {
	m := new(dns.Msg).SetReply(q)
	m.Authoritative = true
	name := strings.ToLower(strings.TrimSuffix(q.Question[0].Name, "."))
	kind := q.Question[0].Qtype
	if d.refer(m, name) {
		_ = w.WriteMsg(m)
		return
	}
	same := d.find(func(r record) bool { return strings.EqualFold(r.Name, name) })
	for _, r := range same {
		content := r.Content
		if r.Proxied {
			content = d.front
		}
		if r.Type == "TXT" && !strings.HasPrefix(content, `"`) {
			content = strconv.Quote(content)
		}
		if dns.StringToType[r.Type] == kind {
			if rr, err := dns.NewRR(fmt.Sprintf("%s 5 IN %s %s", q.Question[0].Name, r.Type, content)); err == nil {
				m.Answer = append(m.Answer, rr)
			}
		}
	}
	zone := name
	if parts := strings.Split(name, "."); len(parts) > 2 {
		zone = strings.Join(parts[len(parts)-2:], ".")
	}
	if kind == dns.TypeNS && name == zone && len(m.Answer) == 0 {
		if ns, err := dns.NewRR(dns.Fqdn(zone) + " 5 IN NS ns.bench."); err == nil {
			m.Answer = append(m.Answer, ns)
		}
	}
	soa, err := dns.NewRR(dns.Fqdn(zone) + " 5 IN SOA ns.bench. root.bench. 1 5 5 5 5")
	if err == nil && len(m.Answer) == 0 {
		if kind == dns.TypeSOA && name == zone {
			m.Answer = append(m.Answer, soa)
		} else {
			m.Ns = append(m.Ns, soa)
		}
		if len(same) == 0 && name != zone && name != "" {
			m.Rcode = dns.RcodeNameError
		}
	}
	_ = w.WriteMsg(m)
}

// refer sends resolvers to the name server of a delegated domain.
func (d *records) refer(m *dns.Msg, name string) bool {
	delegations := d.find(func(r record) bool {
		return r.Type == "NS" && r.Name != "" && (name == r.Name || strings.HasSuffix(name, "."+r.Name))
	})
	if len(delegations) == 0 {
		return false
	}
	m.Authoritative = false
	for _, r := range delegations {
		ns, err := dns.NewRR(dns.Fqdn(r.Name) + " 5 IN NS " + dns.Fqdn(r.Content))
		if err != nil {
			continue
		}
		m.Ns = append(m.Ns, ns)
		for _, glue := range d.find(func(g record) bool { return g.Type == "A" && g.Name == r.Content }) {
			if a, err := dns.NewRR(dns.Fqdn(glue.Name) + " 5 IN A " + glue.Content); err == nil {
				m.Extra = append(m.Extra, a)
			}
		}
	}
	return true
}

const token = "bench-token"

// api plays the few calls of Cloudflare's API that Rozaneh uses.
func (d *records) api() http.Handler {
	mux := http.NewServeMux()
	reply := func(w http.ResponseWriter, status int, result any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]any{"success": status < 300, "errors": []any{}, "messages": []any{}, "result": result})
	}
	guarded := func(pattern string, handler http.HandlerFunc) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer "+token {
				reply(w, http.StatusForbidden, nil)
				return
			}
			handler(w, r)
		})
	}
	mux.HandleFunc("GET /client/v4/ips", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, http.StatusOK, map[string]any{"ipv4_cidrs": []string{d.front + "/32", "11.9.0.0/24"}, "ipv6_cidrs": []string{}})
	})
	guarded("GET /client/v4/zones", func(w http.ResponseWriter, r *http.Request) {
		result := []map[string]string{}
		if name := r.URL.Query().Get("name"); strings.Count(name, ".") == 1 && strings.HasPrefix(name, "hidden") {
			result = append(result, map[string]string{"id": "zone-" + name, "name": name})
		}
		reply(w, http.StatusOK, result)
	})
	guarded("GET /client/v4/zones/{zone}/dns_records", func(w http.ResponseWriter, r *http.Request) {
		zone, name := strings.TrimPrefix(r.PathValue("zone"), "zone-"), r.URL.Query().Get("name")
		found := d.find(func(x record) bool { return strings.HasSuffix("."+x.Name, "."+zone) && (name == "" || x.Name == name) })
		reply(w, http.StatusOK, append([]record{}, found...))
	})
	guarded("POST /client/v4/zones/{zone}/dns_records", func(w http.ResponseWriter, r *http.Request) {
		var x record
		if json.NewDecoder(r.Body).Decode(&x) != nil {
			reply(w, http.StatusBadRequest, nil)
			return
		}
		reply(w, http.StatusOK, d.add(x))
	})
	guarded("PUT /client/v4/zones/{zone}/dns_records/{id}", func(w http.ResponseWriter, r *http.Request) {
		var x record
		if json.NewDecoder(r.Body).Decode(&x) != nil {
			reply(w, http.StatusBadRequest, nil)
			return
		}
		d.remove(r.PathValue("id"))
		reply(w, http.StatusOK, d.add(x))
	})
	guarded("DELETE /client/v4/zones/{zone}/dns_records/{id}", func(w http.ResponseWriter, r *http.Request) {
		d.remove(r.PathValue("id"))
		reply(w, http.StatusOK, nil)
	})
	// The owner of a domain creates other records by hand.
	mux.HandleFunc("POST /records", func(w http.ResponseWriter, r *http.Request) {
		var x record
		if json.NewDecoder(r.Body).Decode(&x) == nil {
			reply(w, http.StatusOK, d.add(x))
		}
	})
	return mux
}

func (d *records) remove(id string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	kept := d.list[:0]
	for _, r := range d.list {
		if r.ID != id {
			kept = append(kept, r)
		}
	}
	d.list = kept
}

// cdn forwards requests for proxied names to their origin, and checks the
// certificate of the origin as a CDN in strict mode does.
func (d *records) cdn(ca *authority, port int, source string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		origins := d.find(func(x record) bool { return x.Proxied && x.Name == host })
		if len(origins) == 0 {
			http.Error(w, "unknown host", http.StatusForbidden)
			return
		}
		pool := x509.NewCertPool()
		pool.AddCert(ca.cert)
		if acme, err := os.ReadFile("/srv/world/acme-root.pem"); err == nil {
			pool.AppendCertsFromPEM(acme)
		}
		proxy := httputil.ReverseProxy{
			FlushInterval: -1,
			Rewrite: func(p *httputil.ProxyRequest) {
				p.SetURL(&url.URL{Scheme: "https", Host: net.JoinHostPort(origins[0].Content, strconv.Itoa(port))})
				p.Out.Host = r.Host
				p.SetXForwarded()
				client, _, _ := net.SplitHostPort(r.RemoteAddr)
				p.Out.Header.Set("CF-Connecting-IP", client)
			},
			Transport: &http.Transport{
				DialContext:       (&net.Dialer{LocalAddr: &net.TCPAddr{IP: net.ParseIP(source)}}).DialContext,
				TLSClientConfig:   &tls.Config{RootCAs: pool, ServerName: host},
				ForceAttemptHTTP2: r.Header.Get("Upgrade") == "",
			},
			ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) { http.Error(w, err.Error(), 525) },
		}
		proxy.ServeHTTP(w, r)
	})
}
