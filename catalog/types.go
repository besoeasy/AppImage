// Package catalog defines the app catalog shared by the client and the
// catalog builder. The catalog is served from this GitHub repository over
// HTTPS; downloads are verified against the SHA-256 values it pins.
package catalog

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"runtime"
	"strings"
	"time"
	"unicode"
)

const Schema = 1

// RepositoryURL is the project homepage, shown in clients' help output.
const RepositoryURL = "https://github.com/besoeasy/AppImage"

// CatalogURL locates the catalog in this GitHub repository. It can be
// overridden at build time with
// -ldflags "-X github.com/besoeasy/AppImage/catalog.CatalogURL=value".
var CatalogURL = "https://raw.githubusercontent.com/besoeasy/AppImage/main/dist/index.json"

var supportedArchitectures = map[string]bool{
	"x86_64":  true,
	"aarch64": true,
}

var reservedNames = map[string]bool{
	"help":   true,
	"update": true,
}

var namePattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,62}[a-z0-9])?$`)

// Release describes one downloadable AppImage for a specific architecture.
type Release struct {
	Version string `json:"version"`
	Arch    string `json:"arch"`
	URL     string `json:"url"`
	SHA256  string `json:"sha256"`
}

// App is one catalog entry, sourced from apps/<name>/info.json.
type App struct {
	Name     string    `json:"name"`
	Repo     string    `json:"repo"`
	Releases []Release `json:"releases"`
}

// Index is the generated catalog that clients download and verify.
type Index struct {
	Schema      int    `json:"schema"`
	GeneratedAt string `json:"generated_at"`
	Apps        []App  `json:"apps"`
}

// RuntimeArch returns the catalog architecture name for the current binary.
func RuntimeArch() (string, error) {
	switch runtime.GOARCH {
	case "amd64":
		return "x86_64", nil
	case "arm64":
		return "aarch64", nil
	default:
		return "", fmt.Errorf("unsupported architecture %q", runtime.GOARCH)
	}
}

// ValidName reports whether name is a safe, non-reserved app ID.
func ValidName(name string) bool {
	return namePattern.MatchString(name) && !reservedNames[name]
}

// ValidArch reports whether arch is a catalog architecture name.
func ValidArch(arch string) bool {
	return supportedArchitectures[arch]
}

// ValidSHA256 reports whether s is a lowercase 64-character hex digest.
func ValidSHA256(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, r := range s {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}

// ValidateHTTPSURL checks that raw is an absolute HTTPS URL without credentials.
func ValidateHTTPSURL(raw string) error {
	if raw == "" || len(raw) > 2048 {
		return errors.New("URL is empty or too long")
	}
	if strings.TrimSpace(raw) != raw {
		return errors.New("URL has leading or trailing whitespace")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid URL: %w", err)
	}
	if u.Scheme != "https" {
		return fmt.Errorf("URL must use https, got %q", u.Scheme)
	}
	if u.Host == "" {
		return errors.New("URL is missing a host")
	}
	if u.User != nil {
		return errors.New("URL must not contain credentials")
	}
	return nil
}

// ValidateApp checks one catalog entry and its releases.
func ValidateApp(app App) error {
	if !ValidName(app.Name) {
		return fmt.Errorf("invalid or reserved app name %q", app.Name)
	}
	if err := ValidateHTTPSURL(app.Repo); err != nil {
		return fmt.Errorf("app %q repo: %w", app.Name, err)
	}
	if len(app.Releases) == 0 {
		return fmt.Errorf("app %q has no releases", app.Name)
	}
	seenArch := make(map[string]bool, len(app.Releases))
	for i, rel := range app.Releases {
		if err := validateRelease(rel); err != nil {
			return fmt.Errorf("app %q release %d: %w", app.Name, i, err)
		}
		if seenArch[rel.Arch] {
			return fmt.Errorf("app %q has more than one %s release", app.Name, rel.Arch)
		}
		seenArch[rel.Arch] = true
	}
	return nil
}

func validateRelease(rel Release) error {
	if rel.Version == "" || len(rel.Version) > 128 || strings.TrimSpace(rel.Version) != rel.Version {
		return errors.New("version must be a non-empty string without surrounding whitespace")
	}
	for _, r := range rel.Version {
		if unicode.IsControl(r) {
			return errors.New("version contains control characters")
		}
	}
	if !supportedArchitectures[rel.Arch] {
		return fmt.Errorf("unsupported architecture %q", rel.Arch)
	}
	if err := ValidateHTTPSURL(rel.URL); err != nil {
		return fmt.Errorf("release URL: %w", err)
	}
	if !ValidSHA256(rel.SHA256) {
		return errors.New("sha256 must be 64 lowercase hex characters")
	}
	return nil
}

// ValidateIndex checks the complete generated catalog.
func ValidateIndex(idx Index) error {
	if idx.Schema != Schema {
		return fmt.Errorf("unsupported catalog schema %d", idx.Schema)
	}
	if _, err := time.Parse(time.RFC3339, idx.GeneratedAt); err != nil {
		return fmt.Errorf("generated_at must be RFC3339: %w", err)
	}
	seen := make(map[string]bool, len(idx.Apps))
	for _, app := range idx.Apps {
		if err := ValidateApp(app); err != nil {
			return err
		}
		if seen[app.Name] {
			return fmt.Errorf("duplicate app %q", app.Name)
		}
		seen[app.Name] = true
	}
	return nil
}

// Find returns the app with the given name.
func (idx Index) Find(name string) (App, bool) {
	for _, app := range idx.Apps {
		if app.Name == name {
			return app, true
		}
	}
	return App{}, false
}

// ReleaseFor returns the release for arch.
func (app App) ReleaseFor(arch string) (Release, bool) {
	for _, rel := range app.Releases {
		if rel.Arch == arch {
			return rel, true
		}
	}
	return Release{}, false
}
