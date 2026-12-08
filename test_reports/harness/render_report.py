#!/usr/bin/env python3
"""Regenerate test_reports/README.md and per-scenario reports from results/*.json.

Reads:  harness/config.json, results/<slug>.json
Writes: test_reports/README.md, results/<slug>.md
"""

import json
import os
import sys
from datetime import datetime, timezone

HERE = os.path.dirname(os.path.abspath(__file__))
TEST_REPORTS = os.path.dirname(HERE)
RESULTS = os.path.join(TEST_REPORTS, "results")
CONFIG = os.path.join(HERE, "config.json")

HISTORICAL = [
    ("Experiment #1 — ornith:9b", "./mu_delegation_test_report_ornith.md"),
    ("Experiment #2 — gemma4:12b-mlx", "./mu_delegation_test_report_gemma4.md"),
    ("Experiment #3 — granite4.1:3b", "./mu_delegation_test_report_granite4.md"),
]


def load_json(path):
    with open(path, "r", encoding="utf-8") as fh:
        return json.load(fh)


def human_duration(seconds):
    seconds = int(round(seconds))
    m, s = divmod(seconds, 60)
    h, m = divmod(m, 60)
    if h:
        return "%dh %dm %ds" % (h, m, s)
    if m:
        return "%dm %ds" % (m, s)
    return "%ds" % s


def k(n):
    return "{:,}".format(int(n))


def pytest_str(p):
    if p.get("passed") or p.get("failed") or p.get("errors"):
        bits = ["%d passed" % p["passed"]]
        if p.get("failed"):
            bits.append("%d failed" % p["failed"])
        if p.get("errors"):
            bits.append("%d error" % p["errors"])
        if p.get("skipped"):
            bits.append("%d skipped" % p["skipped"])
        return " · ".join(bits)
    return "no result"


def load_results(config):
    rows = []
    for scen in config["scenarios"]:
        path = os.path.join(RESULTS, scen["slug"] + ".json")
        if os.path.exists(path):
            rows.append(load_json(path))
        else:
            rows.append({"slug": scen["slug"], "label": scen["label"],
                         "model": scen["model"], "pending": True})
    return rows


