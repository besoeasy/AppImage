package client

import (
	"strings"
	"testing"
)

func TestParseSourceValid(t *testing.T) {
	tests := []struct {
		arg    string
		host   string
		owner  string
		repo   string
		branch string
		direct bool
		cases  []string // expected candidate path suffixes, in order
	}{
		{
			arg: "github.com/example/foo", host: "github.com", owner: "example", repo: "foo",
			cases: []string{"/example/foo/main/appimage.json", "/example/foo/master/appimage.json"},
		},
		{
			arg: "example/foo", host: "github.com", owner: "example", repo: "foo",
			cases: []string{"/example/foo/main/appimage.json"},
		},
		{
			arg: "https://github.com/example/foo", host: "github.com", owner: "example", repo: "foo",
			cases: []string{"/example/foo/main/appimage.json"},
		},
		{
			arg: "https://github.com/example/foo.git/", host: "github.com", owner: "example", repo: "foo",
			cases: []string{"/example/foo/main/appimage.json"},
		},
		{
			arg: "github.com/example/foo@dev", host: "github.com", owner: "example", repo: "foo", branch: "dev",
			cases: []string{"/example/foo/dev/appimage.json"},
		},
		{
			arg: "gitlab.com/group/sub/foo", host: "gitlab.com", owner: "group/sub", repo: "foo",
			cases: []string{"/group/sub/foo/-/raw/main/appimage.json", "/group/sub/foo/-/raw/master/appimage.json"},
		},
		{
			arg: "codeberg.org/example/foo", host: "codeberg.org", owner: "example", repo: "foo",
			cases: []string{"/example/foo/raw/branch/main/appimage.json"},
		},
		{
			arg: "bitbucket.org/example/foo", host: "bitbucket.org", owner: "example", repo: "foo",
			cases: []string{"/example/foo/raw/main/appimage.json"},
		},
		{
			arg: "https://example.com/apps/foo/appimage.json", direct: true,
			cases: []string{"https://example.com/apps/foo/appimage.json"},
		},
		{
			arg: "https://github.com/example/foo/blob/main/appimage.json", host: "github.com", owner: "example", repo: "foo", branch: "main",
			cases: []string{"/example/foo/main/appimage.json"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.arg, func(t *testing.T) {
			src, err := ParseSource(tt.arg)
			if err != nil {
				t.Fatalf("ParseSource() error = %v", err)
			}
			if src.Host != tt.host || src.Owner != tt.owner || src.Repo != tt.repo || src.Branch != tt.branch {
				t.Fatalf("ParseSource() = %+v, want host %q owner %q repo %q branch %q", src, tt.host, tt.owner, tt.repo, tt.branch)
			}
			if tt.direct && src.Direct != tt.arg {
				t.Fatalf("Direct = %q, want %q", src.Direct, tt.arg)
			}
			urls := src.Candidates(nil)
			if len(urls) < len(tt.cases) {
				t.Fatalf("Candidates() = %v, want at least %v", urls, tt.cases)
			}
			for i, suffix := range tt.cases {
				if !strings.HasSuffix(urls[i], suffix) {
					t.Fatalf("Candidates()[%d] = %q, want suffix %q (all: %v)", i, urls[i], suffix, urls)
				}
			}
			if tt.branch != "" && len(urls) != 1 {
				t.Fatalf("pinned branch Candidates() = %v, want exactly 1", urls)
			}
			if tt.direct && len(urls) != 1 {
				t.Fatalf("direct Candidates() = %v, want exactly 1", urls)
			}
		})
	}
}

func TestParseSourceListing(t *testing.T) {
	src, err := ParseSource("opencode")
	if err != nil {
		t.Fatalf("ParseSource() error = %v", err)
	}
	if src.Listing != "opencode" || src.Direct != "" || src.Host != "" {
		t.Fatalf("ParseSource() = %+v, want listing opencode", src)
	}
	if got := src.SuggestedName(); got != "opencode" {
		t.Fatalf("SuggestedName() = %q, want opencode", got)
	}
	if got := src.WebURL(); got != RepositoryURL {
		t.Fatalf("WebURL() = %q, want %q", got, RepositoryURL)
	}
	if got, want := src.ListingURL("https://example.com/listings/"), "https://example.com/listings/opencode.json"; got != want {
		t.Fatalf("ListingURL() = %q, want %q", got, want)
	}
	if got, want := src.ListingURL(""), DefaultListingsBase+"/opencode.json"; got != want {
		t.Fatalf("ListingURL(\"\") = %q, want %q", got, want)
	}
}

func TestSourceSuggestedAndFallbackNames(t *testing.T) {
	tests := []struct {
		arg       string
		suggested string
		fallback  string
	}{
		{"github.com/example/Firefox-AppImage", "firefox-appimage", "example-firefox-appimage"},
		{"example/foo", "foo", "example-foo"},
		{"https://example.com/apps/My_App/appimage.json", "my-app", "apps-my-app"},
		{"https://example.com/appimage.json", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.arg, func(t *testing.T) {
			src, err := ParseSource(tt.arg)
			if err != nil {
				t.Fatal(err)
			}
			if got := src.SuggestedName(); got != tt.suggested {
				t.Fatalf("SuggestedName() = %q, want %q", got, tt.suggested)
			}
			if got := src.FallbackName(); got != tt.fallback {
				t.Fatalf("FallbackName() = %q, want %q", got, tt.fallback)
			}
		})
	}
}

func TestParseSourceInvalid(t *testing.T) {
	tests := []string{
		"",
		"foo@bar",
		"help",
		"update",
		"github.com/foo",
		"github.com/a/b/c",
		"a/b/c",
		"http://github.com/a/b",
		"https://github.com/a/b?x=1",
		"https://github.com/a/b#frag",
		"https://user@github.com/a/b",
		"../a/b",
		"a//b",
		"/a/b",
		"a/b/",
		"https://example.com/repo",
		"https://example.com/a/b@bad branch",
		"github.com/a/b@",
		"github.com/a/b@bad..branch",
		"github.com/a/.hidden..repo",
		"ftp://github.com/a/b",
		"https://github.com/a",
		"a b/c",
	}
	for _, arg := range tests {
		t.Run(arg, func(t *testing.T) {
			if src, err := ParseSource(arg); err == nil {
				t.Fatalf("ParseSource(%q) = %+v, want error", arg, src)
			}
		})
	}
}
