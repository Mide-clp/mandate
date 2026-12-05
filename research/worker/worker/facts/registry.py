"""The metric registry: the closed set of metrics a thesis predicate may
name, each a pure fetch plus arithmetic that never raises and never invents
a value. RSI is Wilder's in plain Python, spot price is the newest
price_history mark the Go price loop wrote, and the two model backed pieces
(peer naming, the sentiment fallback) go through the bound model caller.
"""
from .cache import *  # noqa: F401,F403
from .sources import *  # noqa: F401,F403
from . import book as _book
from . import llm as _llm
from .series import rsi as _wilder_rsi
from typing import Iterable, Optional

def _crypto_series(ctx: dict) -> tuple[Optional[list[tuple[int, float]]], Optional[list[tuple[int, float]]], Optional[str]]:
    """Daily (timestamp_ms, price) and (timestamp_ms, volume): CoinGecko's
    365 day chart, else the CoinMarketCap daily history the core keeps
    (cmc_quote_daily: the nightly quotes and the one year backfill). Which
    one answered is left in ctx["_series_src"]."""
    coin_id = ctx.get("coingecko_id")
    chart, _, err = coingecko_chart(coin_id) if coin_id else (None, None, "no coingecko_id on this asset")
    prices = [(int(p[0]), float(p[1])) for p in (chart or {}).get("prices", []) if len(p) == 2]
    if chart is not None and prices:
        volumes = [(int(v[0]), float(v[1])) for v in chart.get("total_volumes", []) if len(v) == 2]
        ctx["_series_src"] = f"CoinGecko 365 day series for {coin_id}"
        return prices, volumes, None
    err = err or "CoinGecko returned an empty price series"
    rows, src, why = _cmc_history(ctx) if ctx.get("asset_type") == "crypto" else (None, "", "")
    rows = [r for r in rows or [] if r.get("price")]
    if len(rows) < 2:
        return None, None, err + (f"; {why}" if why else f"; CoinMarketCap holds {len(rows)} daily quotes")
    ms = lambda d: int(datetime(d.year, d.month, d.day, tzinfo=timezone.utc).timestamp() * 1000)  # noqa: E731
    ctx["_series_src"] = f"{src} daily history ({len(rows)} days; CoinGecko chart failed: {err})"
    return ([(ms(r["day"]), float(r["price"])) for r in rows],
            [(ms(r["day"]), float(r["volume"])) for r in rows if r.get("volume")], None)


def _closes(ctx: dict) -> tuple[Optional[list[float]], Optional[str], Optional[str]]:
    """Daily closes for either asset class, plus the source that produced them."""
    asset_type = ctx.get("asset_type")
    ticker = ctx["ticker"]
    if asset_type == "crypto":
        prices, _, err = _crypto_series(ctx)
        if prices is None:
            return None, None, err
        src = ctx.get("_series_src") or ""
        if not src.startswith("CoinGecko"):
            return [p[1] for p in prices], src, None
        return [p[1] for p in prices], "https://api.coingecko.com/api/v3/coins/{id}/market_chart", None
    hist = yf_history(ticker, period="1y", interval="1d")
    if hist is None or len(hist) == 0:
        return None, None, f"Yahoo chart returned no daily history for {ticker}"
    return [float(x) for x in hist["Close"].tolist()], f"Yahoo chart {ticker} 1y daily", None


def _rsi(closes: list[float], length: int = 14) -> Optional[float]:
    """RSI(14), Wilder's, to the number pandas_ta printed (series.rsi)."""
    try:
        return _num(_wilder_rsi(closes, length))
    except Exception as exc:
        log.warning("RSI computation failed: %r", exc)
        return None


# ---------------------------------------------------------------------------
# Metric implementations
# ---------------------------------------------------------------------------
#
# Every one of these obeys the same contract:
#     fn(ticker, params, ctx) -> (value | None, source_or_reason)
# They never raise, and they never return a number they did not measure.

def _no(reason: str) -> tuple[None, str]:
    return None, reason


def _need_crypto(ctx: dict) -> Optional[str]:
    if ctx.get("asset_type") != "crypto":
        return f"metric is crypto only, {ctx['ticker']} is {ctx.get('asset_type')}"
    if not ctx.get("coingecko_id"):
        return f"{ctx['ticker']} has no coingecko_id in asset_meta"
    return None


def _need_equity(ctx: dict) -> Optional[str]:
    if ctx.get("asset_type") != "stock":
        return f"metric is equity only, {ctx['ticker']} is {ctx.get('asset_type')}"
    return None


# --- price ------------------------------------------------------------------

