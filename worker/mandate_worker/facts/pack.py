"""Carried from crypto-research-harness worker/worker/facts/pack.py.

The fact pack: everything a thesis may cite, computed in code, every field
with a value, a source and an as_of, missing data recorded with a reason.

What changed: coins only, and nothing is held, so there is no position, log
or portfolio. The CoinMarketCap block is gone; CoinGecko's community and
developer data stay in the market block and, for a Solana token, an onchain
block adds its holders, top 10 share and pools (CoinGecko onchain), and a
social block reads the core's stored daily Telegram and Discord readings
(Reddit is not read: it needs credentials Mandate does not have). The
earlier theses come from the core. A CoinGecko field names the stored
answer it came from (response_hash), and facts_for_note flattens the pack
into the facts a note cites as {fact:<id>}.
"""
import json

from .cache import *  # noqa: F401,F403
from .sources import *  # noqa: F401,F403
from .registry import *  # noqa: F401,F403
from . import book as _book
from .hash import fact_hash, trigger_hash


def _fact(value: Any, source: str, as_of: Optional[str] = None,
          reason: Optional[str] = None, response_hash: Optional[str] = None,
          json_path: Optional[str] = None) -> dict:
    """One field of the pack. A missing value is null plus a reason, never absent."""
    out = {"value": value, "source": source, "as_of": as_of or _iso()}
    if value is None:
        out["reason"] = reason or "not available"
    if response_hash and value is not None:
        out["response_hash"] = response_hash
        if json_path:
            out["json_path"] = json_path
    return out


def _collect_missing(node: Any, path: str, sink: list) -> None:
    if isinstance(node, dict):
        if "value" in node and "source" in node and node.get("value") is None:
            sink.append({"field": path, "reason": node.get("reason", "not available")})
            return
        for key, val in node.items():
            _collect_missing(val, f"{path}.{key}" if path else str(key), sink)


PRIOR_VERSIONS = 4
PRIOR_BREAKS_PER_VERSION = 4


def _prior_thesis(ticker: str) -> dict:
    """The coin's earlier theses and how each broke, from the core."""
    out = {"present": False, "source": "thesis", "as_of": _iso()}
    try:
        bk = _book.current()
        meta = bk.get_asset(ticker) or {}
        mint = meta.get("mint")
        if not mint:
            out["reason"] = f"{ticker} is not a known coin"
            return out
        versions = bk.core.versions(mint)
    except Exception as exc:
        out["reason"] = f"could not read prior theses: {type(exc).__name__}: {exc}"
        return out
    if not versions:
        out["reason"] = f"no thesis has ever been written for {ticker}"
        return out
    newest = versions[0]
    out.update({"present": True, "thesis": {k: newest.get(k) for k in (
        "id", "version", "status", "stance", "conviction", "horizon_months", "headline", "confidence", "created_at",
        "superseded_at", "supersede_reason")}, "breaches": newest.get("breaks") or []})
    out["thesis"]["ticker"] = ticker
    out["versions"] = _break_history(versions)
    return out


def _break_history(versions: list[dict]) -> list[dict]:
    """How the last versions broke, newest first: each version's status,
    dates and supersede reason, and per breached condition its claim,
    severity, when it broke, after how many trips and the monitor's own
    line. No headline, body or stance: the build sees the breaks, never the
    earlier claims (render_prior_thesis)."""
    out = []
    for v in versions[:PRIOR_VERSIONS]:
        preds = {p.get("predicate_id"): p for p in v.get("predicates") or []}
        items = []
        for b in (v.get("breaks") or [])[:PRIOR_BREAKS_PER_VERSION]:
            d = b.get("detail") or {}
            if isinstance(d, str):
                d = json.loads(d or "{}")
            p = preds.get(b.get("predicate_id")) or {}
            items.append({"predicate_id": b.get("predicate_id"), "claim": p.get("claim") or d.get("claim_as_written"),
                          "severity": p.get("severity"), "at": b.get("created_at"), "trips": p.get("trip_count"),
                          "how_met": (d.get("how_met") or "")[:240] or None})
        out.append({"version": v.get("version"), "status": v.get("status"), "created_at": v.get("created_at"),
                    "superseded_at": v.get("superseded_at"), "supersede_reason": v.get("supersede_reason"),
                    "trips": int(v.get("trips") or 0), "breaks": items})
    return out


