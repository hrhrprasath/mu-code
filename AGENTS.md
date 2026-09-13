# μ-code — Agent Guide

## Project Overview

μ-code is a **micro coding agent for local LLMs** — a native Go CLI that takes atomic, single-file editing steps from an LLM and applies them with user approval. It's designed to pair with a "top-tier architect" model: the big model plans, μ executes small steps locally using fast open-weight models.

- **Language:** Go (>= 1.22, stdlib only, zero third-party dependencies)
- **License:** Apache 2.0
- **Repository:** https://github.com/hrhrprasath/mu-code
- **Author:** Hari hara prasad Viswanathan
- **Distribution:** single native binaries (linux/darwin/windows, amd64+arm64) built by a GitHub Actions pipeline on release tags

## Project Structure

`/Users/vishrudhhari/Liveproject/mu/` is a flat Go module (`package main` at the root):

```
main.go        — CLI flag parsing, help, banner, interactive REPL, in-session commands
agent.go       — agentTurn loop, tool name/arg normalization, confirmations
llm.go         — message types, tool schemas, callLLM(), validateModel(), history trimming
tools.go       — the 4 tool implementations (read/write/edit/bash) + alias maps
diff.go        — LCS diff, formatDiff, previewArgs for the confirm prompt
config.go      — ~/.mu-code/config.json load/save/apply + env overrides
context.go     — file preloading, binary detection, token estimation
main_test.go   — unit tests
README.md      — docs, usage, config reference
CONTRIBUTING.md — contribution guidelines
LICENSE        — Apache 2.0
AGENTS.md      — this file
```

## Architecture

Go source is split into a few `package main` files (stdlib only). The binary entrypoint is `main()` in `main.go`. Config and state live as package-level vars (mirroring the previous single-module layout). The output binary is fully static (`CGO_ENABLED=0`) so it runs on any machine.

### Key Functions

| Function | File | Purpose |
|---|---|---|
| `loadConfig()` / `applyConfig()` / `applyEnvOverrides()` | config.go | Config file + env merge |
| `validateModel()` | llm.go | Checks model exists via `/models` |
| `looksBinary(buf)` | context.go | Detects binary files |
| `estimateTokens(text)` | context.go | Rough token counter (len/4) |
| `trimHistoryForContext()` | llm.go | Keeps history within token budget |
| `loadFileForContext()` | context.go | Preloads files into system prompt |
| `toolReadFile/WriteFile/EditFile/BashExec` | tools.go | The 4 tools |
| `callLLM(messages)` | llm.go | POST to OpenAI-compatible API |
| `lcsDiff(old, new)` | diff.go | LCS-based diff for preview |
| `previewArgs(name, args)` | diff.go | Diff preview for confirm prompt |
| `confirm(promptText)` | agent.go | User y/N confirmation |
| `resolveToolName()` / `normalizeArgKeys()` | agent.go | Fuzzy tool/arg names → canonical |
| `agentTurn(history, session)` | agent.go | Main LLM-tool loop (`MAX_TOOL_ITERS`) |
| `parseArgs(argv)` / `printHelp()` / `main()` | main.go | CLI entry + REPL |

## Tools Available to the LLM

The model gets exactly 4 tools. Each mutation (edit/write/bash) shows a diff and requires user approval (`AUTO_APPROVE` skips y/N but still shows the diff).

| Tool | What it does | Dangerous? |
|---|---|---|
| `read_file` | Read text file, optionally by 1-indexed line range | No |
| `edit_file` | Replace lines start_line–end_line with new_str | Yes |
| `write_file` | Write/append content to file (creates dirs) | Yes |
| `bash_exec` | Run shell command (30s timeout, 10MB buffer) | Yes |

The tool also normalizes many aliases for tool names and argument keys (e.g., `edit_file`/`edit`/`editfile`; `path`/`file`/`filename`).

## Key Design Principles

- **One file at a time** — no multi-file orchestration
- **Search only with ripgrep** (`rg -n`) via `bash_exec` — no LSP, no symbol index
- **Line-number editing** — the model never reproduces whitespace from memory
- **Small context window** — default 6000-token budget, aggressive trimming
- **Safety by default** — every mutation requires y/N approval
- **Zero dependencies** — Go stdlib only (`net/http`, `os/exec`, `bufio`, …)
- **Native single binary** — cross-compiled for linux/darwin/windows via CI

## Configuration

Reads from `~/.mu-code/config.json` (all optional):

```json
{
  "model": "llama3.2:3b",
  "ai_base_url": "http://localhost:11434/v1",
  "num_ctx": 8192,
  "auto_approve": false,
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

Env vars override (uppercased same keys, e.g., `MODEL`, `AI_BASE_URL`, `AUTO_APPROVE=1`).

## CLI Usage

```
mu [options] [--file <path>]...

  -f, --file <path>    Preload a file (repeatable)
  -g, --goal <text>    Set session goal (skip interactive prompt)
  -p, --prompt <text>  Run once non-interactively and exit
  --think              Enable reasoning mode (for Qwen3, deepseek-r1, etc.)
  -v, --version        Show version
  -h, --help           Show help
```

## In-Session Commands

| Command | Description |
|---|---|
| `/goal` | Show current session goal |
| `/goal <text>` | Update session goal |
| `/debug` | Show token budget breakdown |
| `/exit`, `/quit` | Exit |
| `` ``` `` | Multi-line input |

## Testing & Validation

Per `CONTRIBUTING.md`:
- Formatting: `gofmt -l .` (must be empty)
- Static analysis: `go vet ./...`
- Unit tests: `go test ./...` (see `main_test.go`)
- Local build: `go build -o mu .`

## Code Conventions

- Go stdlib only, minimal comments
- All config/state as package-level vars
- Top-level functions (no classes)
- Error messages use ANSI color codes directly (`\x1b[3Xm`)
- No linter config, no formatter config beyond `gofmt`

## Release Pipeline

`.github/workflows/build.yml` is the single pipeline:
- **Push / PR** → `go vet` + `go test` + cross-compiled build for linux/darwin/windows (amd64+arm64)
- **Tag `v*`** → archives + `SHA256SUMS` attached to a GitHub Release; version stamped via `-X main.version`

## Git History

Active development. The `main` branch holds the pre-Go "beta" Node version; the Go rewrite lives on `go-rewrite` (to be merged to `main`).