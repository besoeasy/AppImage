package store

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/besoeasy/AppImage/internal/catalog"
)

func indexWith(updatedAt string, apps ...catalog.App) catalog.Index {
	return catalog.Index{Schema: catalog.Schema, GeneratedAt: updatedAt, Apps: apps}
}

func TestUpdateConvergesAppsToCatalog(t *testing.T) {
	env := newTestEnv(t)
	work := t.TempDir()
	env.setIndex(indexWith("2026-12-25T00:00:00Z", env.app("demo", "1.0.0", "demo-v1")))
	if err := env.client(&bytes.Buffer{}).Install(context.Background(), work, "demo"); err != nil {
		t.Fatal(err)
	}

	env.setIndex(indexWith("2026-12-26T00:00:00Z", env.app("demo", "2.0.0", "demo-v2")))
	var out bytes.Buffer
	if err := env.client(&out).Update(context.Background(), work); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	for _, want := range []string{"demo: updated 1.0.0 -> 2.0.0", "1 updated, 0 up to date, 0 failed"} {
		if !strings.Contains(text, want) {
			t.Fatalf("output missing %q:\n%s", want, text)
		}
	}
	data, _ := os.ReadFile(filepath.Join(work, "demo.AppImage"))
	if string(data) != "demo-v2" {
		t.Fatalf("app contents = %q", data)
	}
	meta, err := readMeta(filepath.Join(work, "demo-meta.json"), "demo")
	if err != nil {
		t.Fatal(err)
	}
	if meta.Version != "2.0.0" || meta.SHA256 != sha256Hex([]byte("demo-v2")) {
		t.Fatalf("meta not updated: %+v", meta)
	}

	out.Reset()
	if err := env.client(&out).Update(context.Background(), work); err != nil {
		t.Fatal(err)
	}
	text = out.String()
	for _, want := range []string{"demo: up to date (2.0.0)", "0 updated, 1 up to date, 0 failed"} {
		if !strings.Contains(text, want) {
			t.Fatalf("second update output missing %q:\n%s", want, text)
		}
	}
	assertOnlyFiles(t, work, "demo-meta.json", "demo.AppImage")
}

func TestUpdateSkipsLocallyModifiedApp(t *testing.T) {
	env := newTestEnv(t)
	work := t.TempDir()
	env.setIndex(indexWith("2026-12-25T00:00:00Z", env.app("demo", "1.0.0", "demo-v1")))
	if err := env.client(&bytes.Buffer{}).Install(context.Background(), work, "demo"); err != nil {
		t.Fatal(err)
	}
	appPath := filepath.Join(work, "demo.AppImage")
	if err := os.WriteFile(appPath, []byte("my local changes"), 0o755); err != nil {
		t.Fatal(err)
	}
	env.setIndex(indexWith("2026-12-26T00:00:00Z", env.app("demo", "2.0.0", "demo-v2")))
	var out bytes.Buffer
	err := env.client(&out).Update(context.Background(), work)
	if err == nil {
		t.Fatal("Update() succeeded for locally modified app")
	}
	if !strings.Contains(out.String(), "modified since installation") {
		t.Fatalf("output = %q", out.String())
	}
	data, _ := os.ReadFile(appPath)
	if string(data) != "my local changes" {
		t.Fatalf("modified app was overwritten: %q", data)
	}
	meta, _ := readMeta(filepath.Join(work, "demo-meta.json"), "demo")
	if meta.Version != "1.0.0" {
		t.Fatalf("meta changed for skipped app: %+v", meta)
	}
}

func TestUpdateKeepsOldVersionOnChecksumFailure(t *testing.T) {
	env := newTestEnv(t)
	work := t.TempDir()
	env.setIndex(indexWith("2026-12-25T00:00:00Z", env.app("demo", "1.0.0", "demo-v1")))
	if err := env.client(&bytes.Buffer{}).Install(context.Background(), work, "demo"); err != nil {
		t.Fatal(err)
	}
	bad := env.app("demo", "2.0.0", "demo-v2")
	bad.Releases[0].SHA256 = strings.Repeat("1", 64)
	env.setIndex(indexWith("2026-12-26T00:00:00Z", bad))
	var out bytes.Buffer
	err := env.client(&out).Update(context.Background(), work)
	if err == nil {
		t.Fatal("Update() succeeded despite bad checksum")
	}
	if !strings.Contains(out.String(), "checksum mismatch") || !strings.Contains(out.String(), "0 updated, 0 up to date, 1 failed") {
		t.Fatalf("output = %q", out.String())
	}
	data, _ := os.ReadFile(filepath.Join(work, "demo.AppImage"))
	if string(data) != "demo-v1" {
		t.Fatalf("old app was replaced: %q", data)
	}
	meta, _ := readMeta(filepath.Join(work, "demo-meta.json"), "demo")
	if meta.Version != "1.0.0" {
		t.Fatalf("meta changed after failure: %+v", meta)
	}
	assertOnlyFiles(t, work, "demo-meta.json", "demo.AppImage")
}

