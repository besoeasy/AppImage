package store

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/besoeasy/AppImage/catalog"
)

type testEnv struct {
	t   *testing.T
	srv *httptest.Server

	mu        sync.Mutex
	indexData []byte
	files     map[string][]byte
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	e := &testEnv{
		t:     t,
		files: make(map[string][]byte),
	}
	e.srv = httptest.NewTLSServer(http.HandlerFunc(e.handle))
	t.Cleanup(e.srv.Close)
	return e
}

func (e *testEnv) handle(w http.ResponseWriter, r *http.Request) {
	e.mu.Lock()
	defer e.mu.Unlock()
	switch r.URL.Path {
	case "/index.json":
		_, _ = w.Write(e.indexData)
	default:
		data, ok := e.files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(data)
	}
}

func (e *testEnv) fileURL(name string) string {
	return e.srv.URL + "/files/" + name
}

func (e *testEnv) setFile(name string, data []byte) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.files["/files/"+name] = append([]byte(nil), data...)
}

func (e *testEnv) setIndex(idx catalog.Index) {
	e.t.Helper()
	data, err := catalog.MarshalIndex(idx)
	if err != nil {
		e.t.Fatal(err)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.indexData = data
}

func (e *testEnv) emptyIndex() {
	e.setIndex(catalog.Index{Schema: catalog.Schema, GeneratedAt: "2026-12-25T00:00:00Z", Apps: []catalog.App{}})
}

func (e *testEnv) app(name, version, content string) catalog.App {
	fileName := name + "-" + version + ".AppImage"
	e.setFile(fileName, []byte(content))
	return catalog.App{
		Name: name,
		Repo: "https://github.com/example/" + name,
		Releases: []catalog.Release{{
			Version: version,
			Arch:    mustArch(e.t),
			URL:     e.fileURL(fileName),
			SHA256:  sha256Hex([]byte(content)),
		}},
	}
}

func (e *testEnv) client(out *bytes.Buffer) *Client {
	return New(Options{
		CatalogURL: e.srv.URL + "/index.json",
		HTTPClient: e.srv.Client(),
		Out:        out,
	})
}

func mustArch(t *testing.T) string {
	t.Helper()
	arch, err := catalog.RuntimeArch()
	if err != nil {
		t.Skip(err)
	}
	return arch
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
