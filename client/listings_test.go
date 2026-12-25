package client

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestListingsAreValid(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("..", "listings", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Fatal("no listings found in ../listings")
	}
	for _, path := range paths {
		t.Run(filepath.Base(path), func(t *testing.T) {
			name := strings.TrimSuffix(filepath.Base(path), ".json")
			if !ValidName(name) {
				t.Fatalf("listing filename %q is not a valid app name", name)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := ParseInfo(data); err != nil {
				t.Fatalf("invalid listing %s: %v", path, err)
			}
		})
	}
}
