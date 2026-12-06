"""The metric registry: the closed set of metrics a thesis condition may name,
each a pure fetch plus arithmetic that never raises and never invents a
value. Every metric obeys the same contract:
    fn(ticker, params, ctx) -> (value | None, source_or_reason)

Crypto only. The spot price, dominance, the 90 day change and the 7
against 30 day volume pace come from CoinGecko's coin record, its daily
chart and /global. Social activity from Mandate's own daily Telegram and Discord readings
(usable in a condition once 5 days are stored; CoinGecko's community data
is empty for these coins, so its Telegram count is retired) and, for a
Solana token, its onchain holders, top 10 share, pool money and pool trading. The developer
metrics read GitHub through the repository CoinGecko lists. There are no news
sentiment metrics: their only free source is a model call, and the fact
pack makes none.
"""
from .cache import *  # noqa: F401,F403
from .sources import *  # noqa: F401,F403
from .series import rsi as _wilder_rsi
from typing import Iterable, Optional


def _crypto_series(ctx: dict) -> tuple[Optional[list[tuple[int, float]]], Optional[list[tuple[int, float]]], Optional[str]]:
    """Daily (timestamp_ms, price) and (timestamp_ms, volume) from CoinGecko's
    365 day chart. Which one answered is left in ctx["_series_src"]."""
    coin_id = ctx.get("coingecko_id")
    chart, _, err = coingecko_chart(coin_id) if coin_id else (None, None, "no coingecko_id on this asset")
    prices = [(int(p[0]), float(p[1])) for p in (chart or {}).get("prices", []) if len(p) == 2 and p[1] is not None]
    if chart is not None and prices:
        volumes = [(int(v[0]), float(v[1])) for v in chart.get("total_volumes", []) if len(v) == 2 and v[1] is not None]
        ctx["_series_src"] = f"CoinGecko 365 day series for {coin_id}"
        return prices, volumes, None
    return None, None, err or "CoinGecko returned an empty price series"


def _closes(ctx: dict) -> tuple[Optional[list[float]], Optional[str], Optional[str]]:
    """Daily closes, plus the source that produced them."""
    prices, _, err = _crypto_series(ctx)
    if prices is None:
        return None, None, err
    return [p[1] for p in prices], "https://api.coingecko.com/api/v3/coins/{id}/market_chart", None


def _rsi(closes: list[float], length: int = 14) -> Optional[float]:
    """RSI(14), Wilder's (series.rsi)."""
    try:
        return _num(_wilder_rsi(closes, length))
    except Exception as exc:
        log.warning("RSI computation failed: %r", exc)
        return None


def _no(reason: str) -> tuple[None, str]:
    return None, reason


def _need_crypto(ctx: dict) -> Optional[str]:
    if ctx.get("asset_type") != "crypto":
        return f"metric is crypto only, {ctx['ticker']} is {ctx.get('asset_type')}"
    if not ctx.get("coingecko_id"):
        return f"{ctx['ticker']} has no coingecko_id"
    return None


# --- price ------------------------------------------------------------------

