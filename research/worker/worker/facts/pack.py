"""The fact pack: everything a thesis may cite, computed in code, every field
with a value, a source and an as_of, missing data recorded with a reason.
The position, its log, notes and the prior thesis come from Postgres
(book.py and the thesis tables), and the hashes live in hash.py.
"""
import json

from .cache import *  # noqa: F401,F403
from .sources import *  # noqa: F401,F403
from .registry import *  # noqa: F401,F403
from .plain import plain_reason
from . import book as _book
from .hash import fact_hash, trigger_hash

def _fact(value: Any, source: str, as_of: Optional[str] = None,
          reason: Optional[str] = None) -> dict:
    """One field of the pack. A missing value is null plus a reason, never absent."""
    out = {"value": value, "source": source, "as_of": as_of or _iso()}
    if value is None:
        out["reason"] = reason or "not available"
    return out


def _collect_missing(node: Any, path: str, sink: list) -> None:
    if isinstance(node, dict):
        if "value" in node and "source" in node and node.get("value") is None:
            raw = node.get("reason", "not available")
            sink.append({"field": path, "reason": plain_reason(raw), "detail": raw})
            return
        for key, val in node.items():
            _collect_missing(val, f"{path}.{key}" if path else str(key), sink)


def _position_facts(portfolio_id: int, ticker: str, asset_meta: dict) -> tuple[dict, list, Optional[dict]]:
    """Quantity, cost, P&L, the log, cadence and weights. All of section 4's
    'the position is context, not decoration'."""
    facts: dict = {}
    log_rows: list = []
    position = None
    try:
        psvc = _book.current()
    except Exception as exc:
        return ({"error": _fact(None, "postgres book", reason=f"no book bound: {exc}")},
                [], None)

    try:
        all_holdings = psvc.holdings(portfolio_id)
    except Exception as exc:
        all_holdings = []
        log.warning("holdings failed for portfolio %s: %r", portfolio_id, exc)
    for row in all_holdings:
        if row["ticker"] == ticker:
            position = row
            break

    # A watchlist thesis is written before any position exists, so "portfolio 0"
    # is an implementation detail the model should never repeat back. It reads
    # the reason strings verbatim into entry_context.
    watchlist = portfolio_id == WATCHLIST_PORTFOLIO_ID
    pname = next((p["name"] for p in psvc.list_portfolios() if p["id"] == portfolio_id), portfolio_id)
    src = ("watchlist, nothing is held yet" if watchlist
           else f"position_log, portfolio {pname}")
    if position is None:
        facts["held"] = _fact(False, src)
        unheld = (f"{ticker} is being researched before any position is opened, so there is "
                  "no entry to reason about yet"
                  if watchlist else
                  f"{ticker} is not currently held in portfolio {pname}")
        for field in ("quantity", "avg_cost", "invested", "market_value", "unrealized_pnl",
                      "unrealized_pnl_pct", "realized_pnl", "weight_in_portfolio_pct",
                      "weight_in_asset_class_pct", "last_added", "days_since_last_change",
                      "first_entry", "add_count", "trim_count", "averaging_direction"):
            facts[field] = _fact(None, src, reason=unheld)
    else:
        facts["held"] = _fact(True, src)
        facts["quantity"] = _fact(position["qty"], src)
        facts["avg_cost"] = _fact(position["avg_price"], src + " (average cost accounting over the log)")
        facts["invested"] = _fact(position["invested"], src)
        facts["realized_pnl"] = _fact(position["realized_pnl"], src)

        live, live_src = m_price_spot(ticker, {}, {"ticker": ticker, "subject_id": position.get("subject_id")})
        if live is not None:
            mark, mark_src, mark_as_of = live, live_src, _iso()
        else:
            mark = position["current_price"] or None
            mark_src = "last stored price_history mark"
            mark_as_of = position.get("price_as_of")
        if mark:
            value = position["qty"] * mark
            invested = position["invested"]
            facts["mark_price"] = _fact(mark, mark_src, mark_as_of)
            facts["market_value"] = _fact(value, mark_src, mark_as_of)
            facts["unrealized_pnl"] = _fact(value - invested, mark_src, mark_as_of)
            facts["unrealized_pnl_pct"] = _fact(
                (value - invested) / invested * 100.0 if invested else None,
                mark_src, mark_as_of,
                reason="no invested capital recorded, so a percent return is undefined")
        else:
            for field in ("mark_price", "market_value", "unrealized_pnl", "unrealized_pnl_pct"):
                facts[field] = _fact(None, mark_src, reason=f"no live or stored price for {ticker}")

        total = sum(h["value"] for h in all_holdings) or 0.0
        klass = position.get("asset_type")
        class_total = sum(h["value"] for h in all_holdings if h.get("asset_type") == klass) or 0.0
        own = facts.get("market_value", {}).get("value") or position["value"]
        facts["weight_in_portfolio_pct"] = _fact(
            own / total * 100.0 if total else None, src,
            reason="the portfolio has no valued holdings to weigh against")
        facts["weight_in_asset_class_pct"] = _fact(
            own / class_total * 100.0 if class_total else None, src,
            reason=f"no other {klass} holdings carry a value")
        facts["asset_class_total_value"] = _fact(class_total, src)
        facts["portfolio_total_value"] = _fact(total, src)

    # The log itself, oldest first, because the sequence is the point.
    try:
        rows = psvc.position_log(portfolio_id, ticker)
        log_rows = sorted(rows, key=lambda r: (r.get("timestamp") or "", r.get("id") or 0))
    except Exception as exc:
        log.warning("position_log failed for %s: %r", ticker, exc)
        log_rows = []

    if log_rows:
        adds = [r for r in log_rows if (r.get("qty_delta") or 0) > 0]
        trims = [r for r in log_rows if (r.get("qty_delta") or 0) < 0]
        facts["add_count"] = _fact(len(adds), src)
        facts["trim_count"] = _fact(len(trims), src)
        facts["first_entry"] = _fact(log_rows[0].get("timestamp"), src)
        last_add = adds[-1].get("timestamp") if adds else None
        facts["last_added"] = _fact(last_add, src,
                                    reason="no positive quantity change has ever been logged")
        facts["last_change"] = _fact(log_rows[-1].get("timestamp"), src)
        try:
            when = datetime.fromisoformat(str(log_rows[-1]["timestamp"]).replace("Z", "+00:00"))
            facts["days_since_last_change"] = _fact((_now() - when).days, src)
        except Exception:
            facts["days_since_last_change"] = _fact(None, src, reason="unparseable timestamp on the last log row")
        if last_add:
            try:
                when = datetime.fromisoformat(str(last_add).replace("Z", "+00:00"))
                facts["days_since_last_add"] = _fact((_now() - when).days, src)
            except Exception:
                facts["days_since_last_add"] = _fact(None, src, reason="unparseable timestamp on the last add")
        else:
            facts["days_since_last_add"] = _fact(None, src, reason="no add has ever been logged")

        # Averaging down into weakness or adding into strength. This is the
        # thing that changes what the thesis should say, so it is computed
        # rather than left for the model to infer from the log.
        running_qty = running_cost = 0.0
        below = above = 0
        for row in log_rows:
            delta = row.get("qty_delta") or 0.0
            price = row.get("price_used") or 0.0
            avg_before = (running_cost / running_qty) if running_qty > 1e-12 else None
            if delta > 0:
                if avg_before is not None and price:
                    if price < avg_before:
                        below += 1
                    elif price > avg_before:
                        above += 1
                running_cost += delta * price
                running_qty += delta
            elif delta < 0 and running_qty > 1e-12:
                running_cost += delta * (running_cost / running_qty)
                running_qty += delta
        if below == 0 and above == 0:
            direction = "single entry, no follow on adds to judge"
        elif below > above:
            direction = f"averaging down: {below} of {below + above} follow on adds were below the running average cost"
        elif above > below:
            direction = f"adding into strength: {above} of {below + above} follow on adds were above the running average cost"
        else:
            direction = f"mixed: {below} adds below and {above} above the running average cost"
        facts["averaging_direction"] = _fact(direction, src)
    else:
        for field in ("add_count", "trim_count", "first_entry", "last_added", "last_change",
                      "days_since_last_change", "days_since_last_add", "averaging_direction"):
            facts.setdefault(field, _fact(None, src, reason=f"no position_log rows for {ticker} in portfolio {pname}"))

    # The user's own words on the position.
    note = None
    try:
        note = (psvc.get_position_notes(portfolio_id) or {}).get(ticker)
    except Exception as exc:
        log.warning("position notes failed: %r", exc)
    facts["user_note"] = _fact(note or None, f"position_note table, portfolio {pname}",
                               reason="you have not written a note on this position")
    facts["asset_thesis_text"] = _fact(asset_meta.get("thesis_text") or None, "subjects.meta.thesis_text",
                                       reason="no hand written thesis is stored for this asset")
    facts["asset_invalidation_text"] = _fact(
        asset_meta.get("invalidation_price") or None, "subjects.meta.invalidation_price",
        reason="no hand written invalidation condition is stored")
    facts["manual_invalidation"] = _fact(int(asset_meta.get("manual_invalidation") or 0),
                                         "subjects.invalidated")

    trimmed = [{
        "timestamp": r.get("timestamp"),
        "qty_total": r.get("qty_total"),
        "qty_delta": r.get("qty_delta"),
        "price_used": r.get("price_used"),
        "value_delta": r.get("value_delta"),
        "note": r.get("note") or None,
    } for r in log_rows]
    return facts, trimmed, position


