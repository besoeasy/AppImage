package main

import (
	"crypto/ed25519"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/besoeasy/AppImage/internal/catalog"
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
	case "keygen":
		return keygen(args[1:], stdout)
	case "pubkey":
		return pubkey(args[1:], stdout)
	case "build":
		return build(args[1:], stdout)
	case "sign":
		return sign(args[1:], stdout)
	default:
		return fmt.Errorf("unknown command %q; run 'catalog help'", args[0])
	}
}

func printUsage(w io.Writer) {
	fmt.Fprintf(w, `catalog - build and sign the AppImage catalog

Usage:
  catalog keygen -out <private-key-file>
  catalog pubkey -key <private-key-file>
  catalog build -apps <dir> -out <index.json> [-key <private-key-file>]
  catalog sign -key <private-key-file> -in <file> [-out <file.sig>]
  catalog help
`)
}

func newFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

func keygen(args []string, stdout io.Writer) error {
	fs := newFlagSet("keygen")
	out := fs.String("out", "", "private key output file")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *out == "" || fs.NArg() != 0 {
		return errors.New("usage: catalog keygen -out <private-key-file>")
	}
	pub, seed, err := catalog.GenerateKey()
	if err != nil {
		return err
	}
	if dir := filepath.Dir(*out); dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}
	f, err := os.OpenFile(*out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("create private key (refusing to overwrite): %w", err)
	}
	_, writeErr := io.WriteString(f, catalog.EncodePrivate(seed)+"\n")
	syncErr := f.Sync()
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	if syncErr != nil {
		return syncErr
	}
	if closeErr != nil {
		return closeErr
	}
	fmt.Fprintf(stdout, "Private key written to %s (mode 0600).\n", *out)
	fmt.Fprintf(stdout, "Public key: %s\n", catalog.EncodePublic(pub))
	return nil
}

func pubkey(args []string, stdout io.Writer) error {
	fs := newFlagSet("pubkey")
	keyPath := fs.String("key", "", "private key file")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *keyPath == "" || fs.NArg() != 0 {
		return errors.New("usage: catalog pubkey -key <private-key-file>")
	}
	priv, err := catalog.ReadPrivateKeyFile(*keyPath)
	if err != nil {
		return err
	}
	fmt.Fprintln(stdout, catalog.EncodePublic(priv.Public().(ed25519.PublicKey)))
	return nil
}

func build(args []string, stdout io.Writer) error {
	fs := newFlagSet("build")
	appsDir := fs.String("apps", "apps", "directory containing app directories")
	outPath := fs.String("out", "dist/index.json", "output index file")
	keyPath := fs.String("key", "", "optional private key file to sign the index")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New("usage: catalog build -apps <dir> -out <index.json> [-key <private-key-file>]")
	}
	var signer ed25519.PrivateKey
	if *keyPath != "" {
		key, err := catalog.ReadPrivateKeyFile(*keyPath)
		if err != nil {
			return fmt.Errorf("read signing key: %w", err)
		}
		signer = key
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
	if signer != nil {
		if err := writeSignature(*outPath+".sig", signer, data); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "Wrote %s and %s.sig (%d apps).\n", *outPath, *outPath, len(idx.Apps))
		return nil
	}
	fmt.Fprintf(stdout, "Wrote %s (%d apps, unsigned).\n", *outPath, len(idx.Apps))
	return nil
}

func sign(args []string, stdout io.Writer) error {
	fs := newFlagSet("sign")
	keyPath := fs.String("key", "", "private key file")
	inPath := fs.String("in", "", "file to sign")
	outPath := fs.String("out", "", "signature output file (default: <in>.sig)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *keyPath == "" || *inPath == "" || fs.NArg() != 0 {
		return errors.New("usage: catalog sign -key <private-key-file> -in <file> [-out <file.sig>]")
	}
	priv, err := catalog.ReadPrivateKeyFile(*keyPath)
	if err != nil {
		return fmt.Errorf("read signing key: %w", err)
	}
	data, err := os.ReadFile(*inPath)
	if err != nil {
		return err
	}
	out := *outPath
	if out == "" {
		out = *inPath + ".sig"
	}
	if err := writeSignature(out, priv, data); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Wrote %s.\n", out)
	return nil
}

func writeSignature(path string, priv ed25519.PrivateKey, data []byte) error {
	return writeFileAtomic(path, []byte(catalog.Sign(priv, data)+"\n"), 0o644)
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
