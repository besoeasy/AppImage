package catalog

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// ParseInfo strictly decodes and validates one appimage.json manifest.
func ParseInfo(data []byte) (App, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var app App
	if err := dec.Decode(&app); err != nil {
		return App{}, fmt.Errorf("decode appimage.json: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return App{}, errors.New("decode appimage.json: unexpected trailing data")
	}
	if err := ValidateApp(app); err != nil {
		return App{}, err
	}
	return app, nil
}
