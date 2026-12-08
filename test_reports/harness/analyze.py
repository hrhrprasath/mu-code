#!/usr/bin/env python3
"""Parse one scenario's headless-opencode event stream into a metrics record.

The stream is newline-delimited JSON emitted by `opencode run --format json`.
We capture:
  * architect main-model token usage  (step_finish.part.tokens)
  * tool calls, broken down by tool name
  * number of mu invocations (shell commands that call `mu -g/-p ...`)
  * whether the architect wrote code itself (write/edit tools, or shell redirects)
  * pytest outcome parsed from the pytest output file
  * generated code footprint (lines / bytes of minikv/*.py)

Usage:
  analyze.py --slug S --model M --label L --architect A --elapsed 123 \
             --exit 0 --stream stream.jsonl --pytest pytest.txt \
             --project /path/to/run_dir --tests-modified false --out results/S.json
"""

import argparse
import json
import os
import re
import shlex

# A shell *segment* (split on && || ; | newline) that runs mu with any of the
# usual flags. This catches `mu -g ... -p ...`, `mu -f file -g ... -p ...`, and
# `timeout 420 mu ...`, without matching the word "mu" inside a prompt.
SEGMENT_SPLIT = re.compile(r"&&|\|\||[;&|\n]")
MU_SEGMENT = re.compile(r"(?:^|\s)(?:timeout\s+\d+(?:\.\d+)?[smhd]?\s+)?mu\s")
MU_FLAG = re.compile(r"\s(?:-g|--goal|-p|--prompt|-f|--file)\b")
# A shell *segment* that mutates files without going through mu. We tokenise
# with shlex (quote-aware) so text inside a mu `-p "..."` prompt can never be
# mistaken for a redirect or command.
SHELL_MUTATORS = {"cp", "mv", "install", "dd", "truncate", "chmod", "chown", "ln"}
SHELL_DESTRUCTIVE = {"rm", "rmdir", "unlink", "kill", "pkill", "killall"}
# Scratch locations an architect may use for probes without touching project code.
EPHEMERAL_PREFIXES = ("/tmp/", "/private/tmp/", "/var/folders/",
                      "/private/var/folders/", "/dev/", "/dev/shm/")
# Tools that can write code directly (should be unused by an architect).
WRITE_TOOLS = {"write", "edit", "patch", "multiedit", "multiedit_string"}
# opencode v2 code-mode tool: can call other tools from JS, so audit it.
CODE_EXEC_TOOLS = {"execute"}
EXEC_WRITE = re.compile(
    r"(?:tools\.(?:write|edit|bash|shell|patch)\s*\(|\bawait\s+tools\.|Bun\.write\s*\(|Deno\.\w*[Ww]rite|[Ww]riteFile\s*\(|appendFile\s*\()")
PY_WRITE = re.compile(r"""(?:open\s*\([^)]*['"][wax]b?\+?['"]|write_text\s*\(|write_bytes\s*\()""")
ANSI_RE = re.compile(r"\x1b\[[0-9;]*m")
MU_APPLIED = re.compile(r"applied\s+—\s+(\S+)")
FILE_REF = re.compile(r"(?:minikv|tests)/[\w./-]+\.py")
PYTEST_COUNT = re.compile(r"(\d+)\s+(passed|failed|error|errors|skipped)")
# Files that are harness noise, not architect/mu output.
AUDIT_SKIP_PREFIXES = ("tests/", "test_reports/")
AUDIT_SKIP_NAMES = {"cmd.sh", "prompt.txt", "stream.jsonl", "stream.err",
                    "pytest.txt", "transcript.md", "minikv.aof"}
AUDIT_SKIP_DIRS = {"__pycache__", ".pytest_cache", ".git"}


def _tokens(command):
    """Quote-aware tokenisation; prompts stay a single token."""
    try:
        lex = shlex.shlex(command, posix=True, punctuation_chars=";&|<>")
        lex.whitespace_split = True
        return list(lex)
    except ValueError:
        return None


def _ephemeral(path):
    return isinstance(path, str) and (path.startswith(EPHEMERAL_PREFIXES)
                                     or path.startswith(os.path.expanduser("~/tmp/")))


