# mu-code Delegation — Benchmark Results

Regenerated: **2026-12-08 17:06 UTC** · architect: `opencode/deepseek-v4.1-flash-free` · mu-code: `v0.1.0-beta.1-1-gb1bd4ad-dirty`

Each scenario runs the **same MiniKV implementation task** through the architect + worker pattern: headless opencode acts as the architect (plans, delegates, verifies — never writes code), and **mu-code** executes every file operation using a local Ollama model. A fixed pytest suite is seeded before each run, so the pass/fail count is directly comparable.

See [`harness/README.md`](./harness/README.md) to reproduce.

## Summary

| Metric | ornith:9b (9.0B) | gemma4:12b-mlx (12B) | granite4.2:3b (3.3B) | qwen3.5:9b-mlx (9B) |
|---|---|---|---|---|
| **Wall-clock** | 5m 38s | 15m 22s | 7m 43s | 50m 10s |
| **pytest** | 21 passed | 21 passed | 21 passed | 21 passed |
| **mu invocations** | 6 | 6 | 8 | 6 |
| **Architect tool calls** | 16 | 22 | 19 | 47 |
| **Architect tokens (in / out)** | 22,929 / 3,441 | 29,571 / 4,890 | 21,040 / 4,249 | 37,423 / 6,641 |
| **Architect tokens (total)** | 26,370 | 34,461 | 25,289 | 44,064 |
| **Code written by architect** | 0 write tool(s), 0 shell write(s) | 0 write tool(s), 0 shell write(s) | 0 write tool(s), 0 shell write(s) | 0 write tool(s), 0 shell write(s) |
| **mu-only audit** | yes | yes | yes | yes |
| **Tests modified** | no | no | no | no |
| **Final code size** | 168 lines / 4,881 B | 200 lines / 5,582 B | 208 lines / 6,145 B | 232 lines / 6,362 B |

## Key insights

- **Fastest:** `ornith:9b (9.0B)` at 5m 38s.
- **Cleanest suite:** `ornith:9b (9.0B)` with 21 passed.
- **Fewest mu invocations:** `ornith:9b (9.0B)` with 6.
- **Architect wrote code:** no write-tool call(s) across all runs.
- **Green runs:** 4/4 scenarios passed the seeded suite.

## Scenario reports

- [`ornith:9b (9.0B)`](./results/ornith-9b.md)
- [`gemma4:12b-mlx (12B)`](./results/gemma4-12b.md)
- [`granite4.2:3b (3.3B)`](./results/granite4.2-3b.md)
- [`qwen3.5:9b-mlx (9B)`](./results/qwen3.5-9b.md)

## Historical runs (pre-Go / Node era)

The reports below predate the Go rewrite and are kept for reference:

- [Experiment #1 — ornith:9b](./mu_delegation_test_report_ornith.md)
- [Experiment #2 — gemma4:12b-mlx](./mu_delegation_test_report_gemma4.md)
- [Experiment #3 — granite4.1:3b](./mu_delegation_test_report_granite4.md)

