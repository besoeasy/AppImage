package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/besoeasy/AppImage/internal/buildinfo"
)

func TestHelpOutput(t *testing.T) {
	for _, args := range [][]string{nil, {"help"}, {"--help"}, {"-h"}} {
		var out bytes.Buffer
		if err := run(context.Background(), args, &out); err != nil {
			t.Fatalf("run(%v) = %v", args, err)
		}
		text := out.String()
		for _, want := range []string{"appimage <app-name>", "appimage update", "appimage help", buildinfo.RepositoryURL} {
			if !strings.Contains(text, want) {
				t.Fatalf("help(%v) missing %q:\n%s", args, want, text)
			}
		}
	}
}

func TestArgumentErrors(t *testing.T) {
	tests := []struct {
		args    []string
		wantErr string
	}{
		{[]string{"update", "extra"}, "usage: appimage update"},
		{[]string{"demo", "extra"}, "too many arguments"},
		{[]string{"-x"}, "unknown option"},
		{[]string{"../demo"}, "invalid app name"},
		{[]string{"Update"}, "invalid app name"},
	}
	for _, tt := range tests {
		var out bytes.Buffer
		err := run(context.Background(), tt.args, &out)
		if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
			t.Errorf("run(%v) error = %v, want containing %q", tt.args, err, tt.wantErr)
		}
	}
}