def _position_facts(ticker: str) -> dict:
    """Nothing is held in Mandate: the position says so, once."""
    src = "Mandate holds nothing; this is research on a coin, not a position"
    return {"held": _fact(False, src)}


def _crypto_market_facts(ticker: str, ctx: dict, failures: list) -> dict:
    """The crypto block: CoinGecko (market, community and developer data)
    plus DefiLlama plus the fear and greed regime."""
    facts: dict = {}
    as_of = _iso()
    coin_id = ctx.get("coingecko_id")
    if not coin_id:
        failures.append({"source": "CoinGecko", "error": f"{ticker} has no coingecko_id in asset_meta"})
    coin, cg_as_of, cg_err = coingecko_coin(coin_id or "")
    if coin is None:
        if coin_id:
            failures.append({"source": "CoinGecko", "error": cg_err or "unavailable"})
        for field in ("name", "price_usd", "market_cap", "fully_diluted_valuation",
                      "ath", "ath_date", "atl", "ath_change_pct",
                      "circulating_supply", "total_supply", "circulating_pct", "unlock_overhang_pct",
                      "volume_24h", "price_change_30d_pct", "price_change_60d_pct",
                      "watchlist_users", "sentiment_votes_up_pct", "dev_commits_4w", "dev_prs_merged_total",
                      "dev_issue_close_ratio", "dev_stars", "dev_forks"):
            facts[field] = _fact(None, "CoinGecko", reason=cg_err or f"{ticker} has no coingecko_id in asset_meta")
    else:
        md = coin.get("market_data") or {}
        dev = coin.get("developer_data") or {}
        src = f"https://www.coingecko.com/en/coins/{coin_id}"
        circ = _num(md.get("circulating_supply"))
        total = _num(md.get("total_supply")) or _num(md.get("max_supply"))
        pairs = [
            ("name", coin.get("name"), "name"),
            ("price_usd", _num((md.get("current_price") or {}).get("usd")), "current_price.usd"),
            ("market_cap", _num((md.get("market_cap") or {}).get("usd")), "market_cap.usd"),
            ("fully_diluted_valuation", _num((md.get("fully_diluted_valuation") or {}).get("usd")),
             "fully_diluted_valuation.usd"),
            # The absolute cycle high, its date, and the dilution ratio. Without
            # these a target has nothing real to anchor to, and a model asked
            # for one will invent a valuation and divide it by supply, which
            # reads as rigour while resting on nothing.
            ("ath", _num((md.get("ath") or {}).get("usd")), "ath.usd"),
            ("ath_date", ((md.get("ath_date") or {}).get("usd") or None), "ath_date.usd"),
            ("atl", _num((md.get("atl") or {}).get("usd")), "atl.usd"),
            ("high_24h", _num((md.get("high_24h") or {}).get("usd")), "high_24h.usd"),
            ("ath_change_pct", _num((md.get("ath_change_percentage") or {}).get("usd")), "ath_change_percentage.usd"),
            ("circulating_supply", circ, "circulating_supply"),
            ("total_supply", total, "total_supply"),
            ("volume_24h", _num((md.get("total_volume") or {}).get("usd")), "total_volume.usd"),
            ("price_change_30d_pct", _num(md.get("price_change_percentage_30d")), "price_change_percentage_30d"),
            ("price_change_60d_pct", _num(md.get("price_change_percentage_60d")), "price_change_percentage_60d"),
            # CoinGecko's community_data is empty for Solana coins, and
            # Reddit cannot be read; these two fields of the coin record are
            # what CoinGecko gives on social interest.
            ("watchlist_users", _num(coin.get("watchlist_portfolio_users")), "watchlist_portfolio_users"),
            ("sentiment_votes_up_pct", _num(coin.get("sentiment_votes_up_percentage")), "sentiment_votes_up_percentage"),
            ("dev_commits_4w", _num(dev.get("commit_count_4_weeks")), "developer_data.commit_count_4_weeks"),
            ("dev_prs_merged_total", _num(dev.get("pull_requests_merged")), "developer_data.pull_requests_merged"),
            ("dev_stars", _num(dev.get("stars")), "developer_data.stars"),
            ("dev_forks", _num(dev.get("forks")), "developer_data.forks"),
        ]
        for name, value, field in pairs:
            facts[name] = _fact(value, f"{src} ({field})", cg_as_of,
                                reason=f"CoinGecko reports no {field} for {coin_id}",
                                response_hash=cg_hash("coingecko", coin_id),
                                json_path=field if field.startswith(("community_data", "developer_data", "name", "watchlist", "sentiment"))
                                else "market_data." + field)
        # CoinGecko's profile, in the place the CoinMarketCap block held:
        # categories, a short description, the rank and the main links.
        h = cg_hash("coingecko", coin_id)
        cats = [c for c in (coin.get("categories") or []) if c][:8]
        facts["categories"] = _fact(", ".join(cats) or None, f"{src} (categories)", cg_as_of,
                                    reason="CoinGecko lists no category", response_hash=h, json_path="categories")
        desc = re.sub(r"<[^>]+>", "", ((coin.get("description") or {}).get("en") or "")).strip()
        facts["description"] = _fact(desc[:600] or None, f"{src} (description.en, the project's own words)", cg_as_of,
                                     reason="CoinGecko carries no description", response_hash=h, json_path="description.en")
        facts["market_cap_rank"] = _fact(_num(coin.get("market_cap_rank")), f"{src} (market_cap_rank)", cg_as_of,
                                         reason="CoinGecko gives no rank", response_hash=h, json_path="market_cap_rank")
        links = coin.get("links") or {}
        home = next((u for u in links.get("homepage") or [] if u), None)
        facts["homepage"] = _fact(home, f"{src} (links.homepage)", cg_as_of, reason="CoinGecko lists no homepage",
                                  response_hash=h, json_path="links.homepage")
        facts["genesis_date"] = _fact(coin.get("genesis_date") or None, f"{src} (genesis_date)", cg_as_of,
                                      reason="CoinGecko gives no start date", response_hash=h, json_path="genesis_date")
        pct = (circ / total * 100.0) if (circ and total) else None
        facts["circulating_pct"] = _fact(pct, f"{src} (circulating over total supply)", cg_as_of,
                                         reason="CoinGecko carries no total or max supply for this coin")
        facts["unlock_overhang_pct"] = _fact(100.0 - pct if pct is not None else None,
                                             f"{src} (share of total supply still locked)", cg_as_of,
                                             reason="no supply ratio, so no overhang")
        closed = _num(dev.get("closed_issues"))
        total_issues = _num(dev.get("total_issues"))
        facts["dev_issue_close_ratio"] = _fact(
            closed / total_issues if (closed is not None and total_issues) else None,
            f"{src} (closed over total issues)", cg_as_of,
            reason="CoinGecko reports no issue counts for this coin")

    chart, chart_as_of, chart_err = coingecko_chart(coin_id or "")
    if chart and chart.get("prices"):
        prices = [p[1] for p in chart["prices"]]
        csrc = f"CoinGecko 365 day market_chart for {coin_id}"
        facts["price_365d_low"] = _fact(min(prices), csrc, chart_as_of)
        facts["price_365d_high"] = _fact(max(prices), csrc, chart_as_of)
        facts["rsi_14"] = _fact(_rsi(prices), f"RSI(14) over {csrc}", chart_as_of,
                                reason="fewer than 16 daily closes available")
    else:
        for field in ("price_365d_low", "price_365d_high", "rsi_14"):
            facts[field] = _fact(None, "CoinGecko market_chart",
                                 reason=chart_err or f"{ticker} has no coingecko_id in asset_meta")
        if coin_id:
            failures.append({"source": "CoinGecko market_chart", "error": chart_err or "unavailable"})

    tvl, tvl_note = m_chain_tvl(ticker, {}, ctx)
    facts["tvl_usd"] = _fact(tvl, tvl_note, as_of, reason=tvl_note)
    change, change_note = m_chain_tvl_change_30d(ticker, {}, ctx)
    facts["tvl_change_30d_pct"] = _fact(change, change_note, as_of, reason=change_note)

    fng, fng_as_of, fng_err = fear_greed()
    if fng:
        facts["fear_greed"] = _fact(_num(fng.get("value")), "https://api.alternative.me/fng/", fng_as_of)
        facts["fear_greed_label"] = _fact(fng.get("value_classification"),
                                          "https://api.alternative.me/fng/", fng_as_of)
    else:
        facts["fear_greed"] = _fact(None, "https://api.alternative.me/fng/", reason=fng_err or "unavailable")
        facts["fear_greed_label"] = _fact(None, "https://api.alternative.me/fng/", reason=fng_err or "unavailable")
        failures.append({"source": "alternative.me", "error": fng_err or "unavailable"})

    change, change_note = m_price_change_90d(ticker, {}, ctx)
    facts["price_change_90d_pct"] = _fact(change, change_note, as_of, reason=change_note)
    return facts


