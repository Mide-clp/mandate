"""Fact pack plumbing: HTTP with a disk cache, the in process memo, small
coercions. The cache lives under the worker's workspace volume; keys come from secret files.
Never an em dash or an en dash, anywhere.
"""
from __future__ import annotations

import hashlib
import json
import logging
import math
import os
import re
import time
import urllib.parse
import urllib.request
from datetime import date, datetime, timedelta, timezone
from pathlib import Path
from typing import Any, Callable, Iterable, Optional

log = logging.getLogger("thesis.facts")

ROOT = Path(os.environ.get("MANDATE_RESEARCH_WORKSPACE", "/workspace"))
CACHE_DIR = ROOT / "cache" / "facts"
COUNTER_DIR = CACHE_DIR / "counters"
FILING_DIR = CACHE_DIR / "filings"

# Mirrors thesis_store.WATCHLIST_PORTFOLIO_ID. Kept as a literal rather than an
# import because thesis_store imports nothing from here and the cycle is not
# worth creating for one integer.
WATCHLIST_PORTFOLIO_ID = None

# SEC asks for a contact in the User-Agent; it comes from the environment so
# no address is baked into the code.
def _secret(name: str) -> Optional[str]:
    value = (os.environ.get(name) or "").strip()
    if value:
        return value
    path = os.environ.get(name + "_FILE")
    if path:
        try:
            return Path(path).read_text().strip() or None
        except OSError:
            return None
    return None


# The SEC line is a key file in the containers (sec_user_agent in the keys
# folder, SEC_USER_AGENT_FILE); the plain variable still works for a local run.
SEC_UA = _secret("SEC_USER_AGENT") or "mandate-research (set SEC_USER_AGENT to a contact)"
GENERIC_UA = "mandate-research/1.0"

# Cache lifetimes, in seconds. Alpha Vantage is the one that really matters:
# the free tier is about 25 requests a day across the whole key.
TTL_ALPHA_VANTAGE = 6 * 3600
TTL_COINGECKO = 3600
TTL_DEFILLAMA = 3600
TTL_DEFILLAMA_SLUGS = 24 * 3600
TTL_FEAR_GREED = 3600
TTL_SEC_TICKERS = 7 * 24 * 3600
TTL_SEC_SUBMISSIONS = 6 * 3600
TTL_RSS = 30 * 60
TTL_YF_MEMO = 15 * 60  # in process only, so a fact pack build fetches each once
TTL_PEERS = 7 * 24 * 3600  # who a company competes with does not change weekly

# Counts network fetches per namespace so a caller can prove a cache hit.
_NET_CALLS: dict[str, int] = {}
_MEMO: dict[str, tuple[float, Any]] = {}


# ---------------------------------------------------------------------------
# Small helpers
# ---------------------------------------------------------------------------

def _now() -> datetime:
    return datetime.now(timezone.utc)


def _iso(dt: Optional[datetime] = None) -> str:
    return (dt or _now()).strftime("%Y-%m-%dT%H:%M:%SZ")


def _num(val: Any) -> Optional[float]:
    """Coerce anything to a finite float, treating NaN and garbage as missing."""
    try:
        if val is None or isinstance(val, bool):
            return None
        f = float(val)
        return None if (math.isnan(f) or math.isinf(f)) else f
    except (TypeError, ValueError):
        return None


def _env(key: str) -> Optional[str]:
    """Read a key from the environment, else its secret file (KEY_FILE)."""
    value = (os.getenv(key) or "").strip()
    if value:
        return value
    path = os.getenv(key + "_FILE")
    if path and Path(path).exists():
        return Path(path).read_text().strip() or None
    return None


def _memo(key: str, ttl: float, producer: Callable[[], Any]) -> Any:
    """In process memo, so one fact pack build hits yfinance once per call."""
    hit = _MEMO.get(key)
    if hit and (time.time() - hit[0]) < ttl:
        return hit[1]
    value = producer()
    _MEMO[key] = (time.time(), value)
    return value


def reset_memo() -> None:
    """Drop the in process memo. Disk caches are untouched."""
    _MEMO.clear()


def cache_stats() -> dict[str, int]:
    """Network fetches performed this process, keyed by cache namespace."""
    return dict(_NET_CALLS)


# ---------------------------------------------------------------------------
# HTTP plus disk cache
# ---------------------------------------------------------------------------

def _http(url: str, timeout: int = 20, headers: Optional[dict] = None) -> tuple[Optional[str], Optional[str]]:
    """GET a URL and return (body, error). Never raises."""
    req = urllib.request.Request(url, headers=headers or {"User-Agent": GENERIC_UA})
    try:
        with urllib.request.urlopen(req, timeout=timeout) as resp:
            raw = resp.read()
        return raw.decode("utf-8", "replace"), None
    except Exception as exc:
        return None, f"{type(exc).__name__}: {exc}"


def _safe_key(key: str) -> str:
    cleaned = re.sub(r"[^A-Za-z0-9._-]", "_", key)
    return cleaned[:80] or "default"


def _cache_file(namespace: str, key: str) -> Path:
    return CACHE_DIR / _safe_key(namespace) / f"{_safe_key(key)}.json"


def cache_read(namespace: str, key: str, ttl: float) -> tuple[Optional[Any], Optional[str]]:
    """Return (payload, fetched_at) if a fresh entry exists, else (None, None)."""
    path = _cache_file(namespace, key)
    try:
        if not path.exists():
            return None, None
        age = time.time() - path.stat().st_mtime
        if ttl >= 0 and age > ttl:
            return None, None
        with path.open("r", encoding="utf-8") as fh:
            blob = json.load(fh)
        return blob.get("payload"), blob.get("fetched_at")
    except Exception as exc:
        log.warning("cache read failed for %s/%s: %r", namespace, key, exc)
        return None, None


