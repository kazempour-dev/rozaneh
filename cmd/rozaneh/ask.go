package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"

	"golang.org/x/term"

	"github.com/kazempour-dev/rozaneh/internal/console"
)

var input = bufio.NewReader(os.Stdin)

func atTerminal() bool { return term.IsTerminal(int(os.Stdin.Fd())) }

// wait returns the answer of a person, or ends when the person presses Ctrl+C.
func wait(ctx context.Context, read func() (string, error)) (string, error) {
	type answer struct {
		text string
		err  error
	}
	answers := make(chan answer, 1)
	go func() {
		text, err := read()
		answers <- answer{strings.TrimSpace(text), err}
	}()
	select {
	case a := <-answers:
		return a.text, a.err
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func askLine(ctx context.Context) (string, error) {
	return wait(ctx, func() (string, error) { return input.ReadString('\n') })
}

// confirm asks for the word yes. Everything else changes nothing.
func confirm(ctx context.Context, question string) (bool, error) {
	console.Say(question)
	line, err := askLine(ctx)
	if ctx.Err() != nil {
		return false, err
	}
	if line != "yes" {
		console.Say("cancelled")
		return false, nil
	}
	return true, nil
}

// askPassword reads from the terminal without showing it, or from a pipe.
func askPassword(ctx context.Context) (string, error) {
	if !atTerminal() {
		line, err := askLine(ctx)
		if line != "" {
			return line, nil
		}
		return "", err
	}
	console.Say("backupPassword")
	return askHidden(ctx)
}

// askHidden reads from the terminal without showing what is typed.
func askHidden(ctx context.Context) (string, error) {
	fd := int(os.Stdin.Fd())
	before, err := term.GetState(fd)
	if err != nil {
		return "", err
	}
	password, err := wait(ctx, func() (string, error) {
		data, err := term.ReadPassword(fd)
		return string(data), err
	})
	fmt.Println()
	if ctx.Err() != nil {
		_ = term.Restore(fd, before)
	}
	return password, err
}
