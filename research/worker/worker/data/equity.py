"""The stock researchers' typed data tools.

Sources:

- SEC EDGAR, free and primary: the ticker table, a company's submissions
  (filings list, SIC, exchange), XBRL company facts (fundamentals), filing
  documents (10-K, 10-Q, 8-K sections), Form 4 XML (insider trades) and full
  text search. Every call carries the declared User-Agent (the secret
  sec_user_agent) and keeps to 4 a second per host (HOST_INTERVAL), under
  SEC's 10 a second.
- FMP, the free key: the company profile (sector, industry, description).
  250 calls a day for the whole key, shared with the core's price loop and
  identity resolver through api_calls (worker/worker/quota.py): a call is
  made only while the day's count is under 230; a profile is cached a week.
- Yahoo's chart JSON, unofficial: price and history for the tickers being
  researched, cached, never the only basis of a score; the valuation
  multiples say which price they used.

No Finnhub, no Massive. Each tool returns compact sourced facts like the
crypto tools (data.result); a filing section is the one long text, cut at
SECTION_CHARS a page."""
from __future__ import annotations

import html
import math
import re
import statistics
import time
from datetime import date, datetime, timedelta, timezone
from typing import Any
from urllib.parse import quote, urlencode, urlparse

from . import DataUnavailable, Got, cache_dir, fact, get_json, get_text, key, result, rnd
from ..tools import REGISTRY, ToolContext, ToolSpec

SEC_WWW = "https://www.sec.gov"
SEC_DATA = "https://data.sec.gov"
SEC_EFTS = "https://efts.sec.gov/LATEST/search-index"
FMP_BASE = "https://financialmodelingprep.com"
YAHOO = "https://query1.finance.yahoo.com"
# Yahoo answers 429 to a User-Agent carrying "python" (the shared transport's
# default, probed 13 Oct 2026: 429 with it, 200 without), so its calls name
# Mandate without that token.
YAHOO_UA = "Mozilla/5.0 (compatible; mandate/0.2)"
YAHOO_SOURCE = "Yahoo Finance chart (unofficial)"
FMP_HISTORY_SOURCE = "FMP daily history"
HISTORY_TTL = 12 * 3600            # FMP's end of day history moves once a day

TICKERS_TTL = 24 * 3600
SUBMISSIONS_TTL = 3 * 3600
FACTS_TTL = 12 * 3600
FILING_TTL = 30 * 24 * 3600        # a filing never changes
PROFILE_TTL = 7 * 24 * 3600
CHART_TTL = 6 * 3600
SECTION_CHARS = 6000
FILING_TEXT_CAP = 12 * 1024 * 1024
FORM4_MAX = 20                     # Form 4 documents read per call

# 8-K item numbers in words (SEC Form 8-K General Instructions B).
ITEMS_8K = {
    "1.01": "material agreement entered", "1.02": "material agreement ended", "1.03": "bankruptcy or receivership",
    "1.05": "cybersecurity incident", "2.01": "acquisition or disposal completed", "2.02": "results of operations",
    "2.03": "new debt or obligation", "2.04": "obligation accelerated", "2.05": "exit or restructuring costs",
    "2.06": "material impairment", "3.01": "delisting notice or listing rule failure", "3.02": "unregistered share sale",
    "3.03": "rights of holders modified", "4.01": "auditor changed", "4.02": "past financials no longer reliable",
    "5.01": "change in control", "5.02": "director or officer change", "5.03": "charter or bylaws amended",
    "5.07": "shareholder vote", "7.01": "Regulation FD disclosure", "8.01": "other events", "9.01": "exhibits",
}
RISK_ITEMS_8K = {"1.03", "1.05", "2.04", "2.05", "2.06", "3.01", "4.01", "4.02"}
OWNERSHIP_FORMS = ("SC 13D", "SC 13D/A", "SC 13G", "SC 13G/A", "SCHEDULE 13D", "SCHEDULE 13D/A", "SCHEDULE 13G", "SCHEDULE 13G/A")


# --- plumbing ---------------------------------------------------------------

def sec_ua() -> str:
    """The SEC User-Agent line (secret sec_user_agent), or DataUnavailable."""
    ua = key("SEC_USER_AGENT")
    if not ua:
        raise DataUnavailable("SEC EDGAR needs the declared User-Agent (secret sec_user_agent, SEC_USER_AGENT_FILE); not "
                              "configured, so no filing data")
    return ua


def _sec_headers() -> dict[str, str]:
    return {"User-Agent": sec_ua(), "Accept-Encoding": "gzip, deflate"}


def _str(args: dict[str, Any], name: str, required: bool = True) -> str:
    v = str(args.get(name) or "").strip()
    if required and not v:
        raise DataUnavailable(f"{name} is required")
    return v


def _int(args: dict[str, Any], name: str, default: int, lo: int, hi: int) -> int:
    try:
        v = int(args.get(name) or default)
    except (TypeError, ValueError):
        v = default
    return max(lo, min(hi, v))


def norm_ticker(t: str) -> str:
    t = (t or "").strip().upper()
    if ":" in t:   # TICKER:XNAS
        t = t.split(":", 1)[0]
    return t


def pad_cik(cik: Any) -> str:
    try:
        return f"{int(str(cik).strip()):010d}"
    except (TypeError, ValueError):
        raise DataUnavailable(f"{cik!r} is not a CIK")


def trim_cik(cik: Any) -> str:
    return str(int(pad_cik(cik)))


def filing_url(cik: Any, accession: str, document: str | None) -> str:
    flat = (accession or "").replace("-", "")
    base = f"{SEC_WWW}/Archives/edgar/data/{trim_cik(cik)}/{flat}/"
    return base + document if document else base + f"{accession}-index.htm"


def _today() -> date:
    return datetime.now(timezone.utc).date()


async def ticker_table(ctx: ToolContext) -> tuple[dict[str, dict[str, Any]], Got]:
    g = await get_json(ctx, f"{SEC_WWW}/files/company_tickers_exchange.json", source="SEC EDGAR", ttl=TICKERS_TTL,
                       headers=_sec_headers())
    fields = (g.data or {}).get("fields") or []
    idx = {f: i for i, f in enumerate(fields)}
    table: dict[str, dict[str, Any]] = {}
    for row in (g.data or {}).get("data") or []:
        try:
            t = str(row[idx["ticker"]]).upper()
        except (KeyError, IndexError):
            continue
        if t and t not in table:
            table[t] = {"cik": row[idx["cik"]], "name": row[idx.get("name", 1)], "exchange": row[idx["exchange"]] if "exchange" in idx else None}
    return table, g


async def lookup(ctx: ToolContext, ticker: str) -> tuple[str, dict[str, Any], Got]:
    """(ticker, its table row, the table's Got) or DataUnavailable."""
    t = norm_ticker(ticker)
    if not t:
        raise DataUnavailable("ticker is required")
    table, g = await ticker_table(ctx)
    row = table.get(t) or table.get(t.replace(".", "-"))
    if row is None:
        raise DataUnavailable(f"SEC EDGAR lists no company with ticker {t} (not a US filer, a fund, or a typo)")
    return t, row, g


async def submissions(ctx: ToolContext, cik: Any) -> Got:
    return await get_json(ctx, f"{SEC_DATA}/submissions/CIK{pad_cik(cik)}.json", source="SEC EDGAR", ttl=SUBMISSIONS_TTL,
                          headers=_sec_headers(), errors={404: f"SEC EDGAR has no submissions record for CIK {cik}"})


