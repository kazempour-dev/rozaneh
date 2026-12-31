// Package release fetches, checks, installs and swaps versions of Rozaneh.
package release

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/x509"
	_ "embed" // For the public keys of Sigstore.
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// Version is the version of this program. The build sets it.
var Version = "0.0.0-dev"

// Repository is where official releases come from.
const Repository = "kazempour-dev/rozaneh"

// Source says where versions come from and who signs them. The zero value is
// the official one. An own mirror has its own address and key.
type Source struct {
	Mirror string `json:"mirror,omitempty"`
	// PublicKey is the PEM of the mirror's ECDSA key.
	PublicKey string `json:"publicKey,omitempty"`
}

// SourceFile is written by the installer. Only root can change it.
const SourceFile = "/etc/rozaneh/release.json"

// LoadSource reads the source of this installation.
func LoadSource() (Source, error) {
	var s Source
	data, err := os.ReadFile(SourceFile)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	return s, json.Unmarshal(data, &s)
}

// Errors that the panel explains in words.
var (
	ErrSignature = errors.New("the signature of the release is not valid")
	ErrChecksum  = errors.New("a file of the release is damaged")
	ErrVersion   = errors.New("this is not a version number")
)

var versionPattern = regexp.MustCompile(`^\d{1,4}\.\d{1,4}\.\d{1,4}(-[a-z0-9.]{1,20})?$`)

// CheckVersion accepts version numbers only, because they become parts of paths.
func CheckVersion(v string) error {
	if !versionPattern.MatchString(v) {
		return ErrVersion
	}
	return nil
}

func (s Source) latestURL() string {
	if s.Mirror != "" {
		return s.Mirror + "/VERSION"
	}
	return "https://raw.githubusercontent.com/" + Repository + "/main/VERSION"
}

func (s Source) fileURL(version, name string) string {
	if s.Mirror != "" {
		return s.Mirror + "/v" + version + "/" + name
	}
	return "https://github.com/" + Repository + "/releases/download/v" + version + "/" + name
}

// Latest asks for the newest version. It is the only automatic request to the project.
func (s Source) Latest(ctx context.Context) (string, error) {
	data, err := get(ctx, s.latestURL(), 1<<10)
	if err != nil {
		return "", err
	}
	version := strings.TrimSpace(string(data))
	return version, CheckVersion(version)
}

func get(ctx context.Context, url string, limit int64) ([]byte, error) {
	var b bytes.Buffer
	if err := download(ctx, url, &b, limit); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func download(ctx context.Context, url string, to io.Writer, limit int64) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	request.Header.Set("User-Agent", "update-client")
	response, err := (&http.Client{Timeout: 30 * time.Minute}).Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered %s", request.URL.Host, response.Status)
	}
	n, err := io.Copy(to, io.LimitReader(response.Body, limit+1))
	if err == nil && n > limit {
		err = errors.New("the download is larger than expected")
	}
	return err
}

// ArchiveName is the release file of one architecture.
func ArchiveName(version, arch string) string {
	return "rozaneh-" + version + "-linux-" + arch + ".tar.gz"
}

const (
	sumsName    = "SHA256SUMS"
	maxArchive  = 1 << 30
	maxUnpacked = 2 << 30
)

// Fetch downloads the archive of a version, checks signature and checksum, and
// returns its path inside the folder.
func (s Source) Fetch(ctx context.Context, version, arch, folder string) (string, error) {
	if err := CheckVersion(version); err != nil {
		return "", err
	}
	sums, err := get(ctx, s.fileURL(version, sumsName), 1<<20)
	if err != nil {
		return "", err
	}
	if err := s.verify(ctx, version, sums, folder); err != nil {
		return "", err
	}
	name := ArchiveName(version, arch)
	want, err := sumOf(sums, name)
	if err != nil {
		return "", err
	}
	path := filepath.Join(folder, name)
	if hash, err := hashFile(path); err == nil && hash == want {
		return path, nil
	}
	if err := fetchFile(ctx, s.fileURL(version, name), path, want, maxArchive); err != nil {
		return "", err
	}
	return path, nil
}

func fetchFile(ctx context.Context, url, path, want string, limit int64) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	err = errors.Join(download(ctx, url, file, limit), file.Close())
	if err == nil {
		var got string
		if got, err = hashFile(path); err == nil && got != want {
			err = ErrChecksum
		}
	}
	if err != nil {
		os.Remove(path)
	}
	return err
}

func sumOf(sums []byte, name string) (string, error) {
	for line := range strings.Lines(string(sums)) {
		fields := strings.Fields(line)
		if len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == name && len(fields[0]) == 64 {
			return fields[0], nil
		}
	}
	return "", fmt.Errorf("%w: %s is not in %s", ErrChecksum, name, sumsName)
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (s Source) verify(ctx context.Context, version string, sums []byte, folder string) error {
	if s.Mirror == "" {
		return s.verifyKeyless(ctx, version, sums, folder)
	}
	signature, err := get(ctx, s.fileURL(version, sumsName+".sig"), 1<<10)
	if err != nil {
		return err
	}
	return verifyKey(s.PublicKey, sums, signature)
}

func verifyKey(publicKey string, data, signature []byte) error {
	block, _ := pem.Decode([]byte(publicKey))
	if block == nil {
		return ErrSignature
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return ErrSignature
	}
	key, ok := parsed.(*ecdsa.PublicKey)
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(signature)))
	sum := sha256.Sum256(data)
	if !ok || err != nil || !ecdsa.VerifyASN1(key, sum[:], raw) {
		return ErrSignature
	}
	return nil
}

// trustedRoot holds the public keys of Sigstore. Its own server refuses some
// countries, Iran among them, so the program brings the keys along. A copy is
// in install.sh.
//
//go:embed trusted_root.json
var trustedRoot []byte

