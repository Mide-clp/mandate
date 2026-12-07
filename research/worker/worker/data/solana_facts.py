"""A Solana coin's on-chain facts as claims, made in code.

Before the researchers are read by the case against, the deep dive reads
the mint account, the trading pools, the largest holders and the market
figures through the same typed data tools the on-chain researcher has, and
records what they returned as claims of the dive (role chainfacts, ids
chain-1...). No model is called and nothing is spent on AI. So a dive on a
Solana coin always carries its authorities, holder concentration, pool
money and supply, each tied to the answer it was read from, whether or not
the on-chain researcher recorded them."""
from __future__ import annotations

import json
from typing import Any

from . import ToolFailed
from . import tools as T

ROLE = "chainfacts"
VERSION = "chainfacts-v1"

# Mandate's limits, as on the coin page (core/internal/coinresearch).
TOP10_LOOK, TOP10_RISK = 40.0, 60.0
POOL_LOOK = 250_000.0
OUT_SHARE_LOW = 0.7


def _money(v: float) -> str:
    a = abs(v)
    if a >= 1e9:
        return f"${v / 1e9:.1f} billion"
    if a >= 1e6:
        return f"${v / 1e6:.1f} million"
    return f"${v:,.0f}"


async def _call(ctx, fn, args: dict[str, Any]) -> dict[str, Any] | None:
    try:
        return json.loads(await fn(ctx, args))
    except (ToolFailed, ValueError):
        return None
    except Exception:  # a data service's own fault must not stop the dive
        return None


def _fact(out: dict[str, Any] | None, name: str) -> tuple[Any, dict[str, str]] | None:
    """A named fact's value and its source {url, retrieved_at}."""
    if not out:
        return None
    for f in out.get("facts") or []:
        if f.get("fact") == name and f.get("value") is not None:
            src = (out.get("sources") or {}).get(f.get("src") or "", {})
            return f["value"], {"url": src.get("url") or "", "retrieved_at": src.get("retrieved_at") or f.get("as_of") or "",
                                "as_of": f.get("as_of") or ""}
    return None


def _num(v: Any) -> float | None:
    if isinstance(v, (int, float)) and not isinstance(v, bool):
        return float(v)
    if isinstance(v, str):
        try:
            return float(v.rstrip("+").replace(",", ""))
        except ValueError:
            return None
    return None


async def claims(ctx, subject: dict[str, Any]) -> tuple[list[dict[str, Any]], str]:
    """The coin's on-chain claims and one paragraph of them for the roles
    that read text. ([], "") for a subject that is not a Solana token."""
    address = subject.get("identifier") or ""
    if (subject.get("chain") or "").lower() != "solana" or subject.get("kind") != "token" or not address:
        return [], ""
    sym = subject.get("symbol") or subject.get("name") or "the coin"
    args = {"address": address, "chain": "solana"}
    native = address == "So11111111111111111111111111111111111111112"
    auth = None if native else await _call(ctx, T.token_authorities, args)
    pairs = await _call(ctx, T.dex_pairs, {**args, "top": 5})
    holders = None if native else await _call(ctx, T.token_holders, {**args, "top": 10})
    market = await _call(ctx, T.token_market, {**args, "tickers": False})

    out: list[dict[str, Any]] = []

    def add(component: str, text: str, supports: bool, src: dict[str, str], excerpt: str) -> None:
        if not src.get("url"):
            return
        out.append({"claim_id": f"chain-{len(out) + 1}", "claim": text, "component": component, "supports": supports,
                    "source_url": src["url"], "retrieved_at": src.get("retrieved_at") or None, "as_of": src.get("as_of") or None,
                    "source_opened": True, "reliability": "primary", "excerpt": excerpt})

    if (f := _fact(auth, "mint_authority")):
        v, src = f
        closed = str(v).lower().startswith("none")
        add("tokenomics" if closed else "risk",
            f"No address can make more {sym}: its mint authority is closed." if closed
            else f"One address ({v}) can still make more {sym}, which would lower every holder's share.",
            True, src, f"mint_authority: {v}")
    if (f := _fact(auth, "freeze_authority")):
        v, src = f
        closed = str(v).lower().startswith("none")
        add("onchain" if closed else "risk",
            f"No address can freeze {sym} in a wallet: its freeze authority is closed." if closed
            else f"One address ({v}) can freeze {sym} in any wallet.",
            True, src, f"freeze_authority: {v}")
    if (f := _fact(holders, "top10_accounts_share")):
        v, src = f
        share = _num(v)
        if share is not None:
            rows = (holders or {}).get("rows") or []
            big = rows[0] if rows else None
            tail = ""
            if big and big.get("share_pct") is not None:
                tail = f" The largest account alone holds {float(big['share_pct']):.1f}%."
            text = f"The 10 largest token accounts hold {share:.1f}% of all {sym}.{tail}"
            if share > TOP10_RISK:
                add("risk", text + " A few holders selling could move the price sharply.", True, src, f"top10_accounts_share: {share:.2f} percent")
            else:
                add("onchain", text, share <= TOP10_LOOK, src, f"top10_accounts_share: {share:.2f} percent")
    if (f := _fact(holders, "holders_count")):
        v, src = f
        n = _num(v)
        # a count the scan cut short ("4993+") is where it stopped, not how
        # many hold the coin: no claim (the page shows the full count)
        if n is not None and not str(v).endswith("+"):
            add("onchain", f"{n:,.0f} wallets hold {sym}.", True, src, f"holders_count: {v}")
    liq = _fact(pairs, "dex_liquidity")
    if liq and _num(liq[0]) is not None:
        money = _num(liq[0]) or 0.0
        src = liq[1]
        rows = (pairs or {}).get("rows") or []
        n = _fact(pairs, "dex_pairs")
        where = ""
        if rows and rows[0].get("liquidity_usd") is not None:
            where = f"; the largest, on {rows[0].get('dex')}, holds {_money(float(rows[0]['liquidity_usd']))}"
        count = f" across {int(_num(n[0]) or 0)} pools" if n and _num(n[0]) else ""
        vol = _fact(pairs, "dex_volume_24h")
        traded = f" {_money(_num(vol[0]) or 0)} traded in them in 24 hours." if vol and _num(vol[0]) is not None else ""
        add("liquidity", f"{_money(money)} sits in {sym}'s trading pools{count}{where}.{traded}", money >= POOL_LOOK, src,
            f"dex_liquidity: {money:.0f} USD")
    circ, total = _fact(market, "circulating_supply"), _fact(market, "total_supply")
    cap, fdv = _fact(market, "market_cap"), _fact(market, "fully_diluted_valuation")
    if circ and total and (_num(total[0]) or 0) > 0:
        share = (_num(circ[0]) or 0) / (_num(total[0]) or 1)
        text = f"{share * 100:.0f}% of {sym}'s total supply is in circulation."
        if cap and fdv and (_num(cap[0]) or 0) > 0:
            text += (f" Its market cap is {_money(_num(cap[0]) or 0)} and its value with every coin out is {_money(_num(fdv[0]) or 0)}, "
                     f"{(_num(fdv[0]) or 0) / (_num(cap[0]) or 1):.1f} times as much.")
        if share < OUT_SHARE_LOW:
            add("risk", text + " Coins still to come out can weigh on the price.", True, circ[1], f"circulating_supply: {circ[0]}; total_supply: {total[0]}")
        else:
            add("tokenomics", text, True, circ[1], f"circulating_supply: {circ[0]}; total_supply: {total[0]}")
    text = ""
    if out:
        text = "On-chain facts read in code for this deep dive (each is one of its claims): " + " ".join(c["claim"] for c in out)
    return out, text