def recent_filings(subs: dict[str, Any], forms: set[str] | None = None, days: int | None = None) -> list[dict[str, Any]]:
    """The submissions record's recent filings as rows, newest first."""
    r = ((subs.get("filings") or {}).get("recent") or {})
    out: list[dict[str, Any]] = []
    cutoff = _today() - timedelta(days=days) if days else None
    keys = ("accessionNumber", "filingDate", "reportDate", "form", "items", "primaryDocument", "primaryDocDescription")
    cols = {k: r.get(k) or [] for k in keys}
    for i, form in enumerate(cols["form"]):
        if forms and form.upper() not in forms:
            continue
        filed = cols["filingDate"][i] if i < len(cols["filingDate"]) else ""
        if cutoff:
            try:
                if date.fromisoformat(filed) < cutoff:
                    continue
            except ValueError:
                continue
        at = lambda k: cols[k][i] if i < len(cols[k]) else ""  # noqa: E731
        out.append({"form": form, "filed": filed, "report_date": at("reportDate") or None, "accession": at("accessionNumber"),
                    "document": at("primaryDocument"), "items": at("items") or None})
    out.sort(key=lambda x: x["filed"], reverse=True)
    return out


def items_words(items: str | None) -> list[str]:
    return [f"{n} {ITEMS_8K[n]}" if n in ITEMS_8K else n for n in (x.strip() for x in (items or "").split(",")) if n]


async def fmp_profile(ctx: ToolContext, ticker: str) -> tuple[dict[str, Any] | None, Got | None, str | None]:
    """FMP's profile, counted against the shared day. (row, got, why not)."""
    k = key("FMP_API_KEY")
    if not k:
        return None, None, "FMP key not configured (secret fmp_api_key)"
    from .. import quota
    url = f"{FMP_BASE}/stable/profile?symbol={quote(ticker)}&apikey={quote(k)}"
    from . import _cache_key, _disk_read
    ck = _cache_key("GET", url, None)
    if not ctx.replay and _disk_read(ck, PROFILE_TTL) is None and ck not in ctx.memo:
        ok, n = quota.take(quota.FMP, quota.FMP_CEILING, ctx.conn)
        if not ok:
            return None, None, (f"FMP's shared daily allowance is used ({n} of {quota.FMP_CEILING} calls Mandate allows itself "
                                f"of the free {quota.FMP_DAILY_LIMIT}); the profile waits for tomorrow (UTC)")
    try:
        g = await get_json(ctx, url, source="FMP", ttl=PROFILE_TTL,
                           errors={402: f"FMP's free plan does not cover {ticker}'s profile", 401: "FMP refused the key"})
    except DataUnavailable as exc:
        return None, None, str(exc)
    rows = g.data if isinstance(g.data, list) else []
    return (rows[0] if rows else None), g, None if rows else f"FMP has no profile for {ticker}"


async def company_facts(ctx: ToolContext, cik: Any) -> Got:
    return await get_json(ctx, f"{SEC_DATA}/api/xbrl/companyfacts/CIK{pad_cik(cik)}.json", source="SEC EDGAR XBRL", ttl=FACTS_TTL,
                          headers=_sec_headers(), errors={404: f"SEC has no XBRL company facts for CIK {cik} (a fund or a new filer)"})


async def yahoo_chart(ctx: ToolContext, ticker: str, rng: str = "1y", interval: str = "1d") -> Got:
    return await get_json(ctx, f"{YAHOO}/v8/finance/chart/{quote(ticker)}?range={rng}&interval={interval}",
                          source=YAHOO_SOURCE, ttl=CHART_TTL, headers={"User-Agent": YAHOO_UA},
                          errors={404: f"Yahoo has no chart for {ticker}", 429: "Yahoo is rate limiting"})


async def fmp_history(ctx: ToolContext, ticker: str, years: int = 5) -> tuple[Got | None, str | None]:
    """FMP's end of day history (stable/historical-price-eod/full, on the
    free plan for US listings), counted against the shared day like the
    profile: one call per ticker a day serves the 1 year technicals and the
    5 year own history. (got, why not)."""
    k = key("FMP_API_KEY")
    if not k:
        return None, "FMP key not configured (secret fmp_api_key)"
    from .. import quota
    start = (_today() - timedelta(days=366 * years)).isoformat()
    url = f"{FMP_BASE}/stable/historical-price-eod/full?symbol={quote(ticker)}&from={start}&apikey={quote(k)}"
    from . import _cache_key, _disk_read
    ck = _cache_key("GET", url, None)
    if not ctx.replay and _disk_read(ck, HISTORY_TTL) is None and ck not in ctx.memo:
        ok, n = quota.take(quota.FMP, quota.FMP_CEILING, ctx.conn)
        if not ok:
            return None, f"FMP's shared daily allowance is used ({n} of {quota.FMP_CEILING}); its price history waits for tomorrow (UTC)"
    try:
        g = await get_json(ctx, url, source=FMP_HISTORY_SOURCE, ttl=HISTORY_TTL,
                           errors={402: f"FMP's free plan does not cover {ticker}'s price history", 401: "FMP refused the key"})
    except DataUnavailable as exc:
        return None, str(exc)
    if not fmp_series(g.data)["close"]:
        return None, f"FMP has no price history for {ticker}"
    return g, None


def fmp_series(rows: Any) -> dict[str, Any]:
    """FMP's end of day rows (newest first) in chart_series' shape, oldest
    first, timestamps at UTC midnight; meta empty (no live quote)."""
    out: list[tuple[int, float, float, float, float]] = []
    for r in rows if isinstance(rows, list) else []:
        try:
            c = float(r["close"])
            t = int(datetime.fromisoformat(str(r["date"])[:10]).replace(tzinfo=timezone.utc).timestamp())
        except (KeyError, TypeError, ValueError):
            continue
        h, lo = r.get("high"), r.get("low")
        out.append((t, c, float(h) if h is not None else c, float(lo) if lo is not None else c, float(r.get("volume") or 0)))
    out.sort()
    return {"meta": {}, "t": [x[0] for x in out], "close": [x[1] for x in out], "high": [x[2] for x in out],
            "low": [x[3] for x in out], "volume": [x[4] for x in out]}


def _last_years(s: dict[str, Any], years: float) -> dict[str, Any]:
    if not s["t"]:
        return s
    cut = s["t"][-1] - years * 365.25 * 86400
    i = next((n for n, t in enumerate(s["t"]) if t >= cut), 0)
    return {"meta": s["meta"], **{k: s[k][i:] for k in ("t", "close", "high", "low", "volume")}}


def _month_ends(s: dict[str, Any]) -> dict[str, Any]:
    """Daily rows to the last trading day of each month (Yahoo's 1mo shape, roughly)."""
    keep: dict[str, int] = {}
    for i, t in enumerate(s["t"]):
        keep[time.strftime("%Y-%m", time.gmtime(t))] = i
    idx = sorted(keep.values())
    return {"meta": s["meta"], **{k: [s[k][i] for i in idx] for k in ("t", "close", "high", "low", "volume")}}


