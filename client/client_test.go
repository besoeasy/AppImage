package client

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func TestInstallCreatesVerifiedFilesAndIsIdempotent(t *testing.T) {
	env := newTestEnv(t)
	app := env.app("demo", "1.0.0", "demo-appimage-v1")
	env.setApps(app)
	work := t.TempDir()
	var out bytes.Buffer
	c := env.client(&out)

	if err := c.Install(context.Background(), work, "example/demo"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "demo: installed 1.0.0") {
		t.Fatalf("output = %q", out.String())
	}
	appPath := filepath.Join(work, "demo.AppImage")
	data, err := os.ReadFile(appPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "demo-appimage-v1" {
		t.Fatalf("app contents = %q", data)
	}
	info, err := os.Stat(appPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o755 {
		t.Fatalf("app mode = %o, want 755", info.Mode().Perm())
	}
	meta, err := readMeta(filepath.Join(work, "demo-meta.json"), "demo")
	if err != nil {
		t.Fatal(err)
	}
	if meta.Name != "demo" || meta.Repo != "https://github.com/example/demo" || meta.Version != "1.0.0" || meta.Arch != mustArch(t) || meta.SHA256 != app.Releases[0].SHA256 {
		t.Fatalf("unexpected meta: %+v", meta)
	}
	if !strings.HasSuffix(meta.Source, "/example/demo/main/appimage.json") {
		t.Fatalf("meta source = %q, want the resolved manifest URL", meta.Source)
	}
	assertOnlyFiles(t, work, "demo.AppImage", "demo-meta.json")

	out.Reset()
	if err := c.Install(context.Background(), work, "example/demo"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "demo: up to date (1.0.0)") {
		t.Fatalf("second install output = %q", out.String())
	}
}

func TestInstallRefusesUnmanagedFile(t *testing.T) {
	env := newTestEnv(t)
	app := env.app("demo", "1.0.0", "new-content")
	env.setApps(app)
	work := t.TempDir()
	existing := filepath.Join(work, "demo.AppImage")
	if err := os.WriteFile(existing, []byte("my own build"), 0o755); err != nil {
		t.Fatal(err)
	}
	c := env.client(&bytes.Buffer{})
	err := c.Install(context.Background(), work, "example/demo")
	if err == nil || !strings.Contains(err.Error(), "not managed by appimage") {
		t.Fatalf("Install() error = %v", err)
	}
	data, _ := os.ReadFile(existing)
	if string(data) != "my own build" {
		t.Fatalf("existing file was overwritten: %q", data)
	}
	assertOnlyFiles(t, work, "demo.AppImage")
}

func TestInstallRejectsSymlinkedTarget(t *testing.T) {
	env := newTestEnv(t)
	app := env.app("demo", "1.0.0", "new-content")
	env.setApps(app)
	work := t.TempDir()
	victim := filepath.Join(work, "victim")
	if err := os.WriteFile(victim, []byte("precious"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(victim, filepath.Join(work, "demo.AppImage")); err != nil {
		t.Fatal(err)
	}
	c := env.client(&bytes.Buffer{})
	if err := c.Install(context.Background(), work, "example/demo"); err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Fatalf("Install() error = %v", err)
	}
	data, _ := os.ReadFile(victim)
	if string(data) != "precious" {
		t.Fatalf("symlink target was modified: %q", data)
	}
}

func TestInstallRejectsChecksumMismatchAndCleansUp(t *testing.T) {
	env := newTestEnv(t)
	app := env.app("demo", "1.0.0", "served-content")
	app.Releases[0].SHA256 = strings.Repeat("0", 64)
	env.setApps(app)
	work := t.TempDir()
	c := env.client(&bytes.Buffer{})
	err := c.Install(context.Background(), work, "example/demo")
	if err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("Install() error = %v", err)
	}
	assertOnlyFiles(t, work)
}

func TestInstallUnknownApp(t *testing.T) {
	env := newTestEnv(t)
	env.emptyIndex()
	work := t.TempDir()
	c := env.client(&bytes.Buffer{})
	if err := c.Install(context.Background(), work, "example/missing"); err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("Install() error = %v", err)
	}
	if err := c.Install(context.Background(), work, "missing"); err == nil || !strings.Contains(err.Error(), "no listing found") {
		t.Fatalf("Install(missing listing) error = %v", err)
	}
	if err := c.Install(context.Background(), work, "help"); err == nil || !strings.Contains(err.Error(), "invalid source") {
		t.Fatalf("Install(help) error = %v", err)
	}
}

func TestInstallShortNameFromListing(t *testing.T) {
	env := newTestEnv(t)
	env.setListing(env.app("opencode", "1.0.0", "opencode-v1"))
	work := t.TempDir()
	var out bytes.Buffer
	c := env.client(&out)
	if err := c.Install(context.Background(), work, "opencode"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "opencode: installed 1.0.0") {
		t.Fatalf("output = %q", out.String())
	}
	assertOnlyFiles(t, work, "opencode.AppImage", "opencode-meta.json")
	meta, err := readMeta(filepath.Join(work, "opencode-meta.json"), "opencode")
	if err != nil {
		t.Fatal(err)
	}
	if meta.Source != env.srv.URL+"/listings/opencode.json" || meta.Repo != RepositoryURL {
		t.Fatalf("unexpected meta: %+v", meta)
	}

	// Updates keep following the listing URL recorded at install time.
	env.setListing(env.app("opencode", "1.1.0", "opencode-v2"))
	out.Reset()
	if err := env.client(&out).Update(context.Background(), work); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "opencode: updated 1.0.0 -> 1.1.0") {
		t.Fatalf("update output = %q", out.String())
	}
	meta, err = readMeta(filepath.Join(work, "opencode-meta.json"), "opencode")
	if err != nil {
		t.Fatal(err)
	}
	if meta.Version != "1.1.0" {
		t.Fatalf("meta not updated: %+v", meta)
	}
}

