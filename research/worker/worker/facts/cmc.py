"""CoinMarketCap's research context, read from the tables the core keeps
(migration 0055, core/internal/cmc). No network: the worker never calls
pro-api.coinmarketcap.com (policy.py refuses the host); the core does, under
its credit guard, and the worker reads what it stored, the way the theme
metrics read the core's daily scan.

Every value carries its source, "coinmarketcap.com/currencies/{slug}", with
the words the operator asked for where a field is not CoinMarketCap's own
measurement: the description, tags and self reported figures are the
project's claims ("self reported, not verified"), the unlocked supply is a
"CMC estimate", and the fear and greed index is CoinMarketCap's, a different
index from alternative.me's.
"""
from __future__ import annotations

import json
import re
from typing import Any, Optional

SELF_REPORTED = "self reported, not verified"
CMC_ESTIMATE = "CMC estimate"
CMC_FNG = "CoinMarketCap fear and greed, a different index from alternative.me"
REGIME_SOURCE = "coinmarketcap.com/charts (global metrics)"

LINK_KINDS = (("website", "website"), ("technical_doc", "docs"), ("source_code", "source code"), ("explorer", "explorer"),
              ("twitter", "X"), ("chat", "chat"), ("announcement", "announcements"), ("message_board", "forum"),
              ("reddit", "Reddit"))
_SLUG = re.compile(r"^[a-z0-9][a-z0-9-]*$")
_GH = re.compile(r"github\.com/([A-Za-z0-9_.-]+)(?:/([A-Za-z0-9_.-]+))?", re.I)

_QUOTE_COLS = ("price", "market_cap", "circulating_supply", "total_supply", "max_supply", "supply_note",
               "unlocked_circulating_supply", "unlocked_market_cap", "fully_diluted_market_cap", "market_cap_dominance",
               "percent_change_1h", "percent_change_24h", "percent_change_7d", "percent_change_30d", "percent_change_60d",
               "percent_change_90d", "volume_24h", "volume_7d", "volume_30d", "cex_volume_24h", "dex_volume_24h", "tvl_ratio",
               "num_market_pairs", "cmc_rank")


def source_of(slug: Optional[str]) -> str:
    """The page a CoinMarketCap figure is sourced to."""
    if slug and _SLUG.match(slug):
        return f"coinmarketcap.com/currencies/{slug}"
    return "coinmarketcap.com"


def _f(v: Any) -> Optional[float]:
    if v is None:
        return None
    try:
        return float(v)
    except (TypeError, ValueError):
        return None


def _j(v: Any, default):
    if v is None:
        return default
    if isinstance(v, (dict, list)):
        return v
    try:
        return json.loads(v)
    except (TypeError, ValueError):
        return default


def match_of(conn, subject_id: Optional[str] = None, coingecko_id: Optional[str] = None,
             symbol: Optional[str] = None, cmc_id: Optional[int] = None) -> Optional[dict]:
    """The CoinMarketCap match of a subject (by id, CoinGecko id, symbol or
    the CoinMarketCap id itself): {cmc_id, slug, subject_id}, or None."""
    if conn is None:
        return None
    row = None
    if cmc_id:
        row = conn.execute("""select t.cmc_id, t.cmc_slug, t.subject_id::text as subject_id from subject_tokens t
                              where t.cmc_id = %s order by t.cmc_source = 'operator' desc limit 1""", (int(cmc_id),)).fetchone()
        if row is None:
            info = conn.execute("select cmc_id, slug as cmc_slug, null::text as subject_id from cmc_asset_info where cmc_id = %s",
                                (int(cmc_id),)).fetchone()
            row = info
    if row is None and subject_id:
        row = conn.execute("""select cmc_id, cmc_slug, subject_id::text as subject_id from subject_tokens
                              where subject_id::text = %s and cmc_id is not null""", (str(subject_id),)).fetchone()
    if row is None and coingecko_id:
        row = conn.execute("""select cmc_id, cmc_slug, subject_id::text as subject_id from subject_tokens
                              where coingecko_id = %s and cmc_id is not null
                              order by cmc_source = 'operator' desc, checked_at desc nulls last limit 1""", (coingecko_id,)).fetchone()
    if row is None and symbol:
        row = conn.execute("""select t.cmc_id, t.cmc_slug, t.subject_id::text as subject_id from subject_tokens t
                              join subjects s on s.id = t.subject_id
                              where t.cmc_id is not null and upper(coalesce(nullif(s.symbol, ''), t.symbol, '')) = upper(%s)
                              order by (s.status in ('position', 'watchlist')) desc, t.checked_at desc nulls last limit 1""",
                           (symbol.strip(),)).fetchone()
    if row is None or not row["cmc_id"]:
        return None
    return {"cmc_id": int(row["cmc_id"]), "slug": row["cmc_slug"], "subject_id": row["subject_id"]}