async def daily_history(ctx: ToolContext, ticker: str, years: int = 1, monthly: bool = False
                        ) -> tuple[dict[str, Any] | None, Got | None, str, str | None]:
    """Price history: Yahoo's chart first (cached; a 429 is retried politely,
    then Yahoo is left alone for a while), FMP's end of day history when
    Yahoo has none. (series, got, source words, why not)."""
    try:
        g = await yahoo_chart(ctx, ticker, f"{years}y", "1mo" if monthly else "1d")
        s = chart_series(g.data)
        if s["close"]:
            return s, g, YAHOO_SOURCE, None
        yahoo_why = f"Yahoo has no prices for {ticker}"
    except DataUnavailable as exc:
        yahoo_why = str(exc).rstrip(".")
    fg, fmp_why = await fmp_history(ctx, ticker)
    if fg is None:
        return None, None, "", f"{yahoo_why}, and FMP had none either ({fmp_why})"
    s = _last_years(fmp_series(fg.data), years)
    return (_month_ends(s) if monthly else s), fg, FMP_HISTORY_SOURCE, None


# --- XBRL arithmetic (pure; tested on recorded shapes) ------------------------

REVENUE_TAGS = ("RevenueFromContractWithCustomerExcludingAssessedTax", "Revenues", "SalesRevenueNet",
                "RevenueFromContractWithCustomerIncludingAssessedTax")
TAGS = {
    "gross_profit": ("GrossProfit",),
    "operating_income": ("OperatingIncomeLoss",),
    "net_income": ("NetIncomeLoss", "ProfitLoss"),
    "cfo": ("NetCashProvidedByUsedInOperatingActivities",),
    "capex": ("PaymentsToAcquirePropertyPlantAndEquipment", "PaymentsToAcquireProductiveAssets"),
    "sbc": ("ShareBasedCompensation", "AllocatedShareBasedCompensationExpense"),
    "diluted_shares": ("WeightedAverageNumberOfDilutedSharesOutstanding",),
}
INSTANT = {
    "cash": ("CashAndCashEquivalentsAtCarryingValue", "CashCashEquivalentsRestrictedCashAndRestrictedCashEquivalents"),
    "short_investments": ("ShortTermInvestments", "MarketableSecuritiesCurrent", "AvailableForSaleSecuritiesDebtSecuritiesCurrent"),
    "long_term_debt": ("LongTermDebtNoncurrent", "LongTermDebt"),
    "current_debt": ("LongTermDebtCurrent", "DebtCurrent", "ShortTermBorrowings"),
}


def _days(a: str, b: str) -> int:
    try:
        return (date.fromisoformat(b) - date.fromisoformat(a)).days
    except (TypeError, ValueError):
        return -1


def _entries(facts: dict[str, Any], tags: tuple[str, ...], ns: str = "us-gaap", unit: str = "USD") -> list[dict[str, Any]]:
    """The first tag that has entries, its entries in the unit."""
    block = ((facts.get("facts") or {}).get(ns) or {})
    for tag in tags:
        units = (block.get(tag) or {}).get("units") or {}
        rows = units.get(unit) or (next(iter(units.values())) if units else None)
        if rows:
            return [dict(r, tag=tag) for r in rows if isinstance(r.get("val"), (int, float))]
    return []


def annual(rows: list[dict[str, Any]], years: int = 5) -> list[dict[str, Any]]:
    """Full fiscal years from 10-K filings, newest first, one per period end
    (the latest filed wins, so a restatement replaces the original)."""
    by_end: dict[str, dict[str, Any]] = {}
    for r in rows:
        if r.get("form") not in ("10-K", "10-K/A", "20-F", "40-F") or not r.get("start"):
            continue
        if not 350 <= _days(r["start"], r["end"]) <= 380:
            continue
        had = by_end.get(r["end"])
        if had is None or (r.get("filed") or "") > (had.get("filed") or ""):
            by_end[r["end"]] = r
    return sorted(by_end.values(), key=lambda r: r["end"], reverse=True)[:years]


def ttm(rows: list[dict[str, Any]]) -> tuple[float | None, str | None, str | None]:
    """Trailing twelve months of a flow: the last fiscal year, plus this
    year's year-to-date, less last year's matching year-to-date. (value, as
    of the period end, filed)."""
    years = annual(rows, 1)
    if not years:
        return None, None, None
    fy = years[0]
    ytd = [r for r in rows if r.get("form") in ("10-Q", "10-Q/A") and r.get("start") and r["end"] > fy["end"]
           and _days(r["start"], r["end"]) > 60]
    if not ytd:
        return float(fy["val"]), fy["end"], fy.get("filed")
    cur = max(ytd, key=lambda r: (r["end"], _days(r["start"], r["end"]), r.get("filed") or ""))
    span = _days(cur["start"], cur["end"])
    prev = [r for r in rows if r.get("start") and abs(_days(r["end"], cur["end"]) - 365) <= 10 and abs(_days(r["start"], r["end"]) - span) <= 10]
    if not prev:
        return float(fy["val"]), fy["end"], fy.get("filed")
    p = max(prev, key=lambda r: r.get("filed") or "")
    return float(fy["val"]) + float(cur["val"]) - float(p["val"]), cur["end"], cur.get("filed")


def latest_instant(rows: list[dict[str, Any]]) -> dict[str, Any] | None:
    inst = [r for r in rows if not r.get("start")]
    return max(inst, key=lambda r: (r["end"], r.get("filed") or "")) if inst else None


def financials(facts: dict[str, Any]) -> dict[str, Any]:
    """Revenue, margins, cash flow, balance sheet and shares from XBRL
    company facts: the last five fiscal years and the trailing twelve months."""
    out: dict[str, Any] = {"annual": [], "ttm": {}, "instant": {}}
    rev = _entries(facts, REVENUE_TAGS)
    series = {"revenue": rev, **{k: _entries(facts, v, unit="shares" if k == "diluted_shares" else "USD") for k, v in TAGS.items()}}
    years = annual(rev)
    for y in years:
        row: dict[str, Any] = {"fiscal_year_end": y["end"], "filed": y.get("filed"), "revenue": y["val"]}
        for k, rows in series.items():
            if k == "revenue":
                continue
            m = next((r for r in annual(rows, 10) if r["end"] == y["end"]), None)
            row[k] = m["val"] if m else None
        if row.get("cfo") is not None and row.get("capex") is not None:
            row["fcf"] = row["cfo"] - row["capex"]
        for k in ("gross_profit", "operating_income", "net_income", "fcf"):
            if row.get(k) is not None and row["revenue"]:
                row[f"{k}_margin_pct"] = row[k] / row["revenue"] * 100
        out["annual"].append(row)
    for i, row in enumerate(out["annual"][:-1]):
        prev = out["annual"][i + 1]
        if prev.get("revenue"):
            row["revenue_growth_pct"] = (row["revenue"] - prev["revenue"]) / abs(prev["revenue"]) * 100
        if row.get("diluted_shares") and prev.get("diluted_shares"):
            row["share_count_change_pct"] = (row["diluted_shares"] - prev["diluted_shares"]) / prev["diluted_shares"] * 100
    for k, rows in series.items():
        if k == "diluted_shares":
            continue
        v, end, filed = ttm(rows)
        if v is not None:
            out["ttm"][k] = {"value": v, "as_of": end, "filed": filed}
    if out["ttm"].get("cfo") and out["ttm"].get("capex"):
        out["ttm"]["fcf"] = {"value": out["ttm"]["cfo"]["value"] - out["ttm"]["capex"]["value"], "as_of": out["ttm"]["cfo"]["as_of"],
                             "filed": out["ttm"]["cfo"]["filed"]}
    for k, tags in INSTANT.items():
        r = latest_instant(_entries(facts, tags))
        if r:
            out["instant"][k] = {"value": r["val"], "as_of": r["end"], "filed": r.get("filed")}
    so = latest_instant(_entries(facts, ("EntityCommonStockSharesOutstanding",), ns="dei", unit="shares"))
    if so:
        out["instant"]["shares_outstanding"] = {"value": so["val"], "as_of": so["end"], "filed": so.get("filed")}
    if len(years) >= 4 and years[3].get("val"):
        a, b = float(years[0]["val"]), float(years[3]["val"])
        if a > 0 and b > 0:
            out["revenue_cagr_3y_pct"] = ((a / b) ** (1 / 3) - 1) * 100
    return out


