"""The two hashes a fact pack carries.

`fact_hash` is the legacy exact hash (thesis_facts._normalise_for_hash and
fact_hash, unchanged), kept on the thesis row. It moves on every build: the
pack includes the position, its log, the prior thesis and the spot price.

`trigger_hash` decides whether the world moved enough to re-research. It is
taken over `market` plus `metrics` only, drops what moves with the tape
(price.*, flow.*, tech.rsi_14, regime.fear_greed and the market fields that
are prices, volumes or short term changes), buckets percentages to 5 points,
sentiment scores to quarter steps, and money and ratios to two significant figures, keeps counts and text
exact, and adds the set of SEC accession numbers and the coin identity.
"""
from __future__ import annotations

import hashlib
import json
import math
from typing import Any, Optional


def _normalise_for_hash(node: Any) -> Any:
    """Strip everything that changes purely because time passed."""
    volatile = {"as_of", "generated_at", "fetched_at", "fact_hash", "cache_stats", "build_seconds", "trigger_hash"}
    if isinstance(node, dict):
        return {k: _normalise_for_hash(v) for k, v in sorted(node.items()) if k not in volatile}
    if isinstance(node, (list, tuple)):
        return [_normalise_for_hash(v) for v in node]
    if isinstance(node, float):
        if math.isnan(node) or math.isinf(node):
            return None
        return round(node, 8)
    return node


def fact_hash(pack: dict) -> str:
    normalised = _normalise_for_hash(pack)
    blob = json.dumps(normalised, sort_keys=True, default=str, separators=(",", ":"))
    return hashlib.sha256(blob.encode("utf-8")).hexdigest()


# Metrics that move with the tape and so must not trigger research.
TAPE_METRIC_PREFIXES = ("price.", "flow.")
TAPE_METRICS = {"tech.rsi_14", "regime.fear_greed", "regime.cmc_fear_greed", "regime.btc_dominance", "value.mcap_dominance",
                # CoinMarketCap context (migration 0055): kept out of the trigger
                # so adding them does not move every coin's hash at once
                "supply.unlocked_pct", "category.mcap_change_30d"}
# Metrics retired from the registry (migration 0055: the reddit ones never
# read). Older packs carried them as null; the view keeps them as null, so
# retiring them does not move every crypto coin's trigger at once.
RETIRED_CRYPTO_METRICS = ("social.reddit_subscribers", "social.reddit_active_48h", "social.reddit_active_change_30d")
# Market block fields that are marks, ranges or short term changes.
TAPE_MARKET_FIELDS = {
    "price_usd", "mark_price", "high_24h", "volume_24h", "price_change_30d_pct", "price_change_60d_pct",
    "price_365d_low", "price_365d_high", "price_52w_low", "price_52w_high", "pct_above_52w_low",
    "pct_below_52w_high", "rsi_14", "fear_greed", "fear_greed_label", "ath_change_pct", "usd_per_unit",
    "units_per_usd", "market_cap", "fully_diluted_valuation", "short_ratio", "date_short_interest",
    "days_to_next_earnings", "beta", "atl", "ma_200_week", "above_200w_ma", "weeks_listed",
    "valuation_history", "tvl_usd", "coverage_note", "price_change_90d_pct",
    # the CoinMarketCap block (migration 0055) is context, not a trigger
    "cmc",
}
PERCENT_UNITS = {"percent", "percentile"}
COUNT_UNITS = {"count", "boolean", "days"}


def sig2(x: float) -> float:
    """Two significant figures."""
    if x == 0 or math.isnan(x) or math.isinf(x):
        return 0.0
    return float(f"{x:.2g}")


def bucket_pct(x: float, width: float = 5.0) -> float:
    return float(math.floor(x / width) * width)


def _value(cell: Any) -> Any:
    return cell.get("value") if isinstance(cell, dict) and "value" in cell else cell


def _coarse(value: Any, unit: Optional[str], name: str) -> Any:
    if value is None or isinstance(value, bool):
        return value
    if isinstance(value, (int, float)):
        f = float(value)
        if math.isnan(f) or math.isinf(f):
            return None
        u = (unit or "").lower()
        n = name.lower()
        if n.startswith("sentiment.article_count"):
            # coverage counts move daily; only a collapse or a surge matters
            return int(bucket_pct(f, 25.0))
        if u == "score":
            # sentiment scores on -1 to 1, model scored on a fallback: quarter steps
            return bucket_pct(f, 0.25)
        if u in PERCENT_UNITS or "pct" in n or "percent" in n or n.endswith("_growth_yoy") or "margin" in n:
            return bucket_pct(f)
        if u in COUNT_UNITS or (isinstance(value, int) and u not in ("usd", "ratio", "multiple")):
            return int(round(f))
        return sig2(f)
    if isinstance(value, str):
        return value
    if isinstance(value, (list, dict)):
        return None  # structured blocks (peer tables, histories) are compared through their own fields
    return str(value)


def trigger_view(pack: dict) -> dict:
    """The stable, coarse view of a pack the trigger hash is taken over."""
    view: dict[str, Any] = {"market": {}, "metrics": {}}
    for name, cell in sorted((pack.get("market") or {}).items()):
        if name in TAPE_MARKET_FIELDS:
            continue
        view["market"][name] = _coarse(_value(cell), None, name)
    for name, res in sorted((pack.get("metrics") or {}).items()):
        if name in TAPE_METRICS or name.startswith(TAPE_METRIC_PREFIXES):
            continue
        if not isinstance(res, dict):
            continue
        view["metrics"][name] = _coarse(res.get("value") if res.get("ok", True) else None, res.get("unit"), name)
    if (pack.get("asset_type") or "").lower() == "crypto" and view["metrics"]:
        for name in RETIRED_CRYPTO_METRICS:
            view["metrics"].setdefault(name, None)
    filings = ((pack.get("corpus") or {}).get("filings") or pack.get("filings") or {})
    accessions = sorted({str(r.get("accession")) for r in (filings.get("recent") or []) if isinstance(r, dict) and r.get("accession")})
    view["sec_accessions"] = accessions
    ident = pack.get("coin_identity") or {}
    view["coin"] = {"id": pack.get("coingecko_id"), "ok": ident.get("ok") if isinstance(ident, dict) else None}
    return view


def trigger_hash(pack: dict) -> str:
    blob = json.dumps(trigger_view(pack), sort_keys=True, default=str, separators=(",", ":"))
    return hashlib.sha256(blob.encode("utf-8")).hexdigest()


def trigger_diff(old_pack: Optional[dict], new_pack: dict) -> dict:
    """Field level difference between two trigger views, for fact_pack_runs.diff."""
    new = trigger_view(new_pack)
    if not old_pack:
        return {"first_build": True}
    old = trigger_view(old_pack)
    out: dict[str, Any] = {}
    for block in ("market", "metrics"):
        keys = set(old[block]) | set(new[block])
        for k in sorted(keys):
            a, b = old[block].get(k), new[block].get(k)
            if a != b:
                out[f"{block}.{k}"] = {"from": a, "to": b}
    if old["sec_accessions"] != new["sec_accessions"]:
        out["sec_accessions"] = {"added": sorted(set(new["sec_accessions"]) - set(old["sec_accessions"]))}
    if old["coin"] != new["coin"]:
        out["coin"] = {"from": old["coin"], "to": new["coin"]}
    return out
