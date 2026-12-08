# Delegation benchmark harness

Reproducible end-to-end test suite for the **architect + worker** pattern:
headless **[opencode](https://opencode.ai) acts as the architect** (plans, delegates,
verifies — never writes code) and **mu-code executes** every file operation using a
chosen **local Ollama model**.

Running the suite re-runs the MiniKV scenarios and regenerates
[`../README.md`](../README.md) plus one report per scenario.

> See [`RUNBOOK.md`](./RUNBOOK.md) for the full runbook: architecture, the exact
> prompt/data used, the non-interactive automation, and how to refresh the
> benchmark with the current Go build.

## Usage

```bash
# interactive: asks which scenario to run (1–4, "a" for all, or "1,3")
./test_reports/harness/run.sh

# non-interactive
./test_reports/harness/run.sh ornith-9b -y
./test_reports/harness/run.sh --all -y     # full benchmark automation
```

The runner will:

1. check prerequisites (python3 + pytest, go, opencode, Ollama reachable),
2. build the current Go `mu` from source into `harness/bin/mu`,
3. for each selected scenario, run the isolated experiment,
4. regenerate `test_reports/README.md` and `results/<slug>.md`.

## Scenarios

Defined in [`config.json`](./config.json) (edit freely):

| # | slug | local model |
|---|------|-------------|
| 1 | `ornith-9b` | `ornith:9b` |
| 2 | `gemma4-12b` | `gemma4:12b-mlx` |
| 3 | `granite4.2-3b` | `granite4.2:3b` |
| 4 | `qwen3.5-9b` | `qwen3.5:9b-mlx` |

The architect model is `config.architect_model`
(`opencode/deepseek-v4.1-flash-free`).

## How a scenario runs

```
harness/run.sh
  └─ run_scenario.sh <slug>
       ├─ runs/<slug>/                 fresh project dir
       │    ├─ tests/test_minikv.py    seeded acceptance suite (frozen)
       │    ├─ prompt.txt              architect prompt (verbatim task + model)
       │    ├─ cmd.sh                  env + `opencode run` invocation
       │    ├─ stream.jsonl            headless event stream (tokens, tools)
       │    ├─ stream.err              server/tool stderr
       │    └─ pytest.txt              independent verification output
       ├─ analyze.py                   → results/<slug>.json  (metrics)
       └─ (run.sh) render_report.py    → ../README.md + results/<slug>.md
```

Key mechanics:

- **Isolation** — each run gets a clean directory; relative paths in the architect's
  `mu` calls resolve inside it (opencode is started there).
- **Per-scenario model** — `run_scenario.sh` exports `MODEL=<scenario>` and runs
  `opencode run --standalone`. A private server is used specifically so the exported
  env (and the `harness/bin` on `PATH`) reaches the architect's shell tool → `mu`.
- **Approval** — `--auto` (opencode) and `AUTO_APPROVE=1` (mu) so the run is unattended.
- **Timeout** — `config.max_run_seconds` (default 3600) per scenario.
- **Frozen suite** — the seeded `tests/test_minikv.py` is hashed before/after; the report
  records whether the architect modified it.

## Metrics captured (`results/<slug>.json`)

| Field | Meaning |
|---|---|
| `elapsed_seconds` | wall-clock for the whole scenario |
| `mu_invocations` | `mu -g/-p` calls seen in the architect's shell commands |
| `tool_calls`, `tool_breakdown` | every architect tool call, by tool |
| `architect_write_tools` / `shell_write_commands` | how much code the architect tried to write itself (should be ~0) |
| `tokens.input/output/reasoning/cache_*` | architect (main-model) token spend, summed from `step_finish` |
| `pytest.{passed,failed,errors,green}` | independent `pytest` result |
| `code.{files,lines,bytes}` | generated `minikv/*.py` footprint |
| `tests_modified` | whether the seeded suite was altered |
| `audit.mu_only` | evidence verdict: no architect writes + every file attributed to mu |
| `audit.{unattributed_files,suspicious_shell_commands,execute_mutation_calls}` | details behind the verdict |

`transcript.py` writes the full architect↔mu conversation to
`runs/<slug>/transcript.md` and `results/<slug>.transcript.md`.

## Design choices (vs. the historical reports)

1. **Seeded test suite.** The old experiments delegated test-authoring too, so each run
   could pass its own (differently weak) tests. Here the acceptance suite is fixed and
   frozen, making the pass/fail counts directly comparable. An explicit
   **interface contract** is added to the prompt so any model can satisfy it.
2. **Absolute interface, relative paths.** The contract pins module/class/method names;
   the architect may still use relative paths because the run dir is its cwd.
3. **Independent verification.** The harness runs `pytest` itself after opencode exits,
   rather than trusting the architect's summary.

## Notes & caveats

- Runs are **long** (≈15–50 min each) and CPU/GPU-bound; run scenarios one at a time.
- Requires each model to be present in Ollama (`ollama list`). `granite4.1:3b` from the
  old reports is no longer installed — `granite4.2:3b` replaces it.
- Point the harness at a different architect with `config.architect_model`.
- `runs/` and `bin/` are git-ignored; `results/*.json`, `results/*.md` and the
  regenerated `../README.md` are meant to be committed.
