"""The book review: weigh_book, gather_position with the 36 hour pack
reuse rule, one ranking call through the policy's compile task, review_book.
Reviews are filed in the Postgres book_reviews table.

One pass over every position in a portfolio that ranks them by the upside it
believes is left, then reads that ranking against how much money each line
already has. The question a per position thesis cannot answer: given everything
you hold, where does the next dollar belong, and what is oversized relative to
its case.

Three things make this cheap and comparable, all of them from section 17:

1. **One ranking call, not one per position.** Twelve independent judgements are
   not comparable, because a model scoring items in isolation cannot know it
   called the last one a 7. A single call is forced into a genuinely relative
   ordering, and it costs about a thirtieth of the alternative.

2. **The stored moon targets never enter a prompt.** Measured on the live book,
   5 of 12 have already been passed, so ranking by distance to target would put
   the most successful positions last. The model derives its own target and has
   to name the basis. The holder's prose thesis and invalidation are excluded
   the same way, so generation stays blind.

3. **Cash and FX are excluded from the upside ranking and included in the weight
   denominator.** Naira has no upside to rank, but 29% of a book in naira is an
   allocation decision and the summary has to say so.

Work already done is reused rather than repeated. A position with an active
thesis brings its stance, conviction, headline and live condition states with
it, and its stored fact pack supplies the market numbers, so no model time is
spent re-researching it. Only a position with no thesis, or one whose pack has
gone stale, pays for a fresh fact pack, and those are built in parallel through
a ThreadPoolExecutor capped at 4, exactly as resume-helper does.

Every FIGURE the ranking cites is computed here, in code, so the mechanical part
of a review is identical on every run. Every JUDGEMENT is the model's, and the
first version of this file got that split wrong in a way worth recording.

**The starvation bug, measured 7 August 2026.** The first shipped review copied
the analyst mean to the cent on seven of eight stocks and returned a rank that
was the upside column sorted downward. The cause was not the prompt, it was the
payload. build_signals handed the model 75 fields for NVDA of which six were
analyst consensus plus a full valuation history, against zero technicals and no
news text at all. Consensus was the only well lit path, so the model walked down
it. Roughly half the metric registry never reached the prompt: value.ath,
value.market_cap, value.fdv, value.fdv_to_mcap, revenue.fees_30d, revenue.fees_1y,
value.mcap_to_fees, consensus.target_median, consensus.target_trend_90d,
consensus.net_upgrades_90d, tech.rsi_14, tech.above_200w_ma, price.pct_from_52w_low,
chain.tvl, the whole supply and dev families, and regime.fear_greed.

So this file now supplies, per position:

  * **every metric legal for the asset type**, grouped by family so that no one
    family is the only thing on the page, each carrying its source, and each one
    that failed to resolve shown as explicitly unavailable with its reason rather
    than quietly dropped,
  * **the news corpus**, headlines with dates and sources, which is already built
    and free and which the model had literally never seen,
  * **the SEC filing summary** for equities, same,
  * **a Gemini grounded research brief** per position, run in parallel and failing
    soft, so a 429 or a 503 costs the brief and not the review.

And it verifies rather than dictates: _independence_audit measures whether the
answer was a judgement or a transcription, and validate_ranking now REJECTS a
plain upside sort or a book of targets equal to the consensus mean, naming the
offending tickers back to the model on the retry.

This module reads thesis_store, thesis_facts and thesis_engine and never edits
them. The only table it writes is its own, book_reviews (core migration 0014).
"""
import json
import logging
import os
import contextvars
import threading
import time
from concurrent.futures import ThreadPoolExecutor, as_completed
from contextlib import contextmanager
from datetime import datetime, timezone
from pathlib import Path
from typing import Any, Callable, Optional

from . import engine
from . import grounding as _grounding
from . import store
from ..facts import book as _book
from ..facts import pack as facts
from ..facts.corpus import build_corpus as _build_corpus

log = logging.getLogger("portfolio.book_review")


# Cash and currency have no upside to rank. They still count in the weights.
CASH_TYPES = ("fx", "cash")

# A stored fact pack is reused when it is younger than this. Analyst targets and
# supply figures move slowly, so a pack from this morning is the same evidence a
# fresh one would produce, and rebuilding it would cost 8 seconds for nothing.
# Past the window the pack is rebuilt, while the thesis prose is still reused:
# stale analyst numbers would poison a derived target.
PACK_MAX_AGE_HOURS = 36

# Same cap as the resume-helper specialists. Each pack is mostly network wait.
FACT_WORKERS = 4

# Section 17: "the top two lines here are 55% of the book". Over this, the
# concentration note is not a footnote, it leads.
CONCENTRATION_ALARM_PCT = 50.0

VALID_VERDICT = ("add", "hold", "trim")
VALID_TARGET_KIND = ("analyst_backed", "inferred")

# How far the model's own upside arithmetic may sit from the figure computed
# here before it is worth logging. The computed one always wins.
UPSIDE_DRIFT_TOLERANCE_PCT = 5.0

# On deepseek-reasoner the budget covers the chain of thought as well as the
# answer, and ordering eleven positions against each other is a lot of thinking
# before a character is written. At 16000 both attempts came back empty having
# spent the whole allowance reasoning, which is the same failure the thesis
# compile hit at 8000. This matches what that call settled on.
RANK_MAX_TOKENS = 24000

# Headlines per position. The corpus routinely returns 60 to 150 items and most
# of them are the same wire story rewritten; the newest slice carries whatever
# signal there is, and eleven positions times a hundred headlines would be the
# whole prompt. Deduplication has already happened in build_corpus.
MAX_HEADLINES = 14

# A headline is a headline. Anything past this is a subheading and pays tokens.
MAX_HEADLINE_CHARS = 150

# The grounded brief runs about 4500 characters. Eleven of those is 50k characters
# of prompt on its own, which is affordable, but a runaway one is not, so it is
# clipped rather than trusted.
MAX_RESEARCH_CHARS = 5000

# Grounded research calls are mostly network wait, same as a fact pack, so the
# same cap the resume-helper specialists use. Twelve sequential grounded calls at
# roughly 60 seconds each would be 13 minutes; four at a time is about three.
RESEARCH_WORKERS = 4

# A grounded call searches, reads and then writes, so it is slow by design.
# The ranking runs on deepseek-chat, not the configured deepseek-reasoner.
# On a reasoner the max_tokens budget covers the chain of thought as well as the
# answer, and this call has a 42k token prompt and has to write twelve fully
# populated JSON objects. Measured on the same prompt: chat returned all twelve
# in 20 seconds using 3,177 completion tokens, while the reasoner spent all
# 24,000 thinking and returned an empty string after 199 seconds. Once, it
# truncated mid-object at position five, which is worse than failing outright.
# Trimming the prompt from 42k to 33k tokens did not rescue it: the reasoning
# still consumed 22,000 of the 24,000 token budget and the JSON was cut off
# mid-string. Raising the cap would leave the call a token from the 64k context
# ceiling, which is not a design.
#
# chat does transcribe the analyst mean more readily than the reasoner did, so
# the independence gate below carries the weight instead: it rejects and re-asks
# until the ordering is a judgement, which is a cheap loop at 20 seconds a turn
# and was impossible at 200.
# The rank model is the policy's compile task (thesis/llm.py), not a fixed name.

# One cold pass, then warmer retries. At temperature 0 a rejected answer would
# be reproduced identically, so a retry has to move.
RANK_TEMPERATURES = (0.0, 0.4, 0.7)

RESEARCH_TIMEOUT_SECONDS = 180
# A rate limited grounding call is worth waiting out, but not past the point
# where the whole review stalls behind one position.
RESEARCH_RETRY_CAP_SECONDS = 45
# How long to stop asking after the grounding allowance turns out to be spent.
# The free daily grant resets on a Pacific midnight, so this is deliberately
# long enough to cover the rest of a review and short enough to recover by hand.
GROUNDING_COOLDOWN_SECONDS = 900

# How the metric families are labelled and ordered in the digest. Every family
# legal for the asset type is printed, including one whose every metric failed,
# because "we looked and could not see" is information and a silently absent
# block is not. The order runs from what the thing is worth, through what it
# earns, to what people are saying about it, and consensus is deliberately NOT
# first: the previous version put the analyst block at the top under the heading
# "the real anchor" and got transcription for its trouble.
FAMILY_LABELS: dict[str, str] = {
    "price": "price, and where it sits in its own range",
    "tech": "technicals",
    "value": "valuation anchors",
    "val": "valuation against its own history",
    "fund": "the business, fundamentals",
    "revenue": "what it actually earns",
    "supply": "supply and dilution",
    "chain": "on chain traction",
    "dev": "is anyone still building it",
    "flow": "flow and volatility",
    "positioning": "positioning and crowding",
    "consensus": "analyst consensus, an input and not an answer",
    "event": "events and filings",
    "social": "social following",
    "regime": "market regime",
    "category": "its category, against the rest of the market",
    "sentiment": "news sentiment, relevance weighted, roughly minus 1 to 1",
}

# Anything the registry grows that this file has not been told how to label still
# gets printed, under its own bare family name, rather than vanishing.
FAMILY_ORDER = tuple(FAMILY_LABELS)

# The table is book_reviews in Postgres, created by core migration
# 0014_thesis_alerts.sql: the worker creates no tables of its own.


# ---------------------------------------------------------------------------
# Small helpers
# ---------------------------------------------------------------------------

def _now() -> datetime:
    return datetime.now(timezone.utc)


def _iso() -> str:
    return _now().strftime("%Y-%m-%dT%H:%M:%SZ")


def _num(value: Any) -> Optional[float]:
    if value is None or isinstance(value, bool):
        return None
    try:
        f = float(value)
    except (TypeError, ValueError):
        return None
    if f != f or f in (float("inf"), float("-inf")):
        return None
    return f


def _round(value: Any, places: int = 2) -> Optional[float]:
    f = _num(value)
    return None if f is None else round(f, places)


def _stage(callback: Optional[Callable[[str, dict], None]], name: str, **detail) -> None:
    """Progress labels for the UI. A broken callback must never take a review
    down, so every exception is swallowed."""
    log.info("book review stage: %s %s", name, detail or "")
    if callback is None:
        return
    try:
        callback(name, detail)
    except Exception as exc:
        log.warning("stage callback failed at %s: %r", name, exc)


def _fv(node: Any) -> Any:
    """The value out of a fact pack node, or None."""
    if isinstance(node, dict):
        return node.get("value")
    return None


def _mkt(pack: dict, key: str) -> Any:
    return _fv((pack.get("market") or {}).get(key))


def _pos(pack: dict, key: str) -> Any:
    return _fv((pack.get("position") or {}).get(key))


def _metric(pack: dict, name: str) -> Optional[float]:
    row = (pack.get("metrics") or {}).get(name)
    if isinstance(row, dict) and row.get("ok"):
        return _num(row.get("value"))
    return None


def _pack_age_hours(pack: dict) -> Optional[float]:
    raw = str(pack.get("generated_at") or "")
    if not raw:
        return None
    try:
        when = datetime.fromisoformat(raw.replace("Z", "+00:00"))
    except ValueError:
        return None
    if when.tzinfo is None:
        when = when.replace(tzinfo=timezone.utc)
    return (_now() - when).total_seconds() / 3600.0


def _pct_gain(from_price: Optional[float], to_price: Optional[float]) -> Optional[float]:
    a, b = _num(from_price), _num(to_price)
    if a is None or b is None or a <= 0:
        return None
    return (b - a) / a * 100.0