def _onchain_facts(ctx: dict, failures: list) -> dict:
    """A Solana token's holders and pools, from CoinGecko onchain."""
    mint = ctx.get("mint")
    facts: dict = {}
    if not mint:
        return facts
    info, at, err = onchain_token_info(mint)
    h = cg_hash("onchain_info", mint)
    src = f"CoinGecko onchain tokens/{mint}/info"
    holders = (info or {}).get("holders") or {}
    dist = holders.get("distribution_percentage") or {}
    facts["holders"] = _fact(_num(holders.get("count")), src + " (holders.count)", at,
                             reason=err or "CoinGecko carries no holder count", response_hash=h,
                             json_path="data.attributes.holders.count")
    facts["top10_pct"] = _fact(_num(dist.get("top_10")), src + " (holders.distribution_percentage.top_10)", at,
                               reason=err or "CoinGecko carries no top 10 share", response_hash=h,
                               json_path="data.attributes.holders.distribution_percentage.top_10")
    if info is None:
        failures.append({"source": "CoinGecko onchain info", "error": err or "unavailable"})
    pools, pat, perr = onchain_pools(mint)
    ph = cg_hash("onchain_pools", mint)
    psrc = f"CoinGecko onchain tokens/{mint}/pools"
    attrs = [((p or {}).get("attributes") or {}) for p in (pools or [])]
    liq = [v for v in (_num(a.get("reserve_in_usd")) for a in attrs) if v is not None]
    vol = [v for v in (_num((a.get("volume_usd") or {}).get("h24")) for a in attrs) if v is not None]
    facts["pool_count"] = _fact(len(attrs) if pools is not None else None, psrc, pat,
                                reason=perr or "no pools", response_hash=ph, json_path="data")
    facts["onchain_liquidity_usd"] = _fact(sum(liq) if liq else None, psrc + " (sum of reserve_in_usd)", pat,
                                           reason=perr or "no pool reports its money", response_hash=ph,
                                           json_path="data[*].attributes.reserve_in_usd")
    facts["onchain_volume_24h"] = _fact(sum(vol) if vol else None, psrc + " (sum of volume_usd.h24)", pat,
                                        reason=perr or "no pool reports its trading", response_hash=ph,
                                        json_path="data[*].attributes.volume_usd.h24")
    if attrs:
        top = attrs[0]
        facts["largest_pool"] = _fact(top.get("name"), psrc, pat, response_hash=ph, json_path="data[0].attributes.name")
        facts["largest_pool_liquidity_usd"] = _fact(_num(top.get("reserve_in_usd")), psrc, pat,
                                                    reason="the largest pool reports no money", response_hash=ph,
                                                    json_path="data[0].attributes.reserve_in_usd")
    if pools is None:
        failures.append({"source": "CoinGecko onchain pools", "error": perr or "unavailable"})
    return facts


