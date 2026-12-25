package store

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/besoeasy/AppImage/internal/catalog"
)

type testEnv struct {
	t          *testing.T
	srv        *httptest.Server
	catalogPrv []byte
	catalogPub string

	mu        sync.Mutex
	indexData []byte
	indexSig  []byte
	files     map[string][]byte
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	catPub, catSeed, err := catalog.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	e := &testEnv{
		t:          t,
		catalogPrv: catSeed,
		catalogPub: catalog.EncodePublic(catPub),
		files:      make(map[string][]byte),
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
	case "/index.json.sig":
		_, _ = w.Write(e.indexSig)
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
	priv, err := catalog.ParsePrivate(catalog.EncodePrivate(e.catalogPrv))
	if err != nil {
		e.t.Fatal(err)
	}
	data, err := catalog.MarshalIndex(idx)
	if err != nil {
		e.t.Fatal(err)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.indexData = data
	e.indexSig = []byte(catalog.Sign(priv, data) + "\n")
}

func (e *testEnv) emptyIndex() {
	e.setIndex(catalog.Index{Schema: catalog.Schema, GeneratedAt: "2026-12-25T00:00:00Z", Apps: []catalog.App{}})
}

func (e *testEnv) tamperIndexSignature() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.indexSig = []byte(base64.StdEncoding.EncodeToString(make([]byte, ed25519.SignatureSize)))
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
		CatalogURL:       e.srv.URL + "/index.json",
		CatalogPublicKey: e.catalogPub,
		HTTPClient:       e.srv.Client(),
		Out:              out,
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
