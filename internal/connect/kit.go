package connect

import (
	"html/template"
	"slices"

	"github.com/kazempour-dev/rozaneh/internal/links"
	"github.com/kazempour-dev/rozaneh/internal/model"
)

type kit struct {
	*view
	Language, Direction string
	Sections            []kitSection
	Telegram            []telegramLink
	Official            *App
}

type kitSection struct {
	Number, Hint string
	App          App
	Items        []kitItem
}

type kitItem struct {
	Name string
	Text string
	QR   template.HTML
	// Login is set for apps where people type.
	Login *links.Profile
	// File is a download inside the page itself.
	File string
}

// kit collects the resistant ways of a user. OpenVPN is left out: it is among
// the first to be blocked.
func (v *view) kit() kit {
	k := kit{view: v, Language: v.language, Direction: "rtl", Telegram: v.telegram()}
	if v.language == "en" {
		k.Direction = "ltr"
	}
	profiles := slices.DeleteFunc(slices.Clone(v.page.Profiles), func(p links.Profile) bool {
		s, _ := model.FindService(p.Service)
		return s.Resistance == model.Low
	})
	ways := waysFor(v.device, profiles, v.handler.apps)
	for i, w := range ways {
		section := kitSection{Number: v.N(i + 1), Hint: v.T("way." + string(w.Service)), App: w.App}
		for _, p := range w.Profiles {
			item := kitItem{Name: p.Name, Text: p.Text, QR: qr(p.Text), File: p.FileName}
			if p.Kind == links.KindLogin {
				item = kitItem{Name: p.Name, Login: &p}
			}
			section.Items = append(section.Items, item)
		}
		k.Sections = append(k.Sections, section)
		if w.Service == model.DNS {
			i := slices.IndexFunc(v.handler.apps, func(a App) bool { return a.Checksum != "" && slices.Contains(a.Services, model.DNS) })
			k.Official = &v.handler.apps[i]
		}
	}
	return k
}
