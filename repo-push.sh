#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<'EOF'
Usage: ./repo-push.sh [VERSION|auto]

Builds signed APT, DNF, and Arch package repositories for the AppImage client
inside Podman and writes a static deployment folder to ./public.

VERSION is MAJOR.MINOR.PATCH (for example 1.2612.34920). It becomes both the
package version and the version the packaged binary reports. If omitted or set
to "auto", a version is generated with scripts/version.sh using the scheme:
  X.YYMM.Z  (X=major, Y=UTC YYMM, Z=UTC minutes since month start)

The ASCII-armored private signing key is read from:
  .keys/repo-signing-key.asc
or REPO_SIGNING_KEY_FILE if set. If the key has a passphrase, you are prompted
once in an interactive terminal, or you can set REPO_KEY_PASSPHRASE.
EOF
}

if [ "${1:-}" = "-h" ] || [ "${1:-}" = "--help" ]; then
  usage
  exit 0
fi
if [ "$#" -gt 1 ]; then
  usage >&2
  exit 2
fi

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
cd "$ROOT"

VERSION="${1:-auto}"
if [ "$VERSION" = "auto" ]; then
  VERSION="$("$ROOT/scripts/version.sh")"
  echo "Using generated version: $VERSION"
fi
if ! printf '%s' "$VERSION" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$'; then
  echo "Version must use MAJOR.MINOR.PATCH format (for example 1.2612.34920)" >&2
  exit 1
fi

OUT_DIR="${PUBLIC_DIR:-$ROOT/public}"
mkdir -p "$OUT_DIR"
OUT_DIR="$(cd "$OUT_DIR" && pwd -P)"
case "$OUT_DIR" in
  "/"|"$ROOT"|"$HOME")
    echo "Refusing to use unsafe output directory: $OUT_DIR" >&2
    exit 1
    ;;
esac

KEY_FILE="${REPO_SIGNING_KEY_FILE:-$ROOT/.keys/repo-signing-key.asc}"
if [ ! -f "$KEY_FILE" ]; then
  echo "Missing signing key: $KEY_FILE" >&2
  echo "Place the ASCII-armored private key there or set REPO_SIGNING_KEY_FILE." >&2
  exit 1
fi
KEY_FILE="$(cd "$(dirname "$KEY_FILE")" && pwd -P)/$(basename "$KEY_FILE")"
key_mode="$(stat -c '%a' "$KEY_FILE")"
case "$key_mode" in
  600|400) ;;
  *)
    echo "Signing key $KEY_FILE must not be accessible by other users (chmod 600)." >&2
    exit 1
    ;;
esac

PODMAN="${PODMAN:-podman}"
if ! command -v "$PODMAN" >/dev/null 2>&1; then
  echo "podman is required but was not found in PATH." >&2
  exit 1
fi

PASS_ARGS=()
PASS_FILE_HOST=""
cleanup() {
  if [ -n "$PASS_FILE_HOST" ]; then
    rm -f "$PASS_FILE_HOST"
  fi
}
trap cleanup EXIT

PASSPHRASE="${REPO_KEY_PASSPHRASE:-}"
if [ -z "$PASSPHRASE" ] && [ -t 0 ]; then
  read -r -s -p "Signing key passphrase (leave empty if none): " PASSPHRASE
  printf '\n' >&2
fi
if [ -n "$PASSPHRASE" ]; then
  PASS_FILE_HOST="$(mktemp "${TMPDIR:-/tmp}/appimage-passphrase.XXXXXX")"
  chmod 600 "$PASS_FILE_HOST"
  printf '%s' "$PASSPHRASE" > "$PASS_FILE_HOST"
  unset PASSPHRASE
  PASS_ARGS=(
    --volume "$PASS_FILE_HOST:/run/secrets/passphrase:ro"
    --env REPO_KEY_PASSPHRASE_FILE=/run/secrets/passphrase
  )
fi

IMAGE="${BUILDER_IMAGE:-localhost/appimage-builder:latest}"
echo "Preparing Podman builder image ${IMAGE}..."
"$PODMAN" build --quiet --tag "$IMAGE" --file "$ROOT/packaging/Containerfile" "$ROOT/packaging" >/dev/null

PODMAN_ARGS=(
  run
  --rm
  --security-opt label=disable
  --volume "$ROOT:/src:ro"
  --volume "$OUT_DIR:/out"
  --volume "$KEY_FILE:/run/secrets/repo-signing-key.asc:ro"
)
if [ "${#PASS_ARGS[@]}" -gt 0 ]; then
  PODMAN_ARGS+=("${PASS_ARGS[@]}")
fi
PODMAN_ARGS+=(
  --env "VERSION=$VERSION"
  --env OUT_DIR=/out
  --env REPO_SIGNING_KEY_FILE=/run/secrets/repo-signing-key.asc
  --env HOME=/tmp/appimage-home
  --env GOCACHE=/tmp/appimage-gocache
  --env GOMODCACHE=/tmp/appimage-gomodcache
  --env GOPATH=/tmp/appimage-gopath
  "$IMAGE"
  /bin/bash /src/scripts/container-build.sh
)

echo "Building and signing AppImage ${VERSION} in Podman..."
"$PODMAN" "${PODMAN_ARGS[@]}"

echo
echo "Built deployment folder: $OUT_DIR"
echo "Deploy that folder to any static host to publish the repository."
