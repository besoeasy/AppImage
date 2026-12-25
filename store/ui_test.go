package store

import (
	"bytes"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/besoeasy/AppImage/catalog"
)

func fancyUI(buf *bytes.Buffer) *ui {
	return &ui{w: buf, fancy: true, width: 80}
}

func TestPlainUIForNonTerminal(t *testing.T) {
	if u := newUI(&bytes.Buffer{}); u.fancy {
		t.Fatal("buffer output must not be fancy")
	}
	if u := newUI(io.Discard); u.fancy {
		t.Fatal("discard output must not be fancy")
	}
}

func TestFancyDownloadHeaderAndVerified(t *testing.T) {
	var buf bytes.Buffer
	u := fancyUI(&buf)
	app := catalog.App{
		Name:    "firefox",
		Repo:    "https://github.com/pkgforge-dev/Firefox-AppImage",
		Version: "162.0.2",
	}
	rel := catalog.Release{
		Arch:   "x86_64",
		URL:    "https://github.com/pkgforge-dev/Firefox-AppImage/releases/download/162.0.2/Firefox-162.0.2-anylinux-x86_64.AppImage",
		SHA256: strings.Repeat("ab", 32),
	}
	u.startDownload(app, rel)
	text := buf.String()
	for _, want := range []string{"firefox", "162.0.2", "x86_64", "Firefox-162.0.2-anylinux-x86_64.AppImage", "github.com"} {
		if !strings.Contains(text, want) {
			t.Fatalf("header missing %q:\n%q", want, text)
		}
	}
	buf.Reset()
	u.verified(rel.SHA256)
	if text := buf.String(); !strings.Contains(text, "✓") || !strings.Contains(text, rel.SHA256[:12]) {
		t.Fatalf("verified line = %q", text)
	}
	if strings.Contains(buf.String(), rel.SHA256) {
		t.Fatalf("verified line leaks full hash: %q", buf.String())
	}
}

func TestPlainStartDownloadLine(t *testing.T) {
	var buf bytes.Buffer
	u := &ui{w: &buf}
	u.startDownload(catalog.App{Name: "firefox", Version: "162.0.2"}, catalog.Release{Arch: "x86_64"})
	if got, want := buf.String(), "Downloading firefox 162.0.2...\n"; got != want {
		t.Fatalf("plain line = %q, want %q", got, want)
	}
}

func TestProgressReaderRendersPercent(t *testing.T) {
	var buf bytes.Buffer
	u := fancyUI(&buf)
	data := strings.Repeat("x", 4096)
	pr := &progressReader{r: strings.NewReader(data), total: int64(len(data)), ui: u, start: time.Now()}
	if _, err := io.Copy(io.Discard, pr); err != nil {
		t.Fatal(err)
	}
	text := buf.String()
	if !strings.Contains(text, "100%") || !strings.Contains(text, "█") {
		t.Fatalf("progress output = %q", text)
	}
}

func TestFormatBytes(t *testing.T) {
	cases := map[int64]string{
		512:             "512 B",
		1536:            "1.5 KiB",
		5 * 1024 * 1024: "5.0 MiB",
		2 << 30:         "2.00 GiB",
	}
	for in, want := range cases {
		if got := formatBytes(in); got != want {
			t.Errorf("formatBytes(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestFitTruncates(t *testing.T) {
	if got := fit("short", 80); got != "short" {
		t.Fatalf("fit(short) = %q", got)
	}
	if got := fit(strings.Repeat("a", 100), 10); len([]rune(got)) != 10 || !strings.HasSuffix(got, "…") {
		t.Fatalf("fit(long) = %q", got)
	}
}
