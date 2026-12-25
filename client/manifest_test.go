package client

import (
	"encoding/json"
	"strings"
	"testing"
)

func testApp(name, arch, version, digest string) App {
	return App{
		Name:    name,
		Repo:    "https://github.com/example/" + name,
		Version: version,
		Releases: []Release{{
			Arch:   arch,
			URL:    "https://github.com/example/" + name + "/releases/download/v" + version + "/" + name + "-" + arch + ".AppImage",
			SHA256: digest,
		}},
	}
}

func TestParseInfoRoundTrips(t *testing.T) {
	want := testApp("foo", "x86_64", "1.0.0", strings.Repeat("a", 64))
	data, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseInfo(data)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "" || got.Version != want.Version || len(got.Releases) != 1 || got.Releases[0].SHA256 != want.Releases[0].SHA256 {
		t.Fatalf("round trip mismatch: %+v (manifest must not carry a name)", got)
	}
}

func TestParseInfoRejectsInvalid(t *testing.T) {
	hash := strings.Repeat("b", 64)
	tests := []struct {
		name    string
		body    string
		wantErr string
	}{
		{
			name:    "name field rejected",
			body:    `{"name":"foo","repo":"https://example.com/r","version":"1","releases":[{"arch":"x86_64","url":"https://example.com/f.AppImage","sha256":"` + hash + `"}]}`,
			wantErr: "unknown field",
		},
		{
			name:    "unknown field",
			body:    `{"repo":"https://example.com/r","ref":"https://example.com/f.AppImage","version":"1","releases":[{"arch":"x86_64","url":"https://example.com/f.AppImage","sha256":"` + hash + `"}]}`,
			wantErr: "unknown field",
		},
		{
			name:    "http url",
			body:    `{"repo":"https://example.com/r","version":"1","releases":[{"arch":"x86_64","url":"http://example.com/f.AppImage","sha256":"` + hash + `"}]}`,
			wantErr: "must use https",
		},
		{
			name:    "bad hash",
			body:    `{"repo":"https://example.com/r","version":"1","releases":[{"arch":"x86_64","url":"https://example.com/f.AppImage","sha256":"abc"}]}`,
			wantErr: "sha256",
		},
		{
			name:    "duplicate arch",
			body:    `{"repo":"https://example.com/r","version":"1","releases":[{"arch":"x86_64","url":"https://example.com/f.AppImage","sha256":"` + hash + `"},{"arch":"x86_64","url":"https://example.com/g.AppImage","sha256":"` + hash + `"}]}`,
			wantErr: "more than one x86_64",
		},
		{
			name:    "unsupported arch",
			body:    `{"repo":"https://example.com/r","version":"1","releases":[{"arch":"riscv64","url":"https://example.com/f.AppImage","sha256":"` + hash + `"}]}`,
			wantErr: "unsupported architecture",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseInfo([]byte(tt.body))
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("ParseInfo() error = %v, want containing %q", err, tt.wantErr)
			}
		})
	}
}
