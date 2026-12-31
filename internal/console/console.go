// Package console writes messages for people who sit at a terminal, in Persian and English.
package console

import (
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	qrcode "github.com/skip2/go-qrcode"
)

//go:embed text/*.json
var files embed.FS

var persian, english = load("fa"), load("en")

func load(language string) map[string]string {
	data, err := files.ReadFile("text/" + language + ".json")
	if err != nil {
		panic(err)
	}
	var texts map[string]string
	if err := json.Unmarshal(data, &texts); err != nil {
		panic("console: " + language + ": " + err.Error())
	}
	return texts
}

// Out receives all messages.
var Out io.Writer = os.Stdout

// Say prints a message in both languages. Values fill the placeholders by name.
func Say(key string, values ...string) {
	fmt.Fprintf(Out, "%s\n%s\n", text(persian, key, values), text(english, key, values))
}

func text(from map[string]string, key string, values []string) string {
	message, ok := from[key]
	if !ok {
		panic("console: no text for " + key)
	}
	for i := 0; i+1 < len(values); i += 2 {
		message = strings.ReplaceAll(message, "{"+values[i]+"}", values[i+1])
	}
	return message
}

// Value prints something to copy on a line of its own.
func Value(name, value string) {
	fmt.Fprintf(Out, "  %s / %s: %s\n", text(persian, name, nil), text(english, name, nil), value)
}

// QR draws a code with block characters.
func QR(content string) {
	if code, err := qrcode.New(content, qrcode.Low); err == nil {
		fmt.Fprint(Out, code.ToSmallString(false))
	}
}

// ValueText prints a value that is itself a translated word, with names between the two.
func ValueText(name, key string, between ...string) {
	middle := strings.Join(append(between, ""), " ")
	fmt.Fprintf(Out, "  %s / %s: %s%s / %s\n", text(persian, name, nil), text(english, name, nil), middle, text(persian, key, nil), text(english, key, nil))
}

// Title starts a list of options.
func Title(key string) {
	fmt.Fprintf(Out, "\n%s / %s\n", text(persian, key, nil), text(english, key, nil))
}

// Option prints one line of a list from which people choose by number.
func Option(number, key string) {
	fmt.Fprintf(Out, "  %s) %s / %s\n", number, text(persian, key, nil), text(english, key, nil))
}

// Code prints a long code alone, so that it is easy to copy.
func Code(code string) { fmt.Fprintf(Out, "\n%s\n\n", code) }