# ---------------------------------------------------------------------------
# Storage. One table, owned entirely by this module.
# ---------------------------------------------------------------------------

def save_review(review: dict, run_id: Optional[str] = None) -> str:
    book = review.get("book") or {}
    conn = _book.current().conn
    with conn.transaction():
        row = conn.execute(
            """insert into book_reviews (portfolio_id, run_id, model, positions, ranked, total_value,
                   concentration_top2_pct, payload) values (%s, %s, %s, %s, %s, %s, %s, %s) returning id::text as id""",
            (review.get("portfolio_id"), run_id, (review.get("models") or {}).get("rank"),
             int(book.get("position_count") or 0), len(review.get("ranking") or []),
             _num(book.get("total_value")), _num(book.get("concentration_top2_pct")),
             json.dumps(review, default=str))).fetchone()
    return row["id"]


def latest_review(portfolio_id) -> Optional[dict]:
    """The last review filed for a portfolio."""
    row = _book.current().conn.execute(
        "select id::text as id, payload from book_reviews where portfolio_id = %s order by created_at desc limit 1",
        (portfolio_id,)).fetchone()
    if row is None:
        return None
    payload = row["payload"] if isinstance(row["payload"], dict) else json.loads(row["payload"])
    payload["review_id"] = row["id"]
    return payload


# ---------------------------------------------------------------------------
# Step 1: the book, weighed
# ---------------------------------------------------------------------------

def weigh_book(holdings: list[dict]) -> dict:
    """Weight, weight within asset class, and concentration.

    Cash and FX are in the denominator. That is the whole point: a currency line
    cannot be ranked for upside but it is competing for the same dollars.
    """
    total = sum(_num(h.get("value")) or 0.0 for h in holdings)
    by_class: dict[str, float] = {}
    for h in holdings:
        klass = (h.get("asset_type") or "unknown").lower()
        by_class[klass] = by_class.get(klass, 0.0) + (_num(h.get("value")) or 0.0)

    ordered = sorted(holdings, key=lambda h: -(_num(h.get("value")) or 0.0))
    top2 = ordered[:2]
    top2_value = sum(_num(h.get("value")) or 0.0 for h in top2)
    cash_value = sum(_num(h.get("value")) or 0.0 for h in holdings
                     if (h.get("asset_type") or "").lower() in CASH_TYPES)

    weights = {}
    for h in holdings:
        value = _num(h.get("value")) or 0.0
        klass = (h.get("asset_type") or "unknown").lower()
        class_total = by_class.get(klass) or 0.0
        weights[h["ticker"]] = {
            "value": value,
            "weight_pct": (value / total * 100.0) if total else None,
            "weight_in_class_pct": (value / class_total * 100.0) if class_total else None,
            "asset_class": klass,
        }

    return {
        "total_value": total,
        "position_count": len(holdings),
        "by_class": {k: {"value": v, "weight_pct": (v / total * 100.0) if total else None}
                     for k, v in sorted(by_class.items(), key=lambda kv: -kv[1])},
        "weights": weights,
        "concentration_top2_pct": (top2_value / total * 100.0) if total else None,
        "top2": [h["ticker"] for h in top2],
        "cash_value": cash_value,
        "cash_weight_pct": (cash_value / total * 100.0) if total else None,
    }


# ---------------------------------------------------------------------------
# Step 2: evidence per position, reusing everything already paid for
# ---------------------------------------------------------------------------

def _thesis_summary(row: dict) -> dict:
    """The parts of an existing thesis worth carrying into a ranking.

    The prose body is deliberately left out of the prompt: it is the same
    evidence, restated at length, and it would crowd out the eleven other
    positions. What survives is the conclusion the last pass reached and whether
    its conditions are still holding.
    """
    preds = []
    states = {"holding": 0, "tripping": 0, "breached": 0, "unevaluable": 0}
    try:
        for p in store.get_predicates(row["id"]):
            state = p.get("state") or "unevaluable"
            states[state] = states.get(state, 0) + 1
            preds.append({
                "claim": p.get("claim"),
                "state": state,
                "severity": p.get("severity"),
            })
    except Exception as exc:
        log.warning("could not read predicates for thesis %s: %r", row.get("id"), exc)
    return {
        "thesis_id": row.get("id"),
        "version": row.get("version"),
        "status": row.get("status"),
        "stance": row.get("stance"),
        "conviction": row.get("conviction"),
        "confidence": row.get("confidence"),
        "headline": row.get("headline"),
        "created_at": row.get("created_at"),
        "predicate_states": states,
        "predicates": preds[:10],
    }


def _crypto_ath(coin_id: Optional[str]) -> dict:
    """All time high with its date, so staleness is visible.

    The fact pack carries the percentage below the high but not the high itself
    or when it was set, and section 17 is explicit that a target built off an ATH
    from January 2025 has to show that date.
    """
    out = {"ath_usd": None, "ath_date": None, "source": None}
    if not coin_id:
        return out
    try:
        coin, as_of, err = facts.coingecko_coin(coin_id)
    except Exception as exc:
        log.warning("coingecko ath lookup failed for %s: %r", coin_id, exc)
        return out
    if not coin:
        out["source"] = err
        return out
    md = coin.get("market_data") or {}
    out["ath_usd"] = _num((md.get("ath") or {}).get("usd"))
    out["ath_date"] = str((md.get("ath_date") or {}).get("usd") or "")[:10] or None
    out["source"] = f"CoinGecko {coin_id}, read {as_of}"
    return out


def collect_metrics(ticker: str, asset_type: str, pack: Optional[dict]) -> dict:
    """Every registry metric legal for this asset type, resolved or explained.

    The fact pack already evaluates all of them through facts.evaluate_metric, so
    the normal path is a read. A pack that predates a metric, or a pack that
    failed to build at all, falls through to evaluate_metric here, which is the
    same function on the same context and therefore the same answer.

    A metric that did not resolve is kept in the dict with ok False and the
    reason the source gave. That is the whole point of this function: the version
    of build_signals it replaces dropped anything that failed, so the model could
    not tell a metric that read zero from one nobody had asked.
    """
    stored = (pack or {}).get("metrics") or {}
    out: dict[str, dict] = {}
    for name in facts.metrics_for_asset(asset_type):
        entry = facts.METRIC_REGISTRY.get(name) or {}
        record = stored.get(name)
        if not isinstance(record, dict) or "ok" not in record:
            try:
                record = facts.evaluate_metric(name, ticker, {}, None)
            except Exception as exc:  # evaluate_metric swallows its own, belt and braces
                log.warning("metric %s could not be evaluated for %s: %r", name, ticker, exc)
                record = {"value": None, "ok": False,
                          "error": f"evaluate_metric raised {type(exc).__name__}: {exc}"}
        ok = bool(record.get("ok"))
        out[name] = {
            "value": _num(record.get("value")) if ok else None,
            "unit": record.get("unit") or entry.get("unit"),
            "ok": ok,
            # On success the source note is the resolved one, naming the actual
            # endpoint and often the two readings a percentage came from. On
            # failure it falls back to the registry's generic source, so the
            # reader can still see which provider was asked.
            "source": (record.get("source") if ok else entry.get("source")),
            "as_of": record.get("as_of"),
            "unavailable_reason": None if ok else (record.get("error") or "no reason was given"),
            "description": entry.get("description"),
        }
    return out


def group_by_family(metrics: dict) -> dict[str, dict]:
    """Metrics bucketed on the part of the name before the dot.

    Grouping is not decoration. A flat list of forty names lets the richest
    cluster dominate by weight of numbers, which is exactly how six analyst
    fields beat the rest of the payload. A family is a family whether it holds
    one metric or seven.
    """
    families: dict[str, dict] = {}
    for name, record in metrics.items():
        family = name.split(".", 1)[0]
        families.setdefault(family, {})[name] = record
    ordered = {f: families[f] for f in FAMILY_ORDER if f in families}
    for family in sorted(families):  # anything the registry grew since
        ordered.setdefault(family, families[family])
    return ordered


def _equity_reference(pack: dict, spot: Optional[float]) -> dict:
    """Equity facts the registry does not carry, plus arithmetic on them.

    The registry holds consensus.target_mean but not the low and the high, and
    it holds val.ps_percentile_5y but not the median the percentile came from.
    Those live in the pack's market block, and the model needs them to judge how
    wide a band the analysts themselves are working with.

    The arithmetic is done here because "P/S back to its own five year median" is
    division, and division belongs in code. The conclusion drawn from it does not.
    """
    mean = _num(_mkt(pack, "target_mean_price"))
    low = _num(_mkt(pack, "target_low_price"))
    high = _num(_mkt(pack, "target_high_price"))
    vh = _mkt(pack, "valuation_history") or {}
    ps = vh.get("ps") if isinstance(vh, dict) else None
    pe = vh.get("pe") if isinstance(vh, dict) else None

    reversion = None
    if isinstance(ps, dict):
        cur, med = _num(ps.get("current")), _num(ps.get("median"))
        if cur and med and spot:
            reversion = {
                "ps_now": cur,
                "ps_median_5y": med,
                "cheaper_than_years": ps.get("cheaper_than"),
                "of_years": ps.get("of"),
                "price_at_median_ps": spot * med / cur,
                "upside_at_median_ps_pct": (med / cur - 1.0) * 100.0,
            }

    return {
        "analyst_band": {
            "target_low": low,
            "target_mean": mean,
            "target_high": high,
            "recommendation_key": _mkt(pack, "recommendation_key"),
            "upside_to_mean_pct": _pct_gain(spot, mean),
            "upside_to_low_pct": _pct_gain(spot, low),
            "upside_to_high_pct": _pct_gain(spot, high),
            "band_width_pct_of_mean": (((high - low) / mean * 100.0)
                                       if (low is not None and high is not None and mean) else None),
        },
        "valuation_history": {
            "trailing_pe": _num(_mkt(pack, "trailing_pe")),
            "peg_ratio": _num(_mkt(pack, "peg_ratio")),
            "pe_history": pe if isinstance(pe, dict) else None,
            "reversion": reversion,
        },
        "range": {
            "price_52w_low": _num(_mkt(pack, "price_52w_low")),
            "price_52w_high": _num(_mkt(pack, "price_52w_high")),
            "pct_below_52w_high": _num(_mkt(pack, "pct_below_52w_high")),
        },
        "scale": {
            "market_cap": _num(_mkt(pack, "market_cap")),
            "free_cashflow": _num(_mkt(pack, "free_cashflow")),
            "sector": _mkt(pack, "sector"),
            "industry": _mkt(pack, "industry"),
        },
    }


