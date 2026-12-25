package catalog

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// Build reads apps/<name>/info.json from appsDir and produces a sorted index.
func Build(appsDir string, now time.Time) (Index, error) {
	entries, err := os.ReadDir(appsDir)
	if err != nil {
		return Index{}, fmt.Errorf("read apps directory: %w", err)
	}

	idx := Index{
		Schema:      Schema,
		GeneratedAt: now.UTC().Format(time.RFC3339),
		Apps:        make([]App, 0, len(entries)),
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !ValidName(name) {
			return Index{}, fmt.Errorf("invalid or reserved app directory %q", name)
		}
		app, err := ReadInfoFile(filepath.Join(appsDir, name, "info.json"))
		if err != nil {
			return Index{}, fmt.Errorf("apps/%s: %w", name, err)
		}
		if app.Name != name {
			return Index{}, fmt.Errorf("apps/%s/info.json: name %q does not match directory", name, app.Name)
		}
		if err := ValidateApp(app); err != nil {
			return Index{}, fmt.Errorf("apps/%s/info.json: %w", name, err)
		}
		idx.Apps = append(idx.Apps, app)
	}
	sort.Slice(idx.Apps, func(i, j int) bool { return idx.Apps[i].Name < idx.Apps[j].Name })
	if err := ValidateIndex(idx); err != nil {
		return Index{}, err
	}
	return idx, nil
}

// ReadInfoFile reads and strictly decodes one apps/<name>/info.json file.
func ReadInfoFile(path string) (App, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return App{}, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var app App
	if err := dec.Decode(&app); err != nil {
		return App{}, fmt.Errorf("decode info.json: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return App{}, errors.New("decode info.json: unexpected trailing data")
	}
	return app, nil
}

// MarshalIndex returns the canonical pretty-printed bytes that get signed.
func MarshalIndex(idx Index) ([]byte, error) {
	data, err := json.MarshalIndent(idx, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// ParseIndex decodes and validates an index. Signature verification must
// happen before calling this on data from the network.
func ParseIndex(data []byte) (Index, error) {
	var idx Index
	if err := json.Unmarshal(data, &idx); err != nil {
		return Index{}, fmt.Errorf("decode catalog: %w", err)
	}
	if err := ValidateIndex(idx); err != nil {
		return Index{}, err
	}
	return idx, nil
}
