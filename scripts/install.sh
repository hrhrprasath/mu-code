#!/usr/bin/env bash
set -euo pipefail

REPO="hrhrprasath/mu-code"
LIB_DIR="${MU_LIB_DIR:-$HOME/.local/share/mu-code}"
BIN_DIR="${MU_BIN_DIR:-$HOME/.local/bin}"
MU_LIB="$LIB_DIR/mu"
MU_BIN="$BIN_DIR/mu"
REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SKILLS_SOURCE="$REPO_ROOT/.agents/skills"

usage() {
  cat <<EOF
Install μ-code.

Usage: ./scripts/install.sh [--local | --release]

  (no flag)   Use the binary already in this checkout if there is one,
              otherwise build it from source, otherwise download the
              latest release.
  --local     Install the binary built from this checkout. Never downloads.
  --release   Ignore local artifacts and download the latest release.

Environment:
  MU_BINARY     Path to a specific μ binary to install.
  MU_LIB_DIR    Install directory for the binary (default: $LIB_DIR).
  MU_BIN_DIR    Symlink directory on your PATH (default: $BIN_DIR).
EOF
}

mode=auto
for arg in "$@"; do
  case "$arg" in
    --local)   mode=local ;;
    --release) mode=release ;;
    -h|--help) usage; exit 0 ;;
    *) echo "unknown option: $arg" >&2; usage >&2; exit 2 ;;
  esac
done

echo "━━━━━ Installing μ-code ━━━━━"

# --- detect OS / arch ---------------------------------------------------
os=$(uname -s | tr '[:upper:]' '[:lower:]')
arch=$(uname -m)
case "$arch" in
  x86_64)  goarch=amd64 ;;
  aarch64|arm64) goarch=arm64 ;;
  *) echo "✘ unsupported architecture: $arch"; exit 1 ;;
esac

case "$os" in
  darwin|linux) ;;
  *) echo "✘ Windows install via this script is not yet supported."
     echo "  Download the .zip manually from https://github.com/${REPO}/releases"
     exit 1 ;;
esac

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# --- locate a binary in this checkout -----------------------------------
find_local_binary() {
  if [ -n "${MU_BINARY:-}" ]; then
    if [ -x "$MU_BINARY" ]; then printf '%s\n' "$MU_BINARY"; return 0; fi
    echo "✘ MU_BINARY is set but not executable: $MU_BINARY" >&2
    return 1
  fi
  for candidate in "$REPO_ROOT/mu" "$REPO_ROOT/dist/mu" "$REPO_ROOT/bin/mu"; do
    if [ -f "$candidate" ] && [ -x "$candidate" ]; then
      printf '%s\n' "$candidate"
      return 0
    fi
  done
  return 1
}

build_from_source() {
  command -v go >/dev/null 2>&1 || return 1
  [ -f "$REPO_ROOT/cmd/mu/main.go" ] || return 1
  local version
  version="$(git -C "$REPO_ROOT" describe --tags --always --dirty 2>/dev/null || echo dev)"
  version="${version#v}"
  echo "  build → go build ./cmd/mu (${version})" >&2
  ( cd "$REPO_ROOT" && CGO_ENABLED=0 go build -trimpath \
      -ldflags "-s -w -X github.com/hrhrprasath/mu-code/internal/app.Version=${version}" \
      -o "$1" ./cmd/mu ) || return 1
  return 0
}

download_release() {
  local archive="mu-${os}-${goarch}.tar.gz"
  local url="https://github.com/${REPO}/releases/latest/download/${archive}"
  echo "  GET  $url" >&2
  if ! curl -sL --fail -o "${tmp}/${archive}" "$url"; then
    echo "✘ Failed to download $url" >&2
    echo "  Check https://github.com/${REPO}/releases for available binaries." >&2
    return 1
  fi
  tar -xzf "${tmp}/${archive}" -C "$tmp" || return 1
  if [ ! -f "${tmp}/mu" ]; then
    echo "✘ Downloaded archive did not contain the 'mu' binary." >&2
    return 1
  fi
  printf '%s\n' "${tmp}/mu"
}

