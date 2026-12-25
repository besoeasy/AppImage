package store

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/besoeasy/AppImage/internal/catalog"
)

type testEnv struct {
	t           *testing.T
	srv         *httptest.Server
	catalogPriv []byte
	releasePriv []byte
	catalogPub  string
	releasePub  string

	mu          sync.Mutex
	indexData   []byte
	indexSig    []byte
	releaseData []byte
	releaseSig  []byte
	files       map[string][]byte
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	catPub, catSeed, err := catalog.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	relPub, relSeed, err := catalog.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	e := &testEnv{
		t:           t,
		catalogPriv: catSeed,
		releasePriv: relSeed,
		catalogPub:  catalog.EncodePublic(catPub),
		releasePub:  catalog.EncodePublic(relPub),
		files:       make(map[string][]byte),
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
	case "/release.json":
		if e.releaseData == nil {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(e.releaseData)
	case "/release.json.sig":
		if e.releaseSig == nil {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(e.releaseSig)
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
	priv, err := catalog.ParsePrivate(catalog.EncodePrivate(e.catalogPriv))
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

func (e *testEnv) setReleaseManifest(manifest releaseManifest) {
	e.t.Helper()
	priv, err := catalog.ParsePrivate(catalog.EncodePrivate(e.releasePriv))
	if err != nil {
		e.t.Fatal(err)
	}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		e.t.Fatal(err)
	}
	data = append(data, '\n')
	e.mu.Lock()
	defer e.mu.Unlock()
	e.releaseData = data
	e.releaseSig = []byte(catalog.Sign(priv, data) + "\n")
}

func (e *testEnv) setRelease(version, binaryContent string) {
	e.setFile("appimage-"+version, []byte(binaryContent))
	e.setReleaseManifest(releaseManifest{
		Schema:  releaseManifestSchema,
		Version: version,
		Releases: []releaseManifestBinary{{
			Arch:   mustArch(e.t),
			URL:    e.fileURL("appimage-" + version),
			SHA256: sha256Hex([]byte(binaryContent)),
		}},
	})
}

func (e *testEnv) clearRelease() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.releaseData = nil
	e.releaseSig = nil
}

func (e *testEnv) tamperReleaseManifest() {
	e.setRelease("9.9.9", "unused")
	e.mu.Lock()
	defer e.mu.Unlock()
	e.releaseData = append(e.releaseData, ' ')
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

func (e *testEnv) client(version string, out *bytes.Buffer, exePath string) *Client {
	return New(Options{
		Version:            version,
		CatalogURL:         e.srv.URL + "/index.json",
		CatalogPublicKey:   e.catalogPub,
		ReleaseManifestURL: e.srv.URL + "/release.json",
		ReleasePublicKey:   e.releasePub,
		HTTPClient:         e.srv.Client(),
		Out:                out,
		ExecutablePath:     exePath,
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
