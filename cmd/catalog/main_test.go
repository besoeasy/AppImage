package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/besoeasy/AppImage/catalog"
)

func TestBuild(t *testing.T) {
	dir := t.TempDir()
	appsDir := filepath.Join(dir, "apps")
	if err := os.MkdirAll(filepath.Join(appsDir, "demo"), 0o755); err != nil {
		t.Fatal(err)
	}
	infoJSON := `{"name":"demo","repo":"https://example.com/demo","releases":[{"version":"1.0.0","arch":"x86_64","url":"https://example.com/demo.AppImage","sha256":"` + strings.Repeat("a", 64) + `"}]}`
	if err := os.WriteFile(filepath.Join(appsDir, "demo", "info.json"), []byte(infoJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	indexPath := filepath.Join(dir, "dist", "index.json")
	var out bytes.Buffer
	if err := run([]string{"build", "-apps", appsDir, "-out", indexPath}, &out); err != nil {
		t.Fatal(err)
	}
	indexData, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(indexPath + ".sig"); !os.IsNotExist(err) {
		t.Fatalf("unexpected signature file: %v", err)
	}
	idx, err := catalog.ParseIndex(indexData)
	if err != nil {
		t.Fatal(err)
	}
	if len(idx.Apps) != 1 || idx.Apps[0].Name != "demo" {
		t.Fatalf("unexpected index: %+v", idx)
	}
}

func TestUnknownCommand(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"bogus"}, &out); err == nil || !strings.Contains(err.Error(), "unknown command") {
		t.Fatalf("run(bogus) error = %v", err)
	}
	if err := run([]string{"help"}, &out); err != nil {
		t.Fatalf("help error = %v", err)
	}
	if !strings.Contains(out.String(), "catalog build") {
		t.Fatalf("help output = %q", out.String())
	}
}