def render_summary(config, rows, mu_version):
    completed = [r for r in rows if not r.get("pending")]
    stamp = datetime.now(timezone.utc).strftime("%Y-%m-%d %H:%M UTC")
    L = []
    L.append("# mu-code Delegation — Benchmark Results")
    L.append("")
    L.append("Regenerated: **%s** · architect: `%s` · mu-code: `%s`"
             % (stamp, config["architect_model"], mu_version))
    L.append("")
    L.append("Each scenario runs the **same MiniKV implementation task** through the "
             "architect + worker pattern: headless opencode acts as the architect "
             "(plans, delegates, verifies — never writes code), and **mu-code** executes "
             "every file operation using a local Ollama model. A fixed pytest suite is "
             "seeded before each run, so the pass/fail count is directly comparable.")
    L.append("")
    L.append("See [`harness/README.md`](./harness/README.md) to reproduce.")
    L.append("")

    if not completed:
        L.append("> **No completed runs yet.** Run `./test_reports/harness/run.sh` "
                 "and pick a scenario (or all four).")
        L.append("")
        L.extend(historical_block())
        return "\n".join(L) + "\n"

    # ---- summary table -----------------------------------------------------
    L.append("## Summary")
    L.append("")
    header = "| Metric | " + " | ".join(r["label"] for r in rows) + " |"
    sep = "|" + "---|" * (len(rows) + 1)
    L.append(header)
    L.append(sep)

    def row(name, fn):
        cells = []
        for r in rows:
            cells.append("—" if r.get("pending") else fn(r))
        L.append("| **%s** | %s |" % (name, " | ".join(cells)))

    row("Wall-clock", lambda r: human_duration(r["elapsed_seconds"]))
    row("pytest", lambda r: pytest_str(r["pytest"]))
    row("mu invocations", lambda r: k(r["mu_invocations"]))
    row("Architect tool calls", lambda r: k(r["tool_calls"]))
    row("Architect tokens (in / out)", lambda r: "%s / %s"
        % (k(r["tokens"]["input"]), k(r["tokens"]["output"])))
    row("Architect tokens (total)", lambda r: k(r["tokens"]["total"]))
    row("Code written by architect", lambda r:
        "%d write tool(s), %d shell write(s)" % (r["architect_write_tools"], r["shell_write_commands"]))
    row("mu-only audit", lambda r:
        ("yes" if (r.get("audit") or {}).get("mu_only") else "no")
        if r.get("audit") else "—")
    row("Tests modified", lambda r: str(r.get("tests_modified", "?")))
    row("Final code size", lambda r: "%d lines / %s B"
        % (r["code"]["lines"], k(r["code"]["bytes"])))
    L.append("")

    # ---- key insights ------------------------------------------------------
    L.append("## Key insights")
    L.append("")
    fastest = min(completed, key=lambda r: r["elapsed_seconds"])
    cleanest = max(completed, key=lambda r: r["pytest"]["passed"] - r["pytest"]["failed"])
    fewest_fixes = min(completed, key=lambda r: (r["mu_invocations"], r["elapsed_seconds"]))
    L.append("- **Fastest:** `%s` at %s." % (fastest["label"], human_duration(fastest["elapsed_seconds"])))
    L.append("- **Cleanest suite:** `%s` with %s." % (cleanest["label"], pytest_str(cleanest["pytest"])))
    L.append("- **Fewest mu invocations:** `%s` with %d." % (fewest_fixes["label"], fewest_fixes["mu_invocations"]))
    total_writes = sum(r["architect_write_tools"] for r in completed)
    L.append("- **Architect wrote code:** %s write-tool call(s) across all runs."
             % ("no" if total_writes == 0 else str(total_writes)))
    green = sum(1 for r in completed if r["pytest"].get("green"))
    L.append("- **Green runs:** %d/%d scenarios passed the seeded suite." % (green, len(completed)))
    L.append("")

    # ---- per-scenario appendix --------------------------------------------
    L.append("## Scenario reports")
    L.append("")
    for r in rows:
        if r.get("pending"):
            L.append("- `%s` — _not run yet_" % r["label"])
        else:
            L.append("- [`%s`](./results/%s.md)" % (r["label"], r["slug"]))
    L.append("")

    # ---- historical --------------------------------------------------------
    L.extend(historical_block())
    return "\n".join(L) + "\n"


def historical_block():
    L = []
    L.append("## Historical runs (pre-Go / Node era)")
    L.append("")
    L.append("The reports below predate the Go rewrite and are kept for reference:")
    L.append("")
    for label, href in HISTORICAL:
        L.append("- [%s](%s)" % (label, href))
    L.append("")
    return L


