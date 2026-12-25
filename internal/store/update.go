package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/besoeasy/AppImage/internal/catalog"
)

// Update brings every app managed by *-meta.json in workDir up to date with
// the signed catalog, then updates the appimage binary itself.
func (c *Client) Update(ctx context.Context, workDir string) error {
	metaFiles, err := scanMetaFiles(workDir)
	if err != nil {
		return fmt.Errorf("scan %s: %w", workDir, err)
	}

	failed := 0
	updated := 0
	upToDate := 0
	if len(metaFiles) == 0 {
		c.printf("No apps found in %s.\n", workDir)
	} else {
		c.printf("Updating %d app(s) in %s\n", len(metaFiles), workDir)
		idx, err := c.fetchIndex(ctx)
		if err != nil {
			return err
		}
		for _, file := range metaFiles {
			name, err := resolveMeta(workDir, file)
			var app catalog.App
			var rel catalog.Release
			if err == nil {
				app, rel, err = resolveRelease(idx, name)
			}
			if err != nil {
				failed++
				c.printf("%s: error: %v\n", name, err)
				continue
			}
			result, err := c.apply(ctx, workDir, app, rel)
			if err != nil {
				failed++
				c.printf("%s: error: %v\n", name, err)
				continue
			}
			if strings.HasPrefix(result, "up to date") {
				upToDate++
			} else {
				updated++
			}
			c.printf("%s: %s\n", name, result)
		}
		c.printf("App summary: %d updated, %d up to date, %d failed.\n", updated, upToDate, failed)
	}

	selfErr := c.selfUpdate(ctx)
	if selfErr != nil {
		c.printf("appimage: self-update failed: %v\n", selfErr)
	}
	if failed > 0 || selfErr != nil {
		switch {
		case failed > 0 && selfErr != nil:
			return fmt.Errorf("update incomplete: %d app(s) failed and self-update failed", failed)
		case failed > 0:
			return fmt.Errorf("update incomplete: %d app(s) failed", failed)
		default:
			return errors.New("self-update failed")
		}
	}
	return nil
}

// resolveMeta validates the app name and sidecar file for a scanned entry.
func resolveMeta(workDir, file string) (string, error) {
	name := strings.TrimSuffix(file, metaSuffix)
	if !catalog.ValidName(name) {
		return name, fmt.Errorf("invalid app name %q", name)
	}
	if _, err := readMeta(filepath.Join(workDir, file), name); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return name, errors.New("metadata file disappeared")
		}
		return name, err
	}
	return name, nil
}
