package catalog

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

var segmentPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`)

// Source is a parsed install source: either a direct manifest URL on any
// host, or a repository on a known host whose root appimage.json is the
// manifest. Owner may contain slashes for nested GitLab groups.
type Source struct {
	Direct string
	Host   string
	Owner  string
	Repo   string
	Branch string
}

// ParseSource parses a user-supplied source. Accepted forms:
//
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
