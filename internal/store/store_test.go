package store

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/besoeasy/AppImage/internal/catalog"
)

func TestInstallCreatesVerifiedFilesAndIsIdempotent(t *testing.T) {
	env := newTestEnv(t)
	app := env.app("demo", "1.0.0", "demo-appimage-v1")
	env.setIndex(catalog.Index{Schema: catalog.Schema, GeneratedAt: "2026-12-25T00:00:00Z", Apps: []catalog.App{app}})
	work := t.TempDir()
	var out bytes.Buffer
	c := env.client("1.0.0", &out, "")

	if err := c.Install(context.Background(), work, "demo"); err != nil {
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
	if meta.Schema != MetaSchema || meta.Name != "demo" || meta.Repo != app.Repo || meta.Version != "1.0.0" || meta.Arch != mustArch(t) || meta.SHA256 != app.Releases[0].SHA256 {
		t.Fatalf("unexpected meta: %+v", meta)
	}
	assertOnlyFiles(t, work, "demo.AppImage", "demo-meta.json")

	out.Reset()
	if err := c.Install(context.Background(), work, "demo"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "demo: up to date (1.0.0)") {
		t.Fatalf("second install output = %q", out.String())
	}
}

func TestInstallRefusesUnmanagedFile(t *testing.T) {
	env := newTestEnv(t)
	app := env.app("demo", "1.0.0", "new-content")
	env.setIndex(catalog.Index{Schema: catalog.Schema, GeneratedAt: "2026-12-25T00:00:00Z", Apps: []catalog.App{app}})
	work := t.TempDir()
	existing := filepath.Join(work, "demo.AppImage")
	if err := os.WriteFile(existing, []byte("my own build"), 0o755); err != nil {
		t.Fatal(err)
	}
	c := env.client("1.0.0", &bytes.Buffer{}, "")
	err := c.Install(context.Background(), work, "demo")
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
	env.setIndex(catalog.Index{Schema: catalog.Schema, GeneratedAt: "2026-12-25T00:00:00Z", Apps: []catalog.App{app}})
	work := t.TempDir()
	victim := filepath.Join(work, "victim")
	if err := os.WriteFile(victim, []byte("precious"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(victim, filepath.Join(work, "demo.AppImage")); err != nil {
		t.Fatal(err)
	}
	c := env.client("1.0.0", &bytes.Buffer{}, "")
	if err := c.Install(context.Background(), work, "demo"); err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Fatalf("Install() error = %v", err)
	}
	data, _ := os.ReadFile(victim)
	if string(data) != "precious" {
		t.Fatalf("symlink target was modified: %q", data)
	}
}

func TestInstallRejectsTamperedIndex(t *testing.T) {
	env := newTestEnv(t)
	app := env.app("demo", "1.0.0", "new-content")
	env.setIndex(catalog.Index{Schema: catalog.Schema, GeneratedAt: "2026-12-25T00:00:00Z", Apps: []catalog.App{app}})
	env.tamperIndexSignature()
	work := t.TempDir()
	c := env.client("1.0.0", &bytes.Buffer{}, "")
	err := c.Install(context.Background(), work, "demo")
	if err == nil || !strings.Contains(err.Error(), "signature verification failed") {
		t.Fatalf("Install() error = %v", err)
	}
	assertOnlyFiles(t, work)
}

func TestInstallRejectsChecksumMismatchAndCleansUp(t *testing.T) {
	env := newTestEnv(t)
	app := env.app("demo", "1.0.0", "served-content")
	app.Releases[0].SHA256 = strings.Repeat("0", 64)
	env.setIndex(catalog.Index{Schema: catalog.Schema, GeneratedAt: "2026-12-25T00:00:00Z", Apps: []catalog.App{app}})
	work := t.TempDir()
	c := env.client("1.0.0", &bytes.Buffer{}, "")
	err := c.Install(context.Background(), work, "demo")
	if err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("Install() error = %v", err)
	}
	assertOnlyFiles(t, work)
}

func TestInstallUnknownApp(t *testing.T) {
	env := newTestEnv(t)
	env.emptyIndex()
	work := t.TempDir()
	c := env.client("1.0.0", &bytes.Buffer{}, "")
	if err := c.Install(context.Background(), work, "missing"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("Install() error = %v", err)
	}
	if err := c.Install(context.Background(), work, "help"); err == nil || !strings.Contains(err.Error(), "invalid app name") {
		t.Fatalf("Install(help) error = %v", err)
	}
}

func TestInstallRestoresMissingManagedFile(t *testing.T) {
	env := newTestEnv(t)
	app := env.app("demo", "1.0.0", "demo-appimage")
	env.setIndex(catalog.Index{Schema: catalog.Schema, GeneratedAt: "2026-12-25T00:00:00Z", Apps: []catalog.App{app}})
	work := t.TempDir()
	c := env.client("1.0.0", &bytes.Buffer{}, "")
	if err := c.Install(context.Background(), work, "demo"); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(work, "demo.AppImage")); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	c = env.client("1.0.0", &out, "")
	if err := c.Install(context.Background(), work, "demo"); err != nil {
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
	if err := os.WriteFile(path, []byte(`{"schema":1,"name":"other"}`), 0o644); err != nil {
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

func TestInstallMissingArchitecture(t *testing.T) {
	env := newTestEnv(t)
	arch := mustArch(t)
	other := "aarch64"
	if arch == "aarch64" {
		other = "x86_64"
	}
	app := env.app("demo", "1.0.0", "content")
	app.Releases[0].Arch = other
	env.setIndex(catalog.Index{Schema: catalog.Schema, GeneratedAt: "2026-12-25T00:00:00Z", Apps: []catalog.App{app}})
	c := env.client("1.0.0", &bytes.Buffer{}, "")
	if err := c.Install(context.Background(), t.TempDir(), "demo"); err == nil || !strings.Contains(err.Error(), "no release for") {
		t.Fatalf("Install() error = %v", err)
	}
}
