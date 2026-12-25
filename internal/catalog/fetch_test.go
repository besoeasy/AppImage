package catalog

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func signedIndexServer(t *testing.T) (*httptest.Server, string, Index) {
	t.Helper()
	pub, seed, err := GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	priv, err := ParsePrivate(EncodePrivate(seed))
	if err != nil {
		t.Fatal(err)
	}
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
		switch r.URL.Path {
		case "/index.json":
			_, _ = w.Write(data)
		case "/index.json.sig":
			_, _ = w.Write([]byte(Sign(priv, data)))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, EncodePublic(pub), idx
}

func TestGetIndexVerifiesSignature(t *testing.T) {
	srv, pubText, want := signedIndexServer(t)
	f := NewFetcher(srv.Client())
	got, err := f.GetIndex(context.Background(), srv.URL+"/index.json", pubText)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Apps) != 1 || got.Apps[0].Name != want.Apps[0].Name {
		t.Fatalf("unexpected index: %+v", got)
	}
}

func TestGetIndexRejectsTampering(t *testing.T) {
	pub, seed, _ := GenerateKey()
	priv, _ := ParsePrivate(EncodePrivate(seed))
	hash := strings.Repeat("e", 64)
	idx := Index{Schema: Schema, GeneratedAt: time.Now().UTC().Format(time.RFC3339), Apps: []App{testApp("foo", "x86_64", "1.0.0", hash)}}
	original, _ := MarshalIndex(idx)
	modified, _ := json.Marshal(idx) // different bytes than the signed original
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/index.json":
			_, _ = w.Write(modified)
		case "/index.json.sig":
			_, _ = w.Write([]byte(Sign(priv, original)))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	f := NewFetcher(srv.Client())
	_, err := f.GetIndex(context.Background(), srv.URL+"/index.json", EncodePublic(pub))
	if err == nil || !strings.Contains(err.Error(), "signature verification failed") {
		t.Fatalf("GetIndex() error = %v, want signature failure", err)
	}
}

func TestGetIndexRequiresSignature(t *testing.T) {
	pub, _, _ := GenerateKey()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/index.json" {
			_, _ = w.Write([]byte(`{}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	f := NewFetcher(srv.Client())
	_, err := f.GetIndex(context.Background(), srv.URL+"/index.json", EncodePublic(pub))
	if err == nil || !strings.Contains(err.Error(), "download signature") {
		t.Fatalf("GetIndex() error = %v, want missing signature", err)
	}
}

func TestFetcherRejectsNonHTTPS(t *testing.T) {
	pub, _, _ := GenerateKey()
	f := NewFetcher(nil)
	if _, err := f.GetIndex(context.Background(), "http://example.com/index.json", EncodePublic(pub)); err == nil || !strings.Contains(err.Error(), "must use https") {
		t.Fatalf("GetIndex(http) error = %v", err)
	}
}

func TestFetcherRejectsRedirectToHTTP(t *testing.T) {
	pub, _, _ := GenerateKey()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://example.com/index.json", http.StatusFound)
	}))
	defer srv.Close()

	f := NewFetcher(srv.Client())
	_, err := f.GetIndex(context.Background(), srv.URL+"/index.json", EncodePublic(pub))
	if err == nil || !strings.Contains(err.Error(), "non-HTTPS") {
		t.Fatalf("GetIndex(redirect to http) error = %v", err)
	}
}

func TestGetSignedSizeLimit(t *testing.T) {
	pub, seed, _ := GenerateKey()
	priv, _ := ParsePrivate(EncodePrivate(seed))
	data := []byte(strings.Repeat("x", 64))
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/index.json.sig" {
			_, _ = w.Write([]byte(Sign(priv, data)))
			return
		}
		_, _ = w.Write(data)
	}))
	defer srv.Close()

	f := NewFetcher(srv.Client())
	_, err := f.GetSigned(context.Background(), srv.URL+"/index.json", EncodePublic(pub), 10)
	if err == nil || !strings.Contains(err.Error(), "larger than") {
		t.Fatalf("GetSigned() error = %v, want size limit", err)
	}
}
