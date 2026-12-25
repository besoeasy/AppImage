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

	"github.com/besoeasy/AppImage/client"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "appimage: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdin io.Reader, stdout io.Writer) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		printHelp(stdout)
		return nil
	}
	if args[0] == "version" || args[0] == "--version" || args[0] == "-v" {
		if len(args) != 1 {
			return errors.New("usage: appimage version")
		}
		fmt.Fprintf(stdout, "appimage %s\n", version)
		return nil
	}

	c := client.New(client.Options{
		Out:   stdout,
		Stdin: stdin,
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
		return c.Update(ctx, workDir)
	default:
		arg := args[0]
		if strings.HasPrefix(arg, "-") {
			return fmt.Errorf("unknown option %q; run 'appimage help'", arg)
		}
		if len(args) != 1 {
			return errors.New("too many arguments; run 'appimage help'")
		}
		return c.Install(ctx, workDir, arg)
	}
}

func printHelp(w io.Writer) {
	fmt.Fprintf(w, `appimage %s - AppImage installs and updates from any source

Usage:
  appimage <source>     Download an app into the current directory
  appimage update       Update the apps in the current directory
  appimage help         Show this help
  appimage --version    Show version

Sources (repositories, short listing names, or URLs containing appimage.json):
  opencode                 Short name from this project's listings
  github.com/owner/repo
  owner/repo
  https://github.com/owner/repo
  https://example.com/path/appimage.json
  <name>=<source>          Install with an explicit local app name

The app name is chosen automatically from the source (interactive
terminals confirm it) and recorded in the metadata; appimage.json itself
carries no name, so two sources can publish the same project name without
colliding.

Installed files:
  <app-name>.AppImage
  <app-name>-meta.json

Downloads are verified against the source's appimage.json before
installation. Updates keep following the source recorded at install time,
so only install from sources you trust.
Source: %s
`, version, client.RepositoryURL)
}