def cache_write(namespace: str, key: str, payload: Any) -> str:
    fetched_at = _iso()
    path = _cache_file(namespace, key)
    try:
        path.parent.mkdir(parents=True, exist_ok=True)
        tmp = path.with_suffix(".tmp")
        with tmp.open("w", encoding="utf-8") as fh:
            json.dump({"fetched_at": fetched_at, "payload": payload}, fh)
        tmp.replace(path)
    except Exception as exc:
        log.warning("cache write failed for %s/%s: %r", namespace, key, exc)
    return fetched_at


def cache_read_stale(namespace: str, key: str) -> tuple[Optional[Any], Optional[str]]:
    """Read a cache entry ignoring its TTL, used as a last resort when the
    network fails. Better a stale number that says how stale it is than none."""
    return cache_read(namespace, key, ttl=-1)


def cached_json(namespace: str, key: str, url: str, ttl: float,
                headers: Optional[dict] = None, timeout: int = 20,
                validator: Optional[Callable[[Any], Optional[str]]] = None,
                before_fetch: Optional[Callable[[], Optional[str]]] = None,
                ) -> tuple[Optional[Any], Optional[str], Optional[str]]:
    """Fetch JSON through the disk cache.

    Returns (payload, as_of, error). A cache hit performs no network call. When
    the network fails a stale cache entry is served with its original as_of and
    the error is still reported, so the caller can say how old the number is.
    before_fetch runs only when the network would be called (a metered key's
    daily count); a sentence it returns refuses the call like a failure.
    """
    payload, fetched_at = cache_read(namespace, key, ttl)
    if payload is not None:
        return payload, fetched_at, None

    refused = before_fetch() if before_fetch else None
    if refused:
        stale, stale_at = cache_read_stale(namespace, key)
        if stale is not None:
            return stale, stale_at, f"{refused} (served stale cache from {stale_at})"
        return None, None, refused
    _NET_CALLS[namespace] = _NET_CALLS.get(namespace, 0) + 1
    body, err = _http(url, timeout=timeout, headers=headers)
    if body is None:
        stale, stale_at = cache_read_stale(namespace, key)
        if stale is not None:
            return stale, stale_at, f"{err} (served stale cache from {stale_at})"
        return None, None, err
    try:
        parsed = json.loads(body)
    except Exception as exc:
        return None, None, f"invalid JSON from {namespace}: {exc}"

    problem = validator(parsed) if validator else None
    if problem:
        stale, stale_at = cache_read_stale(namespace, key)
        if stale is not None:
            return stale, stale_at, f"{problem} (served stale cache from {stale_at})"
        return None, None, problem

    return parsed, cache_write(namespace, key, parsed), None


def cached_text(namespace: str, key: str, url: str, ttl: float,
                headers: Optional[dict] = None, timeout: int = 20
                ) -> tuple[Optional[str], Optional[str], Optional[str]]:
    payload, fetched_at = cache_read(namespace, key, ttl)
    if payload is not None:
        return payload, fetched_at, None
    _NET_CALLS[namespace] = _NET_CALLS.get(namespace, 0) + 1
    body, err = _http(url, timeout=timeout, headers=headers)
    if body is None:
        stale, stale_at = cache_read_stale(namespace, key)
        if stale is not None:
            return stale, stale_at, f"{err} (served stale cache from {stale_at})"
        return None, None, err
    return body, cache_write(namespace, key, body), None


# ---------------------------------------------------------------------------
# Asset resolution
# ---------------------------------------------------------------------------



def _valuation_history(ticker_symbol: str, current_ps: Optional[float],
                       current_pe: Optional[float], years: int = 5) -> Optional[dict]:
    """Where today's P/S and P/E sit within the stock's own annual range, from
    FMP's free annual ratios."""
    import statistics

    api_key = _env("FMP_API_KEY")
    if not api_key:
        return None
    if fmp_refusal():
        return None
    limit = max(3, min(years, 5))
    url = (f"https://financialmodelingprep.com/stable/ratios"
           f"?symbol={ticker_symbol}&period=annual&limit={limit}&apikey={api_key}")
    body, err = _http(url, timeout=10)
    if body is None:
        log.warning("FMP valuation history fetch failed for %s: %s", ticker_symbol, err)
        return None
    try:
        rows = json.loads(body)
    except ValueError:
        return None
    if not isinstance(rows, list) or not rows:
        return None

    def block(field: str, current: Optional[float]) -> Optional[dict]:
        series = [float(r[field]) for r in rows if isinstance(r.get(field), (int, float)) and r.get(field) > 0]
        if len(series) < 3 or not current or current <= 0:
            return None
        return {"current": round(current, 2), "cheaper_than": sum(1 for v in series if v > current),
                "of": len(series), "median": round(statistics.median(series), 2),
                "min": round(min(series), 2), "max": round(max(series), 2)}

    out: dict = {"source": "FMP", "basis": "annual FY-end", "years": limit}
    ps = block("priceToSalesRatio", current_ps)
    pe = block("priceToEarningsRatio", current_pe)
    if ps:
        out["ps"] = ps
    if pe:
        out["pe"] = pe
    return out if (ps or pe) else None


def fmp_refusal() -> Optional[str]:
    """One call from FMP's shared daily allowance (worker/worker/quota.py),
    or the sentence that refuses it."""
    from .. import quota
    ok, n = quota.take(quota.FMP, quota.FMP_CEILING)
    if ok:
        return None
    return f"FMP's shared daily allowance is used ({n} of {quota.FMP_CEILING}); no FMP call until tomorrow (UTC)"


# The package is one module split by concern; its private helpers are shared
# between the parts, so every name is exported to the sibling modules.
__all__ = [n for n in dir() if not n.startswith("__")]
