"""Canonical acceptance suite for the MiniKV delegation benchmark.

This file is the fixed acceptance gate for every scenario. It is seeded into the
fresh project directory before the architect runs and must not be modified by the
architect. See test_reports/harness/prompt.md for the interface contract.
"""

import os
import sys
import time
import threading

# Make the project root (parent of tests/) importable.
sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))

from minikv.store import KVStore
from minikv.eviction import LRUCache
from minikv.persistence import AOF
from minikv.parser import execute_command


# --------------------------------------------------------------------------
# eviction.py — LRU cache (5)
# --------------------------------------------------------------------------

def test_lru_put_get():
    c = LRUCache(max_capacity=3)
    c.put("a", 1)
    c.put("b", 2)
    assert c.get("a") == 1
    assert c.get("missing") is None


def test_lru_eviction_on_overflow():
    c = LRUCache(max_capacity=2)
    c.put("a", 1)
    c.put("b", 2)
    c.put("c", 3)
    assert c.get("a") is None
    assert c.get("b") == 2
    assert c.get("c") == 3


def test_lru_get_updates_recency():
    c = LRUCache(max_capacity=2)
    c.put("a", 1)
    c.put("b", 2)
    assert c.get("a") == 1  # "a" is now most-recently used
    c.put("c", 3)           # should evict "b", not "a"
    assert c.get("b") is None
    assert c.get("a") == 1
    assert c.get("c") == 3


def test_lru_keys_oldest_first():
    c = LRUCache(max_capacity=5)
    c.put("a", 1)
    c.put("b", 2)
    c.put("c", 3)
    assert list(c.keys()) == ["a", "b", "c"]


def test_lru_update_existing_does_not_grow():
    c = LRUCache(max_capacity=5)
    c.put("a", 1)
    c.put("a", 2)
    assert len(c) == 1
    assert c.get("a") == 2


# --------------------------------------------------------------------------
# store.py — core KV semantics (9)
# --------------------------------------------------------------------------

def test_store_set_get():
    s = KVStore(max_capacity=10)
    s.set("k", "v")
    assert s.get("k") == "v"


def test_store_get_missing_is_none():
    s = KVStore()
    assert s.get("nope") is None


def test_store_delete():
    s = KVStore()
    s.set("k", "v")
    assert s.delete("k") is True
    assert s.get("k") is None
    assert s.delete("k") is False


def test_store_exists():
    s = KVStore()
    s.set("k", "v")
    assert s.exists("k") is True
    assert s.exists("nope") is False


def test_store_expire_missing_returns_false():
    s = KVStore()
    assert s.expire("nope", 10) is False


def test_store_ttl_expires():
    s = KVStore()
    s.set("k", "v", ttl=0.1)
    assert s.get("k") == "v"
    time.sleep(0.25)
    assert s.get("k") is None
    assert s.exists("k") is False


def test_store_expire_updates_ttl():
    s = KVStore()
    s.set("k", "v", ttl=100)
    assert s.expire("k", 0.1) is True
    time.sleep(0.25)
    assert s.get("k") is None


def test_store_lru_eviction_via_capacity():
    s = KVStore(max_capacity=2)
    s.set("a", "1")
    s.set("b", "2")
    s.set("c", "3")
    assert s.get("a") is None
    assert s.get("b") == "2"
    assert s.get("c") == "3"


def test_store_concurrent_access():
    s = KVStore(max_capacity=2000)

    def worker(n):
        for i in range(50):
            s.set("k%d-%d" % (n, i), str(i))

    threads = [threading.Thread(target=worker, args=(n,)) for n in range(20)]
    for t in threads:
        t.start()
    for t in threads:
        t.join()
    assert s.get("k0-0") == "0"
    assert s.get("k19-49") == "49"


# --------------------------------------------------------------------------
# persistence.py — AOF logger (2)
# --------------------------------------------------------------------------

def test_aof_append_save_load(tmp_path):
    path = tmp_path / "minikv.aof"
    aof = AOF(str(path))
    aof.append("SET a 1")
    aof.append("DEL a")
    aof.save()
    assert AOF(str(path)).load() == ["SET a 1", "DEL a"]


def test_aof_load_missing_file_is_empty(tmp_path):
    aof = AOF(str(tmp_path / "does-not-exist.aof"))
    assert aof.load() == []


# --------------------------------------------------------------------------
# parser.py — command interface (5)
# --------------------------------------------------------------------------

def test_parser_set_get():
    s = KVStore()
    assert execute_command("SET a b", s) == "OK"
    assert execute_command("GET a", s) == "b"
    assert execute_command("GET missing", s) == "(nil)"


def test_parser_del():
    s = KVStore()
    execute_command("SET a b", s)
    assert execute_command("DEL a", s) == "1"
    assert execute_command("DEL a", s) == "0"


def test_parser_exists():
    s = KVStore()
    execute_command("SET a b", s)
    assert execute_command("EXISTS a", s) == "1"
    assert execute_command("EXISTS z", s) == "0"


def test_parser_expire():
    s = KVStore()
    execute_command("SET a b", s)
    assert execute_command("EXPIRE a 100", s) == "1"
    assert execute_command("EXPIRE z 100", s) == "0"


def test_parser_set_with_ttl_and_default_store():
    # The single-argument form uses the module-level default store.
    assert execute_command("SET solo 1 100") == "OK"
    assert execute_command("GET solo") == "1"