// cosign checks keyless signatures. It is fetched when needed, because it is
// larger than everything else together.
var cosign = struct {
	url  string
	sums map[string]string
}{
	"https://github.com/sigstore/cosign/releases/download/v3.1.7/cosign-linux-",
	map[string]string{
		"amd64": "51c91de4d1a42872db0067b48518175e8cb08f6c1d53c21bdc8cb1c552f53afe",
		"arm64": "c84ae4e7cf6e53144927a255cc74f160d737d916332d2e78eec681ec33b90977",
	},
}

// Identity is the workflow that may sign releases.
func identity(version string) string {
	return "https://github.com/" + Repository + "/.github/workflows/release.yml@refs/tags/v" + version
}

func (s Source) verifyKeyless(ctx context.Context, version string, sums []byte, folder string) error {
	bundle, err := get(ctx, s.fileURL(version, sumsName+".sigstore.json"), 1<<20)
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp(folder, "verify-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	program := filepath.Join(dir, "cosign")
	if err := fetchFile(ctx, cosign.url+runtime.GOARCH, program, cosign.sums[runtime.GOARCH], 300<<20); err != nil {
		return err
	}
	keys := filepath.Join(dir, "trusted_root.json")
	err = errors.Join(
		os.Chmod(program, 0o700),
		os.WriteFile(keys, trustedRoot, 0o600),
		os.WriteFile(filepath.Join(dir, "sums"), sums, 0o600),
		os.WriteFile(filepath.Join(dir, "bundle"), bundle, 0o600),
	)
	if err != nil {
		return err
	}
	verify := func(options ...string) error {
		args := append([]string{"verify-blob", "--bundle", filepath.Join(dir, "bundle"),
			"--certificate-identity", identity(version), "--certificate-oidc-issuer", "https://token.actions.githubusercontent.com"}, options...)
		cmd := exec.CommandContext(ctx, program, append(args, filepath.Join(dir, "sums"))...)
		cmd.Env = []string{"HOME=" + dir, "PATH=/usr/bin:/bin"}
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("%w: %s", ErrSignature, lastLine(string(out)))
		}
		return nil
	}
	known := verify("--trusted-root", keys)
	if known == nil {
		return nil
	}
	// Only a release that is signed with newer keys needs the server of Sigstore.
	if err := verify(); err != nil {
		return errors.Join(known, err)
	}
	return nil
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return lines[len(lines)-1]
}

// Manifest lists every file of a version with its SHA-256.
type Manifest struct {
	Version string            `json:"version"`
	Arch    string            `json:"arch"`
	Files   map[string]string `json:"files"`
}

// ManifestName is the file of the manifest inside a version.
const ManifestName = "manifest.json"

// ReadManifest reads the manifest of an unpacked version.
func ReadManifest(folder string) (Manifest, error) {
	var m Manifest
	data, err := os.ReadFile(filepath.Join(folder, ManifestName))
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(data, &m); err != nil {
		return m, err
	}
	return m, CheckVersion(m.Version)
}

// Check compares all files of a version with its manifest.
func Check(folder string) (Manifest, error) {
	m, err := ReadManifest(folder)
	if err != nil {
		return m, err
	}
	for name, want := range m.Files {
		if !filepath.IsLocal(name) {
			return m, ErrChecksum
		}
		if got, err := hashFile(filepath.Join(folder, name)); err != nil || got != want {
			return m, fmt.Errorf("%w: %s", ErrChecksum, name)
		}
	}
	return m, nil
}

// Unpack writes the files of an archive below a new folder. It accepts plain
// files inside one top folder and nothing else.
func Unpack(archive, folder string) error {
	file, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer file.Close()
	zipped, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	reader := tar.NewReader(zipped)
	var total int64
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		_, name, _ := strings.Cut(filepath.Clean(header.Name), "/")
		if header.Typeflag == tar.TypeDir || name == "" {
			continue
		}
		total += header.Size
		if header.Typeflag != tar.TypeReg || !filepath.IsLocal(name) || total > maxUnpacked {
			return fmt.Errorf("unexpected entry %q in the archive", header.Name)
		}
		if err := writeEntry(filepath.Join(folder, name), reader, header.Size, header.FileInfo().Mode()&0o111 != 0); err != nil {
			return err
		}
	}
}

func writeEntry(path string, from io.Reader, size int64, executable bool) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	mode := os.FileMode(0o644)
	if executable {
		mode = 0o755
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	_, err = io.CopyN(file, from, size)
	return errors.Join(err, file.Close())
}

// Pack writes the wanted files of a folder as an archive, with extra files next to them.
func Pack(to io.Writer, folder, top string, wanted func(name string) bool, extra map[string][]byte) error {
	zipped := gzip.NewWriter(to)
	archive := tar.NewWriter(zipped)
	add := func(name string, mode int64, size int64, from io.Reader) error {
		header := &tar.Header{Typeflag: tar.TypeReg, Name: top + "/" + name, Mode: mode, Size: size, ModTime: time.Unix(0, 0), Format: tar.FormatPAX}
		if err := archive.WriteHeader(header); err != nil {
			return err
		}
		_, err := io.Copy(archive, from)
		return err
	}
	for name, data := range extra {
		if err := add(name, 0o755, int64(len(data)), bytes.NewReader(data)); err != nil {
			return err
		}
	}
	err := filepath.WalkDir(folder, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		name, err := filepath.Rel(folder, path)
		if err != nil || !wanted(name) {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		defer file.Close()
		return add(name, int64(info.Mode().Perm()), info.Size(), file)
	})
	return errors.Join(err, archive.Close(), zipped.Close())
}
