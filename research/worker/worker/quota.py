"""The shared daily count of a metered data API (table api_calls, migration
0036), the worker's twin of core/internal/quota. FMP's free key allows 250
calls a day for the whole key; the core's price loop, the core's stock
identity resolver and the worker's research tools and fact packs all spend
it, so every caller counts its calls in one row per UTC day and takes one
only while the count is under its own ceiling. The price loop stops at 190,
research at 230: 20 under the limit for headroom. A test keeps these
numbers equal to the core's.

Without a database (unit tests, a broken connection) the count falls back
to a file beside the data cache, so the worker alone never spends past the
ceiling either."""
from __future__ import annotations

import json
import os
import threading
import time
from pathlib import Path
from typing import Any

FMP = "financialmodelingprep.com"
FMP_DAILY_LIMIT = 250
FMP_CEILING = 230
FMP_PRICE_CEILING = 190

# CoinGecko: one count a UTC day for the core and the worker together, under
# the host the core counts it as (core/cmd/core/cg_ceiling.go), against the
# same ceiling MANDATE_RESEARCH_CG_PER_DAY (default 150; 0 sends none).
CG = "coingecko"
CG_DEFAULT_CEILING = 150


def cg_ceiling() -> int:
    try:
        n = int((os.environ.get("MANDATE_RESEARCH_CG_PER_DAY") or "").strip() or CG_DEFAULT_CEILING)
    except ValueError:
        return CG_DEFAULT_CEILING
    return n if n >= 0 else CG_DEFAULT_CEILING


_lock = threading.Lock()


def _today() -> str:
    return time.strftime("%Y-%m-%d", time.gmtime())


def _file() -> Path:
    from .data import cache_dir
    return cache_dir() / "usage" / f"quota-{_today()}.json"


def _take_file(host: str, ceiling: int) -> tuple[bool, int]:
    with _lock:
        p = _file()
        try:
            counts = json.loads(p.read_text())
        except (OSError, ValueError):
            counts = {}
        n = int(counts.get(host, 0))
        if n >= ceiling:
            return False, n
        counts[host] = n + 1
        try:
            p.parent.mkdir(parents=True, exist_ok=True)
            tmp = p.with_name(f".{p.name}.{os.getpid()}.tmp")
            tmp.write_text(json.dumps(counts))
            tmp.replace(p)
        except OSError:
            pass
        return True, n + 1


def take(host: str, ceiling: int = FMP_CEILING, conn: Any = None) -> tuple[bool, int]:
    """Count one call to host for today (UTC) when the day's count is under
    ceiling. Returns (allowed, count after). Uses conn when given, else a
    short connection from DATABASE_URL, else the file count."""
    own = None
    try:
        if conn is None and (os.environ.get("DATABASE_URL") or os.environ.get("MANDATE_RESEARCH_DATABASE_URL")):
            from . import db
            own = conn = db.connect()
        if conn is not None:
            row = conn.execute(
                """insert into api_calls (day, host, calls) values ((now() at time zone 'utc')::date, %s, 1)
                   on conflict (day, host) do update set calls = api_calls.calls + 1, updated_at = now()
                   where api_calls.calls < %s
                   returning calls""", (host, ceiling)).fetchone()
            if not row:
                return False, ceiling
            n = int(row["calls"] if isinstance(row, dict) else row[0])
            return n <= ceiling, n
    except Exception:
        pass  # no database here: count in the file instead
    finally:
        if own is not None:
            try:
                own.close()
            except Exception:
                pass
    return _take_file(host, ceiling)


def used(host: str, conn: Any) -> int:
    row = conn.execute("""select coalesce((select calls from api_calls where day = (now() at time zone 'utc')::date and host = %s), 0) as n""",
                       (host,)).fetchone()
    return int(row["n"] if isinstance(row, dict) else row[0])
