package main

import (
	"context"
	"errors"
	"io"
	"strconv"

	"github.com/kazempour-dev/rozaneh/internal/console"
	"github.com/kazempour-dev/rozaneh/internal/system"
)

// choice is one line of the menu.
type choice struct {
	// text is a key of the console texts.
	text string
	run  func(ctx context.Context, args []string) error
	// question must be answered with yes first.
	question string
	// panel choices exist only on the server abroad.
	panel bool
}

var choices = []choice{
	{text: "menu.status", run: status},
	{text: "menu.password", run: resetPassword, question: "resetAsk", panel: true},
	{text: "menu.admin", run: resetAdmin, question: "resetAsk", panel: true},
	{text: "menu.backup", run: makeBackup, panel: true},
	{text: "menu.update", run: update},
	{text: "menu.rollback", run: rollback},
	{text: "menu.uninstall", run: uninstall},
}

func choicesFor(role system.Role) []choice {
	var list []choice
	for _, c := range choices {
		if !c.panel || role == system.Server {
			list = append(list, c)
		}
	}
	return list
}

// menu is for people who do not know the commands. It ends when they leave it or uninstall.
func menu(ctx context.Context) error {
	for system.Present() {
		list := choicesFor(system.Current())
		console.Title("menu")
		for i, c := range list {
			console.Option(strconv.Itoa(i+1), c.text)
		}
		console.Option("0", "menu.leave")
		line, err := askLine(ctx)
		if errors.Is(err, io.EOF) || line == "0" {
			return nil
		}
		if err != nil {
			return err
		}
		n, err := strconv.Atoi(line)
		if err != nil || n < 1 || n > len(list) {
			continue
		}
		if err := list[n-1].start(ctx); err != nil {
			if ctx.Err() != nil {
				return err
			}
			report(err)
		}
	}
	return nil
}

func (c choice) start(ctx context.Context) error {
	if c.question != "" {
		if sure, err := confirm(ctx, c.question); err != nil || !sure {
			return err
		}
	}
	return c.run(ctx, nil)
}
