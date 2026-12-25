package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/besoeasy/AppImage/catalog"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "catalog: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string, stdout io.Writer) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		printUsage(stdout)
		return nil
	}
	switch args[0] {
	case "build":
		return build(args[1:], stdout)
	default:
		return fmt.Errorf("unknown command %q; run 'catalog help'", args[0])
	}
}

func printUsage(w io.Writer) {
	fmt.Fprintf(w, `catalog - build the AppImage catalog index

Usage:
  catalog build -apps <dir> -out <index.json>
  catalog help
`)
}

func build(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("build", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	appsDir := fs.String("apps", "apps", "directory containing app directories")
	outPath := fs.String("out", "dist/index.json", "output index file")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("usage: catalog build -apps <dir> -out <index.json>")
	}
	idx, err := catalog.Build(*appsDir, time.Now().UTC())
	if err != nil {
		return err
	}
	data, err := catalog.MarshalIndex(idx)
	if err != nil {
		return err
	}
	if err := writeFileAtomic(*outPath, data, 0o644); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Wrote %s (%d apps).\n", *outPath, len(idx.Apps))
	return nil
}

func writeFileAtomic(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	if dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	committed := false
	defer func() {
		if !committed {
			_ = tmp.Close()
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	committed = true
	return nil
}
