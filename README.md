# AppImage

<img src="docs/demo.gif" alt="Terminal demo: install firefox and helium with appimage, list them, then run appimage update" width="720">

A small, signed AppImage store for Linux. One static binary installs and updates verified AppImages such as `firefox`, `helium`, `motrix`, `openchamber`, and `opencode` from a signed catalog.

## Install

Add the signed package repository at <https://appimage.besoeasy.com> (`amd64`/`arm64`, `x86_64`/`aarch64`).

### Debian / Ubuntu

```bash
sudo install -d -m 0755 /etc/apt/keyrings
curl -fsSL https://appimage.besoeasy.com/appimage.gpg | gpg --dearmor | sudo tee /etc/apt/keyrings/appimage.gpg >/dev/null
curl -fsSL https://appimage.besoeasy.com/appimage.list | sudo tee /etc/apt/sources.list.d/appimage.list >/dev/null
sudo apt update && sudo apt install -y appimage
```

### Fedora / RHEL

```bash
sudo curl -fsSL https://appimage.besoeasy.com/appimage.repo -o /etc/yum.repos.d/appimage.repo
sudo dnf install -y appimage
```

### Arch Linux / Arch Linux ARM

```bash
curl -fsSL https://appimage.besoeasy.com/appimage.gpg -o /tmp/appimage.gpg
FPR="$(gpg --show-keys --with-colons /tmp/appimage.gpg | awk -F: '$1=="fpr"{print $10; exit}')"
sudo pacman-key --add /tmp/appimage.gpg
sudo pacman-key --lsign-key "$FPR"
curl -fsSL https://appimage.besoeasy.com/appimage.conf | sudo tee -a /etc/pacman.conf >/dev/null
sudo pacman -Syu appimage
```

After the repository is set up, `apt upgrade`, `dnf upgrade`, and `pacman -Syu` update `appimage` with the rest of your system.

### Direct package download

These installers download a package to `/tmp` and install it once. They do not add the repository, so they do not enable automatic updates.

Debian / Ubuntu (`amd64`):

```bash
curl -fsSL https://appimage.besoeasy.com/download/appimage_amd64.deb -o /tmp/appimage.deb && sudo apt install -y /tmp/appimage.deb
```

Fedora / RHEL (`x86_64`):

```bash
curl -fsSL https://appimage.besoeasy.com/download/appimage_x86_64.rpm -o /tmp/appimage.rpm && sudo dnf install -y /tmp/appimage.rpm
```

Arch Linux (`x86_64`):

```bash
curl -fsSL https://appimage.besoeasy.com/download/appimage_x86_64.pkg.tar.zst -o /tmp/appimage.pkg.tar.zst && sudo pacman -U /tmp/appimage.pkg.tar.zst
```

On ARM, use `appimage_arm64.deb`, `appimage_aarch64.rpm`, or `appimage_aarch64.pkg.tar.zst`.

The packages install `/usr/bin/appimage` and are managed by the system package manager. `appimage` does not self-update.

## Usage

```bash
cd ~/Apps
appimage firefox       # verify and install firefox.AppImage here
appimage helium        # ...and helium.AppImage alongside it
./firefox.AppImage

appimage update        # update every app managed in this directory
appimage help
```

Installing writes `<name>.AppImage` and `<name>-meta.json` to the current directory. `appimage update` checks each `*-meta.json` against the catalog and updates apps whose version or hash changed. Available apps: `firefox`, `helium`, `motrix`, `openchamber`, `opencode`.

## Catalog

Each app is one file, `apps/<name>/info.json`:

```json
{
  "name": "opencode",
  "repo": "https://github.com/anomalyco/opencode",
  "releases": [
    {
      "version": "2.6.7",
      "arch": "x86_64",
      "url": "https://github.com/anomalyco/opencode/releases/download/v2.6.7/opencode-desktop-linux-x86_64.AppImage",
      "sha256": "<64-char lowercase sha256>"
    }
  ]
}
```

Names are lowercase slugs (`help` and `update` are reserved); `arch` is `x86_64` or `aarch64`; URLs must be HTTPS. After editing `apps/`, rebuild and sign the committed catalog:

```bash
make catalog CATALOG_KEY=.keys/catalog.key
```

This writes `dist/index.json` and `dist/index.json.sig`. The Go tests verify that the committed catalog matches `apps/` and verifies against the embedded catalog public key.

## Build and deploy the package repository

The repository is built and signed locally with Podman and deployed as a static folder to Cloudflare Pages. No CI or release service is used.

Requirements:

- Linux
- Podman

The signing key is read from `.keys/repo-signing-key.asc` unless `REPO_SIGNING_KEY_FILE` is set. It must be an ASCII-armored private key with mode `600` or `400`. If it is passphrase-protected, `repo-push.sh` prompts once, or you can set `REPO_KEY_PASSPHRASE`. The key stays local and is never uploaded.

Build a release using today's UTC date, or pass a version in `YYYY.MM.DD` format:

```bash
./repo-push.sh
./repo-push.sh 2026.12.25
```

`repo-push.sh` builds the Podman image from `packaging/Containerfile`, then runs tests, builds static clients and `.deb`/`.rpm`/`.pkg.tar.zst` packages for both architectures, signs APT/DNF/Arch repository metadata and packages, and writes the complete deployment folder to `public/`.

Deploy `public/` to Cloudflare Pages, for example:

```bash
npx wrangler pages deploy public --project-name appimage
```

The output folder contains the repository at `/apt`, `/rpm`, `/arch`, package-manager config files, the exported public key at `/appimage.gpg`, the landing page, and stable package downloads under `/download/`. `public/` is gitignored.

The repository signing public key is exported from the private key during every build, so there is no separate committed public-key file to update after a key change.

## Development

```bash
go test ./...
go vet ./...
make build                                   # bin/appimage
```

### Layout

```text
apps/<name>/info.json         catalog source of truth
dist/index.json(.sig)         signed catalog
cmd/appimage/                 client binary
cmd/catalog/                  catalog keygen/build/sign tools
internal/buildinfo/           URLs and embedded catalog public key
internal/catalog/             catalog schema/signing/verification/fetching
internal/store/               install, update, metadata
packaging/Containerfile       Podman builder image
packaging/nfpm.yaml           .deb, .rpm, and .pkg.tar.zst package definition
packaging/site/               Cloudflare Pages landing page and package configs
scripts/build-repo.sh         builds signed APT, DNF, and Arch repositories
scripts/container-build.sh    in-container test/build/package/sign entrypoint
repo-push.sh                  local Podman build entrypoint
```

## Security

- The embedded Ed25519 public key verifies `dist/index.json.sig` against `dist/index.json` before parsing the catalog.
- AppImage downloads must use HTTPS on every redirect hop, and each AppImage is verified against the signed SHA-256 before an atomic move into place.
- Existing unmanaged or locally modified AppImages are never overwritten.
- APT metadata is GPG-signed (`InRelease` and `Release.gpg`); DNF metadata (`repomd.xml.asc`) and RPM packages are GPG-signed; Arch repository databases and packages are GPG-signed. Debian packages are verified through the signed APT metadata hashes.
- The client has no self-update path.

The catalog signature proves the catalog maintainers approved those exact AppImage bytes. It does not prove the upstream project signed them, and AppImages run unsandboxed with your user privileges.
