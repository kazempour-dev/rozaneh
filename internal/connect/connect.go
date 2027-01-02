// Package connect shows each user a personal page with the right app and one
// button, and makes the kit for days without internet.
package connect

import (
	"bytes"
	"cmp"
	"context"
	"embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	qrcode "github.com/skip2/go-qrcode"

	"github.com/kazempour-dev/rozaneh/internal/device"
	"github.com/kazempour-dev/rozaneh/internal/links"
	"github.com/kazempour-dev/rozaneh/internal/model"
)

//go:embed text assets templates
var files embed.FS

var templates = template.Must(template.ParseFS(files, "templates/*.html"))

// Texts are the visible words of one language.
type Texts map[string]string

var texts = map[string]Texts{"fa": load("fa"), "en": load("en")}

func load(language string) Texts {
	data, err := files.ReadFile("text/" + language + ".json")
	if err != nil {
		panic(err)
	}
	var t Texts
	if err := json.Unmarshal(data, &t); err != nil {
		panic("connect: " + language + ": " + err.Error())
	}
	return t
}

// Page is what the page needs to know about a user.
type Page struct {
	User     model.User
	Profiles []links.Profile
	// Trusted is true when the certificate of this page is public.
	Trusted bool
	// Fingerprint belongs to the certificate of services whose apps ask about it.
	Fingerprint string
	// Brand and Website are how the owner wants to be known. Both may be empty.
	Brand, Website string
	// Online are the devices that are connected now.
	Online []device.Online
	// Ways are choices of the owner for apps that take a whole configuration.
	Ways links.Ways
}

// Source finds the user behind an address.
type Source interface {
	ConnectPage(ctx context.Context, token string) (Page, error)
	// Opened is told which app or browser has opened a page, and from where.
	Opened(u model.User, peer, userAgent string)
}

// Handler serves the pages of all users.
type Handler struct {
	Source Source
	apps   []App
	now    func() time.Time
}

// New returns the handler.
func New(s Source) *Handler { return &Handler{Source: s, apps: Apps(), now: time.Now} }

// policy allows nothing from elsewhere: no request leaves this server.
const policy = "default-src 'none'; style-src 'self'; script-src 'self'; font-src 'self'; img-src 'self' data:; " +
	"connect-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'"

const (
	kitName   = "notes.html"
	tokenSize = 24
)

// Serve answers a request for a personal page. It reports false when the
// address belongs to nobody; the caller then shows the ordinary website.
func (h *Handler) Serve(w http.ResponseWriter, r *http.Request) bool {
	token, rest, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	if len(token) != tokenSize || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
		return false
	}
	page, err := h.Source.ConnectPage(r.Context(), token)
	if err != nil {
		return false
	}
	if !strings.Contains(rest, ".") {
		h.Source.Opened(page.User, r.RemoteAddr, r.UserAgent())
	}
	header := w.Header()
	header.Set("Content-Security-Policy", policy)
	header.Set("Referrer-Policy", "no-referrer")
	header.Set("X-Robots-Tag", "noindex, nofollow, noarchive")
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Cache-Control", "no-store")
	v := view{handler: h, page: page, request: r, base: "/" + token + "/"}
	v.read()
	switch {
	case rest == "" && !strings.HasSuffix(r.URL.Path, "/"):
		http.Redirect(w, r, v.base, http.StatusFound)
	case rest == "" && fromBrowser(r):
		v.render(w, "page.html", v.index())
	case rest == "page.css" || rest == "page.js" || rest == "vazirmatn.woff2":
		header.Set("Cache-Control", "private, max-age=86400")
		http.ServeFileFS(w, r, files, "assets/"+rest)
	case page.User.StateAt(h.now()) != model.Active:
		return false
	case rest == "":
		return v.export(w, formatOf(r.UserAgent()))
	case rest == "kit":
		v.render(w, "kit.html", v.index())
	case rest == "kit/"+kitName:
		header.Set("Content-Disposition", `attachment; filename="`+kitName+`"`)
		header.Set("Content-Security-Policy", "sandbox")
		v.render(w, "offline.html", v.kit())
	case rest == "kit/locked":
		v.render(w, "locked.html", v.index())
	default:
		return v.export(w, rest)
	}
	return true
}