def m_price_spot(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    """The latest price in USD, from CoinGecko's coin record."""
    coin, problem = _cg_market(ctx)
    if coin is None:
        return _no(problem or "no market data")
    val = _num(((coin.get("market_data") or {}).get("current_price") or {}).get("usd"))
    if val is None:
        return _no(f"CoinGecko carries no current_price for {ticker}")
    return val, f"https://www.coingecko.com/en/coins/{ctx.get('coingecko_id')} (current_price.usd)"


def m_price_pct_from_ath(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    coin, problem = _cg_market(ctx)
    if coin is None:
        return _no(problem or "CoinGecko unavailable")
    val = _num(((coin.get("market_data") or {}).get("ath_change_percentage") or {}).get("usd"))
    if val is None:
        return _no("CoinGecko carried no ath_change_percentage for this coin")
    return val, f"https://www.coingecko.com/en/coins/{ctx.get('coingecko_id')} (ath_change_percentage.usd)"


def m_price_pct_from_52w_low(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    prices, _, err = _crypto_series(ctx)
    if prices is None:
        return _no(err or "no price series")
    low = min(p[1] for p in prices)
    spot = prices[-1][1]
    src = ctx.get("_series_src") or f"CoinGecko 365 day series for {ctx.get('coingecko_id')}"
    if not low:
        return _no("52 week low read as zero")
    return (spot - low) / low * 100.0, src


def m_price_change_90d(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    """Percent change over 90 days from CoinGecko's daily chart."""
    problem = _need_crypto(ctx)
    if problem:
        return _no(problem)
    chart, _, err = coingecko_chart(ctx["coingecko_id"])
    prices = [(int(p[0]), float(p[1])) for p in (chart or {}).get("prices", []) if len(p) == 2 and p[1]]
    if len(prices) >= 91:
        then_ms = prices[-1][0] - 90 * 86400 * 1000
        before = [p for p in prices if p[0] <= then_ms]
        if before and before[-1][1]:
            return ((prices[-1][1] / before[-1][1]) - 1.0) * 100.0, (
                f"CoinGecko 365 day market_chart for {ctx['coingecko_id']}, latest against 90 days before")
    return _no(err or f"CoinGecko holds {len(prices)} daily prices, fewer than 91")


# --- technicals -------------------------------------------------------------

def m_tech_rsi_14(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    closes, src, err = _closes(ctx)
    if closes is None:
        return _no(err or "no closing price series")
    val = _rsi(closes, int(params.get("length", 14)))
    if val is None:
        return _no(f"RSI needs at least 16 closes, got {len(closes)}")
    return val, f"RSI(14) computed from {src}"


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


def m_regime_fear_greed(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    data, _, err = fear_greed()
    if data is None:
        return _no(err or "alternative.me unavailable")
    val = _num(data.get("value"))
    if val is None:
        return _no("alternative.me returned no index value")
    return val, f"https://api.alternative.me/fng/ ({data.get('value_classification')})"


def m_flow_volume_vs_20d(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    """Latest session volume as a multiple of the trailing 20 day average."""
    if ctx.get("asset_type") == "crypto":
        prices, volumes, err = _crypto_series(ctx)
        if not volumes:
            return _no(err or "CoinGecko returned no volume series")
        vols = [v[1] for v in volumes]
        src = ctx.get("_series_src") or ""
        src = f"CoinGecko 365 day total_volumes for {ctx['coingecko_id']}" if src.startswith("CoinGecko") else src
    else:
        return _no(f"volume is not published for {ctx.get('asset_type')} positions")
    vols = [v for v in vols if v and v > 0]
    if len(vols) < 21:
        return _no(f"needs 21 volume readings, got {len(vols)}")
    avg = sum(vols[-21:-1]) / 20.0
    if not avg:
        return _no("the 20 day average volume read as zero")
    return vols[-1] / avg, f"{src}, latest {vols[-1]:,.0f} against a 20 day average of {avg:,.0f}"




def m_supply_circulating_pct(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    """Circulating over total supply, from CoinGecko."""
    coin, problem = _cg_market(ctx)
    if coin is None:
        return _no(problem or "CoinGecko unavailable")
    md = coin.get("market_data") or {}
    circ = _num(md.get("circulating_supply"))
    total = _num(md.get("total_supply")) or _num(md.get("max_supply"))
    if circ and total:
        return circ / total * 100.0, f"CoinGecko coins/{ctx['coingecko_id']}, {circ:,.0f} of {total:,.0f}"
    return _no(f"CoinGecko carries circulating={circ} total={total} for {ticker}, cannot form a ratio")


def m_supply_unlock_overhang_pct(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    """Share of total supply not yet circulating, which is the unlock overhang."""
    val, src = m_supply_circulating_pct(ticker, params, ctx)
    if val is None:
        return _no(src)
    return 100.0 - val, src + " (supply still locked)"


def m_value_mcap_dominance(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    """Its share of total crypto market cap, in percent: CoinGecko's market
    cap over /global's total."""
    coin, problem = _cg_market(ctx)
    if coin is None:
        return _no(problem or "no market data")
    mc = _num(((coin.get("market_data") or {}).get("market_cap") or {}).get("usd"))
    g, _, err = coingecko_global()
    total = _num(((g or {}).get("total_market_cap") or {}).get("usd"))
    if not mc or not total:
        return _no(err or f"market_cap={mc} total={total}, cannot form a share")
    return mc / total * 100.0, f"CoinGecko coins/{ctx['coingecko_id']} market_cap.usd over /global total_market_cap.usd"


def m_flow_volume_7d_vs_30d(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    """The daily pace of the last 7 days' volume over the last 30 days'."""
    _, volumes, err = _crypto_series(ctx)
    vols = [v[1] for v in volumes or [] if v[1] and v[1] > 0]
    if len(vols) < 30:
        return _no(err or f"needs 30 daily volumes, got {len(vols)}")
    v7, v30 = sum(vols[-7:]) / 7.0, sum(vols[-30:]) / 30.0
    if not v30:
        return _no("the 30 day volume read as zero")
    return v7 / v30, f"CoinGecko 365 day total_volumes for {ctx['coingecko_id']}, 7 day average over 30 day average"


def m_regime_btc_dominance(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    g, _, err = coingecko_global()
    if g is None:
        return _no(err or "CoinGecko /global unavailable")
    val = _num((g.get("market_cap_percentage") or {}).get("btc"))
    if val is None:
        return _no("CoinGecko /global carried no BTC share")
    return val, "CoinGecko /global market_cap_percentage.btc"


# --- developer: GitHub, through the repository CoinGecko lists -------------

def _github_of(ctx: dict) -> tuple[Optional[str], str]:
    """owner/repo from CoinGecko's links.repos_url.github, or the reason."""
    coin, problem = _cg_market(ctx)
    if coin is None:
        return None, problem or "no CoinGecko record"
    found = github_repo(coin)
    if not found:
        return None, f"CoinGecko lists no GitHub repository for {ctx.get('coingecko_id')}"
    repo, err = github_main_repo(found)
    if not repo:
        return None, err or f"no GitHub repository for {found}"
    return repo, ""


def m_dev_commits_4w(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    """Commits to the default branch over 28 days, from GitHub through the
    repo CoinGecko lists; CoinGecko's commit_count_4_weeks when there is none."""
    if ctx.get("asset_type") != "crypto":
        return _no(f"metric is crypto only, {ctx['ticker']} is {ctx.get('asset_type')}")
    repo, why = _github_of(ctx)
    if repo:
        n, capped, err = github_commits_since(repo, 28)
        if n is not None:
            more = f", at least ({GITHUB_COMMIT_PAGES * 100} read)" if capped else ""
            return float(n), f"https://github.com/{repo} default branch commits in 28 days{more} (repo from CoinGecko links)"
        why = f"GitHub: {err}"
    val, src = _cg_field("developer_data", "commit_count_4_weeks", "commits in the last 4 weeks")(ticker, params, ctx)
    if val is None:
        return _no(f"{why}; {src}")
    return val, src


def m_dev_prs_merged_30d(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    """Pull requests merged in the last 30 days, by GitHub search on the repo
    CoinGecko lists. Without it, the difference of local daily snapshots of
    CoinGecko's cumulative counter, which needs a month of history."""
    if ctx.get("asset_type") != "crypto":
        return _no(f"metric is crypto only, {ctx['ticker']} is {ctx.get('asset_type')}")
    repo, why = _github_of(ctx)
    if repo:
        since = (_now() - timedelta(days=30)).date().isoformat()
        n, err = github_search_count(f"repo:{repo} is:pr is:merged merged:>={since}", f"prs_{since}_{repo}")
        if n is not None:
            return float(n), f"https://github.com/{repo} pull requests merged since {since} (GitHub search; repo from CoinGecko links)"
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
    search on the repo; CoinGecko's counters without one."""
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
                                                "(GitHub search; repo from CoinGecko links)")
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


# --- onchain: a Solana token's holders and pools ---------------------------

def _mint(ctx: dict) -> Optional[str]:
    return ctx.get("mint") or (ctx.get("asset_meta") or {}).get("mint")


# SOL is held as the chain's own coin; the mint below is only its wrapped
# form, whose holders are not SOL's holders.
WRAPPED_SOL = "So11111111111111111111111111111111111111112"
_SOL_HOLDERS = "SOL is the chain's own coin: the holders of its wrapped form are not its holders"


def m_onchain_holders(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    mint = _mint(ctx)
    if mint == WRAPPED_SOL:
        return _no(_SOL_HOLDERS)
    info, _, err = onchain_token_info(mint or "")
    if info is None:
        return _no(err or "no onchain record")
    val = _num((info.get("holders") or {}).get("count"))
    if val is None:
        return _no(f"CoinGecko carries no holder count for {mint}")
    return val, f"CoinGecko onchain tokens/{mint}/info (holders.count)"


def m_onchain_top10_pct(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    mint = _mint(ctx)
    if mint == WRAPPED_SOL:
        return _no(_SOL_HOLDERS)
    info, _, err = onchain_token_info(mint or "")
    if info is None:
        return _no(err or "no onchain record")
    val = _num(((info.get("holders") or {}).get("distribution_percentage") or {}).get("top_10"))
    if val is None:
        return _no(f"CoinGecko carries no top 10 share for {mint}")
    return val, f"CoinGecko onchain tokens/{mint}/info (holders.distribution_percentage.top_10)"


def _pool_sum(ctx: dict, field) -> tuple[Optional[float], str]:
    mint = _mint(ctx)
    pools, _, err = onchain_pools(mint or "")
    if not pools:
        return _no(err or f"CoinGecko lists no pools for {mint}")
    vals = [_num(field((p or {}).get("attributes") or {})) for p in pools]
    vals = [v for v in vals if v is not None]
    if not vals:
        return _no(f"CoinGecko's pools for {mint} carry no reading")
    return sum(vals), f"CoinGecko onchain tokens/{mint}/pools, summed over its {len(vals)} largest pools"


def m_onchain_pool_liquidity(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    return _pool_sum(ctx, lambda a: a.get("reserve_in_usd"))


def m_onchain_volume_24h(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
    return _pool_sum(ctx, lambda a: (a.get("volume_usd") or {}).get("h24"))



# --- social: Mandate's own daily readings (the core's social_reading) -------

SOCIAL_MIN_DAYS = 5


def _social(source: str, field, label: str):
    def fn(ticker: str, params: dict, ctx: dict) -> tuple[Optional[float], str]:
        why = _need_crypto(ctx)
        if why:
            return _no(why)
        rows, _, err = social_readings(ctx["coingecko_id"])
        if rows is None:
            return _no(err or "the stored social readings could not be read")
        good = [r for r in rows if r.get("source") == source and not r.get("error")]
        days = len({r.get("day") for r in good})
        if days < SOCIAL_MIN_DAYS:
            mine = [r for r in rows if r.get("source") == source]
            if mine and mine[0].get("error") and not good:
                return _no(f"no {source} reading: {mine[0]['error']}")
            return _no(f"only {days} day(s) of Mandate's own {source} readings; a condition needs {SOCIAL_MIN_DAYS}")
        val = _num(field(good[0]))
        if val is None:
            return _no(f"the newest {source} reading carries no {label}")
        return val, f"{good[0].get('url') or source} ({label}, Mandate's daily reading of {str(good[0].get('day'))[:10]})"
    return fn


def _online_pct(r: dict) -> Optional[float]:
    m, o = _num(r.get("members")), _num(r.get("online"))
    return o / m * 100.0 if (m and o is not None) else None


CRYPTO = ("crypto",)

REDDIT_RETIRED = "CoinGecko reports no Reddit numbers for the tracked coins, so it never reads"

METRIC_REGISTRY: dict[str, dict] = {
    # price
    "price.spot": {
        "fn": m_price_spot, "unit": "usd", "asset_types": CRYPTO,
        "description": "Latest price in USD.", "source": "CoinGecko",
    },
    "price.pct_from_ath": {
        "fn": m_price_pct_from_ath, "unit": "percent", "asset_types": CRYPTO,
        "description": "Price against the all time high. Always negative or zero.",
        "source": "CoinGecko ath_change_percentage",
    },
    "price.pct_from_52w_low": {
        "fn": m_price_pct_from_52w_low, "unit": "percent", "asset_types": CRYPTO,
        "description": "How far price sits above its 52 week low.", "source": "CoinGecko 365 day series",
    },
    "price.change_90d": {
        "fn": m_price_change_90d, "unit": "percent", "asset_types": CRYPTO,
        "description": "Price change over 90 days, in percent.", "source": "CoinGecko market_chart",
    },
    # technicals
    "tech.rsi_14": {
        "fn": m_tech_rsi_14, "unit": "index", "asset_types": CRYPTO,
        "description": "Daily RSI(14). Below 30 is oversold, above 70 is overbought.",
        "source": "CoinGecko daily closes",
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
        "fn": m_value_mcap_to_fees, "unit": "multiple", "asset_types": CRYPTO,
        "description": "Market cap divided by trailing year fees. The crypto equivalent of a price to earnings multiple, and the check on whether a target is paid for by anything the chain earns.",
        "source": "DefiLlama and CoinGecko",
    },
    # valuation anchors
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
    "value.mcap_dominance": {
        "fn": m_value_mcap_dominance, "unit": "percent", "asset_types": CRYPTO,
        "description": "Its share of total crypto market cap, in percent.", "source": "CoinGecko coins and /global",
    },
    # supply
    "supply.circulating_pct": {
        "fn": m_supply_circulating_pct, "unit": "percent", "asset_types": CRYPTO,
        "description": "Circulating supply as a share of total supply.", "source": "CoinGecko",
    },
    "supply.unlock_overhang_pct": {
        "fn": m_supply_unlock_overhang_pct, "unit": "percent", "asset_types": CRYPTO,
        "description": "Share of total supply not yet circulating, the unlock overhang.", "source": "CoinGecko",
    },
    # community: CoinGecko community_data. Reddit is retired: CoinGecko
    # reports none for the tracked coins, so these never read. They stay so
    # an old condition still shows its label; the compiler may not choose them.
    "community.telegram_users": {
        "fn": _cg_field("community_data", "telegram_channel_user_count", "Telegram channel members"),
        "unit": "count", "asset_types": CRYPTO,
        "description": "Members of the project's Telegram channel. Retired.", "source": "CoinGecko community_data",
        "retired": "CoinGecko reports no Telegram numbers for these coins; social.telegram_subscribers reads the channel",
    },
    # social: Mandate's own daily readings of the public channel and server
    "social.telegram_subscribers": {
        "fn": _social("telegram", lambda r: r.get("subscribers"), "subscribers"), "unit": "count", "asset_types": CRYPTO,
        "description": "Subscribers of the project's public Telegram channel, read once a day.",
        "source": "t.me public preview, Mandate's daily reading",
    },
    "social.telegram_posts_7d": {
        "fn": _social("telegram", lambda r: r.get("posts_7d"), "posts in 7 days"), "unit": "count", "asset_types": CRYPTO,
        "description": "Posts on the project's public Telegram channel in the last 7 days.",
        "source": "t.me public preview, Mandate's daily reading",
    },
    "social.telegram_median_views": {
        "fn": _social("telegram", lambda r: r.get("median_views"), "median views a post"), "unit": "count",
        "asset_types": CRYPTO, "description": "Median views a post on the project's public Telegram channel.",
        "source": "t.me public preview, Mandate's daily reading",
    },
    "social.discord_members": {
        "fn": _social("discord", lambda r: r.get("members"), "members"), "unit": "count", "asset_types": CRYPTO,
        "description": "Members of the project's Discord server, from its public invite.",
        "source": "Discord invite counts, Mandate's daily reading",
    },
    "social.discord_online_pct": {
        "fn": _social("discord", _online_pct, "share of members online"), "unit": "percent", "asset_types": CRYPTO,
        "description": "Share of the Discord server's members online when read, in percent.",
        "source": "Discord invite counts, Mandate's daily reading",
    },
    "social.reddit_subscribers": {
        "fn": _cg_field("community_data", "reddit_subscribers", "subreddit size"),
        "unit": "count", "asset_types": CRYPTO,
        "description": "Subreddit subscriber count. Retired.", "source": "CoinGecko community_data", "retired": REDDIT_RETIRED,
    },
    "social.reddit_active_48h": {
        "fn": _cg_field("community_data", "reddit_accounts_active_48h", "active accounts"),
        "unit": "count", "asset_types": CRYPTO,
        "description": "Reddit accounts active over 48 hours. Retired.", "source": "CoinGecko community_data", "retired": REDDIT_RETIRED,
    },
    "social.reddit_active_change_30d": {
        "fn": m_social_reddit_active_change_30d, "unit": "count", "asset_types": CRYPTO,
        "description": "Change in active Reddit accounts over 30 days. Retired.",
        "source": "local daily snapshots of CoinGecko community_data", "retired": REDDIT_RETIRED,
    },
    # developer
    "dev.prs_merged_30d": {
        "fn": m_dev_prs_merged_30d, "unit": "count", "asset_types": CRYPTO,
        "description": "Pull requests merged in 30 days on the project's GitHub repository (the one CoinGecko lists), counted by GitHub search.",
        "source": "GitHub (repo from CoinGecko links), else CoinGecko developer_data",
    },
    "dev.commits_4w": {
        "fn": m_dev_commits_4w, "unit": "count", "asset_types": CRYPTO,
        "description": "Commits to the default branch of the project's GitHub repository in the last 4 weeks.",
        "source": "GitHub (repo from CoinGecko links), else CoinGecko developer_data",
    },
    "dev.issue_close_ratio": {
        "fn": m_dev_issue_close_ratio, "unit": "ratio", "asset_types": CRYPTO,
        "description": "Closed issues over all issues on the GitHub repository, cumulative. A falling ratio means the backlog is growing.",
        "source": "GitHub search (repo from CoinGecko links), else CoinGecko developer_data",
    },
    # onchain, Solana tokens
    "onchain.holders": {
        "fn": m_onchain_holders, "unit": "count", "asset_types": CRYPTO,
        "description": "Wallets holding the token on Solana.", "source": "CoinGecko onchain token info",
    },
    "onchain.top10_pct": {
        "fn": m_onchain_top10_pct, "unit": "percent", "asset_types": CRYPTO,
        "description": "Share of supply held by the 10 largest wallets, in percent. Rising means it is concentrating.",
        "source": "CoinGecko onchain token info",
    },
    "onchain.pool_liquidity_usd": {
        "fn": m_onchain_pool_liquidity, "unit": "usd", "asset_types": CRYPTO,
        "description": "Money in the token's largest Solana pools, in USD: how much can be sold without moving the price far.",
        "source": "CoinGecko onchain pools",
    },
    "onchain.volume_24h": {
        "fn": m_onchain_volume_24h, "unit": "usd", "asset_types": CRYPTO,
        "description": "Trading in the token's largest Solana pools over 24 hours, in USD.", "source": "CoinGecko onchain pools",
    },
    # flow
    "flow.volume_vs_20d": {
        "fn": m_flow_volume_vs_20d, "unit": "multiple", "asset_types": CRYPTO,
        "description": "Latest volume over the trailing 20 day average. Above 2 is a spike.",
        "source": "CoinGecko total_volumes",
    },
    "flow.volume_7d_vs_30d": {
        "fn": m_flow_volume_7d_vs_30d, "unit": "ratio", "asset_types": CRYPTO,
        "description": "Seven day volume a day over its 30 day pace. Above 1 means trading is picking up.",
        "source": "CoinGecko total_volumes",
    },
    # regime
    "regime.fear_greed": {
        "fn": m_regime_fear_greed, "unit": "index", "asset_types": CRYPTO,
        "description": "Crypto Fear and Greed index, 0 to 100. Below 25 is extreme fear.",
        "source": "https://api.alternative.me/fng/",
    },
    "regime.btc_dominance": {
        "fn": m_regime_btc_dominance, "unit": "percent", "asset_types": CRYPTO,
        "description": "Bitcoin's share of total crypto market cap, in percent. Rising dominance usually means altcoins lag.",
        "source": "CoinGecko /global",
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
    not read today: they are legal but the freeze rejects them, so they are
    left out of the usable list and named apart, or the model picks them
    twice and the build fails.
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



def source_unavailable(name: str, asset_type: str, market: Optional[str] = None) -> Optional[str]:
    """Why a metric can have no reading for this kind of asset, or None: it
    is not in the registry, it does not apply to the asset type, or it is
    retired. Decided from the registry alone, before any reading."""
    entry = METRIC_REGISTRY.get(name)
    if entry is None:
        return f"{name!r} is not in the metric registry"
    asset_type = (asset_type or "").lower()
    if asset_type and not _legal(entry, asset_type, market):
        return f"it applies to {', '.join(entry['asset_types'])}, not a {asset_type}"
    if entry.get("retired"):
        return "it is retired: " + entry["retired"]
    return None


# The package is one module split by concern; its private helpers are shared
# between the parts, so every name is exported to the sibling modules.
__all__ = [n for n in dir() if not n.startswith("__")]
