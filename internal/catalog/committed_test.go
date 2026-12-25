package catalog

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/besoeasy/AppImage/internal/buildinfo"
)

func TestCommittedCatalogIsSignedAndCurrent(t *testing.T) {
	indexPath := filepath.Join("..", "..", "dist", "index.json")
	data, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatalf("read committed catalog: %v", err)
	}
	sig, err := os.ReadFile(indexPath + ".sig")
	if err != nil {
		t.Fatalf("read committed catalog signature: %v", err)
	}
	pub, err := ParsePublic(buildinfo.CatalogPublicKey)
	if err != nil {
		t.Fatalf("embedded catalog public key is invalid: %v", err)
	}
	if err := Verify(pub, data, string(sig)); err != nil {
		t.Fatalf("dist/index.json does not match dist/index.json.sig and the embedded key: %v", err)
	}
	idx, err := ParseIndex(data)
	if err != nil {
		t.Fatalf("committed catalog is invalid: %v", err)
	}
	built, err := Build(filepath.Join("..", "..", "apps"), time.Now())
	if err != nil {
		t.Fatalf("build catalog from apps/: %v", err)
	}
	if !reflect.DeepEqual(idx.Apps, built.Apps) {
		t.Fatal("dist/index.json is out of date with apps/*/info.json; rebuild and sign it with `make catalog`")
	}
}
