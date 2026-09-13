#!/usr/bin/env bash
set -euo pipefail

REPO="hrhrprasath/mu-code"
LIB_DIR="$HOME/.local/share/mu-code"
BIN_DIR="$HOME/.local/bin"
MU_LIB="$LIB_DIR/mu"
MU_BIN="$BIN_DIR/mu"
SKILLS_SOURCE="$(cd "$(dirname "$0")" && pwd)/.agents/skills"

echo "━━━━━ Installing μ-code ━━━━━"

# --- detect OS / arch ---------------------------------------------------
os=$(uname -s | tr '[:upper:]' '[:lower:]')
arch=$(uname -m)
case "$arch" in
  x86_64)  goarch=amd64 ;;
  aarch64|arm64) goarch=arm64 ;;
  *) echo "unsupported architecture: $arch"; exit 1 ;;
esac

archive="mu-${os}-${goarch}.tar.gz"
url="https://github.com/${REPO}/releases/latest/download/${archive}"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

echo "  GET  $url"
if ! curl -sL --fail -o "${tmp}/${archive}" "$url"; then
  echo "✘ Failed to download $url"
  echo "  Check https://github.com/${REPO}/releases for available binaries."
  exit 1
fi

# --- extract binary -----------------------------------------------------
if [ "$os" = "darwin" ] || [ "$os" = "linux" ]; then
  tar -xzf "${tmp}/${archive}" -C "$tmp"
  mu_bin="$tmp/mu"
else
  echo "✘ Windows install via this script is not yet supported."
  echo "  Download the .zip manually from https://github.com/${REPO}/releases"
  exit 1
fi

if [ ! -x "$mu_bin" ]; then
  echo "✘ Downloaded archive did not contain the 'mu' binary."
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
choices=()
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
read -r answer

case "${answer:-3}" in
  1) choices=("project") ;;
  2) choices=("global") ;;
  3) choices=("project" "global") ;;
  0) choices=() ;;
  *) choices=("project" "global") ;;
esac

if [ ${#choices[@]} -gt 0 ] && [ -d "$SKILLS_SOURCE" ]; then
  for scope in "${choices[@]}"; do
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
echo "✔  μ-code installed. Run \`mu\` to start, or re-run this script after updates."