def _crypto_reference(pack: dict, spot: Optional[float]) -> dict:
    """Crypto facts the registry does not carry, plus arithmetic on them.

    value.ath gives the high but the registry cannot carry the DATE it was set,
    and section 17 is explicit that a target built off a January 2025 high has to
    show that date or it is not a target, it is nostalgia. The reclaim market cap
    is the other half: a coin 87% below its high with 40% of supply circulating
    has to absorb the rest on the way back, and stating what capitalisation that
    implies turns an ATH reclaim from a slogan into a number that can be argued.
    """
    mcap = _num(_mkt(pack, "market_cap"))
    ath = _crypto_ath(pack.get("coingecko_id"))
    return {
        "cycle": {
            "ath_usd": ath["ath_usd"],
            "ath_date": ath["ath_date"],
            "ath_source": ath["source"],
            "upside_to_ath_pct": _pct_gain(spot, ath["ath_usd"]),
            "price_365d_low": _num(_mkt(pack, "price_365d_low")),
            "price_365d_high": _num(_mkt(pack, "price_365d_high")),
            "price_change_30d_pct": _num(_mkt(pack, "price_change_30d_pct")),
            "price_change_60d_pct": _num(_mkt(pack, "price_change_60d_pct")),
        },
        "supply_detail": {
            "circulating_supply": _num(_mkt(pack, "circulating_supply")),
            "total_supply": _num(_mkt(pack, "total_supply")),
            "mcap_at_ath_reclaim": (mcap * (1 + (_pct_gain(spot, ath["ath_usd"]) or 0) / 100.0)
                                    if (mcap and ath["ath_usd"] and spot) else None),
        },
        "crowd": {
            "telegram_users": _num(_mkt(pack, "telegram_users")),
            "volume_24h": _num(_mkt(pack, "volume_24h")),
            "fear_greed_label": _mkt(pack, "fear_greed_label"),
        },
    }


# ---------------------------------------------------------------------------
# News, filings and the grounded brief. None of this reached the model before.
# ---------------------------------------------------------------------------

def _news_block(corpus: Optional[dict]) -> dict:
    """Headlines, the numeric sentiment behind them, and the filing summary.

    build_corpus already assembles this for the thesis pipeline, already
    deduplicates on the normalised headline, and costs nothing. The ranking had
    never seen a word of it, which is why the first review could write "despite a
    minus 77 percent EBITDA margin" and still rank the position fourth: it had
    numbers and no events, so nothing in the payload could tell it WHY a margin
    was where it was.

    Capped at MAX_HEADLINES because eleven positions times a hundred wire stories
    is the entire prompt and the newest slice carries the signal.
    """
    if not isinstance(corpus, dict):
        return {"available": False,
                "reason": "the news corpus was not built for this position",
                "headlines": [], "filings": None, "sentiment": None}

    articles = corpus.get("articles") or []
    headlines = []
    for art in articles[:MAX_HEADLINES]:
        title = str(art.get("title") or "").strip()
        if not title:
            continue
        headlines.append({
            "title": engine.dedash(title[:MAX_HEADLINE_CHARS]),
            "published": str(art.get("published") or "")[:10] or None,
            "source": art.get("source") or art.get("provider"),
            # Alpha Vantage rows carry a per ticker score; the free feeds do not,
            # and a null here means unscored rather than neutral.
            "sentiment": _round(art.get("ticker_sentiment"), 3),
        })

    sentiment = corpus.get("sentiment") or {}
    filings = corpus.get("filings") or {}
    return {
        "available": bool(headlines) or bool(filings.get("available")),
        "headlines": headlines,
        "headline_count_total": len(articles),
        "headlines_shown": len(headlines),
        "sentiment": {
            "available": bool(sentiment.get("available")),
            "news_score_7d": _round(sentiment.get("news_score_7d"), 4),
            "news_score_30d": _round(sentiment.get("news_score_30d"), 4),
            "article_count_7d": sentiment.get("article_count_7d"),
            "article_count_30d": sentiment.get("article_count_30d"),
            "reason": sentiment.get("reason"),
        },
        "filings": {
            "available": bool(filings.get("available")),
            "reason": filings.get("reason"),
            "as_of": filings.get("as_of"),
            "form_8k_7d": filings.get("form_8k_7d"),
            "form_8k_30d": filings.get("form_8k_30d"),
            "form_8k_90d": filings.get("form_8k_90d"),
            "form_4_30d": filings.get("form_4_30d"),
            "form_4_90d": filings.get("form_4_90d"),
            "recent": (filings.get("recent") or [])[:10],
        },
        "sources_used": corpus.get("sources_used") or [],
        "failures": corpus.get("failures") or [],
    }


def _research_prompt(ticker: str, asset_type: str, name: Optional[str],
                     sector: Optional[str]) -> str:
    """The grounding prompt. Facts only, no view, because the view is the model's.

    A research pass that returns a rating hands the ranking its answer, which is
    the same transcription failure in a different coat. This asks for dated,
    sourced events and explicitly forbids a recommendation.
    """
    today = _now().strftime("%Y-%m-%d")
    if asset_type == "crypto":
        what = f"the {name or ticker} token and its network ({ticker})"
        specifics = (
            "1. RECENT MATERIAL NEWS: the 8 to 10 most recent material items from roughly the "
            "last 90 days, each on its own line with the date and the publication. Protocol "
            "upgrades, outages, exploits, exchange listings and delistings, ETF and regulatory "
            "developments, treasury or foundation sales, partnership announcements with real "
            "figures attached.\n"
            "2. SUPPLY AND UNLOCKS: token unlock events in the last 90 days and scheduled in the "
            "next 12 months, with dates and the size of each tranche where it has been published. "
            "Any change to emissions or to the staking schedule.\n"
            "3. WHAT THE MARKET CURRENTLY BELIEVES: the consensus narrative on this token right "
            "now, in one paragraph, and how it has shifted over the last quarter. Note where "
            "opinion is genuinely split.\n"
            "4. UPCOMING CATALYSTS: scheduled and expected events in the next 12 months, with "
            "dates where known. Mainnet releases, unlocks, listings, regulatory decisions."
        )
    else:
        what = f"{name or ticker} ({ticker}{', ' + sector if sector else ''})"
        specifics = (
            "1. RECENT MATERIAL NEWS: the 8 to 10 most recent material items from roughly the "
            "last 90 days, each on its own line with the date and the publication. Earnings and "
            "guidance, product, regulatory, legal, insider and macro items that specifically "
            "affect this company. Give the actual reported figures where a number was reported.\n"
            "2. WHAT THE MARKET CURRENTLY BELIEVES: the consensus narrative on this name right "
            "now, in one paragraph, plus how it has shifted over the last quarter. Note where "
            "opinion is genuinely split.\n"
            "3. ANALYST ACTIONS: named upgrades, downgrades, initiations and price target changes "
            "in roughly the last 90 days, with dates and firms. Report what was published, and do "
            "not average them into a view of your own.\n"
            "4. UPCOMING CATALYSTS: scheduled and expected events in the next 12 months, with "
            "dates where known. Next earnings date, investor days, product launches, court dates, "
            "regulatory decisions, lockup expirations."
        )
    return (
        f"You are a research assistant gathering current, verifiable facts for an analyst who "
        f"will do the judging. Today is {today}.\n\n"
        f"Using web search, report what is CURRENTLY TRUE about {what}. Report only what you can "
        f"source. You are NOT being asked to analyse, rate, value or recommend anything, and you "
        f"must not draw conclusions or express a view.\n\n"
        f"Return under 600 words of plain prose under these four short headers:\n\n"
        f"{specifics}\n\n"
        f"Rules: every claim carries a date. If you cannot source something, omit it rather than "
        f"guessing. Do not include any recommendation, rating, target or judgement of your own. "
        f"Never use an em dash or an en dash."
    )


# Once grounding has been rate limited past its retries, the allowance is spent
# rather than busy, and every remaining position would pay the same 6 seconds of
# backoff to learn the same thing. One position finding out is enough.
_GROUNDING_COOLDOWN_UNTIL = 0.0
_GROUNDING_LOCK = threading.Lock()


def _grounding_paused() -> bool:
    with _GROUNDING_LOCK:
        return time.time() < _GROUNDING_COOLDOWN_UNTIL


def _pause_grounding(seconds: float = GROUNDING_COOLDOWN_SECONDS) -> None:
    global _GROUNDING_COOLDOWN_UNTIL
    with _GROUNDING_LOCK:
        _GROUNDING_COOLDOWN_UNTIL = time.time() + seconds


def _retry_delay_seconds(res) -> Optional[float]:
    """The wait Google asks for on a 429, from Retry-After or RetryInfo.

    Guessing an exponential backoff against a per minute window either waits far
    too long or not long enough, and the response already carries the answer.
    """
    header = res.headers.get("Retry-After")
    if header:
        try:
            return float(header)
        except (TypeError, ValueError):
            pass
    try:
        for detail in (res.json().get("error") or {}).get("details") or []:
            delay = detail.get("retryDelay")
            if delay:
                return float(str(delay).rstrip("s"))
    except (ValueError, AttributeError, TypeError):
        pass
    return None


def research_brief(ticker: str, asset_type: str, name: Optional[str] = None,
                   sector: Optional[str] = None) -> dict:
    """Gemini with search grounding, following leaps_analyzer._gemini_research_brief.

    Native REST so the request body can carry the google_search tool, which the
    SDK surface does not expose. Returns {mode, brief, sources, chars}, where mode
    is one of:

        grounded      a brief came back
        quota         HTTP 429, the grounding allowance on this key is spent
        unavailable   no key, or any other failure

    It MUST fail soft. A 429 is the expected case on a spent key and a 503 is
    Google shedding load, and neither is a reason to lose an entire book review
    that has already paid for twelve fact packs. Every failure returns a mode and
    an empty brief, and the digest then says plainly that no research was
    available for that position so the model can be more cautious about it.
    """
    return grounded_search(_research_prompt(ticker, asset_type, name, sector), label=ticker)


def grounded_search(prompt: str, label: str = "") -> dict:
    """Live research for one position through thesis/grounding.py, behind
    MANDATE_RESEARCH_THESIS_GROUNDING (off by default: the worker's single shot has no
    grounded runner). Off, the position is ranked on its numbers and its news
    corpus, and the digest says no brief was available."""
    out = _grounding.grounded_search(prompt, label)
    brief = out.get("brief") or None
    if brief:
        brief = engine.dedash(brief)[:MAX_RESEARCH_CHARS]
    return {"mode": "grounded" if brief else (out.get("mode") or "unavailable"), "brief": brief,
            "sources": out.get("sources") or [], "chars": len(brief or ""), "model": out.get("model"),
            "reason": out.get("reason")}


