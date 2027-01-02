// Command rozaneh is the whole of Rozaneh: panel, agent, edge and installer.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"

	"github.com/kazempour-dev/rozaneh/internal/agent"
	"github.com/kazempour-dev/rozaneh/internal/backup"
	"github.com/kazempour-dev/rozaneh/internal/code"
	"github.com/kazempour-dev/rozaneh/internal/console"
	"github.com/kazempour-dev/rozaneh/internal/distro"
	"github.com/kazempour-dev/rozaneh/internal/dnspath"
	"github.com/kazempour-dev/rozaneh/internal/driver/openvpn"
	"github.com/kazempour-dev/rozaneh/internal/edge"
	"github.com/kazempour-dev/rozaneh/internal/mtproto"
	"github.com/kazempour-dev/rozaneh/internal/panel"
	"github.com/kazempour-dev/rozaneh/internal/relay"
	"github.com/kazempour-dev/rozaneh/internal/release"
	"github.com/kazempour-dev/rozaneh/internal/system"
)

type command struct {
	run func(ctx context.Context, args []string) error
	// root commands change the server. Internal ones are for units and stay out of the help.
	root, internal bool
	help           string
}

var commands = map[string]command{
	"install":        {run: install, root: true, help: "install from an unpacked release, or repair an installation"},
	"join":           {run: join, root: true, help: "join this server to a server abroad"},
	"status":         {run: status, root: true, help: "show what runs, the address of the panel and the username"},
	"update":         {run: update, root: true, help: "update to the newest version, or from --file"},
	"rollback":       {run: rollback, root: true, help: "return to the version before the last update"},
	"reset-admin":    {run: resetAdmin, root: true, help: "make a new username and password"},
	"reset-password": {run: resetPassword, root: true, help: "make a new password and keep the username"},
	"backup":         {run: makeBackup, root: true, help: "write an encrypted backup"},
	"restore":        {run: restore, root: true, help: "replace everything with a backup"},
	"uninstall":      {run: uninstall, root: true, help: "remove Rozaneh and its data"},
	"version":        {run: version, help: "print the version"},

	"panel":             {run: runPanel, internal: true},
	"agent":             {run: runAgent, internal: true},
	"edge":              {run: runEdge, internal: true},
	"dns-router":        {run: runRouter, internal: true},
	"dns-proxy":         {run: withPath(dnspath.RunProxy), internal: true},
	"telegram-proxy":    {run: runTelegram, internal: true},
	"dns-entry":         {run: withPath(dnspath.RunEntry), internal: true},
	"ingress":           {run: withPath(relay.RunIngress), internal: true},
	openvpn.AuthCommand: {run: openVPNAuth, internal: true},
}

var order = []string{"install", "join", "status", "update", "rollback", "reset-password", "reset-admin", "backup", "restore", "uninstall", "version"}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := dispatch(ctx, os.Args[1:])
	stop()
	switch {
	case err == nil:
	case errors.Is(err, context.Canceled):
		os.Exit(130)
	case errors.Is(err, flag.ErrHelp):
		os.Exit(2)
	default:
		console.Out = os.Stderr
		report(err)
		os.Exit(1)
	}
}

func report(err error) {
	for known, key := range map[error]string{
		errRoot: "needsRoot", errNotInstalled: "notInstalled", system.ErrAddress: "addressNeeded", system.ErrRole: "otherRole",
		code.ErrFormat: "codeFormat", code.ErrVersion: "codeVersion", code.ErrChecksum: "codeChecksum",
		edge.ErrCode: "codeUsed", edge.ErrNoReply: "noReply",
		release.ErrSignature: "signature", release.ErrChecksum: "damaged", release.ErrOlder: "older", release.ErrNoPrevious: "noPrevious", release.ErrSpace: "space",
		backup.ErrPassword: "backupWrong", backup.ErrShort: "backupShort", backup.ErrDamaged: "backupDamaged",
		distro.ErrUnsupported: "unsupported", agent.ErrPackages: "packages",
	} {
		if errors.Is(err, known) {
			console.Say(key)
			return
		}
	}
	console.Say("failed", "error", err.Error())
}

