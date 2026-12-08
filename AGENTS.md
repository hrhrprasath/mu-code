# μ-code — Agent Guide

## Project Overview

μ-code is a **micro coding agent for local LLMs** — a native Go CLI that takes atomic, single-file editing steps from an LLM and applies them with user approval. It's designed to pair with a "top-tier architect" model: the big model plans, μ executes small steps locally using fast open-weight models.

- **Language:** Go (>= 1.22, stdlib only, zero third-party dependencies)
- **License:** Apache 2.0
- **Repository:** https://github.com/hrhrprasath/mu-code
- **Author:** Hari hara prasad Viswanathan
- **Distribution:** single native binaries (linux/darwin/windows, amd64+arm64) built by a GitHub Actions pipeline on release tags

## Project Structure

```
cmd/mu/            — main(): thin entrypoint that calls app.Run()
internal/
  app/             — CLI flag parsing, help, banner, REPL, in-session commands, Version
  agent/           — agentTurn loop, tool name/arg normalization, confirmations
  llm/             — message types, tool schemas, CallLLM(), ValidateModel(), history trimming
  tools/           — the 4 tool implementations (read/write/edit/bash), previews, arg helpers
  diff/            — LCS diff rendering for the approval prompt
  filectx/         — file preloading, binary detection, token estimation
  config/          — ~/.mu-code/config.json load/save/apply + env overrides
  ui/              — ANSI colours, prompts, line input, confirmation
docs/              — TOKEN_REDUCTION.md (delegation field notes)
site/              — index.html landing page
scripts/           — install.sh
test_reports/      — delegation benchmark reports + harness/ (see below)
README.md          — docs, usage, config reference
CONTRIBUTING.md    — contribution guidelines
AGENTS.md          — this file
LICENSE            — Apache 2.0
```

## Architecture

The Go source is a stdlib-only module split into focused `internal/` packages;
`cmd/mu` only wires `app.Run()`. Packages depend in one direction —
`app → agent → llm/tools → diff/filectx/config/ui` — so there are no cycles.
Tunable settings live as exported vars in `config`, read by every package.
The output binary is fully static (`CGO_ENABLED=0`) so it runs on any machine.

### Key Functions

| Function | Package | Purpose |
|---|---|---|
| `config.Load` / `config.Apply` / `config.ApplyEnvOverrides` | config | Config file + env merge |
| `llm.ValidateModel()` | llm | Checks model exists via `/models` |
| `filectx.LooksBinary(buf)` | filectx | Detects binary files |
| `filectx.EstimateTokens(text)` | filectx | Rough token counter (len/4) |
| `llm.TrimHistoryForContext()` | llm | Keeps history within token budget |
| `filectx.LoadFileForContext()` | filectx | Preloads files into system prompt |
| `tools.ReadFile/WriteFile/EditFile/BashExec` | tools | The 4 tools |
| `llm.CallLLM(messages)` | llm | POST to OpenAI-compatible API |
| `diff.LCS(old, new)` | diff | LCS-based diff for preview |
| `tools.PreviewArgs(name, args)` | tools | Diff preview for confirm prompt |
| `ui.Confirm(preview)` | ui | User y/N confirmation |
| `agent.resolveToolName` / `normalizeArgKeys` | agent | Fuzzy tool/arg names → canonical |
| `agent.Turn(history, session)` | agent | Main LLM-tool loop (`MAX_TOOL_ITERS`) |
| `app.parseArgs` / `printHelp` / `Run` | app | CLI entry + REPL |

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
- Unit tests: `go test ./...` (tests live next to each package, e.g. `internal/llm/llm_test.go`)
- Local build: `go build -o mu ./cmd/mu`

### Delegation benchmark (`test_reports/harness/`)

Reproducible end-to-end suite for the architect + worker pattern: headless
`opencode` plans/delegates (never writes code) and this repo's `mu` executes the
edits with a chosen local Ollama model.

```bash
./test_reports/harness/run.sh          # interactive: asks which scenario to run
./test_reports/harness/run.sh --all    # all scenarios
```

It rebuilds `mu`, runs each scenario in an isolated `test_reports/runs/<slug>/`
against a frozen pytest suite, then regenerates `test_reports/README.md` plus
`test_reports/results/<slug>.md`. See `test_reports/harness/README.md` for
details. `runs/` and `bin/` are git-ignored; `results/` and the summary are
meant to be committed.

## Code Conventions

- Go stdlib only, minimal comments
- All config/state as package-level vars
- Top-level functions (no classes)
- Error messages use ANSI color codes directly (`\x1b[3Xm`)
- No linter config, no formatter config beyond `gofmt`

## Release Pipeline

`.github/workflows/build.yml` is the single pipeline:
- **Push / PR** → `go vet` + `go test` + cross-compiled build for linux/darwin/windows (amd64+arm64)
- **Tag `v*`** → archives + `SHA256SUMS` attached to a GitHub Release; version stamped via `-X github.com/hrhrprasath/mu-code/internal/app.Version`

## Git History

`v1.0.0` is the first stable Go release. The `main` branch holds the Go implementation; the pre-Go "beta" Node version lives in history before `v1.0.0`.