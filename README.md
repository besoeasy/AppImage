<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/banner-dark.png">
    <source media="(prefers-color-scheme: light)" srcset="assets/banner-light.png">
    <img src="assets/banner-light.png" alt="appimage — Verified AppImages for Linux, installed and updated with one command" width="860">
  </picture>
</p>

<p align="center">
  <a href="https://appimage.besoeasy.com"><img alt="website" src="https://img.shields.io/badge/site-appimage.besoeasy.com-e8e8e8?style=flat-square&labelColor=0f0f0f"></a>
  <img alt="platform" src="https://img.shields.io/badge/platform-linux%20%C2%B7%20x86__64%20%C2%B7%20aarch64-e8e8e8?style=flat-square&labelColor=0f0f0f">
  <img alt="install" src="https://img.shields.io/badge/install-apt%20%C2%B7%20dnf%20%C2%B7%20pacman-e8e8e8?style=flat-square&labelColor=0f0f0f">
  <img alt="binary" src="https://img.shields.io/badge/binary-single%20static%20%C2%B7%20~7%20MB-e8e8e8?style=flat-square&labelColor=0f0f0f">
</p>

<p align="center">
  <a href="#quick-start">Quick start</a> &nbsp;·&nbsp;
  <a href="#why-appimage">Why appimage</a> &nbsp;·&nbsp;
  <a href="#usage">Usage</a> &nbsp;·&nbsp;
  <a href="#how-it-works">How it works</a> &nbsp;·&nbsp;
  <a href="#security">Security</a> &nbsp;·&nbsp;
  <a href="#for-maintainers">For maintainers</a>
</p>

AppImages are easy to run and hard to keep current: when a new release comes out you have to find the release page, download the file again, make it executable, and delete the old one. `appimage` replaces all of that. You name a source once, and from then on `appimage update` keeps that app up to date.

There is no store and no account. Any repository with an `appimage.json` file is a source, a few apps can also be installed by short name from the manifests maintained in [`listings/`](listings/), and every download is checked against the SHA-256 checksum that source publishes.

<p align="center">
  <img src="assets/demo.gif" alt="Terminal demo: install opencode and openchamber from their repositories, then update both with appimage update" width="760">
</p>

## Quick start

### 1. Install `appimage`

Pick your distribution. Each block adds a signed package repository, so your normal system upgrade (`apt upgrade`, `dnf upgrade`, `pacman -Syu`) keeps `appimage` up to date.

<details open>
<summary><strong>Debian / Ubuntu</strong> (amd64, arm64)</summary>

```bash
# Install prerequisites (works as root or with sudo)
if [ "$(id -u)" -eq 0 ]; then SUDO=; else SUDO=sudo; fi
$SUDO apt update && $SUDO apt install -y curl gpg ca-certificates
$SUDO install -d -m 0755 /etc/apt/keyrings
curl -fsSL https://appimage.besoeasy.com/appimage.gpg | gpg --dearmor | $SUDO tee /etc/apt/keyrings/appimage.gpg >/dev/null
curl -fsSL https://appimage.besoeasy.com/appimage.list | $SUDO tee /etc/apt/sources.list.d/appimage.list >/dev/null
$SUDO apt update && $SUDO apt install -y appimage
```

</details>

<details>
<summary><strong>Fedora / RHEL</strong> (x86_64, aarch64)</summary>

```bash
# Install prerequisites (works as root or with sudo)
if [ "$(id -u)" -eq 0 ]; then SUDO=; else SUDO=sudo; fi
$SUDO dnf install -y curl
$SUDO curl -fsSL https://appimage.besoeasy.com/appimage.repo -o /etc/yum.repos.d/appimage.repo
$SUDO dnf install -y appimage
```

</details>

<details>
<summary><strong>Arch Linux / Arch Linux ARM</strong> (x86_64, aarch64)</summary>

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

</details>

**Other distributions:** the same packages are published at `https://appimage.besoeasy.com/download/` (`appimage_amd64.deb`, `appimage_x86_64.rpm`, `appimage_x86_64.pkg.tar.zst`, and matching `arm64` / `aarch64` files) with a `SHA256SUMS` file. Download the one for your system and check it before installing it with your package manager:

```bash
curl -fsSLO https://appimage.besoeasy.com/download/appimage_amd64.deb
curl -fsSLO https://appimage.besoeasy.com/download/SHA256SUMS
sha256sum --ignore-missing -c SHA256SUMS
```

### 2. Install an app

```bash
mkdir -p ~/Apps && cd ~/Apps
appimage opencode
appimage openchamber
./opencode.AppImage
```

In a terminal, `appimage` confirms the app name, then shows the download and the checksum result:

```text
~/Apps $ appimage opencode
App name [opencode]:
opencode 2.6.7 · x86_64
  repo    https://github.com/besoeasy/AppImage
  manifest https://raw.githubusercontent.com/besoeasy/AppImage/main/listings/opencode.json
  source  opencode-desktop-linux-x86_64.AppImage · github.com
  █████████████████████████████████████  100%  187.7 MiB / 187.7 MiB  28.7 MiB/s
  ✓ SHA-256 verified  fb4107af00a7…
opencode: installed 2.6.7
```

Press <kbd>Enter</kbd> to accept the suggested name, or type one of your own. When `appimage` is not attached to a terminal, for example inside a script, it uses the suggested name without asking.

### 3. Update your apps

```bash
cd ~/Apps
appimage update
```

```text
~/Apps $ appimage update
Updating 2 app(s) in /home/you/Apps
openchamber: up to date (2.12.0)
opencode: up to date (2.6.7)
App summary: 0 updated, 2 up to date, 0 failed.
```

## Why appimage

| **Any repository is a source** | **Every download is verified** | **Direct from the project** |
| :---: | :---: | :---: |
| GitHub, GitLab, Codeberg, Bitbucket, or any URL over HTTPS. There is no store to join and nobody has to approve an app before you can install it. | A download must match the SHA-256 checksum in the source's `appimage.json`. If it doesn't, it is discarded and never installed. | `appimage` downloads from the URL in the manifest, usually the project's own release page. Nothing is re-hosted or proxied. |

| **Nothing runs in the background** | **Updates are safe to interrupt** | **Small and self-contained** |
| :---: | :---: | :---: |
| No daemon, no root and no account. Apps are ordinary files in a folder you choose. | A new version is written to a temporary file and moved into place only after it has been verified. | A single static binary of roughly 7 MB, written in Go with no third-party dependencies. |

Scripts are first-class citizens too: you get live progress in a terminal, plain text when the output is piped, and `NO_COLOR` is respected.

## Usage

| Command | What it does |
| --- | --- |
| `appimage <source>` | Installs the app published at `<source>` into the current directory |
| `appimage <name>=<source>` | Same, but installs it as `<name>.AppImage` |
| `appimage update` | Updates every app installed in the current directory |
| `appimage help` | Shows usage |
| `appimage --version` | Prints the version |

### Ways to name a source

| You type | Meaning |
| --- | --- |
| `opencode` | A short name resolved from this project's [`listings/`](listings/) folder (currently `opencode` and `openchamber`) |
| `github.com/owner/repo` | A repository on GitHub, GitLab, Codeberg or Bitbucket |
| `owner/repo` | Shorthand for a GitHub repository |
| `github.com/owner/repo@branch` | Reads the manifest from one branch. Without it, `main` is tried, then `master` |
| `https://example.com/path/appimage.json` | A manifest hosted anywhere over HTTPS |
| `https://github.com/owner/repo/blob/main/appimage.json` | The file URL copied from a repository's web interface |

### App names

The manifest does not contain a name, so the name of the file on your computer is up to you.

- By default the name comes from the source: `appimage opencode` or `appimage github.com/anomalyco/opencode` installs `opencode.AppImage`.
- To choose your own, put it before the source: `appimage editor=appimagefinder/opencode` installs `editor.AppImage`.
- If another app in the folder already uses that name, `appimage` offers a longer name such as `appimagefinder-opencode`, or asks you for one.
- Names use lowercase letters, digits and hyphens.

### What gets installed

An app named `opencode` is two files in the current directory:

```text
opencode.AppImage      the app itself, ready to run
opencode-meta.json     where it came from: source, version, architecture and checksum
```

Nothing is written anywhere else. To remove an app, delete both of its files.

## How it works

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/flow-dark.png">
    <source media="(prefers-color-scheme: light)" srcset="assets/flow-light.png">
    <img src="assets/flow-light.png" alt="Get the manifest, check the manifest, verify the download, install and record the source; appimage update re-reads the recorded manifest" width="860">
  </picture>
</p>

1. **Get the manifest.** `appimage` fetches `appimage.json` from the source you named, or `listings/<name>.json` for a short name. It lists the current version and, for each architecture, the download URL and SHA-256 checksum of the AppImage.
2. **Check the manifest.** Before anything is downloaded, the manifest must be well-formed: no unknown fields, HTTPS URLs without credentials, a valid checksum, and a release for your computer (`x86_64` or `aarch64`).
3. **Verify the download.** The AppImage is downloaded over HTTPS and hashed as it arrives. If the hash differs from the one in the manifest, the download is discarded.
4. **Remember the source.** The exact address of the manifest is stored next to the app. When you run `appimage update`, it is read again for every app in the folder, and only apps whose checksum has changed are downloaded again.

