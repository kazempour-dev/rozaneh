package connect

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/device"
	"github.com/kazempour-dev/rozaneh/internal/links"
	"github.com/kazempour-dev/rozaneh/internal/model"
)

const token = "abcdefghijklmnopqrstuvwx"

type source struct{ page Page }

func (s source) ConnectPage(_ context.Context, t string) (Page, error) {
	if t != token {
		return Page{}, errors.New("nobody")
	}
	return s.page, nil
}

func (source) Opened(model.User, string, string) {}

func sample() Page {
	return Page{
		User: model.User{Nickname: "Very Secret Name", QuotaBytes: 50 << 30, UsedBytes: 18 << 30, ExpiresAt: time.Now().Add(18*24*time.Hour - time.Minute), Devices: 2},
		Profiles: []links.Profile{
			{Service: model.Reality, Name: "VLESS REALITY", Kind: links.KindLink, Text: "vless://id@192.0.2.1:443?a=b%2Fc&d=e#VLESS%20REALITY"},
			{Service: model.Trojan, Name: "Trojan", Kind: links.KindLink, Text: "trojan://secret@192.0.2.1:8443?a=b#Trojan"},
			{Service: model.AmneziaWG, Name: "AmneziaWG", Kind: links.KindFile, FileName: "wg-0.conf", Text: "[Interface]\nPrivateKey = x\n"},
			{Service: model.OpenConnect, Name: "OpenConnect", Kind: links.KindLogin, Address: "https://192.0.2.1:9443/?x", Username: "abc", Password: "pw"},
			{Service: model.OpenVPN, Name: "OpenVPN UDP", Kind: links.KindFile, FileName: "vpn-udp-0.ovpn", Text: "client\n"},
			{Service: model.Telegram, Name: "Telegram (Iran 1)", Kind: links.KindLink, Text: telegramLinkText},
			{Service: model.DNS, Name: "DNS 1", Kind: links.KindLink, Text: "slipnet://YWJj"},
		},
		Fingerprint: strings.Repeat("ab", 32),
	}
}

const telegramLinkText = "tg://proxy?server=192.0.2.1&port=7000&secret=ee00"

const browser = "Mozilla/5.0 (X11; Linux x86_64; rv:146.0) Gecko/20100101 Firefox/146.0"

// get opens a page like a browser.
func get(t *testing.T, p Page, path string) (*httptest.ResponseRecorder, bool) {
	t.Helper()
	return fetch(t, p, path, browser, "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
}

func fetch(t *testing.T, p Page, path, agent, accept string) (*httptest.ResponseRecorder, bool) {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, "https://192.0.2.1:8000"+path, nil)
	r.Header.Set("User-Agent", agent)
	if accept != "" {
		r.Header.Set("Accept", accept)
	}
	w := httptest.NewRecorder()
	return w, New(source{p}).Serve(w, r)
}

func TestEveryPageInBothLanguagesOnEveryDevice(t *testing.T) {
	for _, language := range []string{"fa", "en"} {
		for _, system := range device.Systems {
			for way := range 8 {
				w, ok := get(t, sample(), "/"+token+"/?lang="+language+"&device="+system+"&way="+string(rune('0'+way)))
				body := w.Body.String()
				if !ok || w.Code != http.StatusOK || strings.Contains(body, "ZgotmplZ") || strings.Contains(body, "{app}") {
					t.Errorf("%s %s %d: %d", language, system, way, w.Code)
				}
				if strings.Contains(body, "Secret Name") || strings.Contains(strings.ToLower(body), "rozaneh") {
					t.Errorf("%s %s: the page shows a name", language, system)
				}
			}
		}
	}
}

