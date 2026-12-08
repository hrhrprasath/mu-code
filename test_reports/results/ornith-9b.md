# Test Report — ornith:9b (9.0B)

- **Scenario slug:** `ornith-9b`
- **Started:** 2026-12-08T13:52:46Z
- **Local model (mu):** `ornith:9b` via Ollama at `http://localhost:11434/v1`
- **Architect (headless opencode):** `opencode/deepseek-v4.1-flash-free`
- **Wall-clock:** 5m 38s (338.0 s)
- **opencode exit code:** 0
- **Final result:** 21 passed

## Metrics

| Metric | Value |
|---|---|
| mu invocations | 6 |
| Architect tool calls | 16 |
| Tool breakdown | execute=1, glob=1, read=1, shell=12, skill=1 |
| Architect tokens (input) | 22,929 |
| Architect tokens (output) | 3,441 |
| Architect tokens (reasoning) | 4,127 |
| Architect cache read / write | 190,080 / 0 |
| Architect tokens (total) | 26,370 |
| Architect write-tool calls | 0 |
| Architect shell writes | 0 |
| Tests modified | no |
| Code files / lines / bytes | 5 / 168 / 4,881 |
| pytest summary | `21 passed in 0.53s` |

## mu-only audit

Evidence that every generated file came from a `mu` delegation:

| Check | Value |
|---|---|
| Project files | 5 |
| Attributed to mu | 6 |
| Unattributed files | none |
| Architect write-tool calls | 0 |
| Suspicious shell writes | 0 |
| Code-mode `execute` writes | 0 |
| Destructive commands | `rm -f` |
| **Verdict** | **✅ mu wrote everything** |

Full architect↔mu transcript: [`ornith-9b.transcript.md`](./ornith-9b.transcript.md)

- opencode session: `ses_daa125c62ffecxLVZSzoBxtQ7e`

## Architect final message

```
I'll start by understanding the environment and the test suite, then verify mu-code works before delegating.
Config and model are present. Let me smoke-test mu with a trivial file write before delegating real work.
mu is working. Now I'll delegate the build in atomic, self-contained micro-tasks. Starting with package init and the LRU cache.
All five modules are in place. Running the suite.
## Result: all tests green — 21/21 passed

mu-code is working correctly with `ornith:9b`. No issues to report.

### Delegation log (architect planned, mu executed — no code written by me)

| # | Micro-task delegated to mu | Tool | Outcome |
|---|---|---|---|
| 0 | Smoke test: write `smoke.txt` | `write_file` | ✅ worked first try |
| 1 | `minikv/__init__.py` package docstring | `write_file` | ✅ |
| 2 | `minikv/eviction.py` — `LRUCache` over `OrderedDict` (`get`/`put`/`delete`/`__len__`/`keys`) | `write_file` | ✅ |
| 3 | `minikv/store.py` — `KVStore` with `RLock`, TTL deadlines, LRU delegation | `write_file` | ✅ |
| 4 | `minikv/persistence.py` — `AOF` append/save/load with `fsync` | `write_file` | ✅ |
| 5 | `minikv/parser.py` — `execute_command` dispatcher + default store | `write_file` | ✅ |

### Verification
```
python3 -m pytest -q   → 21 passed in 0.52s   (run 3x, stable)
```
- `tests/test_minikv.py` untouched (no modifications, no deletions).
- `tests/` suite covers: 5 LRU tests, 9 store tests (TTL, expire update, capacity eviction, 20-thread concurrency), 2 AOF tests, 5 parser tests.

### Files produced
```
minikv/
├── __init__.py
├── eviction.py     (OrderedDict LRU, oldest-first keys)
├── store.py        (thread-safe, absolute-deadline TTL, lazy expiry)
├── persistence.py  (buffered AOF + fsync, [] on missing file)
└── parser.py       (SET/GET/DEL/EXISTS/EXPIRE, never raises)
```

### Notes on model behaviour
`ornith:9b` handled the spec-driven prompts cleanly — each file was correct on the first delegation, with no repair cycles needed. The only adjustment I made relative to the interface contract was allowing `LRUCache.delete()` as an extra helper so `KVStore` could drop expired keys from the LRU without a full rebuild; this is additive and doesn't affect the required API. Prompt size was kept well under the 6000-token budget by specifying behaviour rather than piping test files into context.

Stopping here as instructed — the suite is fully green.
```

