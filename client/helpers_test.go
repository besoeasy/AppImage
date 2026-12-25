package client

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

type testEnv struct {
	t   *testing.T
	srv *httptest.Server

	mu        sync.Mutex
	manifests map[string][]byte
	files     map[string][]byte
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	e := &testEnv{
		t:         t,
		manifests: make(map[string][]byte),
		files:     make(map[string][]byte),
	}
	e.srv = httptest.NewTLSServer(http.HandlerFunc(e.handle))
	t.Cleanup(e.srv.Close)
	return e
}

func (e *testEnv) handle(w http.ResponseWriter, r *http.Request) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if strings.HasSuffix(r.URL.Path, ".json") {
		data, ok := e.manifests[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(data)
		return
	}
	{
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

// setManifestAt registers app as the manifest served at path.
func (e *testEnv) setManifestAt(path string, app App) {
	e.t.Helper()
	data, err := json.Marshal(app)
	if err != nil {
		e.t.Fatal(err)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.manifests[path] = data
}

// setApps registers each app as the manifest of example/<name> on the main
// branch, so tests install from the source "example/<name>".
func (e *testEnv) setApps(apps ...App) {
	e.t.Helper()
	for _, app := range apps {
		e.setManifestAt("/example/"+app.Name+"/main/appimage.json", app)
	}
}

// setListing registers app as the short-name listing /listings/<name>.json.
func (e *testEnv) setListing(app App) {
	e.t.Helper()
	e.setManifestAt("/listings/"+app.Name+".json", app)
}

func (e *testEnv) emptyIndex() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.manifests = make(map[string][]byte)
}

func (e *testEnv) app(name, version, content string) App {
	fileName := name + "-" + version + ".AppImage"
	e.setFile(fileName, []byte(content))
	return App{
		Name:    name,
		Version: version,
		Releases: []Release{{
			Arch:   mustArch(e.t),
			URL:    e.fileURL(fileName),
			SHA256: sha256Hex([]byte(content)),
		}},
	}
}

func (e *testEnv) client(out *bytes.Buffer) *Client {
	return New(Options{
		ManifestBases: map[string]string{"github.com": e.srv.URL},
		ListingsBase:  e.srv.URL + "/listings/",
		HTTPClient:    e.srv.Client(),
		Out:           out,
	})
}

func mustArch(t *testing.T) string {
	t.Helper()
	arch, err := RuntimeArch()
	if err != nil {
		t.Skip(err)
	}
	return arch
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
