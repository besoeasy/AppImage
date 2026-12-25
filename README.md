# AppImage

A small, signed app store for Linux AppImages. One static binary installs and updates verified AppImages, and the catalog is just `apps/<name>/info.json` files compiled into a signed `dist/index.json`.

## Install

### Package repository (recommended)

The signed package repository is hosted at <https://appimage.besoeasy.com>. Add it once, then use your normal system updates (`apt upgrade`, `dnf upgrade`, or `pacman -Syu`) to update `appimage` automatically.

Both `x86_64`/`amd64` and `aarch64`/`arm64` are supported.

#### Debian / Ubuntu

```bash
sudo install -d -m 0755 /etc/apt/keyrings
curl -fsSL https://appimage.besoeasy.com/appimage.gpg | gpg --dearmor | sudo tee /etc/apt/keyrings/appimage.gpg >/dev/null
curl -fsSL https://appimage.besoeasy.com/appimage.list | sudo tee /etc/apt/sources.list.d/appimage.list >/dev/null
sudo apt update && sudo apt install -y appimage
```

#### Fedora / RHEL

```bash
sudo curl -fsSL https://appimage.besoeasy.com/appimage.repo -o /etc/yum.repos.d/appimage.repo
sudo dnf install -y appimage
```

#### Arch Linux / Arch Linux ARM

```bash
curl -fsSL https://appimage.besoeasy.com/appimage.gpg -o /tmp/appimage.gpg
sudo pacman-key --add /tmp/appimage.gpg
sudo pacman-key --lsign-key 98FC8466E2868673CBD90CD863C519A4CBF34595
curl -fsSL https://appimage.besoeasy.com/appimage.conf | sudo tee -a /etc/pacman.conf >/dev/null
sudo pacman -Syu appimage
```

Repository signing key fingerprint: `98FC8466E2868673CBD90CD863C519A4CBF34595`.

### Direct package download

These one-line installers download a package to `/tmp` and install it once. They do not add the repository, so use the repository setup above if you want `apt upgrade`, `dnf upgrade`, or `pacman -Syu` to update `appimage`.

#### Debian / Ubuntu (`amd64`)

```bash
curl -fsSL https://github.com/besoeasy/AppImage/releases/latest/download/appimage_amd64.deb -o /tmp/appimage.deb && sudo apt install -y /tmp/appimage.deb
```

#### Fedora / RHEL (`x86_64`)

```bash
curl -fsSL https://github.com/besoeasy/AppImage/releases/latest/download/appimage_x86_64.rpm -o /tmp/appimage.rpm && sudo dnf install -y /tmp/appimage.rpm
```

