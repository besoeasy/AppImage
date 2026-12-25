// Package client defines the app manifest published by install sources.
// A source is any repository or URL containing an appimage.json manifest;
// downloads are verified against the SHA-256 values that manifest pins.
package client

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"runtime"
	"strings"
	"unicode"
)

// RepositoryURL is the project homepage, shown in clients' help output.
const RepositoryURL = "https://github.com/besoeasy/AppImage"

var supportedArchitectures = map[string]bool{
	"x86_64":  true,
	"aarch64": true,
}

var reservedNames = map[string]bool{
	"help":    true,
	"update":  true,
	"version": true,
}

var namePattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,62}[a-z0-9])?$`)

// Release describes one downloadable AppImage for a specific architecture.
type Release struct {
	Arch   string `json:"arch"`
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
}

// App is one appimage.json manifest fetched from a source. The manifest
// deliberately carries no app name and no repo field: the local name is
// chosen at install time (see Source.SuggestedName) and the recorded repo
// is the source repository itself (see Source.WebURL); both live only in
// the sidecar metadata.
type App struct {
	Version  string    `json:"version"`
	Releases []Release `json:"releases"`

	// Name is the locally chosen app name, set by the client after the
	// manifest is fetched. It is not part of the manifest schema.
	Name string `json:"-"`

	// Source is the resolved manifest URL this entry was fetched from, and
	// SourceRepo is the human-facing URL of the repository it was fetched
	// from. Both are set by the fetcher and recorded in the metadata.
	Source     string `json:"-"`
	SourceRepo string `json:"-"`
}

// RuntimeArch returns the manifest architecture name for the current binary.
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

// ValidArch reports whether arch is a manifest architecture name.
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

// ValidateApp checks one manifest and its releases.
func ValidateApp(app App) error {
	if app.Version == "" || len(app.Version) > 128 || strings.TrimSpace(app.Version) != app.Version {
		return fmt.Errorf("manifest version must be a non-empty string without surrounding whitespace")
	}
	for _, r := range app.Version {
		if unicode.IsControl(r) {
			return fmt.Errorf("manifest version contains control characters")
		}
	}
	if len(app.Releases) == 0 {
		return fmt.Errorf("manifest has no releases")
	}
	seenArch := make(map[string]bool, len(app.Releases))
	for i, rel := range app.Releases {
		if err := validateRelease(rel); err != nil {
			return fmt.Errorf("manifest release %d: %w", i, err)
		}
		if seenArch[rel.Arch] {
			return fmt.Errorf("manifest has more than one %s release", rel.Arch)
		}
		seenArch[rel.Arch] = true
	}
	return nil
}

func validateRelease(rel Release) error {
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

// ReleaseFor returns the release for arch.
func (app App) ReleaseFor(arch string) (Release, bool) {
	for _, rel := range app.Releases {
		if rel.Arch == arch {
			return rel, true
		}
	}
	return Release{}, false
}
