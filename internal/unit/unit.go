// Package unit describes the systemd services of Rozaneh and renders them with
// one strict set of sandbox rules.
package unit

import (
	"fmt"
	"slices"
	"strings"
)

// Arg is one word of a command line.
type Arg struct {
	text       string
	credential bool
}

// Text is an ordinary word.
func Text(s string) Arg { return Arg{text: s} }

// Credential is the path of a credential file, which only this service can read.
func Credential(name string) Arg { return Arg{text: name, credential: true} }

// Unit is one long-running service.
type Unit struct {
	Name        string
	Description string
	Exec        []Arg
	Environment map[string]string
	// User runs the service. Without it, systemd makes up a user for as long as the service runs.
	User string
	// Credentials names the files that the service gets through LoadCredential.
	Credentials []string
	// Capabilities the service keeps; most need none.
	Capabilities []string
	// Tun gives access to /dev/net/tun and to interface settings.
	Tun bool
	// Root services drop their rights by themselves, as OpenVPN and ocserv do.
	Root bool
	// JIT allows memory that is writable and executable. Some cores are packed and unpack themselves there.
	JIT bool
	// Netlink allows services to read the state of the network.
	Netlink bool
	// Runtime is a folder below /run for the service.
	Runtime string
	// Passable lets other users enter the runtime folder, for services whose workers change their user.
	Passable bool
	// Writable folders outside of Runtime.
	Writable []string
	// Log keeps the output in the journal. Cores that see client addresses must not set it.
	Log bool
	// Target services start with the system.
	After []string
}

// File returns the name of the unit file.
func (u Unit) File() string { return u.Name + ".service" }

// Render returns the unit file. Credentials are read from dir.
func (u Unit) Render(dir string) string {
	var b strings.Builder
	line := func(key, value string) { fmt.Fprintf(&b, "%s=%s\n", key, value) }

	b.WriteString("[Unit]\n")
	line("Description", u.Description)
	line("After", strings.Join(append([]string{"network-online.target"}, u.After...), " "))
	line("Wants", "network-online.target")
	line("StartLimitIntervalSec", "0")

	b.WriteString("\n[Service]\n")
	line("Type", "exec")
	line("ExecStart", u.command())
	line("Restart", "always")
	line("RestartSec", "2")
	line("LimitNOFILE", "1048576")
	for _, key := range sortedKeys(u.Environment) {
		line("Environment", quote(key+"="+u.Environment[key]))
	}
	for _, name := range u.Credentials {
		line("LoadCredential", name+":"+dir+"/"+name)
	}
	if !u.Log {
		line("StandardOutput", "null")
		line("StandardError", "null")
		// Some programs, such as ocserv, write client addresses to the system log
		// whatever their log level is. They cannot reach the log.
		line("InaccessiblePaths", "-/run/systemd/journal/dev-log -/run/systemd/journal/socket -/run/systemd/journal/stdout")
	}
	if u.Runtime != "" {
		line("RuntimeDirectory", u.Runtime)
		if u.Passable {
			line("RuntimeDirectoryMode", "0711")
		} else {
			line("RuntimeDirectoryMode", "0750")
		}
	}
	for _, path := range u.Writable {
		line("ReadWritePaths", path)
	}
	u.renderIdentity(line)
	u.renderSandbox(line)

	b.WriteString("\n[Install]\nWantedBy=multi-user.target\n")
	return b.String()
}

func (u Unit) renderIdentity(line func(key, value string)) {
	switch {
	case u.Root:
	case u.User != "":
		line("User", u.User)
		line("Group", u.User)
	default:
		line("DynamicUser", "yes")
	}
	capabilities := strings.Join(u.Capabilities, " ")
	line("CapabilityBoundingSet", capabilities)
	if !u.Root {
		line("AmbientCapabilities", capabilities)
	}
	line("NoNewPrivileges", "yes")
}

func (u Unit) renderSandbox(line func(key, value string)) {
	families := "AF_UNIX AF_INET AF_INET6"
	if u.Tun || u.Netlink {
		families += " AF_NETLINK"
	}
	line("RestrictAddressFamilies", families)
	if u.Tun {
		line("DevicePolicy", "closed")
		line("DeviceAllow", "/dev/net/tun rw")
	} else {
		line("PrivateDevices", "yes")
	}
	line("ProtectSystem", "strict")
	line("ProtectHome", "yes")
	line("PrivateTmp", "yes")
	line("ProtectClock", "yes")
	line("ProtectHostname", "yes")
	line("ProtectControlGroups", "yes")
	line("ProtectKernelLogs", "yes")
	line("ProtectKernelModules", "yes")
	if !u.Tun {
		line("ProtectKernelTunables", "yes")
	}
	line("ProtectProc", "invisible")
	line("RestrictNamespaces", "yes")
	line("RestrictRealtime", "yes")
	line("RestrictSUIDSGID", "yes")
	line("LockPersonality", "yes")
	if !u.JIT {
		line("MemoryDenyWriteExecute", "yes")
	}
	line("SystemCallArchitectures", "native")
	line("SystemCallFilter", "@system-service")
	line("UMask", "0077")
}

func (u Unit) command() string {
	words := make([]string, len(u.Exec))
	for i, a := range u.Exec {
		if a.credential {
			words[i] = "${CREDENTIALS_DIRECTORY}/" + a.text
		} else {
			words[i] = quote(a.text)
		}
	}
	return strings.Join(words, " ")
}

// quote protects a word from every expansion that systemd knows.
func quote(word string) string {
	word = strings.NewReplacer(`%`, `%%`, `$`, `$$`, `\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(word)
	if word == "" || strings.ContainsAny(word, " \t';\"") {
		return `"` + word + `"`
	}
	return word
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