def build_signals(holding: dict, pack: Optional[dict], weight: dict,
                  corpus: Optional[dict] = None, research: Optional[dict] = None) -> dict:
    """Everything the ranking is allowed to cite about one position.

    Computed here so two runs on the same evidence produce the same numbers, and
    so no position can be scored against a figure another position did not get.

    Five blocks, and the shape is the fix. The first version of this carried the
    position, a handful of hand picked market numbers and nothing else, and the
    handful happened to be six sevenths analyst consensus, which is what the model
    then transcribed. Now:

      position      what you own and how you came to own it
      metrics       EVERY registry metric legal for this asset type, in families,
                    each with its source, each failure named rather than dropped
      reference     the facts the registry cannot carry (the analyst low and high,
                    the date an all time high was set) plus arithmetic on them
      news          headlines with dates and sources, and the SEC filing summary
      research      the grounded brief, or the reason there is not one

    Nothing is privileged. A family with one metric prints like a family with
    seven, and consensus is one block among fifteen rather than the only lit path.
    """
    ticker = holding["ticker"]
    asset_type = (holding.get("asset_type") or "").lower()
    spot = _num(holding.get("current_price"))
    invested = _num(holding.get("invested")) or 0.0
    value = _num(holding.get("value")) or 0.0

    row: dict = {
        "ticker": ticker,
        "asset_type": asset_type,
        "spot": spot,
        "position": {
            "quantity": _num(holding.get("qty")),
            "avg_cost": _num(holding.get("avg_price")),
            "invested": invested,
            "market_value": value,
            "unrealized_pnl": value - invested,
            "unrealized_pnl_pct": _num(holding.get("pnl_percent")),
            "realized_pnl": _num(holding.get("realized_pnl")),
            "weight_pct": weight.get("weight_pct"),
            "weight_in_class_pct": weight.get("weight_in_class_pct"),
            "pct_from_cost": _pct_gain(_num(holding.get("avg_price")), spot),
        },
        "behaviour": {},
        "market": {},
        "metrics": {},
        "metric_families": {},
        "news": _news_block(corpus),
        "research": research or {"mode": "not attempted", "brief": None, "sources": []},
        # Already computed during the fact pack build, so it costs nothing here.
        # The ranking needs it more than a single thesis does: without knowing
        # what comparable companies trade at, "expensive" is a feeling, and the
        # whole job of this pass is to rank positions against one another.
        "peer_valuation": (pack or {}).get("peer_valuation"),
    }

    if asset_type not in CASH_TYPES:
        metrics = collect_metrics(ticker, asset_type, pack)
        row["metrics"] = metrics
        row["metric_families"] = group_by_family(metrics)
        row["metric_coverage"] = {
            "legal": len(metrics),
            "resolved": sum(1 for r in metrics.values() if r["ok"]),
            "unavailable": sorted(n for n, r in metrics.items() if not r["ok"]),
        }

    if pack:
        row["behaviour"] = {
            "add_count": _pos(pack, "add_count"),
            "trim_count": _pos(pack, "trim_count"),
            "first_entry": str(_pos(pack, "first_entry") or "")[:10] or None,
            "last_added": str(_pos(pack, "last_added") or "")[:10] or None,
            "days_since_last_change": _pos(pack, "days_since_last_change"),
            "days_since_last_add": _pos(pack, "days_since_last_add"),
            "averaging_direction": _pos(pack, "averaging_direction"),
        }
        if asset_type == "stock":
            row["market"] = _equity_reference(pack, spot)
        elif asset_type == "crypto":
            row["market"] = _crypto_reference(pack, spot)
        row["coverage"] = pack.get("coverage")
        row["fact_hash"] = pack.get("fact_hash")
        row["facts_as_of"] = pack.get("generated_at")
    return row


def _pack_identity(pack: Optional[dict]) -> tuple[Optional[str], Optional[str]]:
    """The company or coin name and the sector, for the grounding prompt.

    A grounded search for "MSTR" alone reads very differently from one for
    "MicroStrategy (MSTR, Technology)", and the ticker on its own collides with
    other listings on other exchanges.
    """
    if not isinstance(pack, dict):
        return None, None
    market = pack.get("market") or {}
    name = _fv(market.get("company_name")) or _fv(market.get("name"))
    sector = _fv(market.get("sector"))
    return (str(name) if name else None), (str(sector) if sector else None)


def gather_position(portfolio_id: int, holding: dict,
                    with_research: bool = True) -> dict:
    """Reuse first, fetch only what is missing, then read the news.

    An active thesis means the fact pack has already been paid for, so nothing
    numeric is fetched. Without one, or with a pack past PACK_MAX_AGE_HOURS, a
    fresh pack is built. A fact pack costs about 8 seconds of network wait and
    nothing in money.

    The corpus and the grounded brief are fetched every time regardless, because
    unlike an analyst target a news cycle is not something you can reuse from
    yesterday, and because the point of this rewrite is that the ranking sees
    events and not only numbers. Both fail soft: a position with no brief is
    still ranked, and the digest says it had none.

    Everything here is network wait, which is why gather_all runs it four at a
    time. Twelve grounded calls in sequence would be about thirteen minutes.
    """
    ticker = holding["ticker"]
    asset_type = (holding.get("asset_type") or "").lower()
    out: dict = {"ticker": ticker, "asset_type": asset_type, "thesis": None,
                 "evidence": "none", "pack": None, "corpus": None, "research": None}

    if asset_type in CASH_TYPES:
        # A currency line has no fundamentals, no supply and no news feed. The
        # fact pack for one is three fields, all of which the holding already
        # carries, so building it would buy nothing.
        out["evidence"] = "cash, no research needed"
        return out

    row = None
    try:
        row = store.get_active_thesis(portfolio_id, ticker)
    except Exception as exc:
        log.warning("thesis lookup failed for %s: %r", ticker, exc)

    pack = None
    if row:
        out["thesis"] = _thesis_summary(row)
        pack = row.get("fact_pack") if isinstance(row.get("fact_pack"), dict) else None
        age = _pack_age_hours(pack or {})
        if pack and age is not None and age <= PACK_MAX_AGE_HOURS:
            out["evidence"] = "reused the active thesis and its fact pack"
            out["pack_age_hours"] = round(age, 1)
            out["pack"] = pack
        else:
            pack = None
            out["evidence"] = ("reused the active thesis, rebuilt the fact pack because the stored "
                               f"one is {round(age, 1) if age is not None else 'an unknown number of'} "
                               "hours old")
    else:
        out["evidence"] = "no thesis on file, built a fresh fact pack"

    if out["pack"] is None:
        try:
            pack = facts.build_fact_pack(portfolio_id, ticker)
            out["pack"] = pack
            out["pack_age_hours"] = 0.0
        except Exception as exc:
            log.exception("fact pack failed for %s", ticker)
            out["evidence"] = f"no numbers: the fact pack failed, {type(exc).__name__}: {exc}"

    # The news corpus. Free, already deduplicated, and never seen by the ranking
    # until now. A failure here loses the headlines and nothing else.
    try:
        out["corpus"] = _build_corpus(ticker, asset_type)
    except Exception as exc:
        log.warning("news corpus failed for %s: %r", ticker, exc)
        out["corpus"] = {"articles": [], "failures": [
            {"source": "build_corpus", "error": f"{type(exc).__name__}: {exc}"}]}

    if with_research:
        name, sector = _pack_identity(out["pack"])
        out["research"] = research_brief(ticker, asset_type, name, sector)
    else:
        out["research"] = {"mode": "not attempted", "brief": None, "sources": [],
                           "reason": "grounded research was switched off for this run"}
    return out


def gather_all(portfolio_id: int, holdings: list[dict],
               on_stage: Optional[Callable[[str, dict], None]] = None,
               with_research: bool = True) -> list[dict]:
    """Every position's evidence, gathered four at a time.

    The pool is the resume-helper pattern and the cap is the same 4. Each task is
    a fact pack, a news corpus and a grounded search, all of them network wait, so
    the wall clock is roughly ceil(positions / 4) times the slowest single task
    rather than the sum.
    """
    reused = [h for h in holdings
              if (h.get("asset_type") or "").lower() not in CASH_TYPES]
    results: dict[str, dict] = {}

    # Cash first and free.
    for h in holdings:
        if (h.get("asset_type") or "").lower() in CASH_TYPES:
            results[h["ticker"]] = gather_position(portfolio_id, h, with_research)

    if reused:
        with ThreadPoolExecutor(max_workers=max(FACT_WORKERS, RESEARCH_WORKERS)) as pool:
            # Each task runs in a copy of this context so the bound book and
            # model caller (context variables) reach the pool threads.
            futures = {pool.submit(contextvars.copy_context().run, gather_position, portfolio_id, h, with_research): h["ticker"]
                       for h in reused}
            done = 0
            for fut in as_completed(futures):
                ticker = futures[fut]
                try:
                    results[ticker] = fut.result()
                except Exception as exc:
                    log.exception("evidence gather failed for %s", ticker)
                    results[ticker] = {"ticker": ticker, "thesis": None, "pack": None,
                                       "evidence": f"failed: {type(exc).__name__}: {exc}"}
                done += 1
                _stage(on_stage, "Reading every position", done=done, of=len(reused),
                       ticker=ticker)
    return [results[h["ticker"]] for h in holdings if h["ticker"] in results]


# ---------------------------------------------------------------------------
# Step 3: the digest the model reads
# ---------------------------------------------------------------------------

def _fmt(value: Any, unit: str = "", places: int = 2) -> str:
    if value is None or value == "":
        return "n/a"
    if isinstance(value, bool):
        return "yes" if value else "no"
    f = _num(value)
    if f is None:
        return str(value)
    if abs(f) >= 1000:
        text = f"{f:,.2f}"
    elif abs(f) >= 1:
        text = f"{round(f, places):g}"
    else:
        text = f"{f:.4g}"
    return f"{text}{unit}"


def _fmt_pct(value: Any, places: int = 2) -> str:
    f = _num(value)
    return "n/a" if f is None else f"{f:.{places}f}%"


def _fmt_money(value: Any) -> str:
    """Big money reads as billions, not as fifteen digits.

    A market cap printed in full is 5,304,156,684,288 and nothing in the ranking
    needs that resolution, while every token of it costs.
    """
    f = _num(value)
    if f is None:
        return "n/a"
    a = abs(f)
    if a >= 1e12:
        return f"{f / 1e12:,.2f} trillion USD"
    if a >= 1e9:
        return f"{f / 1e9:,.2f} billion USD"
    if a >= 1e6:
        return f"{f / 1e6:,.1f} million USD"
    return f"{f:,.2f} USD"


def _block(title: str, pairs: list[tuple[str, str]]) -> list[str]:
    lines = [f"  {title}:"]
    for label, text in pairs:
        lines.append(f"    {label} = {text}")
    return lines


def _metric_line(name: str, rec: dict) -> str:
    """One metric, with its unit, its meaning and where it came from.

    A metric that failed prints its reason instead of vanishing, because a gap
    the model can see makes it cautious while a gap it cannot see makes it
    confident about nothing.
    """
    short = name.split(".", 1)[-1]
    if not rec.get("ok"):
        return f"    {short} = n/a ({rec.get('unavailable_reason') or 'not available'})"
    unit = rec.get("unit") or ""
    value = _fmt(rec.get("value"))
    if unit in ("pct", "percent", "%"):
        text = f"{value}%"
    elif unit == "usd":
        text = f"{value} USD"
    elif unit and unit not in ("ratio", "count", "score", "bool", "date", "x"):
        text = f"{value} {unit}"
    elif unit == "x":
        text = f"{value}x"
    else:
        text = value
    # The description says what the number means and is worth its space. The
    # source string is not: it runs 60 to 80 characters, appears on every metric
    # of every position, and cost about a quarter of a 42k token prompt, which
    # was enough to push the ranking past what the model could answer inside its
    # context. Provenance still travels with the fact pack and the thesis, where
    # a reader can actually follow it.
    note = str(rec.get("description") or "").rstrip(".")
    return f"    {short} = {text}" + (f"  [{note}]" if note else "")


