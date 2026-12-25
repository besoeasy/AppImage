# AppImage

A small, signed app store for Linux AppImages. One static binary installs and updates verified AppImages, and the catalog is just `apps/<name>/info.json` files compiled into a signed `dist/index.json`.

## Install

### Debian / Ubuntu (`amd64`)

```bash
curl -fsSL https://github.com/besoeasy/AppImage/releases/latest/download/appimage_amd64.deb -o /tmp/appimage.deb && sudo apt install -y /tmp/appimage.deb
```

### Fedora / RHEL (`x86_64`)

```bash
curl -fsSL https://github.com/besoeasy/AppImage/releases/latest/download/appimage_x86_64.rpm -o /tmp/appimage.rpm && sudo dnf install -y /tmp/appimage.rpm
```

On ARM, use `appimage_arm64.deb` (Debian/Ubuntu) or `appimage_aarch64.rpm` (Fedora/RHEL). Versioned packages are also available on [Releases](https://github.com/besoeasy/AppImage/releases).

The packages install `/usr/bin/appimage` and are managed by your system package manager.

A user-local binary is also available:

```bash
curl -fsSL https://raw.githubusercontent.com/besoeasy/AppImage/main/install.sh | bash
```

This installs `appimage` to `~/.local/bin/appimage`.

`appimage` does not self-update. Install a newer package or rerun the installer to update the client itself.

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

What this means: the catalog signature proves the catalog maintainers approved those exact bytes. It does not prove the upstream project signed them, and AppImages run unsandboxed with your user privileges.

## Development

```bash
go test ./...
go vet ./...
make build          # builds bin/appimage
```

The client is a static Go binary (`CGO_ENABLED=0`) with no runtime dependencies.

### Releases

Releases are triggered manually: open **Actions → Release → Run workflow** and enter a version in `YYYY.MM.DD` format, such as `2026.12.25`. The workflow builds static binaries plus `.deb` and `.rpm` packages for `x86_64` and `aarch64`, generates `SHA256SUMS`, and publishes the `<version>` GitHub release, for example tag `2026.12.25`. No repository secret is needed.

### Layout

```text
apps/<name>/info.json       catalog source of truth
dist/index.json(.sig)       generated, signed catalog
cmd/appimage/               client binary
cmd/catalog/                keygen, build, sign, pubkey tools
internal/buildinfo/         URLs and embedded catalog public key
internal/catalog/           catalog schema, signing, verification, fetching
internal/store/             install, update, metadata
packaging/nfpm.yaml         .deb and .rpm package definition
install.sh                  user-local binary installer
```