def chart_series(data: dict[str, Any]) -> dict[str, Any]:
    """Yahoo chart JSON as aligned lists (timestamps, close, high, low,
    volume), gaps dropped, and its meta."""
    res = (((data or {}).get("chart") or {}).get("result") or [None])[0] or {}
    q = (((res.get("indicators") or {}).get("quote") or [{}])[0]) or {}
    ts = res.get("timestamp") or []
    rows = []
    for i, t in enumerate(ts):
        c = (q.get("close") or [None] * len(ts))[i] if i < len(q.get("close") or []) else None
        if c is None:
            continue
        h = (q.get("high") or [])[i] if i < len(q.get("high") or []) else None
        lo = (q.get("low") or [])[i] if i < len(q.get("low") or []) else None
        v = (q.get("volume") or [])[i] if i < len(q.get("volume") or []) else None
        rows.append((t, float(c), float(h) if h is not None else float(c), float(lo) if lo is not None else float(c), float(v or 0)))
    return {"meta": res.get("meta") or {}, "t": [r[0] for r in rows], "close": [r[1] for r in rows], "high": [r[2] for r in rows],
            "low": [r[3] for r in rows], "volume": [r[4] for r in rows]}


def technicals(stock: dict[str, Any], bench: dict[str, Any] | None) -> dict[str, Any]:
    """Moving averages, the 52 week range, relative strength against the
    benchmark (SPY), ATR and dollar volume, in code (no model)."""
    c, h, lo, v = stock["close"], stock["high"], stock["low"], stock["volume"]
    out: dict[str, Any] = {"points": len(c)}
    if not c:
        return out
    last = c[-1]
    out["price"] = last
    out["as_of"] = time.strftime("%Y-%m-%d", time.gmtime(stock["t"][-1])) if stock["t"] else None
    for n in (50, 200):
        if len(c) >= n:
            sma = sum(c[-n:]) / n
            out[f"sma_{n}"] = sma
            out[f"vs_sma_{n}_pct"] = (last - sma) / sma * 100
    year = c[-252:]
    out["high_52w"], out["low_52w"] = max(h[-252:]), min(lo[-252:])
    out["from_high_52w_pct"] = (last - out["high_52w"]) / out["high_52w"] * 100
    out["from_low_52w_pct"] = (last - out["low_52w"]) / out["low_52w"] * 100 if out["low_52w"] else None
    for days, name in ((63, "3m"), (len(year) - 1, "12m")):
        if days > 0 and len(c) > days:
            ret = (last / c[-1 - days] - 1) * 100
            out[f"return_{name}_pct"] = ret
            if bench and len(bench["close"]) > days:
                b = (bench["close"][-1] / bench["close"][-1 - days] - 1) * 100
                out[f"vs_benchmark_{name}_pct"] = ret - b
    if len(c) >= 15:
        trs = [max(h[i] - lo[i], abs(h[i] - c[i - 1]), abs(lo[i] - c[i - 1])) for i in range(len(c) - 14, len(c))]
        out["atr_14_pct"] = sum(trs) / 14 / last * 100
    if len(c) >= 20:
        out["dollar_volume_20d"] = sum(c[i] * v[i] for i in range(len(c) - 20, len(c))) / 20
    if len(c) >= 21:
        rets = [math.log(c[i] / c[i - 1]) for i in range(len(c) - 20, len(c)) if c[i - 1] > 0]
        if len(rets) > 2:
            out["volatility_20d_annual_pct"] = statistics.pstdev(rets) * math.sqrt(252) * 100
    return out


def form4_parse(xml: str) -> dict[str, Any]:
    """One Form 4: the reporting owner's role, its open market buys (code P)
    and sales (S) with shares and value, other codes counted, and whether a
    10b5-1 plan is declared. The owner's name is left out: the role is what
    the research needs, and the filing link has the rest."""
    def tag(block: str, name: str) -> str | None:
        m = re.search(rf"<{name}>\s*(?:<value>)?\s*([^<]*?)\s*(?:</value>)?\s*</{name}>", block, re.S)
        return m.group(1).strip() if m else None
    rel = re.search(r"<reportingOwnerRelationship>(.*?)</reportingOwnerRelationship>", xml, re.S)
    rb = rel.group(1) if rel else ""
    role = []
    if (tag(rb, "isDirector") or "").lower() in ("1", "true"):
        role.append("director")
    if (tag(rb, "isOfficer") or "").lower() in ("1", "true"):
        role.append(tag(rb, "officerTitle") or "officer")
    if (tag(rb, "isTenPercentOwner") or "").lower() in ("1", "true"):
        role.append("10% owner")
    if (tag(rb, "isOther") or "").lower() in ("1", "true"):
        role.append(tag(rb, "otherText") or "other")
    plan = (tag(xml, "aff10b5One") or "").lower() in ("1", "true") or "10b5-1" in xml
    out = {"role": ", ".join(role) or "unknown", "plan_10b5_1": plan, "buys": [], "sales": [], "other_codes": {}}
    for block in re.findall(r"<nonDerivativeTransaction>(.*?)</nonDerivativeTransaction>", xml, re.S):
        code = (tag(block, "transactionCode") or "").upper()
        try:
            shares = float(tag(block, "transactionShares") or 0)
        except ValueError:
            shares = 0.0
        try:
            price = float(tag(block, "transactionPricePerShare") or 0)
        except ValueError:
            price = 0.0
        when = tag(block, "transactionDate")
        if code == "P":
            out["buys"].append({"date": when, "shares": shares, "price": price, "value": shares * price})
        elif code == "S":
            out["sales"].append({"date": when, "shares": shares, "price": price, "value": shares * price})
        elif code:
            out["other_codes"][code] = out["other_codes"].get(code, 0) + 1
    return out


def html_text(body: str) -> str:
    """A filing's HTML as plain text: inline XBRL headers, scripts and styles
    dropped, tags to spaces, entities decoded, blank runs folded."""
    body = re.sub(r"<ix:header>.*?</ix:header>", " ", body, flags=re.S | re.I)
    body = re.sub(r"<(script|style)[^>]*>.*?</\1>", " ", body, flags=re.S | re.I)
    body = re.sub(r"<br\s*/?>|</(p|div|tr|li|h\d)>", "\n", body, flags=re.I)
    body = re.sub(r"<[^>]+>", " ", body)
    body = html.unescape(body).replace("\xa0", " ")
    body = re.sub(r"[ \t\r\f\v]+", " ", body)
    body = re.sub(r"\n\s*\n+", "\n", body)
    return body.strip()


