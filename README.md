# AppImage

<img src="docs/demo.gif" alt="Terminal demo: install firefox and helium with appimage, list them, then run appimage update" width="720">

A small, signed AppImage store for Linux. One static binary installs and updates verified AppImages such as `firefox`, `helium`, `motrix`, `openchamber`, and `opencode` from a signed catalog.

## Install

User-local binary (no package manager):

```bash
curl -fsSL https://raw.githubusercontent.com/besoeasy/AppImage/main/anyos.sh | bash
```

Or add the signed package repository at <https://appimage.besoeasy.com> (`amd64`/`arm64`):

```bash
# Debian / Ubuntu
sudo install -d -m 0755 /etc/apt/keyrings
curl -fsSL https://appimage.besoeasy.com/appimage.gpg | gpg --dearmor | sudo tee /etc/apt/keyrings/appimage.gpg >/dev/null
curl -fsSL https://appimage.besoeasy.com/appimage.list | sudo tee /etc/apt/sources.list.d/appimage.list >/dev/null
sudo apt update && sudo apt install -y appimage

# Fedora / RHEL
sudo curl -fsSL https://appimage.besoeasy.com/appimage.repo -o /etc/yum.repos.d/appimage.repo
sudo dnf install -y appimage

# Arch Linux
curl -fsSL https://appimage.besoeasy.com/appimage.gpg -o /tmp/appimage.gpg
sudo pacman-key --add /tmp/appimage.gpg
sudo pacman-key --lsign-key 98FC8466E2868673CBD90CD863C519A4CBF34595
curl -fsSL https://appimage.besoeasy.com/appimage.conf | sudo tee -a /etc/pacman.conf >/dev/null
sudo pacman -Syu appimage
```

Direct `.deb`, `.rpm`, and `.pkg.tar.zst` packages are on [Releases](https://github.com/besoeasy/AppImage/releases). Repository key fingerprint: `98FC8466E2868673CBD90CD863C519A4CBF34595`.

## Usage

```bash
cd ~/Apps
appimage firefox       # verify and install firefox.AppImage here
appimage helium        # ...and helium.AppImage alongside it
./firefox.AppImage

appimage update        # update every app managed in this directory
appimage help
```

Installing writes `<name>.AppImage` and `<name>-meta.json` to the current directory. `appimage update` checks each `*-meta.json` against the catalog and updates apps whose version or hash changed. Available apps: `firefox`, `helium`, `motrix`, `openchamber`, `opencode`. `appimage` does not self-update; update it through your package manager or reinstall.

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

Names are lowercase slugs (`help` and `update` are reserved); `arch` is `x86_64` or `aarch64`; URLs must be HTTPS. After editing `apps/`, rebuild the signed catalog:

```bash
make catalog CATALOG_KEY=.keys/catalog.key
```

This writes `dist/index.json` and `dist/index.json.sig`; CI checks that they match `apps/`.

## Development

```bash
go test ./...
go vet ./...
make build                                   # bin/appimage
```

- `cmd/appimage/` client · `cmd/catalog/` catalog tools · `internal/catalog/` schema and signatures · `internal/store/` install and update
- `anyos.sh` user-local installer · `packaging/` nfpm config, repository key, and Pages site · `scripts/build-repo.sh` builds signed APT, DNF, and Arch repositories
- Release workflow: **Actions → Release → Run workflow**, version `YYYY.MM.DD`; requires the `REPO_SIGNING_KEY` secret.

## Security

- The embedded Ed25519 key verifies `dist/index.json` before parsing.
- Downloads must use HTTPS on every redirect hop, and the AppImage is checked against the signed SHA-256 before an atomic move into place.
- Existing unmanaged or locally modified AppImages are never overwritten.

The catalog signature proves the catalog maintainers approved those exact bytes, not that the upstream project signed them. AppImages run unsandboxed with your user privileges.