SOCIAL_NO_READING = "no reading yet: Mandate reads social activity once a day for the coins it follows"


def _social_facts(ctx: dict, failures: list) -> dict:
    """The coin's social activity from the core's stored daily readings:
    the public Telegram channel (subscribers, posts in 7 and 30 days,
    median views a post) and the Discord server (members, online now).
    Nothing here reads Telegram or Discord; a coin with no channel keeps
    each field null with why."""
    coin_id = ctx.get("coingecko_id")
    rows, at, err = social_readings(coin_id or "")
    if rows is None:
        failures.append({"source": "social readings", "error": err or "unavailable"})
    rows = rows or []
    facts: dict = {}
    for source, fields in (("telegram", (("telegram_subscribers", "subscribers"), ("telegram_posts_7d", "posts_7d"),
                                          ("telegram_posts_30d", "posts_30d"), ("telegram_median_views", "median_views"))),
                           ("discord", (("discord_members", "members"), ("discord_online", "online")))):
        mine = [r for r in rows if r.get("source") == source]
        good = [r for r in mine if not r.get("error")]
        newest = good[0] if good else None
        why = err or (mine[0].get("error") if mine and mine[0].get("error") else SOCIAL_NO_READING)
        where = (newest or {}).get("url") or source
        when = (newest or {}).get("fetched_at")
        for name, col in fields:
            facts[name] = _fact(_num((newest or {}).get(col)), f"{where} ({col}, Mandate's daily reading)", when or at,
                                reason=why)
        facts[f"{source}_days_read"] = _fact(len({r.get("day") for r in good}), f"Mandate's daily {source} readings", at)
        if source == "discord":
            members, online = _num((newest or {}).get("members")), _num((newest or {}).get("online"))
            facts["discord_online_pct"] = _fact(online / members * 100.0 if (members and online is not None) else None,
                                                f"{where} (online over members, Mandate's daily reading)", when or at,
                                                reason=why)
    return facts


