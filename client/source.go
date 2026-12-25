package client

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

// defaultBranches are tried in order when a repository source does not pin
// a branch with an "@branch" suffix.
var defaultBranches = []string{"main", "master"}

var knownHosts = map[string]bool{
	"github.com":    true,
	"gitlab.com":    true,
	"codeberg.org":  true,
	"bitbucket.org": true,
}

// defaultBases maps a known host to the base URL serving its raw files.
var defaultBases = map[string]string{
	"github.com":    "https://raw.githubusercontent.com",
	"gitlab.com":    "https://gitlab.com",
	"codeberg.org":  "https://codeberg.org",
	"bitbucket.org": "https://bitbucket.org",
}

// DefaultListingsBase is where short app names ("opencode") are resolved
// from: the maintained JSON manifests in this repository's listings/ folder.
const DefaultListingsBase = "https://raw.githubusercontent.com/besoeasy/AppImage/main/listings"

var segmentPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`)

// Source is a parsed install source: either a direct manifest URL on any
// host, a repository on a known host whose root appimage.json is the
// manifest, or a short app name resolved from this project's listings.
// Owner may contain slashes for nested GitLab groups.
type Source struct {
	Direct  string
	Listing string
	Host    string
	Owner   string
	Repo    string
	Branch  string
}

// ParseSource parses a user-supplied source. Accepted forms:
//
//	opencode                         short name from the project's listings
//	github.com/owner/repo            owner/repo (GitHub shorthand)
//	https://github.com/owner/repo    https://gitlab.com/group/repo
//	github.com/owner/repo@branch     any of the above with a pinned branch
//	https://any-host/path/appimage.json
//	https://github.com/owner/repo/blob/<branch>/appimage.json
//
// Repository URLs on hosts other than the known ones are rejected unless
// they link directly to an appimage.json file.
func ParseSource(arg string) (Source, error) {
	invalid := func(format string, args ...any) (Source, error) {
		return Source{}, fmt.Errorf("invalid source %q: %s", arg, fmt.Sprintf(format, args...))
	}
	if arg == "" || len(arg) > 2048 || strings.TrimSpace(arg) != arg {
		return invalid("source is empty, too long, or has surrounding whitespace")
	}
	for _, r := range arg {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			return invalid("source contains whitespace or control characters")
		}
	}
	if strings.Contains(arg, "://") {
		return parseSourceURL(arg, invalid)
	}
	if !strings.Contains(arg, "/") && ValidName(arg) {
		return Source{Listing: arg}, nil
	}
	return parseSourceRef(arg, invalid)
}

func parseSourceURL(arg string, invalid func(string, ...any) (Source, error)) (Source, error) {
	if err := ValidateHTTPSURL(arg); err != nil {
		return invalid("%v", err)
	}
	u, err := url.Parse(arg)
	if err != nil {
		return invalid("invalid URL: %v", err)
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return invalid("URL must not contain credentials, a query, or a fragment")
	}
	host := strings.ToLower(u.Host)
	segs := splitPath(u.EscapedPath())
	if len(segs) > 0 && segs[len(segs)-1] == "appimage.json" {
		if src, ok, err := blobSource(host, segs); err != nil {
			return Source{}, err
		} else if ok {
			return src, nil
		}
		return Source{Direct: arg}, nil
	}
	return repoSource(host, segs, "", arg, invalid)
}

func parseSourceRef(arg string, invalid func(string, ...any) (Source, error)) (Source, error) {
	if strings.Contains(arg, "\\") {
		return invalid("backslashes are not allowed")
	}
	ref, branch := arg, ""
	if i := strings.Index(arg, "@"); i >= 0 {
		ref, branch = arg[:i], arg[i+1:]
		if err := validateBranch(branch); err != nil {
			return invalid("%v", err)
		}
	}
	segs := strings.Split(ref, "/")
	for _, seg := range segs {
		if seg == "" {
			return invalid("empty path segment")
		}
	}
	host, rest := "github.com", segs
	if knownHosts[strings.ToLower(segs[0])] {
		host, rest = strings.ToLower(segs[0]), segs[1:]
	}
	return repoSource(host, rest, branch, arg, invalid)
}

// blobSource converts a web "blob" URL for an appimage.json file on a known
// host into a repository source with the branch pinned.
func blobSource(host string, segs []string) (Source, bool, error) {
	mk := func(owner, repo string, branchSegs []string) (Source, bool, error) {
		branch := strings.Join(branchSegs, "/")
		if err := validateBranch(branch); err != nil {
			return Source{}, true, err
		}
		src, err := repoSource(host, append(splitOwner(owner), repo), branch, "", func(string, ...any) (Source, error) {
			return Source{}, fmt.Errorf("invalid blob URL")
		})
		return src, true, err
	}
	switch host {
	case "github.com":
		if len(segs) >= 5 && segs[2] == "blob" {
			return mk(segs[0], segs[1], segs[3:len(segs)-1])
		}
	case "gitlab.com":
		for i := 0; i+2 < len(segs); i++ {
			if segs[i] == "-" && segs[i+1] == "blob" {
				return mk(strings.Join(segs[:i-1], "/"), segs[i-1], segs[i+2:len(segs)-1])
			}
		}
	case "codeberg.org":
		if len(segs) >= 6 && segs[2] == "src" && segs[3] == "branch" {
			return mk(segs[0], segs[1], segs[4:len(segs)-1])
		}
	case "bitbucket.org":
		if len(segs) >= 4 && segs[2] == "src" {
			return mk(segs[0], segs[1], segs[3:len(segs)-1])
		}
	}
	return Source{}, false, nil
}

func splitOwner(owner string) []string {
	if owner == "" {
		return nil
	}
	return strings.Split(owner, "/")
}

// repoSource validates owner/repo segments for a known host. For GitLab the
// owner may be a nested group path. A trailing ".git" on the repo and an
// "@branch" suffix on the last segment are accepted.
func repoSource(host string, segs []string, branch, orig string, invalid func(string, ...any) (Source, error)) (Source, error) {
	if !knownHosts[host] {
		return invalid("unsupported host %q; link directly to an appimage.json URL", host)
	}
	if len(segs) == 0 {
		return invalid("missing owner/repo")
	}
	last := segs[len(segs)-1]
	if i := strings.Index(last, "@"); i >= 0 {
		if branch != "" {
			return invalid("branch specified twice")
		}
		branch = last[i+1:]
		last = last[:i]
		if err := validateBranch(branch); err != nil {
			return invalid("%v", err)
		}
	}
	segs = append(append([]string{}, segs[:len(segs)-1]...), strings.TrimSuffix(last, ".git"))
	if host == "gitlab.com" {
		if len(segs) < 2 {
			return invalid("expected group/repo on gitlab.com")
		}
	} else if len(segs) != 2 {
		return invalid("expected owner/repo on %s", host)
	}
	for _, seg := range segs {
		if !segmentPattern.MatchString(seg) || strings.Contains(seg, "..") {
			return invalid("invalid path segment %q", seg)
		}
	}
	src := Source{Host: host, Repo: segs[len(segs)-1], Branch: branch}
	src.Owner = strings.Join(segs[:len(segs)-1], "/")
	return src, nil
}

func splitPath(path string) []string {
	trimmed := strings.Trim(path, "/")
	if trimmed == "" {
		return nil
	}
	return strings.Split(trimmed, "/")
}

func validateBranch(branch string) error {
	switch {
	case branch == "":
		return fmt.Errorf("branch is empty")
	case len(branch) > 128:
		return fmt.Errorf("branch is too long")
	case strings.HasPrefix(branch, "/") || strings.HasSuffix(branch, "/"):
		return fmt.Errorf("branch %q has a leading or trailing slash", branch)
	case strings.Contains(branch, "..") || strings.Contains(branch, "//"):
		return fmt.Errorf("branch %q contains an invalid sequence", branch)
	case strings.HasSuffix(branch, ".lock"):
		return fmt.Errorf("branch %q must not end in .lock", branch)
	case strings.ContainsAny(branch, "\\~^:?*["):
		return fmt.Errorf("branch %q contains invalid characters", branch)
	}
	for _, r := range branch {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			return fmt.Errorf("branch %q contains whitespace or control characters", branch)
		}
	}
	return nil
}

// SuggestedName derives the automatic app name for a source: the
// sanitized repository name, or the directory holding a direct
// appimage.json URL. It returns "" when no valid name can be derived.
func (s Source) SuggestedName() string {
	return sanitizeAppName(s.nameSegment())
}

// FallbackName derives a disambiguated app name from owner and repository
// (for example "other-opencode"), used when the suggested name is already
// taken by a different source. It returns "" when it cannot be derived.
func (s Source) FallbackName() string {
	owner, repo := s.ownerSegment(), s.nameSegment()
	if owner == "" || repo == "" {
		return ""
	}
	return sanitizeAppName(owner + "-" + repo)
}

func (s Source) nameSegment() string {
	if s.Listing != "" {
		return s.Listing
	}
	if s.Direct != "" {
		segs := s.directSegments()
		if len(segs) < 2 {
			return ""
		}
		return unescapeSegment(segs[len(segs)-2])
	}
	return s.Repo
}

func (s Source) ownerSegment() string {
	if s.Direct != "" {
		segs := s.directSegments()
		if len(segs) < 3 {
			return ""
		}
		return unescapeSegment(segs[len(segs)-3])
	}
	parts := strings.Split(s.Owner, "/")
	return parts[len(parts)-1]
}

func (s Source) directSegments() []string {
	u, err := url.Parse(s.Direct)
	if err != nil {
		return nil
	}
	return splitPath(u.EscapedPath())
}

func unescapeSegment(seg string) string {
	if unescaped, err := url.PathUnescape(seg); err == nil {
		return unescaped
	}
	return seg
}

// sanitizeAppName converts an arbitrary segment into a valid app name:
// lowercase, runs of non [a-z0-9] become one "-", trimmed and capped at
// 64 characters. It returns "" when the result is not a valid name.
func sanitizeAppName(s string) string {
	var b strings.Builder
	lastDash := true
	for _, r := range strings.ToLower(s) {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			lastDash = false
		default:
			if !lastDash {
				b.WriteByte('-')
				lastDash = true
			}
		}
	}
	out := strings.TrimSuffix(b.String(), "-")
	if len(out) > 64 {
		out = strings.TrimRight(out[:64], "-")
	}
	if !ValidName(out) {
		return ""
	}
	return out
}

// WebURL returns the human-facing repository URL for the source: the repo
// the manifest is fetched from. For direct manifest URLs it is the URL
// with the trailing /appimage.json removed. The client records this as
// the sidecar metadata's repo field.
func (s Source) WebURL() string {
	if s.Listing != "" {
		return RepositoryURL
	}
	if s.Direct != "" {
		return strings.TrimSuffix(s.Direct, "/appimage.json")
	}
	return fmt.Sprintf("https://%s/%s/%s", s.Host, s.Owner, s.Repo)
}

// ListingURL returns the manifest URL for a short-name listing, using base
// or DefaultListingsBase when base is empty.
func (s Source) ListingURL(base string) string {
	if base == "" {
		base = DefaultListingsBase
	}
	return strings.TrimSuffix(base, "/") + "/" + s.Listing + ".json"
}

// Candidates returns the manifest URLs to try, in order. Repository sources
// try the pinned branch, or main then master. The bases map may override
// the per-host raw base URL (used by tests).
func (s Source) Candidates(bases map[string]string) []string {
	if s.Direct != "" {
		return []string{s.Direct}
	}
	base := defaultBases[s.Host]
	if override, ok := bases[s.Host]; ok && override != "" {
		base = strings.TrimSuffix(override, "/")
	}
	branches := defaultBranches
	if s.Branch != "" {
		branches = []string{s.Branch}
	}
	urls := make([]string, 0, len(branches))
	for _, branch := range branches {
		var path string
		switch s.Host {
		case "gitlab.com":
			path = fmt.Sprintf("/%s/%s/-/raw/%s/appimage.json", s.Owner, s.Repo, branch)
		case "codeberg.org":
			path = fmt.Sprintf("/%s/%s/raw/branch/%s/appimage.json", s.Owner, s.Repo, branch)
		case "bitbucket.org":
			path = fmt.Sprintf("/%s/%s/raw/%s/appimage.json", s.Owner, s.Repo, branch)
		default: // github.com
			path = fmt.Sprintf("/%s/%s/%s/appimage.json", s.Owner, s.Repo, branch)
		}
		urls = append(urls, base+path)
	}
	return urls
}