func TestInstallFallsBackToMasterBranch(t *testing.T) {
	env := newTestEnv(t)
	app := env.app("demo", "1.0.0", "demo-content")
	env.setManifestAt("/example/demo/master/appimage.json", app)
	work := t.TempDir()
	if err := env.client(&bytes.Buffer{}).Install(context.Background(), work, "example/demo"); err != nil {
		t.Fatal(err)
	}
	meta, err := readMeta(filepath.Join(work, "demo-meta.json"), "demo")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(meta.Source, "/example/demo/master/appimage.json") {
		t.Fatalf("meta source = %q, want the master manifest URL", meta.Source)
	}
}

func TestInstallRefusesSourceSwitch(t *testing.T) {
	env := newTestEnv(t)
	app := env.app("demo", "1.0.0", "demo-v1")
	env.setApps(app)
	work := t.TempDir()
	c := env.client(&bytes.Buffer{})
	if err := c.Install(context.Background(), work, "example/demo"); err != nil {
		t.Fatal(err)
	}
	env.setManifestAt("/other/demo/main/appimage.json", env.app("demo", "2.0.0", "demo-v2"))
	// Naming the taken app explicitly still hits the source-switch guard;
	// without the explicit name the client auto-avoids the conflict (see
	// TestInstallAvoidsNameConflictAutomatically).
	err := c.Install(context.Background(), work, "demo=other/demo")
	if err == nil || !strings.Contains(err.Error(), "refusing to switch sources") {
		t.Fatalf("Install() error = %v", err)
	}
	data, _ := os.ReadFile(filepath.Join(work, "demo.AppImage"))
	if string(data) != "demo-v1" {
		t.Fatalf("app was replaced across sources: %q", data)
	}
}

func TestInstallRestoresMissingManagedFile(t *testing.T) {
	env := newTestEnv(t)
	app := env.app("demo", "1.0.0", "demo-appimage")
	env.setApps(app)
	work := t.TempDir()
	c := env.client(&bytes.Buffer{})
	if err := c.Install(context.Background(), work, "example/demo"); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(work, "demo.AppImage")); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	c = env.client(&out)
	if err := c.Install(context.Background(), work, "example/demo"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "missing file restored") {
		t.Fatalf("output = %q", out.String())
	}
	if _, err := os.Stat(filepath.Join(work, "demo.AppImage")); err != nil {
		t.Fatal(err)
	}
}

