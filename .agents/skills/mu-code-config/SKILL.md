---
name: mu-code-config
description: >
  Set up mu (μ-code) infrastructure: create ~/.mu-code/config.json,
  validate the mu script, and verify the LLM model is reachable.
  Invoked by mu-code-delegate on first use or config error.
  Not intended for direct user invocation.
license: Apache-2.0
compatibility: opencode, Claude Code, Pi, Codex CLI, VS Code/Copilot, Cursor, Windsurf
disable-model-invocation: true
---

# mu-code-config — one-time setup for mu-code

Checks and bootstraps the mu runtime environment. Run this before first delegation or when mu fails with a config-related error.

## Prerequisite check

```bash
test -f ~/.mu-code/config.json && echo "found" || echo "missing"
node --check /path/to/mu && echo "valid" || echo "invalid"
```

## Steps

### 1. Ensure config directory exists

```bash
mkdir -p ~/.mu-code
```

### 2. Write default config

If `~/.mu-code/config.json` is missing or malformed, create it:

```json
{
  "model": "llama3.2:3b",
  "ai_base_url": "http://localhost:11434/v1",
  "num_ctx": 8192,
  "auto_approve": true,
  "think": false,
  "tool_output_char_limit": 3000,
  "max_tool_iters": 12,
  "context_token_budget": 6000,
  "history_keep_turns": 4,
  "file_token_limit": 4000
}
```

### 3. Validate mu script

```bash
node --check /path/to/mu
```

### 4. Test model connectivity

```bash
timeout 15 node /path/to/mu -p "ok" 2>&1 | head -20
```

### 5. Report

- All clear: signal ready.
- Any failure: state the exact step and error.
