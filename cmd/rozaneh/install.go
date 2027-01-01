package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"math/rand/v2"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/kazempour-dev/rozaneh/internal/agent"
	"github.com/kazempour-dev/rozaneh/internal/auth"
	"github.com/kazempour-dev/rozaneh/internal/backup"
	"github.com/kazempour-dev/rozaneh/internal/console"
	"github.com/kazempour-dev/rozaneh/internal/core"
	"github.com/kazempour-dev/rozaneh/internal/netrule"
	"github.com/kazempour-dev/rozaneh/internal/release"
	"github.com/kazempour-dev/rozaneh/internal/secret"
	"github.com/kazempour-dev/rozaneh/internal/system"
)

type installOptions struct {
	port                                                           uint
	path, username, passwordFile, address, database, extra, backup string
	mirror, mirrorKey                                              string
	selfSigned                                                     bool
}

func install(ctx context.Context, args []string) error {
	var o installOptions
	err := parse("install", args, func(f *flag.FlagSet) {
		f.UintVar(&o.port, "port", 0, "port of the panel (default: random)")
		f.StringVar(&o.path, "path", "", "secret path of the panel (default: random)")
		f.StringVar(&o.username, "username", "", "name of the administrator (default: random)")
		f.StringVar(&o.passwordFile, "password-file", "", "file with the password of the administrator (default: random password)")
		f.StringVar(&o.address, "address", "", "public address of this server (default: found automatically)")
		f.StringVar(&o.database, "database", "", "postgres:// address (default: SQLite)")
		f.StringVar(&o.backup, "restore", "", "bring back this backup, to move from another server")
		f.StringVar(&o.extra, "config", "", "JSON file with further settings, for closed networks")
		f.StringVar(&o.mirror, "mirror", "", "address of your own mirror for updates")
		f.StringVar(&o.mirrorKey, "mirror-key", "", "file with the public key of that mirror")
		f.BoolVar(&o.selfSigned, "self-signed", false, "do not ask for a trusted certificate")
	})
	if err != nil {
		return err
	}
	program, err := os.Executable()
	if err != nil {
		return err
	}
	folder := filepath.Dir(program)
	m, err := release.ReadManifest(folder)
	if err != nil {
		return err
	}
	console.Say("installing", "version", m.Version)
	version, err := system.Prepare(ctx, folder, system.Server)
	if err != nil {
		return err
	}
	if err := o.writeSource(); err != nil {
		return err
	}
	if _, err := os.Stat(system.ConfigFile); err == nil {
		if err := restartServer(ctx); err != nil {
			return err
		}
		console.Say("alreadyInstalled", "version", version)
		return printPlace(ctx)
	}
	config, err := o.config(ctx)
	if err != nil {
		return err
	}
	first, err := o.administrator(ctx)
	if err != nil {
		return err
	}
	if err := o.firstStart(ctx, &config, first); err != nil {
		return errors.Join(err, os.Remove(system.ConfigFile))
	}
	return nil
}

func (o installOptions) writeSource() error {
	if o.mirror == "" {
		return nil
	}
	key, err := os.ReadFile(o.mirrorKey)
	if err != nil {
		return err
	}
	data, err := json.Marshal(release.Source{Mirror: strings.TrimSuffix(o.mirror, "/"), PublicKey: string(key)})
	if err != nil {
		return err
	}
	return system.WriteConfig(release.SourceFile, data)
}

func (o installOptions) config(ctx context.Context) (core.Config, error) {
	c := core.Config{Listen: uint16(o.port), Database: o.database}
	if o.port > 65535 {
		return c, core.ErrPort
	}
	if o.extra != "" {
		data, err := os.ReadFile(o.extra)
		if err != nil {
			return c, err
		}
		if err := json.Unmarshal(data, &c); err != nil {
			return c, err
		}
	}
	if c.Listen == 0 {
		c.Listen = system.FreePort(rand.IntN)
	}
	if o.path == "" {
		o.path = secret.Word(12)
	}
	var err error
	if c.Path, err = system.CleanPath(o.path); err != nil {
		return c, err
	}
	if o.address != "" {
		c.Address, err = netip.ParseAddr(o.address)
		return c, err
	}
	c.Address, err = system.PublicAddress(ctx)
	return c, err
}

type administrator struct {
	name, password string
	// chosen passwords are not shown again.
	chosen bool
}

func (a administrator) show() {
	console.Value("username", a.name)
	if a.chosen {
		console.Say("passwordChosen")
		return
	}
	console.Value("password", a.password)
}

// administrator takes name and password from the options, asks a person for the rest, and makes up what stays empty.
func (o installOptions) administrator(ctx context.Context) (administrator, error) {
	a := administrator{name: o.username}
	if atTerminal() && o.backup == "" {
		if err := o.ask(ctx, &a); err != nil {
			return a, err
		}
	}
	if a.name == "" {
		a.name = secret.Word(8)
	}
	if a.password == "" {
		a.password = secret.Token(15)
	}
	if o.passwordFile != "" {
		data, err := os.ReadFile(o.passwordFile)
		if err != nil {
			return a, err
		}
		a.password = strings.TrimSpace(string(data))
	}
	return a, auth.CheckAdmin(a.name, a.password)
}

