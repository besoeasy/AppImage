package catalog

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func indexServer(t *testing.T) (*httptest.Server, Index) {
	t.Helper()
	hash := strings.Repeat("d", 64)
	idx := Index{
		Schema:      Schema,
		GeneratedAt: time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC).Format(time.RFC3339),
		Apps:        []App{testApp("foo", "x86_64", "1.0.0", hash)},
	}
	data, err := MarshalIndex(idx)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/index.json" {
			_, _ = w.Write(data)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv, idx
}

func TestGetIndex(t *testing.T) {
	srv, want := indexServer(t)
	f := NewFetcher(srv.Client())
	got, err := f.GetIndex(context.Background(), srv.URL+"/index.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Apps) != 1 || got.Apps[0].Name != want.Apps[0].Name {
		t.Fatalf("unexpected index: %+v", got)
	}
}

func TestFetcherRejectsNonHTTPS(t *testing.T) {
	f := NewFetcher(nil)
	if _, err := f.GetIndex(context.Background(), "http://example.com/index.json"); err == nil || !strings.Contains(err.Error(), "must use https") {
		t.Fatalf("GetIndex(http) error = %v", err)
	}
}

func TestFetcherRejectsRedirectToHTTP(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://example.com/index.json", http.StatusFound)
	}))
	defer srv.Close()

	f := NewFetcher(srv.Client())
	_, err := f.GetIndex(context.Background(), srv.URL+"/index.json")
	if err == nil || !strings.Contains(err.Error(), "non-HTTPS") {
		t.Fatalf("GetIndex(redirect to http) error = %v", err)
	}
}

func TestGetSizeLimit(t *testing.T) {
	data := []byte(strings.Repeat("x", 64))
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(data)
	}))
	defer srv.Close()

	f := NewFetcher(srv.Client())
	_, err := f.get(context.Background(), srv.URL+"/index.json", 10, "application/json")
	if err == nil || !strings.Contains(err.Error(), "larger than") {
		t.Fatalf("get() error = %v, want size limit", err)
	}
}
