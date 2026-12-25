package catalog

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
)

// ParseInfo strictly decodes and validates one apps/<name>/info.json entry.
func ParseInfo(data []byte) (App, error) {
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
	if err := ValidateApp(app); err != nil {
		return App{}, err
	}
	return app, nil
}

// ReadInfoFile reads and strictly decodes one apps/<name>/info.json file.
func ReadInfoFile(path string) (App, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return App{}, err
	}
	return ParseInfo(data)
}
