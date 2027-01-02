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
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/sigstore/sigstore-go/pkg/bundle"
	"github.com/sigstore/sigstore-go/pkg/root"
	"github.com/sigstore/sigstore-go/pkg/tuf"
	"github.com/sigstore/sigstore-go/pkg/verify"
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
	return limited(to, response.Body, limit)
}

func limited(to io.Writer, from io.Reader, limit int64) error {
	n, err := io.Copy(to, io.LimitReader(from, limit+1))
	if err == nil && n > limit {
		err = errors.New("the file is larger than expected")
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
	maxSums     = 1 << 20
)

// signatureName is the file that proves where the checksums come from.
func (s Source) signatureName() string {
	if s.Mirror == "" {
		return sumsName + ".sigstore.json"
	}
	return sumsName + ".sig"
}

// Parts lists the files that prove and hold a version for one architecture.
func (s Source) Parts(version, arch string) []string {
	return []string{sumsName, s.signatureName(), ArchiveName(version, arch)}
}

// Fetch downloads the archive of a version, checks signature and checksum, and
// returns its path inside the folder. The files that prove it lie next to it.
func (s Source) Fetch(ctx context.Context, version, arch, folder string) (string, error) {
	return s.take(version, arch, folder, func(name string, to io.Writer, limit int64) error {
		return download(ctx, s.fileURL(version, name), to, limit)
	}, func() (root.TrustedMaterial, error) { return newerKeys(ctx) })
}

// Accept does the same with files that somebody else has brought. Nothing in
// their folder is trusted, and nobody else is asked.
func (s Source) Accept(version, arch, from, folder string) (string, error) {
	brought, err := os.OpenRoot(from)
	if err != nil {
		return "", err
	}
	defer brought.Close()
	return s.take(version, arch, folder, func(name string, to io.Writer, limit int64) error {
		// Without waiting, because the file could be a pipe.
		file, err := brought.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
		if err != nil {
			return err
		}
		defer file.Close()
		return limited(to, file, limit)
	}, nil)
}

// take copies the files of a version into a folder and checks the copies.
func (s Source) take(version, arch, folder string, copyPart func(name string, to io.Writer, limit int64) error, newer func() (root.TrustedMaterial, error)) (string, error) {
	if err := CheckVersion(version); err != nil {
		return "", err
	}
	small := map[string][]byte{}
	for _, name := range []string{sumsName, s.signatureName()} {
		var b bytes.Buffer
		if err := copyPart(name, &b, maxSums); err != nil {
			return "", err
		}
		small[name] = b.Bytes()
	}
	sums, signature := small[sumsName], small[s.signatureName()]
	if err := s.verify(version, sums, signature, newer); err != nil {
		return "", err
	}
	name := ArchiveName(version, arch)
	want, err := sumOf(sums, name)
	if err != nil {
		return "", err
	}
	for name, data := range small {
		if err := os.WriteFile(filepath.Join(folder, name), data, 0o600); err != nil {
			return "", err
		}
	}
	path := filepath.Join(folder, name)
	if hash, err := hashFile(path); err == nil && hash == want {
		return path, nil
	}
	file, err := os.Create(path)
	if err != nil {
		return "", err
	}
	err = errors.Join(copyPart(name, file, maxArchive), file.Close())
	if err == nil {
		var got string
		if got, err = hashFile(path); err == nil && got != want {
			err = ErrChecksum
		}
	}
	if err != nil {
		return "", errors.Join(err, os.Remove(path))
	}
	return path, nil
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

func (s Source) verify(version string, sums, signature []byte, newer func() (root.TrustedMaterial, error)) error {
	if s.Mirror != "" {
		return verifyKey(s.PublicKey, sums, signature)
	}
	known, err := root.NewTrustedRootFromJSON(trustedRoot)
	if err != nil {
		return err
	}
	err = verifyKeyless(version, sums, signature, known)
	if err == nil || newer == nil {
		return err
	}
	// Only a release that is signed with newer keys needs the server of Sigstore.
	keys, missing := newer()
	if missing != nil {
		return errors.Join(err, missing)
	}
	return verifyKeyless(version, sums, signature, keys)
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

func newerKeys(ctx context.Context) (root.TrustedMaterial, error) {
	return root.FetchTrustedRootWithOptions(tuf.DefaultOptions().WithContext(ctx).WithDisableLocalCache())
}

// signedBy is the authority behind the identity of a workflow.
const signedBy = "https://token.actions.githubusercontent.com"

// identity is the workflow that may sign a version.
func identity(version string) string {
	return "https://github.com/" + Repository + "/.github/workflows/release.yml@refs/tags/v" + version
}

// verifyKeyless accepts checksums that the release workflow of this very
// version has signed and entered in the public log.
func verifyKeyless(version string, sums, signature []byte, keys root.TrustedMaterial) error {
	var signed bundle.Bundle
	if err := signed.UnmarshalJSON(signature); err != nil {
		return fmt.Errorf("%w: %w", ErrSignature, err)
	}
	signer, err := verify.NewShortCertificateIdentity(signedBy, "", identity(version), "")
	if err != nil {
		return err
	}
	verifier, err := verify.NewVerifier(keys, verify.WithSignedCertificateTimestamps(1), verify.WithTransparencyLog(1), verify.WithObserverTimestamps(1))
	if err != nil {
		return err
	}
	if _, err := verifier.Verify(&signed, verify.NewPolicy(verify.WithArtifact(bytes.NewReader(sums)), verify.WithCertificateIdentity(signer))); err != nil {
		return fmt.Errorf("%w: %w", ErrSignature, err)
	}
	return nil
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