ITEM_TITLES = {"1": "Business", "1A": "Risk Factors", "1B": "Unresolved Staff Comments", "1C": "Cybersecurity", "2": "Properties",
               "3": "Legal Proceedings", "5": "Market for Registrant", "7": "Management's Discussion and Analysis",
               "7A": "Quantitative and Qualitative Disclosures About Market Risk", "8": "Financial Statements", "9A": "Controls and Procedures"}


def section(text: str, item: str) -> str | None:
    """One item of a 10-K or 10-Q (Item 1, 1A, 2, 7, 7A, ...) or of an 8-K
    (2.02, 5.02, ...): of every heading for the item, the one followed by
    the most text before the next item heading (the table of contents lists
    every heading too, with nothing between them)."""
    item = item.strip().upper().removeprefix("ITEM").strip().rstrip(".")
    if not item:
        return None
    heads = list(re.finditer(rf"\bItem\s*{re.escape(item)}\s*[\.:\-—–]?\s", text, re.I))
    nxt = re.compile(r"\bItem\s*\d{1,2}(?:\.\d{2})?[A-C]?\s*[\.:\-—–]?\s", re.I)
    best, span = None, 0
    for h in heads:
        m = nxt.search(text, h.end() + 1)
        end = m.start() if m else len(text)
        # an item that is followed by its own number again (1 then 1A) is a heading pair: keep going
        while m and re.match(rf"Item\s*{re.escape(item)}\b", m.group(0), re.I):
            m = nxt.search(text, m.end())
            end = m.start() if m else len(text)
        if end - h.start() > span:
            best, span = text[h.start():end], end - h.start()
    return best.strip() if best and span > 80 else None


# --- the tools ----------------------------------------------------------------

async def company_profile(ctx: ToolContext, args: dict[str, Any]) -> str:
    t, row, tg = await lookup(ctx, _str(args, "ticker"))
    cik = trim_cik(row["cik"])
    facts = [fact("cik", cik, "id", None, tg), fact("legal_name", row.get("name"), "text", None, tg),
             fact("exchange", row.get("exchange"), "text", None, tg, "EDGAR's exchange for the ticker")]
    notes: list[str] = []
    try:
        sg = await submissions(ctx, cik)
        s = sg.data or {}
        facts += [fact("legal_name", s.get("name"), "text", None, sg), fact("sic", s.get("sic"), "code", None, sg, s.get("sicDescription")),
                  fact("entity_type", s.get("entityType"), "text", None, sg), fact("filer_category", s.get("category"), "text", None, sg),
                  fact("fiscal_year_end", f"{s['fiscalYearEnd'][:2]}-{s['fiscalYearEnd'][2:]}" if len(s.get("fiscalYearEnd") or "") == 4 else None,
                       "MM-DD", None, sg),
                  fact("state_of_incorporation", s.get("stateOfIncorporation"), "text", None, sg)]
        former = [f.get("name") for f in s.get("formerNames") or [] if f.get("name")]
        if former:
            facts.append(fact("former_names", "; ".join(former[:4]), "text", None, sg))
        if (s.get("sic") or "") == "6770":
            notes.append("SIC 6770 is a blank check company (a SPAC or shell): no operating business to value yet")
    except DataUnavailable as exc:
        notes.append(f"submissions: {exc}")
    p, pg, why = await fmp_profile(ctx, t)
    if p and pg:
        facts += [fact("sector", p.get("sector"), "text", None, pg), fact("industry", p.get("industry"), "text", None, pg),
                  fact("employees", p.get("fullTimeEmployees"), "people", None, pg), fact("ipo_date", p.get("ipoDate"), "date", None, pg),
                  fact("is_etf_or_fund", bool(p.get("isEtf") or p.get("isFund")), "flag", None, pg),
                  fact("market_cap_fmp", p.get("marketCap"), "USD", None, pg, "FMP's figure; valuation computes its own from SEC shares"),
                  fact("description", (p.get("description") or "")[:600] or None, "text", None, pg, "FMP's summary, cut at 600 characters")]
    elif why:
        notes.append(f"sector and industry: {why}")
    notes.append(f"EDGAR company page: https://www.sec.gov/edgar/browse/?CIK={cik}")
    return result("company_profile", t, facts, None, notes)


async def sec_filings(ctx: ToolContext, args: dict[str, Any]) -> str:
    t, row, _ = await lookup(ctx, _str(args, "ticker"))
    forms_arg = args.get("forms") or ["10-K", "10-Q", "8-K"]
    if isinstance(forms_arg, str):
        forms_arg = [f.strip() for f in forms_arg.split(",")]
    forms = {str(f).strip().upper() for f in forms_arg if str(f).strip()}
    days = _int(args, "days", 365, 7, 3650)
    sg = await submissions(ctx, row["cik"])
    rows = recent_filings(sg.data or {}, forms, days)
    top = _int(args, "top", 15, 1, 40)
    out = []
    for r in rows[:top]:
        d = {"form": r["form"], "filed": r["filed"], "period": r["report_date"], "url": filing_url(row["cik"], r["accession"], r["document"]),
             "source_url": sg.url, "retrieved_at": sg.fetched_at}
        if r["items"]:
            d["items"] = items_words(r["items"])
        out.append(d)
    facts = [fact("filings_found", len(rows), "filings", None, sg, f"forms {', '.join(sorted(forms))} in the last {days} days")]
    risky = [r for r in rows if r["form"].startswith("8-K") and set((r["items"] or "").split(",")) & RISK_ITEMS_8K]
    if risky:
        facts.append(fact("risk_8k_items", "; ".join(f"{r['filed']} {', '.join(items_words(r['items']))}" for r in risky[:4]), "text", None, sg,
                          "8-K items that usually mean trouble (restructuring, impairment, delisting notice, auditor change, non-reliance)"))
    nt = [r for r in recent_filings(sg.data or {}, {"NT 10-K", "NT 10-Q"}, 365)]
    if nt:
        facts.append(fact("late_filing_notices_12m", len(nt), "filings", None, sg, "NT 10-K or NT 10-Q: a report filed late"))
    return result("sec_filings", t, facts, out, ["url is the filing's main document; sec_filing_section(url, item) reads one item of it"])


