"""Is the CoinGecko id on file plausibly the coin this ticker means? (For
PUMP, pump-fun at rank 70 against a token literally named Pump at rank
5168.) A warning, never an automatic switch."""
from __future__ import annotations

import json
import urllib.parse
import urllib.request
from typing import Any, Optional

SEARCH_PATH = "/search?query={q}"


def candidates(symbol: str, fetch=None) -> list[dict]:
    want = (symbol or "").strip().upper()
    if not want:
        return []
    try:
        if fetch is not None:
            coins = fetch(want)
        else:
            from ..data import cg_api, cg_headers, cg_refusal
            if cg_refusal():
                return []
            req = urllib.request.Request(cg_api() + SEARCH_PATH.format(q=urllib.parse.quote(want)),
                                         headers={"User-Agent": "mandate-research/1.0", **cg_headers()})
            with urllib.request.urlopen(req, timeout=20) as resp:
                coins = json.loads(resp.read().decode()).get("coins") or []
    except Exception:
        return []
    exact = [c for c in coins if (c.get("symbol") or "").upper() == want]
    return sorted(exact, key=lambda c: c.get("market_cap_rank") or 10**9)


def judge(coingecko_id: str, pool: list[dict]) -> dict:
    """The pure half: given the exact symbol matches, best rank first."""
    out: dict[str, Any] = {"ok": True, "id": coingecko_id, "name": None, "rank": None, "better": None}
    if not coingecko_id:
        out["ok"] = False
        return out
    if not pool:
        return out
    mine = next((c for c in pool if c.get("id") == coingecko_id), None)
    if mine:
        out["name"], out["rank"] = mine.get("name"), mine.get("market_cap_rank")
    best = pool[0]
    if best.get("id") == coingecko_id:
        return out
    my_rank = (mine or {}).get("market_cap_rank") or 10**9
    best_rank = best.get("market_cap_rank") or 10**9
    if best_rank * 10 < my_rank:
        out["ok"] = False
        out["better"] = {"id": best.get("id"), "name": best.get("name"), "rank": best_rank}
    return out


def check_identity(ticker: str, coingecko_id: str, fetch=None) -> dict:
    return judge(coingecko_id, candidates(ticker, fetch) if coingecko_id else [])


def resolve(symbol: str, known: Optional[dict] = None, fetch=None) -> Optional[tuple[str, str]]:
    """(coingecko_id, canonical symbol) for a coin symbol, the legacy resolve."""
    from .resolver_known import KNOWN
    want = (symbol or "").strip().upper()
    if not want:
        return None
    table = known if known is not None else KNOWN
    if want in table:
        return table[want], want
    pool = candidates(want, fetch)
    if not pool:
        return None
    best = pool[0]
    return best.get("id"), (best.get("symbol") or want).upper()
