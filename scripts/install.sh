#!/bin/sh
# Official installer for smelt (https://smeltcli.xyz) on Linux and macOS.
# Usage:
#   curl -sSfL https://smeltcli.xyz/install.sh | sh
#
# Optional environment variables:
#   SMELT_VERSION      Version to install (default: "latest", e.g. "v0.5.0")
#   SMELT_BASE_URL     Releases base URL (default: "https://smeltcli.xyz/releases")
#   SMELT_INSTALL_DIR  Destination directory (default: "$HOME/.smelt/bin")

set -eu

BASE_URL="${SMELT_BASE_URL:-https://smeltcli.xyz/releases}"
VERSION="${SMELT_VERSION:-latest}"
INSTALL_DIR="${SMELT_INSTALL_DIR:-$HOME/.smelt/bin}"
BIN_NAME="smelt"

say() {
    printf '[smelt-install] %s\n' "$1"
}

fail() {
    printf '[smelt-install] ERROR: %s\n' "$1" >&2
    exit 1
}

need_cmd() {
    command -v "$1" >/dev/null 2>&1 || fail "'$1' is required to continue"
}

download() {
    url="$1"
    dest="$2"
    if command -v curl >/dev/null 2>&1; then
        curl -fsSL --retry 3 "$url" -o "$dest"
    elif command -v wget >/dev/null 2>&1; then
        wget -qO "$dest" "$url"
    else
        fail "neither 'curl' nor 'wget' was found in PATH"
    fi
}

detect_os() {
    os="$(uname -s | tr '[:upper:]' '[:lower:]')"
    case "$os" in
        linux*)  printf 'linux' ;;
        darwin*) printf 'darwin' ;;
        *)       fail "unsupported operating system: $os (on Windows use https://smeltcli.xyz/install.ps1)" ;;
    esac
}

detect_arch() {
    arch="$(uname -m)"
    case "$arch" in
        x86_64|amd64)  printf 'amd64' ;;
        arm64|aarch64) printf 'arm64' ;;
        *)             fail "unsupported architecture: $arch" ;;
    esac
}

verify_sha256() {
    archive_file="$1"
    archive_name="$2"
    checksums_file="$3"

    expected="$(awk -v f="$archive_name" '$2 == f || $2 == "*"f { print $1; exit }' "$checksums_file")"
    if [ -z "$expected" ]; then
        fail "SHA-256 checksum not found for $archive_name in checksums.txt"
    fi

    if command -v sha256sum >/dev/null 2>&1; then
        actual="$(sha256sum "$archive_file" | awk '{ print $1 }')"
    elif command -v shasum >/dev/null 2>&1; then
        actual="$(shasum -a 256 "$archive_file" | awk '{ print $1 }')"
    else
        say "warning: neither sha256sum nor shasum found; skipping SHA-256 verification"
        return 0
    fi

    if [ "$actual" != "$expected" ]; then
        fail "invalid SHA-256 checksum for $archive_name (expected: $expected, got: $actual)"
    fi
    say "sha256 verified ($archive_name)"
}

main() {
    need_cmd tar

    OS="$(detect_os)"
    ARCH="$(detect_arch)"

    TMP_DIR="$(mktemp -d 2>/dev/null || mktemp -d -t smelt-install)"
    trap 'rm -rf "$TMP_DIR"' EXIT INT TERM

    if [ "$VERSION" = "latest" ]; then
        say "checking latest version at ${BASE_URL}/latest.txt"
        download "${BASE_URL}/latest.txt" "${TMP_DIR}/latest.txt"
        VERSION="$(tr -d ' \t\r\n' < "${TMP_DIR}/latest.txt")"
        [ -n "$VERSION" ] || fail "latest.txt is empty"
    fi

    ARCHIVE="smelt_${OS}_${ARCH}.tar.gz"
    ARCHIVE_URL="${BASE_URL}/${VERSION}/${ARCHIVE}"
    CHECKSUMS_URL="${BASE_URL}/${VERSION}/checksums.txt"

    say "installing smelt ${VERSION} (${OS}/${ARCH}) into ${INSTALL_DIR}"
    say "downloading ${ARCHIVE_URL}"
    download "$ARCHIVE_URL" "${TMP_DIR}/${ARCHIVE}"

    say "downloading checksums.txt"
    download "$CHECKSUMS_URL" "${TMP_DIR}/checksums.txt"
    verify_sha256 "${TMP_DIR}/${ARCHIVE}" "$ARCHIVE" "${TMP_DIR}/checksums.txt"

    mkdir -p "$INSTALL_DIR"
    tar -xzf "${TMP_DIR}/${ARCHIVE}" -C "${TMP_DIR}"

    [ -f "${TMP_DIR}/${BIN_NAME}" ] || fail "downloaded archive does not contain '${BIN_NAME}'"
    mv "${TMP_DIR}/${BIN_NAME}" "${INSTALL_DIR}/${BIN_NAME}"
    chmod +x "${INSTALL_DIR}/${BIN_NAME}"

    say "installed at ${INSTALL_DIR}/${BIN_NAME}"
    if "${INSTALL_DIR}/${BIN_NAME}" version >/dev/null 2>&1; then
        "${INSTALL_DIR}/${BIN_NAME}" version
    fi

    case ":${PATH}:" in
        *":${INSTALL_DIR}:"*) ;;
        *)
            printf '\nAdd smelt to your PATH:\n'
            printf '  export PATH="%s:$PATH"\n' "$INSTALL_DIR"
            ;;
    esac

    printf '\nQuick start:\n'
    printf '  smelt analyze ./contracts                  Audit Solidity -> Gno migrability\n'
    printf '  smelt convert --idiomatic ./Token.sol      Transpile to idiomatic Gno (GRC-20 / Render)\n'
    printf '  smelt verify ./out                         Verify with gno test\n'
    printf '  https://smeltcli.xyz\n\n'
}

main "$@"
