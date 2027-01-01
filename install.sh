#!/usr/bin/env sh
# Bootstrap installer for opencode-kit release binaries.
set -eu

REPO="cggherasim/opencode-kit"
RELEASES_BASE="${OPENCODE_KIT_RELEASE_BASE_URL:-https://github.com/${REPO}/releases}"
VERSION=""
DEST_DIR="${HOME}/.local/bin"
DRY_RUN="false"

usage() {
  cat <<'EOF'
opencode-kit binary installer

Usage:
  install.sh [options]

Options:
  --version TAG    Install a specific release tag
  --dir DIR        Install directory (default: ~/.local/bin)
  --dry-run        Show planned actions without changing files
  --help, -h       Show this help

Environment:
  OPENCODE_KIT_INSTALL_DIR        Alternative default install directory
  OPENCODE_KIT_RELEASE_BASE_URL   Release base URL (default: GitHub releases)
EOF
}

say() { printf '%s\n' "$*"; }
die() { printf 'ERROR: %s\n' "$*" >&2; exit 1; }

if [ -n "${OPENCODE_KIT_INSTALL_DIR:-}" ]; then
  DEST_DIR="${OPENCODE_KIT_INSTALL_DIR}"
fi

while [ "$#" -gt 0 ]; do
  case "$1" in
    --version)
      shift
      [ "$#" -gt 0 ] || die "--version requires a tag"
      VERSION="$1"
      ;;
    --version=*)
      VERSION="${1#--version=}"
      ;;
    --dir)
      shift
      [ "$#" -gt 0 ] || die "--dir requires a directory"
      DEST_DIR="$1"
      ;;
    --dir=*)
      DEST_DIR="${1#--dir=}"
      ;;
    --dry-run)
      DRY_RUN="true"
      ;;
    --help|-h)
      usage
      exit 0
      ;;
    *)
      die "unknown option: $1"
      ;;
  esac
  shift
done

[ -n "$DEST_DIR" ] || die "install directory is empty"

case "$(uname -s)" in
  Linux) os="linux" ;;
  Darwin) os="darwin" ;;
  *) die "unsupported operating system: $(uname -s)" ;;
esac

case "$(uname -m)" in
  x86_64|amd64) arch="amd64" ;;
  arm64|aarch64) arch="arm64" ;;
  *) die "unsupported architecture: $(uname -m)" ;;
esac

if command -v curl >/dev/null 2>&1; then
  downloader="curl"
elif command -v wget >/dev/null 2>&1; then
  downloader="wget"
else
  die "curl or wget is required"
fi

fetch() {
  if [ "$downloader" = "curl" ]; then
    curl -fsSL "$1" -o "$2"
  else
    wget -qO "$2" "$1"
  fi
}

resolve_latest() {
  if [ "$downloader" = "curl" ]; then
    latest_url="$(curl -fsSLI -o /dev/null -w '%{url_effective}' "${RELEASES_BASE}/latest" 2>/dev/null || true)"
  else
    latest_url="$(wget --max-redirect=0 --server-response -O /dev/null "${RELEASES_BASE}/latest" 2>&1 | sed -n 's/^[[:space:]][[:space:]]*[Ll]ocation: *//p' | tail -n 1 | tr -d '\r')"
  fi
  [ -n "$latest_url" ] || die "could not determine the latest release tag"
  tag="${latest_url##*/}"
  if [ -z "$tag" ] || [ "$tag" = "latest" ]; then
    die "could not determine the latest release tag"
  fi
  printf '%s\n' "$tag"
}

if [ -z "$VERSION" ]; then
  VERSION="$(resolve_latest)"
fi

case "$VERSION" in
  v*) ;;
  *) VERSION="v${VERSION}" ;;
esac
if ! printf '%s\n' "$VERSION" | awk 'BEGIN { ok = 0 } /^v[0-9]+\.[0-9]+\.[0-9]+$/ { ok = 1 } END { exit !ok }'; then
  die "invalid release tag: ${VERSION} (expected vMAJOR.MINOR.PATCH)"
fi
VERSION_NO_V="${VERSION#v}"

archive="opencode-kit_${VERSION_NO_V}_${os}_${arch}.tar.gz"
base_url="${RELEASES_BASE}/download/${VERSION}"
archive_url="${base_url}/${archive}"
checksums_url="${base_url}/checksums.txt"

say "opencode-kit installer"
say "Version: ${VERSION}"
say "Platform: ${os}/${arch}"
say "Archive: ${archive_url}"
say "Destination: ${DEST_DIR}/opencode-kit"

if [ "$DRY_RUN" = "true" ]; then
  say "Dry run complete; no changes were made."
  exit 0
fi

command -v tar >/dev/null 2>&1 || die "tar is required"

tmp_dir="$(mktemp -d "${TMPDIR:-/tmp}/opencode-kit-install.XXXXXX")"
cleanup() { rm -rf "${tmp_dir:?}"; }
trap cleanup EXIT HUP INT TERM

say "Downloading checksums..."
fetch "$checksums_url" "${tmp_dir}/checksums.txt"

expected="$(awk -v name="$archive" '$2 == name || $2 == "*"name { print $1; exit }' "${tmp_dir}/checksums.txt")"
[ -n "$expected" ] || die "checksum for ${archive} not found in checksums.txt"

say "Downloading ${archive}..."
fetch "$archive_url" "${tmp_dir}/${archive}"

if command -v sha256sum >/dev/null 2>&1; then
  actual="$(sha256sum "${tmp_dir}/${archive}" | awk '{print $1}')"
elif command -v shasum >/dev/null 2>&1; then
  actual="$(shasum -a 256 "${tmp_dir}/${archive}" | awk '{print $1}')"
else
  die "sha256sum or shasum is required to verify the download"
fi

[ "$actual" = "$expected" ] || die "checksum verification failed for ${archive}"

binary_path="${tmp_dir}/opencode-kit"
if ! tar -xOzf "${tmp_dir}/${archive}" opencode-kit >"$binary_path"; then
  die "opencode-kit binary not found in archive"
fi
[ -s "$binary_path" ] || die "opencode-kit binary not found in archive"

mkdir -p "$DEST_DIR"
install -m 0755 "$binary_path" "${DEST_DIR}/opencode-kit"

say "Installed ${DEST_DIR}/opencode-kit"
case ":${PATH}:" in
  *":${DEST_DIR}:"*) ;;
  *) say "Note: ${DEST_DIR} is not on PATH. Add it to PATH to run opencode-kit directly." ;;
esac
"${DEST_DIR}/opencode-kit" --version
