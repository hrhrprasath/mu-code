# Runbook — μ-code Delegation Benchmark

How the realistic end-to-end test is built, what data/prompt it uses, and how to
re-run it for an updated benchmark.

The original experiments live in `../../mu-test/` (three hand-run project copies:
`test-application`, `test-application-gemma4`, `test-application-granite`). Those
were **manual** runs from the Node era: the architect also authored the tests, so
every run could pass a different (possibly weaker) suite. The harness in this
directory replaces them with a **reproducible, isolated, frozen-test** run.

---

## 1. What the test proves

It measures the **architect + worker** pattern:

- **Architect** = headless `opencode` on a strong cloud model. It may only plan,
  read, inspect, and delegate — **never write code**.
- **Worker** = this repo's Go `mu` binary driven by a **local Ollama model**
  (`granite4.2:3b`, `ornith:9b`, `gemma4:12b-mlx`, `qwen3.5:9b-mlx`, …). Every
  file operation is a tiny `mu -g … -p …` call.

Pass criteria are objective and independent: a **fixed pytest suite** seeded into
the run directory must be green, and the architect must not have modified it or
written code itself.

Why this is a fair benchmark:

| Property | Implementation |
|---|---|
| Same task for every model | `prompt.md` (only `{{MODEL}}` changes) |
| Same acceptance tests | `harness/tests/test_minikv.py` (frozen, hashed before/after) |
| Same starting state | fresh empty dir + seeded `tests/` per run |
| Independent verification | harness runs `pytest` itself after opencode exits |
| No self-grading | architect is forbidden from touching `tests/` |
| Reproducible metrics | `analyze.py` parses the JSON event stream |

---

## 2. Data and prompt

### 2.1 The prompt (`prompt.md`)

The exact prompt is version-controlled in [`prompt.md`](./prompt.md). Structure:

1. **Role contract** — "YOU are an architect… never write any code, only delegate
   it to mu-code… understand mu-code limitations… report issues and exit."
2. **Environment** — fresh empty dir, a pytest suite already exists at `tests/`,
   do not modify it; implement `minikv/` until `pytest` is green.
3. **Model line** — `{{MODEL}}` is replaced at run time with the local model the
   architect must pass to mu (`MODEL=<model>` is exported in `cmd.sh`).
4. **Task spec** — build MiniKV: thread-safe KV store with TTL, LRU eviction, AOF
   persistence, and a string-command parser.
5. **Interface contract** — pins the exact names the tests import:
   `minikv.store.KVStore`, `minikv.eviction.LRUCache`, `minikv.persistence.AOF`,
   `minikv.parser.execute_command`.
6. **Workflow** — read files, implement one module at a time, run `pytest`, keep
   delegating fixes, stop when green.

The prompt is rendered per run into `runs/<slug>/prompt.txt` (verbatim copy with
the model substituted) and fed to `opencode run` by `runs/<slug>/cmd.sh`.

### 2.2 The seeded tests (`tests/test_minikv.py`)

21 tests, 202 lines, grouped by module:

| Group | Count | What it checks |
|---|---|---|
| `eviction.py` | 5 | put/get, eviction on overflow, get updates recency, keys oldest-first, update doesn't grow |
| `store.py` | 9 | set/get, missing→None, delete, exists, expire-missing→False, TTL expiry, expire updates TTL, LRU eviction via capacity, concurrent access (threads) |
| `persistence.py` | 2 | append→save→load round-trip, missing file→`[]` |
| `parser.py` | 5 | SET/GET, DEL, EXISTS, EXPIRE, SET with TTL + default store |

The suite is copied in fresh for each scenario and SHA-256 hashed before/after.
`tests_modified` in the result records whether the architect altered it.

### 2.3 Scenarios (`config.json`)

`config.json` holds the architect model, Ollama base URL, per-scenario timeout,
and the model list:

| # | slug | local model |
|---|------|-------------|
| 1 | `ornith-9b` | `ornith:9b` |
| 2 | `gemma4-12b` | `gemma4:12b-mlx` |
| 3 | `granite4.2-3b` | `granite4.2:3b` |
| 4 | `qwen3.5-9b` | `qwen3.5:9b-mlx` |

