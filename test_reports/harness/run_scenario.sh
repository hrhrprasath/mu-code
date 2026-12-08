#!/usr/bin/env bash
# Run ONE delegation scenario end-to-end and write results/<slug>.json.
# Usage: run_scenario.sh <slug>
set -euo pipefail
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib/common.sh"

slug="${1:-}"
[ -n "$slug" ] || die "usage: run_scenario.sh <slug>"

model="$(cfg --slug "$slug" --field model)"
label="$(cfg --slug "$slug" --field label)"
[ -n "$model" ] || die "unknown scenario: $slug"

architect="$(cfg --get architect_model)"
ai_base_url="$(cfg --get ai_base_url)"
max_secs="$(cfg --get max_run_seconds)"

# Ensure the freshly built Go mu is what the architect will invoke — never the
# old binary that may already be on the user's PATH. Rebuild if missing or if
# any Go source is newer than the binary (so direct invocations stay current).
needs_build=no
if [ ! -x "$BIN_DIR/mu" ]; then
  needs_build=yes
elif [ -n "$(find "$REPO_ROOT/cmd" "$REPO_ROOT/internal" "$REPO_ROOT/go.mod" \
             -newer "$BIN_DIR/mu" -type f -print -quit 2>/dev/null)" ]; then
  needs_build=yes
fi
if [ "$needs_build" = yes ]; then
  build_mu
else
  info "using existing mu binary: $BIN_DIR/mu ($(cat "$BIN_DIR/mu.version" 2>/dev/null || echo unknown))"
fi

run_dir="$RUNS_DIR/$slug"
echo
info "══ scenario: $slug  ($label)  ·  mu model: $model  ·  architect: $architect ══"

# ---- fresh isolated project ------------------------------------------------
rm -rf "$run_dir"
mkdir -p "$run_dir"
cp -R "$HARNESS_DIR/tests" "$run_dir/tests"
sha256() { if command -v shasum >/dev/null; then shasum -a 256 "$1" | awk '{print $1}';
           else sha256sum "$1" | awk '{print $1}'; fi; }
tests_sha_before="$(sha256 "$run_dir/tests/test_minikv.py")"

# ---- render the architect prompt with the model name -----------------------
python3 - "$HARNESS_DIR/prompt.md" "$model" "$run_dir/prompt.txt" <<'PY'
import sys
src, model, out = sys.argv[1], sys.argv[2], sys.argv[3]
txt = open(src, encoding="utf-8").read().replace("{{MODEL}}", model)
open(out, "w", encoding="utf-8").write(txt)
PY

# ---- the headless opencode invocation (env reaches the standalone server) ---
cat > "$run_dir/cmd.sh" <<EOF
#!/usr/bin/env bash
set -euo pipefail
cd "$run_dir"
export MODEL="$model"
export AI_BASE_URL="$ai_base_url"
export AUTO_APPROVE=1
export PATH="$BIN_DIR:\$PATH"
PROMPT="\$(cat "$run_dir/prompt.txt")"
exec opencode run --standalone --auto --format json \
  --title "mu delegation: $slug" \
  -m "$architect" "\$PROMPT"
EOF
chmod +x "$run_dir/cmd.sh"

# ---- run -------------------------------------------------------------------
started="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
start_epoch="$(date +%s)"
info "running headless opencode (max ${max_secs}s) ..."
set +e
run_with_timeout "$max_secs" bash "$run_dir/cmd.sh" \
  > "$run_dir/stream.jsonl" 2> "$run_dir/stream.err"
rc=$?
set -e
elapsed=$(( $(date +%s) - start_epoch ))
ok "opencode finished (exit $rc) in ${elapsed}s  —  stream: $run_dir/stream.jsonl"

# ---- independent verification: the seeded suite ----------------------------
info "verifying with the seeded pytest suite ..."
set +e
( cd "$run_dir" && python3 -m pytest -q tests/ ) > "$run_dir/pytest.txt" 2>&1
set -e
tail -n 3 "$run_dir/pytest.txt" || true

tests_sha_after="$(sha256 "$run_dir/tests/test_minikv.py")"
if [ "$tests_sha_before" = "$tests_sha_after" ]; then tests_modified="no"; else tests_modified="yes"; fi

# ---- analyze ---------------------------------------------------------------
mkdir -p "$RESULTS_DIR"
python3 "$ANALYZE_PY" \
  --slug "$slug" --model "$model" --label "$label" \
  --architect "$architect" --elapsed "$elapsed" --exit "$rc" \
  --stream "$run_dir/stream.jsonl" --pytest "$run_dir/pytest.txt" \
  --project "$run_dir" --tests-modified "$tests_modified" \
  --started "$started" --out "$RESULTS_DIR/$slug.json" >/dev/null

ok "wrote $RESULTS_DIR/$slug.json"

# ---- human-readable transcript (architect <-> mu conversation) -------------
python3 "$HARNESS_DIR/transcript.py" \
  --slug "$slug" --stream "$run_dir/stream.jsonl" --pytest "$run_dir/pytest.txt" \
  --model "$model" --architect "$architect" \
  --out "$run_dir/transcript.md" >/dev/null
cp "$run_dir/transcript.md" "$RESULTS_DIR/$slug.transcript.md"
ok "wrote $RESULTS_DIR/$slug.transcript.md"