var (
	errRoot         = errors.New("this command needs root")
	errNotInstalled = errors.New("not installed")
	errLogin        = errors.New("wrong name or password")
	errArguments    = errors.New("unexpected arguments")
)

func dispatch(ctx context.Context, args []string) error {
	if len(args) == 0 {
		if atTerminal() && system.Present() {
			if os.Geteuid() != 0 {
				return errRoot
			}
			return menu(ctx)
		}
		usage()
		return flag.ErrHelp
	}
	c, ok := commands[args[0]]
	if !ok {
		usage()
		return flag.ErrHelp
	}
	if c.root && os.Geteuid() != 0 {
		return errRoot
	}
	return c.run(ctx, args[1:])
}

func usage() {
	fmt.Fprintln(os.Stderr, "rozaneh <command> [options]")
	for _, name := range order {
		fmt.Fprintf(os.Stderr, "  %-14s %s\n", name, commands[name].help)
	}
}

func parse(name string, args []string, define func(*flag.FlagSet)) error {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	define(flags)
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("%w: %v", errArguments, flags.Args())
	}
	return nil
}

func version(context.Context, []string) error {
	fmt.Println(release.Version)
	return nil
}

func runPanel(ctx context.Context, _ []string) error {
	config, err := system.ReadConfig()
	if err != nil {
		return err
	}
	return panel.Run(ctx, system.DataDir, config, agent.NewClient())
}

func runAgent(ctx context.Context, _ []string) error {
	a, err := agent.New()
	if err != nil {
		return err
	}
	go a.Restore(ctx)
	return a.Serve(ctx, operations{})
}

func runEdge(ctx context.Context, _ []string) error {
	memory, err := edge.OpenMemory(edge.DefaultMemory(system.DataDir))
	if err != nil {
		return err
	}
	source, err := release.LoadSource()
	if err != nil {
		return err
	}
	r := edge.Runner{Memory: memory, Agent: agent.NewClient(), Version: release.Version, Source: source, Inbox: system.InboxDir}
	return r.Run(ctx)
}

func withPath(run func(context.Context, string) error) func(context.Context, []string) error {
	return func(ctx context.Context, args []string) error {
		if len(args) != 1 {
			return errArguments
		}
		return run(ctx, args[0])
	}
}

func runTelegram(ctx context.Context, args []string) error {
	if len(args) != 2 {
		return errArguments
	}
	port, err := strconv.ParseUint(args[0], 10, 16)
	if err != nil {
		return err
	}
	return mtproto.Run(ctx, uint16(port), args[1])
}

func runRouter(ctx context.Context, args []string) error {
	if len(args) != 1 {
		return errArguments
	}
	data, err := os.ReadFile(args[0])
	if err != nil {
		return err
	}
	var config dnspath.RouterConfig
	if err := json.Unmarshal(data, &config); err != nil {
		return err
	}
	return dnspath.RunRouter(ctx, config)
}

func openVPNAuth(_ context.Context, args []string) error {
	if len(args) != 2 {
		return errArguments
	}
	users, err := os.ReadFile(args[0])
	if err != nil {
		return err
	}
	// OpenVPN writes the name and the password on two lines.
	login, err := os.ReadFile(args[1])
	if err != nil {
		return err
	}
	name, password, _ := strings.Cut(strings.TrimSpace(string(login)), "\n")
	if !openvpn.CheckLogin(string(users), name, strings.TrimSpace(password)) {
		return errLogin
	}
	return nil
}

// operations are what the panel may ask of the installation itself.
type operations struct{}

func (operations) Update(ctx context.Context, version string) error {
	if err := release.CheckVersion(version); err != nil {
		return err
	}
	return release.Detach(ctx, "update", "--version", version)
}

func (operations) Receive(ctx context.Context, version string) error {
	if err := release.CheckVersion(version); err != nil {
		return err
	}
	return release.Detach(ctx, "update", "--received", "--version", version)
}

func (operations) Rollback(ctx context.Context) error { return release.Detach(ctx, "rollback") }
