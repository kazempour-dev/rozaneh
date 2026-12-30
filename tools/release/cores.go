package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

//go:embed cores.json
var coresText []byte

type download struct {
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
	// Member is the program inside the archive, or empty for a bare program.
	Member string `json:"member"`
	// Package is what to build from a source archive.
	Package string `json:"package"`
}

// core is one third-party program with its only accepted contents.
type core struct {
	Name  string              `json:"name"`
	Files map[string]download `json:"files"`
	Build *download           `json:"build"`
	// Module is built from the Go module proxy, and Sum is its checksum.
	Module string `json:"module"`
	Sum    string `json:"sum"`
}

func readCores() ([]core, error) {
	var list []core
	return list, json.Unmarshal(coresText, &list)
}

const cache = ".tools/release-cache"

func (c core) place(arch, to string) error {
	switch {
	case c.Module != "":
		return c.buildModule(arch, to)
	case c.Build != nil:
		return c.buildSource(arch, to)
	}
	file, ok := c.Files[arch]
	if !ok {
		return errors.New("there is no file for " + arch)
	}
	path, err := file.fetch()
	if err != nil {
		return err
	}
	if file.Member == "" {
		return copyFile(path, to, 0o755)
	}
	return extract(path, file.Member, to)
}

// fetch downloads a file once and never uses one with another checksum.
func (d download) fetch() (string, error) {
	if err := os.MkdirAll(cache, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(cache, d.SHA256[:16]+"-"+filepath.Base(d.URL))
	if sum, err := hash(path); err == nil && sum == d.SHA256 {
		return path, nil
	}
	response, err := http.Get(d.URL) //nolint:noctx // The build has no context.
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s: %s", d.URL, response.Status)
	}
	if err := write(path, response.Body); err != nil {
		return "", err
	}
	if sum, err := hash(path); err != nil || sum != d.SHA256 {
		return "", errors.Join(fmt.Errorf("%s has the checksum %s, not %s", d.URL, sum, d.SHA256), os.Remove(path))
	}
	return path, nil
}

func extract(archive, member, to string) error {
	if strings.HasSuffix(archive, ".zip") {
		z, err := zip.OpenReader(archive)
		if err != nil {
			return err
		}
		defer z.Close()
		file, err := z.Open(member)
		if err != nil {
			return err
		}
		defer file.Close()
		return write(to, file)
	}
	file, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer file.Close()
	zipped, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	for r := tar.NewReader(zipped); ; {
		header, err := r.Next()
		if err != nil {
			return fmt.Errorf("find %s: %w", member, err)
		}
		if header.Name == member {
			return write(to, r)
		}
	}
}

func write(path string, from io.Reader) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	_, err = io.Copy(file, from)
	return errors.Join(err, file.Close())
}

func (c core) buildSource(arch, to string) error {
	path, err := c.Build.fetch()
	if err != nil {
		return err
	}
	z, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer z.Close()
	folder, err := os.MkdirTemp("", "core-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(folder)
	if err := os.CopyFS(folder, z); err != nil {
		return err
	}
	tops, err := os.ReadDir(folder)
	if err != nil {
		return err
	}
	if len(tops) != 1 {
		return errors.New("expected one folder in the source archive")
	}
	return goBuild(filepath.Join(folder, tops[0].Name()), arch, c.Build.Package, to, "-s -w")
}

// buildModule asks the Go command for the module and compares its checksum before the build.
func (c core) buildModule(arch, to string) error {
	out, err := exec.Command("go", "mod", "download", "-json", c.Module).Output()
	if err != nil {
		return err
	}
	var module struct{ Dir, Sum string }
	if err := json.Unmarshal(out, &module); err != nil {
		return err
	}
	if module.Sum != c.Sum {
		return fmt.Errorf("the module has the checksum %s, not %s", module.Sum, c.Sum)
	}
	return goBuild(module.Dir, arch, ".", to, "-s -w")
}
