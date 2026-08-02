# mu-code Delegation — Test Reports

This folder collects the results of running the **same MiniKV implementation task** three times through the opencode-as-architect → mu-code-as-executor delegation pattern, each time swapping the **local Ollama model** that mu uses to generate code.

All three runs satisfy the acceptance criteria: **19/19 pytest tests pass**, and **0 lines of code were written by the architect** — every artifact was produced by mu.

| Report | Local model | Link |
|---|---|---|
| Experiment #1 | ornith:9b (9.0B) | [mu_delegation_test_report_ornith.md](./mu_delegation_test_report_ornith.md) |
| Experiment #2 | gemma4:12b-mlx (12B) | [mu_delegation_test_report_gemma4.md](./mu_delegation_test_report_gemma4.md) |
| Experiment #3 | granite4.1:3b (3.3B) | [mu_delegation_test_report_granite4.md](./mu_delegation_test_report_granite4.md) |

---

## High-Level Summary

The architect (opencode) **plans, delegates, and verifies only**; mu executes every file write via its own isolated ~6000-token local-model session. The point of the experiment is to measure how the **choice of local code-generation model** affects the outcome — code correctness, speed, main-model token spend, and the architect's review burden.

| Metric | ornith:9b | gemma4:12b-mlx | granite4.1:3b |
|---|---|---|---|
| **Wall-clock time** | 18m 24s | ≈ 48 min | ≈ 20 min |
| **Model size** | 9.0B (Q4_K_M) | 12B (MLX) | 3.3B (Q4) |
| **mu invocations** | 10 | 9 (7 core + 2 recovery) | 12 (7 core + 5 fixes) |
| **Modules correct on 1st pass** | 3/5 | 5/5 | 3/5 (store.py missing `load()`, parser.py SET bug) |
| **Code bugs generated** | 2 (SET arg swap, `del` SyntaxError) | 0 | 3 (missing `load()`, literal `\n` edit, SET arg bug) |
| **Test suite attempts** | 2 (API 500 XML error) | 1 (1 network retry) | 1 (after 2 rewrites) |
| **pytest result** | 19 passed | 19 passed (1st run) | 19 passed (after fixes) |
| **Final code size** | 424 lines / 12,334 B | 400 lines / 12,279 B | 397 lines / 12,292 B |
| **Main tokens — pure delegation** | ~11.5K (est.) | ~13.6K (tracked) | ~11K (tracked) |
| **Main tokens — incl. fixes/recovery** | ~11.5K | ~17.4K (recovery was architect cwd error) | ~20.3K (5 bug fixes) |
| **Main-context savings (honest)** | ~50–65% | ~50–60% | ~55–65% pure / ~35–50% realized |

> All runs on: Apple M4, macOS 26.5.2, 10-core CPU (4P+6E), 16 GB unified RAM, Node v26.3.0, Python 3.14.6, Ollama 0.32.5. All generation ran 100% locally; nothing was uploaded.

---

## Key Insights

### 1. Bigger models = cleaner code, but slower
- **gemma4:12b** was the only model to produce all 5 modules correctly on the first pass (0 bug-fix rounds) and pass the suite on the first run — but it was the **slowest** (≈48 min, 40–180s per write).
- **granite4.1:3b** was the **fastest** (most writes in 20–40s) but the **least reliable**: it dropped the entire `load()` method, misplaced files at the repo root, and corrupted an `edit_file` into a literal `\n` string.
- Takeaway: **latency and code quality trade off directly with model size.** Small models make the architect's review job much harder.

### 2. The architect is the quality gate — and the biggest variable
- Every bug in this series (SET arg swap, `del` SyntaxError, missing `load()`, literal `\n`) was **caught by the architect on read-back**, not by mu.
- Two of the three runs had **architect-caused overhead**: cwd mistakes overwrote Experiment #1 files (gemma4 run, ~5.3K tokens of recovery) and granite wrote to the repo root. The granite run's 5 corrective steps (9.3K tokens) were split between genuine model bugs and path/indentation issues.
- Takeaway: with a 3B model, the architect must use **absolute paths + full-file `write_file`** (never `edit_file`) and verify everything; with a 12B model, first-pass trust is much higher.

### 3. mu-code strengths are consistent across models
- **Token offload works every time:** ~50–65% of main-provider (billed) context was saved by moving codegen to the free local model — regardless of model choice.
- **Stateless, atomic, single-shot** design means each prompt is self-contained; reliability collapses only when a prompt is too large (the full-suite delegation caused an API 500 XML error with ornith).
- **Absolute paths are the safest calling convention** — relative paths resolve against mu's process cwd, which caused all three cross-folder overwrites.

### 4. Main-token tracking revealed the real cost of bug fixes
- gemma4 run: 13.6K pure → 17.4K with recovery (recovery was architect error).
- granite run: 11K pure → 20.3K with fixes (5 corrective steps, mostly model bugs).
- Takeaway: **the savings headline (~55–65%) only holds for clean runs.** Every bug-fix round roughly halves the realized savings. Model reliability directly determines how much the delegation pattern actually saves.

### 5. Privacy was preserved throughout
- All three runs generated code 100% locally via Ollama. No source, files, or prompts were uploaded anywhere; the projects live only on this machine.

---

## Recommendation

Use **gemma4:12b-mlx** (or similar 10–12B) when correctness and low review burden matter and latency is acceptable; use a small 3B model only for trivial/one-file tasks. Always: pass `-g` with `-p`, use absolute paths, delegate one file per call, and keep prompts under a few hundred tokens.