mu_bin=""

case "$mode" in
  local)
    if [ -n "${MU_BINARY:-}" ]; then
      mu_bin="$(find_local_binary)"
    elif build_from_source "${tmp}/mu"; then
      mu_bin="${tmp}/mu"
    elif mu_bin="$(find_local_binary)"; then
      echo "  !    Go not available — installing the existing binary: $mu_bin"
    else
      echo "✘ No local μ binary found and Go is unavailable to build one."
      echo "  Build it with: go build -o mu ./cmd/mu"
      exit 1
    fi
    ;;
  release)
    mu_bin="$(download_release)"
    ;;
  auto)
    if [ -n "${MU_BINARY:-}" ]; then
      mu_bin="$(find_local_binary)"
    elif build_from_source "${tmp}/mu"; then
      mu_bin="${tmp}/mu"
    elif mu_bin="$(find_local_binary)"; then
      echo "  !    Go not available — installing the existing binary: $mu_bin"
    else
      mu_bin="$(download_release)"
    fi
    ;;
esac

if [ ! -f "$mu_bin" ] || [ ! -x "$mu_bin" ]; then
  echo "✘ $mu_bin is not an executable file."
  exit 1
fi
chmod 755 "$mu_bin"

# --- install to lib + symlink -------------------------------------------
echo "  lib  → $MU_LIB"
mkdir -p "$LIB_DIR"
cp "$mu_bin" "$MU_LIB"
chmod 755 "$MU_LIB"

echo "  link → $MU_BIN"
mkdir -p "$BIN_DIR"
ln -sf "$MU_LIB" "$MU_BIN"

# --- install skills to .agents/skills -----------------------------------
if [ -d "$SKILLS_SOURCE" ]; then
  choices=()
  if [ -t 0 ]; then
    echo ""
    echo "Install skills to the standard .agents/skills directory?"
    echo "  (recognised by opencode, Claude Code, Pi, Codex CLI,"
    echo "   VS Code/Copilot, Cursor, Windsurf, and others)"

    printf "  [1] Project  — .agents/skills/\n"
    printf "  [2] Global   — %s/.agents/skills/\n" "$HOME"
    printf "  [3] Both\n"
    printf "  [0] Skip\n"
    echo ""
    printf "Choose [0-3] (default: 3): "
    read -r answer || answer=""
    case "${answer:-3}" in
      1) choices=("project") ;;
      2) choices=("global") ;;
      3) choices=("project" "global") ;;
      0) choices=() ;;
      *) choices=("project" "global") ;;
    esac
  else
    choices=("global")
  fi

  for scope in ${choices[@]+"${choices[@]}"}; do
    case "$scope" in
      project) target=".agents/skills" ;;
      global)  target="$HOME/.agents/skills" ;;
    esac
    echo "  skills → $target"
    for skill_dir in "$SKILLS_SOURCE"/*/; do
      skill_name="$(basename "$skill_dir")"
      src_file="$skill_dir/SKILL.md"
      [ -f "$src_file" ] || continue
      tgt_dir="$target/$skill_name"
      mkdir -p "$tgt_dir"
      cp "$src_file" "$tgt_dir/SKILL.md"
    done
  done
fi

# --- PATH check ---------------------------------------------------------
case ":$PATH:" in
  *:"$BIN_DIR":*) ;;
  *)
    echo ""
    echo "⚠  $BIN_DIR is not in your PATH."
    echo "  Add this to your shell profile:"
    echo "    export PATH=\"\$PATH:$BIN_DIR\""
    ;;
esac

echo ""
version_out="$("$MU_LIB" --version 2>/dev/null || true)"
[ -n "$version_out" ] && echo "✔  $version_out"
echo "✔  μ-code installed at $MU_BIN — run \`mu\` to start, or re-run this script after updates."