def match_for_ctx(conn, ctx: dict) -> Optional[dict]:
    return match_of(conn, subject_id=ctx.get("subject_id"), coingecko_id=ctx.get("coingecko_id"))


def first_links(urls: dict) -> list[dict]:
    """One url per kind, in a fixed order."""
    out = []
    for key, label in LINK_KINDS:
        lst = (urls or {}).get(key) or []
        if lst:
            out.append({"kind": key, "label": label, "url": lst[0]})
    return out


def profile(conn, cmc_id: int) -> Optional[dict]:
    """The stored profile, or None."""
    r = conn.execute("""select cmc_id, slug, name, symbol, description, tags, category, urls, contracts, date_added, date_launched,
                               notice, self_reported_circulating_supply::float8 as sr_circ, self_reported_market_cap::float8 as sr_mcap,
                               self_reported_tags, infinite_supply, fetched_at
                        from cmc_asset_info where cmc_id = %s""", (int(cmc_id),)).fetchone()
    if r is None:
        return None
    urls = _j(r["urls"], {})
    contracts = sorted(_j(r["contracts"], []), key=lambda c: c.get("chain") or "")
    return {"cmc_id": r["cmc_id"], "slug": r["slug"], "name": r["name"], "symbol": r["symbol"],
            "description": r["description"], "tags": _j(r["tags"], []), "category": r["category"], "urls": urls,
            "links": first_links(urls), "contracts": contracts,
            "date_added": r["date_added"].date().isoformat() if r["date_added"] else None,
            "date_launched": r["date_launched"].date().isoformat() if r["date_launched"] else None,
            "notice": r["notice"], "self_reported_circulating_supply": r["sr_circ"], "self_reported_market_cap": r["sr_mcap"],
            "self_reported_tags": _j(r["self_reported_tags"], []), "infinite_supply": r["infinite_supply"],
            "fetched_at": r["fetched_at"].isoformat() if r["fetched_at"] else None,
            "claims": "description, tags and the self reported figures are the project's own words: " + SELF_REPORTED}


def latest_quote(conn, cmc_id: int) -> Optional[dict]:
    """The newest daily quote row, or None."""
    cols = ", ".join(f"{c}::float8 as {c}" if c not in ("supply_note", "num_market_pairs", "cmc_rank") else c for c in _QUOTE_COLS)
    r = conn.execute(f"select day, source, {cols}, fetched_at from cmc_quote_daily where cmc_id = %s order by day desc limit 1",
                     (int(cmc_id),)).fetchone()
    if r is None:
        return None
    out = {c: r[c] for c in _QUOTE_COLS}
    out.update({"day": r["day"].isoformat(), "source": r["source"], "fetched_at": r["fetched_at"].isoformat()})
    return out