func TestThePageShowsConnectedDevices(t *testing.T) {
	page := sample()
	if w, _ := get(t, page, "/"+token+"/?lang=en"); !strings.Contains(w.Body.String(), "0 of 2") || !strings.Contains(w.Body.String(), "No device is connected") {
		t.Error("the page does not say that nobody is connected")
	}
	page.Online = []device.Online{
		{Kinds: []device.Kind{{System: "android", App: "v2rayNG"}, {App: "Hiddify"}}, Ways: []device.Way{device.Links, "telegram"}, Relayed: true, Since: time.Now().Add(-3*time.Hour - time.Minute)},
		{Ways: []device.Way{"amneziawg"}, Since: time.Now()},
	}
	w, _ := get(t, page, "/"+token+"/?lang=en")
	for _, want := range []string{
		"2 of 2", "v2rayNG (Android) and Hiddify", "VLESS and similar and Telegram proxy, through the server in Iran, connected for 3 h",
		"Unknown device", "AmneziaWG, directly, connected just now",
	} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("the page does not say %q", want)
		}
	}
	w, _ = get(t, page, "/"+token+"/")
	for _, way := range []device.Way{device.Links, device.Way(model.AmneziaWG), device.Way(model.OpenConnect), device.Way(model.OpenVPN), device.Way(model.Telegram), device.Way(model.DNS)} {
		if texts["fa"]["online.way."+string(way)] == "" {
			t.Errorf("no name for %s", way)
		}
	}
	if !strings.Contains(w.Body.String(), "۲ از ۲") {
		t.Error("the Persian page does not count the devices")
	}
}

func TestWrongAddressesBelongToNobody(t *testing.T) {
	for _, path := range []string{"/", "/admin", "/" + strings.Repeat("x", tokenSize), "/" + token + "/unknown", "/" + token + "/file/0/other"} {
		if w, ok := get(t, sample(), path); ok || w.Body.Len() > 0 {
			t.Errorf("%s was answered", path)
		}
	}
}

func TestAppsGetTheLinksFromThePersonalLink(t *testing.T) {
	page := sample()
	for _, app := range []struct{ agent, accept string }{
		{"v2rayNG/2.3.15", ""},
		{"Bavuk/3.4.17", "*/*"}, // v2rayN sends a random name.
		{"HiddifyNext/4.0.0 (android) like ClashMeta v2ray sing-box", ""},
		{browser, "*/*"},
		{"Java/21", "text/html, image/gif, image/jpeg, */*; q=0.2"},
		{"", ""},
	} {
		w, ok := fetch(t, page, "/"+token+"/", app.agent, app.accept)
		plain, err := base64.StdEncoding.DecodeString(w.Body.String())
		if !ok || err != nil || string(plain) != page.Profiles[0].Text+"\n"+page.Profiles[1].Text || w.Header().Get("Subscription-Userinfo") == "" {
			t.Errorf("%q does not get the links: %.60s", app.agent, w.Body)
		}
	}
	for agent, want := range map[string]string{
		"ClashMetaForAndroid/2.11.0": "clash", "mihomo/1.19.0": "clash", "SFA/1.13.0 (Build 1; sing-box 1.13.0)": "sing-box",
	} {
		if got := formatOf(agent); got != want {
			t.Errorf("%q gets %s", agent, got)
		}
	}
	page.User.Paused = true
	if w, ok := fetch(t, page, "/"+token+"/", "v2rayNG/2.3.15", ""); ok || w.Body.Len() > 0 {
		t.Error("the app of a paused user is answered")
	}
}

func TestOneTapDecodesToTheLinks(t *testing.T) {
	page := sample()
	ways := waysFor("android", page.Profiles, Apps())
	text := ways[0].text(page.Profiles, true)
	tap, err := url.Parse(ways[0].tap(text))
	if err != nil {
		t.Fatal(err)
	}
	// v2rayNG decodes once when it reads the parameter, and once more itself.
	once := tap.Query().Get("url")
	twice, err := url.QueryUnescape(once)
	if err != nil || twice != page.Profiles[0].Text+"\n"+page.Profiles[1].Text {
		t.Errorf("got %q, %v", twice, err)
	}
	if got := ways[len(ways)-1]; got.Service != model.DNS || got.tap(got.text(nil, false)) != "slipnet://YWJj" {
		t.Errorf("DNS is not the last way: %v", got.Service)
	}
}

func TestDeviceDetection(t *testing.T) {
	for agent, want := range map[string]string{
		"Mozilla/5.0 (Linux; Android 14; Pixel)":            "android",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac)": "ios",
		"Mozilla/5.0 (Windows NT 10.0; Win64)":              "windows",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X)":           "macos",
		"Mozilla/5.0 (X11; Linux x86_64)":                   "linux",
	} {
		if got := deviceOf(agent); got != want {
			t.Errorf("%s: got %s", agent, got)
		}
	}
}

