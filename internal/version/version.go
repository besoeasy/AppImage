// Package version compares simple semantic versions of the form X.Y.Z.
package version

import (
	"fmt"
	"strconv"
	"strings"
)

// Parse accepts "1.2.3" or "v1.2.3". Pre-release and build suffixes are not
// supported; releases of the appimage binary use plain semantic versions.
func Parse(s string) ([3]int, error) {
	var out [3]int
	raw := strings.TrimPrefix(strings.TrimSpace(s), "v")
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return out, fmt.Errorf("invalid version %q: expected X.Y.Z", s)
	}
	for i, part := range parts {
		if part == "" {
			return out, fmt.Errorf("invalid version %q: expected X.Y.Z", s)
		}
		for _, r := range part {
			if r < '0' || r > '9' {
				return out, fmt.Errorf("invalid version %q: expected X.Y.Z", s)
			}
		}
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return out, fmt.Errorf("invalid version %q: expected X.Y.Z", s)
		}
		out[i] = n
	}
	return out, nil
}

// Compare returns -1 if a < b, 0 if a == b, and 1 if a > b.
func Compare(a, b string) (int, error) {
	av, err := Parse(a)
	if err != nil {
		return 0, err
	}
	bv, err := Parse(b)
	if err != nil {
		return 0, err
	}
	for i := range av {
		if av[i] < bv[i] {
			return -1, nil
		}
		if av[i] > bv[i] {
			return 1, nil
		}
	}
	return 0, nil
}
