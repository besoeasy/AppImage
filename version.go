package main

// version is the appimage client version in MAJOR.MINOR.PATCH form.
// Release builds override it via -ldflags "-X main.version=<version>"
// (see scripts/container-build.sh), keeping the binary's reported
// version in step with its package version.
//
// Release scheme: X.YYMM.Z (X=manual major, Y=UTC YYMM, Z=UTC minutes
// since month start). Generate with: ./scripts/version.sh
var version = "0.0.1"
