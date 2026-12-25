package store

import (
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/besoeasy/AppImage/catalog"
)

// ui renders install progress. On a terminal it draws a single live
// progress line with ANSI styling; when piped (or NO_COLOR is set) it
// falls back to plain lines so captured output stays script-friendly.
type ui struct {
	w     io.Writer
	fancy bool
	width int
}

func newUI(w io.Writer) *ui {
	fancy := isTerminal(w) && os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb"
	width := 80
	if f, ok := w.(*os.File); ok {
		if tw := termWidth(f); tw > 0 {
			width = tw
		}
	}
	if width < 40 {
		width = 40
	}
	return &ui{w: w, fancy: fancy, width: width}
}

func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func termWidth(f *os.File) int {
	var ws struct {
		rows, cols, x, y uint16
	}
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), uintptr(syscall.TIOCGWINSZ), uintptr(unsafe.Pointer(&ws)))
	if errno != 0 {
		return 0
	}
	return int(ws.cols)
}

// startDownload announces a download. Plain mode keeps the historical
// one-line message; fancy mode prints a small header block.
func (u *ui) startDownload(app catalog.App, rel catalog.Release) {
	if !u.fancy {
		fmt.Fprintf(u.w, "Downloading %s %s...\n", app.Name, app.Version)
		return
	}
	source := rel.URL
	host := ""
	if parsed, err := url.Parse(rel.URL); err == nil {
		host = parsed.Host
		source = filepath.Base(parsed.Path)
		if host != "" {
			source += " · " + host
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "\n\x1b[1m%s\x1b[0m \x1b[2m%s · %s\x1b[0m\n", app.Name, app.Version, rel.Arch)
	fmt.Fprintf(&b, "  \x1b[2mrepo\x1b[0m    %s\n", fit(app.Repo, u.width-10))
	if app.Source != "" {
		fmt.Fprintf(&b, "  \x1b[2mmanifest\x1b[0m %s\n", fit(app.Source, u.width-14))
	}
	fmt.Fprintf(&b, "  \x1b[2msource\x1b[0m  %s\n", fit(source, u.width-10))
	io.WriteString(u.w, b.String())
}

// progress renders one live line: bar, percent (when total is known),
// byte counts and throughput. It overwrites itself with \r.
func (u *ui) progress(n, total int64, speed float64, spinner int) {
	if !u.fancy {
		return
	}
	var suffix string
	if total > 0 {
		pct := int(n * 100 / total)
		suffix = fmt.Sprintf("  %3d%%  %s / %s  %s/s", pct, formatBytes(n), formatBytes(total), formatBytes(int64(speed)))
	} else {
		frames := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
		suffix = fmt.Sprintf("  %s  %s  %s/s", frames[spinner%len(frames)], formatBytes(n), formatBytes(int64(speed)))
	}
	barWidth := u.width - len(suffix) - 2
	if barWidth < 10 {
		barWidth = 10
	}
	filled := 0
	if total > 0 {
		filled = int(int64(barWidth) * n / total)
		if filled > barWidth {
			filled = barWidth
		}
	}
	bar := "\x1b[36m" + strings.Repeat("█", filled) + "\x1b[2m" + strings.Repeat("░", barWidth-filled) + "\x1b[0m"
	fmt.Fprintf(u.w, "\r  %s%s\x1b[K", bar, suffix)
}

// verified replaces the progress line with the checksum confirmation.
func (u *ui) verified(sha string) {
	if !u.fancy {
		return
	}
	short := sha
	if len(sha) > 16 {
		short = sha[:12] + "…"
	}
	fmt.Fprintf(u.w, "\r\x1b[K  \x1b[32m✓\x1b[0m SHA-256 verified  \x1b[2m%s\x1b[0m\n", short)
}

// clearProgress erases the live line so a following error prints cleanly.
func (u *ui) clearProgress() {
	if u.fancy {
		io.WriteString(u.w, "\r\x1b[K")
	}
}

func formatBytes(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KiB", float64(n)/1024)
	case n < 1024*1024*1024:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1024*1024))
	default:
		return fmt.Sprintf("%.2f GiB", float64(n)/(1024*1024*1024))
	}
}

// fit truncates s to at most max runes, ending with an ellipsis.
func fit(s string, max int) string {
	if max < 4 {
		max = 4
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max-1]) + "…"
}

// progressReader reports download progress to ui, throttled to 10 Hz,
// with throughput measured over a trailing half-second window.
type progressReader struct {
	r       io.Reader
	total   int64
	n       int64
	ui      *ui
	start   time.Time
	winFrom int64
	winAt   time.Time
	last    time.Time
}

func (p *progressReader) Read(buf []byte) (int, error) {
	n, err := p.r.Read(buf)
	if n > 0 {
		p.n += int64(n)
		now := time.Now()
		if p.winAt.IsZero() {
			p.winAt = now
			p.winFrom = p.n
		}
		if now.Sub(p.winAt) >= 500*time.Millisecond {
			speed := float64(p.n-p.winFrom) / now.Sub(p.winAt).Seconds()
			p.winFrom = p.n
			p.winAt = now
			p.last = now
			p.ui.progress(p.n, p.total, speed, int(now.Sub(p.start)/(100*time.Millisecond)))
		} else if p.last.IsZero() && now.Sub(p.start) >= 100*time.Millisecond {
			speed := float64(p.n) / now.Sub(p.start).Seconds()
			p.last = now
			p.ui.progress(p.n, p.total, speed, int(now.Sub(p.start)/(100*time.Millisecond)))
		}
	}
	if err != nil {
		speed := float64(0)
		if elapsed := time.Since(p.start).Seconds(); elapsed > 0 {
			speed = float64(p.n) / elapsed
		}
		p.ui.progress(p.n, p.total, speed, int(time.Since(p.start)/(100*time.Millisecond)))
	}
	return n, err
}