def history(conn, cmc_id: int, days: int = 400) -> list[dict]:
    """Daily (day, price, volume_24h, market_cap) rows, oldest first."""
    rows = conn.execute("""select day, price::float8 as price, volume_24h::float8 as volume, market_cap::float8 as market_cap
                           from cmc_quote_daily where cmc_id = %s and day >= current_date - %s::int order by day""",
                        (int(cmc_id), int(days))).fetchall()
    return [dict(r) for r in rows]


def history_days(conn, cmc_id: int) -> int:
    return int(conn.execute("select count(*) as n from cmc_quote_daily where cmc_id = %s", (int(cmc_id),)).fetchone()["n"])


def regime(conn) -> Optional[dict]:
    """The newest regime day, or None."""
    r = conn.execute("""select day, fear_greed, fear_greed_label, btc_dominance::float8 as btc_dominance,
                               eth_dominance::float8 as eth_dominance, total_market_cap::float8 as total_market_cap,
                               stablecoin_market_cap::float8 as stablecoin_market_cap, defi_market_cap::float8 as defi_market_cap,
                               derivatives_volume_24h::float8 as derivatives_volume_24h, fetched_at
                        from cmc_regime_daily order by day desc limit 1""").fetchone()
    if r is None:
        return None
    out = dict(r)
    out["day"] = r["day"].isoformat()
    out["fetched_at"] = r["fetched_at"].isoformat()
    return out


def asset_view(conn, match: dict) -> dict:
    """GET /api/subjects/{id}/cmc's shape (core/internal/cmc/profile.go
    SubjectView): the match, profile, newest quote, history days, regime."""
    cid, slug = match["cmc_id"], match.get("slug")
    src = source_of(slug)
    return {"subject_id": match.get("subject_id"), "cmc_id": cid, "slug": slug,
            "url": f"https://{src}/" if slug and _SLUG.match(slug) else None, "source": src,
            "profile": profile(conn, cid), "quote": latest_quote(conn, cid), "history_days": history_days(conn, cid),
            "regime": regime(conn)}


def github_repo(urls: dict) -> Optional[str]:
    """owner/repo (or a bare owner) from the profile's source_code links,
    the first that is on GitHub."""
    for u in (urls or {}).get("source_code") or []:
        m = _GH.search(u or "")
        if m:
            owner, repo = m.group(1), (m.group(2) or "")
            repo = repo.removesuffix(".git")
            return f"{owner}/{repo}" if repo else owner
    return None


def category_series(conn, name: str, days: int = 40) -> list[dict]:
    rows = conn.execute("""select day, market_cap::float8 as market_cap from cmc_category_daily
                           where lower(name) = lower(%s) and day >= current_date - %s::int and market_cap is not null order by day""",
                        (name, int(days))).fetchall()
    return [dict(r) for r in rows]


def category_for(conn, cmc_id: int) -> Optional[str]:
    """The coin's CoinMarketCap category for the 30 day metric: among its
    CATEGORY tags that name a category the snapshot holds, the one with the
    longest history, then the smallest market cap (the most specific)."""
    p = profile(conn, cmc_id)
    if not p:
        return None
    names = [t.get("name") for t in p.get("tags") or [] if t.get("name") and (t.get("group") or "").upper() == "CATEGORY"]
    if not names:
        return None
    rows = conn.execute("""select name, count(*) as n, (array_agg(market_cap order by day desc))[1]::float8 as mcap
                           from cmc_category_daily where lower(name) = any(%s) group by name
                           order by count(*) desc, 3 asc nulls last limit 1""", ([n.lower() for n in names],)).fetchall()
    return rows[0]["name"] if rows else None


CARD_MAX_TAGS = 8
CARD_LINKS = (("website", "website"), ("technical_doc", "docs"), ("source_code", "GitHub"), ("explorer", "explorer"))


def _short(v: Optional[float]) -> str:
    """1234567 as 1.23M; plain words, no unit."""
    if v is None:
        return ""
    a = abs(v)
    for size, word in ((1e12, "T"), (1e9, "B"), (1e6, "M"), (1e3, "K")):
        if a >= size:
            return f"{v / size:.3g}{word}"
    return f"{v:.4g}"


