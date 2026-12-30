// Package cdn hides a server behind a CDN: DNS records, address ranges and
// the search for records that give the address away.
package cdn

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/go-acme/lego/v5/challenge/dns01"
)

const (
	cloudflareAPI = "https://api.cloudflare.com/client/v4"
	maxAnswer     = 4 << 20
	// propagation is how long the CDN needs to publish a new record.
	propagation = 10 * time.Second
)

// Errors that the panel explains in words.
var (
	ErrToken = errors.New("Cloudflare did not accept the token")
	ErrZone  = errors.New("the token does not give access to this domain")
)

// Cloudflare is a client for the few calls that Rozaneh needs. The token
// needs only the right to edit the DNS records of one zone.
type Cloudflare struct {
	Token string
	// Base replaces the address of the API in tests.
	Base string
	HTTP *http.Client
}

// Record is a DNS record.
type Record struct {
	ID      string `json:"id,omitempty"`
	Type    string `json:"type"`
	Name    string `json:"name"`
	Content string `json:"content"`
	Proxied bool   `json:"proxied"`
	TTL     int    `json:"ttl"`
}

type answer struct {
	Success bool `json:"success"`
	Errors  []struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"errors"`
	Result json.RawMessage `json:"result"`
}

func (c Cloudflare) call(ctx context.Context, method, path string, body, into any) error {
	base := c.Base
	if base == "" {
		base = cloudflareAPI
	}
	var payload io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		payload = bytes.NewReader(data)
	}
	request, err := http.NewRequestWithContext(ctx, method, base+path, payload)
	if err != nil {
		return err
	}
	if c.Token != "" {
		request.Header.Set("Authorization", "Bearer "+c.Token)
	}
	request.Header.Set("Content-Type", "application/json")
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	var a answer
	if err := json.NewDecoder(io.LimitReader(response.Body, maxAnswer)).Decode(&a); err != nil {
		return fmt.Errorf("Cloudflare sent an unexpected answer (status %d)", response.StatusCode)
	}
	if !a.Success {
		if response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden || response.StatusCode == http.StatusBadRequest && len(a.Errors) > 0 && a.Errors[0].Code == 6003 {
			return ErrToken
		}
		if len(a.Errors) > 0 {
			return fmt.Errorf("Cloudflare: %s", a.Errors[0].Message)
		}
		return errors.New("Cloudflare refused the request")
	}
	if into == nil {
		return nil
	}
	return json.Unmarshal(a.Result, into)
}

// Zone finds the zone that holds the domain.
func (c Cloudflare) Zone(ctx context.Context, domain string) (id, name string, err error) {
	for name = domain; strings.Contains(name, "."); _, name, _ = strings.Cut(name, ".") {
		var zones []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		}
		if err := c.call(ctx, http.MethodGet, "/zones?name="+url.QueryEscape(name), nil, &zones); err != nil {
			return "", "", err
		}
		if len(zones) > 0 {
			return zones[0].ID, zones[0].Name, nil
		}
	}
	return "", "", ErrZone
}

// Records returns the records of a zone.
func (c Cloudflare) Records(ctx context.Context, zone, query string) ([]Record, error) {
	var records []Record
	err := c.call(ctx, http.MethodGet, "/zones/"+zone+"/dns_records?per_page=1000&"+query, nil, &records)
	return records, err
}

// SetProxied points the domain to the server, with the CDN in front.
func (c Cloudflare) SetProxied(ctx context.Context, zone, domain string, server netip.Addr) error {
	records, err := c.Records(ctx, zone, "name="+url.QueryEscape(domain))
	if err != nil {
		return err
	}
	kind := "A"
	if server.Is6() {
		kind = "AAAA"
	}
	wanted := Record{Type: kind, Name: domain, Content: server.String(), Proxied: true, TTL: 1}
	done := false
	for _, r := range records {
		if r.Type != "A" && r.Type != "AAAA" && r.Type != "CNAME" {
			continue
		}
		if r.Type != kind || done {
			// Any other address of this name would bypass or break the route.
			if err := c.call(ctx, http.MethodDelete, "/zones/"+zone+"/dns_records/"+r.ID, nil, nil); err != nil {
				return err
			}
			continue
		}
		if err := c.call(ctx, http.MethodPut, "/zones/"+zone+"/dns_records/"+r.ID, wanted, nil); err != nil {
			return err
		}
		done = true
	}
	if done {
		return nil
	}
	return c.call(ctx, http.MethodPost, "/zones/"+zone+"/dns_records", wanted, nil)
}

// Leak is a DNS record that shows the address of the server.
type Leak struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// Leaks lists the unproxied records of the zone that point to the server.
func (c Cloudflare) Leaks(ctx context.Context, zone string, server netip.Addr) ([]Leak, error) {
	records, err := c.Records(ctx, zone, "")
	if err != nil {
		return nil, err
	}
	leaks := []Leak{}
	for _, r := range records {
		if !r.Proxied && strings.Contains(r.Content, server.String()) {
			leaks = append(leaks, Leak{Name: r.Name, Type: r.Type})
		}
	}
	return leaks, nil
}

// Ranges returns the published addresses from which the CDN reaches servers.
func (c Cloudflare) Ranges(ctx context.Context) ([]netip.Prefix, error) {
	var lists struct {
		V4 []netip.Prefix `json:"ipv4_cidrs"`
		V6 []netip.Prefix `json:"ipv6_cidrs"`
	}
	c.Token = ""
	if err := c.call(ctx, http.MethodGet, "/ips", nil, &lists); err != nil {
		return nil, err
	}
	all := append(lists.V4, lists.V6...)
	return all, checkRanges(all)
}

// checkRanges refuses lists that would open the server to everybody or to nobody.
func checkRanges(list []netip.Prefix) error {
	v4 := 0
	for _, p := range list {
		if !p.IsValid() || (p.Addr().Is4() && p.Bits() < 8) || (p.Addr().Is6() && p.Bits() < 16) {
			return errors.New("the published address ranges look wrong; the old ones stay")
		}
		if p.Addr().Is4() {
			v4++
		}
	}
	if v4 < 2 {
		return errors.New("the published address ranges are incomplete; the old ones stay")
	}
	return nil
}

// Challenge proves control over the domain with a TXT record, for ACME.
type Challenge struct {
	Client Cloudflare
	ids    map[string]string
}

// Present implements challenge.Provider.
func (h *Challenge) Present(ctx context.Context, domain, _, keyAuth string) error {
	info := dns01.GetChallengeInfo(ctx, domain, keyAuth)
	zone, _, err := h.Client.Zone(ctx, domain)
	if err != nil {
		return err
	}
	var created Record
	err = h.Client.call(ctx, http.MethodPost, "/zones/"+zone+"/dns_records",
		Record{Type: "TXT", Name: strings.TrimSuffix(info.EffectiveFQDN, "."), Content: `"` + info.Value + `"`, TTL: 60}, &created)
	if err != nil {
		return err
	}
	if h.ids == nil {
		h.ids = map[string]string{}
	}
	h.ids[info.Value] = "/zones/" + zone + "/dns_records/" + created.ID
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(propagation):
		return nil
	}
}

// CleanUp implements challenge.Provider.
func (h *Challenge) CleanUp(ctx context.Context, domain, _, keyAuth string) error {
	info := dns01.GetChallengeInfo(ctx, domain, keyAuth)
	path, ok := h.ids[info.Value]
	if !ok {
		return nil
	}
	delete(h.ids, info.Value)
	return h.Client.call(ctx, http.MethodDelete, path, nil, nil)
}
