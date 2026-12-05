"""The price table the worker prices calls with. The Go core owns it
(platform/go/ledger/prices/<version>.json, served at GET
/api/prices/current); the copy beside this file is a byte-identical
fallback kept in step by `make prices-sync`. When CORE_URL is set the
worker asks that core once at start; without it, or when the core does not
answer, it uses the highest version filename here. There is no default
address: each app names its own core."""
from __future__ import annotations

import json
import os
from pathlib import Path
from typing import Any

HERE = Path(__file__).resolve().parent
CORE_URL = os.environ.get("CORE_URL", "")

_table: dict[str, Any] | None = None


def versions() -> list[str]:
    return sorted(p.stem for p in HERE.glob("*.json"))


def load_version(version: str) -> dict[str, Any]:
    return json.loads((HERE / f"{version}.json").read_text())


def embedded() -> dict[str, Any]:
    vs = versions()
    if not vs:
        raise RuntimeError("no embedded price table")
    return load_version(vs[-1])


def fetch_current(url: str | None = None, timeout: float = 3.0) -> dict[str, Any] | None:
    url = CORE_URL if url is None else url
    if not url:
        return None
    try:
        import httpx
        r = httpx.get(f"{url}/api/prices/current", timeout=timeout)
        if r.status_code == 200 and r.json().get("version"):
            return r.json()
    except Exception:
        return None
    return None


def table() -> dict[str, Any]:
    """The table in use: the core's current one when reachable, else the
    embedded copy. Loaded once per process."""
    global _table
    if _table is None:
        _table = fetch_current() or embedded()
    return _table


def set_table(t: dict[str, Any] | None) -> None:
    global _table
    _table = t


def from_db(conn) -> dict[str, Any] | None:
    """The price table in force from model_prices (migration 0016), in the
    JSON file's shape, versioned db-<newest id> exactly as the core names it
    (core/internal/ledger/dbprices.go). None when the table is empty."""
    rows = conn.execute(
        """select distinct on (provider, model) id, provider, model, tiers, web_search_per_1000::text as web
           from model_prices where effective_from <= now() order by provider, model, effective_from desc, id desc""").fetchall()
    if not rows:
        return None
    base = embedded()
    models = []
    for r in rows:
        tiers = r["tiers"] if isinstance(r["tiers"], dict) else json.loads(r["tiers"])
        m: dict[str, Any] = {"model": r["model"], "provider": r["provider"],
                             "tiers": {k: {kk: str(vv) for kk, vv in v.items() if vv is not None} for k, v in tiers.items()}}
        if r["web"]:
            m["web_search_usd_per_1000"] = r["web"]
        models.append(m)
    return {"version": f"db-{max(int(r['id']) for r in rows)}", "verified_on": base.get("verified_on"),
            "unit": "usd_per_1m_tokens", "deepseek_holidays": base.get("deepseek_holidays", []), "models": models}


def refresh(conn) -> dict[str, Any]:
    """Re-read the table at the start of a job, so a price saved in Settings
    prices the very next call. Keeps the table in use when the database has
    none."""
    global _table
    t = from_db(conn)
    if t is not None:
        _table = t
    return table()
