package catalog

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCommittedAppsAreValid(t *testing.T) {
	appsDir := filepath.Join("..", "apps")
	entries, err := os.ReadDir(appsDir)
	if err != nil {
		t.Fatalf("read apps/: %v", err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			t.Fatalf("unexpected non-directory in apps/: %s", entry.Name())
		}
		name := entry.Name()
		if !ValidName(name) {
			t.Fatalf("invalid or reserved app directory %q", name)
		}
		app, err := ReadInfoFile(filepath.Join(appsDir, name, "info.json"))
		if err != nil {
			t.Fatalf("apps/%s/info.json: %v", name, err)
		}
		if app.Name != name {
			t.Fatalf("apps/%s/info.json: name %q does not match directory", name, app.Name)
		}
	}
}
