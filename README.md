# AppImage

**Verified AppImages for Linux, installed and updated with one command.**

Get AppImages directly from their open-source projects on GitHub — no mirrors, no re-uploads. Every app is checked by a maintainer and pinned to an exact version and checksum, verified again on your machine before install, and kept up to date with `appimage update`.

<img src="docs/demo.gif" alt="Terminal demo: install firefox and helium with appimage, list them, then run appimage update" width="720">

## Supported operating systems

| Operating system | How you get `appimage` | Architectures |
| --- | --- | --- |
| Debian / Ubuntu | Signed APT repository (`.deb`) | `amd64`, `arm64` |
| Fedora / RHEL | Signed DNF repository (`.rpm`) | `x86_64`, `aarch64` |
| Arch Linux / Arch Linux ARM | Signed pacman repository | `x86_64`, `aarch64` |

### Install in one line

Debian / Ubuntu:

```bash
sudo install -d -m 0755 /etc/apt/keyrings && curl -fsSL https://appimage.besoeasy.com/appimage.gpg | gpg --dearmor | sudo tee /etc/apt/keyrings/appimage.gpg >/dev/null && curl -fsSL https://appimage.besoeasy.com/appimage.list | sudo tee /etc/apt/sources.list.d/appimage.list >/dev/null && sudo apt update && sudo apt install -y appimage
```

Fedora / RHEL:

```bash
sudo curl -fsSL https://appimage.besoeasy.com/appimage.repo -o /etc/yum.repos.d/appimage.repo && sudo dnf install -y appimage
```

Arch Linux / Arch Linux ARM:

```bash
curl -fsSL https://appimage.besoeasy.com/appimage.gpg -o /tmp/appimage.gpg && FPR="$(gpg --show-keys --with-colons /tmp/appimage.gpg | awk -F: '$1=="fpr"{print $10; exit}')" && sudo pacman-key --add /tmp/appimage.gpg && sudo pacman-key --lsign-key "$FPR" && curl -fsSL https://appimage.besoeasy.com/appimage.conf | sudo tee -a /etc/pacman.conf >/dev/null && sudo pacman -Syu appimage
```

Each one-liner adds the signed repository and installs `appimage`, so `apt upgrade` / `dnf upgrade` / `pacman -Syu` keep it updated.

## How it works

1. You name an app: `appimage firefox`.
2. `appimage` downloads it **directly from the project's GitHub release** for your architecture — nothing is mirrored or re-hosted.
3. Before anything is installed, the signed catalog is verified (Ed25519) and the download's SHA-256 is checked against the pinned value. A mismatch is discarded, never installed.
4. Run `appimage update` whenever you like: every app you've installed in that directory is checked against the catalog, and only the ones that changed are updated.

Apps land in the current directory as `<name>.AppImage` — no `sudo`, no daemon, no account. `appimage` never overwrites a file it doesn't manage or one you've modified.

## Usage

```bash
cd ~/Apps
appimage firefox       # install firefox here
appimage helium        # ...and helium alongside it
./firefox.AppImage     # run it

appimage update        # update everything managed in this directory
```

## Available apps

- `firefox` — [pkgforge-dev/Firefox-AppImage](https://github.com/pkgforge-dev/Firefox-AppImage)
- `helium` — [imputnet/helium-linux](https://github.com/imputnet/helium-linux)
- `motrix` — [agalwood/Motrix](https://github.com/agalwood/Motrix)
- `openchamber` — [openchamber/openchamber](https://github.com/openchamber/openchamber)
- `opencode` — [anomalyco/opencode](https://github.com/anomalyco/opencode)

## Security

- The catalog is Ed25519-signed and verified against a key embedded in the binary before parsing; downloads are HTTPS-only and SHA-256-verified, installed atomically.
- APT, DNF, and Arch repositories are GPG-signed, and `appimage` updates through your package manager — it never self-updates.
- Honest limit: the signature proves the maintainers approved those exact bytes, not that upstream signed them. AppImages run unsandboxed with your privileges, so only install apps you trust.

## For maintainers

### Add an app

Create `apps/<name>/info.json` with the upstream repo and, per architecture, the GitHub release URL and its SHA-256. Then rebuild and sign the catalog:

```bash
make catalog CATALOG_KEY=.keys/catalog.key
```

This writes `dist/index.json` and `dist/index.json.sig`; the tests fail if the committed catalog doesn't match `apps/` and verify against the embedded key.

### Build and deploy the repository

Requirements: Linux and Podman. The signing key lives at `.keys/repo-signing-key.asc` (mode `600`, never committed or uploaded):

```bash
./repo-push.sh            # or ./repo-push.sh YYYY.MM.DD
```

This tests, builds, and signs everything for both architectures, writing a static site to `public/`. Deploy that folder to any static host.

### Development

```bash
go test ./...
go vet ./...
make build                # bin/appimage
```

Layout: `main.go` is the client; `catalog/` holds the signed-catalog logic; `store/` installs and updates; `cmd/catalog/` is the signing tool; `packaging/`, `scripts/`, and `repo-push.sh` build and sign the repositories.