def _peer_lines(pv: dict, ticker: str) -> list[str]:
    """What comparable companies trade at, computed in code.

    Only the choice of comparable is a judgement, and each carries the reason it
    was picked, so a peer that does not belong can be argued with rather than
    quietly setting the bar.
    """
    if not pv or pv.get("reason") or not pv.get("peers"):
        why = (pv or {}).get("reason") or "no comparable companies were resolved"
        return [f"  peer valuation: none, {why}. Judge this on its own history and say so."]
    subject = pv.get("subject") or {}
    lines = ["  peer valuation, every multiple computed in code:",
             f"    {ticker} itself = {_fmt(subject.get('ev_to_revenue_cy'), 'x')} on this year's "
             f"revenue, {_fmt(subject.get('ev_to_revenue_ny'), 'x')} on next year's"]
    for peer in pv.get("peers") or []:
        if peer.get("unavailable_reason"):
            lines.append(f"    {peer['ticker']} = not priced, {peer['unavailable_reason']}")
            continue
        lines.append(f"    {peer['ticker']} = {_fmt(peer.get('ev_to_revenue_cy'), 'x')} this year, "
                     f"{_fmt(peer.get('ev_to_revenue_ny'), 'x')} next year"
                     f"{'  (' + peer['why'] + ')' if peer.get('why') else ''}")
    lines.append(f"    peer median = {_fmt(pv.get('median_ev_to_revenue_cy'), 'x')} this year, "
                 f"{_fmt(pv.get('median_ev_to_revenue_ny'), 'x')} next year")
    if pv.get("verdict"):
        lines.append(f"    {pv['verdict']}")
    return lines


def _news_lines(news: dict) -> list[str]:
    """Headlines and filings, the events behind the numbers."""
    if not isinstance(news, dict) or not news.get("available"):
        reason = (news or {}).get("reason") or "no news was retrieved for this position"
        return [f"  news: none. {reason}."]
    lines = ["  news, most recent first. These are events, and the numbers above are "
             "their consequences:"]
    for h in news.get("headlines") or []:
        when = h.get("published") or "undated"
        src = h.get("source") or "unattributed"
        score = h.get("sentiment")
        tail = f", scored {score}" if score is not None else ", unscored"
        lines.append(f"    [{when}, {src}{tail}] {h.get('title')}")
    filings = news.get("filings") or {}
    if filings.get("available"):
        lines.append(f"    SEC filings: {filings.get('summary') or 'filed, no summary'}")
        for f in (filings.get("recent") or [])[:4]:
            lines.append(f"      {f.get('date') or 'undated'} {f.get('form') or ''} "
                         f"{f.get('title') or ''}".rstrip())
    return lines


def _research_lines(research: dict) -> list[str]:
    """The grounded brief, or an honest statement that there is not one."""
    if not isinstance(research, dict):
        return ["  grounded research: none was attempted."]
    brief = (research.get("brief") or "").strip()
    if not brief:
        why = research.get("reason") or research.get("error") or research.get("mode") \
            or "it was not attempted"
        return [f"  grounded research: none, because {why}. Judge this position on the "
                "figures and headlines above, and be correspondingly more cautious."]
    lines = ["  grounded research, searched live for this review. Treat it as reporting "
             "to weigh, not as fact:"]
    lines += [f"    {ln}" for ln in brief.splitlines() if ln.strip()]
    srcs = research.get("sources") or []
    if srcs:
        shown = [str(s.get("title") or s.get("uri") or s) for s in srcs][:6]
        lines.append("    sources: " + "; ".join(shown))
    return lines


def position_digest(sig: dict, evidence: dict) -> str:
    """One position as the ranking call sees it.

    Every metric family prints the same way at the same depth, so the payload
    itself stops arguing that consensus is the answer. The first version of this
    printed six hand picked analyst fields under a heading calling them "the real
    anchor" and then the review transcribed them, which is the behaviour the
    layout was asking for.
    """
    p = sig.get("position") or {}
    m = sig.get("market") or {}
    lines = [
        f"### {sig['ticker']} ({sig.get('asset_type')})",
        f"  spot = {_fmt(sig.get('spot'))} USD",
    ]
    lines += _block("your position", [
        ("weight_in_book_pct", _fmt_pct(p.get("weight_pct"))),
        ("weight_in_asset_class_pct", _fmt_pct(p.get("weight_in_class_pct"))),
        ("market_value_usd", _fmt(p.get("market_value"))),
        ("invested_usd", _fmt(p.get("invested"))),
        ("avg_cost", _fmt(p.get("avg_cost"))),
        ("unrealized_pnl_pct", _fmt_pct(p.get("unrealized_pnl_pct"), 1)),
    ])
    b = sig.get("behaviour") or {}
    if b:
        lines += _block("how you built it", [
            ("adds", _fmt(b.get("add_count"))),
            ("trims", _fmt(b.get("trim_count"))),
            ("first_entry", _fmt(b.get("first_entry"))),
            ("days_since_last_change", _fmt(b.get("days_since_last_change"))),
            ("averaging_direction", _fmt(b.get("averaging_direction"))),
        ])

    # Every family, evenly. This is the bulk of the payload and the reason the
    # ranking has something to weigh other than the consensus.
    families = sig.get("metric_families") or {}
    for family, records in families.items():
        label = FAMILY_LABELS.get(family, family)
        lines.append(f"  {label}:")
        for name, rec in records.items():
            lines.append(_metric_line(name, rec))
    if not families:
        lines.append("  no registry metrics resolved for this position.")

    cov = sig.get("metric_coverage") or {}
    if cov:
        lines.append(f"  metric coverage: {cov.get('resolved')} of {cov.get('legal')} "
                     f"resolved for this asset type.")

    lines += _peer_lines(sig.get("peer_valuation") or {}, sig["ticker"])
    lines += _news_lines(sig.get("news") or {})
    lines += _research_lines(sig.get("research") or {})

    if sig.get("asset_type") == "stock" and m:
        a = m.get("analyst") or {}
        lines += _block("reference figures the registry cannot carry", [
            ("target_low", _fmt(a.get("target_low"))),
            ("target_mean", _fmt(a.get("target_mean"))),
            ("target_high", _fmt(a.get("target_high"))),
            ("analyst_count", _fmt(a.get("analyst_count"))),
            ("recommendation_mean", f"{_fmt(a.get('recommendation_mean'))} "
                                    f"({_fmt(a.get('recommendation_key'))}), 1 is strong buy"),
            ("upside_to_mean", _fmt_pct(a.get("upside_to_mean_pct"), 1)),
            ("upside_to_low", _fmt_pct(a.get("upside_to_low_pct"), 1)),
            ("upside_to_high", _fmt_pct(a.get("upside_to_high_pct"), 1)),
        ])
        v = m.get("valuation") or {}
        rev = v.get("reversion") or {}
        lines += _block("valuation room", [
            ("ps_ratio", _fmt(v.get("ps_ratio"))),
            ("ps_percentile_5y", _fmt_pct(v.get("ps_percentile_5y"), 0)
                                 + (", 0 means the cheapest of the last 5 fiscal years"
                                    if _num(v.get("ps_percentile_5y")) is not None else "")),
            ("forward_pe", _fmt(v.get("forward_pe"))),
            ("trailing_pe", _fmt(v.get("trailing_pe"))),
            ("ps_median_5y", _fmt(rev.get("ps_median_5y"))),
            ("price_if_ps_returns_to_median", _fmt(rev.get("price_at_median_ps"))),
            ("upside_at_median_ps", _fmt_pct(rev.get("upside_at_median_ps_pct"), 1)),
        ])
        e = m.get("entry") or {}
        lines += _block("entry quality", [
            ("price_52w_low", _fmt(e.get("price_52w_low"))),
            ("price_52w_high", _fmt(e.get("price_52w_high"))),
            ("pct_above_52w_low", _fmt_pct(e.get("pct_above_52w_low"), 1)),
            ("pct_below_52w_high", _fmt_pct(e.get("pct_below_52w_high"), 1)),
            ("rsi_14", _fmt(e.get("rsi_14"))),
            ("above_200w_ma", _fmt(e.get("above_200w_ma"))),
        ])
        f = m.get("flow") or {}
        q = m.get("quality") or {}
        ev = m.get("events") or {}
        lines += _block("flow, quality and events", [
            ("volume_vs_20d", _fmt(f.get("volume_vs_20d"), "x")),
            ("short_pct_float", _fmt_pct(f.get("short_pct_float"))),
            ("revenue_growth_yoy", _fmt_pct(q.get("revenue_growth_yoy"), 1)),
            ("gross_margin", _fmt_pct(q.get("gross_margin"), 1)),
            ("ebitda_margin", _fmt_pct(q.get("ebitda_margin"), 1)),
            ("debt_to_equity_ratio", _fmt(q.get("debt_to_equity"))),
            ("market_cap", _fmt_money(q.get("market_cap"))),
            ("sector", _fmt(q.get("sector"))),
            ("days_to_next_earnings", _fmt(ev.get("days_to_next_earnings"))),
            ("insider_sells_30d", _fmt(ev.get("insider_sells_30d"))),
        ])
    elif sig.get("asset_type") == "crypto" and m:
        c = m.get("cycle") or {}
        lines += _block("reference figures, and there is no analyst consensus for a coin", [
            ("all_time_high_usd", _fmt(c.get("ath_usd"))),
            ("all_time_high_set_on", _fmt(c.get("ath_date"))),
            ("pct_from_ath", _fmt_pct(c.get("pct_from_ath"), 1)),
            ("upside_if_ath_reclaimed", _fmt_pct(c.get("upside_to_ath_pct"), 1)),
            ("price_365d_low", _fmt(c.get("price_365d_low"))),
            ("price_365d_high", _fmt(c.get("price_365d_high"))),
            ("price_change_30d", _fmt_pct(c.get("price_change_30d_pct"), 1)),
            ("price_change_60d", _fmt_pct(c.get("price_change_60d_pct"), 1)),
            ("rsi_14", _fmt(c.get("rsi_14"))),
        ])
        s = m.get("supply") or {}
        lines += _block("supply, and what an ATH reclaim would really cost", [
            ("market_cap", _fmt_money(s.get("market_cap"))),
            ("fully_diluted_valuation", _fmt_money(s.get("fully_diluted_valuation"))),
            ("fdv_to_mcap", _fmt(s.get("fdv_to_mcap"), "x")),
            ("circulating_pct", _fmt_pct(s.get("circulating_pct"), 1)),
            ("still_locked_pct", _fmt_pct(s.get("unlock_overhang_pct"), 1)),
            ("market_cap_needed_to_reclaim_ath", _fmt_money(s.get("mcap_at_ath_reclaim"))),
        ])
        ch = m.get("chain") or {}
        cr = m.get("crowd") or {}
        lines += _block("chain and crowd", [
            ("tvl", _fmt_money(ch.get("tvl_usd"))),
            ("tvl_change_30d", _fmt_pct(ch.get("tvl_change_30d_pct"), 1)),
            ("dev_commits_4w", _fmt(ch.get("dev_commits_4w"))),
            ("volume_24h", _fmt_money(cr.get("volume_24h"))),
            ("fear_greed", f"{_fmt(cr.get('fear_greed'))} ({_fmt(cr.get('fear_greed_label'))})"),
        ])

    # The sentiment scores are already printed by the sentiment family above,
    # so they are not repeated here: a number shown twice reads as two numbers.

    th = evidence.get("thesis")
    if th:
        states = th.get("predicate_states") or {}
        lines.append("  the thesis already on file for this position:")
        lines.append(f"    written {str(th.get('created_at'))[:10]}, version {th.get('version')}, "
                     f"stance {th.get('stance')}, conviction {th.get('conviction')} of 5, "
                     f"confidence {th.get('confidence')}")
        lines.append(f"    headline: {th.get('headline')}")
        lines.append(f"    conditions: {states.get('holding', 0)} holding, "
                     f"{states.get('tripping', 0)} tripping, {states.get('breached', 0)} breached, "
                     f"{states.get('unevaluable', 0)} unreadable")
        for p in (th.get("predicates") or [])[:6]:
            lines.append(f"      [{p.get('state')}/{p.get('severity')}] {p.get('claim')}")
    else:
        lines.append("  no thesis has been written for this position yet.")

    cov = sig.get("coverage") or {}
    if cov:
        lines.append(f"  data coverage: {cov.get('metrics_available')} of "
                     f"{cov.get('metrics_legal')} metrics available, "
                     f"{cov.get('fields_missing')} fields missing, facts as of "
                     f"{sig.get('facts_as_of')}.")
    return "\n".join(lines)


