package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/besoeasy/AppImage/internal/catalog"
	"github.com/besoeasy/AppImage/internal/version"
)

const (
	releaseManifestSchema = 1
	maxReleaseManifest    = 1 << 20
)

type releaseManifest struct {
	Schema   int                     `json:"schema"`
	Version  string                  `json:"version"`
	Releases []releaseManifestBinary `json:"releases"`
}

type releaseManifestBinary struct {
	Arch   string `json:"arch"`
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
}

func validateReleaseManifest(m releaseManifest) error {
	if m.Schema != releaseManifestSchema {
		return fmt.Errorf("unsupported release manifest schema %d", m.Schema)
	}
	if _, err := version.Parse(m.Version); err != nil {
		return fmt.Errorf("release manifest version: %w", err)
	}
	if len(m.Releases) == 0 {
		return errors.New("release manifest has no binaries")
	}
	seen := make(map[string]bool, len(m.Releases))
	for i, rel := range m.Releases {
		if !catalog.ValidArch(rel.Arch) {
			return fmt.Errorf("release %d: unsupported architecture %q", i, rel.Arch)
		}
		if seen[rel.Arch] {
			return fmt.Errorf("duplicate release for architecture %q", rel.Arch)
		}
		seen[rel.Arch] = true
		if err := catalog.ValidateHTTPSURL(rel.URL); err != nil {
			return fmt.Errorf("release %d URL: %w", i, err)
		}
		if !catalog.ValidSHA256(rel.SHA256) {
			return fmt.Errorf("release %d: invalid sha256", i)
		}
	}
	return nil
}

// selfUpdate checks the signed release manifest and atomically replaces the
// running binary when the manifest advertises a newer version. Development
// builds (Version == "dev") skip this step.
func (c *Client) selfUpdate(ctx context.Context) error {
	if _, err := version.Parse(c.opts.Version); err != nil {
		c.printf("appimage: development build; skipping self-update.\n")
		return nil
	}
	if c.opts.ReleaseManifestURL == "" {
		c.printf("appimage: no release manifest configured; skipping self-update.\n")
		return nil
	}

	fetchCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	data, err := c.fetcher.GetSigned(fetchCtx, c.opts.ReleaseManifestURL, c.opts.ReleasePublicKey, maxReleaseManifest)
	if err != nil {
		var httpErr *catalog.HTTPError
		if errors.As(err, &httpErr) && httpErr.StatusCode == http.StatusNotFound && httpErr.URL == c.opts.ReleaseManifestURL {
			c.printf("appimage: no release manifest published; skipping self-update.\n")
			return nil
		}
		return fmt.Errorf("fetch release manifest: %w", err)
	}
	var manifest releaseManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return fmt.Errorf("decode release manifest: %w", err)
	}
	if err := validateReleaseManifest(manifest); err != nil {
		return err
	}
	cmp, err := version.Compare(manifest.Version, c.opts.Version)
	if err != nil {
		return err
	}
	if cmp <= 0 {
		c.printf("appimage: already up to date (%s).\n", c.opts.Version)
		return nil
	}

	arch, err := catalog.RuntimeArch()
	if err != nil {
		return err
	}
	var selected *releaseManifestBinary
	for i := range manifest.Releases {
		if manifest.Releases[i].Arch == arch {
			selected = &manifest.Releases[i]
			break
		}
	}
	if selected == nil {
		return fmt.Errorf("version %s has no binary for %s", manifest.Version, arch)
	}

	exePath := c.opts.ExecutablePath
	if exePath == "" {
		exePath, err = os.Executable()
		if err != nil {
			return fmt.Errorf("locate running binary: %w", err)
		}
		resolved, err := filepath.EvalSymlinks(exePath)
		if err != nil {
			return fmt.Errorf("resolve running binary: %w", err)
		}
		exePath = resolved
	}
	info, err := os.Lstat(exePath)
	if err != nil {
		return fmt.Errorf("inspect running binary: %w", err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", exePath)
	}

	c.printf("Downloading appimage %s...\n", manifest.Version)
	if err := c.downloadToPath(ctx, selected.URL, selected.SHA256, exePath, 0o755); err != nil {
		return fmt.Errorf("replace %s (reinstall manually if it is in a read-only location): %w", exePath, err)
	}
	c.printf("appimage: updated %s -> %s.\n", c.opts.Version, manifest.Version)
	return nil
}