def audit_command(command):
    """Return (mu_count, write_violations[], destructive[]) for one shell call."""
    toks = _tokens(command)
    if toks is None:
        # Unparseable quoting: fall back to a conservative regex count.
        n = 1 if re.search(r"(?:^|\s)mu\s", command) and re.search(r"\s(?:-g|-p)\b", command) else 0
        return n, [], []

    mu_count = sum(1 for t in toks if os.path.basename(t) == "mu")
    if mu_count and not any(t in ("-g", "--goal", "-p", "--prompt") for t in toks):
        mu_count = 0

    writes, destructive = [], []
    for i, tok in enumerate(toks):
        if tok in (">", ">>"):
            nxt = toks[i + 1] if i + 1 < len(toks) else ""
            if nxt and not nxt.startswith("&") and nxt != "/dev/null" and not _ephemeral(nxt):
                writes.append(tok + " " + nxt)
        elif tok == "tee":
            nxt = toks[i + 1] if i + 1 < len(toks) else ""
            if not _ephemeral(nxt):
                writes.append("tee " + nxt)
        elif tok == "sed" and any(t.startswith("-i") for t in toks[i + 1:i + 4]):
            writes.append("sed -i")
        elif tok in SHELL_MUTATORS:
            nxt = toks[i + 1] if i + 1 < len(toks) else ""
            if not _ephemeral(nxt):
                writes.append(tok + " " + nxt)
        elif tok in SHELL_DESTRUCTIVE:
            destructive.append(tok + " " + (toks[i + 1] if i + 1 < len(toks) else ""))
        elif tok == "python3" or tok == "python":
            if i + 1 < len(toks) and toks[i + 1] in ("-c", "-"):
                blob = " ".join(toks[i + 2:])
                if PY_WRITE.search(blob):
                    lits = re.findall(r"['\"]([^'\"]*)['\"]", blob)
                    if not any(_ephemeral(x) for x in lits):
                        writes.append("python -c write")
    return mu_count, writes, destructive


def count_mu_invocations(command):
    n = 0
    for seg in SEGMENT_SPLIT.split(command):
        if MU_SEGMENT.search(seg) and MU_FLAG.search(seg):
            n += 1
    return n


def parse_stream(path):
    tokens = {"input": 0, "output": 0, "reasoning": 0, "cache_read": 0, "cache_write": 0}
    steps = tool_calls = mu_invocations = 0
    architect_write_tools = shell_write_commands = execute_calls = 0
    execute_mutation_calls = 0
    tool_breakdown, text_parts = {}, []
    write_tool_paths, mu_applied_files, suspicious_cmds = [], set(), []
    destructive_cmds = []
    session_id = None

    if not os.path.exists(path):
        return dict(tokens=tokens, steps=0, tool_calls=0, tool_breakdown={},
                    mu_invocations=0, architect_write_tools=0,
                    shell_write_commands=0, execute_calls=0,
                    execute_mutation_calls=0,
                    write_tool_paths=[], mu_applied_files=[],
                    suspicious_shell_commands=[], destructive_shell_commands=[],
                    final_text="", session_id=None)

    with open(path, "r", encoding="utf-8", errors="replace") as fh:
        for line in fh:
            line = line.strip()
            if not line:
                continue
            try:
                ev = json.loads(line)
            except json.JSONDecodeError:
                continue
            session_id = ev.get("sessionID") or session_id
            etype = ev.get("type")
            part = ev.get("part") or {}

            if etype == "step_finish":
                steps += 1
                t = part.get("tokens") or {}
                tokens["input"] += int(t.get("input") or 0)
                tokens["output"] += int(t.get("output") or 0)
                tokens["reasoning"] += int(t.get("reasoning") or 0)
                cache = t.get("cache") or {}
                tokens["cache_read"] += int(cache.get("read") or 0)
                tokens["cache_write"] += int(cache.get("write") or 0)

            elif etype == "tool_use":
                tool_calls += 1
                tool = part.get("tool") or "unknown"
                tool_breakdown[tool] = tool_breakdown.get(tool, 0) + 1
                state = part.get("state") or {}
                inp = state.get("input") or {}
                if tool in CODE_EXEC_TOOLS:
                    execute_calls += 1
                    code = (inp.get("code") if isinstance(inp, dict) else "") or ""
                    if EXEC_WRITE.search(str(code)):
                        execute_mutation_calls += 1
                if tool in WRITE_TOOLS:
                    architect_write_tools += 1
                    if isinstance(inp, dict):
                        p = inp.get("path") or inp.get("filePath") or inp.get("file")
                        if p:
                            write_tool_paths.append(str(p))
                command = inp.get("command") if isinstance(inp, dict) else None
                if isinstance(command, str):
                    mu_n, suspicious, destructive = audit_command(command)
                    mu_invocations += mu_n
                    out_text = ANSI_RE.sub("", str(state.get("output") or ""))
                    if mu_n:
                        mu_applied_files.update(MU_APPLIED.findall(out_text))
                        mu_applied_files.update(FILE_REF.findall(command))
                    if suspicious:
                        shell_write_commands += len(suspicious)
                        suspicious_cmds.extend(suspicious)
                    destructive_cmds.extend(destructive)

            elif etype == "text":
                txt = part.get("text")
                if txt:
                    text_parts.append(txt)

    tokens["total"] = tokens["input"] + tokens["output"]
    return dict(
        tokens=tokens,
        steps=steps,
        tool_calls=tool_calls,
        tool_breakdown=tool_breakdown,
        mu_invocations=mu_invocations,
        architect_write_tools=architect_write_tools,
        shell_write_commands=shell_write_commands,
        execute_calls=execute_calls,
        execute_mutation_calls=execute_mutation_calls,
        write_tool_paths=write_tool_paths,
        mu_applied_files=sorted(mu_applied_files),
        suspicious_shell_commands=suspicious_cmds,
        destructive_shell_commands=destructive_cmds,
        final_text="\n".join(text_parts)[-4000:],
        session_id=session_id,
    )


