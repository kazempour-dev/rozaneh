package bot

import (
	"embed"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/model"
)

//go:embed text/*.json
var files embed.FS

var texts = map[string]map[string]string{"fa": load("fa"), "en": load("en")}

func load(language string) map[string]string {
	data, err := files.ReadFile("text/" + language + ".json")
	if err != nil {
		panic(err)
	}
	var t map[string]string
	if err := json.Unmarshal(data, &t); err != nil {
		panic("bot: " + language + ": " + err.Error())
	}
	return t
}

// Knows reports whether the bot speaks a language.
func Knows(language string) bool { return texts[language] != nil }

// speech writes in one language.
type speech string

func (s speech) t(key string, values ...string) string {
	language := texts[string(s)]
	if language == nil {
		language = texts["fa"]
	}
	text, ok := language[key]
	if !ok {
		panic("bot: no text for " + key)
	}
	for i := 0; i+1 < len(values); i += 2 {
		text = strings.ReplaceAll(text, "{"+values[i]+"}", values[i+1])
	}
	return text
}

func (s speech) n(n int) string { return s.digits(strconv.Itoa(n)) }

func (s speech) digits(text string) string {
	if s == "en" {
		return text
	}
	return strings.Map(func(r rune) rune {
		switch {
		case r >= '0' && r <= '9':
			return r - '0' + '۰'
		case r == '.':
			return '٫'
		}
		return r
	}, text)
}

func (s speech) size(bytes int64) string {
	const gigabyte = 1 << 30
	if bytes < gigabyte {
		return s.t("size.mb", "n", s.n(int(bytes>>20)))
	}
	number := strconv.FormatFloat(float64(bytes)/gigabyte, 'f', 1, 64)
	return s.t("size.gb", "n", s.digits(strings.TrimSuffix(number, ".0")))
}

// plan describes a plan by its name, or by its limits without one.
func (s speech) plan(p model.Plan) string {
	if p.Name != "" {
		return p.Name
	}
	size, days := s.t("size.any"), s.t("days.any")
	if p.Quota > 0 {
		size = s.size(p.Quota)
	}
	if p.Days > 0 {
		days = s.t("days", "n", s.n(p.Days))
	}
	return s.t("plan", "size", size, "days", days, "devices", s.n(p.Devices))
}

// user describes a user in a few lines.
func (s speech) user(u model.User, devices int, seen, now time.Time) string {
	used := s.size(u.UsedBytes)
	if u.QuotaBytes > 0 {
		used = s.t("user.used", "used", used, "quota", s.size(u.QuotaBytes))
	}
	left := s.t("days.any")
	switch {
	case u.Lasts > 0:
		left = s.t("user.waits", "n", s.n(u.Lasts))
	case !u.ExpiresAt.IsZero():
		left = s.t("user.left", "n", s.n(max(0, int((u.ExpiresAt.Sub(now).Hours()+23)/24))))
	}
	state := u.StateAt(now)
	text := s.t("user", "name", u.Nickname, "state", signs[state]+" "+s.t("state."+string(state)), "used", used, "left", left,
		"devices", s.n(devices), "limit", s.n(u.Devices))
	if devices == 0 {
		text += "\n" + s.t("user.seen", "ago", s.ago(seen, now))
	}
	return text
}

// ago tells how long a moment is over, and that it is unknown if there is none.
func (s speech) ago(moment, now time.Time) string {
	minutes := max(0, int(now.Sub(moment).Minutes()))
	switch {
	case moment.IsZero():
		return s.t("ago.none")
	case minutes < 60:
		return s.t("ago.minutes", "n", s.n(minutes))
	case minutes < 48*60:
		return s.t("ago.hours", "n", s.n(minutes/60))
	}
	return s.t("ago.days", "n", s.n(minutes/60/24))
}

var signs = map[model.State]string{model.Active: "🟢", model.Paused: "⏸", model.Expired: "⌛", model.Exhausted: "🔴"}