Add/remove models by editing the `scenarios` array — no code changes needed.

---

## 3. How one run works

```
run.sh [slug|--all] [-y]
  ├─ check_prereqs          python3+pytest, go, opencode, Ollama reachable
  ├─ build_mu               CGO_ENABLED=0 go build → harness/bin/mu (version stamped)
  └─ for each selected slug:
       run_scenario.sh <slug>
         ├─ rm -rf runs/<slug>; seed tests/ ; hash it
         ├─ render prompt.txt (substitute {{MODEL}})
         ├─ write cmd.sh: MODEL=<model> AI_BASE_URL=… AUTO_APPROVE=1 PATH=bin:$PATH
         │                opencode run --standalone --auto --format json -m <architect>
         ├─ execute under max_run_seconds (default 3600)
         ├─ run python3 -m pytest -q tests/   (independent verification)
         ├─ re-hash tests → tests_modified
         ├─ analyze.py → results/<slug>.json  (+ mu-only audit)
         └─ transcript.py → runs/<slug>/transcript.md + results/<slug>.transcript.md
  └─ render_report.py        → ../README.md + results/<slug>.md
```

Per-run artefacts in `runs/<slug>/` (git-ignored): `prompt.txt`, `cmd.sh`,
`stream.jsonl` (event stream), `stream.err`, `pytest.txt`, `transcript.md`
(readable architect↔mu conversation), generated `minikv/`.

### Conversation capture

Everything the architect and mu said is in `runs/<slug>/stream.jsonl` (raw JSONL:
each shell command plus its full stdout/stderr). `transcript.py` renders that into
`runs/<slug>/transcript.md` and `results/<slug>.transcript.md`:

- architect reasoning text and every tool call (command verbatim),
- tool output, including mu's `→ write_file(...)` and `✓ ... applied — path` lines,
- per-step token usage,
- a **Delegation summary** table (mu goal → files referenced/applied).

The opencode session is also retrievable independently:
`opencode session export <session_id>` (the id is in the result JSON).

### Verifying "mu wrote everything"

`analyze.py` builds an evidence trail (`audit` in `results/<slug>.json`):

| Check | How |
|---|---|
| Architect write tools | counts `write/edit/patch/multiedit` tool calls + their target paths |
| Architect shell writes | quote-aware (shlex) scan for redirects, `tee`, `sed -i`, `cp/mv/install/dd/truncate/chmod`, `python -c open(...)` — prompts inside `mu -p "..."` are one token, so they can't false-positive |
| Code-mode `execute` writes | inspects the JS for `tools.write(`, `tools.bash(`, `Bun.write(`… |
| File attribution | every project file must appear in a mu invocation or its output; leftovers are `unattributed_files` |
| Suite tampering | `tests/test_minikv.py` SHA-256 before/after |

`audit.mu_only` is true only when there are **zero write violations and zero
unattributed files**. The runbook verdict appears in `results/<slug>.md`.

Limit: attribution is from recorded commands/outputs, not a syscall sandbox. It
raises the bar (catches the realistic vectors) but is not a kernel-level guarantee;
the full transcript is committed so a human can audit every step.


### Isolation / routing

- Each scenario runs in `runs/<slug>/`, which is the architect's cwd, so relative
  paths in its `mu` calls land in the right place.
- `--standalone` gives a private opencode server so the exported `MODEL`,
  `AI_BASE_URL`, `AUTO_APPROVE` and `harness/bin` on `PATH` reach the architect's
  shell tool → `mu`.
- `--auto` (opencode) + `AUTO_APPROVE=1` (mu) make the run unattended; approvals
  are still shown as diffs but auto-accepted.

---

## 4. Runbook (step by step)

### 4.0 Prerequisites

```bash
python3 -c 'import pytest'      # pytest 9.x
go version                      # any modern Go
opencode --version
curl -s http://localhost:11434/api/version   # Ollama up
ollama list                     # every model in config.json is present
test -f ~/.mu-code/config.json  # mu config (auto_approve, num_ctx, …)
```

