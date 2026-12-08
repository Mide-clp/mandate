"""Secrets an app may name with its prefix or without it.

The variables come first (prefix + name, then name), then the files their
`_FILE` variables point at, in the same order. Read at each call, trimmed; an
empty value or file counts as absent. So every app accepts the plain names
(COINGECKO_API_KEY, SOLANA_RPC_URL, GEMINI_API_KEY) and its own prefixed ones.
"""

from __future__ import annotations

import os
from pathlib import Path


def secret_value(name: str, prefix: str = "") -> str | None:
    names = [prefix + name, name] if prefix else [name]
    for n in names:
        v = os.environ.get(n, "").strip()
        if v:
            return v
    for n in names:
        path = os.environ.get(n + "_FILE", "").strip()
        if path:
            try:
                v = Path(path).read_text().strip()
            except OSError:
                v = ""
            if v:
                return v
    return None
