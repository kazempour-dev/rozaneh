package tunnel

import (
	"strings"
	"testing"
)

func backpack(onEdge bool, carrier Carrier) Params {
	return Params{
		Kind: BackPack, Edge: "abc", OnEdge: onEdge, Remote: "192.0.2.9", Port: 4000, Entry: 5000, Ingress: 6000,
		ServerName: "abcdefg.net", Secret: strings.Repeat("s", 16), Carrier: carrier,
	}
}

func render(t *testing.T, p Params) string {
	t.Helper()
	d, err := New(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	plan, err := d.Render()
	if err != nil {
		t.Fatal(err)
	}
	if plan.Unit.User != BackPackUser {
		t.Errorf("the firewall does not know the user %q", plan.Unit.User)
	}
	return string(plan.Files[0].Data)
}

func TestBackPack(t *testing.T) {
	for carrier, want := range map[Carrier]string{"": "stealth+", Stealth: "stealth+", Upload: "scrap", Socket: "wssmux"} {
		edge, exit := render(t, backpack(true, carrier)), render(t, backpack(false, carrier))
		if !strings.Contains(edge, want) || !strings.Contains(exit, want) {
			t.Errorf("%q: the ends do not use %s", carrier, want)
		}
		if !strings.Contains(edge, `ports = ["127.0.0.1:5000=127.0.0.1:6000"]`) || strings.Contains(edge, "192.0.2.9") {
			t.Errorf("the edge:\n%s", edge)
		}
		if !strings.Contains(exit, `remote_addr = "192.0.2.9:4000"`) {
			t.Errorf("the exit:\n%s", exit)
		}
	}
}

func TestBackPackRefuses(t *testing.T) {
	for name, edit := range map[string]func(*Params){
		"an unknown carrier":             func(p *Params) { p.Carrier = "icmp" },
		"a name in place of the address": func(p *Params) { p.Remote = "edge.example.com" },
		"a secret with a quote":          func(p *Params) { p.Secret += `"` },
		"a carrier in another tunnel":    func(p *Params) { p.Kind, p.Carrier = Rathole, Upload },
	} {
		p := backpack(false, Stealth)
		edit(&p)
		d, err := New(p)
		if err != nil {
			t.Fatal(err)
		}
		if d.Validate() == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}
