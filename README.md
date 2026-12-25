# AppImage

<img src="docs/demo.gif" alt="Terminal demo: install firefox and helium with appimage, list them, then run appimage update" width="720">

**AppImages without the homework.** One small, signed tool installs and updates verified AppImages on Linux — by name, in one command, with the download checked against a signed catalog before it ever touches your disk.

```bash
appimage firefox     # verified install into the current directory
appimage update      # bring every app in this directory up to date
./firefox.AppImage   # just run it
```

No hunting through release pages. No manually comparing checksums. No wondering whether the file you downloaded is the file the publisher intended. No forgetting to update until the old download is months stale.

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

Each one-liner adds the signed repository and installs `appimage`, so `apt upgrade` / `dnf upgrade` / `pacman -Syu` keep it updated. Prefer to read each step first? See [Install](#install) below.

## Why people use AppImage

AppImages are a great idea — portable, self-contained, work on any distro. Managing them by hand is the painful part:

| The manual way | With `appimage` |
| --- | --- |
| Find the right release page, the right build, the right architecture | `appimage firefox` — correct build for your architecture, every time |
| Download it, then copy and check a SHA-256 yourself (if one is even published) | Every byte is verified against the signed catalog's SHA-256 before install |
| Hope the mirror or redirect served the real file | HTTPS-only downloads, on every redirect hop |
| Re-download updates by hand, months later, maybe | `appimage update` refreshes everything in the directory, and reports what changed |
| Accidentally overwrite a local file with a fresh download | Unmanaged or locally modified files are never overwritten |

You keep everything good about AppImages — one file per app, run it from anywhere, delete it and it's gone — and lose the busywork and the risk.

## Features at a glance

- **Verified before it lands.** The catalog is Ed25519-signed and verified against a public key embedded in the binary *before* it is parsed. Each AppImage is then checked against its catalog SHA-256 while downloading, and only moved into place — atomically — once the checksum matches. A corrupt or tampered download never replaces a working app.
- **One command to install, one to update.** `appimage <name>` installs; `appimage update` checks every app you manage in a directory and updates the ones that changed, with a summary (`2 updated, 3 up to date, 0 failed`).
- **Portable and unprivileged.** Apps install into the directory you're in (`~/Apps` is a fine home for them). No `sudo` to install an app, no daemon, no account, no background service. Move the folder, move the apps.
- **It respects your files.** `appimage` refuses to overwrite an AppImage it doesn't manage, one you've modified locally, or one whose upstream project changed underneath you. When in doubt, it says so and stops.
- **Native on every major distro.** The client itself ships as signed `.deb`, `.rpm`, and Arch packages for `amd64`/`arm64` and `x86_64`/`aarch64` — Debian/Ubuntu, Fedora/RHEL, and Arch all install and update it through their normal package manager, alongside everything else (`apt upgrade`, `dnf upgrade`, `pacman -Syu`).
- **One tiny static binary.** A single dependency-free Go binary at `/usr/bin/appimage`. It does not self-update — your package manager stays in charge of the tool that manages your apps.
- **Signed end to end.** APT (`InRelease`/`Release.gpg`), DNF (signed `repomd.xml` and RPMs), and Arch (signed databases and packages) repositories are all GPG-signed, and the catalog your apps are verified against is signed separately. Two independent signatures stand in front of every install.

## Available apps

| Command | App | Upstream |
| --- | --- | --- |
| `appimage firefox` | Firefox (browser) | [pkgforge-dev/Firefox-AppImage](https://github.com/pkgforge-dev/Firefox-AppImage) |
| `appimage helium` | Helium (browser) | [imputnet/helium-linux](https://github.com/imputnet/helium-linux) |
| `appimage motrix` | Motrix (download manager) | [agalwood/Motrix](https://github.com/agalwood/Motrix) |
| `appimage openchamber` | OpenChamber | [openchamber/openchamber](https://github.com/openchamber/openchamber) |
| `appimage opencode` | OpenCode (desktop) | [anomalyco/opencode](https://github.com/anomalyco/opencode) |

Each entry pins the exact version, download URL, and SHA-256 per architecture. The catalog is small and curated on purpose: every app in it is one someone actually vetted and pinned, not a scrape of everything on the internet.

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

Installing writes `<name>.AppImage` and `<name>-meta.json` to the current directory. `appimage update` checks each `*-meta.json` against the catalog and updates apps whose version or hash changed — and tells you exactly what it did: updated, up to date, or failed.

That's the whole interface. Three commands, no config files, nothing to learn.

## How verification works

Every install passes the same three gates:

1. **Signed catalog.** `appimage` fetches the catalog and verifies its Ed25519 signature against the public key embedded in the binary before parsing a single entry. A forged or altered catalog is rejected outright.
2. **Verified download.** The AppImage is fetched over HTTPS only (every redirect hop included), hashed as it streams in, and compared against the SHA-256 pinned in the signed catalog. Mismatch means the download is discarded.
3. **Atomic install.** Downloads land in a temporary file in the target directory and are renamed into place only after verification passes, so an interrupted download can never leave you with a half-written app.

Around those gates: existing files are never clobbered unless `appimage` manages them and they bit-for-bit match what was installed, and a catalog entry that silently switched upstream projects is refused rather than followed.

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

The repository is built and signed locally with Podman and deployed as a static folder to Cloudflare Pages. No CI or release service is used — the private signing key never leaves the maintainer's machine, because no build service ever sees it.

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
main.go                       client binary (with main_test.go)
catalog/                      catalog schema/signing/verification/fetching, catalog URL and embedded public key
store/                        install, update, metadata
cmd/catalog/                  catalog keygen/build/sign tools
apps/<name>/info.json         catalog source of truth
dist/index.json(.sig)         signed catalog
packaging/Containerfile       Podman builder image
packaging/nfpm.yaml           .deb, .rpm, and .pkg.tar.zst package definition
packaging/index.html          Cloudflare Pages landing page
packaging/appimage.list       APT repository configuration
packaging/appimage.repo       DNF repository configuration
packaging/appimage.conf       Arch repository configuration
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
- The repository signing key is used locally only; it is never uploaded to a build service.

Being straight about the limits matters as much as the features: the catalog signature proves the catalog maintainers approved those exact AppImage bytes — it does not prove the upstream project signed them. And like any AppImage, these run unsandboxed with your user privileges: `appimage` makes sure you got the bytes it vetted, not that those bytes are safe to run. Install only apps you trust, from a catalog you trust.

---

**Try it:** install the repository above, `cd ~/Apps`, and run `appimage firefox`. That's the entire onboarding.