func TestUpdateRefusesRepoSwitch(t *testing.T) {
	env := newTestEnv(t)
	work := t.TempDir()
	env.setIndex(indexWith("2026-12-25T00:00:00Z", env.app("demo", "1.0.0", "demo-v1")))
	if err := env.client(&bytes.Buffer{}).Install(context.Background(), work, "demo"); err != nil {
		t.Fatal(err)
	}
	moved := env.app("demo", "2.0.0", "demo-v2")
	moved.Repo = "https://github.com/someone-else/demo"
	env.setIndex(indexWith("2026-12-26T00:00:00Z", moved))
	var out bytes.Buffer
	if err := env.client(&out).Update(context.Background(), work); err == nil {
		t.Fatal("Update() switched repos")
	}
	if !strings.Contains(out.String(), "refusing to switch projects") {
		t.Fatalf("output = %q", out.String())
	}
	data, _ := os.ReadFile(filepath.Join(work, "demo.AppImage"))
	if string(data) != "demo-v1" {
		t.Fatalf("app was replaced across repos: %q", data)
	}
}

func TestUpdateRecoversStaleMetadata(t *testing.T) {
	env := newTestEnv(t)
	work := t.TempDir()
	env.setIndex(indexWith("2026-12-25T00:00:00Z", env.app("demo", "1.0.0", "demo-v1")))
	if err := env.client(&bytes.Buffer{}).Install(context.Background(), work, "demo"); err != nil {
		t.Fatal(err)
	}
	// Simulate a crash after replacing the AppImage but before updating meta.
	if err := os.WriteFile(filepath.Join(work, "demo.AppImage"), []byte("demo-v2"), 0o755); err != nil {
		t.Fatal(err)
	}
	env.setIndex(indexWith("2026-12-26T00:00:00Z", env.app("demo", "2.0.0", "demo-v2")))
	var out bytes.Buffer
	if err := env.client(&out).Update(context.Background(), work); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "demo: up to date (2.0.0)") {
		t.Fatalf("output = %q", out.String())
	}
	meta, _ := readMeta(filepath.Join(work, "demo-meta.json"), "demo")
	if meta.Version != "2.0.0" || meta.SHA256 != sha256Hex([]byte("demo-v2")) {
		t.Fatalf("meta not recovered: %+v", meta)
	}
}

func TestUpdateBrokenMetaDoesNotStopOthers(t *testing.T) {
	env := newTestEnv(t)
	work := t.TempDir()
	env.setIndex(indexWith("2026-12-25T00:00:00Z", env.app("good", "1.0.0", "good-v1"), env.app("broken", "1.0.0", "broken-v1")))
	client := env.client(&bytes.Buffer{})
	if err := client.Install(context.Background(), work, "good"); err != nil {
		t.Fatal(err)
	}
	if err := client.Install(context.Background(), work, "broken"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "broken-meta.json"), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	env.setIndex(indexWith("2026-12-26T00:00:00Z", env.app("good", "2.0.0", "good-v2"), env.app("broken", "2.0.0", "broken-v2")))
	var out bytes.Buffer
	err := env.client(&out).Update(context.Background(), work)
	if err == nil {
		t.Fatal("Update() succeeded with broken meta")
	}
	text := out.String()
	if !strings.Contains(text, "broken: error") || !strings.Contains(text, "1 updated, 0 up to date, 1 failed") {
		t.Fatalf("output = %q", text)
	}
	data, _ := os.ReadFile(filepath.Join(work, "good.AppImage"))
	if string(data) != "good-v2" {
		t.Fatalf("good app was not updated: %q", data)
	}
}

func TestUpdateNoApps(t *testing.T) {
	env := newTestEnv(t)
	work := t.TempDir()
	var out bytes.Buffer
	if err := env.client(&out).Update(context.Background(), work); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "No apps found") {
		t.Fatalf("output = %q", out.String())
	}
}
