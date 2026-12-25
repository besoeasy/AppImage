package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/besoeasy/AppImage/internal/catalog"
)

func TestKeygenSignAndBuild(t *testing.T) {
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "keys", "signing.key")
	var out bytes.Buffer
	if err := run([]string{"keygen", "-out", keyPath}, &out); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("key mode = %o, want 600", info.Mode().Perm())
	}
	if err := run([]string{"keygen", "-out", keyPath}, &out); err == nil {
		t.Fatal("keygen overwrote an existing key")
	}

	out.Reset()
	if err := run([]string{"pubkey", "-key", keyPath}, &out); err != nil {
		t.Fatal(err)
	}
	pub, err := catalog.ParsePublic(strings.TrimSpace(out.String()))
	if err != nil {
		t.Fatal(err)
	}

	input := filepath.Join(dir, "manifest.json")
	if err := os.WriteFile(input, []byte(`{"hello":"world"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"sign", "-key", keyPath, "-in", input}, &out); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(input)
	sig, err := os.ReadFile(input + ".sig")
	if err != nil {
		t.Fatal(err)
	}
	if err := catalog.Verify(pub, data, string(sig)); err != nil {
		t.Fatalf("signature from CLI did not verify: %v", err)
	}

	appsDir := filepath.Join(dir, "apps")
	if err := os.MkdirAll(filepath.Join(appsDir, "demo"), 0o755); err != nil {
		t.Fatal(err)
	}
	infoJSON := `{"name":"demo","repo":"https://example.com/demo","releases":[{"version":"1.0.0","arch":"x86_64","url":"https://example.com/demo.AppImage","sha256":"` + strings.Repeat("a", 64) + `"}]}`
	if err := os.WriteFile(filepath.Join(appsDir, "demo", "info.json"), []byte(infoJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	indexPath := filepath.Join(dir, "dist", "index.json")
	if err := run([]string{"build", "-apps", appsDir, "-out", indexPath, "-key", keyPath}, &out); err != nil {
		t.Fatal(err)
	}
	indexData, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	indexSig, err := os.ReadFile(indexPath + ".sig")
	if err != nil {
		t.Fatal(err)
	}
	if err := catalog.Verify(pub, indexData, string(indexSig)); err != nil {
		t.Fatalf("index signature did not verify: %v", err)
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