// ask lets the owner choose a name and a password. Enter takes a random one.
func (o installOptions) ask(ctx context.Context, a *administrator) error {
	for a.name == "" {
		console.Say("askUsername")
		name, err := askLine(ctx)
		if err != nil {
			return err
		}
		if name == "" {
			break
		}
		if auth.CheckAdmin(name, secret.Token(15)) != nil {
			console.Say("badUsername")
			continue
		}
		a.name = name
	}
	for o.passwordFile == "" && !a.chosen {
		console.Say("askPassword")
		password, err := askHidden(ctx)
		if err != nil {
			return err
		}
		if password == "" {
			break
		}
		if auth.CheckAdmin("admin", password) != nil {
			console.Say("badPassword")
			continue
		}
		console.Say("askAgain")
		again, err := askHidden(ctx)
		if err != nil {
			return err
		}
		if again != password {
			console.Say("differentPasswords")
			continue
		}
		a.password, a.chosen = password, true
	}
	return nil
}

// firstStart prepares the database before the panel runs for the first time.
func (o installOptions) firstStart(ctx context.Context, config *core.Config, first administrator) error {
	if o.backup != "" {
		if err := o.bringBack(ctx, config); err != nil {
			return err
		}
	}
	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return err
	}
	if err := system.WriteConfig(system.ConfigFile, data); err != nil {
		return err
	}
	if err := o.prepareDatabase(ctx, *config, first); err != nil {
		return err
	}
	if err := errors.Join(system.Own(system.DataDir), restartServer(ctx)); err != nil {
		return err
	}
	if o.backup != "" {
		console.Say("restored")
		return printPlace(ctx)
	}
	if err := printPlace(ctx); err != nil {
		return err
	}
	first.show()
	console.Say("installed")
	console.Say("manage")
	return nil
}

func (o installOptions) prepareDatabase(ctx context.Context, config core.Config, first administrator) error {
	database, _, err := backup.OpenStore(ctx, system.DataDir, config.Database)
	if err != nil {
		return err
	}
	defer database.Close()
	if o.backup == "" {
		if err := auth.New(database).CreateAdmin(ctx, first.name, first.password); err != nil {
			return err
		}
	}
	c, err := core.New(ctx, database, config, agent.NewClient())
	if err != nil {
		return err
	}
	if err := c.EnsurePanelPair(ctx); err != nil {
		return err
	}
	state := c.State()
	if o.selfSigned || state.PanelPair.Trusted || netrule.IsPrivate(state.Address) {
		return nil
	}
	console.Say("trying")
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	// Without a trusted certificate, the self-signed one stays.
	_ = c.TrustAddress(ctx)
	return nil
}

// bringBack loads the backup and returns the panel to the port and path that people know.
func (o installOptions) bringBack(ctx context.Context, config *core.Config) error {
	content, err := readBackup(ctx, o.backup)
	if err != nil {
		return err
	}
	if err := load(ctx, config.Database, content); err != nil {
		return err
	}
	database, _, err := backup.OpenStore(ctx, system.DataDir, config.Database)
	if err != nil {
		return err
	}
	defer database.Close()
	listen, path, err := core.Place(ctx, database)
	if err != nil {
		return err
	}
	if o.port == 0 && listen != 0 {
		config.Listen = listen
	}
	if o.path == "" && path != "" {
		config.Path = path
	}
	return nil
}

func load(ctx context.Context, address string, content backup.Content) error {
	database, _, err := backup.OpenStore(ctx, system.DataDir, address)
	if err != nil {
		return err
	}
	return errors.Join(backup.Restore(ctx, database, system.DataDir, content), database.Close())
}

func restartServer(ctx context.Context) error {
	host := system.Host{Role: system.Server}
	if err := host.Restart(ctx); err != nil {
		return err
	}
	return host.Healthy(ctx)
}

// withCore opens the database of an installed server for one step.
func withCore(ctx context.Context, step func(*core.Core) error) error {
	if system.Current() != system.Server {
		return errNotInstalled
	}
	config, err := system.ReadConfig()
	if err != nil {
		return err
	}
	database, _, err := backup.OpenStore(ctx, system.DataDir, config.Database)
	if err != nil {
		return err
	}
	defer database.Close()
	c, err := core.New(ctx, database, config, agent.NewClient())
	if err != nil {
		return err
	}
	return errors.Join(step(c), system.Own(system.DataDir))
}

func printPlace(ctx context.Context) error {
	return withCore(ctx, func(c *core.Core) error {
		url := c.PanelOrigin() + c.Config.Path
		console.QR(url)
		console.Value("address", url)
		if pair := c.State().PanelPair; !pair.Trusted {
			console.Value("fingerprint", pair.Fingerprint())
			console.Say("selfSigned")
		}
		return nil
	})
}

func readBackup(ctx context.Context, path string) (backup.Content, error) {
	file, err := os.Open(path)
	if err != nil {
		return backup.Content{}, err
	}
	defer file.Close()
	password, err := askPassword(ctx)
	if err != nil {
		return backup.Content{}, err
	}
	return backup.Read(file, password)
}