// fromBrowser tells a person who opens the page from an app that wants the
// links. Apps that get the page instead read broken links out of its HTML.
func fromBrowser(r *http.Request) bool {
	return strings.HasPrefix(r.UserAgent(), "Mozilla/") && strings.Contains(r.Header.Get("Accept"), "text/html")
}

// formatOf returns the subscription that an app understands.
func formatOf(agent string) string {
	agent = strings.ToLower(agent)
	for _, f := range []struct{ prefix, format string }{
		{"clash", "clash"}, {"mihomo", "clash"},
		{"sing-box", "sing-box"}, {"sfa/", "sing-box"}, {"sfi/", "sing-box"}, {"sfm/", "sing-box"}, {"sft/", "sing-box"},
	} {
		if strings.HasPrefix(agent, f.prefix) {
			return f.format
		}
	}
	return "sub"
}

type view struct {
	handler  *Handler
	page     Page
	request  *http.Request
	base     string
	language string
	device   string
	way      int
	text     Texts
}

func (v *view) read() {
	q := v.request.URL.Query()
	v.language = q.Get("lang")
	if texts[v.language] == nil {
		v.language = "fa"
	}
	v.text = texts[v.language]
	v.device = q.Get("device")
	if !slices.Contains(device.Systems, v.device) {
		v.device = deviceOf(v.request.UserAgent())
	}
	v.way, _ = strconv.Atoi(q.Get("way"))
}

func (v *view) render(w http.ResponseWriter, name string, data any) {
	var b bytes.Buffer
	if err := templates.ExecuteTemplate(&b, name, data); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(b.Bytes())
}

// T returns a text of the page's language, with values for its placeholders.
func (v *view) T(key string, values ...string) string {
	text, ok := v.text[key]
	if !ok {
		panic("connect: no text for " + key)
	}
	for i := 0; i+1 < len(values); i += 2 {
		text = strings.ReplaceAll(text, "{"+values[i]+"}", values[i+1])
	}
	return text
}

// N writes a number with the digits of the language.
func (v *view) N(n int) string { return v.digits(strconv.Itoa(n)) }

func (v *view) digits(s string) string {
	if v.language != "fa" {
		return s
	}
	return strings.Map(func(r rune) rune {
		switch {
		case r >= '0' && r <= '9':
			return r - '0' + '۰'
		case r == '.':
			return '٫'
		}
		return r
	}, s)
}

func (v *view) size(bytes int64) string {
	const gigabyte = 1 << 30
	if bytes < gigabyte {
		return v.T("size.mb", "n", v.N(int(bytes>>20)))
	}
	number := strconv.FormatFloat(float64(bytes)/gigabyte, 'f', 1, 64)
	return v.T("size.gb", "n", v.digits(strings.TrimSuffix(number, ".0")))
}

func (v *view) left() string {
	u := v.page.User
	var size, days string
	if left := u.Remaining(); left >= 0 {
		size = v.size(left)
	}
	if !u.ExpiresAt.IsZero() {
		hours := u.ExpiresAt.Sub(v.handler.now()).Hours()
		days = v.N(max(0, int((hours+23)/24)))
	}
	if u.Lasts > 0 {
		if days = v.N(u.Lasts); size == "" {
			return v.T("left.wait", "days", days)
		}
		return v.T("left.waitBoth", "size", size, "days", days)
	}
	switch {
	case size != "" && days != "":
		return v.T("left.both", "size", size, "days", days)
	case size != "":
		return v.T("left.size", "size", size)
	case days != "":
		return v.T("left.days", "days", days)
	}
	return v.T("left.none")
}

// link keeps the choices of the visitor in the address, so that the page works without JavaScript.
func (v *view) link(path, language string, way int) string {
	q := url.Values{"lang": {language}, "device": {v.device}}
	if way > 0 {
		q.Set("way", strconv.Itoa(way))
	}
	return v.base + path + "?" + q.Encode()
}

// Link leads back to the first way.
func (v *view) Link() string { return v.link("", v.language, 0) }

type option struct {
	ID, Name string
	Selected bool
}

type index struct {
	*view
	Language, Direction, Base  string
	Open                       bool
	Title, Left                string
	Devices                    []option
	Way                        *shownWay
	Telegram                   []telegramLink
	Online                     []shownDevice
	Count                      string
	Next, Kit, Other, Download string
	Subscriptions              []option
	Trusted                    bool
	Brand, Website             string
}