The architect's skills are read from `~/.agents/skills/` (`mu-code-delegate`,
`mu-code-config`); the repo copies live in `.agents/skills/`.

### 4.1 Interactive (default)

```bash
./test_reports/harness/run.sh
# pick 1–4, "a" for all, or a comma list like "1,3"
```

### 4.2 One scenario (non-interactive)

```bash
./test_reports/harness/run.sh granite4.2-3b -y
```

### 4.3 Full benchmark / automation (non-interactive)

```bash
./test_reports/harness/run.sh --all -y
```

This is the existing automation. It rebuilds `mu`, runs **all** scenarios
sequentially, verifies each with pytest, writes `results/*.json`, and regenerates
`test_reports/README.md` + `results/*.md`.

To run it fully detached (survives the terminal):

```bash
nohup ./test_reports/harness/run.sh --all -y > test_reports/harness/bench.log 2>&1 &
```

Then commit the artefacts:

```bash
git add test_reports/results test_reports/README.md
git commit -m "bench: rerun delegation benchmark (Go $(go version | awk '{print $3}'))"
```

> Runs are long: ≈9–50 min each, CPU/GPU-bound. `runs/` and `bin/` are git-ignored;
> `results/*.json`, `results/*.md` and `test_reports/README.md` are meant to be
> committed.

---

## 5. Metrics produced (`results/<slug>.json` → `results/<slug>.md`)

| Field | Meaning |
|---|---|
| `elapsed_seconds` | wall-clock for the scenario |
| `mu_invocations` | `mu -g/-p` calls found in the architect's shell commands |
| `tool_calls` / `tool_breakdown` | every architect tool call, by tool |
| `architect_write_tools` / `shell_write_commands` | code the architect wrote itself (should be 0) |
| `tokens.input/output/reasoning/cache_*` | architect token spend, summed from `step_finish` |
| `pytest.{passed,failed,errors,green}` | independent pytest outcome |
| `code.{files,lines,bytes}` | generated `minikv/*.py` footprint |
| `tests_modified` | whether the seeded suite was altered |

`render_report.py` also derives the "Key insights" block (fastest / cleanest
suite / fewest mu invocations / green runs) and a per-scenario report containing
the architect's final message.

---

## 6. Updating the benchmark with the current Go build

Environment used for the current rerun:

| Component | Version |
|---|---|
| Go | 1.26.6 darwin/arm64 |
| mu | built from HEAD, stamped `git describe --tags --always --dirty` |
| opencode | v2.4.6 |
| Ollama | 0.40.21 |
| Python / pytest | 3.14.7 / 9.1.1 |
| Machine | Apple M4, 16 GB, macOS 27.0.1 |

Procedure:

1. `git status` — the build is stamped with the working-tree state, so a dirty
   tree yields a `-dirty` version in the report.
2. `./test_reports/harness/run.sh --all -y`
3. Inspect `test_reports/README.md` (summary) and `results/<slug>.md`.
4. Commit the regenerated reports.

Tip: run the fastest model first (`granite4.2-3b`) to confirm the harness works
with the current `opencode`/Ollama before committing to the full multi-hour run.

---

## 7. Troubleshooting

| Symptom | Fix |
|---|---|
| `opencode not found` / `go not found` | install / fix `PATH` |
| `pytest not installed` | `python3 -m pip install pytest` |
| `Ollama not reachable` | `ollama serve`; check `config.json.ai_base_url` |
| `unknown scenario slug` | check spelling against `config.json` |
| run times out | raise `max_run_seconds` in `config.json` |
| zero tokens / zero tool calls | `opencode run --format json` stream shape changed — inspect `runs/<slug>/stream.jsonl` and update `analyze.py` |
| architect tries to write code | tighten `prompt.md`; check `architect_write_tools` in the result |
| `tests_modified: yes` | inspect the seeded suite; the run is invalid for comparison |
| model missing | `ollama pull <model>` |