def asset_card(conn, subject_id: Optional[str] = None, coingecko_id: Optional[str] = None) -> str:
    """A compact CoinMarketCap card for an analyst's first turn: one line a
    fact, nulls left out, at most 8 tags, one url a kind. "" when the
    subject has no match or nothing is stored."""
    try:
        match = match_of(conn, subject_id=subject_id, coingecko_id=coingecko_id)
    except Exception:
        return ""
    if match is None:
        return ""
    p = profile(conn, match["cmc_id"])
    q = latest_quote(conn, match["cmc_id"])
    r = regime(conn)
    if not p and not q:
        return ""
    src = source_of(match.get("slug"))
    name = f"{p.get('name')} ({p.get('symbol')})" if p and p.get("name") else src
    lines = [f"CoinMarketCap card for {name}, from {src} (read by the core, not verified by you):"]
    if p:
        tags = [t.get("name") or t.get("slug") for t in p.get("tags") or [] if (t.get("group") or "").upper() != "OTHERS"]
        if tags:
            lines.append(f"Tags ({SELF_REPORTED}): " + ", ".join(tags[:CARD_MAX_TAGS]) + ".")
        urls = p.get("urls") or {}
        links = [f"{label} {(urls.get(k) or [None])[0]}" for k, label in CARD_LINKS if urls.get(k)]
        if links:
            lines.append("Links: " + "; ".join(links) + ".")
        if p.get("contracts"):
            lines.append("Contracts by chain: " + "; ".join(f"{c['chain']} {c['address']}" for c in p["contracts"]) + ".")
        dates = []
        if p.get("date_added"):
            dates.append(f"added to CoinMarketCap {p['date_added']}")
        if p.get("date_launched"):
            dates.append(f"launched {p['date_launched']} ({SELF_REPORTED})")
        if dates:
            lines.append("Dates: " + "; ".join(dates) + ".")
        if p.get("notice"):
            lines.append("Notice: " + " ".join(str(p["notice"]).split())[:300])
    if q:
        bits = []
        circ, total = q.get("circulating_supply"), q.get("total_supply") or q.get("max_supply")
        if circ and total:
            bits.append(f"{_short(circ)} circulating of {_short(total)} ({circ / total * 100:.0f}%)")
        elif circ:
            bits.append(f"{_short(circ)} circulating")
        if q.get("unlocked_circulating_supply"):
            bits.append(f"{_short(q['unlocked_circulating_supply'])} unlocked ({CMC_ESTIMATE})")
        if q.get("supply_note"):
            bits.append("supply not verified by CoinMarketCap")
        if q.get("market_cap"):
            bits.append(f"market cap ${_short(q['market_cap'])}")
        if q.get("fully_diluted_market_cap"):
            bits.append(f"FDV ${_short(q['fully_diluted_market_cap'])}")
        if q.get("market_cap_dominance") is not None:
            bits.append(f"dominance {q['market_cap_dominance']:.4g}%")
        if q.get("cmc_rank"):
            bits.append(f"rank {q['cmc_rank']}")
        if bits:
            lines.append(f"Supply and dominance ({q['day']}): " + ", ".join(bits) + ".")
    if r:
        bits = []
        if r.get("fear_greed") is not None:
            bits.append(f"CoinMarketCap fear and greed {r['fear_greed']}" + (f" ({r['fear_greed_label']})" if r.get("fear_greed_label") else ""))
        if r.get("btc_dominance") is not None:
            bits.append(f"BTC dominance {r['btc_dominance']:.1f}%")
        if r.get("eth_dominance") is not None:
            bits.append(f"ETH {r['eth_dominance']:.1f}%")
        if bits:
            lines.append(f"Regime ({r['day']}): " + ", ".join(bits) + ".")
    return "\n".join(lines) if len(lines) > 1 else ""
