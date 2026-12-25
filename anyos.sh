#!/usr/bin/env bash
set -euo pipefail

REPO="besoeasy/AppImage"
BIN_DIR="${HOME}/.local/bin"
TARGET="${BIN_DIR}/appimage"

if [ "$(uname -s)" != "Linux" ]; then
  echo "appimage only supports Linux." >&2
  exit 1
fi

case "$(uname -m)" in
  x86_64|amd64) arch="x86_64" ;;
  aarch64|arm64) arch="aarch64" ;;
  *)
    echo "Unsupported architecture: $(uname -m)" >&2
    exit 1
    ;;
esac

url="https://github.com/${REPO}/releases/latest/download/appimage-linux-${arch}"
mkdir -p "${BIN_DIR}"
tmp="$(mktemp "${BIN_DIR}/.appimage.XXXXXX")"
trap 'rm -f "${tmp}"' EXIT

echo "Downloading appimage for ${arch}..."
if ! curl -fsSL --retry 3 --connect-timeout 15 "${url}" -o "${tmp}"; then
  echo "Could not download ${url}. Has a release been published?" >&2
  exit 1
fi

magic="$(od -An -tx1 -N4 "${tmp}" | tr -d ' \n')"
if [ "${magic}" != "7f454c46" ]; then
  echo "Downloaded file is not an ELF binary." >&2
  exit 1
fi

chmod 0755 "${tmp}"
mv -f "${tmp}" "${TARGET}"
trap - EXIT

echo "Installed ${TARGET}."
case ":${PATH}:" in
  *":${BIN_DIR}:"*) ;;
  *) echo "Note: ${BIN_DIR} is not in your PATH. Add it to run 'appimage' directly." ;;
esac
