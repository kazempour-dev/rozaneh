package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math/rand/v2"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/term"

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
	first, err := o.administrator()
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

type administrator struct{ name, password string }

func (o installOptions) administrator() (administrator, error) {
	a := administrator{o.username, secret.Token(15)}
	if a.name == "" {
		a.name = secret.Word(8)
	}
	if o.passwordFile != "" {
		data, err := os.ReadFile(o.passwordFile)
		if err != nil {
			return a, err
		}
		a.password = strings.TrimSpace(string(data))
		if len([]rune(a.password)) < 12 {
			return a, auth.ErrPassword
		}
	}
	return a, nil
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
	console.Value("username", first.name)
	console.Value("password", first.password)
	console.Say("installed")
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
	content, err := readBackup(o.backup)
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

// askPassword reads from the terminal without showing it, or from a pipe.
func askPassword() (string, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if line = strings.TrimSpace(line); line != "" {
			return line, nil
		}
		return "", err
	}
	console.Say("backupPassword")
	data, err := term.ReadPassword(fd)
	fmt.Println()
	return string(data), err
}

func readBackup(path string) (backup.Content, error) {
	file, err := os.Open(path)
	if err != nil {
		return backup.Content{}, err
	}
	defer file.Close()
	password, err := askPassword()
	if err != nil {
		return backup.Content{}, err
	}
	return backup.Read(file, password)
}