async def sec_filing_section(ctx: ToolContext, args: dict[str, Any]) -> str:
    url = _str(args, "url")
    host = (urlparse(url).hostname or "").lower()
    if host != "www.sec.gov" or "/Archives/edgar/data/" not in url:
        raise DataUnavailable("url must be a filing document under https://www.sec.gov/Archives/edgar/data/ (from sec_filings)")
    item = _str(args, "item", required=False) or "1A"
    page = _int(args, "page", 1, 1, 40)
    import hashlib
    store = cache_dir() / "sec_text" / (hashlib.sha256(url.encode()).hexdigest() + ".txt")
    fetched_at = None
    try:
        text = store.read_text()
        fetched_at = time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(store.stat().st_mtime))
    except OSError:
        g = await get_text(ctx, url, source="SEC EDGAR", ttl=FILING_TTL, headers=_sec_headers(), text_cap=FILING_TEXT_CAP,
                           errors={404: "SEC has no document at this URL; take the url from sec_filings"})
        text = html_text(g.text)
        fetched_at = g.fetched_at
        try:
            store.parent.mkdir(parents=True, exist_ok=True)
            store.write_text(text)
        except OSError:
            pass
    body = section(text, item)
    whole = False
    if body is None:
        # an exhibit (a press release) or a short filing has no item headings: page the whole text
        body, whole = text, True
    pages = max(1, math.ceil(len(body) / SECTION_CHARS))
    page = min(page, pages)
    chunk = body[(page - 1) * SECTION_CHARS: page * SECTION_CHARS]
    head = (f"[sec_filing_section: Item {item}{' (no such heading: the whole document; a 10-K has 1, 1A, 7, 7A, a 10-Q 2 and 1A)' if whole else ''}, page {page} of {pages}, "
            f"{len(body)} characters; source_url {url}; retrieved_at {fetched_at}; reliability primary. Cite the URL and quote "
            f"the words you rely on. Ask for page={page + 1} for more.]\n" if page < pages else
            f"[sec_filing_section: Item {item}{' (whole document)' if whole else ''}, page {page} of {pages}, {len(body)} characters; "
            f"source_url {url}; retrieved_at {fetched_at}; reliability primary.]\n")
    return head + chunk


async def company_financials(ctx: ToolContext, args: dict[str, Any]) -> str:
    t, row, _ = await lookup(ctx, _str(args, "ticker"))
    g = await company_facts(ctx, row["cik"])
    fin = financials(g.data or {})
    if not fin["annual"] and not fin["ttm"]:
        raise DataUnavailable(f"SEC's XBRL facts for {t} carry no revenue; it may report under IFRS (20-F) or be a fund")
    facts = []
    for k in ("revenue", "gross_profit", "operating_income", "net_income", "cfo", "capex", "fcf", "sbc"):
        v = fin["ttm"].get(k)
        if v:
            facts.append(fact(f"{k}_ttm", v["value"], "USD", v["as_of"], g, f"filed {v['filed']}; trailing twelve months, computed"))
    rev = fin["ttm"].get("revenue", {}).get("value")
    for k in ("gross_profit", "operating_income", "fcf"):
        v = fin["ttm"].get(k)
        if v and rev:
            facts.append(fact(f"{k}_margin_ttm", v["value"] / rev * 100, "percent", v["as_of"], g, "computed"))
    for k, v in fin["instant"].items():
        facts.append(fact(k, v["value"], "shares" if k == "shares_outstanding" else "USD", v["as_of"], g, f"filed {v['filed']}"))
    if fin.get("revenue_cagr_3y_pct") is not None:
        facts.append(fact("revenue_cagr_3y", fin["revenue_cagr_3y_pct"], "percent", fin["annual"][0]["fiscal_year_end"], g, "computed"))
    rows = []
    for y in fin["annual"]:
        r = {"fiscal_year_end": y["fiscal_year_end"], "filed": y["filed"], "source_url": g.url, "retrieved_at": g.fetched_at}
        for k in ("revenue", "revenue_growth_pct", "gross_profit_margin_pct", "operating_income_margin_pct", "net_income", "fcf",
                  "fcf_margin_pct", "sbc", "diluted_shares", "share_count_change_pct"):
            if y.get(k) is not None:
                r[k] = rnd(y[k], 4)
        rows.append(r)
    notes = ["as_of is the period end; filed is when SEC received it (use filed for what was known when)",
             "rows are fiscal years from 10-K filings, newest first"]
    return result("company_financials", t, facts, rows, notes)


async def _price(ctx: ToolContext, t: str) -> tuple[float | None, Got | None, dict[str, Any] | None, str]:
    s, g, src, _ = await daily_history(ctx, t, 1)
    if s is None:
        return None, None, None, ""
    p = s["meta"].get("regularMarketPrice") or (s["close"][-1] if s["close"] else None)
    return (float(p) if p else None), g, s, src


async def valuation(ctx: ToolContext, args: dict[str, Any]) -> str:
    t, row, _ = await lookup(ctx, _str(args, "ticker"))
    g = await company_facts(ctx, row["cik"])
    fin = financials(g.data or {})
    price, pg, _, psrc = await _price(ctx, t)
    notes: list[str] = []
    if price is None:
        raise DataUnavailable(f"no price for {t} (neither Yahoo's chart nor FMP's history answered); valuation needs one. "
                              "Use company_financials alone")
    shares = (fin["instant"].get("shares_outstanding") or {}).get("value")
    if not shares and fin["annual"]:
        shares = fin["annual"][0].get("diluted_shares")
        notes.append("shares: diluted weighted average from the last 10-K (no cover page count)")
    if not shares:
        raise DataUnavailable(f"SEC's XBRL facts carry no share count for {t}")
    cash = sum((fin["instant"].get(k) or {}).get("value") or 0 for k in ("cash", "short_investments"))
    debt = sum((fin["instant"].get(k) or {}).get("value") or 0 for k in ("long_term_debt", "current_debt"))
    mcap = price * shares
    ev = mcap + debt - cash
    pword = ("Yahoo chart regularMarketPrice (unofficial; a quote, not a filing)" if psrc == YAHOO_SOURCE
             else "FMP end of day close (the last trading day's close, not a live quote)")
    facts = [fact("price", price, "USD", None, pg, pword),
             fact("market_cap", mcap, "USD", None, g, "computed: price x SEC shares outstanding"),
             fact("net_cash", cash - debt, "USD", (fin["instant"].get("cash") or {}).get("as_of"), g, "computed: cash and short term investments less debt"),
             fact("enterprise_value", ev, "USD", None, g, "computed: market cap + debt - cash")]
    ttm_ = {k: (fin["ttm"].get(k) or {}).get("value") for k in ("revenue", "net_income", "fcf", "operating_income")}
    if ttm_["revenue"]:
        facts += [fact("price_to_sales", mcap / ttm_["revenue"], "x", None, g, "computed on TTM revenue"),
                  fact("ev_to_sales", ev / ttm_["revenue"], "x", None, g, "computed on TTM revenue")]
    if ttm_["fcf"] and ttm_["fcf"] > 0:
        facts += [fact("price_to_fcf", mcap / ttm_["fcf"], "x", None, g, "computed on TTM free cash flow"),
                  fact("fcf_yield", ttm_["fcf"] / mcap * 100, "percent", None, g, "computed")]
    if ttm_["net_income"] and ttm_["net_income"] > 0:
        facts.append(fact("price_to_earnings", mcap / ttm_["net_income"], "x", None, g, "computed on TTM net income"))
    elif ttm_["net_income"] is not None:
        notes.append("TTM net income is negative: no P/E")
    if ttm_["operating_income"] and ttm_["operating_income"] > 0:
        facts.append(fact("ev_to_operating_income", ev / ttm_["operating_income"], "x", None, g, "computed"))
    # the company's own history: P/S at each fiscal year end on that year's revenue
    ms, mg, msrc, mwhy = await daily_history(ctx, t, 5, monthly=True)
    if ms is None:
        notes.append(f"own history: {mwhy}")
    else:
        hist = []
        for y in fin["annual"]:
            end = datetime.fromisoformat(y["fiscal_year_end"]).replace(tzinfo=timezone.utc).timestamp()
            near = [i for i, ts in enumerate(ms["t"]) if abs(ts - end) < 40 * 86400]
            if near and y.get("revenue") and y.get("diluted_shares"):
                px = ms["close"][near[-1]]
                hist.append(px * y["diluted_shares"] / y["revenue"])
        if len(hist) >= 3 and ttm_["revenue"]:
            now_ps = mcap / ttm_["revenue"]
            cheaper = sum(1 for h in hist if h > now_ps)
            facts.append(fact("price_to_sales_vs_own_history", f"cheaper than {cheaper} of {len(hist)} fiscal year ends "
                              f"(range {min(hist):.1f}x to {max(hist):.1f}x, median {statistics.median(hist):.1f}x)", "text", None, mg,
                              f"computed from {'Yahoo' if msrc == YAHOO_SOURCE else 'FMP'} month end closes and SEC revenue and diluted shares"))
    notes.append("peers: name three to five and call valuation for each; the multiples are computed the same way")
    return result("valuation", t, facts, None, notes)