def render_scenario(r, config):
    L = []
    L.append("# Test Report — %s" % r["label"])
    L.append("")
    L.append("- **Scenario slug:** `%s`" % r["slug"])
    L.append("- **Started:** %s" % (r.get("started") or "—"))
    L.append("- **Local model (mu):** `%s` via Ollama at `%s`"
             % (r["model"], config["ai_base_url"]))
    L.append("- **Architect (headless opencode):** `%s`" % r["architect_model"])
    L.append("- **Wall-clock:** %s (%s s)" % (human_duration(r["elapsed_seconds"]), r["elapsed_seconds"]))
    L.append("- **opencode exit code:** %s" % r["opencode_exit"])
    L.append("- **Final result:** %s" % pytest_str(r["pytest"]))
    L.append("")
    L.append("## Metrics")
    L.append("")
    L.append("| Metric | Value |")
    L.append("|---|---|")
    L.append("| mu invocations | %s |" % k(r["mu_invocations"]))
    L.append("| Architect tool calls | %s |" % k(r["tool_calls"]))
    L.append("| Tool breakdown | %s |" % (", ".join("%s=%d" % (a, b) for a, b in sorted(r["tool_breakdown"].items())) or "—"))
    L.append("| Architect tokens (input) | %s |" % k(r["tokens"]["input"]))
    L.append("| Architect tokens (output) | %s |" % k(r["tokens"]["output"]))
    L.append("| Architect tokens (reasoning) | %s |" % k(r["tokens"]["reasoning"]))
    L.append("| Architect cache read / write | %s / %s |" % (k(r["tokens"]["cache_read"]), k(r["tokens"]["cache_write"])))
    L.append("| Architect tokens (total) | %s |" % k(r["tokens"]["total"]))
    L.append("| Architect write-tool calls | %d |" % r["architect_write_tools"])
    L.append("| Architect shell writes | %d |" % r["shell_write_commands"])
    L.append("| Tests modified | %s |" % r.get("tests_modified", "?"))
    L.append("| Code files / lines / bytes | %d / %d / %s |"
             % (r["code"]["files"], r["code"]["lines"], k(r["code"]["bytes"])))
    L.append("| pytest summary | `%s` |" % (r["pytest"].get("summary") or "—"))
    L.append("")

    # ---- mu-only audit -----------------------------------------------------
    audit = r.get("audit") or {}
    if audit:
        L.append("## mu-only audit")
        L.append("")
        L.append("Evidence that every generated file came from a `mu` delegation:")
        L.append("")
        L.append("| Check | Value |")
        L.append("|---|---|")
        L.append("| Project files | %d |" % len(audit.get("project_files", [])))
        L.append("| Attributed to mu | %d |" % len(audit.get("attributed_to_mu", [])))
        L.append("| Unattributed files | %s |" % (
            ", ".join("`%s`" % f for f in audit.get("unattributed_files", [])) or "none"))
        L.append("| Architect write-tool calls | %d |" % r.get("architect_write_tools", 0))
        L.append("| Suspicious shell writes | %d |" % r.get("shell_write_commands", 0))
        L.append("| Code-mode `execute` writes | %d |" % audit.get("execute_mutation_calls", 0))
        L.append("| Destructive commands | %s |" % (
            ", ".join("`%s`" % c for c in audit.get("destructive_shell_commands", [])) or "none"))
        L.append("| **Verdict** | **%s** |" % ("✅ mu wrote everything" if audit.get("mu_only")
                                               else "❌ review needed"))
        L.append("")
        if audit.get("suspicious_shell_commands"):
            L.append("Suspicious commands:")
            L.append("")
            for c in audit["suspicious_shell_commands"][:20]:
                L.append("- `%s`" % c.replace("`", "'"))
            L.append("")
        if os.path.exists(os.path.join(RESULTS, r["slug"] + ".transcript.md")):
            L.append("Full architect↔mu transcript: [`%s.transcript.md`](./%s.transcript.md)"
                     % (r["slug"], r["slug"]))
            L.append("")
    if r.get("session_id"):
        L.append("- opencode session: `%s`" % r["session_id"])
        L.append("")
    L.append("## Architect final message")
    L.append("")
    L.append("```")
    L.append((r.get("final_text") or "").strip() or "(no text output captured)")
    L.append("```")
    L.append("")
    return "\n".join(L) + "\n"


def main():
    config = load_json(CONFIG)
    mu_version = "unknown"
    ver_file = os.path.join(HERE, "bin", "mu.version")
    if os.path.exists(ver_file):
        mu_version = open(ver_file).read().strip()
    rows = load_results(config)

    with open(os.path.join(TEST_REPORTS, "README.md"), "w", encoding="utf-8") as fh:
        fh.write(render_summary(config, rows, mu_version))

    os.makedirs(RESULTS, exist_ok=True)
    for r in rows:
        if r.get("pending"):
            continue
        with open(os.path.join(RESULTS, r["slug"] + ".md"), "w", encoding="utf-8") as fh:
            fh.write(render_scenario(r, config))
    print("Regenerated test_reports/README.md + %d scenario report(s)."
          % sum(1 for r in rows if not r.get("pending")))


if __name__ == "__main__":
    main()
