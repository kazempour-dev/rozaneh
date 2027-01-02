package connect

import (
	_ "embed"
	"encoding/json"
	"net/url"
	"slices"
	"strings"

	"github.com/kazempour-dev/rozaneh/internal/links"
	"github.com/kazempour-dev/rozaneh/internal/model"
)

// App is one entry of the list of recommended apps. The list is data: see apps.json.
type App struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	Platforms []string          `json:"platforms"`
	Licence   string            `json:"licence"`
	Source    string            `json:"source"`
	Page      string            `json:"page"`
	Services  []model.ServiceID `json:"services"`
	// Import tells what the app takes: all links, a single link, a file or a login.
	Import string `json:"import"`
	// Open is the start of the app's own address, and Encode how often it decodes what follows.
	Open   string `json:"open"`
	Encode int    `json:"encode"`
	// Version, File and Checksum describe the official release, for the shutdown kit.
	Version  string `json:"version"`
	File     string `json:"file"`
	Checksum string `json:"sha256"`
}

//go:embed apps.json
var appsFile []byte

// Apps returns the list of recommended apps.
func Apps() []App {
	var list struct {
		Apps []App `json:"apps"`
	}
	if err := json.Unmarshal(appsFile, &list); err != nil {
		panic("connect: apps.json is broken: " + err.Error())
	}
	return list.Apps
}

var devices = []string{"android", "ios", "windows", "macos", "linux"}

// deviceOf guesses the device from what the browser says about itself.
func deviceOf(userAgent string) string {
	agent := strings.ToLower(userAgent)
	for _, sign := range [][2]string{
		{"android", "android"}, {"iphone", "ios"}, {"ipad", "ios"}, {"windows", "windows"}, {"macintosh", "macos"}, {"linux", "linux"},
	} {
		if strings.Contains(agent, sign[0]) {
			return sign[1]
		}
	}
	return "android"
}

// way is one service together with the app that speaks it on the device.
type way struct {
	Service  model.ServiceID
	App      App
	Profiles []links.Profile
}

// waysFor lists the services of a user from most to least resistant, without
// the proxy of Telegram, which helps a single app and stands on its own. The slow
// DNS path comes last: it suits only days when nothing else works.
func waysFor(device string, profiles []links.Profile, apps []App) []way {
	var ways []way
	for _, p := range profiles {
		if p.Service == model.Telegram {
			continue
		}
		i := slices.IndexFunc(ways, func(w way) bool { return w.Service == p.Service })
		if i >= 0 {
			ways[i].Profiles = append(ways[i].Profiles, p)
			continue
		}
		app := slices.IndexFunc(apps, func(a App) bool {
			return slices.Contains(a.Platforms, device) && slices.Contains(a.Services, p.Service)
		})
		if app >= 0 {
			ways = append(ways, way{Service: p.Service, App: apps[app], Profiles: []links.Profile{p}})
		}
	}
	slices.SortStableFunc(ways, func(a, b way) int { return last(a) - last(b) })
	return ways
}

func last(w way) int {
	if w.Service == model.DNS {
		return 1
	}
	return 0
}

// text returns what the app imports in one go. The first way brings all links
// that the app understands, so that it can choose among them.
func (w way) text(all []links.Profile, first bool) string {
	list := w.Profiles
	if first && w.App.Import == "links" {
		list = nil
		for _, p := range all {
			if slices.Contains(w.App.Services, p.Service) {
				list = append(list, p)
			}
		}
	}
	var lines []string
	for _, p := range list {
		if p.Kind == links.KindLink {
			lines = append(lines, p.Text)
		}
	}
	return strings.Join(lines, "\n")
}

// tap returns the address that opens the app with the links, or "" when the app has none.
func (w way) tap(text string) string {
	switch {
	case w.Service == model.DNS && w.App.Open == "" && slices.Contains(w.App.Platforms, "android"):
		// The app opens its own links.
		first, _, _ := strings.Cut(text, "\n")
		return first
	case w.App.Open == "":
		return ""
	}
	for range w.App.Encode {
		text = strings.ReplaceAll(url.QueryEscape(text), "+", "%20")
	}
	return w.App.Open + text
}