async def insider_activity(ctx: ToolContext, args: dict[str, Any]) -> str:
    t, row, _ = await lookup(ctx, _str(args, "ticker"))
    days = _int(args, "days", 180, 7, 730)
    sg = await submissions(ctx, row["cik"])
    f4 = recent_filings(sg.data or {}, {"4", "4/A"}, days)
    rows, buys, sales, plan_sales = [], 0.0, 0.0, 0.0
    buyers: set[str] = set()
    read = 0
    notes: list[str] = []
    for r in f4[:FORM4_MAX]:
        doc = re.sub(r"^xsl[^/]*/", "", r["document"] or "")
        if not doc.endswith(".xml"):
            continue
        url = filing_url(row["cik"], r["accession"], doc)
        try:
            g = await get_text(ctx, url, source="SEC EDGAR Form 4", ttl=FILING_TTL, headers=_sec_headers())
        except DataUnavailable as exc:
            notes.append(f"{r['filed']}: {exc}")
            continue
        read += 1
        p = form4_parse(g.text)
        b = sum(x["value"] for x in p["buys"])
        s = sum(x["value"] for x in p["sales"])
        buys += b
        sales += s
        if p["plan_10b5_1"]:
            plan_sales += s
        if b > 0:
            buyers.add(p["role"])
        if b or s:
            rows.append({"filed": r["filed"], "role": p["role"], "bought_usd": rnd(b), "sold_usd": rnd(s), "plan_10b5_1": p["plan_10b5_1"],
                         "source_url": filing_url(row["cik"], r["accession"], r["document"]), "retrieved_at": g.fetched_at})
    facts = [fact("form4_filings", len(f4), "filings", None, sg, f"in the last {days} days"),
             fact("form4_read", read, "filings", None, sg, f"newest {FORM4_MAX} at most"),
             fact("open_market_buys", buys, "USD", None, sg, "transaction code P, summed"),
             fact("open_market_sales", sales, "USD", None, sg, "transaction code S, summed"),
             fact("sales_under_10b5_1_plans", plan_sales, "USD", None, sg, "planned sales say less than discretionary ones"),
             fact("distinct_buying_roles", len(buyers), "roles", None, sg, "2 or more within weeks is a cluster buy")]
    if len(f4) > FORM4_MAX:
        notes.append(f"{len(f4) - FORM4_MAX} older Form 4s not read; narrow days to see them")
    notes.append("codes F (tax withholding), M (option exercise), A (grant) are not decisions to buy or sell and are left out")
    return result("insider_activity", t, facts, rows, notes)


async def ownership_filings(ctx: ToolContext, args: dict[str, Any]) -> str:
    t, row, _ = await lookup(ctx, _str(args, "ticker"))
    days = _int(args, "days", 730, 30, 3650)
    sg = await submissions(ctx, row["cik"])
    rows = recent_filings(sg.data or {}, set(OWNERSHIP_FORMS), days)
    out = [{"form": r["form"], "filed": r["filed"], "url": filing_url(row["cik"], r["accession"], r["document"]),
            "source_url": sg.url, "retrieved_at": sg.fetched_at} for r in rows[:15]]
    active = [r for r in rows if "13D" in r["form"]]
    facts = [fact("ownership_filings", len(rows), "filings", None, sg, f"SC 13D and 13G in the last {days} days"),
             fact("activist_13d_filings", len(active), "filings", None, sg, "13D: a holder over 5 percent who may seek change")]
    notes = ["13G is a passive holder over 5 percent; 13D an active one. Read a filing with sec_filing_section(url, item='4') "
             "for the purpose, or fetch the url",
             "institutional 13F holdings are filed by the funds, not the company, and are not read here (quarterly, 45 days late)"]
    return result("ownership_filings", t, facts, out, notes)


async def company_news(ctx: ToolContext, args: dict[str, Any]) -> str:
    t, row, _ = await lookup(ctx, _str(args, "ticker"))
    days = _int(args, "days", 120, 7, 730)
    sg = await submissions(ctx, row["cik"])
    rows = recent_filings(sg.data or {}, {"8-K", "8-K/A", "6-K"}, days)
    out = []
    for r in rows[:20]:
        out.append({"filed": r["filed"], "form": r["form"], "items": items_words(r["items"]),
                    "url": filing_url(row["cik"], r["accession"], r["document"]), "index": filing_url(row["cik"], r["accession"], None),
                    "source_url": sg.url, "retrieved_at": sg.fetched_at})
    counts: dict[str, int] = {}
    for r in rows:
        for it in (r["items"] or "").split(","):
            it = it.strip()
            if it and it != "9.01":
                counts[it] = counts.get(it, 0) + 1
    facts = [fact("current_reports", len(rows), "8-K filings", None, sg, f"in the last {days} days")]
    if counts:
        facts.append(fact("current_report_items", "; ".join(f"{k} {ITEMS_8K.get(k, '')} x{v}".strip() for k, v in sorted(counts.items())),
                          "text", None, sg))
    notes = ["an 8-K is the company's own account of an event (reliability primary for what it says happened, official for "
             "its spin); item 2.02 carries the results press release as exhibit 99.1 in the index",
             "read one with sec_filing_section(url, item='2.02'); for coverage by others use search"]
    return result("company_news", t, facts, out, notes)


async def sec_fulltext(ctx: ToolContext, args: dict[str, Any]) -> str:
    q = _str(args, "query")
    forms = args.get("forms") or ["10-K", "10-Q", "8-K"]
    if isinstance(forms, str):
        forms = [f.strip() for f in forms.split(",")]
    days = _int(args, "days", 730, 30, 3650)
    params: dict[str, str] = {"q": f'"{q}"' if " " in q and not q.startswith('"') else q, "forms": ",".join(forms),
                              "dateRange": "custom", "startdt": (_today() - timedelta(days=days)).isoformat(), "enddt": _today().isoformat()}
    label = q
    tk = _str(args, "ticker", required=False)
    if tk:
        t, row, _ = await lookup(ctx, tk)
        params["ciks"] = pad_cik(row["cik"])
        label = f"{t}: {q}"
    g = await get_json(ctx, f"{SEC_EFTS}?{urlencode(params)}", source="SEC EDGAR full text search", ttl=12 * 3600, headers=_sec_headers())
    hits = ((g.data or {}).get("hits") or {})
    total = (hits.get("total") or {}).get("value")
    out = []
    for h in (hits.get("hits") or [])[:10]:
        s = h.get("_source") or {}
        acc, _, doc = (h.get("_id") or "").partition(":")
        ciks = s.get("ciks") or []
        url = filing_url(ciks[0], acc, doc) if ciks and acc else None
        out.append({"form": s.get("form") or s.get("file_type"), "filed": s.get("file_date"), "company": (s.get("display_names") or [None])[0],
                    "url": url, "source_url": g.url, "retrieved_at": g.fetched_at})
    facts = [fact("matching_filings", total, "filings", None, g, f"forms {', '.join(forms)}, last {days} days")]
    return result("sec_fulltext", label, facts, out, ["a hit is a filing that contains the words; open it and quote the passage before "
                                                       "you rely on it"])


