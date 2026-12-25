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

### Install

Debian / Ubuntu:

```bash
# Install prerequisites (works as root or with sudo)
if [ "$(id -u)" -eq 0 ]; then SUDO=; else SUDO=sudo; fi
$SUDO apt update && $SUDO apt install -y curl gpg ca-certificates
$SUDO install -d -m 0755 /etc/apt/keyrings
curl -fsSL https://appimage.besoeasy.com/appimage.gpg | gpg --dearmor | $SUDO tee /etc/apt/keyrings/appimage.gpg >/dev/null
curl -fsSL https://appimage.besoeasy.com/appimage.list | $SUDO tee /etc/apt/sources.list.d/appimage.list >/dev/null
$SUDO apt update && $SUDO apt install -y appimage
```

Fedora / RHEL:

```bash
# Install prerequisites (works as root or with sudo)
if [ "$(id -u)" -eq 0 ]; then SUDO=; else SUDO=sudo; fi
$SUDO dnf install -y curl
$SUDO curl -fsSL https://appimage.besoeasy.com/appimage.repo -o /etc/yum.repos.d/appimage.repo
$SUDO dnf install -y appimage
```

Arch Linux / Arch Linux ARM:

```bash
# Install prerequisites (works as root or with sudo)
if [ "$(id -u)" -eq 0 ]; then SUDO=; else SUDO=sudo; fi
$SUDO pacman -Sy --needed --noconfirm curl gnupg
curl -fsSL https://appimage.besoeasy.com/appimage.gpg -o /tmp/appimage.gpg
FPR="$(gpg --show-keys --with-colons /tmp/appimage.gpg | awk -F: '$1=="fpr"{print $10; exit}')"
$SUDO pacman-key --add /tmp/appimage.gpg
$SUDO pacman-key --lsign-key "$FPR"
curl -fsSL https://appimage.besoeasy.com/appimage.conf | $SUDO tee -a /etc/pacman.conf >/dev/null
$SUDO pacman -Syu --noconfirm appimage
```

Each block adds the signed repository and installs `appimage`, so `apt upgrade` / `dnf upgrade` / `pacman -Syu` keep it updated.

## How it works

1. You name an app: `appimage firefox`.
2. `appimage` downloads it **directly from the project's GitHub release** for your architecture — nothing is mirrored or re-hosted.
3. The app's entry is fetched from this GitHub repository over HTTPS, and the download's SHA-256 is checked against the pinned value before install. A mismatch is discarded, never installed.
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

## Security

- The catalog is fetched over HTTPS from this GitHub repository; downloads are HTTPS-only and SHA-256-verified against the pinned checksums, installed atomically.
- APT, DNF, and Arch repositories are GPG-signed, and `appimage` updates through your package manager — it never self-updates.
- Honest limit: trust sits with this repository — whoever can commit the catalog decides what's pinned, and the signature chain is GitHub over HTTPS, nothing more. AppImages run unsandboxed with your privileges, so only install apps you trust.

## For maintainers

### Add an app

Create `apps/<name>/info.json` with the upstream repo, its version, and, per architecture, the GitHub release URL and its SHA-256. Clients fetch that file directly from this repository; the tests validate every committed entry.

### Build and deploy the repository

Requirements: Linux and Podman. The signing key lives at `.keys/repo-signing-key.asc` (mode `600`, never committed or uploaded):

```bash
./repo-push.sh
```

Version scheme: `X.YYMM.Z` where `X` is the manual major, `YYMM` is the UTC year+month (e.g. `2612` = 2026-12), and `Z` is UTC minutes since the start of that month. The version is monotonic and used for both the package and the binary (`appimage --version`).

This tests, builds, and signs everything for both architectures, writing a static site to `public/`. Deploy that folder to any static host.

### Development

```bash
go test ./...
go vet ./...
make build                # bin/appimage
```

Layout: `main.go` is the client; `catalog/` holds the catalog logic (per-app `apps/<name>/info.json` fetched over HTTPS); `store/` installs and updates; `packaging/`, `scripts/`, and `repo-push.sh` build and sign the repositories.
