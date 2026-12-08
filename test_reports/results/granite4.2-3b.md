# Test Report — granite4.2:3b (3.3B)

- **Scenario slug:** `granite4.2-3b`
- **Started:** 2026-12-08T16:59:00Z
- **Local model (mu):** `granite4.2:3b` via Ollama at `http://localhost:11434/v1`
- **Architect (headless opencode):** `opencode/deepseek-v4.1-flash-free`
- **Wall-clock:** 7m 43s (463.0 s)
- **opencode exit code:** 0
- **Final result:** 21 passed

## Metrics

| Metric | Value |
|---|---|
| mu invocations | 8 |
| Architect tool calls | 19 |
| Tool breakdown | read=6, shell=12, skill=1 |
| Architect tokens (input) | 21,040 |
| Architect tokens (output) | 4,249 |
| Architect tokens (reasoning) | 4,404 |
| Architect cache read / write | 269,056 / 0 |
| Architect tokens (total) | 25,289 |
| Architect write-tool calls | 0 |
| Architect shell writes | 0 |
| Tests modified | no |
| Code files / lines / bytes | 5 / 208 / 6,145 |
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
| Destructive commands | none |
| **Verdict** | **✅ mu wrote everything** |

Full architect↔mu transcript: [`granite4.2-3b.transcript.md`](./granite4.2-3b.transcript.md)

- opencode session: `ses_da967dc09ffeK7SA9wxwOz17v9`

## Architect final message

```
I'll start by loading the mu-code-delegate skill and inspecting the environment.


mu works with `granite4.2:3b`. Now I'll delegate each module as an atomic task, starting with the LRU cache (foundation for the store).


eviction.py is correct. Now I'll add a `delete` helper to the cache, then build the store on top of it.


Now the core store. I'll give mu a precise behavioral spec, function by function.


Store is correct. Now the AOF persistence module.


Persistence is correct. Now the command parser and the package init.




The parser has two defects: `GET` returns `"nil"` instead of `"(nil)"`, and `is truthy` is invalid Python (syntax error). I'll delegate fixes and create the package init.




All modules are in place. Running the acceptance suite now.


All 21 tests pass. Let me confirm the final parser state and that the test suite is untouched.




## ✅ MiniKV benchmark complete — 21/21 tests pass

**Model used:** `granite4.2:3b` via mu-code (auto-approve, Ollama at `localhost:11434`)
**Result:** `21 passed in 0.54s`

### Delegation log (all code written by mu, none by me)

| Step | Delegated task | Outcome |
|---|---|---|
| 1 | `minikv/eviction.py` — `LRUCache` with `OrderedDict`, recency on get/put, eviction | ✅ correct first pass |
| 2 | Add `LRUCache.delete()` helper | ✅ correct |
| 3 | `minikv/store.py` — `KVStore` with `RLock`, TTL expiry dict, LRU-backed capacity | ✅ correct first pass |
| 4 | `minikv/persistence.py` — `AOF` buffer + `save()` (flush/fsync) + `load()` | ✅ correct first pass |
| 5 | `minikv/parser.py` — `execute_command` with module-level default store | ⚠️ 2 defects |
| 6 | Fix `GET` → `"(nil)"` and replace invalid `is truthy` syntax | ✅ fixed |
| 7 | `minikv/__init__.py` package docstring | ✅ |

### Defects caught and repaired (granite4.2:3b limitations)
The 3B model's only real failures were in `parser.py`:
- Returned `"nil"` instead of the contract's `"(nil)"`.
- Emitted invalid Python `X is truthy` (a syntax error) in three branches.

Both were fixed with a targeted follow-up delegation; no other module needed rework.

### Verification
- `tests/test_minikv.py` is **unchanged** (mtime `22:29`, original seed).
- Only the four required modules + `__init__.py` were created under `minikv/`.
- Acceptance criteria met: missing keys handled gracefully, expired keys filtered on `GET`/`EXISTS`, thread-safe concurrent access, LRU eviction, and AOF round-trip.

No mu-code malfunction occurred; the binary worked reliably throughout (no issue report needed).
```

