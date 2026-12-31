package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/kazempour-dev/rozaneh/internal/console"
	"github.com/kazempour-dev/rozaneh/internal/system"
)

func TestMenuOffersWhatTheServerCanDo(t *testing.T) {
	var out bytes.Buffer
	old := console.Out
	console.Out = &out
	defer func() { console.Out = old }()
	for role, want := range map[system.Role]int{system.Server: len(choices), system.Edge: 4, system.None: 4} {
		list := choicesFor(role)
		if len(list) != want || list[len(list)-1].text != "menu.uninstall" {
			t.Errorf("%q has %d choices", role, len(list))
		}
	}
	for _, c := range choices {
		console.Option("1", c.text)
		if c.question != "" {
			console.Say(c.question)
		}
	}
	if !strings.Contains(out.String(), "Uninstall Rozaneh") {
		t.Error("nobody finds the way to uninstall")
	}
}

func TestEveryCommandIsInTheHelp(t *testing.T) {
	shown := map[string]bool{}
	for _, name := range order {
		shown[name] = true
	}
	for name, c := range commands {
		if shown[name] == c.internal {
			t.Errorf("%s: shown %v, internal %v", name, shown[name], c.internal)
		}
	}
}
