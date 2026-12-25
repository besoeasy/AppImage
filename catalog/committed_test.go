package catalog

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestCommittedCatalogIsCurrent(t *testing.T) {
	indexPath := filepath.Join("..", "dist", "index.json")
	data, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatalf("read committed catalog: %v", err)
	}
	idx, err := ParseIndex(data)
	if err != nil {
		t.Fatalf("committed catalog is invalid: %v", err)
	}
	built, err := Build(filepath.Join("..", "apps"), time.Now())
	if err != nil {
		t.Fatalf("build catalog from apps/: %v", err)
	}
	if !reflect.DeepEqual(idx.Apps, built.Apps) {
		t.Fatal("dist/index.json is out of date with apps/*/info.json; rebuild it with `make catalog`")
	}
}
