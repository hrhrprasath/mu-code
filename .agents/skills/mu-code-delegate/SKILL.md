---
name: mu-code-delegate
description: >
  Delegate atomic line-number edits to mu (μ-code), a single-file
  Node.js CLI agent for local LLMs. The host AI does all reasoning
  and planning; mu only executes precise read/edit/write/bash steps.
  Triggers on: mu, mu-code, delegate.
license: Apache-2.0
compatibility: opencode, Claude Code, Pi, Codex CLI, VS Code/Copilot, Cursor, Windsurf
---

# mu-code-delegate — delegate execution, keep reasoning here

## Design principle

**You reason. Mu executes.**

You handle all understanding, searching, and planning. Mu only runs the tool calls — `read_file`, `edit_file`, `write_file`, `bash_exec` — via its own local LLM in stateless single-shot sessions.

## When to delegate

Delegate an **atomic execution step** when:

- You know the exact file, line numbers, and replacement text
- The change touches 1-3 files, a few dozen lines
- You want automated diffs with user approval

Do **not** delegate when:

- You still need to reason about the approach — do that first
- The change spans 5+ files (split into multiple mu calls)
- Broad codebase search is needed — do it here, then delegate the edit

## Before first use

Verify the config exists:

```bash
test -f ~/.mu-code/config.json && echo "ready" || echo "config missing"
```

If missing, invoke the `mu-code-config` skill to bootstrap.

## Delegation workflow

### 1. Reason

Search the codebase with grep/read, plan the change, determine exact file paths and line numbers.

### 2. Delegate

Run mu in single-shot mode:

```bash
node /path/to/mu -g "<one-line goal>" -p "<precise instructions>"
```

| Flag | Purpose |
|------|---------|
| `-g` | Session goal (short description) |
| `-p` | Exact instructions. Runs mu non-interactively |

Prompt rules:
- Include file paths and line numbers — mu has no broader context
- One step per invocation — mu is stateless
- No reasoning — just "edit file X lines A-B to Y"
- Name the target tool: `edit_file`, `write_file`, or `bash_exec`

### 3. Inspect

Check mu's output. If it failed, refine the prompt and retry.

### 4. Verify

Run final checks (`node --check`, syntax validation, test).

## Example

**Your reasoning** (not delegated):

> I need a `--dry-run` flag in `parseArgs`. Line 1501 is the function, options at 1510.

**Delegated step:**

```bash
node ./mu -g "Add --dry-run option" \
  -p "In mu line 1510, add to the options object: {
    name: 'dry-run',
    alias: 'd',
    type: 'boolean',
    description: 'Preview without applying'
  }. Follow existing entry formatting."
```

## mu reference

| Property | Value |
|----------|-------|
| Language | JS (Node >= 18, zero deps) |
| Config | `~/.mu-code/config.json` |
| Default model | llama3.2:3b via Ollama :11434 |
| Context | 6000 tokens |
| Timeout | 30s bash, 10MB stdout |
| Approval | y/N per mutation; `auto_approve: true` to skip |
| Tools | `read_file`, `write_file`, `edit_file`, `bash_exec` |

## Caveats

- **Stateless** — every prompt must be self-contained with paths and line numbers.
- **Tiny context** — keep prompts tight; no irrelevant code or history.
- **Config required** — `~/.mu-code/config.json` must exist. Run `mu-code-config` if missing.
- **User approval** — mutations show a diff and wait for y/N unless `auto_approve` is set.