## Security

### What `appimage` refuses to do

- Install a download that does not match the checksum in the manifest.
- Leave a half-downloaded file in place. A new version is moved into place only after it has been verified.
- Download over plain HTTP, including redirects.
- Overwrite a file it did not install, or one that you have changed since installing it.
- Switch an app to a source other than the one it was installed from.
- Write anything outside the current directory.
- Let one failing app stop the others during `appimage update`.

### What it cannot protect you from

> [!IMPORTANT]
> A checksum proves that a download matches the manifest. It does not prove that the manifest or the app is safe. Whoever controls the source repository decides which version you get, so only install from sources you trust. AppImages run with your user's privileges and are not sandboxed.

## Troubleshooting

| Message | What to do |
| --- | --- |
| `no appimage.json found in source` | The repository has no manifest. See [Publish your app](#publish-your-app). |
| `no listing found for "<name>"` | The short name is not in [`listings/`](listings/). Use `owner/repo` or a manifest URL instead. |
| `has no release for x86_64` | The source does not publish an AppImage for your computer's architecture. |
| `was modified since installation; refusing to overwrite` | You changed the AppImage after installing it. Delete `<name>.AppImage` and `<name>-meta.json`, then install it again. |
| `refusing to switch sources` | You are installing from a different source than before. Delete `<name>.AppImage` and `<name>-meta.json`, then install it again. |
| `already exists and is not managed by appimage` | A file with that name is already in the folder. Move it, remove it, or install under another name. |
| The AppImage does not start and mentions FUSE | Many AppImages need FUSE to run. Install it (`sudo apt install libfuse2` on Debian and Ubuntu) or start the app with `--appimage-extract-and-run`. |

## For maintainers

### Short-name listings

Short names such as `appimage opencode` resolve to `<name>.json` in [`listings/`](listings/). Each file uses the same schema as an `appimage.json` and is fetched from `raw.githubusercontent.com/besoeasy/AppImage/main/listings/<name>.json` on the `main` branch.

These listings exist for projects that do not publish their own `appimage.json` yet. When a project starts publishing one, new installs can use its repository source directly; keep or refresh the listing for installs that already follow it, or remove it if those installs should no longer be updated.

### Publish your app

Add an `appimage.json` file to the root of your repository. That is the whole integration: there is no account, no submission process and no change to how you release your AppImages.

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

To get a checksum, run `sha256sum` on the file you published:

```bash
sha256sum myapp-1.2.3-x86_64.AppImage
```

The rules are strict, so publish exactly the fields shown above:

- `version` is the version string that users see when they install or update.
- `releases` has one entry per architecture. `arch` is `x86_64` or `aarch64`, `url` is an HTTPS link to the AppImage, and `sha256` is its checksum.
- Unknown fields are rejected, including a `name`. Users choose the local name when they install.
- Update the file whenever you publish a new AppImage. Your users receive the new version the next time they run `appimage update`.

You do not have to be the author of an app to publish a manifest. If a project you like does not have one, create a small repository with an `appimage.json` that points to its releases. Anyone can then install it with `appimage github.com/<you>/<repo>`.

### Build and publish the package repositories

Requirements: Linux and Podman. The signing key lives at `${XDG_CONFIG_HOME:-~/.config}/appimage/repo-signing-key.asc` (mode `600`, never committed or uploaded; override with `REPO_SIGNING_KEY_FILE`):

```bash
./repo-push.sh
```

Version scheme: `X.YYMM.Z` where `X` is the manual major, `YYMM` is the UTC year and month (for example `2612` for 2026-12), and `Z` is the number of UTC minutes since the start of that month. The version is monotonic and is used for both the package and the binary (`appimage --version`).

This tests, builds and signs everything for both architectures, and writes a static site to `public/`. Deploy that folder to any static host.

### Development

```bash
go test ./...
go vet ./...
make build                # bin/appimage
```

`main.go` is the command-line interface. `client/` handles sources, manifests, downloads, verification, updates and metadata. `listings/` holds the short-name manifests. `release/`, together with `repo-push.sh`, builds and signs the package repositories. `assets/` holds the images used in this README.

---

<p align="center">
  <a href="https://appimage.besoeasy.com">appimage.besoeasy.com</a> &nbsp;·&nbsp;
  <a href="https://github.com/besoeasy/AppImage">github.com/besoeasy/AppImage</a>
  <br>
  <sub><code>appimage</code> is an independent project and is not affiliated with the <a href="https://appimage.org">AppImage project</a>.</sub>
</p>