def m_price_spot(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    # The Go price loop marks every held or watched subject every 30 minutes;
    # the newest mark is the spot price, so a fact pack never quotes a
    # source the book does not use.
    try:
        bk = _book.current()
        sid = ctx.get("subject_id") or (bk.get_asset(ticker) or {}).get("subject_id")
        mark = bk.latest_prices([sid]).get(sid) if sid else None
    except Exception as exc:
        return _no(f"price lookup failed: {type(exc).__name__}: {exc}")
    if not mark:
        return _no(f"no price_history mark for {ticker} yet; the price loop has not marked it")
    return float(mark["price"]), f"price_history mark from {mark['timestamp']} (Go price loop)"


def m_price_pct_from_cost(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    pos = ctx.get("position")
    if not pos:
        return _no(f"{ticker} is not currently held in portfolio {ctx.get('portfolio_id')}")
    avg = _num(pos.get("avg_price"))
    if not avg:
        return _no(f"{ticker} has no derived average cost, the position log carries no priced buys")
    spot, src = m_price_spot(ticker, params, ctx)
    if spot is None:
        return _no(src)
    return (spot - avg) / avg * 100.0, f"position log average cost {avg:.6g} versus {src}"


def m_price_pct_from_ath(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    if ctx.get("asset_type") == "crypto":
        coin, as_of, err = coingecko_coin(ctx.get("coingecko_id") or "")
        if coin is None:
            return _no(err or "CoinGecko unavailable")
        val = _num(((coin.get("market_data") or {}).get("ath_change_percentage") or {}).get("usd"))
        if val is None:
            return _no("CoinGecko carried no ath_change_percentage for this coin")
        return val, f"https://www.coingecko.com/en/coins/{ctx.get('coingecko_id')} (ath_change_percentage.usd)"
    hist = yf_history(ticker, period="max", interval="1wk")
    if hist is None or len(hist) == 0:
        return _no(f"Yahoo chart returned no long history for {ticker}")
    try:
        ath = float(hist["High"].max())
        spot = float(hist["Close"].iloc[-1])
    except Exception as exc:
        return _no(f"could not read the high series: {exc}")
    if not ath:
        return _no("all time high read as zero")
    return (spot - ath) / ath * 100.0, f"Yahoo chart {ticker} full weekly history high"


def m_price_pct_from_52w_low(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    if ctx.get("asset_type") == "crypto":
        prices, _, err = _crypto_series(ctx)
        if prices is None:
            return _no(err or "no price series")
        low = min(p[1] for p in prices)
        spot = prices[-1][1]
        src = ctx.get("_series_src") or f"CoinGecko 365 day series for {ctx.get('coingecko_id')}"
    else:
        hist = yf_history(ticker, period="1y", interval="1d")
        if hist is None or len(hist) == 0:
            return _no(f"Yahoo chart returned no 1 year history for {ticker}")
        try:
            low = float(hist["Low"].min())
            spot = float(hist["Close"].iloc[-1])
        except Exception as exc:
            return _no(f"could not read the low series: {exc}")
        src = f"Yahoo chart {ticker} 1y daily low"
    if not low:
        return _no("52 week low read as zero")
    return (spot - low) / low * 100.0, src


# --- technicals -------------------------------------------------------------

def m_tech_rsi_14(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    closes, src, err = _closes(ctx)
    if closes is None:
        return _no(err or "no closing price series")
    val = _rsi(closes, int(params.get("length", 14)))
    if val is None:
        return _no(f"RSI needs at least 16 closes, got {len(closes)}")
    return val, f"RSI(14) computed from {src}"


def m_tech_above_200w_ma(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    """1.0 when price sits above the 200 week moving average, 0.0 when below.

    Equity only. CoinGecko's free tier caps granular history at 365 days, which
    is nowhere near the roughly 1400 days a 200 week average needs.
    """
    problem = _need_equity(ctx)
    if problem:
        return _no(problem + " (200 week history is not available free for crypto)")
    hist = yf_history(ticker, period="max", interval="1wk")
    if hist is None or len(hist) < 200:
        have = 0 if hist is None else len(hist)
        return _no(f"needs 200 weekly closes, {ticker} has {have}")
    try:
        closes = [float(x) for x in hist["Close"].tolist()]
        ma = sum(closes[-200:]) / 200.0
        spot = closes[-1]
    except Exception as exc:
        return _no(f"could not compute the 200 week average: {exc}")
    return (1.0 if spot > ma else 0.0), f"Yahoo chart {ticker} weekly closes, 200w MA {ma:.4g} versus {spot:.4g}"


# --- fundamentals -----------------------------------------------------------

def _info_metric(field: str, scale: float = 1.0, note: str = ""):
    def fn(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
        problem = _need_equity(ctx)
        if problem:
            return _no(problem)
        info = yf_info(ticker)
        if not info:
            return _no(f"Yahoo chart returned no info block for {ticker}")
        val = _num(info.get(field))
        if val is None:
            return _no(f"yfinance info carries no '{field}' for {ticker}")
        return val * scale, f"yfinance .info['{field}'] for {ticker}{note}"

    return fn


def m_fund_debt_to_equity(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    """yfinance reports debt to equity as a percentage, so 50 means 0.5x. This
    returns the ratio, because that is how a predicate will be written."""
    problem = _need_equity(ctx)
    if problem:
        return _no(problem)
    info = yf_info(ticker)
    val = _num(info.get("debtToEquity"))
    if val is None:
        return _no(f"yfinance info carries no 'debtToEquity' for {ticker}")
    return val / 100.0, f"yfinance .info['debtToEquity'] for {ticker}, converted from percent to a ratio"


def _fmp(path: str, symbol: str, ttl: float = 21600) -> tuple[Optional[Any], Optional[str], Optional[str]]:
    """A stable-namespace FMP call through the shared cache.

    FMP retired its v4 API, so every v4 path now returns 403 regardless of plan.
    Only the stable namespace is usable, and the free tier gates it per symbol:
    NVDA answers, GOOG returns 402. Callers must degrade rather than assume.
    """
    key = _env("FMP_API_KEY")
    if not key:
        return None, None, "no FMP_API_KEY"
    url = f"https://financialmodelingprep.com/stable/{path}?symbol={symbol}&apikey={key}"

    def _valid(payload):
        if not isinstance(payload, list) or not payload:
            return f"FMP {path} returned nothing usable for {symbol}"
        return None

    # every network call is counted in FMP's shared day (worker/worker/quota.py)
    return cached_json(f"fmp_{path}", symbol.upper(), url, ttl=ttl, validator=_valid, before_fetch=fmp_refusal)


def m_consensus_target_median(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    """The median analyst target. Less swayed by one outlier than the mean."""
    rows, as_of, err = _fmp("price-target-consensus", ticker)
    if rows is None:
        return _no(err or "FMP consensus unavailable")
    val = _num((rows[0] or {}).get("targetMedian"))
    if val is None:
        return _no(f"FMP carries no targetMedian for {ticker}")
    return val, f"FMP price-target-consensus as of {as_of}"


def m_consensus_target_trend(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    """Percent change in the average target, last quarter against last year.

    Whether analysts are marking a name up or down is a different signal from
    where the target sits. NVDA read 317.96 last quarter against 279.15 over the
    year, so the direction is up even before comparing target to spot.
    """
    rows, as_of, err = _fmp("price-target-summary", ticker)
    if rows is None:
        return _no(err or "FMP target summary unavailable")
    row = rows[0] or {}
    recent, older = _num(row.get("lastQuarterAvgPriceTarget")), _num(row.get("lastYearAvgPriceTarget"))
    if not recent or not older:
        return _no(f"FMP carries quarter={recent} year={older} for {ticker}, cannot form a trend")
    return (recent / older - 1.0) * 100.0, (
        f"FMP price-target-summary as of {as_of}, {recent:,.2f} last quarter over {older:,.2f} last year")


def m_consensus_net_upgrades_90d(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    """Upgrades minus downgrades over 90 days. Maintains are ignored."""
    rows, as_of, err = _fmp("grades", ticker)
    if rows is None:
        return _no(err or "FMP grades unavailable")
    cutoff = date.today() - timedelta(days=90)
    up = down = 0
    for row in rows:
        try:
            when = date.fromisoformat(str(row.get("date"))[:10])
        except (ValueError, TypeError):
            continue
        if when < cutoff:
            continue
        action = str(row.get("action") or "").lower()
        if "upgrade" in action:
            up += 1
        elif "downgrade" in action:
            down += 1
    return float(up - down), (
        f"FMP grades as of {as_of}, {up} upgrades and {down} downgrades in 90 days")


def m_val_ps_percentile_5y(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    """Where today's P/S sits inside the stock's own annual history, 0 to 100.

    0 means cheaper than every fiscal year on record, 100 means dearer than all
    of them. The series comes from the same FMP call the LEAPS dossier uses,
    which on the free tier is roughly 5 fiscal year end snapshots.
    """
    problem = _need_equity(ctx)
    if problem:
        return _no(problem)
    info = yf_info(ticker)
    current = _num(info.get("priceToSalesTrailing12Months"))
    if current is None:
        return _no(f"no current P/S from yfinance for {ticker}, so there is nothing to rank")
    try:
        hist = _valuation_history(ticker, current, _num(info.get("trailingPE")))
    except Exception as exc:
        return _no(f"FMP valuation history call failed: {type(exc).__name__}: {exc}")
    if not hist or not hist.get("ps"):
        return _no("FMP returned no annual P/S series (no FMP_API_KEY, premium gated, or no data)")
    block = hist["ps"]
    dearer = _num(block.get("cheaper_than"))
    total = _num(block.get("of"))
    if dearer is None or not total:
        return _no("FMP P/S block was incomplete")
    cheaper_years = total - dearer  # years the stock traded cheaper than today
    return cheaper_years / total * 100.0, (
        f"FMP annual ratios for {ticker}: P/S {block.get('current')} versus "
        f"{int(total)} fiscal years, median {block.get('median')}")


# --- events -----------------------------------------------------------------

def m_event_days_to_earnings(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    problem = _need_equity(ctx)
    if problem:
        return _no(problem)
    cal = yf_calendar(ticker)
    when = None
    try:
        if isinstance(cal, dict):
            raw = cal.get("Earnings Date")
            if isinstance(raw, (list, tuple)) and raw:
                when = raw[0]
            elif raw:
                when = raw
        elif cal is not None and hasattr(cal, "empty") and not cal.empty and "Earnings Date" in cal.index:
            when = cal.loc["Earnings Date"].iloc[0]
    except Exception as exc:
        return _no(f"could not read the yfinance calendar: {exc}")
    if when is None:
        return _no(f"yfinance carries no upcoming earnings date for {ticker}")
    try:
        parsed = when if isinstance(when, date) else date.fromisoformat(str(when)[:10])
    except Exception:
        return _no(f"unparseable earnings date '{when}'")
    if isinstance(parsed, datetime):
        parsed = parsed.date()
    return float((parsed - _now().date()).days), f"yfinance calendar for {ticker}, earnings {parsed.isoformat()}"


def m_event_material_filing_7d(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    problem = _need_equity(ctx)
    if problem:
        return _no(problem)
    window = int(params.get("days", 7))
    rows, _, err = sec_recent_filings(ticker, days=window)
    if rows is None:
        return _no(err or "SEC EDGAR unavailable")
    count = sum(1 for r in rows if str(r["form"]).upper().startswith("8-K"))
    return float(count), f"SEC EDGAR submissions for {ticker}, 8-K filings in the last {window} days"


def m_event_insider_sells_30d(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    """Form 4 filings in the window that report an open market sale (code S).

    The submissions index only says a Form 4 was filed, so each one in the
    window is opened and its transaction codes read. Parsed filings are cached
    forever, because a filing never changes.
    """
    problem = _need_equity(ctx)
    if problem:
        return _no(problem)
    window = int(params.get("days", 30))
    cap = int(params.get("max_filings", 40))
    rows, _, err = sec_recent_filings(ticker, days=window)
    if rows is None:
        return _no(err or "SEC EDGAR unavailable")
    form4s = [r for r in rows if str(r["form"]).strip() == "4"]
    if not form4s:
        return 0.0, f"SEC EDGAR submissions for {ticker}, no Form 4 filed in the last {window} days"
    truncated = len(form4s) > cap
    sells = 0
    for row in form4s[:cap]:
        sold = _form4_sale_shares(row["cik"], row["accession"], row["document"])
        if sold and sold > 0:
            sells += 1
    note = f", capped at the {cap} most recent of {len(form4s)}" if truncated else ""
    return float(sells), (f"SEC EDGAR Form 4 XML for {ticker}, {sells} of {len(form4s)} "
                          f"filings in {window} days report an open market sale{note}")


# --- chain and supply -------------------------------------------------------

def m_chain_tvl(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    """Total value locked, in USD. params: {"chain": "sui"} or {"protocol": "jupiter"}.

    With neither, the coin's own name is tried as a chain first and then as a
    protocol. Slugs are always resolved against DefiLlama's own tables, since a
    wrong slug returns the string "Protocol not found" with a 200.
    """
    protocol = params.get("protocol")
    chain = params.get("chain")
    if protocol:
        slug, tvl, as_of, err = resolve_llama_protocol(str(protocol))
        if tvl is None:
            return _no(err or f"DefiLlama gave no TVL for protocol '{protocol}'")
        return tvl, f"https://api.llama.fi/tvl/{slug}"
    candidates = [chain] if chain else [ctx.get("coingecko_id"), ticker]
    tried = []
    for cand in [c for c in candidates if c]:
        name, tvl, as_of, err = resolve_llama_chain(str(cand))
        if tvl is not None:
            return tvl, f"https://api.llama.fi/v2/chains (chain '{name}')"
        tried.append(f"{cand}: {err}")
    if not chain:
        for cand in [c for c in candidates if c]:
            slug, tvl, as_of, err = resolve_llama_protocol(str(cand))
            if tvl is not None:
                return tvl, f"https://api.llama.fi/tvl/{slug}"
            tried.append(f"{cand}: {err}")
    return _no("; ".join(tried) or "no chain or protocol to look up")


def m_chain_tvl_change_30d(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    """Percent change in chain TVL over 30 days, from DefiLlama's own history."""
    chain = params.get("chain")
    candidates = [chain] if chain else [ctx.get("coingecko_id"), ticker]
    tried = []
    for cand in [c for c in candidates if c]:
        name, _, _, err = resolve_llama_chain(str(cand))
        if not name:
            tried.append(f"{cand}: {err}")
            continue
        series, _, herr = defillama_chain_history(name)
        if not series:
            tried.append(f"{name}: {herr}")
            continue
        if len(series) < 31:
            tried.append(f"{name}: only {len(series)} days of TVL history")
            continue
        now_tvl = _num(series[-1].get("tvl"))
        then_tvl = _num(series[-31].get("tvl"))
        if not now_tvl or not then_tvl:
            tried.append(f"{name}: TVL history carried a null reading")
            continue
        return ((now_tvl - then_tvl) / then_tvl * 100.0,
                f"https://api.llama.fi/v2/historicalChainTvl/{name}, "
                f"{then_tvl:,.0f} to {now_tvl:,.0f} over 30 days")
    return _no("; ".join(tried) or "no chain to look up")


def _cg_market(ctx: dict) -> tuple[Optional[dict], Optional[str]]:
    problem = _need_crypto(ctx)
    if problem:
        return None, problem
    coin, _, err = coingecko_coin(ctx["coingecko_id"])
    if coin is None:
        return None, err or "CoinGecko unavailable"
    return coin, None


def _llama_fees(ctx: dict) -> tuple[Optional[dict], str]:
    """DefiLlama fee totals for a chain, through the shared disk cache."""
    chain = (ctx.get("defillama_slug") or ctx.get("coingecko_id") or ctx.get("ticker") or "").lower()
    if not chain:
        return None, "no chain slug to look fees up with"
    url = (f"https://api.llama.fi/overview/fees/{chain}"
           f"?excludeTotalDataChart=true&excludeTotalDataChartBreakdown=true")

    def _valid(payload):
        if not isinstance(payload, dict) or "total30d" not in payload:
            return f"DefiLlama has no fee series for {chain}"
        return None

    payload, as_of, err = cached_json("llama_fees", chain, url, ttl=3600, validator=_valid)
    if payload is None:
        return None, err or f"DefiLlama fees unavailable for {chain}"
    return payload, f"DefiLlama fees/{chain} as of {as_of}"


def m_revenue_fees_30d(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    """Protocol fees over 30 days. The closest thing a chain has to revenue."""
    data, src = _llama_fees(ctx)
    if data is None:
        return _no(src)
    val = _num(data.get("total30d"))
    return (val, src) if val is not None else _no(f"{src} carries no total30d")


def m_revenue_fees_1y(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    data, src = _llama_fees(ctx)
    if data is None:
        return _no(src)
    val = _num(data.get("total1y"))
    return (val, src) if val is not None else _no(f"{src} carries no total1y")


def m_value_mcap_to_fees(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    """Market cap divided by trailing year fees: the crypto answer to a PE.

    A target argued from price action alone ignores whether the chain earns
    anything. This is the multiple that says what you pay per dollar it takes.
    """
    data, src = _llama_fees(ctx)
    if data is None:
        return _no(src)
    fees = _num(data.get("total1y"))
    coin, problem = _cg_market(ctx)
    if coin is None:
        return _no(problem or "no market data")
    mc = _num(((coin.get("market_data") or {}).get("market_cap") or {}).get("usd"))
    if not fees or not mc:
        return _no(f"fees={fees} market_cap={mc}, cannot form a multiple")
    return mc / fees, f"{src}, {mc:,.0f} over {fees:,.0f} of trailing year fees"


def m_value_ath(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    """The all time high in USD. The single most useful anchor for a crypto target.

    Without it a model asked to derive a target has nothing real to reason from
    and will invent a valuation, which is what happened before this existed.
    """
    coin, problem = _cg_market(ctx)
    if coin is None:
        return _no(problem or "no data")
    md = coin.get("market_data") or {}
    val = _num((md.get("ath") or {}).get("usd"))
    when = ((md.get("ath_date") or {}).get("usd") or "")[:10]
    if val is None:
        return _no(f"CoinGecko carries no ath for {ticker}")
    return val, f"CoinGecko coins/{ctx['coingecko_id']} ath.usd, set {when or 'date unknown'}"


def m_value_market_cap(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    coin, problem = _cg_market(ctx)
    if coin is None:
        return _no(problem or "no data")
    val = _num(((coin.get("market_data") or {}).get("market_cap") or {}).get("usd"))
    if val is None:
        return _no(f"CoinGecko carries no market_cap for {ticker}")
    return val, f"CoinGecko coins/{ctx['coingecko_id']} market_cap.usd"


def m_value_fdv(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    coin, problem = _cg_market(ctx)
    if coin is None:
        return _no(problem or "no data")
    val = _num(((coin.get("market_data") or {}).get("fully_diluted_valuation") or {}).get("usd"))
    if val is None:
        return _no(f"CoinGecko carries no fully_diluted_valuation for {ticker}")
    return val, f"CoinGecko coins/{ctx['coingecko_id']} fully_diluted_valuation.usd"


def m_value_fdv_to_mcap(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    """How much dilution is still to come. 1.0 means fully circulating.

    This is what makes an ATH reclaim target honest or dishonest: SUI trades far
    below its high, but its FDV is multiples of its market cap, so the same price
    implies a much larger valuation than it did at the high.
    """
    coin, problem = _cg_market(ctx)
    if coin is None:
        return _no(problem or "no data")
    md = coin.get("market_data") or {}
    mc = _num((md.get("market_cap") or {}).get("usd"))
    fdv = _num((md.get("fully_diluted_valuation") or {}).get("usd"))
    if not mc or not fdv:
        return _no(f"CoinGecko carries market_cap={mc} fdv={fdv} for {ticker}, cannot form a ratio")
    return fdv / mc, f"CoinGecko coins/{ctx['coingecko_id']}, {fdv:,.0f} over {mc:,.0f}"


def m_supply_circulating_pct(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    """Circulating over total supply: CoinGecko first, CoinMarketCap's
    nightly quote second."""
    coin, problem = _cg_market(ctx)
    if coin is not None:
        md = coin.get("market_data") or {}
        circ = _num(md.get("circulating_supply"))
        total = _num(md.get("total_supply")) or _num(md.get("max_supply"))
        if circ and total:
            return circ / total * 100.0, f"CoinGecko coins/{ctx['coingecko_id']}, {circ:,.0f} of {total:,.0f}"
        problem = f"CoinGecko carries circulating={circ} total={total} for {ticker}, cannot form a ratio"
    q, src, why = _cmc_quote(ctx)
    if q is None:
        return _no(f"{problem or 'CoinGecko unavailable'}; {why}")
    circ, total = _num(q.get("circulating_supply")), _num(q.get("total_supply")) or _num(q.get("max_supply"))
    if not circ or not total:
        note = q.get("supply_note") or "no circulating or total supply"
        return _no(f"{problem or 'CoinGecko unavailable'}; CoinMarketCap: {note}")
    return circ / total * 100.0, f"{src} (circulating over total supply, {q['day']}), {circ:,.0f} of {total:,.0f}"


def m_supply_unlock_overhang_pct(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    """Share of total supply not yet circulating, which is the unlock overhang."""
    val, src = m_supply_circulating_pct(ticker, params, ctx)
    if val is None:
        return _no(src)
    return 100.0 - val, src + " (supply still locked)"


def _cg_field(section: str, field: str, description: str):
    def fn(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
        coin, problem = _cg_market(ctx)
        if coin is None:
            return _no(problem or "no data")
        val = _num((coin.get(section) or {}).get(field))
        if val is None:
            return _no(f"CoinGecko {section}.{field} is null for {ctx['coingecko_id']}")
        return val, f"CoinGecko coins/{ctx['coingecko_id']} {section}.{field} ({description})"

    return fn


def m_social_reddit_active_change_30d(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    problem = _need_crypto(ctx)
    if problem:
        return _no(problem)
    coingecko_coin(ctx["coingecko_id"])  # take today's snapshot before differencing
    val, err = _counter_delta(ctx["coingecko_id"], "reddit_accounts_active_48h", days=30)
    if val is None:
        return _no(err or "no history")
    return val, f"local daily snapshots of CoinGecko reddit_accounts_active_48h for {ctx['coingecko_id']}"


def _github_of(ctx: dict) -> tuple[Optional[str], str]:
    """owner/repo from CoinMarketCap's source_code link, or the reason."""
    conn, match, why = _cmc_match(ctx)
    if match is None:
        return None, why
    p = _cmc.profile(conn, match["cmc_id"])
    if not p:
        return None, f"no CoinMarketCap profile stored yet for id {match['cmc_id']} (the core reads it weekly)"
    found = _cmc.github_repo(p.get("urls") or {})
    if not found:
        return None, f"CoinMarketCap lists no GitHub source_code link for {_cmc.source_of(match.get('slug'))}"
    repo, err = github_main_repo(found)
    if not repo:
        return None, err or f"no GitHub repository for {found}"
    return repo, ""


def m_dev_commits_4w(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    """Commits to the default branch over 28 days, from GitHub through the
    repo CoinMarketCap lists as source_code; CoinGecko's commit_count_4_weeks
    when there is no such repo."""
    if ctx.get("asset_type") != "crypto":
        return _no(f"metric is crypto only, {ctx['ticker']} is {ctx.get('asset_type')}")
    repo, why = _github_of(ctx)
    if repo:
        n, capped, err = github_commits_since(repo, 28)
        if n is not None:
            more = f", at least ({GITHUB_COMMIT_PAGES * 100} read)" if capped else ""
            return float(n), f"https://github.com/{repo} default branch commits in 28 days{more} (repo from CoinMarketCap source_code)"
        why = f"GitHub: {err}"
    val, src = _cg_field("developer_data", "commit_count_4_weeks", "commits in the last 4 weeks")(ticker, params, ctx)
    if val is None:
        return _no(f"{why}; {src}")
    return val, src


def m_dev_prs_merged_30d(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    """Pull requests merged in the last 30 days, counted by GitHub search on
    the repo CoinMarketCap lists as source_code. Without that repo, the
    difference of local daily snapshots of CoinGecko's cumulative counter,
    which needs a month of history."""
    if ctx.get("asset_type") != "crypto":
        return _no(f"metric is crypto only, {ctx['ticker']} is {ctx.get('asset_type')}")
    repo, why = _github_of(ctx)
    if repo:
        since = (_now() - timedelta(days=30)).date().isoformat()
        n, err = github_search_count(f"repo:{repo} is:pr is:merged merged:>={since}", f"prs_{since}_{repo}")
        if n is not None:
            return float(n), f"https://github.com/{repo} pull requests merged since {since} (GitHub search; repo from CoinMarketCap source_code)"
        why = f"GitHub: {err}"
    problem = _need_crypto(ctx)
    if problem:
        return _no(f"{why}; {problem}")
    coingecko_coin(ctx["coingecko_id"])
    val, err = _counter_delta(ctx["coingecko_id"], "pull_requests_merged", days=30)
    if val is None:
        return _no(f"{why}; {err or 'no history'}")
    return val, f"local daily snapshots of CoinGecko pull_requests_merged for {ctx['coingecko_id']}"


def m_dev_issue_close_ratio(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    """Closed issues over all issues (pull requests left out), from GitHub
    search on the source_code repo; CoinGecko's counters without one."""
    if ctx.get("asset_type") != "crypto":
        return _no(f"metric is crypto only, {ctx['ticker']} is {ctx.get('asset_type')}")
    repo, why = _github_of(ctx)
    if repo:
        closed, e1 = github_search_count(f"repo:{repo} type:issue state:closed", f"issues_closed_{repo}")
        opened, e2 = github_search_count(f"repo:{repo} type:issue state:open", f"issues_open_{repo}")
        if closed is not None and opened is not None:
            if closed + opened == 0:
                return _no(f"https://github.com/{repo} has no issues, so there is no ratio")
            return closed / (closed + opened), (f"https://github.com/{repo} issues, {closed:,} closed of {closed + opened:,} "
                                                "(GitHub search; repo from CoinMarketCap source_code)")
        why = f"GitHub: {e1 or e2}"
    coin, problem = _cg_market(ctx)
    if coin is None:
        return _no(f"{why}; {problem or 'no data'}")
    dev = coin.get("developer_data") or {}
    total = _num(dev.get("total_issues"))
    closed = _num(dev.get("closed_issues"))
    if not total:
        return _no(f"{why}; CoinGecko reports total_issues={total} for {ctx['coingecko_id']}, cannot form a ratio")
    if closed is None:
        return _no(f"{why}; CoinGecko reports no closed_issues for {ctx['coingecko_id']}")
    return closed / total, f"CoinGecko coins/{ctx['coingecko_id']}, {closed:,.0f} of {total:,.0f} issues closed"


def m_regime_fear_greed(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    data, _, err = fear_greed()
    if data is None:
        return _no(err or "alternative.me unavailable")
    val = _num(data.get("value"))
    if val is None:
        return _no("alternative.me returned no index value")
    return val, f"https://api.alternative.me/fng/ ({data.get('value_classification')})"


# --- CoinMarketCap (the core's nightly tables, migration 0055) ---------------
# No network: the core reads CoinMarketCap under its credit guard and the
# worker reads what it stored. Each metric is unavailable, with the reason,
# when the coin has no CoinMarketCap match or too little history.

from . import cmc as _cmc  # noqa: E402

CMC_MIN_CATEGORY_DAYS = 30


def _cmc_match(ctx: dict):
    """(conn, match, reason) for a crypto context."""
    if ctx.get("asset_type") != "crypto":
        return None, None, f"metric is crypto only, {ctx.get('ticker')} is {ctx.get('asset_type')}"
    try:
        conn = _book.current().conn
    except Exception as exc:
        return None, None, f"no database bound: {type(exc).__name__}"
    try:
        match = _cmc.match_for_ctx(conn, ctx)
    except Exception as exc:
        return None, None, f"CoinMarketCap tables unreadable: {type(exc).__name__}"
    if match is None:
        return conn, None, f"{ctx.get('ticker')} has no CoinMarketCap match (subject_tokens.cmc_id)"
    return conn, match, ""


def _cmc_quote(ctx: dict) -> tuple[Optional[dict], str, str]:
    """(newest nightly quote, its source, reason when none)."""
    conn, match, why = _cmc_match(ctx)
    if match is None:
        return None, "", why
    q = _cmc.latest_quote(conn, match["cmc_id"])
    src = _cmc.source_of(match.get("slug"))
    if q is None:
        return None, src, f"no CoinMarketCap quote stored yet for {src} (the core takes one nightly at 00:30 UTC)"
    return q, src, ""


def _cmc_history(ctx: dict, days: int = 400) -> tuple[Optional[list], str, str]:
    conn, match, why = _cmc_match(ctx)
    if match is None:
        return None, "", why
    return _cmc.history(conn, match["cmc_id"], days), _cmc.source_of(match.get("slug")), ""


def _cmc_field(field: str, words: str, label: str = ""):
    def fn(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
        q, src, why = _cmc_quote(ctx)
        if q is None:
            return _no(why)
        val = _num(q.get(field))
        if val is None:
            return _no(f"{src} carries no {words} on {q['day']}")
        tail = f", {label}" if label else ""
        return val, f"{src} ({words}, {q['day']}{tail})"
    return fn


m_value_mcap_dominance = _cmc_field("market_cap_dominance", "market cap dominance")


def m_supply_unlocked_pct(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    """CoinMarketCap's unlocked circulating supply over total (or max) supply."""
    q, src, why = _cmc_quote(ctx)
    if q is None:
        return _no(why)
    unlocked = _num(q.get("unlocked_circulating_supply"))
    total = _num(q.get("total_supply")) or _num(q.get("max_supply"))
    if not unlocked or not total:
        return _no(f"{src} carries no unlocked supply or total supply on {q['day']}" +
                   (f" ({q['supply_note']})" if q.get("supply_note") else ""))
    return unlocked / total * 100.0, f"{src} (unlocked over total supply, {q['day']}, {_cmc.CMC_ESTIMATE})"


def m_flow_volume_7d_vs_30d(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    """The daily pace of the last 7 days' volume over the last 30 days'."""
    q, src, why = _cmc_quote(ctx)
    if q is None:
        return _no(why)
    v7, v30 = _num(q.get("volume_7d")), _num(q.get("volume_30d"))
    if not v7 or not v30:
        return _no(f"{src} carries no 7 or 30 day volume on {q['day']}")
    return (v7 / 7.0) / (v30 / 30.0), f"{src} (7 day volume a day over the 30 day, adjusted volume, {q['day']})"


def m_price_change_90d(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    """Percent change over 90 days: CoinGecko's daily chart first,
    CoinMarketCap's percent_change_90d second."""
    problem = None
    if ctx.get("asset_type") != "crypto":
        return _no(f"metric is crypto only, {ctx.get('ticker')} is {ctx.get('asset_type')}")
    if ctx.get("coingecko_id"):
        chart, _, err = coingecko_chart(ctx["coingecko_id"])
        prices = [(int(p[0]), float(p[1])) for p in (chart or {}).get("prices", []) if len(p) == 2 and p[1]]
        if len(prices) >= 91:
            then_ms = prices[-1][0] - 90 * 86400 * 1000
            before = [p for p in prices if p[0] <= then_ms]
            if before and before[-1][1]:
                return ((prices[-1][1] / before[-1][1]) - 1.0) * 100.0, (
                    f"CoinGecko 365 day market_chart for {ctx['coingecko_id']}, latest against 90 days before")
        problem = err or f"CoinGecko holds {len(prices)} daily prices, fewer than 91"
    q, src, why = _cmc_quote(ctx)
    if q is None:
        return _no(f"{problem or 'no coingecko_id'}; {why}")
    val = _num(q.get("percent_change_90d"))
    if val is None:
        return _no(f"{problem or 'no coingecko_id'}; {src} carries no 90 day change on {q['day']}")
    return val, f"{src} (percent_change_90d, {q['day']})"


def _regime_row() -> tuple[Optional[dict], str]:
    try:
        conn = _book.current().conn
        r = _cmc.regime(conn)
    except Exception as exc:
        return None, f"CoinMarketCap regime unreadable: {type(exc).__name__}"
    if r is None:
        return None, "no CoinMarketCap regime stored yet (the core reads it nightly at 00:30 UTC)"
    return r, ""


def m_regime_btc_dominance(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    r, why = _regime_row()
    if r is None:
        return _no(why)
    if r.get("btc_dominance") is None:
        return _no(f"CoinMarketCap global metrics carried no BTC dominance on {r['day']}")
    return float(r["btc_dominance"]), f"{_cmc.REGIME_SOURCE} (BTC dominance, {r['day']})"


def m_regime_cmc_fear_greed(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    r, why = _regime_row()
    if r is None:
        return _no(why)
    if r.get("fear_greed") is None:
        return _no(f"no CoinMarketCap fear and greed reading on {r['day']} (the plan probe may not have allowed it)")
    label = f", {r['fear_greed_label']}" if r.get("fear_greed_label") else ""
    return float(r["fear_greed"]), f"{_cmc.CMC_FNG} ({r['day']}{label})"


def m_category_mcap_change_30d(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    """The coin's CoinMarketCap category's market cap change over 30 days,
    from the nightly categories snapshot; unavailable until it holds 30 days.
    Params: category, default the coin's most specific category tag."""
    conn, match, why = _cmc_match(ctx)
    if match is None:
        return _no(why)
    name = (params or {}).get("category") or _cmc.category_for(conn, match["cmc_id"])
    if not name:
        return _no("no CoinMarketCap category snapshot matches this coin's category tags")
    rows = _cmc.category_series(conn, name)
    if len(rows) < CMC_MIN_CATEGORY_DAYS:
        return _no(f"the CoinMarketCap category {name!r} has {len(rows)} daily snapshots, needs {CMC_MIN_CATEGORY_DAYS}")
    last = rows[-1]
    target = last["day"] - timedelta(days=30)
    then = [r for r in rows if r["day"] <= target]
    if not then or not then[-1]["market_cap"]:
        return _no(f"no snapshot of the CoinMarketCap category {name!r} from 30 days before {last['day']}")
    base = then[-1]
    return ((last["market_cap"] / base["market_cap"]) - 1.0) * 100.0, (
        f"coinmarketcap.com/cryptocurrency-category ({name}, {base['day']} to {last['day']})")


# --- consensus and positioning ---------------------------------------------

def yf_revenue_estimate(ticker: str) -> dict:
    """Analyst revenue estimates by period, memoised. {} when unavailable.

    Shape: {"0y": {avg, low, high, analysts}, "+1y": {...}}. This is the number
    a written thesis is really arguing about. Without a forward year there is no
    way to say a stock is dear on this year and cheap on the next, which is the
    whole shape of a real valuation argument, and the model was left reciting
    the analyst price target because it was the only forward figure it had.
    """

    def produce() -> dict:
        try:
            import yfinance as yf

            frame = yf.Ticker(ticker).revenue_estimate
            if frame is None or getattr(frame, "empty", True):
                return {}
            out: dict = {}
            for period in ("0y", "+1y"):
                if period not in frame.index:
                    continue
                row = frame.loc[period]
                out[period] = {
                    "avg": _num(row.get("avg")),
                    "low": _num(row.get("low")),
                    "high": _num(row.get("high")),
                    "analysts": _num(row.get("numberOfAnalysts")),
                }
            return out
        except Exception as exc:
            log.warning("yfinance revenue_estimate failed for %s: %r", ticker, exc)
            return {}

    return _memo(f"yf_rev_est:{ticker}", TTL_YF_MEMO, produce)


def _estimate_metric(period: str, field: str, label: str):
    def fn(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
        problem = _need_equity(ctx)
        if problem:
            return _no(problem)
        est = yf_revenue_estimate(ticker).get(period) or {}
        val = _num(est.get(field))
        if val is None:
            return _no(f"no analyst {label} revenue estimate is published for {ticker}")
        n = est.get("analysts")
        who = f", {int(n)} analysts" if n else ""
        return val, f"yfinance revenue_estimate[{period}].{field} for {ticker}{who}"

    return fn


m_est_revenue_cy = _estimate_metric("0y", "avg", "current year")
m_est_revenue_ny = _estimate_metric("+1y", "avg", "next year")
m_est_revenue_ny_low = _estimate_metric("+1y", "low", "next year low")
m_est_revenue_ny_high = _estimate_metric("+1y", "high", "next year high")
m_est_analysts_ny = _estimate_metric("+1y", "analysts", "next year")


def m_est_revenue_growth_ny(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    """Expected revenue growth from this year to next, in percent."""
    problem = _need_equity(ctx)
    if problem:
        return _no(problem)
    est = yf_revenue_estimate(ticker)
    cy = _num((est.get("0y") or {}).get("avg"))
    ny = _num((est.get("+1y") or {}).get("avg"))
    if cy is None or ny is None:
        return _no(f"{ticker} lacks a current year or next year revenue estimate")
    if cy <= 0:
        return _no(f"{ticker} current year revenue estimate is not positive, no growth rate")
    return (ny / cy - 1.0) * 100.0, (f"yfinance revenue_estimate for {ticker}, "
                                     f"{ny:,.0f} against {cy:,.0f}")


def _ev(ticker: str) -> Optional[float]:
    info = yf_info(ticker)
    ev = _num(info.get("enterpriseValue"))
    if ev is not None:
        return ev
    # Reconstruct it when yfinance omits it, rather than losing every multiple.
    mcap, cash, debt = (_num(info.get("marketCap")), _num(info.get("totalCash")),
                        _num(info.get("totalDebt")))
    if mcap is None:
        return None
    return mcap + (debt or 0.0) - (cash or 0.0)


def _ev_to_revenue(period: str, label: str):
    def fn(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
        problem = _need_equity(ctx)
        if problem:
            return _no(problem)
        ev = _ev(ticker)
        if ev is None:
            return _no(f"no enterprise value could be formed for {ticker}")
        rev = _num((yf_revenue_estimate(ticker).get(period) or {}).get("avg"))
        if rev is None:
            return _no(f"no analyst {label} revenue estimate is published for {ticker}")
        if rev <= 0:
            return _no(f"{ticker} {label} revenue estimate is not positive")
        return ev / rev, (f"enterprise value {ev:,.0f} over the {label} revenue estimate "
                          f"{rev:,.0f} for {ticker}")

    return fn


m_val_ev_to_revenue_cy = _ev_to_revenue("0y", "current year")
m_val_ev_to_revenue_ny = _ev_to_revenue("+1y", "next year")


def m_val_enterprise_value(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    problem = _need_equity(ctx)
    if problem:
        return _no(problem)
    ev = _ev(ticker)
    if ev is None:
        return _no(f"no enterprise value could be formed for {ticker}")
    return ev, f"yfinance enterpriseValue for {ticker}, or market cap plus debt less cash"


def m_val_net_cash(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    """Cash less debt, taken as market cap less enterprise value.

    That subtraction IS the definition, since enterprise value is market cap
    plus debt less cash. Taking it this way rather than from totalCash and
    totalDebt matters because yfinance's own figures do not reconcile with its
    enterprise value: for ONDS they disagree by 780 million and for MSTR by
    enough to move a target 35%. Deriving it keeps the chain closed, so applying
    a company's CURRENT multiple to its current revenue returns its current
    price. Once that identity holds, a different multiple gives a clean relative
    answer instead of a number carrying a hidden balance sheet error.
    """
    problem = _need_equity(ctx)
    if problem:
        return _no(problem)
    info = yf_info(ticker)
    mcap, ev = _num(info.get("marketCap")), _ev(ticker)
    if mcap is not None and ev is not None:
        return mcap - ev, (f"market cap {mcap:,.0f} less enterprise value {ev:,.0f} for "
                           f"{ticker}, which is cash less debt by definition")
    cash, debt = _num(info.get("totalCash")), _num(info.get("totalDebt"))
    if cash is None and debt is None:
        return _no(f"yfinance reports neither cash nor debt for {ticker}")
    return (cash or 0.0) - (debt or 0.0), (f"yfinance totalCash {cash or 0:,.0f} less totalDebt "
                                           f"{debt or 0:,.0f} for {ticker}, which may not "
                                           "reconcile with the enterprise value used above")


def m_val_shares_outstanding(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    """Shares outstanding, derived from market cap and price where possible.

    yfinance's sharesOutstanding counts one share class. For GOOG it returns
    5.527B, the Class C count, while marketCap spans all 12.23B shares across
    A, B and C. Dividing a whole-company equity value by one class overstates
    the per share result by 2.21x, which printed a 791 dollar target against a
    356 dollar quote. Market cap over price is the share count that is
    consistent with the quote by construction, so a derived target lands beside
    the price it is compared against. Single class names are unaffected: NVDA
    and ONDS both agree to within one share in a billion.
    """
    problem = _need_equity(ctx)
    if problem:
        return _no(problem)
    info = yf_info(ticker)
    mcap = _num(info.get("marketCap"))
    price = _num(info.get("currentPrice")) or _num(info.get("regularMarketPrice"))
    if mcap and price:
        return mcap / price, (f"yfinance marketCap {mcap:,.0f} over price {price} for {ticker}, "
                              "which counts every share class")
    reported = _num(info.get("sharesOutstanding"))
    if reported is None:
        return _no(f"yfinance carries neither a market cap nor a share count for {ticker}")
    return reported, (f"yfinance .info['sharesOutstanding'] for {ticker}. No market cap was "
                      "available to cross check it, so a multi class listing may undercount")

PEER_SYSTEM = ("You name listed comparable companies for equity valuation. You return tickers "
               "only, never commentary and never advice. Never use an em dash or an en dash.")


def _peer_tickers(ticker: str, name: Optional[str], sector: Optional[str]) -> list[dict]:
    """Which listed companies this one should be valued against.

    Chosen by the model rather than by sector code, because who a company
    competes with is a judgement. FMP's free peer list is built from sector and
    market cap, which returns fibre optics and data vendors for a defence drone
    maker, and once put a cannabis company next to a neurosurgery device firm.
    The model is asked only to NAME them. Every multiple is then computed in
    code, so a wrong number cannot be invented, only a wrong peer chosen, and a
    wrong peer is visible.
    """

    def produce() -> list[dict]:
        described = ", ".join(x for x in (name, sector) if x) or "no description available"
        # The exchange classification is the legacy label and it is often the
        # stale one: yfinance files a counter-drone maker under "Communication
        # Equipment", and asking on that alone returned satellite comms peers
        # and reversed the verdict from 32% cheap to 422% dear. What the company
        # actually sells today is the thing to match on.
        summary = (yf_info(ticker).get("longBusinessSummary") or "")[:700]
        prompt = (f"Name the 3 to 5 closest LISTED US comparables for {ticker} ({described}) "
                  f"for a revenue multiple comparison.\n\n"
                  f"What it actually does: {summary or 'no business description available'}\n\n"
                  f"Match on the business it runs today and the customers it sells to, not on "
                  f"its exchange sector label, which is often years out of date. Size matters "
                  f"less than either. Exclude {ticker} itself, anything not listed in the US, "
                  f"and anything delisted or acquired. "
                  f'Answer as JSON: {{"peers":[{{"ticker":"X","why":"six words on why it compares"}}]}}')
        try:
            # Naming comparables is recall, not deliberation: the policy's
            # extract task, one call, cached for a week.
            raw = _llm.complete_json("extract", PEER_SYSTEM, prompt, max_tokens=1200,
                                     label=f"{ticker} peers").get("peers") or []
        except Exception as exc:
            log.warning("peer selection failed for %s: %r", ticker, exc)
            return []
        out = []
        for row in raw[:5]:
            sym = str((row or {}).get("ticker") or "").strip().upper()
            if sym and sym != ticker.upper():
                out.append({"ticker": sym, "why": str(row.get("why") or "").strip() or None})
        return out

    return _memo(f"peers:{ticker}", TTL_PEERS, produce) or []


def peer_valuation(ticker: str, name: Optional[str] = None,
                   sector: Optional[str] = None) -> dict:
    """The peer multiple table, computed in code from named comparables.

    Returns {peers: [...], median_ev_to_revenue_ny, median_ev_to_revenue_cy,
    subject: {...}, verdict}. This is the exhibit a written thesis leans on to
    say a name is dear on this year and cheap on the next, and the registry had
    no way to express it.
    """
    out: dict = {"peers": [], "median_ev_to_revenue_cy": None,
                 "median_ev_to_revenue_ny": None, "subject": None, "reason": None}
    named = _peer_tickers(ticker, name, sector)
    if not named:
        out["reason"] = f"no comparable companies could be named for {ticker}"
        return out

    def multiples(sym: str) -> dict:
        ev = _ev(sym)
        est = yf_revenue_estimate(sym)
        cy = _num((est.get("0y") or {}).get("avg"))
        ny = _num((est.get("+1y") or {}).get("avg"))
        return {
            "ticker": sym,
            "enterprise_value": ev,
            "revenue_cy": cy,
            "revenue_ny": ny,
            "ev_to_revenue_cy": (ev / cy) if ev is not None and cy else None,
            "ev_to_revenue_ny": (ev / ny) if ev is not None and ny else None,
        }

    subject = multiples(ticker)
    out["subject"] = subject
    for peer in named:
        row = multiples(peer["ticker"])
        row["why"] = peer.get("why")
        if row["ev_to_revenue_ny"] is None and row["ev_to_revenue_cy"] is None:
            # A delisted or acquired ticker quotes nothing. Keep it visible so
            # the peer set can be judged, but it must not thin the median.
            row["unavailable_reason"] = ("no enterprise value or forward revenue estimate is "
                                         f"published for {peer['ticker']}, it may be delisted")
        out["peers"].append(row)
    priced = [p for p in out["peers"] if not p.get("unavailable_reason")]
    if not priced:
        out["reason"] = (f"none of the comparables named for {ticker} could be priced, "
                         "so no peer median could be formed")

    def median(key: str) -> Optional[float]:
        vals = sorted(p[key] for p in out["peers"] if p.get(key) is not None)
        if not vals:
            return None
        mid = len(vals) // 2
        return vals[mid] if len(vals) % 2 else (vals[mid - 1] + vals[mid]) / 2.0

    out["median_ev_to_revenue_cy"] = median("ev_to_revenue_cy")
    out["median_ev_to_revenue_ny"] = median("ev_to_revenue_ny")

    # The comparison stated plainly, so the model does not have to derive it and
    # cannot get the direction wrong.
    parts = []
    for period, label in (("cy", "this year"), ("ny", "next year")):
        mine, med = subject.get(f"ev_to_revenue_{period}"), out[f"median_ev_to_revenue_{period}"]
        if mine is None or med is None:
            continue
        gap = (mine / med - 1.0) * 100.0
        word = "dearer than" if gap > 0 else "cheaper than"
        parts.append(f"on {label} revenue {ticker} trades at {mine:.2f}x against a peer median "
                     f"of {med:.2f}x, {abs(gap):.0f}% {word} the group")
    # Sentence case by hand: .capitalize() would lowercase the rest and turn
    # every ticker in the sentence into "onds".
    sentence = ". ".join(parts)
    out["verdict"] = (sentence[0].upper() + sentence[1:] + ".") if sentence else None
    return out


m_consensus_target_mean = _info_metric("targetMeanPrice")
m_consensus_recommendation_mean = _info_metric("recommendationMean", note=", 1 is strong buy and 5 is sell")
m_consensus_analyst_count = _info_metric("numberOfAnalystOpinions")
m_positioning_short_pct_float = _info_metric("shortPercentOfFloat", scale=100.0, note=", converted to percent")
m_positioning_short_ratio = _info_metric("shortRatio", note=", days to cover")


# --- flow -------------------------------------------------------------------

def m_flow_volume_vs_20d(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    """Latest session volume as a multiple of the trailing 20 day average."""
    if ctx.get("asset_type") == "crypto":
        prices, volumes, err = _crypto_series(ctx)
        if not volumes:
            return _no(err or "CoinGecko returned no volume series")
        vols = [v[1] for v in volumes]
        src = ctx.get("_series_src") or ""
        src = f"CoinGecko 365 day total_volumes for {ctx['coingecko_id']}" if src.startswith("CoinGecko") else src
    elif ctx.get("asset_type") == "stock":
        hist = yf_history(ticker, period="1y", interval="1d")
        if hist is None or len(hist) == 0 or "Volume" not in hist:
            return _no(f"Yahoo chart returned no volume history for {ticker}")
        vols = [float(x) for x in hist["Volume"].tolist()]
        src = f"Yahoo chart {ticker} 1y daily volume"
    else:
        return _no(f"volume is not published for {ctx.get('asset_type')} positions")
    vols = [v for v in vols if v and v > 0]
    if len(vols) < 21:
        return _no(f"needs 21 volume readings, got {len(vols)}")
    avg = sum(vols[-21:-1]) / 20.0
    if not avg:
        return _no("the 20 day average volume read as zero")
    return vols[-1] / avg, f"{src}, latest {vols[-1]:,.0f} against a 20 day average of {avg:,.0f}"


def m_flow_range_compression_20v60(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    """20 day average true range over the 60 day, both as a percent of price.

    Below 1.0 means the range is compressing. Equity only, because the free
    CoinGecko OHLC endpoint returns multi day candles beyond 90 days, which is
    too coarse for a 20 day ATR.
    """
    problem = _need_equity(ctx)
    if problem:
        return _no(problem + " (free crypto OHLC is too coarse for a 20 day ATR)")
    hist = yf_history(ticker, period="1y", interval="1d")
    if hist is None or len(hist) < 61:
        have = 0 if hist is None else len(hist)
        return _no(f"needs 61 daily bars, {ticker} has {have}")
    try:
        highs = [float(x) for x in hist["High"].tolist()]
        lows = [float(x) for x in hist["Low"].tolist()]
        closes = [float(x) for x in hist["Close"].tolist()]
    except Exception as exc:
        return _no(f"could not read the OHLC series: {exc}")
    trs = []
    for i in range(1, len(closes)):
        tr = max(highs[i] - lows[i], abs(highs[i] - closes[i - 1]), abs(lows[i] - closes[i - 1]))
        if closes[i]:
            trs.append(tr / closes[i] * 100.0)
    if len(trs) < 60:
        return _no(f"needs 60 true range readings, got {len(trs)}")
    atr20 = sum(trs[-20:]) / 20.0
    atr60 = sum(trs[-60:]) / 60.0
    if not atr60:
        return _no("the 60 day average true range read as zero")
    return atr20 / atr60, (f"Yahoo chart {ticker} daily OHLC, ATR20 {atr20:.2f}% against "
                           f"ATR60 {atr60:.2f}%")


# --- sentiment --------------------------------------------------------------

def _av_symbol(ticker: str, asset_type: str) -> str:
    """Alpha Vantage addresses crypto as CRYPTO:BTC. Coverage is major coins
    only, so a smaller coin comes back as an 'Invalid inputs' Information row."""
    return f"CRYPTO:{ticker.upper()}" if asset_type == "crypto" else ticker.upper()


def _av_parse_time(raw: str) -> Optional[datetime]:
    try:
        return datetime.strptime(raw, "%Y%m%dT%H%M%S").replace(tzinfo=timezone.utc)
    except Exception:
        return None


def av_sentiment(ticker: str, asset_type: str) -> tuple[Optional[dict], Optional[str], Optional[str]]:
    """Relevance weighted sentiment over 7 and 30 day windows, plus the articles.

    Each Alpha Vantage article carries an overall_sentiment_score and a per
    ticker block with relevance_score and ticker_sentiment_score. The per ticker
    score is used when present and weighted by relevance, so an article that
    merely name checks the ticker moves the aggregate very little. When the
    ticker is absent from the block the article is skipped for the aggregate
    rather than folded in on its overall tone.
    """
    symbol = _av_symbol(ticker, asset_type)
    payload, as_of, err = alpha_vantage_news(symbol)
    if payload is None:
        return None, as_of, err
    feed = payload.get("feed") or []
    now = _now()
    bare = ticker.upper()
    articles = []
    for item in feed:
        when = _av_parse_time(str(item.get("time_published") or ""))
        score, relevance = None, None
        for block in item.get("ticker_sentiment") or []:
            name = str(block.get("ticker", "")).upper()
            if name in (symbol.upper(), bare):
                score = _num(block.get("ticker_sentiment_score"))
                relevance = _num(block.get("relevance_score"))
                break
        articles.append({
            "title": item.get("title"),
            "url": item.get("url"),
            "published": when.isoformat() if when else None,
            "source": item.get("source"),
            "provider": "alpha_vantage",
            "summary": (item.get("summary") or "")[:600],
            "overall_sentiment": _num(item.get("overall_sentiment_score")),
            "ticker_sentiment": score,
            "relevance": relevance,
        })

    def window(days: int) -> tuple[Optional[float], int, int]:
        cutoff = now - timedelta(days=days)
        num = den = 0.0
        scored = 0
        total = 0
        for art in articles:
            if not art["published"]:
                continue
            when = datetime.fromisoformat(art["published"])
            if when < cutoff:
                continue
            total += 1
            if art["ticker_sentiment"] is None or art["relevance"] is None:
                continue
            num += art["ticker_sentiment"] * art["relevance"]
            den += art["relevance"]
            scored += 1
        return (num / den if den else None), total, scored

    s7, n7, c7 = window(7)
    s30, n30, c30 = window(30)
    return {
        "symbol": symbol,
        "news_score_7d": s7,
        "news_score_30d": s30,
        "article_count_7d": n7,
        "article_count_30d": n30,
        "scored_7d": c7,
        "scored_30d": c30,
        "articles": articles,
        "method": ("relevance weighted mean of ticker_sentiment_score over articles "
                   "whose ticker block names this asset"),
    }, as_of, None


def deepseek_sentiment(ticker: str, asset_type: str) -> tuple[Optional[dict], Optional[str], Optional[str]]:
    """Score the corpus we already hold, when Alpha Vantage will not answer.

    Alpha Vantage allows 25 requests a day and covers crypto poorly, so this is
    the fallback. It reads the same Google News, yfinance and SEC headlines the
    research pass uses, which means no extra fetching and full crypto coverage.

    A lexicon scorer was tried first and rejected with evidence: VADER scored
    "files for bankruptcy protection" and "beats earnings, raises guidance" both
    at 0.00, because it was trained on social media rather than markets. The
    same six headlines through DeepSeek returned -1.00 and +0.90.

    Output is deliberately the same -1 to +1 shape Alpha Vantage returns, so a
    predicate threshold keeps its meaning when the source changes. The source is
    always recorded, because two scales must never share one series.
    """
    if _llm.current() is None:
        return None, None, "no model caller bound, cannot score the corpus locally"
    try:
        from .corpus import build_corpus

        corpus = build_corpus(ticker, asset_type)
    except Exception as exc:
        return None, None, f"corpus unavailable for {ticker}: {exc}"
    heads = [a for a in (corpus.get("articles") or []) if a.get("title")][:60]
    if not heads:
        return None, None, f"no headlines in hand for {ticker}"

    listing = "\n".join(f"{i}. {a['title'][:180]}" for i, a in enumerate(heads))
    prompt = (
        f"Score each headline for its likely effect on {ticker}'s price, from -1.0 "
        f"(very negative) to 1.0 (very positive). Judge the effect on this asset "
        f"specifically: a headline that does not concern it scores 0. Return JSON "
        f'{{"scores":[{{"i":0,"s":-0.9}}]}} and nothing else.\n\n{listing}')
    try:
        rows = _llm.complete_json("classify", "You score market headlines. Reply with JSON only.", prompt,
                                  max_tokens=3000, label=f"{ticker} sentiment").get("scores") or []
    except Exception as exc:
        return None, None, f"headline scoring failed for {ticker}: {exc}"

    scored = []
    for row in rows:
        val, idx = _num(row.get("s")), row.get("i")
        if val is None or not isinstance(idx, int) or not 0 <= idx < len(heads):
            continue
        scored.append((heads[idx], max(-1.0, min(1.0, val))))
    if not scored:
        return None, None, f"DeepSeek returned no usable scores for {ticker}"

    now = datetime.now(timezone.utc)

    def window(days: int):
        cutoff = now - timedelta(days=days)
        vals, total = [], 0
        for art, val in scored:
            raw = art.get("published") or art.get("pubDate") or ""
            when = None
            try:
                if raw:
                    when = datetime.fromisoformat(str(raw).replace("Z", "+00:00"))
                    if when.tzinfo is None:
                        when = when.replace(tzinfo=timezone.utc)
            except (ValueError, TypeError):
                when = None
            # An undated headline still counts: dropping it would bias the mean
            # toward whichever source happens to stamp its items.
            if when is not None and when < cutoff:
                continue
            total += 1
            vals.append(val)
        return (sum(vals) / len(vals) if vals else None), total, len(vals)

    s7, n7, c7 = window(7)
    s30, n30, c30 = window(30)
    as_of = now.strftime("%Y-%m-%dT%H:%M:%SZ")
    return {
        "symbol": ticker, "news_score_7d": s7, "news_score_30d": s30,
        "article_count_7d": n7, "article_count_30d": n30,
        "scored_7d": c7, "scored_30d": c30, "articles": [a for a, _ in scored],
        "sentiment_source": "model",
        "method": ("unweighted mean of per headline scores from DeepSeek over the "
                   "corpus already fetched, on the same -1 to 1 scale as Alpha Vantage"),
    }, as_of, None


def sentiment_for(ticker: str, asset_type: str) -> tuple[Optional[dict], Optional[str], Optional[str]]:
    """Alpha Vantage first, then our own scoring of the corpus we already hold.

    Alpha Vantage is preferred because it is an outside index rather than our own
    judgement, but it allows only 25 requests a day and covers crypto poorly. The
    fallback keeps the same -1 to 1 scale so thresholds survive the switch, and
    every payload carries sentiment_source so the two are never confused.
    """
    data, as_of, err = av_sentiment(ticker, asset_type)
    if data is not None and _num(data.get("news_score_30d")) is not None:
        data.setdefault("sentiment_source", "alpha_vantage")
        return data, as_of, None
    first = err or "Alpha Vantage returned no scored articles"
    # One model scoring per subject per hour: three sentiment metrics read it.
    data, as_of, err2 = _memo(f"model_sentiment:{ticker}:{asset_type}", 3600, lambda: deepseek_sentiment(ticker, asset_type))
    if data is None:
        return None, None, f"{first}; fallback also failed: {err2}"
    log.info("sentiment for %s came from the DeepSeek fallback (%s)", ticker, first)
    return data, as_of, None


def _sentiment_source_note(data: dict, as_of: Optional[str]) -> str:
    if data.get("sentiment_source") == "model":
        return (f"The policy's classify model scored {data['scored_30d']} headlines already fetched for "
                f"{data['symbol']} as of {as_of}, same -1 to 1 scale as Alpha Vantage")
    return (f"https://www.alphavantage.co/query?function=NEWS_SENTIMENT&tickers={data['symbol']} "
            f"as of {as_of}, {data['scored_30d']} scored articles in 30 days")


def _sentiment_metric(field: str, label: str):
    def fn(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
        data, as_of, err = sentiment_for(ticker, ctx.get("asset_type") or "stock")
        if data is None:
            return _no(err or "no sentiment source answered")
        val = _num(data.get(field))
        if val is None:
            return _no(f"no scored articles in the window for {data['symbol']} ({label})")
        return val, _sentiment_source_note(data, as_of)

    return fn


def m_sentiment_article_count_7d(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    data, as_of, err = sentiment_for(ticker, ctx.get("asset_type") or "stock")
    if data is None:
        return _no(err or "no sentiment source answered")
    return float(data["article_count_7d"]), _sentiment_source_note(data, as_of)


# ---------------------------------------------------------------------------
# The registry

# --- themes ----------------------------
#
# A theme is a subject of kind theme; its numbers are read from the tables the
# core's daily scan fills (theme_member_daily, category_snapshots,
# market_daily, tvl_category_daily, theme_news_daily). No network at check
# time. The arithmetic is worker.themes.metrics, the contract's definitions.

from ..themes import metrics as _tm  # noqa: E402


def _theme_of(ctx: dict):
    """(conn, theme row, live members) for a theme context, or a reason."""
    if ctx.get("asset_type") != "theme":
        return None, None, None, f"metric is for themes only, {ctx.get('ticker')} is {ctx.get('asset_type')}"
    try:
        conn = _book.current().conn
    except Exception as exc:
        return None, None, None, f"no database bound: {type(exc).__name__}"
    sid = ctx.get("subject_id")
    theme = _tm.theme_by_subject(conn, sid) if sid else None
    if not theme:
        return None, None, None, f"no theme row for subject {sid}"
    return conn, theme, _tm.members(conn, theme["id"]), None


def _theme_series(conn, mem: list, extra: tuple = (), bench: str = _tm.BTC) -> tuple[dict, dict]:
    ids = [m["coingecko_id"] for m in mem] + [c for c in extra if c]
    series = _tm.load_series(conn, ids + [bench])
    b = series.pop(bench, {})
    return series, b


def _market_only(theme: dict, market: str, alt: str = "") -> Optional[str]:
    """A reason when the metric is for the other market's themes."""
    m = theme.get("market") or "crypto"
    if m == market:
        return None
    if m == "stocks":
        return f"theme {theme['name']} is a stock theme measured against SPY" + (f"; use {alt}" if alt else "")
    return f"theme {theme['name']} is a crypto theme measured against BTC" + (f"; use {alt}" if alt else "")


def _basket(n: int, market: str = "crypto"):
    def fn(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
        conn, theme, mem, err = _theme_of(ctx)
        if err:
            return _no(err)
        alt = f"theme.basket_rel_{'btc' if market == 'stocks' else 'spy'}_{n}d"
        if why := _market_only(theme, market, alt):
            return _no(why)
        if not mem:
            return _no(f"theme {theme['name']} has no members")
        m_ = _tm.measure_of(theme)
        series, bench = _theme_series(conn, mem, bench=m_.bench)
        ms = {m["coingecko_id"]: series.get(m["coingecko_id"], {}) for m in mem}
        v = m_.basket(ms, bench, n)
        if v is None:
            return _no(f"no member has {n} days of daily prices against {m_.label} yet")
        return v, f"theme_member_daily, median of {len(ms)} members against {m_.label} over {n} days"
    return fn


def m_theme_breadth_30d(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    conn, theme, mem, err = _theme_of(ctx)
    if err:
        return _no(err)
    m_ = _tm.measure_of(theme)
    series, bench = _theme_series(conn, mem, bench=m_.bench)
    v = m_.breadth({m["coingecko_id"]: series.get(m["coingecko_id"], {}) for m in mem}, bench)
    if v is None:
        return _no(f"no member has 30 days of daily prices against {m_.label} yet")
    return v, f"theme_member_daily, members up more than {m_.up_bar:g} percent against {m_.label} over 30 days"


def m_theme_volume_ratio(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    conn, theme, mem, err = _theme_of(ctx)
    if err:
        return _no(err)
    m_ = _tm.measure_of(theme)
    series, bench = _theme_series(conn, mem, bench=m_.bench)
    v = m_.volume({m["coingecko_id"]: series.get(m["coingecko_id"], {}) for m in mem}, bench)
    if v is None:
        return _no("no member has 30 days of volume yet")
    if m_.stocks:
        return v, "theme_member_daily, member dollar volume 5 over 21 trading day average"
    return v, "theme_member_daily, member volume 7 day over 30 day average"


def m_theme_mcap_share_change(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    conn, theme, mem, err = _theme_of(ctx)
    if err:
        return _no(err)
    if why := _market_only(theme, "crypto", "theme.etf_rel_spy_30d"):
        return _no(why)
    cats = list(theme.get("category_ids") or [])
    if not cats:
        return _no(f"theme {theme['name']} names no CoinGecko category")
    v = _tm.share_change_30d(_tm.category_mcap(conn, cats), _tm.total_mcap(conn))
    if v is None:
        return _no("fewer than 30 days of category snapshots and market totals are stored yet")
    return v, f"category_snapshots ({', '.join(cats)}) over market_daily total market cap, 30 days"


def _member_key(raw: Optional[str], theme: dict) -> Optional[str]:
    """A coin id as given; a stock theme also takes a bare ticker."""
    if not raw:
        return None
    raw = str(raw).strip()
    if (theme.get("market") or "crypto") == "stocks" and not raw.startswith("us:"):
        return "us:" + raw.upper().replace(".", "-")
    return raw


def _coin_param(params: dict, mem: list, theme: dict, key: str = "coin") -> Optional[str]:
    p = params or {}
    return _member_key(p.get(key) or p.get("ticker"), theme) or _tm.leader_of(mem)


def _leader_rel(market: str):
    def fn(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
        conn, theme, mem, err = _theme_of(ctx)
        if err:
            return _no(err)
        if why := _market_only(theme, market, f"theme.leader_rel_{'btc' if market == 'stocks' else 'spy'}_30d"):
            return _no(why)
        coin = _coin_param(params, mem, theme)
        if not coin:
            return _no("no coin given and the theme has no leader")
        m_ = _tm.measure_of(theme)
        series, bench = _theme_series(conn, [], (coin,), bench=m_.bench)
        v = m_.rel(series.get(coin, {}), bench, 30)
        if v is None:
            return _no(f"{coin} has no 30 day daily price history against {m_.label} yet")
        return v, f"theme_member_daily, {coin} against {m_.label} over 30 days"
    return fn


m_theme_leader_rel_btc = _leader_rel("crypto")


def m_theme_leader_drawdown(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    conn, theme, mem, err = _theme_of(ctx)
    if err:
        return _no(err)
    coin = _coin_param(params, mem, theme)
    if not coin:
        return _no("no coin given and the theme has no leader")
    m_ = _tm.measure_of(theme)
    series, bench = _theme_series(conn, [], (coin,), bench=m_.bench)
    start = _tm.theme_start(theme)
    v = _tm.drawdown_pct(series.get(coin, {}), bench, start)
    if v is None:
        return _no(f"{coin} has no daily price since {start.isoformat()}")
    return v, f"theme_member_daily, {coin} from its high since {start.isoformat()}"


def m_theme_corr_30d(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    conn, theme, mem, err = _theme_of(ctx)
    if err:
        return _no(err)
    a = _member_key((params or {}).get("a"), theme) or _tm.leader_of(mem)
    b = _member_key((params or {}).get("b"), theme) or _tm.first_catch_up(mem)
    if not a or not b:
        return _no("needs two members: the theme has no leader and catch-up pair")
    m_ = _tm.measure_of(theme)
    series, bench = _theme_series(conn, [], (a, b), bench=m_.bench)
    v = m_.corr(series.get(a, {}), series.get(b, {}), bench)
    if v is None:
        return _no(f"{a} and {b} do not share a month of daily prices yet")
    if m_.stocks:
        return v, f"theme_member_daily, correlation of {a} and {b} daily returns against SPY, 21 trading days"
    return v, f"theme_member_daily, correlation of {a} and {b} daily returns against BTC, 30 days"


def m_theme_tvl_change(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    conn, theme, mem, err = _theme_of(ctx)
    if err:
        return _no(err)
    if why := _market_only(theme, "crypto"):
        return _no(why)
    cat = (params or {}).get("category") or (theme.get("evidence") or {}).get("tvl_category")
    if not cat:
        return _no("no DefiLlama category given and the theme's evidence names none")
    v = _tm.change_30d(_tm.tvl_by_day(conn, cat))
    if v is None:
        return _no(f"fewer than 30 days of DefiLlama TVL are stored for {cat}")
    return v, f"tvl_category_daily, DefiLlama category {cat}, 30 days"


def m_theme_news_velocity(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    conn, theme, mem, err = _theme_of(ctx)
    if err:
        return _no(err)
    v = _tm.news_velocity(_tm.news_by_day(conn, theme["id"]))
    if v is None:
        return _no("no article counts are stored for this theme's search terms yet")
    return v, "theme_news_daily (GDELT), articles a day 7 over 28 day average"


def m_theme_etf_rel_spy(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    """A stock theme's yardstick ETF against SPY over 30 days."""
    conn, theme, mem, err = _theme_of(ctx)
    if err:
        return _no(err)
    if why := _market_only(theme, "stocks", "theme.mcap_share_change_30d"):
        return _no(why)
    etf = _tm.etf_of(theme)
    if not etf:
        return _no(f"theme {theme['name']} names no ETF (an operator theme measures its own members)")
    series = _tm.load_series(conn, ["us:" + etf, _tm.SPY])
    v = _tm.rel_td(series.get("us:" + etf, {}), series.get(_tm.SPY, {}), 30)
    if v is None:
        return _no(f"{etf} has no 30 days of daily closes against SPY yet")
    return v, f"theme_member_daily, the {etf} ETF against SPY over 30 days (Yahoo daily closes)"


# ---------------------------------------------------------------------------
#
# This is the closed set. A predicate may only name a metric that appears here,
# which is what makes automatic monitoring possible: the model cannot invent
# "community_vibes" and leave the monitor with nothing to run.

BOTH = ("stock", "crypto", "fx", "cash")
EQUITY = ("stock",)
CRYPTO = ("crypto",)
THEME = ("theme",)

REDDIT_RETIRED = ("CoinGecko reports no Reddit figures for the tracked coins, so it never reads "
                  "(retired 21 Oct 2026, migration 0055)")

METRIC_REGISTRY: dict[str, dict] = {
    # price
    "price.spot": {
        "fn": m_price_spot, "unit": "usd", "asset_types": BOTH,
        "description": "Latest price in USD.",
        "source": "price_history, marked by the Go price loop (CoinGecko, DexScreener, FMP or Yahoo, Frankfurter)",
    },
    "price.pct_from_cost": {
        "fn": m_price_pct_from_cost, "unit": "percent", "asset_types": BOTH,
        "description": "Price against your average cost. Negative means under water.",
        "source": "position_log average cost plus the live price layer",
    },
    "price.pct_from_ath": {
        "fn": m_price_pct_from_ath, "unit": "percent", "asset_types": ("stock", "crypto"),
        "description": "Price against the all time high. Always negative or zero.",
        "source": "CoinGecko ath_change_percentage for crypto, Yahoo chart weekly high for equity",
    },
    "price.pct_from_52w_low": {
        "fn": m_price_pct_from_52w_low, "unit": "percent", "asset_types": ("stock", "crypto"),
        "description": "How far price sits above its 52 week low.",
        "source": "Yahoo chart 1y daily for equity, CoinGecko 365 day series for crypto",
    },
    # technicals
    "tech.rsi_14": {
        "fn": m_tech_rsi_14, "unit": "index", "asset_types": ("stock", "crypto"),
        "description": "Daily RSI(14). Below 30 is oversold, above 70 is overbought.",
        "source": "Yahoo chart daily closes for equity, CoinGecko daily closes for crypto",
    },
    "tech.above_200w_ma": {
        "fn": m_tech_above_200w_ma, "unit": "boolean", "asset_types": EQUITY,
        "description": "1 when price is above the 200 week moving average, else 0.",
        "source": "Yahoo chart full weekly history",
    },
    # fundamentals
    "fund.revenue_growth_yoy": {
        "fn": _info_metric("revenueGrowth", scale=100.0, note=", converted to percent"),
        "unit": "percent", "asset_types": EQUITY,
        "description": "Year on year revenue growth.", "source": "yfinance info",
    },
    "fund.gross_margin": {
        "fn": _info_metric("grossMargins", scale=100.0, note=", converted to percent"),
        "unit": "percent", "asset_types": EQUITY,
        "description": "Gross margin.", "source": "yfinance info",
    },
    "fund.ebitda_margin": {
        "fn": _info_metric("ebitdaMargins", scale=100.0, note=", converted to percent"),
        "unit": "percent", "asset_types": EQUITY,
        "description": "EBITDA margin.", "source": "yfinance info",
    },
    "fund.debt_to_equity": {
        "fn": m_fund_debt_to_equity, "unit": "ratio", "asset_types": EQUITY,
        "description": "Debt to equity as a ratio, so 0.5 means half.", "source": "yfinance info",
    },
    "fund.current_ratio": {
        "fn": _info_metric("currentRatio"), "unit": "ratio", "asset_types": EQUITY,
        "description": "Current assets over current liabilities.", "source": "yfinance info",
    },
    # valuation
    "val.ps_ratio": {
        "fn": _info_metric("priceToSalesTrailing12Months"), "unit": "ratio", "asset_types": EQUITY,
        "description": "Trailing twelve month price to sales.", "source": "yfinance info",
    },
    "val.forward_pe": {
        "fn": _info_metric("forwardPE"), "unit": "ratio", "asset_types": EQUITY,
        "description": "Forward price to earnings.", "source": "yfinance info",
    },
    "val.ps_percentile_5y": {
        "fn": m_val_ps_percentile_5y, "unit": "percentile", "asset_types": EQUITY,
        "description": ("Where today's P/S sits in the stock's own annual history, 0 to 100. "
                        "0 is cheaper than every year on record, 100 is dearer than all of them."),
        "source": "FMP annual ratios, roughly 5 fiscal years on the free tier",
    },
    # forward estimates. The only forward looking figures in the registry that
    # are not a price target, so the only way to argue about a future year.
    "est.revenue_cy": {
        "fn": m_est_revenue_cy, "unit": "usd", "asset_types": EQUITY,
        "description": "Analyst consensus revenue for the current fiscal year.",
        "source": "yfinance revenue_estimate",
    },
    "est.revenue_ny": {
        "fn": m_est_revenue_ny, "unit": "usd", "asset_types": EQUITY,
        "description": "Analyst consensus revenue for next fiscal year.",
        "source": "yfinance revenue_estimate",
    },
    "est.revenue_ny_low": {
        "fn": m_est_revenue_ny_low, "unit": "usd", "asset_types": EQUITY,
        "description": ("Lowest analyst revenue estimate for next fiscal year. A bear case that "
                        "was published rather than invented."),
        "source": "yfinance revenue_estimate",
    },
    "est.revenue_ny_high": {
        "fn": m_est_revenue_ny_high, "unit": "usd", "asset_types": EQUITY,
        "description": ("Highest analyst revenue estimate for next fiscal year. A bull case that "
                        "was published rather than invented."),
        "source": "yfinance revenue_estimate",
    },
    "est.analysts_ny": {
        "fn": m_est_analysts_ny, "unit": "count", "asset_types": EQUITY,
        "description": "How many analysts stand behind the next year revenue estimate.",
        "source": "yfinance revenue_estimate",
    },
    "est.revenue_growth_ny": {
        "fn": m_est_revenue_growth_ny, "unit": "percent", "asset_types": EQUITY,
        "description": "Expected revenue growth from the current year to next year.",
        "source": "yfinance revenue_estimate",
    },
    # valuation on forward revenue
    "val.enterprise_value": {
        "fn": m_val_enterprise_value, "unit": "usd", "asset_types": EQUITY,
        "description": "Enterprise value, market cap plus debt less cash.",
        "source": "yfinance info",
    },
    "val.net_cash": {
        "fn": m_val_net_cash, "unit": "usd", "asset_types": EQUITY,
        "description": ("Cash less debt. Add it to a target enterprise value to get equity "
                        "value, which is what a per share target is built from."),
        "source": "yfinance info",
    },
    "val.shares_outstanding": {
        "fn": m_val_shares_outstanding, "unit": "count", "asset_types": EQUITY,
        "description": "Shares outstanding, the divisor for any per share target.",
        "source": "yfinance info",
    },
    "val.ev_to_revenue_cy": {
        "fn": m_val_ev_to_revenue_cy, "unit": "x", "asset_types": EQUITY,
        "description": "Enterprise value over this year's consensus revenue.",
        "source": "yfinance",
    },
    "val.ev_to_revenue_ny": {
        "fn": m_val_ev_to_revenue_ny, "unit": "x", "asset_types": EQUITY,
        "description": ("Enterprise value over next year's consensus revenue. Compare it with "
                        "the same multiple on peers: a name can be dear on this year and the "
                        "cheapest in its group on next."),
        "source": "yfinance",
    },
    # consensus
    "consensus.target_mean": {
        "fn": m_consensus_target_mean, "unit": "usd", "asset_types": EQUITY,
        "description": "Mean analyst price target.", "source": "yfinance info",
    },
    "consensus.recommendation_mean": {
        "fn": m_consensus_recommendation_mean, "unit": "score", "asset_types": EQUITY,
        "description": "Mean analyst recommendation, 1 is strong buy and 5 is sell.",
        "source": "yfinance info",
    },
    "consensus.analyst_count": {
        "fn": m_consensus_analyst_count, "unit": "count", "asset_types": EQUITY,
        "description": "Number of analysts covering the name.", "source": "yfinance info",
    },
    # positioning
    "positioning.short_pct_float": {
        "fn": m_positioning_short_pct_float, "unit": "percent", "asset_types": EQUITY,
        "description": "Short interest as a percent of float.", "source": "yfinance info",
    },
    "positioning.short_ratio": {
        "fn": m_positioning_short_ratio, "unit": "days", "asset_types": EQUITY,
        "description": "Days to cover the short interest at average volume.", "source": "yfinance info",
    },
    # events
    "event.days_to_earnings": {
        "fn": m_event_days_to_earnings, "unit": "days", "asset_types": EQUITY,
        "description": "Days until the next scheduled earnings date. Negative once it has passed.",
        "source": "yfinance calendar",
    },
    "event.material_filing_7d": {
        "fn": m_event_material_filing_7d, "unit": "count", "asset_types": EQUITY,
        "description": "8-K filings in the last 7 days, so a count above zero means something material happened.",
        "source": "SEC EDGAR submissions",
    },
    "event.insider_sells_30d": {
        "fn": m_event_insider_sells_30d, "unit": "count", "asset_types": EQUITY,
        "description": "Form 4 filings in the last 30 days reporting an open market sale (code S).",
        "source": "SEC EDGAR Form 4 XML",
    },
    # chain
    "chain.tvl": {
        "fn": m_chain_tvl, "unit": "usd", "asset_types": CRYPTO,
        "description": ("Total value locked. params: {\"chain\": \"sui\"} or "
                        "{\"protocol\": \"jupiter\"}. Slugs are resolved against DefiLlama's own tables."),
        "source": "DefiLlama",
    },
    "chain.tvl_change_30d": {
        "fn": m_chain_tvl_change_30d, "unit": "percent", "asset_types": CRYPTO,
        "description": "Percent change in chain TVL over the last 30 days. params: {\"chain\": \"sui\"}.",
        "source": "DefiLlama historicalChainTvl",
    },
    "revenue.fees_30d": {
        "fn": m_revenue_fees_30d, "unit": "usd", "asset_types": CRYPTO,
        "description": "Protocol fees collected over the last 30 days, the nearest thing a chain has to revenue.",
        "source": "DefiLlama",
    },
    "revenue.fees_1y": {
        "fn": m_revenue_fees_1y, "unit": "usd", "asset_types": CRYPTO,
        "description": "Protocol fees over the trailing year.", "source": "DefiLlama",
    },
    "value.mcap_to_fees": {
        "fn": m_value_mcap_to_fees, "unit": "ratio", "asset_types": CRYPTO,
        "description": "Market cap divided by trailing year fees. The crypto equivalent of a price to earnings multiple, and the check on whether a target is paid for by anything the chain earns.",
        "source": "DefiLlama and CoinGecko",
    },
    # valuation anchors, the basis a derived target must cite
    "value.ath": {
        "fn": m_value_ath, "unit": "usd", "asset_types": CRYPTO,
        "description": "All time high price in USD, with the date it was set. Anchor for any cycle based target.",
        "source": "CoinGecko",
    },
    "value.market_cap": {
        "fn": m_value_market_cap, "unit": "usd", "asset_types": CRYPTO,
        "description": "Circulating market capitalisation in USD.", "source": "CoinGecko",
    },
    "value.fdv": {
        "fn": m_value_fdv, "unit": "usd", "asset_types": CRYPTO,
        "description": "Fully diluted valuation in USD, the market cap if all supply circulated.",
        "source": "CoinGecko",
    },
    "value.fdv_to_mcap": {
        "fn": m_value_fdv_to_mcap, "unit": "ratio", "asset_types": CRYPTO,
        "description": "FDV divided by market cap. 1.0 means fully circulating; 2.5 means the same price implies 2.5x the valuation once diluted.",
        "source": "CoinGecko",
    },
    # supply
    "supply.circulating_pct": {
        "fn": m_supply_circulating_pct, "unit": "percent", "asset_types": CRYPTO,
        "description": "Circulating supply as a percent of total supply.", "source": "CoinGecko, else CoinMarketCap",
    },
    "supply.unlock_overhang_pct": {
        "fn": m_supply_unlock_overhang_pct, "unit": "percent", "asset_types": CRYPTO,
        "description": "Percent of total supply not yet circulating, which is the unlock overhang.",
        "source": "CoinGecko, else CoinMarketCap",
    },
    # social: retired (migration 0055). CoinGecko reports no Reddit figures for
    # any tracked coin, so these never read. They stay in the registry so an
    # old condition still shows its label; the compiler may not choose them
    # and a locked condition on one is faulty.
    "social.reddit_subscribers": {
        "fn": _cg_field("community_data", "reddit_subscribers", "subreddit size"),
        "unit": "count", "asset_types": CRYPTO,
        "description": "Subreddit subscriber count. Retired: CoinGecko reports none for the tracked coins.",
        "source": "CoinGecko community_data", "retired": REDDIT_RETIRED,
    },
    "social.reddit_active_48h": {
        "fn": _cg_field("community_data", "reddit_accounts_active_48h", "active accounts"),
        "unit": "count", "asset_types": CRYPTO,
        "description": "Reddit accounts active in the subreddit over 48 hours. Retired: CoinGecko reports none for the tracked coins.",
        "source": "CoinGecko community_data", "retired": REDDIT_RETIRED,
    },
    "social.reddit_active_change_30d": {
        "fn": m_social_reddit_active_change_30d, "unit": "count", "asset_types": CRYPTO,
        "description": "Change in active Reddit accounts over 30 days. Retired: CoinGecko reports none for the tracked coins.",
        "source": "local daily snapshots of CoinGecko community_data", "retired": REDDIT_RETIRED,
    },
    # developer: GitHub, through the repo CoinMarketCap lists as source_code
    "dev.prs_merged_30d": {
        "fn": m_dev_prs_merged_30d, "unit": "count", "asset_types": CRYPTO,
        "description": ("Pull requests merged in 30 days on the project's GitHub repository (the one CoinMarketCap "
                        "lists as source code), counted by GitHub search."),
        "source": "GitHub (repo from CoinMarketCap urls.source_code)",
    },
    "dev.commits_4w": {
        "fn": m_dev_commits_4w, "unit": "count", "asset_types": CRYPTO,
        "description": "Commits to the default branch of the project's GitHub repository in the last 4 weeks.",
        "source": "GitHub (repo from CoinMarketCap urls.source_code), else CoinGecko developer_data",
    },
    "dev.issue_close_ratio": {
        "fn": m_dev_issue_close_ratio, "unit": "ratio", "asset_types": CRYPTO,
        "description": "Closed issues over all issues on the GitHub repository, cumulative. A falling ratio means the backlog is growing.",
        "source": "GitHub search (repo from CoinMarketCap urls.source_code), else CoinGecko developer_data",
    },
    # CoinMarketCap: the core's nightly tables (migration 0055)
    "value.mcap_dominance": {
        "fn": m_value_mcap_dominance, "unit": "percent", "asset_types": CRYPTO,
        "description": "Its share of total crypto market cap, in percent, from CoinMarketCap's nightly quote.",
        "source": "CoinMarketCap cmc_quote_daily",
    },
    "price.change_90d": {
        "fn": m_price_change_90d, "unit": "percent", "asset_types": CRYPTO,
        "description": "Price change over 90 days, in percent. CoinGecko's daily chart, else CoinMarketCap's nightly quote.",
        "source": "CoinGecko market_chart, else CoinMarketCap cmc_quote_daily",
    },
    "flow.volume_7d_vs_30d": {
        "fn": m_flow_volume_7d_vs_30d, "unit": "ratio", "asset_types": CRYPTO,
        "description": "Seven day volume a day over its 30 day pace. Above 1 means trading is picking up. CoinMarketCap adjusted volume.",
        "source": "CoinMarketCap cmc_quote_daily",
    },
    "supply.unlocked_pct": {
        "fn": m_supply_unlocked_pct, "unit": "percent", "asset_types": CRYPTO,
        "description": "Share of total supply CoinMarketCap counts as unlocked, in percent. A CoinMarketCap estimate.",
        "source": "CoinMarketCap cmc_quote_daily (CMC estimate)",
    },
    "regime.btc_dominance": {
        "fn": m_regime_btc_dominance, "unit": "percent", "asset_types": CRYPTO,
        "description": "Bitcoin's share of total crypto market cap, in percent. Rising dominance usually means altcoins lag.",
        "source": "CoinMarketCap cmc_regime_daily",
    },
    "regime.cmc_fear_greed": {
        "fn": m_regime_cmc_fear_greed, "unit": "index", "asset_types": CRYPTO,
        "description": "CoinMarketCap's fear and greed index, 0 to 100, a different index from regime.fear_greed (alternative.me).",
        "source": "CoinMarketCap cmc_regime_daily",
    },
    "category.mcap_change_30d": {
        "fn": m_category_mcap_change_30d, "unit": "percent", "asset_types": CRYPTO,
        "description": ("Its CoinMarketCap category's market cap change over 30 days, in percent. Params: category, default "
                        "the coin's most specific category. Unavailable until 30 daily snapshots exist."),
        "source": "CoinMarketCap cmc_category_daily",
    },
    # regime
    "regime.fear_greed": {
        "fn": m_regime_fear_greed, "unit": "index", "asset_types": CRYPTO,
        "description": "Crypto Fear and Greed index, 0 to 100. Below 25 is extreme fear.",
        "source": "https://api.alternative.me/fng/",
    },
    # sentiment
    "sentiment.news_score_7d": {
        "fn": _sentiment_metric("news_score_7d", "7 day window"), "unit": "score",
        "asset_types": ("stock", "crypto"),
        "description": ("Relevance weighted news sentiment over 7 days, roughly -1 to 1. "
                        "Below -0.15 is bearish. Crypto coverage is major coins only."),
        "source": "Alpha Vantage NEWS_SENTIMENT",
    },
    "consensus.target_median": {
        "fn": m_consensus_target_median, "unit": "usd", "asset_types": EQUITY,
        "description": "Median analyst price target, less swayed by a single outlier than the mean.",
        "source": "FMP price-target-consensus",
    },
    "consensus.target_trend_90d": {
        "fn": m_consensus_target_trend, "unit": "percent", "asset_types": EQUITY,
        "description": "Percent change in average analyst target, last quarter against last year. Positive means analysts are marking the name up.",
        "source": "FMP price-target-summary",
    },
    "consensus.net_upgrades_90d": {
        "fn": m_consensus_net_upgrades_90d, "unit": "count", "asset_types": EQUITY,
        "description": "Analyst upgrades minus downgrades over the last 90 days. Maintains are excluded.",
        "source": "FMP grades",
    },
    "sentiment.news_score_30d": {
        "fn": _sentiment_metric("news_score_30d", "30 day window"), "unit": "score",
        "asset_types": ("stock", "crypto"),
        "description": "Relevance weighted news sentiment over 30 days, roughly -1 to 1.",
        "source": "Alpha Vantage NEWS_SENTIMENT",
    },
    "sentiment.article_count_7d": {
        "fn": m_sentiment_article_count_7d, "unit": "count", "asset_types": ("stock", "crypto"),
        "description": "Articles mentioning the asset in the last 7 days. A collapse in coverage is itself a signal.",
        "source": "Alpha Vantage NEWS_SENTIMENT",
    },
    # flow
    "flow.volume_vs_20d": {
        "fn": m_flow_volume_vs_20d, "unit": "multiple", "asset_types": ("stock", "crypto"),
        "description": "Latest volume over the trailing 20 day average. Above 2 is a spike.",
        "source": "Yahoo chart daily volume for equity, CoinGecko total_volumes for crypto",
    },
    "flow.range_compression_20v60": {
        "fn": m_flow_range_compression_20v60, "unit": "ratio", "asset_types": EQUITY,
        "description": "20 day ATR over 60 day ATR, both as a percent of price. Below 1 means the range is compressing.",
        "source": "Yahoo chart daily OHLC",
    },
    # themes
    "theme.basket_rel_btc_30d": {
        "fn": _basket(30), "unit": "percent", "asset_types": THEME, "markets": ("crypto",),
        "description": "Equal weighted median member return against BTC over 30 days. Negative means the basket lags BTC.",
        "source": "theme_member_daily (CoinGecko daily closes kept by the theme scan)",
    },
    "theme.basket_rel_btc_7d": {
        "fn": _basket(7), "unit": "percent", "asset_types": THEME, "markets": ("crypto",),
        "description": "Equal weighted median member return against BTC over 7 days.",
        "source": "theme_member_daily",
    },
    "theme.breadth_30d": {
        "fn": m_theme_breadth_30d, "unit": "percent", "asset_types": THEME,
        "description": "Share of members up more than 10 percent against BTC over 30 days (a stock theme: 5 percent against SPY). Low means only the leader moves.",
        "source": "theme_member_daily",
    },
    "theme.mcap_share_change_30d": {
        "fn": m_theme_mcap_share_change, "unit": "percent", "asset_types": THEME, "markets": ("crypto",),
        "description": "Change over 30 days in the theme categories' share of total crypto market cap.",
        "source": "category_snapshots and market_daily (CoinGecko /coins/categories and /global)",
    },
    "theme.volume_ratio_7v30": {
        "fn": m_theme_volume_ratio, "unit": "ratio", "asset_types": THEME,
        "description": "Member trading volume, 7 day average over 30 day average (a stock theme: dollar volume, 5 over 21 trading days). Below 1 means attention is fading.",
        "source": "theme_member_daily",
    },
    "theme.leader_rel_btc_30d": {
        "fn": m_theme_leader_rel_btc, "unit": "percent", "asset_types": THEME, "markets": ("crypto",),
        "description": "One member's return against BTC over 30 days. Params: coin (a CoinGecko id), default the leader.",
        "source": "theme_member_daily",
    },
    "theme.leader_drawdown_pct": {
        "fn": m_theme_leader_drawdown, "unit": "percent", "asset_types": THEME,
        "description": "How far one member sits below its high since the theme was adopted. Params: coin (a stock theme: a ticker), default the leader.",
        "source": "theme_member_daily",
    },
    "theme.corr_30d": {
        "fn": m_theme_corr_30d, "unit": "ratio", "asset_types": THEME,
        "description": "Correlation of two members' daily returns against the benchmark over a month (BTC, 30 days; a stock theme: SPY, 21 trading days). Params: a, b; default the leader and the first catch-up.",
        "source": "theme_member_daily",
    },
    "theme.tvl_change_30d": {
        "fn": m_theme_tvl_change, "unit": "percent", "asset_types": THEME, "markets": ("crypto",),
        "description": "DefiLlama TVL of one protocol category over 30 days. Params: category.",
        "source": "tvl_category_daily (DefiLlama /protocols, summed by category daily)",
    },
    "theme.basket_rel_spy_30d": {
        "fn": _basket(30, "stocks"), "unit": "percent", "asset_types": THEME, "markets": ("stocks",),
        "description": "Equal weighted median member return against SPY over 30 days. Negative means the basket lags the market.",
        "source": "theme_member_daily (Yahoo daily closes kept by the theme scan)",
    },
    "theme.basket_rel_spy_7d": {
        "fn": _basket(7, "stocks"), "unit": "percent", "asset_types": THEME, "markets": ("stocks",),
        "description": "Equal weighted median member return against SPY over 7 days.",
        "source": "theme_member_daily",
    },
    "theme.leader_rel_spy_30d": {
        "fn": _leader_rel("stocks"), "unit": "percent", "asset_types": THEME, "markets": ("stocks",),
        "description": "One member's return against SPY over 30 days. Params: ticker, default the leader.",
        "source": "theme_member_daily",
    },
    "theme.etf_rel_spy_30d": {
        "fn": m_theme_etf_rel_spy, "unit": "percent", "asset_types": THEME, "markets": ("stocks",),
        "description": "The theme's sector or thematic ETF against SPY over 30 days. Negative means the yardstick itself lags the market.",
        "source": "theme_member_daily (Yahoo daily closes of the ETF and SPY)",
    },
    "theme.news_velocity_7v28": {
        "fn": m_theme_news_velocity, "unit": "ratio", "asset_types": THEME,
        "description": "Articles a day on the theme's search terms, 7 day over 28 day average. Below 0.7 means attention has left.",
        "source": "theme_news_daily (GDELT DOC timeline)",
    },
}


def evaluate_metric(name: str, ticker: str, params: Optional[dict] = None,
                    ctx: Optional[dict] = None) -> dict:
    """Run one metric and return a uniform result record.

    Never raises. An unknown metric name is an error rather than an exception,
    because at freeze time we want to reject the predicate and say why.
    """
    started = _iso()
    entry = METRIC_REGISTRY.get(name)
    if entry is None:
        return {"metric": name, "value": None, "unit": None, "source": None,
                "as_of": started, "ok": False,
                "error": f"'{name}' is not in the metric registry"}

    ctx = ctx or build_ctx(None, ticker)
    params = params or {}
    asset_type = ctx.get("asset_type")
    if asset_type and asset_type not in entry["asset_types"]:
        return {"metric": name, "value": None, "unit": entry["unit"], "source": entry["source"],
                "as_of": started, "ok": False,
                "error": (f"'{name}' applies to {', '.join(entry['asset_types'])}, "
                          f"and {ticker} is {asset_type}")}

    if _yf_fundamental(entry) and not yfinance_enabled():
        return {"metric": name, "value": None, "unit": entry["unit"], "source": entry["source"],
                "as_of": started, "ok": False, "error": YFINANCE_REASON}
    if entry.get("retired"):
        return {"metric": name, "value": None, "unit": entry["unit"], "source": entry["source"],
                "as_of": started, "ok": False, "error": "retired: " + entry["retired"]}
    try:
        value, note = entry["fn"](ticker, params, ctx)
    except Exception as exc:  # a metric must never take the pack down with it
        log.exception("metric %s blew up for %s", name, ticker)
        return {"metric": name, "value": None, "unit": entry["unit"], "source": entry["source"],
                "as_of": started, "ok": False,
                "error": f"metric raised {type(exc).__name__}: {exc}"}

    if value is None:
        return {"metric": name, "value": None, "unit": entry["unit"], "source": entry["source"],
                "as_of": started, "ok": False, "error": note}
    return {"metric": name, "value": float(value), "unit": entry["unit"], "source": note,
            "as_of": started, "ok": True, "error": None}


def _legal(entry: dict, asset_type: str, market: Optional[str]) -> bool:
    """A metric legal for an asset type and, for a theme, its market."""
    if asset_type not in entry["asset_types"]:
        return False
    return not market or market in entry.get("markets", (market,))


def registry_for_prompt(asset_type: str, market: Optional[str] = None,
                        unavailable: Optional[Iterable[str]] = None) -> str:
    """A compact listing of the metrics this asset may legally reference.

    This goes verbatim into the compile prompt. Naming anything outside it is a
    hard failure at freeze time, so the list has to be readable and complete.
    A theme's market (crypto or stocks) narrows it to the metrics measured
    against its benchmark. `unavailable` names the metrics the fact pack could
    not read today (a stock's yfinance fundamentals while MANDATE_RESEARCH_FACTS_YFINANCE
    is off): they are legal but the freeze rejects them, so they are left out
    of the usable list and named apart, or the model picks them twice and the
    build fails (ONDS, 13 Oct 2026).
    """
    asset_type = (asset_type or "").lower()
    gone = set(unavailable or ())
    lines = [
        f"METRIC REGISTRY for asset type '{asset_type}'.",
        "A hard predicate may reference these metric names and no others.",
        "Format: name [unit] description",
        "",
    ]
    legal = [(n, e) for n, e in METRIC_REGISTRY.items() if _legal(e, asset_type, market) and not e.get("retired")]
    usable = [(n, e) for n, e in legal if n not in gone]
    for name, entry in sorted(usable):
        lines.append(f"  {name} [{entry['unit']}] {entry['description']}")
    excluded = sorted(n for n, e in METRIC_REGISTRY.items() if not _legal(e, asset_type, market) and not e.get("retired"))
    lines.append("")
    lines.append(f"{len(usable)} metrics are usable here.")
    unread = sorted(n for n, _ in legal if n in gone)
    if unread:
        lines.append("Unavailable today, so a predicate on any of these is rejected: " + ", ".join(unread))
    if excluded:
        lines.append("Not available for this asset type: " + ", ".join(excluded))
    return "\n".join(lines)


def metrics_for_asset(asset_type: str, market: Optional[str] = None) -> list[str]:
    """The metrics a thesis may choose for this asset: legal and not retired."""
    asset_type = (asset_type or "").lower()
    return sorted(n for n, e in METRIC_REGISTRY.items() if _legal(e, asset_type, market) and not e.get("retired"))


def retired_reason(name: str) -> Optional[str]:
    """Why a metric is retired, or None for a live one."""
    entry = METRIC_REGISTRY.get(name) or {}
    return entry.get("retired") or None


# ---------------------------------------------------------------------------
# The fact pack
# ---------------------------------------------------------------------------



def source_unavailable(name: str, asset_type: str, market: Optional[str] = None) -> Optional[str]:
    """Why a metric can have no reading for this kind of asset in this
    deployment, or None: it is not in the registry, it does not apply to the
    asset type, or its only source is switched off here (yfinance
    fundamentals without MANDATE_RESEARCH_FACTS_YFINANCE). Decided from the registry
    alone, before any reading, so a thesis build can refuse a condition the
    monitor could never check, whatever today's readings say."""
    entry = METRIC_REGISTRY.get(name)
    if entry is None:
        return f"{name!r} is not in the metric registry"
    asset_type = (asset_type or "").lower()
    if asset_type and not _legal(entry, asset_type, market):
        return f"it applies to {', '.join(entry['asset_types'])}, not a {asset_type}"
    if _yf_fundamental(entry) and not yfinance_enabled():
        return YFINANCE_REASON
    if entry.get("retired"):
        return "it is retired: " + entry["retired"]
    return None


def _yf_fundamental(entry: dict) -> bool:
    """A metric whose only source is a yfinance fundamentals block."""
    s = str(entry.get("source") or "").lower().strip()
    return s == "yfinance" or any(k in s for k in ("yfinance info", "yfinance .info", "revenue_estimate", "yfinance calendar"))


# The package is one module split by concern; its private helpers are shared
# between the parts, so every name is exported to the sibling modules.
__all__ = [n for n in dir() if not n.startswith("__")]
