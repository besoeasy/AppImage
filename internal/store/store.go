package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/besoeasy/AppImage/internal/catalog"
)

// MaxDownloadBytes bounds any single downloaded AppImage or binary (4 GiB).
const MaxDownloadBytes int64 = 4 << 30

// Options configures a Client. URLs and public keys normally come from
// internal/buildinfo and can be overridden for tests.
type Options struct {
	Version            string
	CatalogURL         string
	CatalogPublicKey   string
	ReleaseManifestURL string
	ReleasePublicKey   string
	HTTPClient         *http.Client
	Out                io.Writer

	// ExecutablePath overrides the path replaced during self-update. It exists
	// for tests; production builds leave it empty and use the running binary.
	ExecutablePath string
}

// Client performs verified installs and updates.
type Client struct {
	opts    Options
	fetcher *catalog.Fetcher
}

// New constructs a Client. The fetcher always enforces HTTPS-only redirects.
func New(opts Options) *Client {
	if opts.Out == nil {
		opts.Out = io.Discard
	}
	return &Client{opts: opts, fetcher: catalog.NewFetcher(opts.HTTPClient)}
}

func (c *Client) printf(format string, args ...any) {
	fmt.Fprintf(c.opts.Out, format, args...)
}

func (c *Client) fetchIndex(ctx context.Context) (catalog.Index, error) {
	idx, err := c.fetcher.GetIndex(ctx, c.opts.CatalogURL, c.opts.CatalogPublicKey)
	if err != nil {
		return catalog.Index{}, fmt.Errorf("fetch catalog: %w", err)
	}
	return idx, nil
}

func resolveRelease(idx catalog.Index, name string) (catalog.App, catalog.Release, error) {
	arch, err := catalog.RuntimeArch()
	if err != nil {
		return catalog.App{}, catalog.Release{}, err
	}
	app, ok := idx.Find(name)
	if !ok {
		return catalog.App{}, catalog.Release{}, fmt.Errorf("app %q not found in catalog", name)
	}
	rel, ok := app.ReleaseFor(arch)
	if !ok {
		return catalog.App{}, catalog.Release{}, fmt.Errorf("app %q has no release for %s", name, arch)
	}
	return app, rel, nil
}

// Install downloads and installs one app into workDir, or updates it if the
// matching metadata file already manages it.
func (c *Client) Install(ctx context.Context, workDir, name string) error {
	if !catalog.ValidName(name) {
		return fmt.Errorf("invalid app name %q", name)
	}
	idx, err := c.fetchIndex(ctx)
	if err != nil {
		return err
	}
	app, rel, err := resolveRelease(idx, name)
	if err != nil {
		return err
	}
	result, err := c.apply(ctx, workDir, app, rel)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	c.printf("%s: %s\n", name, result)
	return nil
}

// apply brings one app in workDir in line with the given catalog entry. It
// refuses to overwrite unmanaged or locally modified files.
func (c *Client) apply(ctx context.Context, workDir string, app catalog.App, rel catalog.Release) (string, error) {
	appPath, metaPath := appPaths(workDir, app.Name)
	meta, metaErr := readMeta(metaPath, app.Name)
	metaExists := metaErr == nil
	if metaErr != nil && !errors.Is(metaErr, os.ErrNotExist) {
		return "", metaErr
	}

	info, statErr := os.Lstat(appPath)
	exists := statErr == nil
	if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		return "", statErr
	}
	if exists && !info.Mode().IsRegular() {
		return "", fmt.Errorf("%s is not a regular file", filepath.Base(appPath))
	}
	if !metaExists && exists {
		return "", fmt.Errorf("%s already exists and is not managed by appimage; move it or remove it first", filepath.Base(appPath))
	}
	wanted := metaFor(app, rel)
	if metaExists && meta.Repo != app.Repo {
		return "", fmt.Errorf("installed from %s, but the catalog now points to %s; refusing to switch projects", meta.Repo, app.Repo)
	}

	if metaExists && exists {
		sum, err := hashFile(appPath)
		if err != nil {
			return "", err
		}
		if sum == rel.SHA256 {
			if meta != wanted {
				if err := saveMeta(workDir, wanted); err != nil {
					return "", err
				}
			}
			return fmt.Sprintf("up to date (%s)", rel.Version), nil
		}
		if sum != meta.SHA256 {
			return "", fmt.Errorf("%s was modified since installation; refusing to overwrite", filepath.Base(appPath))
		}
		c.printf("Downloading %s %s...\n", app.Name, rel.Version)
		if err := c.downloadToPath(ctx, rel.URL, rel.SHA256, appPath, 0o755); err != nil {
			return "", err
		}
		if err := saveMeta(workDir, wanted); err != nil {
			return "", err
		}
		if meta.Version == rel.Version {
			return fmt.Sprintf("updated to %s (contents changed)", rel.Version), nil
		}
		return fmt.Sprintf("updated %s -> %s", meta.Version, rel.Version), nil
	}

	// Fresh install, or restoring a managed AppImage whose file disappeared.
	c.printf("Downloading %s %s...\n", app.Name, rel.Version)
	if err := c.downloadToPath(ctx, rel.URL, rel.SHA256, appPath, 0o755); err != nil {
		return "", err
	}
	if err := saveMeta(workDir, wanted); err != nil {
		if !metaExists {
			// Do not leave behind an unmanaged AppImage if metadata cannot be saved.
			_ = os.Remove(appPath)
		}
		return "", err
	}
	if metaExists {
		return fmt.Sprintf("installed %s (missing file restored)", rel.Version), nil
	}
	return fmt.Sprintf("installed %s", rel.Version), nil
}

func (c *Client) downloadToPath(ctx context.Context, rawURL, expectedSHA, target string, mode os.FileMode) error {
	if err := catalog.ValidateHTTPSURL(rawURL); err != nil {
		return fmt.Errorf("refusing download: %w", err)
	}
	if !catalog.ValidSHA256(expectedSHA) {
		return errors.New("catalog contains an invalid sha256")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/octet-stream")
	req.Header.Set("Cache-Control", "no-cache")
	resp, err := c.fetcher.HTTPClient().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return &catalog.HTTPError{URL: rawURL, StatusCode: resp.StatusCode}
	}
	if resp.ContentLength > MaxDownloadBytes {
		return fmt.Errorf("download exceeds the %d byte limit", MaxDownloadBytes)
	}

	dir := filepath.Dir(target)
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(target)+".tmp-*")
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

	hasher := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, hasher), io.LimitReader(resp.Body, MaxDownloadBytes+1))
	if err != nil {
		return err
	}
	if n > MaxDownloadBytes {
		return fmt.Errorf("download exceeds the %d byte limit", MaxDownloadBytes)
	}
	sum := hex.EncodeToString(hasher.Sum(nil))
	if sum != expectedSHA {
		return fmt.Errorf("checksum mismatch: expected %s, got %s", expectedSHA, sum)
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
	if err := os.Rename(tmpName, target); err != nil {
		return err
	}
	committed = true
	syncDir(dir)
	return nil
}
