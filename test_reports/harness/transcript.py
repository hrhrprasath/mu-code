#!/usr/bin/env python3
"""Render a readable transcript of one scenario's architect <-> mu session.

The headless opencode event stream (`run --format json`) is newline-delimited
JSON. This script turns it into Markdown so a human can audit every command the
architect ran and exactly what mu printed back.

Usage:
  transcript.py --slug S --stream runs/S/stream.jsonl --out runs/S/transcript.md \
                [--model M] [--architect A] [--pytest runs/S/pytest.txt] \
                [--max-output 20000]
"""

import argparse
import json
import os
import re

MU_CMD = re.compile(r"(?:^|[;&|(\n]|\btimeout\s+\S+\s+)\s*(?:[\w./-]*/)?mu\s")
GOAL_RE = re.compile(r"-g\s+(\"(?:[^\"\\\\]|\\\\.)*\"|'[^']*'|[^\s]+)")
FILE_RE = re.compile(r"(?:minikv|tests)/[\w./-]+\.py")
APPLIED_RE = re.compile(r"applied\s+—\s+(\S+)")


def _unquote(s):
    if len(s) >= 2 and s[0] == s[-1] and s[0] in "\"'":
        return s[1:-1]
    return s


def load_events(path):
    if not os.path.exists(path):
        return []
    out = []
    with open(path, "r", encoding="utf-8", errors="replace") as fh:
        for line in fh:
            line = line.strip()
            if not line:
                continue
            try:
                out.append(json.loads(line))
            except json.JSONDecodeError:
                continue
    return out


def extract_mu(command, output):
    """Return a delegation record if this shell command invoked mu, else None."""
    if not MU_CMD.search(command):
        return None
    goal = ""
    m = GOAL_RE.search(command)
    if m:
        goal = _unquote(m.group(1))
    files = sorted(set(APPLIED_RE.findall(output or "")) |
                   set(FILE_RE.findall(command)))
    return {"goal": goal, "files": files}


def fence(lang, body):
    body = body.rstrip("\n")
    return "```%s\n%s\n```" % (lang, body)


def render(events, meta, max_output):
    L = []
    L.append("# Session transcript — %s" % meta["slug"])
    L.append("")
    L.append("- **Local model (mu):** `%s`" % meta.get("model", "—"))
    L.append("- **Architect:** `%s`" % meta.get("architect", "—"))
    L.append("- **Stream:** `%s`" % meta.get("stream", "—"))
    L.append("")
    L.append("Every command below is exactly what the architect ran; outputs are what "
             "mu/tools returned. Read-only commands (ls, cat, pytest) are shown too, "
             "so any file mutation outside mu is visible.")
    L.append("")

    delegations = []
    step = 0
    for ev in events:
        etype = ev.get("type")
        part = ev.get("part") or {}

        if etype == "step_finish":
            t = part.get("tokens") or {}
            step += 1
            if t:
                L.append("> tokens: in %s · out %s · reasoning %s"
                         % (t.get("input", 0), t.get("output", 0),
                            t.get("reasoning", 0)))
                L.append("")

        elif etype == "text":
            txt = (part.get("text") or "").strip()
            if txt:
                L.append("### Architect")
                L.append("")
                L.append(txt)
                L.append("")

        elif etype == "tool_use":
            tool = part.get("tool") or "unknown"
            state = part.get("state") or {}
            inp = state.get("input") or {}
            out = state.get("output")
            out = "" if out is None else str(out)

            L.append("### Tool: `%s`" % tool)
            L.append("")
            if isinstance(inp, dict) and "command" in inp:
                cmd = str(inp.get("command") or "")
                L.append(fence("bash", cmd))
                L.append("")
                rec = extract_mu(cmd, out)
                if rec is not None:
                    rec["command"] = cmd
                    delegations.append(rec)
            else:
                L.append(fence("json", json.dumps(inp, indent=2)[:4000]))
                L.append("")

            if out:
                shown = out if len(out) <= max_output else (
                    out[:max_output] + "\n… [truncated %d chars]" % (len(out) - max_output))
                L.append("<details><summary>output (%d chars)</summary>" % len(out))
                L.append("")
                L.append(fence("text", shown))
                L.append("")
                L.append("</details>")
                L.append("")

    # ---- delegation summary ------------------------------------------------
    L.append("## Delegation summary")
    L.append("")
    if delegations:
        L.append("| # | mu goal | files referenced / applied |")
        L.append("|---|---|---|")
        for i, d in enumerate(delegations, 1):
            files = ", ".join("`%s`" % f for f in d["files"]) or "—"
            goal = d["goal"].replace("|", "\\|") or "—"
            L.append("| %d | %s | %s |" % (i, goal, files))
    else:
        L.append("_No mu invocations found in the stream._")
    L.append("")
    return "\n".join(L) + "\n", delegations


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--slug", required=True)
    ap.add_argument("--stream", required=True)
    ap.add_argument("--out", required=True)
    ap.add_argument("--model", default="")
    ap.add_argument("--architect", default="")
    ap.add_argument("--pytest", default="")
    ap.add_argument("--max-output", type=int, default=20000)
    a = ap.parse_args()

    meta = {"slug": a.slug, "model": a.model, "architect": a.architect,
            "stream": a.stream}
    events = load_events(a.stream)
    text, delegations = render(events, meta, a.max_output)

    if a.pytest and os.path.exists(a.pytest):
        summary = ""
        with open(a.pytest, "r", encoding="utf-8", errors="replace") as fh:
            lines = [l.strip() for l in fh if l.strip()]
            summary = lines[-1] if lines else ""
        text += "## pytest (independent verification)\n\n%s\n\n" % fence("text", summary)

    os.makedirs(os.path.dirname(os.path.abspath(a.out)), exist_ok=True)
    with open(a.out, "w", encoding="utf-8") as fh:
        fh.write(text)
    print("wrote %s (%d mu delegation(s), %d events)"
          % (a.out, len(delegations), len(events)))


if __name__ == "__main__":
    main()
