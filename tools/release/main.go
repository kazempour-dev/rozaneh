// Command release builds what users download: one archive for each
// architecture, with Rozaneh and all cores at their pinned checksums.
//
//	go run ./tools/release build  -arch amd64 -out dist
//	go run ./tools/release bundle -arch amd64 -out dist -packages dir
//	go run ./tools/release pack   -arch amd64 -out dist (after the folder was edited)
//	go run ./tools/release sums   -out dist [-key mirror.key]
package main

import (
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/kazempour-dev/rozaneh/internal/release"
)

func main() {
	log.SetFlags(0)
	if len(os.Args) < 2 {
		log.Fatal("usage: release build|pack|bundle|sums [options]")
	}
	flags := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	arch := flags.String("arch", "amd64", "architecture")
	out := flags.String("out", "dist", "folder of the results")
	packages := flags.String("packages", "", "folder with one folder of packages for each distribution")
	key := flags.String("key", "", "ECDSA key of an own mirror")
	version := flags.String("version", "", "version to build (default: the file VERSION)")
	_ = flags.Parse(os.Args[2:])
	if *version == "" {
		data, err := os.ReadFile("VERSION")
		if err != nil {
			log.Fatal(err)
		}
		*version = strings.TrimSpace(string(data))
	}
	b := builder{version: *version, arch: *arch, out: *out}
	var err error
	switch os.Args[1] {
	case "build":
		err = b.build()
	case "pack":
		err = b.pack(release.ArchiveName(b.version, b.arch), nil)
	case "bundle":
		err = b.bundle(*packages)
	case "sums":
		err = b.sums(*key)
	default:
		err = errors.New("unknown command " + os.Args[1])
	}
	if err != nil {
		log.Fatal(err)
	}
}

type builder struct{ version, arch, out string }

func (b builder) folder() string { return filepath.Join(b.out, "rozaneh-"+b.version+"-"+b.arch) }

// texts travel with every copy, as the licences ask.
var texts = []string{"LICENSE", "THIRD_PARTY.md"}

func (b builder) build() error {
	folder := b.folder()
	if err := errors.Join(os.RemoveAll(folder), os.MkdirAll(filepath.Join(folder, "cores"), 0o755)); err != nil {
		return err
	}
	list, err := readCores()
	if err != nil {
		return err
	}
	for _, c := range list {
		if err := c.place(b.arch, filepath.Join(folder, "cores", c.Name)); err != nil {
			return fmt.Errorf("%s: %w", c.Name, err)
		}
	}
	flags := "-s -w -X github.com/kazempour-dev/rozaneh/internal/release.Version=" + b.version
	if err := goBuild(".", b.arch, "./cmd/rozaneh", filepath.Join(folder, "rozaneh"), flags); err != nil {
		return err
	}
	for _, name := range texts {
		if err := copyFile(name, filepath.Join(folder, name), 0o644); err != nil {
			return err
		}
	}
	return b.pack(release.ArchiveName(b.version, b.arch), nil)
}

// bundle adds the packages of the distributions and the installer.
func (b builder) bundle(packages string) error {
	folder := b.folder()
	if packages != "" {
		if err := os.CopyFS(filepath.Join(folder, "packages"), os.DirFS(packages)); err != nil {
			return err
		}
	}
	script, err := os.ReadFile("install.sh")
	if err != nil {
		return err
	}
	err = b.pack("rozaneh-"+b.version+"-offline-linux-"+b.arch+".tar.gz", map[string][]byte{"install.sh": script})
	return errors.Join(err, os.RemoveAll(filepath.Join(folder, "packages")))
}

func (b builder) pack(name string, extra map[string][]byte) error {
	folder := b.folder()
	m := release.Manifest{Version: b.version, Arch: b.arch, Files: map[string]string{}}
	err := filepath.WalkDir(folder, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() == release.ManifestName {
			return err
		}
		relative, err := filepath.Rel(folder, path)
		if err != nil {
			return err
		}
		m.Files[relative], err = hash(path)
		return err
	})
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(folder, release.ManifestName), data, 0o644); err != nil {
		return err
	}
	file, err := os.Create(filepath.Join(b.out, name))
	if err != nil {
		return err
	}
	everything := func(string) bool { return true }
	return errors.Join(release.Pack(file, folder, strings.TrimSuffix(name, ".tar.gz"), everything, extra), file.Close())
}

const sumsName = "SHA256SUMS"

// sums lists all archives. With a key, it also signs the list for an own mirror.
func (b builder) sums(key string) error {
	archives, err := filepath.Glob(filepath.Join(b.out, "rozaneh-"+b.version+"-*.tar.gz"))
	if err != nil {
		return err
	}
	var list strings.Builder
	for _, path := range archives {
		sum, err := hash(path)
		if err != nil {
			return err
		}
		fmt.Fprintf(&list, "%s  %s\n", sum, filepath.Base(path))
	}
	if err := os.WriteFile(filepath.Join(b.out, sumsName), []byte(list.String()), 0o644); err != nil || key == "" {
		return err
	}
	signature, err := sign(key, []byte(list.String()))
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(b.out, sumsName+".sig"), []byte(signature+"\n"), 0o644)
}

func sign(key string, text []byte) (string, error) {
	data, err := os.ReadFile(key)
	if err != nil {
		return "", err
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return "", errors.New("the key is not PEM")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return "", err
	}
	signer, ok := parsed.(*ecdsa.PrivateKey)
	if !ok {
		return "", errors.New("the key is not ECDSA")
	}
	digest := sha256.Sum256(text)
	signature, err := ecdsa.SignASN1(rand.Reader, signer, digest[:])
	return base64.StdEncoding.EncodeToString(signature), err
}

func hash(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	h := sha256.New()
	_, err = io.Copy(h, file)
	return hex.EncodeToString(h.Sum(nil)), err
}

func copyFile(from, to string, mode os.FileMode) error {
	data, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	return os.WriteFile(to, data, mode)
}

// goBuild makes a static program that is the same on every computer.
func goBuild(dir, arch, what, to, ldflags string) error {
	to, err := filepath.Abs(to)
	if err != nil {
		return err
	}
	cmd := exec.Command("go", "build", "-trimpath", "-buildvcs=false", "-ldflags", ldflags, "-o", to, what)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=linux", "GOARCH="+arch)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}
