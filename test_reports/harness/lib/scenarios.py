#!/usr/bin/env python3
"""Tiny config accessor for the bash harness.

  scenarios.py                 -> one line per scenario: idx<TAB>slug<TAB>model<TAB>label
  scenarios.py --slug S --field model
  scenarios.py --get architect_model
  scenarios.py --slugs         -> space-separated slugs
  scenarios.py --count
"""

import argparse
import json
import os
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
CONFIG = os.path.join(os.path.dirname(HERE), "config.json")


def load():
    with open(CONFIG, "r", encoding="utf-8") as fh:
        return json.load(fh)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--slug")
    ap.add_argument("--field")
    ap.add_argument("--get")
    ap.add_argument("--slugs", action="store_true")
    ap.add_argument("--count", action="store_true")
    a = ap.parse_args()
    cfg = load()

    if a.get:
        print(cfg.get(a.get, ""))
        return
    if a.slugs:
        print(" ".join(s["slug"] for s in cfg["scenarios"]))
        return
    if a.count:
        print(len(cfg["scenarios"]))
        return
    if a.slug and a.field:
        for s in cfg["scenarios"]:
            if s["slug"] == a.slug:
                print(s.get(a.field, ""))
                return
        sys.exit("unknown slug: " + a.slug)
    for i, s in enumerate(cfg["scenarios"], 1):
        print("%d\t%s\t%s\t%s" % (i, s["slug"], s["model"], s["label"]))


if __name__ == "__main__":
    main()
