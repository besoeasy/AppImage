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
	"time"

	"github.com/besoeasy/AppImage/catalog"
)

// MaxDownloadBytes bounds any single downloaded AppImage (4 GiB).
const MaxDownloadBytes int64 = 4 << 30

// Options configures a Client. ManifestBases may override the per-host raw
// base URLs used to resolve repository sources (used by tests).
type Options struct {
	ManifestBases map[string]string
	HTTPClient    *http.Client
	Out           io.Writer
}

// Client performs verified installs and updates.
type Client struct {
	opts    Options
	fetcher *catalog.Fetcher
	ui      *ui
}

// New constructs a Client. The fetcher always enforces HTTPS-only redirects.
func New(opts Options) *Client {
	if opts.Out == nil {
		opts.Out = io.Discard
	}
	return &Client{opts: opts, fetcher: catalog.NewFetcher(opts.HTTPClient), ui: newUI(opts.Out)}
}

func (c *Client) printf(format string, args ...any) {
	fmt.Fprintf(c.opts.Out, format, args...)
}

func (c *Client) fetchSource(ctx context.Context, source string) (catalog.App, error) {
	src, err := catalog.ParseSource(source)
	if err != nil {
		return catalog.App{}, err
	}
	app, err := c.fetcher.ResolveSource(ctx, src, c.opts.ManifestBases)
	if err != nil {
		return catalog.App{}, fmt.Errorf("fetch source %q: %w", source, err)
	}
	return app, nil
}

func (c *Client) fetchManifest(ctx context.Context, rawURL, expectedName string) (catalog.App, error) {
	app, err := c.fetcher.GetManifest(ctx, rawURL, expectedName)
	if err != nil {
		return catalog.App{}, fmt.Errorf("fetch manifest %s: %w", rawURL, err)
	}
	return app, nil
}

func releaseFor(app catalog.App) (catalog.Release, error) {
	arch, err := catalog.RuntimeArch()
	if err != nil {
		return catalog.Release{}, err
	}
	rel, ok := app.ReleaseFor(arch)
	if !ok {
		return catalog.Release{}, fmt.Errorf("app %q has no release for %s", app.Name, arch)
	}
	return rel, nil
}

// Install downloads and installs the app published by source (a repository
// or URL containing appimage.json) into workDir, or updates it if the
// matching metadata file already manages it.
func (c *Client) Install(ctx context.Context, workDir, source string) error {
	app, err := c.fetchSource(ctx, source)
	if err != nil {
		return err
	}
	rel, err := releaseFor(app)
	if err != nil {
		return err
	}
	result, err := c.apply(ctx, workDir, app, rel)
	if err != nil {
		return fmt.Errorf("%s: %w", app.Name, err)
	}
	c.printf("%s: %s\n", app.Name, result)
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
		return "", fmt.Errorf("installed from %s, but the manifest now points to %s; refusing to switch projects", meta.Repo, app.Repo)
	}
	if metaExists && meta.Source != app.Source {
		return "", fmt.Errorf("installed from %s, but this source resolves to %s; refusing to switch sources (remove %s and %s to switch)", meta.Source, app.Source, filepath.Base(metaPath), filepath.Base(appPath))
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
			return fmt.Sprintf("up to date (%s)", app.Version), nil
		}
		if sum != meta.SHA256 {
			return "", fmt.Errorf("%s was modified since installation; refusing to overwrite", filepath.Base(appPath))
		}
		c.ui.startDownload(app, rel)
		if err := c.downloadToPath(ctx, rel.URL, rel.SHA256, appPath, 0o755); err != nil {
			return "", err
		}
		if err := saveMeta(workDir, wanted); err != nil {
			return "", err
		}
		if meta.Version == app.Version {
			return fmt.Sprintf("updated to %s (contents changed)", app.Version), nil
		}
		return fmt.Sprintf("updated %s -> %s", meta.Version, app.Version), nil
	}

	// Fresh install, or restoring a managed AppImage whose file disappeared.
	c.ui.startDownload(app, rel)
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
		return fmt.Sprintf("installed %s (missing file restored)", app.Version), nil
	}
	return fmt.Sprintf("installed %s", app.Version), nil
}

func (c *Client) downloadToPath(ctx context.Context, rawURL, expectedSHA, target string, mode os.FileMode) (err error) {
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

	defer func() {
		if err != nil {
			c.ui.clearProgress()
		}
	}()
	hasher := sha256.New()
	src := &progressReader{r: io.LimitReader(resp.Body, MaxDownloadBytes+1), total: resp.ContentLength, ui: c.ui, start: time.Now()}
	n, err := io.Copy(io.MultiWriter(tmp, hasher), src)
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
	c.ui.verified(expectedSHA)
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