def build_fact_pack(portfolio_id, ticker: str) -> dict:
    """Everything the thesis is allowed to cite, computed in code.
    Never raises. A source that dies leaves its fields null with a reason and
    adds a row to `failures`, which the compile prompt then turns into "this was
    not available, score conservatively, say so".
    """
    started = time.time()
    ticker = (ticker or "").strip()
    asset_meta = resolve_asset(ticker)
    ticker = asset_meta["ticker"]
    asset_type = asset_meta["asset_type"]
    ctx = build_ctx(portfolio_id, ticker, asset_type)
    failures: list = []
    sources_used: list = []
    position = _position_facts(ticker)
    market = _crypto_market_facts(ticker, ctx, failures)
    sources_used += ["CoinGecko (through Mandate's core)", "DefiLlama", "alternative.me"]
    onchain = _onchain_facts(ctx, failures)
    if onchain:
        sources_used.append("CoinGecko onchain (Solana)")
    social = _social_facts(ctx, failures)
    sources_used.append("Telegram and Discord (Mandate's stored daily readings)")
    # Every metric legal for this asset type, evaluated once so the compile pass
    # sees the same numbers the monitor will later read.
    metrics: dict = {}
    for name in metrics_for_asset(asset_type):
        result = evaluate_metric(name, ticker, {}, ctx)
        metrics[name] = result
        if not result["ok"] and result["error"]:
            log.debug("metric %s unavailable for %s: %s", name, ticker, result["error"])
    # Which coin the numbers actually describe. A ticker is not an identity:
    # a wrong CoinGecko id would make every number describe another coin.
    coin_identity = None
    if asset_meta.get("coingecko_id"):
        try:
            from .identity import check_identity
            coin_identity = check_identity(ticker, asset_meta["coingecko_id"])
            if not coin_identity.get("ok"):
                better = coin_identity.get("better") or {}
                msg = (f"{ticker} is mapped to CoinGecko id "
                       f"{asset_meta['coingecko_id']!r} ({coin_identity.get('name')}, rank "
                       f"{coin_identity.get('rank')}), but {better.get('id')!r} "
                       f"({better.get('name')}, rank {better.get('rank')}) shares the exact "
                       "symbol and is far larger. Every number below may describe the wrong asset.")
                log.warning(msg)
                failures.append({"source": "coin identity", "error": msg})
        except Exception as exc:
            log.warning("coin identity check failed for %s: %r", ticker, exc)
    pack: dict = {
        "schema_version": 1,
        "generated_at": _iso(),
        "portfolio_id": None,
        "portfolio_name": None,
        "ticker": ticker,
        "subject_id": asset_meta.get("subject_id"),
        "mint": asset_meta.get("mint"),
        "name": asset_meta.get("name"),
        "asset_type": asset_type,
        "coingecko_id": asset_meta.get("coingecko_id"),
        "coin_identity": coin_identity,
        "peer_valuation": None,
        "position": position,
        "position_log": [],
        "market": market,
        "onchain": onchain,
        "social": social,
        "metrics": metrics,
        "prior_thesis": _prior_thesis(ticker),
        "sources_used": sources_used,
        "failures": failures,
    }
    missing: list = []
    _collect_missing(pack["market"], "market", missing)
    _collect_missing(pack["onchain"], "onchain", missing)
    _collect_missing(pack["social"], "social", missing)
    for name, result in metrics.items():
        if not result["ok"]:
            missing.append({"field": f"metrics.{name}", "reason": result["error"]})
    pack["missing"] = missing
    pack["coverage"] = {
        "metrics_legal": len(metrics),
        "metrics_available": sum(1 for r in metrics.values() if r["ok"]),
        "fields_missing": len(missing),
    }
    pack["build_seconds"] = round(time.time() - started, 2)
    pack["cache_stats"] = cache_stats()
    pack["fact_hash"] = fact_hash(pack)
    pack["trigger_hash"] = trigger_hash(pack)
    return pack