func TestReadMetaRejectsInvalid(t *testing.T) {
	work := t.TempDir()
	path := filepath.Join(work, "demo-meta.json")
	if err := os.WriteFile(path, []byte(`{"name":"other"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := readMeta(path, "demo"); err == nil {
		t.Fatal("mismatched metadata name accepted")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(work, "nowhere"), path); err != nil {
		t.Fatal(err)
	}
	if _, err := readMeta(path, "demo"); err == nil {
		t.Fatal("symlinked metadata accepted")
	}
}

func assertOnlyFiles(t *testing.T, dir string, want ...string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, entry := range entries {
		got = append(got, entry.Name())
	}
	sort.Strings(want)
	if len(got) != len(want) {
		t.Fatalf("files in %s = %v, want %v", dir, got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("files in %s = %v, want %v", dir, got, want)
		}
	}
}

func TestInstallExplicitName(t *testing.T) {
	env := newTestEnv(t)
	env.setApps(env.app("demo", "1.0.0", "demo-content"))
	work := t.TempDir()
	var out bytes.Buffer
	if err := env.client(&out).Install(context.Background(), work, "custom=example/demo"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "custom: installed 1.0.0") {
		t.Fatalf("output = %q", out.String())
	}
	meta, err := readMeta(filepath.Join(work, "custom-meta.json"), "custom")
	if err != nil {
		t.Fatal(err)
	}
	if meta.Name != "custom" {
		t.Fatalf("meta name = %q, want custom", meta.Name)
	}
	assertOnlyFiles(t, work, "custom.AppImage", "custom-meta.json")
}

func TestInstallInvalidExplicitName(t *testing.T) {
	env := newTestEnv(t)
	c := env.client(&bytes.Buffer{})
	if err := c.Install(context.Background(), t.TempDir(), "Bad_Name=example/demo"); err == nil || !strings.Contains(err.Error(), "invalid app name") {
		t.Fatalf("Install() error = %v, want invalid app name", err)
	}
}

func TestInstallPrompterSelectsName(t *testing.T) {
	env := newTestEnv(t)
	env.setApps(env.app("demo", "1.0.0", "demo-content"))
	work := t.TempDir()
	var out bytes.Buffer
	c := env.client(&out)
	c.opts.Prompter = func(suggested string) (string, error) {
		if suggested != "demo" {
			t.Fatalf("suggested = %q, want demo", suggested)
		}
		return "chosen", nil
	}
	if err := c.Install(context.Background(), work, "example/demo"); err != nil {
		t.Fatal(err)
	}
	assertOnlyFiles(t, work, "chosen.AppImage", "chosen-meta.json")
}

func TestInstallAvoidsNameConflictAutomatically(t *testing.T) {
	env := newTestEnv(t)
	env.setApps(env.app("demo", "1.0.0", "demo-v1"))
	work := t.TempDir()
	c := env.client(&bytes.Buffer{})
	if err := c.Install(context.Background(), work, "example/demo"); err != nil {
		t.Fatal(err)
	}
	// A different source publishing the same repository name must not
	// collide with the first install; it gets the owner-qualified name.
	env.setManifestAt("/other/demo/main/appimage.json", env.app("demo", "2.0.0", "demo-v2"))
	if err := c.Install(context.Background(), work, "other/demo"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(work, "other-demo.AppImage"))
	if err != nil || string(data) != "demo-v2" {
		t.Fatalf("other-demo.AppImage = %q, err = %v", data, err)
	}
	data, _ = os.ReadFile(filepath.Join(work, "demo.AppImage"))
	if string(data) != "demo-v1" {
		t.Fatalf("demo.AppImage was overwritten: %q", data)
	}
}

func TestInstallDirectURLDerivesName(t *testing.T) {
	env := newTestEnv(t)
	env.setManifestAt("/example/demo/appimage.json", env.app("demo", "1.0.0", "demo-content"))
	work := t.TempDir()
	if err := env.client(&bytes.Buffer{}).Install(context.Background(), work, env.srv.URL+"/example/demo/appimage.json"); err != nil {
		t.Fatal(err)
	}
	assertOnlyFiles(t, work, "demo.AppImage", "demo-meta.json")
}

func TestInstallMissingArchitecture(t *testing.T) {
	env := newTestEnv(t)
	arch := mustArch(t)
	other := "aarch64"
	if arch == "aarch64" {
		other = "x86_64"
	}
	app := env.app("demo", "1.0.0", "content")
	app.Releases[0].Arch = other
	env.setApps(app)
	c := env.client(&bytes.Buffer{})
	if err := c.Install(context.Background(), t.TempDir(), "example/demo"); err == nil || !strings.Contains(err.Error(), "no release for") {
		t.Fatalf("Install() error = %v", err)
	}
}