def parse_pytest(path):
    passed = failed = errors = skipped = 0
    summary = ""
    if os.path.exists(path):
        data = open(path, "r", encoding="utf-8", errors="replace").read()
        for m in PYTEST_COUNT.finditer(data):
            n, kind = int(m.group(1)), m.group(2)
            if kind == "passed":
                passed = max(passed, n)
            elif kind == "failed":
                failed = max(failed, n)
            elif kind.startswith("error"):
                errors = max(errors, n)
            elif kind == "skipped":
                skipped = max(skipped, n)
        lines = [l for l in data.strip().splitlines() if l.strip()]
        summary = lines[-1] if lines else ""
    return dict(passed=passed, failed=failed, errors=errors, skipped=skipped,
                summary=summary, green=(failed == 0 and errors == 0))


def project_inventory(project):
    """Relative paths of every file the architect/mu could have produced."""
    files = []
    for root, dirs, names in os.walk(project):
        dirs[:] = [d for d in dirs if d not in AUDIT_SKIP_DIRS]
        for name in names:
            full = os.path.join(root, name)
            rel = os.path.relpath(full, project)
            if rel in AUDIT_SKIP_NAMES:
                continue
            if any(rel.startswith(p) for p in AUDIT_SKIP_PREFIXES):
                continue
            files.append(rel)
    return sorted(files)


def code_footprint(project):
    total_lines = total_bytes = files = 0
    pkg = os.path.join(project, "minikv")
    if os.path.isdir(pkg):
        for name in sorted(os.listdir(pkg)):
            if not name.endswith(".py"):
                continue
            p = os.path.join(pkg, name)
            if not os.path.isfile(p):
                continue
            files += 1
            b = open(p, "rb").read()
            total_bytes += len(b)
            total_lines += b.decode("utf-8", "replace").count("\n")
    return dict(files=files, lines=total_lines, bytes=total_bytes)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--slug", required=True)
    ap.add_argument("--model", required=True)
    ap.add_argument("--label", required=True)
    ap.add_argument("--architect", required=True)
    ap.add_argument("--elapsed", type=float, default=0.0)
    ap.add_argument("--exit", dest="exit_code", type=int, default=0)
    ap.add_argument("--stream", required=True)
    ap.add_argument("--pytest", required=True)
    ap.add_argument("--project", required=True)
    ap.add_argument("--tests-modified", default="unknown")
    ap.add_argument("--started", default="")
    ap.add_argument("--out", required=True)
    args = ap.parse_args()

    record = {
        "slug": args.slug,
        "model": args.model,
        "label": args.label,
        "architect_model": args.architect,
        "started": args.started,
        "elapsed_seconds": round(args.elapsed, 1),
        "opencode_exit": args.exit_code,
        "tests_modified": args.tests_modified,
    }
    record.update(parse_stream(args.stream))
    record["pytest"] = parse_pytest(args.pytest)
    record["code"] = code_footprint(args.project)

    # ---- mu-only audit -----------------------------------------------------
    # Every project file must be attributable to a mu invocation (or be an
    # explicit architect write, which is a violation). Combined with zero
    # write/execute/shell-write calls, this is the "mu did all the writing"
    # evidence trail.
    project_files = project_inventory(args.project)
    attributed = set(record["mu_applied_files"]) | set(record["write_tool_paths"])
    unattributed = [f for f in project_files if f not in attributed]
    violations = (record["architect_write_tools"] + record["shell_write_commands"]
                  + record["execute_mutation_calls"])
    record["audit"] = {
        "project_files": project_files,
        "attributed_to_mu": sorted(attributed),
        "unattributed_files": unattributed,
        "architect_write_tool_paths": record["write_tool_paths"],
        "suspicious_shell_commands": record["suspicious_shell_commands"],
        "destructive_shell_commands": record["destructive_shell_commands"],
        "execute_calls": record["execute_calls"],
        "execute_mutation_calls": record["execute_mutation_calls"],
        "violations": violations,
        "mu_only": violations == 0 and not unattributed,
    }

    os.makedirs(os.path.dirname(os.path.abspath(args.out)), exist_ok=True)
    with open(args.out, "w", encoding="utf-8") as fh:
        json.dump(record, fh, indent=2)
        fh.write("\n")
    print(json.dumps({k: record[k] for k in
                      ("slug", "elapsed_seconds", "mu_invocations", "tool_calls",
                       "architect_write_tools", "pytest")}, indent=2))


if __name__ == "__main__":
    main()