def _display(value: Any, unit: str) -> str:
    from ..thesis import figures
    if isinstance(value, bool):
        return "yes" if value else "no"
    if isinstance(value, (int, float)):
        return figures.value(float(value), unit)
    return str(value)


_MARKET_UNITS = {"price_usd": "usd", "market_cap": "usd", "fully_diluted_valuation": "usd", "ath": "usd", "atl": "usd",
                 "high_24h": "usd", "volume_24h": "usd", "price_365d_low": "usd", "price_365d_high": "usd", "tvl_usd": "usd",
                 "ath_change_pct": "percent", "circulating_pct": "percent", "unlock_overhang_pct": "percent",
                 "price_change_30d_pct": "percent", "price_change_60d_pct": "percent", "price_change_90d_pct": "percent",
                 "tvl_change_30d_pct": "percent", "rsi_14": "index", "fear_greed": "index", "dev_issue_close_ratio": "ratio",
                 "holders": "count", "top10_pct": "percent", "pool_count": "count", "onchain_liquidity_usd": "usd",
                 "onchain_volume_24h": "usd", "largest_pool_liquidity_usd": "usd", "watchlist_users": "count",
                 "sentiment_votes_up_pct": "percent", "telegram_subscribers": "count", "telegram_posts_7d": "count",
                 "telegram_posts_30d": "count", "telegram_median_views": "count", "discord_members": "count",
                 "discord_online": "count", "discord_online_pct": "percent", "telegram_days_read": "count",
                 "discord_days_read": "count"}


def facts_for_note(pack: dict) -> list[dict]:
    """Every valued field of the pack as a fact a note may cite: market.*,
    onchain.*, social.* and each metric that read today. The core stores each and
    answers with its id."""
    from ..thesis import figures
    out: list[dict] = []
    sym = pack.get("ticker") or ""
    for block in ("market", "onchain", "social"):
        for key, node in (pack.get(block) or {}).items():
            if not isinstance(node, dict) or node.get("value") is None or isinstance(node.get("value"), (list, dict)):
                continue
            v = node["value"]
            unit = _MARKET_UNITS.get(key, "")
            num = float(v) if isinstance(v, (int, float)) and not isinstance(v, bool) else None
            out.append({"key": f"{block}.{key}", "label": f"{sym} {key.replace('_', ' ')}".strip(),
                        "value": num, "text": None if num is not None else str(v)[:300], "unit": unit,
                        "display": _display(v, unit)[:300], "source": str(node.get("source") or "")[:300],
                        "as_of": node.get("as_of"), "response_hash": node.get("response_hash") or "",
                        "json_path": node.get("json_path") or ""})
    for name, r in sorted((pack.get("metrics") or {}).items()):
        if not isinstance(r, dict) or not r.get("ok") or r.get("value") is None:
            continue
        unit = r.get("unit") or ""
        out.append({"key": f"metrics.{name}", "label": f"{sym} {figures.metric_label(name)}".strip(),
                    "value": float(r["value"]), "text": None, "unit": unit, "display": figures.value(float(r["value"]), unit),
                    "source": str(r.get("source") or "")[:300], "as_of": r.get("as_of"), "response_hash": "",
                    "json_path": ""})
    return out


# The package is one module split by concern; its private helpers are shared
# between the parts, so every name is exported to the sibling modules.
__all__ = [n for n in dir() if not n.startswith("__")]
