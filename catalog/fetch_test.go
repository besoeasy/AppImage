package catalog

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func appServer(t *testing.T, app App) *httptest.Server {
	t.Helper()
	data, err := json.Marshal(app)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/apps/"+app.Name+"/info.json" {
			_, _ = w.Write(data)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func appServerAnyPath(t *testing.T, app App) *httptest.Server {
	t.Helper()
	data, err := json.Marshal(app)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(data)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestGetApp(t *testing.T) {
	want := testApp("foo", "x86_64", "1.0.0", strings.Repeat("d", 64))
	srv := appServer(t, want)
	f := NewFetcher(srv.Client())
	got, err := f.GetApp(context.Background(), srv.URL+"/apps", "foo")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != want.Name || got.Version != want.Version || len(got.Releases) != 1 {
		t.Fatalf("unexpected app: %+v", got)
	}
}

func TestGetAppRejectsNameMismatch(t *testing.T) {
	srv := appServerAnyPath(t, testApp("bar", "x86_64", "1.0.0", strings.Repeat("d", 64)))
	f := NewFetcher(srv.Client())
	_, err := f.GetApp(context.Background(), srv.URL+"/apps", "foo")
	if err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("GetApp() error = %v, want name mismatch", err)
	}
}

func TestGetAppNotFound(t *testing.T) {
	srv := appServer(t, testApp("foo", "x86_64", "1.0.0", strings.Repeat("d", 64)))
	f := NewFetcher(srv.Client())
	_, err := f.GetApp(context.Background(), srv.URL+"/apps", "missing")
	if err == nil {
		t.Fatal("GetApp(missing) accepted")
	}
}

func TestFetcherRejectsNonHTTPS(t *testing.T) {
	f := NewFetcher(nil)
	if _, err := f.GetApp(context.Background(), "http://example.com/apps", "foo"); err == nil || !strings.Contains(err.Error(), "must use https") {
		t.Fatalf("GetApp(http) error = %v", err)
	}
}

func TestFetcherRejectsRedirectToHTTP(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://example.com/apps/foo/info.json", http.StatusFound)
	}))
	defer srv.Close()

	f := NewFetcher(srv.Client())
	_, err := f.GetApp(context.Background(), srv.URL+"/apps", "foo")
	if err == nil || !strings.Contains(err.Error(), "non-HTTPS") {
		t.Fatalf("GetApp(redirect to http) error = %v", err)
	}
}

func TestGetSizeLimit(t *testing.T) {
	data := []byte(strings.Repeat("x", 64))
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(data)
	}))
	defer srv.Close()

	f := NewFetcher(srv.Client())
	_, err := f.get(context.Background(), srv.URL+"/apps/foo/info.json", 10, "application/json")
	if err == nil || !strings.Contains(err.Error(), "larger than") {
		t.Fatalf("get() error = %v, want size limit", err)
	}
}