def book_digest(book: dict, cash_rows: list[dict]) -> str:
    lines = [
        "THE BOOK",
        f"  total value = {_fmt(book.get('total_value'))} USD across "
        f"{book.get('position_count')} positions",
        f"  top two lines = {', '.join(book.get('top2') or []) or 'n/a'} at "
        f"{_fmt_pct(book.get('concentration_top2_pct'), 1)} of the book",
    ]
    for klass, blob in (book.get("by_class") or {}).items():
        lines.append(f"  {klass} = {_fmt_pct(blob.get('weight_pct'), 1)} "
                     f"({_fmt(blob.get('value'))} USD)")
    if cash_rows:
        lines.append("  cash and currency lines, excluded from the ranking, counted in every "
                     "weight above:")
        for row in cash_rows:
            p = row.get("position") or {}
            lines.append(f"    {row['ticker']} = {_fmt_pct(p.get('weight_pct'), 1)} of the book, "
                         f"{_fmt(p.get('market_value'))} USD, "
                         f"{_fmt_pct(p.get('unrealized_pnl_pct'), 1)} against the rate you logged")
    else:
        lines.append("  no cash or currency lines on this book.")
    return "\n".join(lines)


# ---------------------------------------------------------------------------
# Step 4: the single ranking call
# ---------------------------------------------------------------------------

RANK_SYSTEM = (
    "You are a portfolio strategist ranking one book of positions against itself. "
    "You see every position at once, and the ordering must be genuinely relative: "
    "rank 1 must have more remaining upside than rank 2 and you must be able to "
    "defend that against the numbers given. You never invent a number. "
    "Never use an em dash or an en dash; use a comma or a period."
)

RANK_RULES = """YOU ARE THE ANALYST. Form your own view.

The division of labour here is strict. Every FIGURE you cite must come from the
signals below, because a number nobody can trace is worthless. Every JUDGEMENT
is yours, and no formula is supplied, because a judgement handed to you is not
a judgement.

1. THE CONSENSUS IS AN INPUT, NOT AN ANSWER. For a stock you are given the
   analyst low, mean and high, how many analysts stand behind them, and whether
   they have been raising or cutting. That is what the crowd thinks. Your job is
   to decide whether the crowd is right. If your target lands on the analyst
   mean, you must say what convinced you they have it right, because arriving at
   their number without a reason is transcription, not analysis. If you disagree,
   say by how much and on what evidence. A book where every target equals the
   consensus mean tells the reader nothing they could not get free.

2. NO FORMULA IS GIVEN FOR CRYPTO, DELIBERATELY. You have the all time high and
   its date, market cap, fully diluted valuation, the dilution ratio, supply
   still locked, protocol fees over 30 days and a year, the multiple those fees
   imply, TVL and its trend, developer activity, and sentiment. Decide for
   yourself what a coin is worth and defend it. Dividing an old high by a
   dilution ratio is arithmetic anyone can do and is not a view. If the evidence
   does not support any target, return null and say so: a refusal is a real
   answer, an invented valuation is not.

3. RANK ON RISK ADJUSTED OPPORTUNITY AS YOU ASSESS IT, NOT ON RAW UPSIDE. If the
   order you return is simply the upside column sorted downward, you have added
   nothing. A position with large upside resting on a company that burns cash,
   carries heavy short interest or depends on refinancing should rank BELOW one
   with modest upside and a sound business, and you must state that trade plainly.
   Evidence you cite has to change where a position sits, not merely decorate the
   sentence about it. Naming a negative and ranking the position highly anyway is
   the specific failure to avoid.

4. THE SIZING VERDICT IS A JUDGEMENT ABOUT MONEY. Ask what share of the book this
   position deserves given its quality and its risk, then compare that with what
   it already holds. The reason must carry information the reader cannot see from
   the rank and the weight, which are already on the row. "Rank 1 at 2.3%, add"
   is not a reason. "The case rests on one contract renewal, so it earns a small
   position even at this upside" is.

5. VALUE ON A YEAR, AND SAY WHICH. For an equity you have analyst revenue for
   this year and next, the published low and high around next year, enterprise
   value, net cash, share count, and what comparable companies trade at on both
   years. A position can be dear on this year's revenue and the cheapest of its
   peers on next year's, and that gap is often the entire case. If you rank a
   position highly on a forward multiple, say which year you are valuing on and
   what the peer median is, because "cheap" against nothing is not a finding.
   Where a target rests on a multiple, put the arithmetic in target_basis: the
   multiple, the revenue year, the net cash and the share count. Build the low
   and high from the published estimate range rather than a percentage you chose.
   The multiple you pick IS the target, because the price is computed from it in code.
   Handing back the multiple a position already trades on returns today's price, which is
   not a view. If you genuinely believe a name is fairly valued, say so in the case and let
   its target sit near spot, but do not do that to every position: a sheet where every
   target equals the quote has said nothing about where the next dollar belongs.

6. THE PEER SET IS AN ARGUMENT, NOT A FACT. The comparables were named by a
   model and each says why it was picked. Every multiple beside them was
   computed in code. If a peer does not belong next to a position, say so and
   weight it down rather than treating the median as settled.

7. THE SPREAD BETWEEN LOW AND HIGH IS YOUR UNCERTAINTY, SO MAKE IT MEAN
   SOMETHING. A narrow band is a claim that you know where this lands, and it
   should only appear where the evidence is dense and agrees. A wide band is a
   claim that the outcome is genuinely unsettled, and it belongs where the case
   hangs on something binary such as a trial readout, a refinancing, a token
   unlock or a single customer. Do not apply the same percentage band to every
   position, and do not centre the band on the mid out of habit: if the downside
   is worse than the upside is good, the low should sit further from the mid than
   the high does. In range_reason, name the thing that drives the width.

8. EVERYTHING CARRIES WEIGHT, AND YOU DECIDE HOW MUCH. You are given fundamentals
   and valuation, technicals such as RSI and distance from the 200 day and 200
   week averages, news sentiment with an article count behind it, social activity
   and its trend, recent material filings, and a grounded research brief of what
   has actually been reported. None of these outranks the others by rule. A
   stretched multiple matters less when a filing has just changed the business,
   and a strong chart matters less when the news behind it is one headline deep.
   Weigh them as an analyst would and say in the case which one decided it. If
   sentiment or the brief moved your view, cite the specific item, not the score.

9. Quantify every claim. "P/S sits at 20.9 against a five year median of 24.6, so
   a re-rate is 18% without revenue growth" is a case. "The valuation is
   attractive" is not, and is banned along with: well positioned, strong
   fundamentals, poised to benefit, long term play, solid company, compelling
   opportunity, robust growth.

10. Cash and currency lines are not ranked. They are in every weight. Say what the
   cash position means for the book rather than ignoring it.

11. Where a number is missing, say so and be more cautious, never fill the gap
   with an estimate. Where signals conflict, say which one you weighted and why.
   Conflict is information, and hiding it is the easiest way to be wrong quietly.

12. Never use an em dash or an en dash anywhere in your output.
"""


def rank_schema_block(tickers: list[str]) -> str:
    return (
        "OUTPUT: a single JSON object, no prose outside it.\n\n"
        "{\n"
        '  "ranking": [\n'
        "    {\n"
        '      "ticker": one of ' + ", ".join(tickers) + ",\n"
        '      "rank": integer, 1 is the most remaining upside, every rank used exactly once,\n'
        '      "target_low": number, your low case price in USD,\n'
        '      "target_mid": number, the target you would actually use,\n'
        '      "target_high": number, your high case price in USD,\n'
        '      "target_basis": one clause naming what the target rests on, with figures,\n'
        '      "target_multiple": number or null, the EV to revenue multiple you applied. '
        "THE MULTIPLE IS THE JUDGEMENT AND IT IS YOURS, and the price is computed from it in "
        "code as multiple times revenue, plus net cash, over shares. Note what that means: "
        "handing back the position's CURRENT multiple returns today's price and is not a "
        "target. Argue the multiple to the peer median, to its own history, or to a re-rate "
        "you can name, and say which in target_basis,\n"
        '      "target_revenue_metric": "est.revenue_ny", "est.revenue_cy" or null, which '
        "revenue year that multiple was applied to,\n"
        '      "target_kind": "analyst_backed" or "inferred",\n'
        '      "target_anchor": exact signal name the target rests on, such as '
        '"value.ath" or "consensus.target_mean", or null if none supports one,\n'
        '      "upside_pct": number, percent from spot to target_mid,\n'
        '      "range_reason": one sentence on why the low to high spread is as '
        "wide or as narrow as it is, naming what drives the uncertainty,\n"
        '      "conviction": integer 1 to 5, how firm the case is,\n'
        '      "case": ONE sentence, the reason this sits where it sits, with a number in it,\n'
        '      "sizing_verdict": "add", "hold" or "trim",\n'
        '      "sizing_reason": one sentence naming the rank and the weight\n'
        "    }\n"
        "  ],\n"
        '  "summary": "3 to 5 sentences on where the next dollar belongs and what is oversized",\n'
        '  "concentration_note": "one or two sentences on the top two lines, plainly",\n'
        '  "cash_note": "one or two sentences on the cash and currency weight, or why there is none"\n'
        "}\n\n"
        f"Every one of these {len(tickers)} tickers must appear exactly once: "
        + ", ".join(tickers) + "."
    )


def build_rank_prompt(book: dict, rows: list[dict], evidence: dict[str, dict],
                      cash_rows: list[dict]) -> str:
    rankable = [r for r in rows if r["ticker"] not in {c["ticker"] for c in cash_rows}]
    tickers = [r["ticker"] for r in rankable]
    parts = [
        f"Today is {_now().strftime('%d %B %Y')}.",
        "",
        "You are ranking every position in one portfolio in a single pass, so that the "
        "ordering is comparable. Nothing below was written by the holder: every figure was "
        "computed in code from live sources. Cite these numbers and introduce no others.",
        "",
        book_digest(book, cash_rows),
        "",
        RANK_RULES,
        "",
        f"THE {len(rankable)} POSITIONS TO RANK",
        "",
    ]
    for row in rankable:
        parts.append(position_digest(row, evidence.get(row["ticker"]) or {}))
        parts.append("")
    parts.append(rank_schema_block(tickers))
    return "\n".join(parts)


