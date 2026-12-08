#!/usr/bin/env python3
"""Every setting the core reads is passed to it by compose.yaml.

Lists the environment variables the Go code under core/ reads (string
literals naming MANDATE_*, the env/envInt/envZero helpers, the keys package's
names and their _FILE forms, and the platform's DATABASE_WAIT) and fails when
one is missing from the core service's environment in compose.yaml.

Run from the repository root: python3 -I scripts/check-env.py
"""
import os
import re
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
CORE = os.path.join(ROOT, "core")

# Read by the code but deliberately not passed to the core service.
NOT_PASSED = {
    "MANDATE_TEST_DSN": "tests only",
    "MANDATE_ADDR": "the container always listens on :8803",
    "MANDATE_WEB_DIR": "the web build's place in the image",
    "MANDATE_PGPASSWORD_FILE": "compose gives the whole database address",
    "MANDATE_ONLY": "set per service (the analyst)",
    "MANDATE_WORKER_ONLY": "the worker's, not the core's",
    "MANDATE_CORE_URL": "the worker's, not the core's",
    "MANDATE_CONSOLE_TOKEN": "a key, read from the keys folder",
    "MANDATE_CONSOLE_TOKEN_FILE": "a key, read from the keys folder",
    "MANDATE_MASTER_KEY": "made by Mandate in the keys folder",
    "MANDATE_MASTER_KEY_FILE": "made by Mandate in the keys folder",
    "MANDATE_INTERNAL_TOKEN": "made by Mandate in its data folder",
    "MANDATE_RESEARCH_TOKEN": "a key, read from its file",
    "MANDATE_ADMIN_TOKEN": "a key, read from its file",
}

LITERAL = re.compile(r'"(MANDATE_[A-Z0-9_]+)"')
HELPER = re.compile(r'\benv(?:Int|Zero)?\("([A-Z0-9_]+)"')
KEYNAME = re.compile(r'^\s*[A-Z][A-Za-z]*\s*=\s*"([A-Z0-9_]+)"', re.M)


def read_by_code():
    names = set()
    for d, _, files in os.walk(CORE):
        for f in files:
            if not f.endswith(".go") or f.endswith("_test.go"):
                continue
            p = os.path.join(d, f)
            with open(p, encoding="utf-8") as fh:
                src = fh.read()
            names.update(LITERAL.findall(src))
            rel = os.path.relpath(p, CORE)
            if rel.startswith(os.path.join("cmd", "mandate")) or rel.startswith(os.path.join("internal", "collect")):
                names.update("MANDATE_" + n for n in HELPER.findall(src))
            if rel == os.path.join("internal", "keys", "keys.go"):
                block = src.split("const (", 1)[1].split(")", 1)[0]
                for n in KEYNAME.findall(block):
                    names.update({"MANDATE_" + n, "MANDATE_" + n + "_FILE"})
    names.add("DATABASE_WAIT")  # platform/go/db
    return names


def passed_to_core():
    with open(os.path.join(ROOT, "compose.yaml"), encoding="utf-8") as fh:
        lines = fh.read().splitlines()
    out, in_core, in_env = set(), False, False
    for line in lines:
        if re.match(r"^  [a-z][a-z0-9-]*:\s*$", line):
            in_core, in_env = line.strip() == "core:", False
            continue
        if not in_core:
            continue
        if re.match(r"^    [a-z_]+:", line):
            in_env = line.strip() == "environment:"
            continue
        m = re.match(r"^      ([A-Z][A-Z0-9_]*):", line)
        if in_env and m:
            out.add(m.group(1))
    return out


def main():
    code, compose = read_by_code(), passed_to_core()
    missing = sorted(n for n in code - compose if n not in NOT_PASSED)
    if missing:
        print("Read by the core but not passed by compose.yaml (core service):")
        for n in missing:
            print("  " + n)
        return 1
    print(f"check-env: all {len(code - set(NOT_PASSED))} settings the core reads are passed by compose.yaml.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