def _prior_thesis(portfolio_id, ticker: str) -> dict:
    """The previous thesis for this subject and portfolio (null portfolio for
    a watchlist thesis) and its breach history, from the thesis tables."""
    out = {"present": False, "source": "thesis", "as_of": _iso()}
    try:
        bk = _book.current()
        meta = bk.get_asset(ticker) or {}
        sid = meta.get("subject_id")
        if not sid:
            out["reason"] = f"{ticker} is not a known subject"
            return out
        row = bk.conn.execute(
            """select id::text, version, status, stance, conviction, horizon_months, headline, body, entry_context,
                      confidence, created_at, superseded_at, supersede_reason
               from thesis where subject_id = %s and portfolio_id is not distinct from %s
               order by version desc limit 1""", (sid, portfolio_id)).fetchone()
        if row is None:
            out["reason"] = f"no thesis has ever been written for {ticker} in this book"
            return out
        thesis = {k: (v.isoformat() if hasattr(v, "isoformat") else v) for k, v in dict(row).items()}
        thesis["ticker"] = ticker
        out.update({"present": True, "thesis": thesis, "breaches": []})
        events = bk.conn.execute(
            """select id, thesis_id::text, predicate_id, kind, detail, created_at from thesis_event
               where thesis_id = %s and kind = 'breach' order by created_at desc limit 20""", (row["id"],)).fetchall()
        out["breaches"] = [{k: (v.isoformat() if hasattr(v, "isoformat") else v) for k, v in dict(e).items()} for e in events]
        out["versions"] = _break_history(bk.conn, sid, portfolio_id)
        return out
    except Exception as exc:
        out["reason"] = f"could not read prior theses: {type(exc).__name__}: {exc}"
        return out