def _clean_entry(raw: dict, sig: dict) -> dict:
    """One ranking row, with the arithmetic recomputed in code.

    The model chooses the multiple. Turning it into a price is division, so it
    is done here, for the same reason the upside percentage is: a model that
    writes "+40%" next to a target 31% away has produced a number nobody can
    reproduce. Three rounds of rejecting mismatched arithmetic did not stop it
    printing the analyst mean under a multiple that implied something else, so
    the printed target is now derived rather than argued about.
    """
    spot = _num(sig.get("spot"))
    low = _num(raw.get("target_low"))
    mid = _num(raw.get("target_mid"))
    high = _num(raw.get("target_high"))

    arithmetic = _target_arithmetic(raw, sig)
    derived = arithmetic.get("target_implied")
    if derived is not None and derived > 0:
        if mid is not None and not arithmetic.get("target_reproduces"):
            log.info("%s: model printed %.4g against its own %sx on %s, which gives %.4g. "
                     "Using the computed one.", sig["ticker"], mid,
                     arithmetic.get("target_multiple"), arithmetic.get("target_revenue_metric"),
                     derived)
            arithmetic["target_mid_model"] = _round(mid, 6)
            arithmetic["target_derived_in_code"] = True
            # It reproduces now, by construction. Leaving this False would make
            # the audit reject a row that code had already corrected, every
            # round, forever.
            arithmetic["target_reproduces"] = True
            # The band the model gave was drawn around its printed number, so
            # carry its shape onto the derived one rather than keeping a low and
            # high that now straddle nothing.
            if low is not None and mid:
                low = low / mid * derived
            if high is not None and mid:
                high = high / mid * derived
        mid = derived

    bounds = sorted([v for v in (low, mid, high) if v is not None])
    if len(bounds) == 3:
        low, mid, high = bounds
    elif mid is None and len(bounds) == 2:
        low, high = bounds
        mid = (low + high) / 2.0

    computed = _pct_gain(spot, mid)
    claimed = _num(raw.get("upside_pct"))
    if (computed is not None and claimed is not None
            and abs(computed - claimed) > UPSIDE_DRIFT_TOLERANCE_PCT):
        log.info("%s: model said %.1f%% upside, the target implies %.1f%%, using the computed one",
                 sig["ticker"], claimed, computed)

    kind = str(raw.get("target_kind") or "").strip().lower()
    if kind not in VALID_TARGET_KIND:
        kind = "analyst_backed" if sig.get("asset_type") == "stock" else "inferred"
    verdict = str(raw.get("sizing_verdict") or "").strip().lower()
    if verdict not in VALID_VERDICT:
        verdict = "hold"
    conviction = _num(raw.get("conviction"))
    conviction = int(max(1, min(5, round(conviction)))) if conviction is not None else None

    p = sig.get("position") or {}
    return engine.dedash({
        "ticker": sig["ticker"],
        "asset_type": sig.get("asset_type"),
        "rank": None,  # filled from the sorted order, see _order
        "model_rank": _num(raw.get("rank")),
        "spot": spot,
        "target_low": _round(low, 6),
        "target_mid": _round(mid, 6),
        "target_high": _round(high, 6),
        "target_basis": str(raw.get("target_basis") or "").strip() or None,
        **arithmetic,
        # Kept so the independence audit can tell a judgement from a
        # transcription. It comes from the metric registry rather than a
        # top level "analyst" key, which build_signals has never emitted: read
        # from the wrong place this is always None and the audit goes blind.
        "analyst_mean": _num(((sig.get("metrics") or {})
                              .get("consensus.target_mean") or {}).get("value")),
        # Which signal the target rests on. Recorded so an unanchored target is
        # visible in the payload rather than hiding behind confident prose.
        "target_anchor": str(raw.get("target_anchor") or "").strip() or None,
        "target_kind": kind,
        "analyst_backed": kind == "analyst_backed",
        "upside_pct": _round(computed, 1),
        "upside_pct_model": _round(claimed, 1),
        "upside_low_pct": _round(_pct_gain(spot, low), 1),
        "upside_high_pct": _round(_pct_gain(spot, high), 1),
        # The spread is a statement about uncertainty, so the reason for its
        # width is kept next to it rather than left implicit in two numbers.
        "range_reason": str(raw.get("range_reason") or "").strip() or None,
        "conviction": conviction,
        "case": str(raw.get("case") or "").strip() or None,
        "sizing_verdict": verdict,
        "sizing_reason": str(raw.get("sizing_reason") or "").strip() or None,
        # kept at the same 2 places the prompt showed, so a sizing_reason that
        # quotes "0.30% of the book" cannot sit next to a cell reading 0.3%
        "weight_pct": _round(p.get("weight_pct"), 2),
        "weight_in_class_pct": _round(p.get("weight_in_class_pct"), 2),
        "market_value": _round(p.get("market_value")),
        "unrealized_pnl_pct": _round(p.get("unrealized_pnl_pct"), 1),
        "thesis_id": None,
        "has_thesis": False,
    })


def _target_arithmetic(raw: dict, sig: dict) -> dict:
    """Recompute the target from the multiple the model says it applied.

    A prose basis can be written to sound like a derivation without being one.
    On the run that prompted this, every target that equalled the analyst mean
    had a basis whose arithmetic produced something else entirely: GOOG's method
    worked out to 790 beside a printed 421.79, ONDS's to 7.94 beside 19.81. The
    one target that genuinely departed from consensus reproduced to within half
    a percent. So a fabricated justification is detectable, and this is the
    check: multiple times revenue, plus net cash, over shares.
    """
    out: dict = {"target_multiple": None, "target_revenue_metric": None,
                 "target_implied": None, "target_reproduces": None}
    multiple = _num(raw.get("target_multiple"))
    metric = str(raw.get("target_revenue_metric") or "").strip() or None
    mid = _num(raw.get("target_mid"))
    if multiple is None or metric not in ("est.revenue_ny", "est.revenue_cy") or mid is None:
        return out
    out["target_multiple"], out["target_revenue_metric"] = _round(multiple, 3), metric

    metrics = sig.get("metrics") or {}

    def val(name: str):
        rec = metrics.get(name) or {}
        return _num(rec.get("value")) if rec.get("ok") else None

    revenue, cash, shares = val(metric), val("val.net_cash"), val("val.shares_outstanding")
    if revenue is None or shares in (None, 0):
        return out
    implied = (multiple * revenue + (cash or 0.0)) / shares
    out["target_implied"] = _round(implied, 4)
    # Five percent of slack, which covers rounding in the figures the model
    # quoted without admitting a number that was never computed at all.
    out["target_reproduces"] = abs(implied - mid) <= abs(mid) * 0.05
    return out


def _independence_audit(entries: list[dict]) -> dict:
    """Did the model actually think, or did it sort and transcribe?

    Both failure modes are invisible in the rendered sheet, which is how the
    first run shipped with every stock target equal to the analyst mean and a
    rank that was the upside column sorted downward. Measuring it turns a silent
    failure into a row the reader can see.
    """
    ranked = [e for e in entries if e.get("upside_pct") is not None]
    by_upside = sorted(ranked, key=lambda e: -(e.get("upside_pct") or 0))
    sorted_by_upside = [e["ticker"] for e in ranked] == [e["ticker"] for e in by_upside]

    echoed, judged = [], []
    for e in entries:
        mid, mean = _num(e.get("target_mid")), _num(e.get("analyst_mean"))
        if mid is None or mean is None:
            continue
        # within a tenth of a percent counts as the same number
        (echoed if abs(mid - mean) <= abs(mean) * 0.001 else judged).append(e["ticker"])

    checked = [e["ticker"] for e in entries if e.get("target_reproduces") is True]
    broken = [e["ticker"] for e in entries if e.get("target_reproduces") is False]
    corrected = [e["ticker"] for e in entries if e.get("target_derived_in_code")]
    # An equity with a target but no multiple could not be derived at all, which
    # is the only remaining way to hand back a price with no workings.
    ungrounded = [e["ticker"] for e in entries
                  if e.get("asset_type") == "stock" and e.get("target_mid") is not None
                  and e.get("target_multiple") is None]
    # Since the price is computed from the multiple, reusing the multiple a name
    # already trades on returns the quote. Internally consistent, and a non
    # answer, so it has to be caught in its own right.
    flat = [e["ticker"] for e in entries
            if e.get("spot") and e.get("target_mid") is not None
            and abs(e["target_mid"] / e["spot"] - 1.0) <= 0.02]

    return {
        "rank_is_upside_sort": sorted_by_upside,
        "targets_equal_consensus": echoed,
        "targets_departing_consensus": judged,
        "targets_arithmetic_checks": checked,
        "targets_arithmetic_fails": broken,
        "targets_derived_in_code": corrected,
        "targets_without_a_multiple": ungrounded,
        "targets_at_the_current_price": flat,
        "note": ("The rank matched the upside column sorted downward, so the ordering "
                 "carries no judgement beyond the arithmetic."
                 if sorted_by_upside else
                 "The rank departs from a plain upside sort, so the ordering reflects "
                 "a judgement."),
    }


def _independence_offences(audit: dict) -> list[str]:
    """The audit findings that are worth spending a second call to fix.

    A transcription is not a malformed response, so it cannot be treated the
    same way. It is rejected and re-asked while retries remain, and if the last
    pass still transcribes then the result is kept with the audit attached,
    because a visible weak answer beats no answer at all.
    """
    out: list[str] = []
    if audit.get("rank_is_upside_sort"):
        out.append("the ranking was the upside column sorted downward, "
                   "so the ordering carried no judgement")
    echoed = audit.get("targets_equal_consensus") or []
    judged = audit.get("targets_departing_consensus") or []
    comparable = len(echoed) + len(judged)
    if comparable and len(echoed) >= max(2, round(comparable * 0.6)):
        out.append("the target equalled the analyst mean on " + ", ".join(echoed)
                   + ", which is a transcription rather than a view")
    # A mismatch between the stated multiple and the stated price is repaired in
    # code rather than argued about, so it is recorded and never rejected. What
    # is still worth a retry is an equity priced with no multiple at all, since
    # nothing can be recomputed from it.
    ungrounded = audit.get("targets_without_a_multiple") or []
    if len(ungrounded) >= 2:
        out.append("a target was given with no multiple and no revenue year on "
                   + ", ".join(ungrounded)
                   + ", so the price cannot be recomputed from anything")
    flat = audit.get("targets_at_the_current_price") or []
    priced = [e for e in (audit.get("targets_arithmetic_checks") or []) ] + flat
    if len(flat) >= max(3, round(len(set(priced)) * 0.6)):
        out.append("the target sat within 2% of the quote on " + ", ".join(flat)
                   + ", which is the multiple these already trade on handed back, so the "
                     "sheet says nothing about where the next dollar belongs")
    return out


CORRECTION = """
YOUR PREVIOUS ANSWER WAS REJECTED. The reason:

{offences}

That is not a judgement, it is arithmetic anyone could do without you. The
consensus and the upside column were given to you as INPUTS to weigh, not as an
answer to copy out.

Rank again. Where you agree with the consensus, say in target_basis what in the
signals makes you agree, because agreement you can defend is worth something and
agreement by default is worth nothing. Where the ordering differs from the plain
upside sort, that difference is the actual content of your answer, so make the
case for it in the case field with a figure from the signals.
{final}"""

FINAL_CORRECTION = """
THIS IS THE LAST ATTEMPT, AND THE PREVIOUS TWO WERE BOTH REJECTED FOR THE SAME
THING. Take the named positions one at a time and build each target from the
signals rather than from the price target field. For an equity you have next
year's consensus revenue, the published low and high around it, enterprise
value, net cash, share count, and what comparable companies trade at on the same
year. A multiple on a revenue year, plus net cash, over the share count, IS a
target, and it is yours rather than the street's. If after doing that you still
land on the analyst mean, then say so explicitly in target_basis and give the
arithmetic that got you there.
"""


