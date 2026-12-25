package store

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

	"github.com/besoeasy/AppImage/catalog"
)

type testEnv struct {
	t   *testing.T
	srv *httptest.Server

	mu    sync.Mutex
	infos map[string][]byte
	files map[string][]byte
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	e := &testEnv{
		t:     t,
		infos: make(map[string][]byte),
		files: make(map[string][]byte),
	}
	e.srv = httptest.NewTLSServer(http.HandlerFunc(e.handle))
	t.Cleanup(e.srv.Close)
	return e
}

func (e *testEnv) handle(w http.ResponseWriter, r *http.Request) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if strings.HasPrefix(r.URL.Path, "/apps/") && strings.HasSuffix(r.URL.Path, "/info.json") {
		name := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/apps/"), "/info.json")
		data, ok := e.infos[name]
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

func (e *testEnv) setApps(apps ...catalog.App) {
	e.t.Helper()
	for _, app := range apps {
		data, err := json.Marshal(app)
		if err != nil {
			e.t.Fatal(err)
		}
		e.mu.Lock()
		e.infos[app.Name] = data
		e.mu.Unlock()
	}
}

func (e *testEnv) emptyIndex() {
	e.setApps()
}

func (e *testEnv) app(name, version, content string) catalog.App {
	fileName := name + "-" + version + ".AppImage"
	e.setFile(fileName, []byte(content))
	return catalog.App{
		Name:    name,
		Repo:    "https://github.com/example/" + name,
		Version: version,
		Releases: []catalog.Release{{
			Arch:   mustArch(e.t),
			URL:    e.fileURL(fileName),
			SHA256: sha256Hex([]byte(content)),
		}},
	}
}

func (e *testEnv) client(out *bytes.Buffer) *Client {
	return New(Options{
		AppsURL:    e.srv.URL + "/apps",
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
