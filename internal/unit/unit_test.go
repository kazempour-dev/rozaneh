package unit

import (
	"strings"
	"testing"
)

func TestRender(t *testing.T) {
	got := Unit{
		Name: "rozaneh-x", Description: "X", Exec: []Arg{Text("/opt/x"), Text("-c"), Credential("x.json"), Text("a b$c%d")},
		Credentials: []string{"x.json"}, Environment: map[string]string{"B": "2", "A": "1"},
	}.Render("/var/lib/agent/x")
	for _, want := range []string{
		`ExecStart=/opt/x -c ${CREDENTIALS_DIRECTORY}/x.json "a b$$c%%d"`,
		"LoadCredential=x.json:/var/lib/agent/x/x.json",
		"DynamicUser=yes", "CapabilityBoundingSet=\n", "StandardError=null", "InaccessiblePaths=-/run/systemd/journal/dev-log", "PrivateDevices=yes",
		"Environment=A=1\nEnvironment=B=2",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
}

func TestQuoteKeepsOneLine(t *testing.T) {
	if got := quote("a\nExecStartPre=/bin/evil"); strings.Contains(got, "\n") {
		t.Errorf("a value opened a new line: %q", got)
	}
}