PRIOR_VERSIONS = 4
PRIOR_BREAKS_PER_VERSION = 4


def _break_history(conn, subject_id: str, portfolio_id) -> list[dict]:
    """How the last versions broke, newest first: each version's status,
    dates and supersede reason, and per breached condition its claim,
    severity, when it broke, after how many trips and the monitor's own
    line. No headline, body or stance: the build sees the breaks, never the
    earlier claims (render_prior_thesis)."""
    rows = conn.execute(
        """select id::text, version, status, created_at, superseded_at, supersede_reason,
                  (select count(*) from thesis_event e where e.thesis_id = t.id and e.kind = 'trip') as trips
           from thesis t where subject_id = %s and portfolio_id is not distinct from %s
           order by version desc limit %s""", (subject_id, portfolio_id, PRIOR_VERSIONS)).fetchall()
    out = []
    for r in rows:
        breaks = conn.execute(
            """select e.predicate_id, e.created_at, e.detail, p.claim, p.severity, p.trip_count
               from thesis_event e left join thesis_predicate p on p.thesis_id = e.thesis_id and p.predicate_id = e.predicate_id
               where e.thesis_id = %s and e.kind = 'breach' order by e.created_at limit %s""",
            (r["id"], PRIOR_BREAKS_PER_VERSION)).fetchall()
        items = []
        for b in breaks:
            d = b["detail"] or {}
            if isinstance(d, str):
                d = json.loads(d or "{}")
            items.append({"predicate_id": b["predicate_id"], "claim": b.get("claim") or d.get("claim"),
                          "severity": b.get("severity"), "at": _iso_of(b["created_at"]), "trips": b.get("trip_count"),
                          "how_met": (d.get("how_met") or "")[:240] or None})
        out.append({"version": r["version"], "status": r["status"], "created_at": _iso_of(r["created_at"]),
                    "superseded_at": _iso_of(r["superseded_at"]), "supersede_reason": r["supersede_reason"],
                    "trips": int(r["trips"] or 0), "breaks": items})
    return out


def _iso_of(v):
    return v.isoformat() if hasattr(v, "isoformat") else v


