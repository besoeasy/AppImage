package client

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// MaxDownloadBytes bounds any single downloaded AppImage (4 GiB).
const MaxDownloadBytes int64 = 4 << 30

// Options configures a Client. ManifestBases may override the per-host raw
// base URLs used to resolve repository sources (used by tests). Stdin and
// Prompter control interactive app-name selection: when both stdin and Out
// are terminals, installs prompt with the automatic name as the default;
// Prompter, when set, replaces the prompt (used by tests).
type Options struct {
	ManifestBases map[string]string
	HTTPClient    *http.Client
	Out           io.Writer
	Stdin         io.Reader
	Prompter      func(suggested string) (string, error)
}

// Client performs verified installs and updates.
type Client struct {
	opts    Options
	fetcher *Fetcher
	ui      *ui
}

// New constructs a Client. The fetcher always enforces HTTPS-only redirects.
func New(opts Options) *Client {
	if opts.Out == nil {
		opts.Out = io.Discard
	}
	return &Client{opts: opts, fetcher: NewFetcher(opts.HTTPClient), ui: newUI(opts.Out)}
}

func (c *Client) printf(format string, args ...any) {
	fmt.Fprintf(c.opts.Out, format, args...)
}

func (c *Client) fetchSource(ctx context.Context, source string) (App, Source, error) {
	src, err := ParseSource(source)
	if err != nil {
		return App{}, Source{}, err
	}
	app, err := c.fetcher.ResolveSource(ctx, src, c.opts.ManifestBases)
	if err != nil {
		return App{}, Source{}, fmt.Errorf("fetch source %q: %w", source, err)
	}
	return app, src, nil
}

func (c *Client) fetchManifest(ctx context.Context, rawURL string) (App, error) {
	app, err := c.fetcher.GetManifest(ctx, rawURL)
	if err != nil {
		return App{}, fmt.Errorf("fetch manifest %s: %w", rawURL, err)
	}
	return app, nil
}

// parseExplicitName splits an optional "<name>=<source>" argument. A name
// is explicit only when the part before the first "=" is a valid app name,
// so URLs containing "=" still parse as sources.
func parseExplicitName(arg string) (name, source string, err error) {
	i := strings.Index(arg, "=")
	if i < 0 {
		return "", arg, nil
	}
	if ValidName(arg[:i]) {
		if arg[i+1:] == "" {
			return "", "", fmt.Errorf("missing source after %q in %q", arg[:i]+"=", arg)
		}
		return arg[:i], arg[i+1:], nil
	}
	if strings.Contains(arg, "://") {
		return "", arg, nil
	}
	return "", "", fmt.Errorf("invalid app name %q in %q; use a lowercase name before '=' or omit it", arg[:i], arg)
}

func releaseFor(app App) (Release, error) {
	arch, err := RuntimeArch()
	if err != nil {
		return Release{}, err
	}
	rel, ok := app.ReleaseFor(arch)
	if !ok {
		return Release{}, fmt.Errorf("app %q has no release for %s", app.Name, arch)
	}
	return rel, nil
}

// Install downloads and installs the app published by source (a repository
// or URL containing appimage.json) into workDir, or updates it if the
// matching metadata file already manages it. Source may carry an explicit
// local name as "<name>=<source>"; otherwise the name is chosen
// automatically from the source, confirmed interactively on a terminal.
func (c *Client) Install(ctx context.Context, workDir, source string) error {
	explicit, sourceArg, err := parseExplicitName(source)
	if err != nil {
		return err
	}
	app, src, err := c.fetchSource(ctx, sourceArg)
	if err != nil {
		return err
	}
	app.Name, err = c.chooseName(workDir, app, src, explicit, sourceArg)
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

// chooseName picks the local app name for a new install. An explicit name
// always wins. Otherwise the automatic name derived from the source is
// used, confirmed by prompt on an interactive terminal; when that name is
// already taken by a different source, an owner-qualified fallback name is
// offered automatically instead of colliding.
func (c *Client) chooseName(workDir string, app App, src Source, explicit, sourceArg string) (string, error) {
	if explicit != "" {
		return explicit, nil
	}
	suggested := src.SuggestedName()
	existingSource, exists, err := c.existingSource(workDir, suggested)
	if err != nil {
		return "", err
	}
	if exists && existingSource == app.Source {
		return suggested, nil // reinstall of the same app from the same source
	}
	if c.opts.Prompter != nil || c.interactive() {
		promptDefault := suggested
		if exists {
			if fb := src.FallbackName(); fb != "" {
				promptDefault = fb
			}
		}
		name, err := c.promptName(promptDefault)
		if err != nil {
			return "", err
		}
		if !ValidName(name) {
			return "", fmt.Errorf("invalid app name %q", name)
		}
		return name, nil
	}
	if suggested == "" {
		return "", fmt.Errorf("cannot derive an app name from source %q; install with an explicit name, e.g. myapp=%s", sourceArg, sourceArg)
	}
	if !exists {
		return suggested, nil
	}
	if fb := src.FallbackName(); fb != "" && fb != suggested {
		fbSource, fbExists, err := c.existingSource(workDir, fb)
		if err != nil {
			return "", err
		}
		if !fbExists || fbSource == app.Source {
			return fb, nil
		}
	}
	return "", fmt.Errorf("app name %q is already used by %s; install with an explicit name, e.g. othername=%s", suggested, existingSource, sourceArg)
}

// existingSource returns the recorded manifest URL for an installed app
// name in workDir, if any.
func (c *Client) existingSource(workDir, name string) (string, bool, error) {
	if name == "" {
		return "", false, nil
	}
	meta, err := readMeta(filepath.Join(workDir, name+metaSuffix), name)
	if errors.Is(err, os.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return meta.Source, true, nil
}

func (c *Client) interactive() bool {
	in, ok := c.opts.Stdin.(*os.File)
	if !ok || !isTerminal(in) {
		return false
	}
	out, ok := c.opts.Out.(*os.File)
	return ok && isTerminal(out)
}

// promptName asks for the app name with suggested as the automatic default
// (empty input accepts it), via the configured Prompter or a terminal line
// prompt on stdin.
func (c *Client) promptName(suggested string) (string, error) {
	if c.opts.Prompter != nil {
		return c.opts.Prompter(suggested)
	}
	if suggested != "" {
		fmt.Fprintf(c.opts.Out, "App name [%s]: ", suggested)
	} else {
		fmt.Fprint(c.opts.Out, "App name: ")
	}
	line, err := bufio.NewReader(c.opts.Stdin).ReadString('\n')
	if err != nil && line == "" {
		return "", fmt.Errorf("read app name: %w", err)
	}
	if name := strings.TrimSpace(line); name != "" {
		return name, nil
	}
	if suggested == "" {
		return "", fmt.Errorf("app name is required")
	}
	return suggested, nil
}

// apply brings one app in workDir in line with the given manifest. It
// refuses to overwrite unmanaged or locally modified files.
func (c *Client) apply(ctx context.Context, workDir string, app App, rel Release) (string, error) {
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
	if err := ValidateHTTPSURL(rawURL); err != nil {
		return fmt.Errorf("refusing download: %w", err)
	}
	if !ValidSHA256(expectedSHA) {
		return errors.New("manifest contains an invalid sha256")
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
		return &HTTPError{URL: rawURL, StatusCode: resp.StatusCode}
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
