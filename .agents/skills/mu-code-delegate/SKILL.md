---
name: mu-code-delegate
description: >
  Delegate atomic line-number edits to mu (μ-code), a native Go binary CLI
  agent for local LLMs, and apply the architect → worker orchestration
  contract. The host AI does all reasoning and planning; mu only executes
  precise read/edit/write/bash steps. Triggers on: mu, mu-code, delegate,
  orchestrate, architect, worker.
license: Apache-2.0
compatibility: opencode, Claude Code, Pi, Codex CLI, VS Code/Copilot, Cursor, Windsurf
---

# mu-code-delegate — delegate execution, keep reasoning here

## Design principle

**You reason. Mu executes.**

You handle all understanding, searching, and planning. Mu only runs the tool
calls — `read_file`, `edit_file`, `write_file`, `bash_exec` — via its own local
LLM in stateless single-shot sessions.

## Orchestration contract

This is the contract between the two roles. Treat it as hard rules.

| Role | Runs where | May do | Must never do |
|---|---|---|---|
| **Architect** (you) | host AI (opencode, etc.) | read, search, plan, delegate, verify | write code, edit files, run mutating shell |
| **Worker** (mu) | local binary + local model | `read_file`, `edit_file`, `write_file`, `bash_exec` | plan beyond one atomic step |

Rules:

1. **Every file mutation goes through mu.** No `write`/`edit`/`patch` tool, no
   redirects (`>`), no `tee`, no `sed -i`, no `cp`/`mv`/`dd`. If it changes the
   repo, it is a mu call.
2. **One atomic step per invocation.** One file, one concern. Never ask mu to
   build a multi-file feature in one prompt.
3. **Prompts are self-contained.** Always name the exact path, the exact tool,
   and the exact content/spec. mu is stateless and has no memory of prior calls.
4. **Never modify the acceptance tests.** Treat `tests/` as read-only. If you
   must read them, read them; never rewrite them to pass the suite.
5. **Verify independently.** Run the tests/build yourself after mu returns.
   Never trust mu's summary — inspect the file or run the check.
6. **Failure policy.** If a mu call is wrong, refine the prompt and retry. If
   mu itself is broken (binary, config, API, malformed tool calls), report the
   exact error and stop — do not work around it by writing code yourself.
7. **Stay in the project directory.** Run mu with its working directory set to
   the project root so relative paths land correctly.

## When to delegate

Delegate an **atomic execution step** when:

- You know the exact file, line numbers, and replacement text
- The change touches 1–3 files, a few dozen lines
- You want automated diffs with approval

Do **not** delegate when:

- You still need to reason about the approach — do that first
- The change spans 5+ files (split into multiple mu calls)
- Broad codebase search is needed — do it here, then delegate the edit

## Before first use

```bash
test -f ~/.mu-code/config.json && echo "config ready" || echo "config missing"
command -v mu >/dev/null && mu --version || echo "mu not installed"
```

Confirm you have the **Go binary**, not the legacy Node script:

```bash
file "$(command -v mu)"     # expect: Mach-O ... / ELF ...  (NOT "node script")
```

If the config is missing, invoke the `mu-code-config` skill. If the binary is
missing or is the old Node build, reinstall from the checkout:

```bash
./scripts/install.sh --local     # build from source
./scripts/install.sh --release   # latest release
```

## Delegation workflow

### 1. Reason

Search the codebase with grep/read, plan the change, determine exact file paths
and line numbers.

### 2. Delegate

Run mu in single-shot mode. Always pass both `-g` and `-p`; `-p` alone expects
an interactive goal and will not run unattended.

```bash
mu -g "<one-line goal>" -p "<precise instructions>"
```

| Flag | Purpose |
|------|---------|
| `-g` | Session goal (short description) — required for non-interactive runs |
| `-p` | Exact instructions. Runs one turn and exits |
| `-f` | Preload a file into context (repeatable) |
| `--think` | Enable reasoning mode for thinking models |

Environment overrides (read at startup):