def _equity_market_facts(ticker: str, ctx: dict, failures: list) -> dict:
    """The equity block from section 4, straight out of yfinance and FMP."""
    facts: dict = {}
    info = yf_info(ticker)
    src = f"yfinance .info for {ticker}"
    as_of = _iso()
    if not info:
        failures.append({"source": "yfinance info", "error": f"no info block returned for {ticker}"})

    simple = [
        ("company_name", info.get("longName") or info.get("shortName"), "company name"),
        ("sector", info.get("sector"), "sector"),
        ("industry", info.get("industry"), "industry"),
        ("market_cap", _num(info.get("marketCap")), "market cap"),
        ("revenue_growth_yoy", _num(info.get("revenueGrowth")), "revenueGrowth"),
        ("gross_margin", _num(info.get("grossMargins")), "grossMargins"),
        ("ebitda_margin", _num(info.get("ebitdaMargins")), "ebitdaMargins"),
        ("debt_to_equity", _num(info.get("debtToEquity")), "debtToEquity, reported as a percent"),
        ("current_ratio", _num(info.get("currentRatio")), "currentRatio"),
        ("ps_ratio", _num(info.get("priceToSalesTrailing12Months")), "priceToSalesTrailing12Months"),
        ("peg_ratio", _num(info.get("pegRatio")) or _num(info.get("trailingPegRatio")), "pegRatio"),
        ("forward_pe", _num(info.get("forwardPE")), "forwardPE"),
        ("trailing_pe", _num(info.get("trailingPE")), "trailingPE"),
        ("target_mean_price", _num(info.get("targetMeanPrice")), "targetMeanPrice"),
        ("target_low_price", _num(info.get("targetLowPrice")), "targetLowPrice"),
        ("target_high_price", _num(info.get("targetHighPrice")), "targetHighPrice"),
        ("recommendation_mean", _num(info.get("recommendationMean")), "recommendationMean"),
        ("recommendation_key", info.get("recommendationKey"), "recommendationKey"),
        ("analyst_count", _num(info.get("numberOfAnalystOpinions")), "numberOfAnalystOpinions"),
        ("short_pct_float", _num(info.get("shortPercentOfFloat")), "shortPercentOfFloat"),
        ("short_ratio", _num(info.get("shortRatio")), "shortRatio"),
        ("date_short_interest", info.get("dateShortInterest"), "dateShortInterest"),
        ("beta", _num(info.get("beta")), "beta"),
        ("free_cashflow", _num(info.get("freeCashflow")), "freeCashflow"),
    ]
    for name, value, field in simple:
        facts[name] = _fact(value, f"{src} ['{field}']", as_of,
                            reason=f"yfinance did not carry '{field}' for {ticker}")

    hist = yf_history(ticker, period="1y", interval="1d")
    if hist is not None and len(hist):
        try:
            closes = [float(x) for x in hist["Close"].tolist()]
            low = float(hist["Low"].min())
            high = float(hist["High"].max())
            hsrc = f"yfinance {ticker} 1 year daily history"
            facts["price_52w_low"] = _fact(low, hsrc, as_of)
            facts["price_52w_high"] = _fact(high, hsrc, as_of)
            facts["pct_above_52w_low"] = _fact((closes[-1] - low) / low * 100.0 if low else None, hsrc, as_of,
                                               reason="the 52 week low read as zero")
            facts["pct_below_52w_high"] = _fact((high - closes[-1]) / high * 100.0 if high else None, hsrc, as_of,
                                                reason="the 52 week high read as zero")
            facts["rsi_14"] = _fact(_rsi(closes), f"RSI(14) over {hsrc}", as_of,
                                    reason="fewer than 16 closes available")
        except Exception as exc:
            failures.append({"source": "yfinance history", "error": f"{type(exc).__name__}: {exc}"})
    else:
        for field in ("price_52w_low", "price_52w_high", "pct_above_52w_low", "pct_below_52w_high", "rsi_14"):
            facts[field] = _fact(None, f"yfinance {ticker} daily history",
                                 reason=f"yfinance returned no daily history for {ticker}")
        failures.append({"source": "yfinance history", "error": f"no daily history for {ticker}"})

    weekly = yf_history(ticker, period="max", interval="1wk")
    if weekly is not None and len(weekly) >= 200:
        closes = [float(x) for x in weekly["Close"].tolist()]
        ma = sum(closes[-200:]) / 200.0
        wsrc = f"yfinance {ticker} weekly closes"
        facts["ma_200_week"] = _fact(ma, wsrc, as_of)
        facts["above_200w_ma"] = _fact(closes[-1] > ma, wsrc, as_of)
        facts["weeks_listed"] = _fact(len(weekly), wsrc, as_of)
    else:
        have = 0 if weekly is None else len(weekly)
        facts["ma_200_week"] = _fact(None, f"yfinance {ticker} weekly closes",
                                     reason=f"needs 200 weekly closes, has {have}")
        facts["above_200w_ma"] = _fact(None, f"yfinance {ticker} weekly closes",
                                       reason=f"needs 200 weekly closes, has {have}")
        facts["weeks_listed"] = _fact(have or None, f"yfinance {ticker} weekly closes",
                                      reason="no weekly history returned")

    try:
        vh = _valuation_history(ticker, _num(info.get("priceToSalesTrailing12Months")),
                                _num(info.get("trailingPE")))
    except Exception as exc:
        vh = None
        failures.append({"source": "FMP valuation history", "error": f"{type(exc).__name__}: {exc}"})
    facts["valuation_history"] = _fact(vh, "Financial Modeling Prep annual ratios", as_of,
                                       reason="FMP returned no usable annual ratio series")

    days, note = m_event_days_to_earnings(ticker, {}, ctx)
    facts["days_to_next_earnings"] = _fact(days, note if days is not None else "yfinance calendar",
                                           as_of, reason=note)
    return facts


CMC_MAX_TAGS = 8


