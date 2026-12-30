package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/agent"
	"github.com/kazempour-dev/rozaneh/internal/auth"
	"github.com/kazempour-dev/rozaneh/internal/backup"
	"github.com/kazempour-dev/rozaneh/internal/console"
	"github.com/kazempour-dev/rozaneh/internal/core"
	"github.com/kazempour-dev/rozaneh/internal/release"
	"github.com/kazempour-dev/rozaneh/internal/system"
)

func status(ctx context.Context, args []string) error {
	if err := parse("status", args, func(*flag.FlagSet) {}); err != nil {
		return err
	}
	role := system.Current()
	if role == system.None {
		return errNotInstalled
	}
	console.Value("version", release.Current())
	if role == system.Edge {
		console.ValueText("role", "roleEdge")
	} else {
		console.ValueText("role", "roleServer")
	}
	running := map[string]bool{}
	for _, name := range role.Units() {
		running[name] = system.Running(ctx, name)
	}
	services, err := agent.NewClient().Services(ctx)
	maps.Copy(running, services)
	for _, name := range slices.Sorted(maps.Keys(running)) {
		if running[name] {
			console.ValueText("service", "running", name)
		} else {
			console.ValueText("service", "stopped", name)
		}
	}
	if err != nil || role == system.Edge {
		return err
	}
	return withCore(ctx, func(c *core.Core) error {
		console.Value("address", c.PanelOrigin()+c.Config.Path)
		return nil
	})
}

func update(ctx context.Context, args []string) error {
	var wanted, file string
	err := parse("update", args, func(f *flag.FlagSet) {
		f.StringVar(&wanted, "version", "", "version to install (default: the newest)")
		f.StringVar(&file, "file", "", "release archive that you have copied to this server and checked")
	})
	if err != nil {
		return err
	}
	role := system.Current()
	if role == system.None {
		return errNotInstalled
	}
	host := system.Host{Role: role}
	if file != "" {
		wanted, err = release.UpdateFrom(ctx, file, host)
	} else {
		wanted, err = updateFromSource(ctx, wanted, host)
	}
	if errors.Is(err, release.ErrOlder) {
		console.Say("newest", "version", release.Current())
		return nil
	}
	if err != nil {
		return err
	}
	console.Say("updated", "version", wanted)
	return nil
}

func updateFromSource(ctx context.Context, wanted string, host release.Host) (string, error) {
	source, err := release.LoadSource()
	if err != nil {
		return "", err
	}
	if wanted == "" {
		if wanted, err = source.Latest(ctx); err != nil {
			return "", err
		}
	}
	return wanted, release.Update(ctx, source, wanted, host)
}

func rollback(ctx context.Context, args []string) error {
	if err := parse("rollback", args, func(*flag.FlagSet) {}); err != nil {
		return err
	}
	role := system.Current()
	if role == system.None {
		return errNotInstalled
	}
	if err := release.Rollback(ctx, system.Host{Role: role}); err != nil {
		return err
	}
	console.Say("rolledBack", "version", release.Current())
	return nil
}

func resetAdmin(ctx context.Context, args []string) error {
	var o installOptions
	err := parse("reset-admin", args, func(f *flag.FlagSet) {
		f.StringVar(&o.username, "username", "", "new name (default: random)")
		f.StringVar(&o.passwordFile, "password-file", "", "file with the new password (default: random password)")
	})
	if err != nil {
		return err
	}
	next, err := o.administrator()
	if err != nil {
		return err
	}
	err = withCore(ctx, func(c *core.Core) error { return auth.New(c.Store).CreateAdmin(ctx, next.name, next.password) })
	if err != nil {
		return err
	}
	if err := printPlace(ctx); err != nil {
		return err
	}
	console.Value("username", next.name)
	console.Value("password", next.password)
	console.Say("reset")
	return nil
}

func makeBackup(ctx context.Context, args []string) error {
	var path string
	err := parse("backup", args, func(f *flag.FlagSet) {
		f.StringVar(&path, "to", "", "path of the new file (default: a dated file in this folder)")
	})
	if err != nil {
		return err
	}
	if system.Current() != system.Server {
		return errNotInstalled
	}
	if path == "" {
		path = "rozaneh-" + time.Now().UTC().Format("2006-01-02-1504") + ".backup"
	}
	password, err := askPassword()
	if err != nil {
		return err
	}
	config, err := system.ReadConfig()
	if err != nil {
		return err
	}
	database, key, err := backup.OpenStore(ctx, system.DataDir, config.Database)
	if err != nil {
		return err
	}
	defer database.Close()
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	err = errors.Join(backup.Write(ctx, file, database, key, release.Version, password), file.Close(), system.Own(system.DataDir))
	if err != nil {
		return errors.Join(err, os.Remove(path))
	}
	if full, err := filepath.Abs(path); err == nil {
		path = full
	}
	console.Say("backupDone", "path", path)
	return nil
}

func restore(ctx context.Context, args []string) error {
	var path string
	err := parse("restore", args, func(f *flag.FlagSet) { f.StringVar(&path, "from", "", "path of the backup") })
	if err != nil {
		return err
	}
	if system.Current() != system.Server {
		return errNotInstalled
	}
	content, err := readBackup(path)
	if err != nil {
		return err
	}
	config, err := system.ReadConfig()
	if err != nil {
		return err
	}
	if err := system.Stop(ctx, system.Server); err != nil {
		return err
	}
	err = errors.Join(load(ctx, config.Database, content), system.Own(system.DataDir), restartServer(ctx))
	if err != nil {
		return err
	}
	console.Say("restored")
	return printPlace(ctx)
}

func uninstall(ctx context.Context, args []string) error {
	var yes bool
	if err := parse("uninstall", args, func(f *flag.FlagSet) { f.BoolVar(&yes, "yes", false, "do not ask") }); err != nil {
		return err
	}
	role := system.Current()
	if role == system.None {
		return errNotInstalled
	}
	if !yes {
		console.Say("uninstallAsk")
		line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		if strings.TrimSpace(line) != "yes" {
			console.Say("cancelled")
			return nil
		}
	}
	packages, err := system.Uninstall(ctx, role)
	if err != nil {
		return err
	}
	console.Say("uninstalled")
	if len(packages) > 0 {
		console.Say("packagesLeft", "names", strings.Join(packages, " "))
	}
	return nil
}