type shownWay struct {
	App            App
	Hint, Position string
	Tap            template.URL
	Text           string
	QR             template.HTML
	Files          []namedFile
	Logins         []links.Profile
	Trust          string
	CommandLine    bool
}

// telegramLink is the proxy of the Telegram app on one server.
type telegramLink struct {
	Name, Text string
	Tap        template.URL
	QR         template.HTML
}

func (v *view) telegram() []telegramLink {
	var list []telegramLink
	for _, p := range v.page.Profiles {
		if p.Service == model.Telegram {
			list = append(list, telegramLink{p.Name, p.Text, template.URL(p.Text), qr(p.Text)}) //nolint:gosec // Built from generated links, never from input.
		}
	}
	return list
}

// shownDevice is one connected device.
type shownDevice struct {
	Name, How string
}

func (v *view) online() []shownDevice {
	var list []shownDevice
	for _, o := range v.page.Online {
		d := shownDevice{Name: v.T("online.unknown")}
		var names, ways []string
		for _, k := range o.Kinds {
			switch {
			case k.System == "":
				names = append(names, k.App)
			case k.App == "":
				names = append(names, v.T("device."+k.System))
			default:
				names = append(names, v.T("online.app", "app", k.App, "system", v.T("device."+k.System)))
			}
		}
		if len(names) > 0 {
			d.Name = strings.Join(names, v.T("online.and"))
		}
		for _, w := range o.Ways {
			ways = append(ways, v.T("online.way."+string(w)))
		}
		route := "online.direct"
		if o.Relayed {
			route = "online.relayed"
		}
		d.How = strings.Join([]string{strings.Join(ways, v.T("online.and")), v.T(route), v.span(v.handler.now().Sub(o.Since))}, v.T("online.comma"))
		list = append(list, d)
	}
	return list
}

// span tells how long a device has been connected.
func (v *view) span(d time.Duration) string {
	switch minutes := int(d.Minutes()); {
	case minutes < 1:
		return v.T("online.now")
	case minutes < 60:
		return v.T("online.minutes", "n", v.N(minutes))
	case minutes < 48*60:
		return v.T("online.hours", "n", v.N(minutes/60))
	default:
		return v.T("online.days", "n", v.N(minutes/60/24))
	}
}

type namedFile struct{ Name, URL string }

func (v *view) index() index {
	state := v.page.User.StateAt(v.handler.now())
	d := index{
		view: v, Language: v.language, Direction: "rtl", Base: v.base, Open: state == model.Active, Trusted: v.page.Trusted,
		Brand: cmp.Or(v.page.Brand, strings.TrimPrefix(v.page.Website, "https://")), Website: v.page.Website,
		Kit: v.link("kit", v.language, 0), Download: v.link("kit/"+kitName, v.language, 0),
	}
	other := "en"
	if v.language == "en" {
		d.Direction, other = "ltr", "fa"
	}
	d.Other = v.link(strings.TrimPrefix(v.request.URL.Path, v.base), other, v.way)
	d.Title = v.T(map[model.State]string{
		model.Active: "title.open", model.Paused: "title.paused", model.Expired: "title.expired", model.Exhausted: "title.exhausted",
	}[state])
	for _, id := range device.Systems {
		d.Devices = append(d.Devices, option{id, v.T("device." + id), id == v.device})
	}
	if !d.Open {
		return d
	}
	d.Left = v.left()
	ways := waysFor(v.device, v.page.Profiles, v.handler.apps)
	if len(ways) > 0 {
		n := v.way
		if n < 0 || n >= len(ways) {
			n = 0
		}
		d.Way = v.show(ways[n], n == 0)
		d.Way.Position = v.T("next.position", "n", v.N(n+1), "all", v.N(len(ways)))
		if n+1 < len(ways) {
			d.Next = v.link("", v.language, n+1)
		}
	}
	d.Telegram = v.telegram()
	d.Online, d.Count = v.online(), v.T("online.count", "n", v.N(len(v.page.Online)), "all", v.N(v.page.User.Devices))
	host := "https://" + v.request.Host + v.base
	d.Subscriptions = []option{
		{Name: v.T("sub.base64"), ID: host + "sub"}, {Name: v.T("sub.singbox"), ID: host + "sing-box"}, {Name: v.T("sub.clash"), ID: host + "clash"},
	}
	return d
}