def _cmc_block(ctx: dict, failures: list) -> Optional[dict]:
    """CoinMarketCap's profile, nightly quote and regime, read from the
    tables the core keeps (no network), each field sourced to
    coinmarketcap.com/currencies/{slug}. Only fields with a value are kept,
    so the block stays small; None when the coin has no match."""
    from . import cmc as _cmc
    try:
        conn = _book.current().conn
        match = _cmc.match_for_ctx(conn, ctx)
    except Exception as exc:
        failures.append({"source": "CoinMarketCap tables", "error": f"{type(exc).__name__}: {exc}"})
        return None
    if match is None:
        return None
    src = _cmc.source_of(match.get("slug"))
    sr = f"{src} ({_cmc.SELF_REPORTED})"
    out: dict = {}

    def put(key, value, source, as_of=None):
        if value is None or value == "" or value == []:
            return
        out[key] = _fact(value, source, as_of)

    prof = _cmc.profile(conn, match["cmc_id"])
    q = _cmc.latest_quote(conn, match["cmc_id"])
    if prof:
        at = prof.get("fetched_at")
        tags = [t.get("name") or t.get("slug") for t in prof.get("tags") or [] if (t.get("group") or "").upper() != "OTHERS"]
        put("tags", ", ".join(tags[:CMC_MAX_TAGS]) or None, sr, at)
        put("description", prof.get("description"), sr, at)
        put("category", prof.get("category"), src, at)
        put("links", "; ".join(f"{ln['label']} {ln['url']}" for ln in prof.get("links") or [] if ln["kind"] in
                               ("website", "technical_doc", "source_code", "explorer")) or None, src, at)
        put("contracts", "; ".join(f"{c['chain']} {c['address']}" for c in prof.get("contracts") or []) or None, src, at)
        put("date_added", prof.get("date_added"), src, at)
        put("date_launched", prof.get("date_launched"), sr, at)
        put("notice", prof.get("notice"), src, at)
        put("self_reported_circulating_supply", prof.get("self_reported_circulating_supply"), sr, at)
        put("self_reported_market_cap", prof.get("self_reported_market_cap"), sr, at)
        put("infinite_supply", prof.get("infinite_supply"), src, at)
    if q:
        at = q.get("fetched_at")
        qs = f"{src} (nightly quote {q['day']})"
        put("quote_day", q["day"], qs, at)
        for key in ("cmc_rank", "market_cap", "fully_diluted_market_cap", "market_cap_dominance", "circulating_supply",
                    "total_supply", "percent_change_7d", "percent_change_30d", "percent_change_90d",
                    "volume_24h", "volume_7d", "volume_30d", "tvl_ratio"):
            put(key, q.get(key), qs, at)
        if q.get("max_supply") and q.get("max_supply") != q.get("total_supply"):
            put("max_supply", q["max_supply"], qs, at)
        cex, dex = q.get("cex_volume_24h"), q.get("dex_volume_24h")
        if cex is not None and dex is not None and (cex + dex) > 0:
            put("dex_share_of_volume_pct", dex / (cex + dex) * 100.0, f"{qs}, DEX over CEX plus DEX 24h volume", at)
        put("supply_note", q.get("supply_note"), qs, at)
        est = f"{src} ({_cmc.CMC_ESTIMATE}, {q['day']})"
        put("unlocked_circulating_supply", q.get("unlocked_circulating_supply"), est, at)
        total = q.get("total_supply") or q.get("max_supply")
        if q.get("unlocked_circulating_supply") and total:
            put("unlocked_pct", q["unlocked_circulating_supply"] / total * 100.0, est, at)
        put("history_days", _cmc.history_days(conn, match["cmc_id"]), f"{src} (daily quotes the core holds)", at)
    reg = _cmc.regime(conn)
    if reg:
        at = reg.get("fetched_at")
        put("fear_greed", reg.get("fear_greed"), f"{_cmc.CMC_FNG} ({reg['day']})", at)
        put("fear_greed_label", reg.get("fear_greed_label"), f"{_cmc.CMC_FNG} ({reg['day']})", at)
        for key in ("btc_dominance", "eth_dominance", "stablecoin_market_cap", "defi_market_cap"):
            put(key, reg.get(key), f"{_cmc.REGIME_SOURCE} ({reg['day']})", at)
    if not out:
        return None
    return out


