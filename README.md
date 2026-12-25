# AppImage

**AppImages from any source repository, installed and updated with one command.**

Point `appimage` at a repository containing an `appimage.json` manifest — for example `appimage github.com/appimagefinder/opencode` — and it fetches that manifest, downloads the AppImage it pins for your architecture directly from the project's release, verifies its SHA-256, and installs it. `appimage update` re-fetches the same source, so apps stay current without a central catalog.

<img src="demo.gif" alt="Terminal demo: install apps from a source repository with appimage, list them, then run appimage update" width="720">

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

1. You name a source: `appimage github.com/owner/repo`. Also accepted: `owner/repo`, full repository URLs on GitHub, GitLab, Codeberg, and Bitbucket (optionally `@branch`-pinned), or a direct `https://…/appimage.json` URL on any host.
2. `appimage` fetches `appimage.json` from the source's root (`main`, then `master`, unless pinned) and records its exact URL next to the installed app. The manifest carries no app name: the local name is derived automatically from the source (confirmed on a terminal, or set explicitly as `appimage <name>=<source>`), so two sources publishing the same project name never collide — the second gets an owner-qualified name automatically.
3. It downloads the release for your architecture **directly from the manifest's URL** and checks the SHA-256 against the value pinned in the manifest. A mismatch is discarded, never installed.
4. Run `appimage update` whenever you like: every app you've installed in that directory is checked against the manifest at its recorded source, and only the ones that changed are updated.

Apps land in the current directory as `<name>.AppImage` — no `sudo`, no daemon, no account. `appimage` never overwrites a file it doesn't manage or one you've modified, and refuses to silently switch an app to a different source.

## Usage

```bash
cd ~/Apps
appimage github.com/appimagefinder/opencode   # install opencode here (name derived automatically)
./opencode.AppImage                          # run it

appimage cool=github.com/owner/repo          # explicit local name: installs as cool.AppImage
appimage https://example.com/appimage.json   # direct manifest URL on any host

appimage update                              # update everything managed in this directory
```

## Security

- Trust sits with the source you name: whoever controls that repository controls its `appimage.json` — the version, the download URL, and the pinned checksum. Only install from sources you trust; AppImages run unsandboxed with your privileges.
- The recorded source is sticky: updates (and reinstalls) always follow the manifest URL captured at install time, the client refuses to switch sources, everything is HTTPS-only, and downloads are SHA-256-verified and installed atomically. Because the manifest carries no name, a source cannot choose its local filename — the name comes from the source you typed and your confirmation.
- Honest limit: the checksum proves the download matches the manifest, not that the manifest or the AppImage is benign. When a project hosts its own `appimage.json`, trusting it is the same trust as downloading its release directly.

## For maintainers

### Publish an app as a source

Put an `appimage.json` at the root of any repository (GitHub, GitLab, Codeberg, Bitbucket, or anywhere reachable over HTTPS):

```json
{
  "version": "2.6.7",
  "releases": [
    {
      "arch": "x86_64",
      "url": "https://github.com/anomalyco/opencode/releases/download/v2.6.7/opencode-desktop-linux-x86_64.AppImage",
      "sha256": "fb4107af00a74399028f8f3c12e747001c5897c6a40dba08a877c0fd96a276c2"
    },
    {
      "arch": "aarch64",
      "url": "https://github.com/anomalyco/opencode/releases/download/v2.6.7/opencode-desktop-linux-arm64.AppImage",
      "sha256": "a58ad58ba092e8d37c2bced52ab8c5656b278c80474bef8451e3c95a258fced9"
    }
  ]
}
```

- The manifest deliberately has no `name` field: users pick the local app name at install time (automatic by default, or `<name>=<source>`), and it is recorded in their sidecar metadata. The schema is strict — unknown fields, including `name`, are rejected, so publish exactly the fields shown above.
- There is no upstream field either: the source repository you name is the anchor — it is recorded in the metadata (`repo`, plus the exact resolved `source` URL) and updates follow it, refusing to switch sources.
- `releases` holds one entry per architecture (`x86_64`, `aarch64`) with the HTTPS download URL and the SHA-256 of that file.

Keep the manifest current as part of the release process — regenerate the checksums whenever the AppImages change. The manifest may live in the upstream repository itself or in a small wrapper repository pointing at the upstream releases; users install either with `appimage github.com/<owner>/<repo>`.

### Build and deploy the repository

Requirements: Linux and Podman. The signing key lives at `${XDG_CONFIG_HOME:-~/.config}/appimage/repo-signing-key.asc` (mode `600`, never committed or uploaded; override with `REPO_SIGNING_KEY_FILE`):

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

Layout: `main.go` is the CLI; `client/` holds manifest parsing, source resolution, HTTPS fetching, installs, updates, and sidecar metadata; `release/` (with `repo-push.sh`) builds and signs the repositories.
