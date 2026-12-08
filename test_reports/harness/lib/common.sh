#!/usr/bin/env bash
# Shared helpers for the mu-code delegation harness.

set -euo pipefail

HARNESS_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TEST_REPORTS_DIR="$(cd "$HARNESS_DIR/.." && pwd)"
REPO_ROOT="$(cd "$TEST_REPORTS_DIR/.." && pwd)"
BIN_DIR="$HARNESS_DIR/bin"
RUNS_DIR="$TEST_REPORTS_DIR/runs"
RESULTS_DIR="$TEST_REPORTS_DIR/results"
SCENARIOS_PY="$HARNESS_DIR/lib/scenarios.py"
ANALYZE_PY="$HARNESS_DIR/analyze.py"
RENDER_PY="$HARNESS_DIR/render_report.py"

if [ -t 1 ]; then
  C_RESET=$'\033[0m'; C_DIM=$'\033[2m'; C_GREEN=$'\033[32m'
  C_YELLOW=$'\033[33m'; C_RED=$'\033[31m'; C_CYAN=$'\033[36m'
else
  C_RESET=""; C_DIM=""; C_GREEN=""; C_YELLOW=""; C_RED=""; C_CYAN=""
fi

say()  { printf '%s\n' "$*"; }
info() { printf '%s%s%s\n' "$C_CYAN" "$*" "$C_RESET"; }
ok()   { printf '%s✔ %s%s\n' "$C_GREEN" "$*" "$C_RESET"; }
warn() { printf '%s⚠ %s%s\n' "$C_YELLOW" "$*" "$C_RESET"; }
die()  { printf '%s✘ %s%s\n' "$C_RED" "$*" "$C_RESET" >&2; exit 1; }

cfg() { python3 "$SCENARIOS_PY" "$@"; }

# Run a command with a wall-clock timeout (macOS has no coreutils `timeout`).
# Usage: run_with_timeout <seconds> <cmd> [args...]
run_with_timeout() {
  local secs="$1"; shift
  "$@" &
  local pid=$!
  local waited=0
  while kill -0 "$pid" 2>/dev/null; do
    if [ "$waited" -ge "$secs" ]; then
      warn "timeout after ${secs}s — terminating (pid $pid)"
      pkill -TERM -P "$pid" 2>/dev/null || true
      kill -TERM "$pid" 2>/dev/null || true
      sleep 2
      pkill -KILL -P "$pid" 2>/dev/null || true
      kill -KILL "$pid" 2>/dev/null || true
      wait "$pid" 2>/dev/null || true
      return 124
    fi
    sleep 1
    waited=$((waited + 1))
  done
  wait "$pid"
}

check_prereqs() {
  command -v python3 >/dev/null || die "python3 not found"
  command -v go >/dev/null || die "go not found"
  command -v opencode >/dev/null || die "opencode not found"
  python3 -c 'import pytest' 2>/dev/null || die "pytest not installed for python3"
  if ! curl -s --max-time 4 "${AI_BASE_URL:-http://localhost:11434}/api/version" >/dev/null 2>&1; then
    warn "Ollama not reachable at ${AI_BASE_URL:-http://localhost:11434} — runs will fail"
  fi
}

# Build the current Go mu from source into harness/bin/mu.
build_mu() {
  local version
  version="$(git -C "$REPO_ROOT" describe --tags --always --dirty 2>/dev/null || echo dev)"
  version="${version#v}"   # avoid a doubled "vv" prefix in the banner
  mkdir -p "$BIN_DIR"
  info "building mu ($version) from $REPO_ROOT ..."
  ( cd "$REPO_ROOT" && CGO_ENABLED=0 go build -trimpath \
      -ldflags "-s -w -X github.com/hrhrprasath/mu-code/internal/app.Version=$version" -o "$BIN_DIR/mu" ./cmd/mu )
  printf '%s\n' "$version" > "$BIN_DIR/mu.version"
  ok "built $BIN_DIR/mu ($version)"
}
