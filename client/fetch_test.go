package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// manifestServer serves app as the manifest at the given paths.
func manifestServer(t *testing.T, app App, paths ...string) *httptest.Server {
	t.Helper()
	data, err := json.Marshal(app)
	if err != nil {
		t.Fatal(err)
	}
	served := make(map[string]bool, len(paths))
	for _, p := range paths {
		served[p] = true
	}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if served[r.URL.Path] {
			_, _ = w.Write(data)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestResolveSource(t *testing.T) {
	want := testApp("foo", "x86_64", "1.0.0", strings.Repeat("d", 64))
	srv := manifestServer(t, want, "/example/foo/main/appimage.json")
	f := NewFetcher(srv.Client())
	src, err := ParseSource("example/foo")
	if err != nil {
		t.Fatal(err)
	}
	got, err := f.ResolveSource(context.Background(), src, map[string]string{"github.com": srv.URL}, "")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "" || got.Version != want.Version || len(got.Releases) != 1 {
		t.Fatalf("unexpected app: %+v", got)
	}
	if got.Source != srv.URL+"/example/foo/main/appimage.json" {
		t.Fatalf("Source = %q, want the resolved manifest URL", got.Source)
	}
	if got.SourceRepo != "https://github.com/example/foo" {
		t.Fatalf("SourceRepo = %q, want the source repository URL", got.SourceRepo)
	}
}

func TestResolveSourceFallsBackToMaster(t *testing.T) {
	want := testApp("foo", "x86_64", "1.0.0", strings.Repeat("d", 64))
	srv := manifestServer(t, want, "/example/foo/master/appimage.json")
	f := NewFetcher(srv.Client())
	src, err := ParseSource("example/foo")
	if err != nil {
		t.Fatal(err)
	}
	got, err := f.ResolveSource(context.Background(), src, map[string]string{"github.com": srv.URL}, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(got.Source, "/example/foo/master/appimage.json") {
		t.Fatalf("Source = %q, want the master manifest URL", got.Source)
	}
}

func TestGetManifestLeavesNameEmpty(t *testing.T) {
	srv := manifestServer(t, testApp("bar", "x86_64", "1.0.0", strings.Repeat("d", 64)), "/example/foo/main/appimage.json")
	f := NewFetcher(srv.Client())
	got, err := f.GetManifest(context.Background(), srv.URL+"/example/foo/main/appimage.json")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "" {
		t.Fatalf("Name = %q, want empty (chosen locally by the client)", got.Name)
	}
}

func TestResolveSourceNotFound(t *testing.T) {
	srv := manifestServer(t, testApp("foo", "x86_64", "1.0.0", strings.Repeat("d", 64)))
	f := NewFetcher(srv.Client())
	src, err := ParseSource("example/missing")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.ResolveSource(context.Background(), src, map[string]string{"github.com": srv.URL}, ""); err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("ResolveSource() error = %v, want 404", err)
	}
}

func TestResolveSourceListing(t *testing.T) {
	want := testApp("opencode", "x86_64", "1.0.0", strings.Repeat("d", 64))
	srv := manifestServer(t, want, "/listings/opencode.json")
	f := NewFetcher(srv.Client())
	src, err := ParseSource("opencode")
	if err != nil {
		t.Fatal(err)
	}
	got, err := f.ResolveSource(context.Background(), src, nil, srv.URL+"/listings/")
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != want.Version || got.Source != srv.URL+"/listings/opencode.json" {
		t.Fatalf("unexpected app: %+v", got)
	}
	if got.SourceRepo != RepositoryURL {
		t.Fatalf("SourceRepo = %q, want %q", got.SourceRepo, RepositoryURL)
	}
}

func TestResolveSourceListingNotFound(t *testing.T) {
	srv := manifestServer(t, testApp("foo", "x86_64", "1.0.0", strings.Repeat("d", 64)))
	f := NewFetcher(srv.Client())
	src, err := ParseSource("missing")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.ResolveSource(context.Background(), src, nil, srv.URL+"/listings/"); err == nil || !strings.Contains(err.Error(), "no listing found") || !strings.Contains(err.Error(), "404") {
		t.Fatalf("ResolveSource() error = %v, want listing not found with 404", err)
	}
}

func TestFetcherRejectsNonHTTPS(t *testing.T) {
	f := NewFetcher(nil)
	if _, err := f.GetManifest(context.Background(), "http://example.com/appimage.json"); err == nil || !strings.Contains(err.Error(), "must use https") {
		t.Fatalf("GetManifest(http) error = %v", err)
	}
}

func TestFetcherRejectsRedirectToHTTP(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://example.com/appimage.json", http.StatusFound)
	}))
	defer srv.Close()

	f := NewFetcher(srv.Client())
	if _, err := f.GetManifest(context.Background(), srv.URL+"/appimage.json"); err == nil || !strings.Contains(err.Error(), "non-HTTPS") {
		t.Fatalf("GetManifest() error = %v", err)
	}
}

func TestGetSizeLimit(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("x", (1<<20)+1)))
	}))
	defer srv.Close()
	f := NewFetcher(srv.Client())
	if _, err := f.GetManifest(context.Background(), srv.URL+"/appimage.json"); err == nil || !strings.Contains(err.Error(), "larger than") {
		t.Fatalf("GetManifest() error = %v, want size limit", err)
	}
}
