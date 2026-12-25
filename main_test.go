package main

import (
	"bytes"
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/besoeasy/AppImage/client"
)

func TestHelpOutput(t *testing.T) {
	for _, args := range [][]string{nil, {"help"}, {"--help"}, {"-h"}} {
		var out bytes.Buffer
		if err := run(context.Background(), args, strings.NewReader(""), &out); err != nil {
			t.Fatalf("run(%v) = %v", args, err)
		}
		text := out.String()
		for _, want := range []string{"appimage " + version, "appimage <source>", "appimage update", "appimage help", "appimage --version", client.RepositoryURL} {
			if !strings.Contains(text, want) {
				t.Fatalf("help(%v) missing %q:\n%s", args, want, text)
			}
		}
	}
}

func TestVersionOutput(t *testing.T) {
	if !regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`).MatchString(version) {
		t.Fatalf("version %q is not MAJOR.MINOR.PATCH", version)
	}
	for _, args := range [][]string{{"version"}, {"--version"}, {"-v"}} {
		var out bytes.Buffer
		if err := run(context.Background(), args, strings.NewReader(""), &out); err != nil {
			t.Fatalf("run(%v) = %v", args, err)
		}
		if got, want := out.String(), "appimage "+version+"\n"; got != want {
			t.Fatalf("version(%v) = %q, want %q", args, got, want)
		}
	}
}

func TestArgumentErrors(t *testing.T) {
	tests := []struct {
		args    []string
		wantErr string
	}{
		{[]string{"update", "extra"}, "usage: appimage update"},
		{[]string{"--version", "extra"}, "usage: appimage version"},
		{[]string{"demo", "extra"}, "too many arguments"},
		{[]string{"-x"}, "unknown option"},
		{[]string{"../demo"}, "invalid source"},
		{[]string{"Bad_Name"}, "invalid source"},
		{[]string{"Update"}, "invalid source"},
	}
	for _, tt := range tests {
		var out bytes.Buffer
		err := run(context.Background(), tt.args, strings.NewReader(""), &out)
		if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
			t.Errorf("run(%v) error = %v, want containing %q", tt.args, err, tt.wantErr)
		}
	}
}