func TestClosedWindowKeepsItsSecrets(t *testing.T) {
	page := sample()
	page.User.Paused = true
	w, ok := get(t, page, "/"+token+"/")
	if !ok || strings.Contains(w.Body.String(), "vless://") {
		t.Error("a paused user sees links")
	}
	if _, ok := get(t, page, "/"+token+"/sub"); ok {
		t.Error("a paused user gets a subscription")
	}
}

func TestKit(t *testing.T) {
	w, ok := get(t, sample(), "/"+token+"/kit/notes.html?device=android&lang=en")
	body := w.Body.String()
	if !ok || !strings.Contains(body, "slipnet://YWJj") || !strings.Contains(body, "5eccaabf112e") {
		t.Error("the kit is incomplete")
	}
	for _, no := range []string{"Secret Name", "http-equiv=\"refresh", "src=\"http", "href=\"http", "OpenVPN", "ozaneh"} {
		if strings.Contains(body, no) {
			t.Errorf("the kit contains %q", no)
		}
	}
}

func TestTelegramStandsOnItsOwn(t *testing.T) {
	const tap = `href="tg://proxy?server=192.0.2.1&amp;port=7000&amp;secret=ee00"`
	for _, path := range []string{"/", "/kit/notes.html"} {
		if w, ok := get(t, sample(), "/"+token+path); !ok || !strings.Contains(w.Body.String(), tap) || !strings.Contains(w.Body.String(), "فقط تلگرام") {
			t.Errorf("no button for Telegram on %s", path)
		}
	}
	for _, w := range waysFor("android", sample().Profiles, Apps()) {
		if w.Service == model.Telegram {
			t.Error("the proxy stands among the VPNs")
		}
	}
	page := sample()
	page.Profiles = page.Profiles[:1]
	if w, _ := get(t, page, "/"+token+"/"); strings.Contains(w.Body.String(), "فقط تلگرام") {
		t.Error("a user without the proxy sees its section")
	}
}

func TestTextsMatch(t *testing.T) {
	for key := range texts["fa"] {
		if texts["en"][key] == "" {
			t.Errorf("no English text for %s", key)
		}
	}
	for key := range texts["en"] {
		if texts["fa"][key] == "" {
			t.Errorf("no Persian text for %s", key)
		}
	}
}

func TestAppList(t *testing.T) {
	for _, system := range device.Systems {
		for _, s := range model.Catalogue {
			if !slices.ContainsFunc(Apps(), func(a App) bool { return slices.Contains(a.Platforms, system) && slices.Contains(a.Services, s.ID) }) &&
				(s.ID != model.DNS || system != "ios") {
				t.Errorf("no app for %s on %s", s.Name, system)
			}
		}
	}
	for _, a := range Apps() {
		if !strings.HasPrefix(a.Source, "https://") || !strings.HasPrefix(a.Page, "https://") {
			t.Errorf("%s has no official source", a.Name)
		}
	}
}

func TestBrand(t *testing.T) {
	plain, _ := get(t, sample(), "/"+token+"/")
	if strings.Contains(plain.Body.String(), `class="brand"`) {
		t.Error("a page without a brand shows one")
	}
	p := sample()
	p.Brand, p.Website = `کانال <من>`, "https://t.me/example"
	page, _ := get(t, p, "/"+token+"/")
	if body := page.Body.String(); !strings.Contains(body, `<a href="https://t.me/example" rel="noreferrer noopener" dir="auto">کانال &lt;من&gt;</a>`) {
		t.Errorf("the brand is missing or not escaped:\n%s", body)
	}
	app, _ := fetch(t, p, "/"+token+"/", "v2rayNG/2.0", "")
	title, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(app.Header().Get("Profile-Title"), "base64:"))
	if err != nil || string(title) != p.Brand || app.Header().Get("Support-Url") != p.Website {
		t.Errorf("an app gets the title %q and the address %q", title, app.Header().Get("Support-Url"))
	}
}
