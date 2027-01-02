// Package handout packs what a server in Iran needs, so that it never has to
// fetch anything from elsewhere.
package handout

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"text/template"

	"github.com/kazempour-dev/rozaneh/internal/edge"
	"github.com/kazempour-dev/rozaneh/internal/release"
)

// Names inside a handout.
const (
	InvitationName = "invitation.json"
	top            = "rozaneh-edge"
	// releaseSpace is for one archive, with some room to spare.
	releaseSpace = 250 << 20
)

// needed are the files of a version that an edge uses.
var needed = []string{"rozaneh", "cores/rathole", "cores/backpack", "cores/gost", "cores/hysteria", "cores/vaydns-client", "LICENSE", "THIRD_PARTY.md"}

// Archs are the supported architectures.
var Archs = []string{"amd64", "arm64"}

// ErrArch is returned for other architectures.
var ErrArch = errors.New("this architecture is not supported")

// Maker packs handouts and keeps finished ones in Cache.
type Maker struct {
	Source release.Source
	Cache  string
	mu     sync.Mutex
}

// Archive returns the path of the archive for an architecture.
func (m *Maker) Archive(ctx context.Context, arch string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if arch != Archs[0] && arch != Archs[1] {
		return "", ErrArch
	}
	path := filepath.Join(m.Cache, "edge-"+release.Version+"-"+arch+".tar.gz")
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	if err := m.clean(); err != nil {
		return "", err
	}
	folder, err := m.version(ctx, arch)
	if err != nil {
		return "", err
	}
	file, err := os.Create(path + ".new")
	if err != nil {
		return "", err
	}
	if err := errors.Join(pack(file, folder, nil), file.Close()); err != nil {
		return "", err
	}
	return path, os.Rename(path+".new", path)
}

// clean removes the archives of earlier versions.
func (m *Maker) clean() error {
	if err := os.MkdirAll(m.Cache, 0o700); err != nil {
		return err
	}
	entries, err := os.ReadDir(m.Cache)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), "edge-"+release.Version+"-") && !strings.HasPrefix(e.Name(), releasePrefix()) {
			err = errors.Join(err, os.RemoveAll(filepath.Join(m.Cache, e.Name())))
		}
	}
	return err
}

// version returns a folder with all files of this version for an architecture.
func (m *Maker) version(ctx context.Context, arch string) (string, error) {
	if arch == runtime.GOARCH {
		return filepath.EvalSymlinks(release.Root + "current")
	}
	signed, err := m.release(ctx, arch)
	if err != nil {
		return "", err
	}
	archive := filepath.Join(signed, release.ArchiveName(release.Version, arch))
	folder := filepath.Join(m.Cache, arch)
	if err := errors.Join(os.RemoveAll(folder), release.Unpack(archive, folder)); err != nil {
		return "", err
	}
	_, err = release.Check(folder)
	return folder, err
}

func releasePrefix() string { return "release-" + release.Version + "-" }

// Release returns a folder with the signed files of this version, as they were published.
func (m *Maker) Release(ctx context.Context, arch string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !slices.Contains(Archs, arch) {
		return "", ErrArch
	}
	return m.release(ctx, arch)
}

func (m *Maker) release(ctx context.Context, arch string) (string, error) {
	folder := filepath.Join(m.Cache, releasePrefix()+arch)
	if _, err := os.Stat(folder); err == nil {
		return folder, nil
	}
	if err := m.clean(); err != nil {
		return "", err
	}
	if err := release.CheckSpace(m.Cache, releaseSpace); err != nil {
		return "", err
	}
	incoming, err := os.MkdirTemp(m.Cache, releasePrefix())
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(incoming)
	if _, err := m.Source.Fetch(ctx, release.Version, arch, incoming); err != nil {
		return "", err
	}
	return folder, os.Rename(incoming, folder)
}

func pack(to io.Writer, folder string, extra map[string][]byte) error {
	manifest, err := release.ReadManifest(folder)
	if err != nil {
		return err
	}
	files := map[string]string{}
	for _, name := range needed {
		files[name] = manifest.Files[name]
	}
	manifest.Files = files
	data, err := json.Marshal(manifest)
	if err != nil {
		return err
	}
	all := map[string][]byte{release.ManifestName: data}
	for name, content := range extra {
		all[name] = content
	}
	return release.Pack(to, folder, top, func(name string) bool { _, ok := files[name]; return ok }, all)
}

//go:embed run.sh
var runScript []byte

// Bundle writes one file that joins a server without any internet.
func (m *Maker) Bundle(ctx context.Context, to io.Writer, arch string, invitation edge.Invitation) error {
	archive, err := m.Archive(ctx, arch)
	if err != nil {
		return err
	}
	data, err := json.Marshal(invitation)
	if err != nil {
		return err
	}
	folder, err := os.MkdirTemp(m.Cache, "bundle-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(folder)
	if err := release.Unpack(archive, folder); err != nil {
		return err
	}
	return pack(to, folder, map[string][]byte{InvitationName: data, "run.sh": runScript})
}

//go:embed join.sh
var joinText string

var joinScript = template.Must(template.New("join").Parse(joinText))

// Script returns the script behind the join command. Base is the address of
// the files, and certificate is what curl has to trust, or empty for a public one.
func Script(base, certificate string, invitation edge.Invitation) (string, error) {
	data, err := json.Marshal(invitation)
	if err != nil {
		return "", err
	}
	if strings.Contains(base+certificate+string(data), "'") {
		return "", errors.New("unexpected quote in an invitation")
	}
	var b bytes.Buffer
	err = joinScript.Execute(&b, map[string]string{"Base": base, "Certificate": certificate, "Invitation": string(data)})
	return b.String(), err
}
