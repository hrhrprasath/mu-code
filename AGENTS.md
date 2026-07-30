# μ-code — Agent Guide

## Project Overview

μ-code is a **micro coding agent for local LLMs** — a single-file Node.js CLI tool that takes atomic, single-file editing steps from an LLM and applies them with user approval. It's designed to pair with a "top-tier architect" model: the big model plans, μ executes small steps locally using fast open-weight models.

- **Language:** JavaScript (Node.js >= 18, zero dependencies, core modules only)
- **License:** Apache 2.0
- **Repository:** https://github.com/hrhrprasath/mu
- **Author:** hrhrprasath

## Project Structure

`/Users/vishrudhhari/Liveproject/mu/` is a flat layout:

```
mu        — 1891-line Node.js CLI (the entire application)
README.md — docs, usage, config reference
package.json — npm metadata, bin entry
CONTRIBUTING.md — contribution guidelines
LICENSE — Apache 2.0
AGENTS.md — this file
```

## Architecture: Single File (`mu`)

Everything lives in one file: `/Users/vishrudhhari/Liveproject/mu/mu` (1891 lines). The pattern is: all functions are declared as regular or async functions at the top level, no classes, no modules, no imports beyond Node.js core (`fs`, `path`, `readline`, `child_process`). The script starts executing at the bottom via `main()`.

### Key Functions

| Function | Lines | Purpose |
|---|---|---|
| `loadConfig()` | 64 | Reads `~/.mu-code/config.json` |
| `saveConfig(cfg)` | 73 | Writes config file |
| `applyConfig(cfg)` | 81 | Merges config into globals |
| `applyEnvOverrides()` | 99 | Env vars override config |
| `validateModel()` | 125 | Checks model exists via API |
| `looksBinary(buffer)` | 261 | Detects binary files |
| `estimateTokens(text)` | 273 | Rough token counter |
| `trimHistoryForContext()` | 327 | Keeps history within token budget |
| `loadFileForContext()` | 363 | Preloads files into system prompt |
| `toolReadFile(args)` | 473 | Read file by path + optional line range |
| `toolWriteFile(args)` | 507 | Write/append file |
| `toolEditFile(args)` | 529 | Replace lines by line number |
| `toolBashExec(args)` | 566 | Run shell command (30s timeout) |
| `callLLM(messages)` | 769 | POST to OpenAI-compatible API |
| `lcsDiff(oldLines, newLines)` | 820 | LCS-based diff for preview |
| `previewArgs(name, args)` | 990 | Generates diff preview for confirm prompt |
| `confirm(rl, promptText)` | 1063 | User y/N confirmation |
| `resolveToolName(rawName)` | 1198 | Maps fuzzy tool names to canonical |
| `normalizeArgKeys(name, args)` | 1250 | Maps fuzzy arg names to canonical |
| `agentTurn(history, rl, session)` | 1281 | Main LLM-tool loop (up to MAX_TOOL_ITERS) |
| `parseArgs(argv)` | 1501 | CLI flag parser |
| `printHelp()` | 1542 | Help text |
| `main()` | 1664 | Entry point |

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
- **Zero dependencies** — only Node.js core modules
- **Single-file project** — all code in `mu`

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
- Run `node --check mu` to validate syntax
- No test framework is set up; no test files exist
- Testing approach: manual / ad-hoc

## Code Conventions

- Single file, zero dependencies, minimal comments
- "use strict" at top
- All config stored as module-level `let` variables
- All functions are top-level declarations (not arrow functions assigned to const)
- Error messages use ANSI color codes directly (`\x1b[3Xm`)
- No TypeScript, no linter config, no formatter config

## Git History

The repo has 3 commits: initial beta release, README updates, and a bug fix. Active development.
