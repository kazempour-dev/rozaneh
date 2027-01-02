package release

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type mirror struct {
	files map[string][]byte
	key   *ecdsa.PrivateKey
}

func newMirror(t *testing.T) (*mirror, Source) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	m := &mirror{files: map[string][]byte{}, key: key}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, ok := m.files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(data)
	}))
	t.Cleanup(server.Close)
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return m, Source{Mirror: server.URL, PublicKey: string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))}
}

func (m *mirror) publish(t *testing.T, version string, archive []byte) {
	t.Helper()
	sum := sha256.Sum256(archive)
	sums := []byte(hex.EncodeToString(sum[:]) + "  " + ArchiveName(version, "amd64") + "\n")
	digest := sha256.Sum256(sums)
	signature, err := ecdsa.SignASN1(rand.Reader, m.key, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	base := "/v" + version + "/"
	m.files[base+ArchiveName(version, "amd64")] = archive
	m.files[base+sumsName] = sums
	m.files[base+sumsName+".sig"] = []byte(base64.StdEncoding.EncodeToString(signature))
}

func pack(t *testing.T, version string) []byte {
	t.Helper()
	dir := t.TempDir()
	content := []byte("program " + version)
	sum := sha256.Sum256(content)
	manifest, err := json.Marshal(Manifest{Version: version, Arch: "amd64", Files: map[string]string{"rozaneh": hex.EncodeToString(sum[:])}})
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(os.WriteFile(filepath.Join(dir, "rozaneh"), content, 0o755), os.WriteFile(filepath.Join(dir, ManifestName), manifest, 0o644)); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := Pack(&b, dir, "rozaneh-"+version, func(string) bool { return true }, nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestFetchChecksSignatureAndChecksum(t *testing.T) {
	m, source := newMirror(t)
	m.publish(t, "1.2.3", pack(t, "1.2.3"))
	path, err := source.Fetch(t.Context(), "1.2.3", "amd64", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(t.TempDir(), "x")
	if err := Unpack(path, folder); err != nil {
		t.Fatal(err)
	}
	if got, err := Check(folder); err != nil || got.Version != "1.2.3" {
		t.Errorf("got %v, %v", got, err)
	}
	if err := os.WriteFile(filepath.Join(folder, "rozaneh"), []byte("changed"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Check(folder); !errors.Is(err, ErrChecksum) {
		t.Errorf("a changed file: %v", err)
	}

	m.files["/v1.2.3/"+ArchiveName("1.2.3", "amd64")][20] ^= 1
	if _, err := source.Fetch(t.Context(), "1.2.3", "amd64", t.TempDir()); !errors.Is(err, ErrChecksum) {
		t.Errorf("a damaged archive: %v", err)
	}
	m.files["/v1.2.3/SHA256SUMS"][0] ^= 1
	if _, err := source.Fetch(t.Context(), "1.2.3", "amd64", t.TempDir()); !errors.Is(err, ErrSignature) {
		t.Errorf("changed checksums: %v", err)
	}
}

func TestVersions(t *testing.T) {
	for _, bad := range []string{"", "1", "../../etc", "1.2.3/..", "v1.2.3", "1.2.3-A"} {
		if CheckVersion(bad) == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	if !Newer("0.10.0", "0.9.9") || Newer("0.1.0", "0.1.0") || !Newer("0.1.0", "0.1.0-rc.1") {
		t.Error("versions are compared as text")
	}
}

func FuzzUnpack(f *testing.F) {
	f.Add([]byte("x"))
	f.Fuzz(func(t *testing.T, data []byte) {
		dir := t.TempDir()
		archive := filepath.Join(dir, "a")
		if err := os.WriteFile(archive, data, 0o600); err != nil {
			t.Fatal(err)
		}
		_ = Unpack(archive, filepath.Join(dir, "out"))
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if !strings.HasPrefix("aout", e.Name()) && e.Name() != "out" {
				t.Errorf("%s was written outside", e.Name())
			}
		}
	})
}

func TestServicesCanRunFilesUnpackedWithStrictUmask(t *testing.T) {
	folder := t.TempDir()
	program, text := filepath.Join(folder, "cores", "x"), filepath.Join(folder, "LICENSE")
	if err := errors.Join(os.Mkdir(filepath.Dir(program), 0o700), os.WriteFile(program, nil, 0o700), os.WriteFile(text, nil, 0o600), openToAll(folder)); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]os.FileMode{filepath.Dir(program): 0o755, program: 0o755, text: 0o644} {
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != want {
			t.Errorf("%s: %v %v, want %v", path, info.Mode().Perm(), err, want)
		}
	}
}

// fullDisk is a server that cannot copy its database.
type fullDisk struct{ restarted, recovered bool }

var errFull = errors.New("no space left")

func (h *fullDisk) Restart(context.Context) error  { h.restarted = true; return nil }
func (h *fullDisk) Healthy(context.Context) error  { return nil }
func (h *fullDisk) Snapshot(context.Context) error { return errFull }
func (h *fullDisk) Recover(context.Context) error  { h.recovered = true; return nil }

func TestHalfACopyNeverReplacesTheDatabase(t *testing.T) {
	h := &fullDisk{}
	if err := switchTo(t.Context(), "9.9.9", h); !errors.Is(err, errFull) {
		t.Errorf("got %v", err)
	}
	if h.recovered || !h.restarted {
		t.Errorf("recovered %v, restarted %v", h.recovered, h.restarted)
	}
}

func TestCheckSpace(t *testing.T) {
	folder := t.TempDir()
	if err := CheckSpace(folder, 1); err != nil {
		t.Error(err)
	}
	if err := CheckSpace(folder, 1<<60); !errors.Is(err, ErrSpace) {
		t.Errorf("got %v", err)
	}
}

func TestInstallerBringsTheSameKeys(t *testing.T) {
	script, err := os.ReadFile("../../install.sh")
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid(trustedRoot) || !bytes.Contains(script, []byte("trusted_root='"+strings.TrimSpace(string(trustedRoot))+"'")) {
		t.Error("install.sh and trusted_root.json differ")
	}
}

// TestPublishedSignature checks the files of 0.2.0 as they were published, without any network.
func TestPublishedSignature(t *testing.T) {
	read := func(name string) []byte {
		t.Helper()
		data, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	sums, signature := read(sumsName), read(Source{}.signatureName())
	if err := (Source{}).verify("0.2.0", sums, signature, nil); err != nil {
		t.Errorf("the published version: %v", err)
	}
	if err := (Source{}).verify("0.2.1", sums, signature, nil); !errors.Is(err, ErrSignature) {
		t.Errorf("the signature of another version: %v", err)
	}
	if err := (Source{}).verify("0.2.0", append(sums, '\n'), signature, nil); !errors.Is(err, ErrSignature) {
		t.Errorf("changed checksums: %v", err)
	}
	if err := (Source{}).verify("0.2.0", sums, []byte("{}"), nil); !errors.Is(err, ErrSignature) {
		t.Errorf("no signature: %v", err)
	}
}

func TestAcceptChecksWhatOthersBring(t *testing.T) {
	m, source := newMirror(t)
	m.publish(t, "1.2.3", pack(t, "1.2.3"))
	brought := t.TempDir()
	if _, err := source.Fetch(t.Context(), "1.2.3", "amd64", brought); err != nil {
		t.Fatal(err)
	}
	for _, name := range source.Parts("1.2.3", "amd64") {
		if _, err := os.Stat(filepath.Join(brought, name)); err != nil {
			t.Errorf("a part is missing after the download: %v", err)
		}
	}
	m.files = nil
	if _, err := source.Accept("1.2.3", "amd64", brought, t.TempDir()); err != nil {
		t.Errorf("the right files: %v", err)
	}
	_, stranger := newMirror(t)
	if _, err := stranger.Accept("1.2.3", "amd64", brought, t.TempDir()); !errors.Is(err, ErrSignature) {
		t.Errorf("the key of somebody else: %v", err)
	}
	if _, err := source.Accept("1.2.4", "amd64", brought, t.TempDir()); err == nil {
		t.Error("a version under another name was accepted")
	}
	archive := filepath.Join(brought, ArchiveName("1.2.3", "amd64"))
	outside := filepath.Join(t.TempDir(), "outside")
	if err := errors.Join(os.Rename(archive, outside), os.Symlink(outside, archive)); err != nil {
		t.Fatal(err)
	}
	if _, err := source.Accept("1.2.3", "amd64", brought, t.TempDir()); err == nil {
		t.Error("a link out of the folder was followed")
	}
	if err := errors.Join(os.Remove(archive), os.WriteFile(archive, []byte("other"), 0o600)); err != nil {
		t.Fatal(err)
	}
	if _, err := source.Accept("1.2.3", "amd64", brought, t.TempDir()); !errors.Is(err, ErrChecksum) {
		t.Errorf("another archive: %v", err)
	}
}
