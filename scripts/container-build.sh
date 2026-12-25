#!/usr/bin/env bash
set -euo pipefail

VERSION="${VERSION:?VERSION is required}"
ROOT="${ROOT:-/src}"
OUT_DIR="${OUT_DIR:-/out}"
KEY_FILE="${REPO_SIGNING_KEY_FILE:-/run/secrets/repo-signing-key.asc}"
PASS_FILE="${REPO_KEY_PASSPHRASE_FILE:-}"

export HOME="${HOME:-/tmp/appimage-home}"
export GOCACHE="${GOCACHE:-/tmp/appimage-gocache}"
export GOMODCACHE="${GOMODCACHE:-/tmp/appimage-gomodcache}"
export GOPATH="${GOPATH:-/tmp/appimage-gopath}"
mkdir -p "$HOME" "$GOCACHE" "$GOMODCACHE" "$GOPATH"

WORK="$(mktemp -d)"
export GNUPGHOME="$WORK/gnupg"
mkdir -p "$GNUPGHOME" "$WORK/release" "$WORK/site"
chmod 700 "$GNUPGHOME"

cleanup() {
  gpgconf --homedir "$GNUPGHOME" --kill gpg-agent >/dev/null 2>&1 || true
  rm -rf "$WORK"
}
trap cleanup EXIT

if [ -n "$PASS_FILE" ]; then
  if [ ! -s "$PASS_FILE" ]; then
    echo "Passphrase file is missing or empty: $PASS_FILE" >&2
    exit 1
  fi
  cat > "$GNUPGHOME/gpg-agent.conf" <<'EOF'
allow-loopback-pinentry
allow-preset-passphrase
EOF
fi

if [ ! -r "$KEY_FILE" ]; then
  echo "Signing key is not readable: $KEY_FILE" >&2
  exit 1
fi
gpg --batch --import "$KEY_FILE" >/dev/null 2>&1

FPR="$(gpg --batch --with-colons --list-secret-keys | awk -F: '$1=="fpr"{print $10; exit}')"
if [ -z "$FPR" ]; then
  echo "No private signing key found in $KEY_FILE" >&2
  exit 1
fi

if [ -n "$PASS_FILE" ]; then
  gpgconf --homedir "$GNUPGHOME" --launch gpg-agent
  KEYGRIP="$(gpg --batch --with-colons --with-keygrip --list-secret-keys "$FPR" \
    | awk -F: '$1=="grp"{print $10; exit}')"
  if [ -z "$KEYGRIP" ]; then
    echo "Could not determine keygrip for $FPR" >&2
    exit 1
  fi
  PRESET="$(command -v gpg-preset-passphrase || true)"
  if [ -z "$PRESET" ]; then
    for candidate in /usr/lib/gnupg/gpg-preset-passphrase /usr/libexec/gnupg/gpg-preset-passphrase; do
      if [ -x "$candidate" ]; then
        PRESET="$candidate"
        break
      fi
    done
  fi
  if [ -z "$PRESET" ]; then
    echo "gpg-preset-passphrase is not installed in the builder image" >&2
    exit 1
  fi
  "$PRESET" --preset "$KEYGRIP" < "$PASS_FILE"
  NFPM_RPM_PASSPHRASE="$(cat "$PASS_FILE")"
  export NFPM_RPM_PASSPHRASE
fi

if ! printf 'signing probe\n' \
  | gpg --batch --yes --local-user "$FPR" --detach-sign -o "$WORK/probe.sig" 2>"$WORK/probe.err"; then
  cat "$WORK/probe.err" >&2
  echo "Unable to sign with $FPR. If the key has a passphrase, rerun and enter it." >&2
  exit 1
fi

echo "Using signing key $FPR"
gpg --batch --armor --export "$FPR" > "$WORK/appimage.gpg"
test -s "$WORK/appimage.gpg"

export REPO_SIGNING_KEY_FILE="$KEY_FILE"
export REPO_KEY_ID="${FPR: -16}"
export CGO_ENABLED=0

cd "$ROOT"
echo "Running Go tests and vet..."
go test ./...
go vet ./...

echo "Building static binaries and native packages..."
for spec in "x86_64 amd64" "aarch64 arm64"; do
  read -r arch goarch <<< "$spec"
  binary="$WORK/release/appimage-linux-${arch}"
  CGO_ENABLED=0 GOOS=linux GOARCH="$goarch" go build -trimpath \
    -ldflags "-s -w" -o "$binary" ./cmd/appimage
  for packager in deb rpm archlinux; do
    ARCH="$goarch" VERSION="$VERSION" BINARY="$binary" \
      nfpm package --config packaging/nfpm.yaml --packager "$packager" --target "$WORK/release/" >/dev/null
  done
done

echo "Building signed APT, DNF, and Arch repositories..."
REPO_PUBLIC_KEY="$WORK/appimage.gpg" \
REPO_KEY_FPR="$FPR" \
VERSION="$VERSION" \
PACKAGES_DIR="$WORK/release" \
SITE_DIR="$WORK/site" \
  scripts/build-repo.sh

mkdir -p "$WORK/site/download"
cp "$WORK/release/appimage_${VERSION}-1_amd64.deb" "$WORK/site/download/appimage_amd64.deb"
cp "$WORK/release/appimage_${VERSION}-1_arm64.deb" "$WORK/site/download/appimage_arm64.deb"
cp "$WORK/release/appimage-${VERSION}-1.x86_64.rpm" "$WORK/site/download/appimage_x86_64.rpm"
cp "$WORK/release/appimage-${VERSION}-1.aarch64.rpm" "$WORK/site/download/appimage_aarch64.rpm"
cp "$WORK/release/appimage-${VERSION}-1-x86_64.pkg.tar.zst" "$WORK/site/download/appimage_x86_64.pkg.tar.zst"
cp "$WORK/release/appimage-${VERSION}-1-aarch64.pkg.tar.zst" "$WORK/site/download/appimage_aarch64.pkg.tar.zst"
(cd "$WORK/site/download" && sha256sum appimage* > SHA256SUMS)

case "$OUT_DIR" in
  ""|"/"|"."|".."|"$ROOT")
    echo "Refusing to use unsafe output directory: $OUT_DIR" >&2
    exit 1
    ;;
esac
mkdir -p "$OUT_DIR"
find "$OUT_DIR" -mindepth 1 -maxdepth 1 -exec rm -rf -- {} +
cp -a "$WORK/site/." "$OUT_DIR/"

echo "Repository site ready for Cloudflare Pages (version ${VERSION})."