func (v *view) show(w way, first bool) *shownWay {
	s := shownWay{App: w.App, Hint: v.T("way." + string(w.Service))}
	switch w.App.Import {
	case "links", "link":
		s.Text = w.text(v.page.Profiles, first)
		s.Tap = template.URL(w.tap(s.Text)) //nolint:gosec // Built from generated links and the app list, never from input.
		s.QR = qr(w.Profiles[0].Text)
		s.CommandLine = w.Service == model.DNS && s.Tap == ""
	case "file":
		for _, p := range w.Profiles {
			i := slices.Index(v.fileProfiles(), p.FileName)
			s.Files = append(s.Files, namedFile{p.Name, v.base + "file/" + strconv.Itoa(i) + "/" + p.FileName})
		}
		s.QR = qr(w.Profiles[0].Text)
	case "login":
		s.Logins = w.Profiles
		s.Trust = v.page.Fingerprint
	}
	return &s
}

// fileProfiles lists the names of all files in a fixed order.
func (v *view) fileProfiles() []string {
	var names []string
	for _, p := range v.page.Profiles {
		if p.Kind == links.KindFile {
			names = append(names, p.FileName)
		}
	}
	return names
}

// export serves subscriptions and files.
func (v *view) export(w http.ResponseWriter, rest string) bool {
	var body []byte
	var err error
	name := ""
	contentType := "text/plain; charset=utf-8"
	switch {
	case rest == "sub":
		body = []byte(links.Base64(v.page.Profiles))
	case rest == "sing-box":
		contentType = "application/json"
		body, err = links.SingBox(v.page.Profiles, v.page.Ways)
	case rest == "clash":
		body, err = links.Clash(v.page.Profiles, v.page.Ways)
	case strings.HasPrefix(rest, "file/"):
		_, name, _ = strings.Cut(strings.TrimPrefix(rest, "file/"), "/")
		i := slices.IndexFunc(v.page.Profiles, func(p links.Profile) bool { return p.Kind == links.KindFile && p.FileName == name })
		if i < 0 {
			return false
		}
		contentType = "application/octet-stream"
		body = []byte(v.page.Profiles[i].Text)
	default:
		return false
	}
	if err != nil {
		return false
	}
	if name != "" {
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Subscription-Userinfo", userInfo(v.page.User))
	w.Header().Set("Profile-Update-Interval", "12")
	// Apps show this name above the links, whatever somebody has called a single link.
	if v.page.Brand != "" {
		w.Header().Set("Profile-Title", "base64:"+base64.StdEncoding.EncodeToString([]byte(v.page.Brand)))
	}
	if v.page.Website != "" {
		w.Header().Set("Profile-Web-Page-Url", v.page.Website)
		w.Header().Set("Support-Url", v.page.Website)
	}
	_, _ = w.Write(body)
	return true
}

func userInfo(u model.User) string {
	info := fmt.Sprintf("upload=0; download=%d; total=%d", u.UsedBytes, u.QuotaBytes)
	if !u.ExpiresAt.IsZero() {
		info += fmt.Sprintf("; expire=%d", u.ExpiresAt.Unix())
	}
	return info
}

// QR draws a code as an SVG image.
func QR(text string) template.HTML { return qr(text) }

// qr draws a code as one path, or nothing when the text is too long to scan.
func qr(text string) template.HTML {
	const longest = 1600
	if text == "" || len(text) > longest {
		return ""
	}
	level := qrcode.Medium
	if len(text) > 600 {
		level = qrcode.Low
	}
	code, err := qrcode.New(text, level)
	if err != nil {
		return ""
	}
	bitmap := code.Bitmap()
	var path strings.Builder
	for y, row := range bitmap {
		for x := 0; x < len(row); x++ {
			start := x
			for x < len(row) && row[x] {
				x++
			}
			if x > start {
				fmt.Fprintf(&path, "M%d %dh%dv1h-%dz", start, y, x-start, x-start)
			}
		}
	}
	n := len(bitmap)
	return template.HTML(fmt.Sprintf( //nolint:gosec // Only numbers are filled in.
		`<svg xmlns="http://www.w3.org/2000/svg" class="qr" viewBox="0 0 %d %d" role="img" aria-label="QR" shape-rendering="crispEdges"><path fill="#fff" d="M0 0h%dv%dH0z"/><path fill="#000" d="%s"/></svg>`,
		n, n, n, n, path.String()))
}