def _cg_block(coin: Optional[dict], coin_id: str, as_of: Optional[str]) -> Optional[dict]:
    """The CoinMarketCap block's profile and quote fields, from the CoinGecko
    coin record the pack already read (no extra call), for when the
    CoinMarketCap tables hold nothing: CoinMarketCap is off here. Same keys,
    each sourced to coingecko.com; only fields with a value are kept."""
    if not coin:
        return None
    md = coin.get("market_data") or {}
    links = coin.get("links") or {}
    src = f"https://www.coingecko.com/en/coins/{coin_id}"
    out: dict = {}

    def put(key, value, field):
        if value is None or value == "" or value == []:
            return
        out[key] = _fact(value, f"{src} ({field})", as_of)

    put("tags", ", ".join([c for c in coin.get("categories") or [] if c][:CMC_MAX_TAGS]) or None, "categories")
    put("description", ((coin.get("description") or {}).get("en") or "").strip() or None, "description.en")
    found = [("website", u) for u in links.get("homepage") or [] if u]
    found += [("technical_doc", links.get("whitepaper"))] if links.get("whitepaper") else []
    found += [("source_code", u) for u in (links.get("repos_url") or {}).get("github") or [] if u]
    found += [("explorer", u) for u in links.get("blockchain_site") or [] if u]
    put("links", "; ".join(f"{k} {u}" for k, u in found) or None, "links")
    put("contracts", "; ".join(f"{c} {a}" for c, a in (coin.get("platforms") or {}).items() if c and a) or None, "platforms")
    put("date_launched", coin.get("genesis_date"), "genesis_date")
    put("market_cap_rank", _num(coin.get("market_cap_rank")), "market_cap_rank")
    put("market_cap", _num((md.get("market_cap") or {}).get("usd")), "market_cap.usd")
    put("fully_diluted_market_cap", _num((md.get("fully_diluted_valuation") or {}).get("usd")), "fully_diluted_valuation.usd")
    put("circulating_supply", _num(md.get("circulating_supply")), "circulating_supply")
    put("total_supply", _num(md.get("total_supply")), "total_supply")
    if md.get("max_supply") and md.get("max_supply") != md.get("total_supply"):
        put("max_supply", _num(md.get("max_supply")), "max_supply")
    put("percent_change_7d", _num(md.get("price_change_percentage_7d")), "price_change_percentage_7d")
    put("percent_change_30d", _num(md.get("price_change_percentage_30d")), "price_change_percentage_30d")
    put("volume_24h", _num((md.get("total_volume") or {}).get("usd")), "total_volume.usd")
    return out or None


def _cmc_fallbacks(facts: dict, block: Optional[dict]) -> None:
    """CoinMarketCap second, behind CoinGecko: the supply ratio, the
    overhang and the volume when CoinGecko left them empty."""
    if not block:
        return

    def empty(key):
        node = facts.get(key)
        return not isinstance(node, dict) or node.get("value") is None

    def val(key):
        node = block.get(key) or {}
        return node.get("value"), node.get("source"), node.get("as_of")

    for key in ("circulating_supply", "total_supply", "volume_24h"):
        v, src, at = val(key)
        if empty(key) and v is not None:
            facts[key] = _fact(v, f"{src}, CoinGecko had none", at)
    circ, src, at = val("circulating_supply")
    total = (block.get("total_supply") or block.get("max_supply") or {}).get("value")
    if empty("circulating_pct") and circ and total:
        pct = circ / total * 100.0
        facts["circulating_pct"] = _fact(pct, f"{src} (circulating over total supply), CoinGecko had none", at)
        if empty("unlock_overhang_pct"):
            facts["unlock_overhang_pct"] = _fact(100.0 - pct, f"{src} (share of total supply still locked), CoinGecko had none", at)


def _crypto_market_facts(ticker: str, ctx: dict, failures: list) -> dict:
    """The crypto block from section 4: CoinGecko plus DefiLlama plus regime."""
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
                      "reddit_subscribers", "reddit_active_48h", "reddit_posts_48h",
                      "telegram_users", "dev_commits_4w", "dev_prs_merged_total",
                      "dev_issue_close_ratio", "dev_stars", "dev_forks"):
            facts[field] = _fact(None, "CoinGecko", reason=cg_err or f"{ticker} has no coingecko_id in asset_meta")
    else:
        md = coin.get("market_data") or {}
        com = coin.get("community_data") or {}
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
            ("reddit_subscribers", _num(com.get("reddit_subscribers")), "community_data.reddit_subscribers"),
            ("reddit_active_48h", _num(com.get("reddit_accounts_active_48h")), "community_data.reddit_accounts_active_48h"),
            ("reddit_posts_48h", _num(com.get("reddit_average_posts_48h")), "community_data.reddit_average_posts_48h"),
            ("telegram_users", _num(com.get("telegram_channel_user_count")), "community_data.telegram_channel_user_count"),
            ("dev_commits_4w", _num(dev.get("commit_count_4_weeks")), "developer_data.commit_count_4_weeks"),
            ("dev_prs_merged_total", _num(dev.get("pull_requests_merged")), "developer_data.pull_requests_merged"),
            ("dev_stars", _num(dev.get("stars")), "developer_data.stars"),
            ("dev_forks", _num(dev.get("forks")), "developer_data.forks"),
        ]
        for name, value, field in pairs:
            facts[name] = _fact(value, f"{src} ({field})", cg_as_of,
                                reason=f"CoinGecko reports no {field} for {coin_id}")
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
    block = _cmc_block(ctx, failures) or _cg_block(coin, coin_id or "", cg_as_of)
    _cmc_fallbacks(facts, block)
    if block:
        facts["cmc"] = block
    return facts


