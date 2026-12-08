#!/usr/bin/env bash
# Interactive entrypoint for the mu-code delegation benchmark.
#
#   ./test_reports/harness/run.sh            # menu: pick a scenario (or all)
#   ./test_reports/harness/run.sh --all      # run all scenarios
#   ./test_reports/harness/run.sh ornith-9b  # run one scenario by slug
set -euo pipefail
source "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/lib/common.sh"

slugs=(); models=(); labels=()
while IFS=$'\t' read -r idx slug model label; do
  slugs+=("$slug"); models+=("$model"); labels+=("$label")
done < <(cfg)
n="${#slugs[@]}"
[ "$n" -gt 0 ] || die "no scenarios in config.json"

# ---- optional flags --------------------------------------------------------
assume_yes=no
args=()
for a in "$@"; do
  case "$a" in
    -y|--yes) assume_yes=yes ;;
    *) args+=("$a") ;;
  esac
done
set -- "${args[@]:-}"

# ---- decide which scenarios to run ----------------------------------------
selected=()
if [ "${1:-}" = "--all" ] || [ "${1:-}" = "all" ]; then
  selected=("${slugs[@]}")
elif [ -n "${1:-}" ]; then
  selected=("$@")
else
  echo
  info "μ-code delegation benchmark — choose a scenario"
  echo
  for i in "${!slugs[@]}"; do
    printf '  %s%d)%s %-28s %s(%s)%s\n' \
      "$C_GREEN" "$((i+1))" "$C_RESET" "${labels[$i]}" "$C_DIM" "${slugs[$i]}" "$C_RESET"
  done
  printf '  %sa)%s all (%d scenarios)\n' "$C_GREEN" "$C_RESET" "$n"
  printf '  %sq)%s quit\n' "$C_GREEN" "$C_RESET"
  echo
  printf '  select (number, a, or comma list like 1,3): '
  read -r choice
  case "$choice" in
    q|Q|quit|"") ok "nothing to do"; exit 0 ;;
    a|A|all) selected=("${slugs[@]}") ;;
    *)
      IFS=',' read -r -a picks <<< "$choice"
      for p in "${picks[@]}"; do
        p="$(echo "$p" | tr -d '[:space:]')"
        if [[ "$p" =~ ^[0-9]+$ ]] && [ "$p" -ge 1 ] && [ "$p" -le "$n" ]; then
          selected+=("${slugs[$((p-1))]}")
        else
          die "invalid selection: $p"
        fi
      done
      ;;
  esac
fi

# ---- validate selections ---------------------------------------------------
for s in "${selected[@]}"; do
  match=no
  for known in "${slugs[@]}"; do [ "$s" = "$known" ] && match=yes; done
  [ "$match" = yes ] || die "unknown scenario slug: $s (known: ${slugs[*]})"
done

echo
info "scenarios to run: ${selected[*]}"
info "this will rebuild mu and take a while (≈15–50 min each)."
if [ "$assume_yes" != yes ]; then
  printf 'proceed? [y/N] '
  read -r go
  case "$go" in y|Y|yes|YES) ;; *) ok "aborted"; exit 0 ;; esac
fi

check_prereqs
build_mu

for s in "${selected[@]}"; do
  "$HARNESS_DIR/run_scenario.sh" "$s"
done

echo
info "regenerating reports ..."
python3 "$RENDER_PY"
ok "done. See $TEST_REPORTS_DIR/README.md"