def _order(entries: list[dict]) -> list[dict]:
    """Ranks are re-derived from the model's ordering rather than trusted.

    A duplicated or skipped rank would silently reorder the sheet, so the
    model's rank is kept as model_rank and the printed rank is the position in
    the sorted list.
    """
    ordered = sorted(entries, key=lambda e: (e.get("model_rank") is None,
                                             e.get("model_rank") or 0,
                                             -(e.get("upside_pct") or 0)))
    for i, e in enumerate(ordered, start=1):
        e["rank"] = i
    return ordered


def validate_ranking(obj: dict, rows: list[dict]) -> tuple[Optional[dict], list[str]]:
    """Schema check. Returns (clean, offences); clean is None when it cannot be
    used at all."""
    offences: list[str] = []
    by_ticker = {r["ticker"]: r for r in rows}
    raw_list = obj.get("ranking")
    if not isinstance(raw_list, list) or not raw_list:
        return None, ["the response carried no ranking list"]

    seen: dict[str, dict] = {}
    for raw in raw_list:
        if not isinstance(raw, dict):
            offences.append("a ranking row was not an object")
            continue
        ticker = str(raw.get("ticker") or "").strip().upper()
        if ticker not in by_ticker:
            offences.append(f"{ticker or 'a row'} is not a position on this book")
            continue
        if ticker in seen:
            offences.append(f"{ticker} was ranked twice, the first one was kept")
            continue
        seen[ticker] = _clean_entry(raw, by_ticker[ticker])

    missing = [t for t in by_ticker if t not in seen]
    if missing:
        offences.append("the ranking left out " + ", ".join(sorted(missing)))
    if not seen:
        return None, offences or ["no usable rows in the ranking"]

    ordered = _order(list(seen.values()))
    clean = {
        "ranking": ordered,
        "independence": _independence_audit(ordered),
        "summary": engine.dedash(str(obj.get("summary") or "").strip()) or None,
        "concentration_note": engine.dedash(str(obj.get("concentration_note") or "").strip()) or None,
        "cash_note": engine.dedash(str(obj.get("cash_note") or "").strip()) or None,
        "missing_tickers": sorted(missing),
    }
    blob = json.dumps(clean, default=str).lower()
    for phrase in engine.BANNED_PHRASES:
        if phrase in blob:
            offences.append(f"the copy used the banned phrase {phrase!r}")
    return clean, offences


def run_ranking(book: dict, rows: list[dict], evidence: dict[str, dict],
                cash_rows: list[dict],
                on_stage: Optional[Callable[[str, dict], None]] = None) -> dict:
    """The ranking call, re-asked while the answer reads as a transcription.

    At temperature 0 a rejected response would be reproduced identically, so a
    retry has to move, which is the same reasoning the thesis compile uses. The
    correction replaces the previous one rather than stacking, so the last
    attempt reads one clear instruction instead of a pile of them.
    """
    base_prompt = build_rank_prompt(book, rows, evidence, cash_rows)
    prompt = base_prompt
    log.info("ranking prompt is %s characters over %s positions", len(prompt), len(rows))
    attempts: list[dict] = []
    usage: list[dict] = []
    rejected: Optional[dict] = None

    for attempt, temperature in enumerate(RANK_TEMPERATURES, start=1):
        _stage(on_stage, "Ranking every position", attempt=attempt,
               positions=len(rows) - len(cash_rows))
        try:
            text, use = engine._chat(RANK_SYSTEM, prompt, temperature=temperature,
                                     json_mode=True, max_tokens=RANK_MAX_TOKENS, task="compile")
        except Exception as exc:
            log.exception("the ranking call failed")
            attempts.append({"attempt": attempt, "error": f"{type(exc).__name__}: {exc}"})
            continue
        usage.append(use)
        obj, err = engine._parse_json_object(text)
        if obj is None:
            # An unparseable answer is almost always a truncated one, so the head
            # and the tail of what came back are logged: they say immediately
            # whether the model wrote nothing or was cut off mid object.
            log.warning("ranking attempt %s returned %s characters that would not parse: %s. "
                        "head=%r tail=%r", attempt, len(text or ""), err,
                        (text or "")[:400], (text or "")[-300:])
            attempts.append({"attempt": attempt, "error": err,
                             "response_chars": len(text or ""),
                             "response_head": (text or "")[:400]})
            continue
        clean, offences = validate_ranking(obj, [r for r in rows
                                                 if r["ticker"] not in
                                                 {c["ticker"] for c in cash_rows}])
        lazy = _independence_offences(clean["independence"]) if clean else []
        attempts.append({"attempt": attempt, "offences": offences,
                         "independence_offences": lazy,
                         "ranked": len(clean["ranking"]) if clean else 0})
        if clean and lazy and attempt < len(RANK_TEMPERATURES):
            # Rejected for transcribing rather than judging. The retry has to
            # carry the reason, because re-asking the same question at a warmer
            # temperature only reshuffles the same shortcut. The rejected answer
            # is held anyway: if the retry comes back malformed, a weak ranking
            # with the audit attached is better than no review at all.
            rejected = clean
            log.warning("ranking attempt %s rejected as a transcription: %s", attempt, lazy)
            _stage(on_stage, "Rejecting a transcription and asking again",
                   attempt=attempt, reasons=lazy)
            last = attempt + 1 >= len(RANK_TEMPERATURES)
            prompt = base_prompt + CORRECTION.format(
                offences="\n".join(f"  - {o}" for o in lazy),
                final=FINAL_CORRECTION if last else "")
            continue
        if clean:
            if lazy:
                log.warning("ranking still reads as a transcription after a retry: %s", lazy)
            return {"ok": True, "result": clean, "attempts": attempts, "usage": usage,
                    "prompt_chars": len(prompt)}
        log.warning("ranking attempt %s unusable: %s", attempt, offences)

    if rejected:
        log.warning("falling back to the rejected first ranking, the retry was unusable")
        return {"ok": True, "result": rejected, "attempts": attempts, "usage": usage,
                "prompt_chars": len(prompt)}
    return {"ok": False, "error": "the ranking call did not produce a usable ordering",
            "attempts": attempts, "usage": usage, "prompt_chars": len(prompt)}


# ---------------------------------------------------------------------------
# The orchestration
# ---------------------------------------------------------------------------

def review_book_blocking(portfolio_id,
                         on_stage: Optional[Callable[[str, dict], None]] = None,
                         persist: bool = True, run_id: Optional[str] = None,
                         with_research: bool = True) -> dict:
    started = time.time()
    _stage(on_stage, "Reading the book", portfolio_id=portfolio_id)

    holdings = _book.current().holdings(portfolio_id)
    if not holdings:
        return {"ok": False, "stage": "book", "portfolio_id": portfolio_id,
                "error": "there are no positions in this portfolio to review"}

    book = weigh_book(holdings)
    _stage(on_stage, "Reading every position", of=len(holdings), done=0)

    gathered = gather_all(portfolio_id, holdings, on_stage, with_research)
    evidence = {g["ticker"]: g for g in gathered}

    rows, cash_rows, cash_tickers = [], [], set()
    for h in holdings:
        ticker = h["ticker"]
        g = evidence.get(ticker) or {}
        sig = build_signals(h, g.get("pack"), book["weights"].get(ticker) or {},
                            corpus=g.get("corpus"), research=g.get("research"))
        sig["evidence"] = g.get("evidence")
        sig["pack_age_hours"] = g.get("pack_age_hours")
        sig["has_thesis"] = bool(g.get("thesis"))
        sig["thesis_id"] = (g.get("thesis") or {}).get("thesis_id")
        rows.append(sig)
        if (h.get("asset_type") or "").lower() in CASH_TYPES:
            cash_rows.append(sig)
            cash_tickers.add(ticker)

    reused = [r["ticker"] for r in rows if (r.get("evidence") or "").startswith("reused")]
    built = [r["ticker"] for r in rows
             if r.get("evidence") and "fact pack" in r["evidence"] and "reused" not in r["evidence"]]
    log.info("book review: %s reused a thesis, %s needed a fact pack, %s cash",
             len(reused), len(built), len(cash_rows))

    rankable = [r for r in rows if r["ticker"] not in cash_tickers]
    if not rankable:
        return {"ok": False, "stage": "rank", "portfolio_id": portfolio_id,
                "error": "every line on this book is cash or currency, so there is nothing to rank"}

    outcome = run_ranking(book, rows, evidence, cash_rows, on_stage)
    if not outcome.get("ok"):
        return {"ok": False, "stage": "rank", "portfolio_id": portfolio_id,
                "error": outcome.get("error"), "attempts": outcome.get("attempts"),
                "elapsed_seconds": round(time.time() - started, 1)}

    _stage(on_stage, "Filing the review")
    ranked = outcome["result"]["ranking"]
    for entry in ranked:
        g = evidence.get(entry["ticker"]) or {}
        th = g.get("thesis") or {}
        entry["has_thesis"] = bool(th)
        entry["thesis_id"] = th.get("thesis_id")
        entry["thesis_stance"] = th.get("stance")
        entry["thesis_conviction"] = th.get("conviction")
        entry["evidence"] = g.get("evidence")

    review = {
        "ok": True,
        "portfolio_id": portfolio_id,
        "portfolio_name": next((p["name"] for p in _book.current().list_portfolios()
                                if p["id"] == portfolio_id), None),
        "created_at": _iso(),
        "book": {
            "total_value": book["total_value"],
            "position_count": book["position_count"],
            "by_class": book["by_class"],
            "concentration_top2_pct": book["concentration_top2_pct"],
            "top2": book["top2"],
            "cash_value": book["cash_value"],
            "cash_weight_pct": book["cash_weight_pct"],
            "concentrated": (book["concentration_top2_pct"] or 0) > CONCENTRATION_ALARM_PCT,
            "concentration_threshold_pct": CONCENTRATION_ALARM_PCT,
        },
        "ranking": ranked,
        "cash": [{
            "ticker": c["ticker"],
            "asset_type": c["asset_type"],
            "weight_pct": _round((c.get("position") or {}).get("weight_pct"), 2),
            "market_value": _round((c.get("position") or {}).get("market_value")),
            "unrealized_pnl_pct": _round((c.get("position") or {}).get("unrealized_pnl_pct"), 1),
            "note": "cash and currency are excluded from the upside ranking and counted in "
                    "every weight",
        } for c in cash_rows],
        "summary": outcome["result"]["summary"],
        "concentration_note": outcome["result"]["concentration_note"],
        "cash_note": outcome["result"]["cash_note"],
        # Carried onto the saved review so the reader can see whether the model
        # judged or transcribed, rather than having to trust a confident sheet.
        "independence": outcome["result"].get("independence"),
        "provenance": {
            "reused_thesis": reused,
            "built_fact_pack": built,
            "cash_excluded": [c["ticker"] for c in cash_rows],
            "model_calls": len([u for u in outcome.get("usage") or []]),
            "prompt_chars": outcome.get("prompt_chars"),
            "moon_targets_used": False,
            "holder_prose_used": False,
            "pack_max_age_hours": PACK_MAX_AGE_HOURS,
        },
        "models": {"rank": engine.deepseek_model()},
        "usage": outcome.get("usage"),
        "attempts": outcome.get("attempts"),
        "missing_tickers": outcome["result"].get("missing_tickers") or [],
        "elapsed_seconds": round(time.time() - started, 1),
    }

    if persist:
        try:
            review["review_id"] = save_review(review, run_id)
        except Exception as exc:
            log.exception("the review could not be filed")
            review["warnings"] = [f"the review ran but could not be filed: {exc}"]
    return review