| Variable | Effect |
|---|---|
| `MODEL` | local Ollama model (e.g. `ornith:9b`) |
| `AI_BASE_URL` | OpenAI-compatible endpoint (e.g. `http://localhost:11434/v1`) |
| `AUTO_APPROVE=1` | accept every mutation without y/N (still prints diffs) |

Prompt rules:

- Include file paths and line numbers — mu has no broader context
- One step per invocation — mu is stateless
- No reasoning — just "edit file X lines A–B to Y"
- Name the target tool: `edit_file`, `write_file`, or `bash_exec`

### 3. Inspect

Check mu's output for `✓ ... applied — <path>` (or a diff). If it failed, refine
the prompt and retry.

### 4. Verify

Run the final checks yourself: build, syntax validation, `pytest`/`go test`.

## Example

**Your reasoning** (not delegated):

> Add a `--dry-run` flag to `parseArgs`; options are declared around line 48.

**Delegated step:**

```bash
mu -g "Add --dry-run flag" \
  -p "Use edit_file on cmd/mu/main.go. In the flags section after the --prompt
  case, add: case \"--dry-run\": opts.dryRun = true. Do not change anything else."
```

## Orchestrator mode (mu as the orchestrator)

You can run the whole loop locally: mu plans, mu delegates. This is useful when
no cloud architect is available, but it is weaker than using a host AI.

```
mu (MODEL=gemma4:12b)  ← orchestrator: plans, inspects, delegates
   └─ bash_exec → mu (MODEL=ornith:9b)  ← worker: writes the code
```

Give the orchestrator a strict contract in its `-p` prompt: **"Do not use
write_file or edit_file yourself. Use bash_exec to call the worker for every
mutation."** Then make every nested call pin the worker model explicitly:

```bash
MODEL=ornith:9b AI_BASE_URL=http://localhost:11434/v1 AUTO_APPROVE=1 \
  mu -g "<goal>" -p "<atomic instructions>"
```

### Hard limit: 30s `bash_exec`

mu's shell tool has a fixed **30-second** timeout (`bashTimeoutMS` in
`internal/tools/tools.go`). A nested worker generating a real module usually
takes 40–180s, so a foreground nested call gets killed. Workarounds:

- Keep nested tasks tiny enough to finish in <30s, or
- Launch the worker detached and poll:

```bash
nohup env MODEL=ornith:9b AUTO_APPROVE=1 mu -g "<goal>" -p "<instructions>" \
  > /tmp/mu-worker.log 2>&1 &
echo $!        # then poll the log / target file in later calls
```

### Recommendation

For real work, prefer a **host architect** (opencode with a cloud or local model
via `architect_model`) + **mu worker**. It has skills, broad search, and no 30s
shell cap. Use mu-as-orchestrator only for fully local, small tasks.

## Model roles (observed in benchmarks)

| Model | Role fit | Notes |
|---|---|---|
| `ornith:9b` | worker | fastest, clean runs; good default coder |
| `gemma4:12b-mlx` | worker | most reliable coder, ~2× slower |
| `granite4.2:3b` | worker | fast, needs an explicit interface contract |
| `qwen3.5:9b-mlx` | worker | correct but slowest / most tool calls |
| any strong model | architect | planning quality drives the run |

## mu reference

| Property | Value |
|----------|-------|
| Language | Go (single native binary, stdlib only) |
| Config | `~/.mu-code/config.json` |
| Default model | llama3.2:3b via Ollama :11434 |
| Context | 6000 tokens (configurable) |
| Timeout | 30s `bash_exec`, 10MB stdout |
| Approval | y/N per mutation; `AUTO_APPROVE=1` or `auto_approve: true` to skip |
| Tools | `read_file`, `write_file`, `edit_file`, `bash_exec` |

## Caveats

- **Stateless** — every prompt must be self-contained with paths and line numbers.
- **Tiny context** — keep prompts tight; no irrelevant code or history.
- **`-g` + `-p` together** — `-p` alone prompts for a goal and won't run unattended.
- **Config required** — `~/.mu-code/config.json` must exist. Run `mu-code-config` if missing.
- **User approval** — mutations show a diff and wait for y/N unless auto-approve is set.
- **Audit your run** — the architect must leave an evidence trail (commands + diffs)
  that every file came from mu.
