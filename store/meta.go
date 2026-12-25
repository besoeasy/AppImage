// Package store implements the appimage client: verified installs, updates,
// and local sidecar metadata.
package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/besoeasy/AppImage/catalog"
)

const (
	maxMetaBytes = 64 << 10
	appSuffix    = ".AppImage"
	metaSuffix   = "-meta.json"
)

// Meta is the sidecar file stored next to an installed AppImage. It is local
// state used to list and verify managed files; Source is the exact
// appimage.json URL the app was installed from and updates follow it.
type Meta struct {
	Name    string `json:"name"`
	Repo    string `json:"repo"`
	Source  string `json:"source"`
	Version string `json:"version"`
	Arch    string `json:"arch"`
	SHA256  string `json:"sha256"`
}

func appPaths(workDir, name string) (appPath, metaPath string) {
	return filepath.Join(workDir, name+appSuffix), filepath.Join(workDir, name+metaSuffix)
}

func validateMeta(meta Meta, expectedName string) error {
	if !catalog.ValidName(expectedName) || meta.Name != expectedName {
		return fmt.Errorf("metadata name %q does not match %q", meta.Name, expectedName)
	}
	if err := catalog.ValidateHTTPSURL(meta.Repo); err != nil {
		return fmt.Errorf("metadata repo: %w", err)
	}
	if err := catalog.ValidateHTTPSURL(meta.Source); err != nil {
		return fmt.Errorf("metadata source %q is missing or invalid; reinstall the app from a source with appimage.json: %w", meta.Source, err)
	}
	if meta.Version == "" || len(meta.Version) > 128 || strings.TrimSpace(meta.Version) != meta.Version {
		return errors.New("metadata version is invalid")
	}
	for _, r := range meta.Version {
		if unicode.IsControl(r) {
			return errors.New("metadata version contains control characters")
		}
	}
	if !catalog.ValidArch(meta.Arch) {
		return fmt.Errorf("metadata arch %q is unsupported", meta.Arch)
	}
	if !catalog.ValidSHA256(meta.SHA256) {
		return errors.New("metadata sha256 is invalid")
	}
	return nil
}

// readMeta reads and validates a regular metadata file. Symlinks are rejected.
func readMeta(path, expectedName string) (Meta, error) {
	var meta Meta
	info, err := os.Lstat(path)
	if err != nil {
		return meta, err
	}
	if !info.Mode().IsRegular() {
		return meta, fmt.Errorf("%s is not a regular file", path)
	}
	if info.Size() > maxMetaBytes {
		return meta, fmt.Errorf("%s is too large", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return meta, err
	}
	if err := json.Unmarshal(data, &meta); err != nil {
		return meta, fmt.Errorf("%s: invalid JSON: %w", path, err)
	}
	if err := validateMeta(meta, expectedName); err != nil {
		return meta, fmt.Errorf("%s: %w", path, err)
	}
	return meta, nil
}

func metaFor(app catalog.App, rel catalog.Release) Meta {
	return Meta{
		Name:    app.Name,
		Repo:    app.Repo,
		Source:  app.Source,
		Version: app.Version,
		Arch:    rel.Arch,
		SHA256:  rel.SHA256,
	}
}

func saveMeta(workDir string, meta Meta) error {
	data, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	_, metaPath := appPaths(workDir, meta.Name)
	return atomicWriteFile(metaPath, data, 0o644)
}

// scanMetaFiles returns the names of metadata files in workDir, sorted by
// filename. Directories are ignored; invalid entries are handled as per-app
// failures during update.
func scanMetaFiles(workDir string) ([]string, error) {
	entries, err := os.ReadDir(workDir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), metaSuffix) {
			continue
		}
		names = append(names, entry.Name())
	}
	return names, nil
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

func atomicWriteFile(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	committed := false
	defer func() {
		if !committed {
			_ = tmp.Close()
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	committed = true
	syncDir(dir)
	return nil
}

func syncDir(dir string) {
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
}
