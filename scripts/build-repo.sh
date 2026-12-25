#!/usr/bin/env bash
set -euo pipefail

VERSION="${VERSION:?VERSION is required}"
PACKAGES_DIR="${PACKAGES_DIR:-release}"
SITE_DIR="${SITE_DIR:-site}"
SITE_CONTENT="${SITE_CONTENT:-packaging}"
PUBLIC_KEY="${REPO_PUBLIC_KEY:?REPO_PUBLIC_KEY is required}"

if [ -z "${GNUPGHOME:-}" ]; then
  echo "GNUPGHOME must point to a keyring containing the repository signing key" >&2
  exit 1
fi

case "$SITE_DIR" in
  ""|"/"|"."|"..")
    echo "refusing to use unsafe SITE_DIR: $SITE_DIR" >&2
    exit 1
    ;;
esac

KEY_FPR="${REPO_KEY_FPR:-$(gpg --batch --with-colons --list-secret-keys | awk -F: '$1=="fpr"{print $10; exit}')}"
if [ -z "$KEY_FPR" ]; then
  echo "no repository signing key found in GNUPGHOME" >&2
  exit 1
fi

rm -rf "$SITE_DIR"
mkdir -p "$SITE_DIR"
for f in index.html appimage.list appimage.repo appimage.conf; do
  cp "$SITE_CONTENT/$f" "$SITE_DIR/"
done
cp "$PUBLIC_KEY" "$SITE_DIR/appimage.gpg"

# APT repository
APT_DIR="$SITE_DIR/apt"
APT_POOL="$APT_DIR/pool/main/a/appimage"
mkdir -p "$APT_POOL" "$APT_DIR/dists/stable/main/binary-amd64" "$APT_DIR/dists/stable/main/binary-arm64"
cp "$PACKAGES_DIR/appimage_${VERSION}-1_amd64.deb" "$APT_POOL/"
cp "$PACKAGES_DIR/appimage_${VERSION}-1_arm64.deb" "$APT_POOL/"
for arch in amd64 arm64; do
  # Publish only the uncompressed index. CDN edges commonly cache .gz files by
  # extension beyond the signed Release lifetime, which can serve a stale
  # Packages index after a new release.
  (cd "$APT_DIR" && dpkg-scanpackages -a "$arch" pool/main/a/appimage /dev/null > "dists/stable/main/binary-${arch}/Packages")
done
(
  cd "$APT_DIR"
  apt-ftparchive \
    -o APT::FTPArchive::Release::Origin=AppImage \
    -o APT::FTPArchive::Release::Label=AppImage \
    -o APT::FTPArchive::Release::Suite=stable \
    -o APT::FTPArchive::Release::Codename=stable \
    -o APT::FTPArchive::Release::Architectures="amd64 arm64" \
    -o APT::FTPArchive::Release::Components=main \
    -o APT::FTPArchive::Release::Description="AppImage client repository" \
    release dists/stable > Release.tmp
  mv Release.tmp dists/stable/Release
)
gpg --batch --yes --local-user "$KEY_FPR" --armor --detach-sign \
  -o "$APT_DIR/dists/stable/Release.gpg" "$APT_DIR/dists/stable/Release"
gpg --batch --yes --local-user "$KEY_FPR" --clearsign \
  -o "$APT_DIR/dists/stable/InRelease" "$APT_DIR/dists/stable/Release"

# DNF repository
for arch in x86_64 aarch64; do
  rpm_dir="$SITE_DIR/rpm/$arch"
  mkdir -p "$rpm_dir"
  rpm_file="appimage-${VERSION}-1.${arch}.rpm"
  cp "$PACKAGES_DIR/$rpm_file" "$rpm_dir/"
  createrepo_c --quiet --database "$rpm_dir"
  gpg --batch --yes --local-user "$KEY_FPR" --armor --detach-sign \
    -o "$rpm_dir/repodata/repomd.xml.asc" "$rpm_dir/repodata/repomd.xml"
done

# Arch Linux repository
for arch in x86_64 aarch64; do
  arch_dir="$SITE_DIR/arch/$arch"
  mkdir -p "$arch_dir"
  pkg_file="appimage-${VERSION}-1-${arch}.pkg.tar.zst"
  cp "$PACKAGES_DIR/$pkg_file" "$arch_dir/"
  gpg --batch --yes --local-user "$KEY_FPR" --detach-sign \
    -o "$arch_dir/$pkg_file.sig" "$arch_dir/$pkg_file"
  (cd "$arch_dir" && repo-add --sign --key "$KEY_FPR" appimage.db.tar.gz "$pkg_file")
  # repo-add creates convenience symlinks; publish regular files so every
  # static host (including Cloudflare Pages) serves them unchanged.
  for link in appimage.db appimage.db.sig appimage.files appimage.files.sig; do
    if [ -L "$arch_dir/$link" ]; then
      target="$(readlink -f "$arch_dir/$link")"
      rm "$arch_dir/$link"
      cp "$target" "$arch_dir/$link"
    fi
  done
done

test -s "$SITE_DIR/apt/dists/stable/InRelease"
test -s "$SITE_DIR/rpm/x86_64/repodata/repomd.xml.asc"
test -s "$SITE_DIR/arch/x86_64/appimage.db.tar.gz.sig"
echo "Built repository site in $SITE_DIR"
