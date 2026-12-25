package client

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Update brings every app managed by *-meta.json in workDir up to date with
// the appimage.json at the source recorded in its metadata.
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
		for _, file := range metaFiles {
			name, meta, err := resolveMeta(workDir, file)
			var app App
			var rel Release
			if err == nil {
				app, err = c.fetchManifest(ctx, meta.Source)
			}
			if err == nil {
				app.Name = meta.Name
				app.SourceRepo = meta.Repo
			}
			if err == nil {
				rel, err = releaseFor(app)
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

	if failed > 0 {
		return fmt.Errorf("update incomplete: %d app(s) failed", failed)
	}
	return nil
}

// resolveMeta validates the app name and sidecar file for a scanned entry.
func resolveMeta(workDir, file string) (string, Meta, error) {
	name := strings.TrimSuffix(file, metaSuffix)
	if !ValidName(name) {
		return name, Meta{}, fmt.Errorf("invalid app name %q", name)
	}
	meta, err := readMeta(filepath.Join(workDir, file), name)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return name, Meta{}, errors.New("metadata file disappeared")
		}
		return name, Meta{}, err
	}
	return name, meta, nil
}
