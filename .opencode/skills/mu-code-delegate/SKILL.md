---
name: mu-code-delegate
description: >
  Use ONLY when delegating small, focused coding tasks to the `mu` CLI tool
  (mu-code) — a micro single-file editing agent that uses local LLMs for
  atomic file edits. Triggers on keywords: "mu", "mu-code", "delegate to mu",
  "use mu", "run mu". NOT for general coding — mu is a lightweight
  line-number-based editor meant for small, self-contained tasks that a fast
  local model can handle.
---

# mu-delegate: delegate small tasks to the mu micro-agent

## What it is

[mu](https://github.com/hrhrprasath/mu) (μ-code) is a **single-file Node.js
CLI tool** that takes atomic file-editing steps from a local LLM (Ollama,
llama.cpp, etc.) and applies them after showing diffs for user approval. It
excels at small, focused tasks — think "rename this variable", "fix this one
function", "add this short helper" — that a fast local model can handle in a
handful of turns.

## When to delegate

Delegate to `mu` when the task is:

- **Small & self-contained** — touches 1–3 files, a few dozen lines
- **Line-oriented** — edits map cleanly to line-number ranges (replace,
  insert, delete)
- **Low reasoning depth** — a 3B–8B local model is sufficient
- **No complex orchestration** — no multi-file refactors, no architectural
  decisions

Do **not** delegate when:

- The task requires architectural reasoning or design choices
- The change spans 5+ files
- The edit involves non-trivial whitespace or indentation reconstruction
  (mu edits by line numbers, so the model must get line numbers right)
- The task needs broad codebase search beyond ripgrep

## How to delegate

Use the `-g` (goal) and `-p` (prompt) flags to run mu non-interactively:

```bash
node mu -g "Goal description" -p "Prompt for the LLM"
```

### How to call mu

From the project root (`/Users/vishrudhhari/Liveproject/mu`), run:

```bash
node mu -g "<one-line goal>" -p "<prompt>"
```

The `-g` flag sets the session goal (shown in the system prompt). The `-p`
flag runs mu in **single-shot mode**: it sends the prompt, enters the
agent-tool loop, and exits when done — no interactive `/goal` prompt needed.

### Environment

mu reads config from `~/.mu-code/config.json` (it should already be set up).
Key settings:

```json
{
  "model": "llama3.2:3b",
  "ai_base_url": "http://localhost:11434/v1",
  "auto_approve": false
}
```

The skill writer should ensure `~/.mu-code/config.json` exists and points to
a running local LLM server before delegating.

## Typical workflow

1. Identify a small task (e.g. "add an option to toggle X", "fix off-by-one
   in Y function", "rename Z to match convention").
2. Formulate a precise prompt — include file paths, line numbers, and the
   exact change needed.
3. Run mu via bash_exec with `-g` and `-p`.
4. Check the output. If mu's diffs looked correct (or if `AUTO_APPROVE` was
   on), verify the result.

## Example

```bash
node mu -g "Add --dry-run flag to deploy command" -p "Add a boolean option
'--dry-run' to the deploy command in src/deploy.js. When set, skip the actual
deployment and just log what would happen. Use the existing option parsing
pattern at line 45."
```

## Important caveats

- mu has **no context of the broader conversation** — each invocation is
  stateless. The prompt must be fully self-contained.
- mu has a **30-second bash timeout** and a **10 MB stdout buffer**. Commands
  that need longer must be split.
- mu defaults to **6000-token context budget** — too small for large files
  or long conversations.
- Every mutation (edit/write/bash) requires **user y/N approval** by default,
  unless `auto_approve: true` is set in config.
