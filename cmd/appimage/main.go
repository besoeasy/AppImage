package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/besoeasy/AppImage/internal/buildinfo"
	"github.com/besoeasy/AppImage/internal/catalog"
	"github.com/besoeasy/AppImage/internal/store"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "appimage: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdout io.Writer) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		printHelp(stdout)
		return nil
	}

	client := store.New(store.Options{
		Version:            buildinfo.Version,
		CatalogURL:         buildinfo.CatalogURL,
		CatalogPublicKey:   buildinfo.CatalogPublicKey,
		ReleaseManifestURL: buildinfo.ReleaseManifestURL,
		ReleasePublicKey:   buildinfo.ReleasePublicKey,
		Out:                stdout,
	})

	workDir, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("get current directory: %w", err)
	}

	switch args[0] {
	case "update":
		if len(args) != 1 {
			return errors.New("usage: appimage update")
		}
		return client.Update(ctx, workDir)
	default:
		arg := args[0]
		if strings.HasPrefix(arg, "-") {
			return fmt.Errorf("unknown option %q; run 'appimage help'", arg)
		}
		if len(args) != 1 {
			return errors.New("too many arguments; run 'appimage help'")
		}
		if !catalog.ValidName(arg) {
			return fmt.Errorf("invalid app name %q; run 'appimage help'", arg)
		}
		return client.Install(ctx, workDir, arg)
	}
}

func printHelp(w io.Writer) {
	fmt.Fprintf(w, `appimage - verified AppImage installs and updates

Usage:
  appimage <app-name>   Download an app into the current directory
  appimage update       Update apps here, then update appimage itself
  appimage help         Show this help

Installed files:
  <app-name>.AppImage
  <app-name>-meta.json

Downloads are verified against a signed catalog before installation.
Source: %s
`, buildinfo.RepositoryURL)
}