On ARM, use `appimage_arm64.deb` (Debian/Ubuntu) or `appimage_aarch64.rpm` (Fedora/RHEL). Arch packages are available as `appimage_x86_64.pkg.tar.zst` and `appimage_aarch64.pkg.tar.zst`; install with `sudo pacman -U /tmp/appimage.pkg.tar.zst`. Versioned packages are also available on [Releases](https://github.com/besoeasy/AppImage/releases).

The packages install `/usr/bin/appimage` and are managed by your system package manager.

A user-local binary is also available:

```bash
curl -fsSL https://raw.githubusercontent.com/besoeasy/AppImage/main/install.sh | bash
```

This installs `appimage` to `~/.local/bin/appimage`.

`appimage` does not self-update. Install a newer package from the repository, or rerun the installer to update a user-local client.

## Usage

```text
appimage <app-name>   download and install an app in the current directory
appimage update       update the apps in the current directory
appimage help         show usage and the repository link
```

Installing creates two files in the current directory:

```text
<app-name>.AppImage
<app-name>-meta.json
```

`<app-name>-meta.json` lists the installed app's version, architecture, repository and SHA-256. `appimage update` scans those files in the current directory and updates any app whose catalog hash changed.

Examples:

```bash
cd ~/Apps
appimage opencode
./opencode.AppImage

# later
appimage update
```

## Catalog

Each app is one directory:

```text
apps/
  opencode/
    info.json
```

```json
{
  "name": "opencode",
  "repo": "https://github.com/anomalyco/opencode",
  "releases": [
    {
      "version": "2.6.7",
      "arch": "x86_64",
      "url": "https://github.com/anomalyco/opencode/releases/download/v2.6.7/opencode-desktop-linux-x86_64.AppImage",
      "sha256": "fb4107af00a74399028f8f3c12e747001c5897c6a40dba08a877c0fd96a276c2"
    },
    {
      "version": "2.6.7",
      "arch": "aarch64",
      "url": "https://github.com/anomalyco/opencode/releases/download/v2.6.7/opencode-desktop-linux-arm64.AppImage",
      "sha256": "a58ad58ba092e8d37c2bced52ab8c5656b278c80474bef8451e3c95a258fced9"
    }
  ]
}
```

- The directory name must match `name`.
- Names are lowercase slugs (`a-z`, `0-9`, `-`). `help` and `update` are reserved.
- Supported `arch` values are `x86_64` and `aarch64`; each app may have one release per architecture.
- Release URLs must use `https://`.
- `sha256` is the lowercase 64-character hex digest of the AppImage.

### Building and signing the catalog

The catalog signing key is a base64 Ed25519 seed stored outside the repository. Generate one with the bundled tool:

```bash
go run ./cmd/catalog keygen -out .keys/catalog.key
```

Put the catalog public key in `internal/buildinfo/buildinfo.go` (`CatalogPublicKey`). `.keys/` is gitignored.

Rebuild and sign the catalog after changing any `apps/*/info.json`:

```bash
make catalog CATALOG_KEY=.keys/catalog.key
```

This writes `dist/index.json` and `dist/index.json.sig`. Tests verify that the committed index is signed by the embedded catalog key and matches the current `apps/` files, so a stale catalog fails CI.

## Security

- `index.json` is verified with an Ed25519 signature embedded in the binary before it is parsed.
- AppImages are verified against the signed SHA-256 before installation.
- Only HTTPS URLs are accepted, including every redirect hop.
- Downloads go to a temporary file in the destination directory and are moved into place atomically.
- `appimage` will not overwrite an existing `<name>.AppImage` unless the matching metadata file says it manages that app, and it refuses to overwrite a locally modified AppImage.
- The client has no self-update path. Install updates through your package manager or a newer release package.
- APT repository metadata (`InRelease`/`Release.gpg`), DNF repository metadata (`repomd.xml.asc`), Arch repository databases and packages, and RPM/Arch packages are GPG-signed with the repository key (`98FC8466E2868673CBD90CD863C519A4CBF34595`). Debian packages are verified through the signed APT metadata hashes.

What this means: the catalog signature proves the catalog maintainers approved those exact bytes. It does not prove the upstream project signed them, and AppImages run unsandboxed with your user privileges.

## Development

```bash
go test ./...
go vet ./...
make build          # builds bin/appimage
```

The client is a static Go binary (`CGO_ENABLED=0`) with no runtime dependencies.

### Releases

Releases are triggered manually: open **Actions → Release → Run workflow** and enter a version in `YYYY.MM.DD` format, such as `2026.12.25`. The workflow builds static binaries plus `.deb`, `.rpm`, and `.pkg.tar.zst` packages for `x86_64`/`amd64` and `aarch64`/`arm64`, generates `SHA256SUMS`, and publishes the `<version>` GitHub release, for example tag `2026.12.25`. It also builds signed APT, DNF, and Arch repositories and deploys them to GitHub Pages at `https://appimage.besoeasy.com`.

The workflow requires a `REPO_SIGNING_KEY` repository secret containing the ASCII-armored GPG private key. The matching public key is committed at `packaging/repo-key.gpg`.

### Layout

```text
apps/<name>/info.json       catalog source of truth
dist/index.json(.sig)       generated, signed catalog
cmd/appimage/               client binary
cmd/catalog/                keygen, build, sign, pubkey tools
internal/buildinfo/         URLs and embedded catalog public key
internal/catalog/           catalog schema, signing, verification, fetching
internal/store/             install, update, metadata
packaging/nfpm.yaml         .deb, .rpm, and .pkg.tar.zst package definition
packaging/repo-key.gpg      public repository signing key
packaging/site/             GitHub Pages landing page and package manager configs
scripts/build-repo.sh       builds signed APT, DNF, and Arch repositories
install.sh                  user-local binary installer
```