def _fx_market_facts(ticker: str, ctx: dict, failures: list) -> dict:
    """An FX position has no fundamentals, only a rate. Say that plainly rather
    than filling the block with nulls that look like fetch failures."""
    facts: dict = {}
    as_of = _iso()
    rate, note = m_price_spot(ticker, {}, ctx)
    facts["usd_per_unit"] = _fact(rate, note, as_of, reason=note)
    facts["units_per_usd"] = _fact(1.0 / rate if rate else None, note, as_of,
                                   reason="no rate, so the inverse is undefined")
    facts["coverage_note"] = _fact(
        "FX positions carry no fundamentals, no supply data and no news sentiment feed in this "
        "system. Only price and cost basis metrics apply.",
        "app/services/thesis_facts.py", as_of)
    return facts


def _theme_market_facts(subject_id: Optional[str], failures: list) -> dict:
    """A theme's market block: its name, status, categories, the basket
    against its benchmark (BTC for a crypto theme, SPY for a stock theme),
    breadth, volume, the leader and every member's numbers, from the tables
    the core's theme scan keeps. No network."""
    from ..themes import metrics as tm
    as_of = _iso()
    src = "themes, theme_members, theme_member_daily"
    try:
        conn = _book.current().conn
        theme = tm.theme_by_subject(conn, subject_id) if subject_id else None
    except Exception as exc:
        failures.append({"source": "themes", "error": f"{type(exc).__name__}: {exc}"})
        theme = None
    if not theme:
        failures.append({"source": "themes", "error": f"no theme row for subject {subject_id}"})
        return {"coverage_note": _fact(None, src, as_of, reason="no theme row for this subject")}
    sm = tm.summary(conn, theme)
    draft = theme.get("draft") or {}
    leader = next((m for m in sm["members"] if m["coingecko_id"] == sm["leader"]), None)
    stocks = sm.get("market") == "stocks"
    k = "spy" if stocks else "btc"
    out = {
        "theme_name": _fact(theme["name"], "themes.name", as_of),
        "theme_market": _fact(sm.get("market") or "crypto", "themes.market (crypto or stocks)", as_of),
        "theme_status": _fact(theme["status"], "themes.status", as_of),
        "theme_source": _fact(theme["source"], "themes.source (category, cluster or operator)", as_of),
        "categories": _fact(list(theme.get("category_ids") or []),
                            "themes.category_ids (the yardstick ETF)" if stocks else "themes.category_ids (CoinGecko)", as_of),
        "search_terms": _fact(list(theme.get("search_terms") or []), "themes.search_terms", as_of),
        "benchmark": _fact(sm.get("benchmark") or theme.get("benchmark") or "BTC", "themes.benchmark", as_of),
        "draft_claim": _fact(draft.get("claim"), "themes.draft (the theme_draft call)", as_of,
                             reason="no draft was written for this theme"),
        f"basket_rel_{k}_30d": _fact(sm[f"basket_rel_{k}_30d"], src, as_of, reason="not enough daily history"),
        f"basket_rel_{k}_7d": _fact(sm[f"basket_rel_{k}_7d"], src, as_of, reason="not enough daily history"),
        "breadth_30d": _fact(sm["breadth_30d"], src, as_of, reason="not enough daily history"),
        "volume_ratio_7v30": _fact(sm["volume_ratio_7v30"], src, as_of, reason="not enough daily history"),
        "leader": _fact(leader, src, as_of, reason="the theme has no leader"),
        "members": _fact(sm["members"], src, as_of, reason="the theme has no members"),
        "detector_evidence": _fact(theme.get("evidence") or None, "themes.evidence (the detector's numbers)", as_of,
                                   reason="operator named theme, no detector evidence"),
    }
    if stocks:
        out["etf"] = _fact(sm.get("etf"), "themes.category_ids", as_of, reason="an operator theme names no ETF")
        out["etf_rel_spy_30d"] = _fact(sm.get("etf_rel_spy_30d"), src + " (Yahoo daily closes)", as_of,
                                       reason="no 30 days of the ETF's closes yet")
    return out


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
    theme = asset_type == "theme"
    # A theme is found by its subject id: its label is its name, which a coin
    # could share.
    key = asset_meta.get("subject_id") if theme and asset_meta.get("subject_id") else ticker
    ctx = build_ctx(portfolio_id, key, asset_type)
    failures: list = []
    sources_used: list = []

    if theme:
        # A theme is held by no one: no position, no log.
        position, log_rows = {}, []
    else:
        position, log_rows, _ = _position_facts(portfolio_id, ticker, asset_meta)
        sources_used.append("postgres (position_log, position_note, subjects.meta)")

    if theme:
        market = _theme_market_facts(asset_meta.get("subject_id"), failures)
        sources_used += ["theme_member_daily, category_snapshots, market_daily (the core's theme scan)"]
    elif asset_type == "stock":
        market = _equity_market_facts(ticker, ctx, failures)
        if not yfinance_enabled():
            failures.append({"source": "yfinance fundamentals", "error": YFINANCE_REASON})
        sources_used += ["Yahoo chart", "Financial Modeling Prep"] + (["yfinance"] if yfinance_enabled() else [])
    elif asset_type == "crypto":
        market = _crypto_market_facts(ticker, ctx, failures)
        sources_used += ["CoinGecko", "DefiLlama", "alternative.me"]
    elif asset_type in ("fx", "cash"):
        market = _fx_market_facts(ticker, ctx, failures)
        sources_used += ["price_history (Frankfurter, Yahoo or open.er-api.com FX)"]
    else:
        market = {"coverage_note": _fact(
            None, "app/services/thesis_facts.py",
            reason=f"asset type '{asset_type}' has no market block implemented")}

    # Every metric legal for this asset type, evaluated once so the compile pass
    # sees the same numbers the monitor will later read.
    metrics: dict = {}
    theme_market = None
    if theme:
        cell = (market or {}).get("theme_market")
        theme_market = cell.get("value") if isinstance(cell, dict) else None
    for name in metrics_for_asset(asset_type, theme_market):
        result = evaluate_metric(name, ticker, {}, ctx)
        metrics[name] = result
        if not result["ok"] and result["error"]:
            log.debug("metric %s unavailable for %s: %s", name, ticker, result["error"])

    portfolio_name = None
    try:
        psvc = _book.current()
        for row in psvc.list_portfolios():
            if row["id"] == portfolio_id:
                portfolio_name = row["name"]
                break
    except Exception as exc:
        log.warning("portfolio lookup failed: %r", exc)

    # Which coin the numbers actually describe. A ticker is not an identity, and
    # storing only the id made a wrong one invisible: PUMP pointed at a rank
    # 5168 token worth $77k while the news was about Pump.fun at rank 70, and
    # nothing in the pack could show the mismatch.
    coin_identity = None
    if asset_type == "crypto" and asset_meta.get("coingecko_id"):
        try:
            from .identity import check_identity
            coin_identity = check_identity(ticker, asset_meta["coingecko_id"])
            if not coin_identity.get("ok"):
                better = coin_identity.get("better") or {}
                msg = (f"{ticker} is mapped to CoinGecko id "
                       f"{asset_meta['coingecko_id']!r} ({coin_identity.get('name')}, rank "
                       f"{coin_identity.get('rank')}), but {better.get('id')!r} "
                       f"({better.get('name')}, rank {better.get('rank')}) shares the exact "
                       "symbol and is far larger. Every figure below may describe the wrong asset.")
                log.warning(msg)
                failures.append({"source": "coin identity", "error": msg})
        except Exception as exc:
            log.warning("coin identity check failed for %s: %r", ticker, exc)

    # Peers are equity only and cost one cheap model call plus a few quotes, all
    # cached for a week. Without it there is no way to say whether a multiple is
    # high or low, which is most of what a valuation argument is.
    peers_block = None
    if asset_type == "stock":
        try:
            def _mv(field: str):
                cell = (market or {}).get(field)
                return cell.get("value") if isinstance(cell, dict) else cell

            peers_block = peer_valuation(ticker, _mv("company_name"),
                                         _mv("industry") or _mv("sector"))
            if peers_block.get("reason"):
                failures.append({"source": "peer valuation", "error": peers_block["reason"]})
        except Exception as exc:
            log.warning("peer valuation failed for %s: %r", ticker, exc)
            failures.append({"source": "peer valuation", "error": f"{type(exc).__name__}: {exc}"})

    pack: dict = {
        "schema_version": 1,
        "generated_at": _iso(),
        "portfolio_id": portfolio_id,
        "portfolio_name": portfolio_name,
        "ticker": ticker,
        "subject_id": asset_meta.get("subject_id"),
        "asset_type": asset_type,
        "theme_market": theme_market,
        "coingecko_id": asset_meta.get("coingecko_id"),
        "coin_identity": coin_identity,
        "peer_valuation": peers_block,
        "position": position,
        "position_log": log_rows,
        "market": market,
        "metrics": metrics,
        "prior_thesis": _prior_thesis(portfolio_id, key),
        "sources_used": sources_used,
        "failures": failures,
    }

    missing: list = []
    _collect_missing(pack["position"], "position", missing)
    _collect_missing(pack["market"], "market", missing)
    for name, result in metrics.items():
        if not result["ok"]:
            missing.append({"field": f"metrics.{name}", "reason": plain_reason(result["error"]), "detail": result["error"]})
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


# ---------------------------------------------------------------------------
# The news corpus
# ---------------------------------------------------------------------------



# The package is one module split by concern; its private helpers are shared
# between the parts, so every name is exported to the sibling modules.
__all__ = [n for n in dir() if not n.startswith("__")]
