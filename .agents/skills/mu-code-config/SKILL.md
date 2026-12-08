---
name: mu-code-config
description: >
  Set up mu (μ-code) infrastructure for the Go binary: create
  ~/.mu-code/config.json, verify the installed binary is not the legacy
  Node script, select a local model, and confirm connectivity for the
  architect → worker orchestration contract.
  Invoked by mu-code-delegate on first use or config error.
  Not intended for direct user invocation.
license: Apache-2.0
compatibility: opencode, Claude Code, Pi, Codex CLI, VS Code/Copilot, Cursor, Windsurf
disable-model-invocation: true
---

# mu-code-config — one-time setup for mu-code (Go)

Checks and bootstraps the mu runtime environment. Run this before first
delegation or when mu fails with a config-related error.

## Prerequisite check

```bash
test -f ~/.mu-code/config.json && echo "config found" || echo "config missing"
command -v mu >/dev/null && mu --version || echo "mu not installed"
```

Confirm it is the **Go** binary, not the legacy Node script:

```bash
file "$(command -v mu)"     # expect Mach-O / ELF, never "node script"
```

If it is missing or still Node, install from the checkout:

```bash
./scripts/install.sh --local     # build from source (recommended during dev)
./scripts/install.sh --release   # latest published binary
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
  "model": "ornith:9b",
  "ai_base_url": "http://localhost:11434/v1",
  "num_ctx": 8192,
  "auto_approve": true,
  "think": false,
  "tool_output_char_limit": 3000,
  "max_tool_iters": 12,
  "max_dangerous_per_turn": 6,
  "repeated_error_limit": 3,
  "max_reads_per_turn": 5,
  "context_token_budget": 6000,
  "history_keep_turns": 4,
  "file_token_limit": 4000,
  "max_goal_chars": 300
}
```

Notes:

- `model` is the **worker** model. Pick a fast, reliable coder (`ornith:9b`,
  `gemma4:12b-mlx`, `granite4.2:3b`).
- `auto_approve: true` is required for unattended orchestrator runs.
- Every key can be overridden by environment:
  `MODEL`, `AI_BASE_URL`, `AUTO_APPROVE=1`, `CONTEXT_TOKEN_BUDGET`, …

### 3. Validate the binary

```bash
mu --version
file "$(command -v mu)"
```

The version should be a Go build stamp (e.g. `v1.0.0` or `v1.0.0-2-g6d91b0b`).

### 4. Verify the model exists

```bash
ollama list | grep -F "$(python3 -c 'import json,os;print(json.load(open(os.path.expanduser("~/.mu-code/config.json")))["model"])')"
```

If the model is absent: `ollama pull <model>`.

### 5. Test connectivity (portable)

Always pass `-g` with `-p`; `-p` alone waits for an interactive goal. Do not
depend on GNU `timeout` (absent on macOS):

```bash
mu -g "connectivity test" -p "Reply with exactly: MU_OK"
```

Expect `MU_OK`. To test a specific model without editing the config:

```bash
MODEL=ornith:9b mu -g "connectivity test" -p "Reply with exactly: MU_OK"
```

### 6. Report

- All clear: state the resolved binary path, `mu --version`, and the worker model.
- Any failure: state the exact step and error (missing config, Node binary,
  unreachable Ollama, model not pulled).

## Orchestration readiness

For the architect → worker contract, confirm:

| Check | Command |
|---|---|
| Go binary on `PATH` | `file "$(command -v mu)"` |
| Worker model present | `ollama list` |
| Unattended mutations | `AUTO_APPROVE=1` |
| Config valid JSON | `python3 -m json.tool ~/.mu-code/config.json >/dev/null` |

If you intend to run **mu as the orchestrator**, note the 30s `bash_exec`
limit and use detached nested calls (`nohup … &` + polling), as documented in
`mu-code-delegate` → "Orchestrator mode".