# --- technicals for the bundle (code, no model) ---------------------------------

async def price_technicals(ctx: ToolContext, ticker: str) -> tuple[dict[str, Any], str | None]:
    """The stock's technicals and the chart URL they came from, or ({}, why)."""
    t = norm_ticker(ticker)
    s, g, src, why = await daily_history(ctx, t, 1)
    if s is None or g is None:
        return {}, f"No price history for now: {why}"
    bench, _, _, _ = await daily_history(ctx, "SPY", 1)
    tech = technicals(s, bench)
    tech["source_url"], tech["retrieved_at"], tech["source"] = g.url, g.fetched_at, src
    return tech, None


def source_words(tech: dict[str, Any]) -> str:
    """Where the technicals' prices came from, in words."""
    if tech.get("source") == FMP_HISTORY_SOURCE:
        return "FMP end of day price history"
    return "Yahoo Finance daily chart data (unofficial source)"


def technical_claims(ticker: str, tech: dict[str, Any]) -> list[dict[str, Any]]:
    """The technicals as bundle claims (components technicals and
    liquidity), so Synthesis can cite them like any other evidence."""
    if not tech.get("price"):
        return []
    src, at = tech["source_url"], tech["retrieved_at"]
    pct = lambda v: f"{v:+.1f}%" if isinstance(v, (int, float)) else "n/a"  # noqa: E731
    out = []
    trend = []
    if "vs_sma_200_pct" in tech:
        trend.append(f"{pct(tech['vs_sma_200_pct'])} against its 200 day average")
    if "vs_sma_50_pct" in tech:
        trend.append(f"{pct(tech['vs_sma_50_pct'])} against its 50 day average")
    trend.append(f"{pct(tech.get('from_high_52w_pct'))} from its 52 week high")
    out.append({"claim_id": "technicals-1", "claim": f"{ticker} trades at {tech['price']:.2f}, " + ", ".join(trend) + ".",
                "component": "technicals", "supports": (tech.get("vs_sma_200_pct") or 0) >= 0})
    if "vs_benchmark_12m_pct" in tech or "vs_benchmark_3m_pct" in tech:
        out.append({"claim_id": "technicals-2", "component": "technicals",
                    "claim": f"Against SPY it is {pct(tech.get('vs_benchmark_3m_pct'))} over 3 months and {pct(tech.get('vs_benchmark_12m_pct'))} over 12 months.",
                    "supports": (tech.get("vs_benchmark_12m_pct") or 0) >= 0})
    if tech.get("dollar_volume_20d"):
        dv = tech["dollar_volume_20d"]
        out.append({"claim_id": "technicals-3", "component": "liquidity",
                    "claim": f"Average daily dollar volume over 20 days is about {dv / 1e6:,.1f}M USD; 14 day ATR is {tech.get('atr_14_pct', 0):.1f}% of price.",
                    "supports": dv >= 5e6})
    for c in out:
        c.update({"source_url": src, "retrieved_at": at, "as_of": tech.get("as_of"), "source_opened": True, "reliability": "secondary",
                  "excerpt": f"computed in code from {source_words(tech)}"})
    return out


# --- registry ----------------------------------------------------------------

_T = {"type": "string", "description": "the US ticker, for example HLSX (TICKER:XNAS also works)"}
SPECS = [
    ToolSpec("company_profile", "A US listed company's identity: CIK, legal name, exchange, SIC industry, entity type, fiscal year "
             "end, former names (SEC EDGAR), plus sector, industry, employees and a short description (FMP).",
             {"type": "object", "properties": {"ticker": _T}, "required": ["ticker"]}, company_profile),
    ToolSpec("sec_filings", "A company's SEC filings over the last N days (default 365): form, filed date, period, the main "
             "document URL, and 8-K items in words; flags risky 8-K items and late filing notices. forms defaults to 10-K, 10-Q, 8-K.",
             {"type": "object", "properties": {"ticker": _T, "forms": {"type": "array", "items": {"type": "string"}},
                                               "days": {"type": "integer"}, "top": {"type": "integer"}}, "required": ["ticker"]},
             sec_filings),
    ToolSpec("sec_filing_section", "One item of an SEC filing as text, paged at 6,000 characters: a 10-K's Item 1 (business), 1A "
             "(risk factors), 7 (MD&A), 7A; a 10-Q's Item 2 (MD&A) or 1A; an 8-K's item (2.02). url comes from sec_filings.",
             {"type": "object", "properties": {"url": {"type": "string"}, "item": {"type": "string"}, "page": {"type": "integer"}},
              "required": ["url"]}, sec_filing_section),
    ToolSpec("company_financials", "Fundamentals from SEC XBRL company facts: revenue, gross, operating and net income, operating "
             "cash flow, capex, free cash flow, stock compensation (trailing twelve months and five fiscal years), cash, debt and "
             "shares outstanding, with growth and margins computed.",
             {"type": "object", "properties": {"ticker": _T}, "required": ["ticker"]}, company_financials),
    ToolSpec("valuation", "Valuation from SEC fundamentals and the current price: market cap, net cash, EV, P/S, EV/S, P/FCF, FCF "
             "yield, P/E, EV/operating income, and P/S against the company's own fiscal year ends. Call it for each peer too.",
             {"type": "object", "properties": {"ticker": _T}, "required": ["ticker"]}, valuation),
    ToolSpec("insider_activity", "Insider trades from SEC Form 4 over the last N days (default 180): open market buys (code P) and "
             "sales (S) by role, how much was sold under 10b5-1 plans, and how many roles bought.",
             {"type": "object", "properties": {"ticker": _T, "days": {"type": "integer"}}, "required": ["ticker"]}, insider_activity),
    ToolSpec("ownership_filings", "Holders over 5 percent from SEC Schedule 13D (active) and 13G (passive) filings about the company "
             "over the last N days (default 730).",
             {"type": "object", "properties": {"ticker": _T, "days": {"type": "integer"}}, "required": ["ticker"]}, ownership_filings),
    ToolSpec("company_news", "The company's own news: its 8-K current reports over the last N days (default 120) with the items in "
             "words (results, officer changes, agreements, restructuring) and links to read them.",
             {"type": "object", "properties": {"ticker": _T, "days": {"type": "integer"}}, "required": ["ticker"]}, company_news),
    ToolSpec("sec_fulltext", "SEC full text search: filings that contain a phrase (going concern, material weakness, restatement, "
             "subpoena, a competitor's name), optionally for one ticker, over the last N days (default 730).",
             {"type": "object", "properties": {"query": {"type": "string"}, "ticker": _T, "forms": {"type": "array", "items": {"type": "string"}},
                                               "days": {"type": "integer"}}, "required": ["query"]}, sec_fulltext),
]
NAMES = tuple(s.name for s in SPECS)
for _s in SPECS:
    REGISTRY[_s.name] = _s
