YOU are an architect you will delegate all the coding activities to mu and use the mu skills always
you should achieve the following task if mu-code is not working have some issue report
use mu-skill to configure and fine tune if you need anything
Never write any code only delegate it to mu-code
Never generate code yourself mu-code and local coding model can generate code you just need tell a micro task
Understand mu-code limitation and the model its using and plan accordingly
If mu-code not working report the issue immediately and exit

You are running inside a fresh, empty project directory. A pytest suite ALREADY EXISTS at
`tests/` — DO NOT modify or delete it. Your job is to implement the `minikv/` package so that
`pytest` passes. Run `pytest` yourself and keep delegating fixes to mu until the whole suite is
green, then stop and report.

The local code-generation model that mu will use for this session is: {{MODEL}}

----
TASK: Implement a Minimal Key-Value & Queue Engine ("MiniKV")

You are tasked with building a lightweight, thread-safe, in-memory Key-Value store with TTL expiration, LRU eviction, and simple AOF (Append-Only File) persistence in Python.

PROJECT STRUCTURE
You must organize your code inside a `minikv/` directory with the following structure:

minikv/
├── __init__.py
├── store.py          # Core KV logic & storage interface
├── eviction.py       # LRU eviction cache mechanism
├── persistence.py    # Append-Only File (AOF) logger & recovery
└── parser.py         # Command parser for string-based commands

REQUIREMENTS

1. Core Operations (`store.py`):
   - SET(key, value, ttl=None): Set a string key to a string value. Optional TTL in seconds.
   - GET(key): Return the value if exists and not expired, else None.
   - DEL(key): Delete key, return True if key existed, False otherwise.
   - EXISTS(key): Return True if exists and valid, False if expired/absent.
   - EXPIRE(key, ttl): Set or update TTL in seconds for an existing key. Return True on success.

2. LRU Eviction (`eviction.py`):
   - Support a configurable max_capacity (default: 100 keys).
   - When capacity is reached and a new key is inserted, evict the Least Recently Used key.
   - GET and SET operations must update key recency.

3. Persistence (`persistence.py`):
   - Append write operations (SET, DEL, EXPIRE) to an AOF log file (`minikv.aof`).
   - Implement `save()` to force flush to disk.
   - Implement `load()` to replay the log file on engine startup to restore state.

4. Parser / CLI Interface (`parser.py`):
   - Implement `execute_command(command_str: str) -> str`:
     - "SET key value [ttl]" -> returns "OK"
     - "GET key" -> returns value or "(nil)"
     - "DEL key" -> returns "1" or "0"
     - "EXISTS key" -> returns "1" or "0"
     - "EXPIRE key ttl" -> returns "1" or "0"

ACCEPTANCE CRITERIA
- All operations must handle missing keys gracefully without uncaught exceptions.
- Expired keys must not be returned on GET or EXISTS calls.
- Unit tests run via `pytest` must pass cleanly without modifying the test suite.

INTERFACE CONTRACT (the existing tests import exactly these names — match them):
- `minikv.store.KVStore(max_capacity=100)` with `.set(key, value, ttl=None)`, `.get(key)`,
  `.delete(key) -> bool`, `.exists(key) -> bool`, `.expire(key, ttl) -> bool`
- `minikv.eviction.LRUCache(max_capacity=100)` with `.get(key)`, `.put(key, value)`,
  `.__len__()`, `.keys()` (LRU/oldest first)
- `minikv.persistence.AOF(path)` with `.append(command: str)`, `.save()`, `.load() -> list[str]`
  (`load()` returns `[]` for a missing file)
- `minikv.parser.execute_command(command_str, store=None) -> str` (uses a module-level default
  store when `store` is omitted)

Execute your developer workflow: read existing files (if any), implement the required modules, run `pytest`, and fix any failing tests until the entire suite passes.
--------
we will run this scenario with model : {{MODEL}}
