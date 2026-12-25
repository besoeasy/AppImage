package catalog

import (
	"crypto/ed25519"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testApp(name, arch, version, digest string) App {
	return App{
		Name: name,
		Repo: "https://github.com/example/" + name,
		Releases: []Release{{
			Version: version,
			Arch:    arch,
			URL:     "https://github.com/example/" + name + "/releases/download/v" + version + "/" + name + "-" + arch + ".AppImage",
			SHA256:  digest,
		}},
	}
}

func writeInfo(t *testing.T, appsDir, dirName, body string) {
	t.Helper()
	dir := filepath.Join(appsDir, dirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "info.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestBuildSortsAndRoundTrips(t *testing.T) {
	appsDir := t.TempDir()
	hash := strings.Repeat("a", 64)
	writeInfo(t, appsDir, "zeta", `{"name":"zeta","repo":"https://github.com/example/zeta","releases":[{"version":"1.0.0","arch":"x86_64","url":"https://example.com/z.AppImage","sha256":"`+hash+`"}]}`)
	writeInfo(t, appsDir, "alpha", `{"name":"alpha","repo":"https://github.com/example/alpha","releases":[{"version":"2.0.0","arch":"aarch64","url":"https://example.com/a.AppImage","sha256":"`+hash+`"}]}`)
	if err := os.WriteFile(filepath.Join(appsDir, "README.md"), []byte("ignore me"), 0o644); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	idx, err := Build(appsDir, now)
	if err != nil {
		t.Fatal(err)
	}
	if idx.GeneratedAt != "2026-12-25T10:00:00Z" {
		t.Fatalf("generated_at = %q", idx.GeneratedAt)
	}
	if len(idx.Apps) != 2 || idx.Apps[0].Name != "alpha" || idx.Apps[1].Name != "zeta" {
		t.Fatalf("apps not sorted: %+v", idx.Apps)
	}
	data, err := MarshalIndex(idx)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseIndex(data)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Apps[0].Name != "alpha" || parsed.Apps[1].Name != "zeta" {
		t.Fatalf("round trip mismatch: %+v", parsed.Apps)
	}
}

func TestBuildRejectsInvalidCatalog(t *testing.T) {
	hash := strings.Repeat("b", 64)
	tests := []struct {
		name    string
		dir     string
		body    string
		wantErr string
	}{
		{
			name:    "reserved name",
			dir:     "update",
			body:    `{"name":"update","repo":"https://example.com/r","releases":[]}`,
			wantErr: "invalid or reserved app directory",
		},
		{
			name:    "name mismatch",
			dir:     "foo",
			body:    `{"name":"bar","repo":"https://example.com/r","releases":[{"version":"1","arch":"x86_64","url":"https://example.com/f.AppImage","sha256":"` + hash + `"}]}`,
			wantErr: "does not match directory",
		},
		{
			name:    "unknown field",
			dir:     "foo",
			body:    `{"name":"foo","repo":"https://example.com/r","ref":"https://example.com/f.AppImage","releases":[{"version":"1","arch":"x86_64","url":"https://example.com/f.AppImage","sha256":"` + hash + `"}]}`,
			wantErr: "unknown field",
		},
		{
			name:    "http url",
			dir:     "foo",
			body:    `{"name":"foo","repo":"https://example.com/r","releases":[{"version":"1","arch":"x86_64","url":"http://example.com/f.AppImage","sha256":"` + hash + `"}]}`,
			wantErr: "must use https",
		},
		{
			name:    "bad hash",
			dir:     "foo",
			body:    `{"name":"foo","repo":"https://example.com/r","releases":[{"version":"1","arch":"x86_64","url":"https://example.com/f.AppImage","sha256":"abc"}]}`,
			wantErr: "sha256",
		},
		{
			name:    "duplicate arch",
			dir:     "foo",
			body:    `{"name":"foo","repo":"https://example.com/r","releases":[{"version":"1","arch":"x86_64","url":"https://example.com/f.AppImage","sha256":"` + hash + `"},{"version":"2","arch":"x86_64","url":"https://example.com/g.AppImage","sha256":"` + hash + `"}]}`,
			wantErr: "more than one x86_64",
		},
		{
			name:    "unsupported arch",
			dir:     "foo",
			body:    `{"name":"foo","repo":"https://example.com/r","releases":[{"version":"1","arch":"riscv64","url":"https://example.com/f.AppImage","sha256":"` + hash + `"}]}`,
			wantErr: "unsupported architecture",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			appsDir := t.TempDir()
			writeInfo(t, appsDir, tt.dir, tt.body)
			_, err := Build(appsDir, time.Now())
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("Build() error = %v, want containing %q", err, tt.wantErr)
			}
		})
	}
}

func TestValidateIndexRejectsSchemaAndDuplicates(t *testing.T) {
	hash := strings.Repeat("c", 64)
	app := testApp("foo", "x86_64", "1.0.0", hash)
	valid := Index{Schema: Schema, GeneratedAt: "2026-12-25T00:00:00Z", Apps: []App{app}}
	if err := ValidateIndex(valid); err != nil {
		t.Fatalf("valid index rejected: %v", err)
	}
	bad := valid
	bad.Schema = 2
	if err := ValidateIndex(bad); err == nil {
		t.Fatal("unsupported schema accepted")
	}
	dup := valid
	dup.Apps = []App{app, app}
	if err := ValidateIndex(dup); err == nil {
		t.Fatal("duplicate app accepted")
	}
}

func TestSignAndVerify(t *testing.T) {
	pub, seed, err := GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	priv, err := ParsePrivate(EncodePrivate(seed))
	if err != nil {
		t.Fatal(err)
	}
	parsedPub, err := ParsePublic(EncodePublic(pub))
	if err != nil {
		t.Fatal(err)
	}
	data := []byte("signed catalog bytes")
	sig := Sign(priv, data)
	if err := Verify(parsedPub, data, sig); err != nil {
		t.Fatalf("Verify() = %v", err)
	}
	if err := Verify(parsedPub, []byte("tampered"), sig); err == nil {
		t.Fatal("tampered data verified")
	}
	otherPub, _, _ := GenerateKey()
	if err := Verify(otherPub, data, sig); err == nil {
		t.Fatal("signature verified with wrong key")
	}
	if err := Verify(parsedPub, data, base64.StdEncoding.EncodeToString([]byte("short"))); err == nil {
		t.Fatal("short signature accepted")
	}
	if _, err := ParsePrivate("not base64!"); err == nil {
		t.Fatal("invalid private key accepted")
	}
	if _, err := ParsePublic("AAAA"); err == nil {
		t.Fatal("short public key accepted")
	}
	var _ ed25519.PublicKey = parsedPub
}
