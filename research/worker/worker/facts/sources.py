"""Source fetchers for the fact pack: yfinance stand ins, CoinGecko,
DefiLlama, alternative.me, Alpha Vantage, SEC EDGAR, the community counters.
yfinance history is replaced by Yahoo chart JSON (series.py); yfinance fundamentals sit behind
MANDATE_RESEARCH_FACTS_YFINANCE, see series.YFINANCE_REASON.
"""
from .cache import *  # noqa: F401,F403
from . import book as _book
from .series import YFINANCE_REASON, yahoo_history, yfinance_enabled

def resolve_asset(ticker: str) -> dict:
    """What kind of thing is this, and what identifiers does it carry."""
    ticker = (ticker or "").strip()
    meta: dict = {}
    try:
        meta = _book.current().get_asset(ticker) or {}
    except Exception as exc:
        log.warning("asset lookup failed for %s: %r", ticker, exc)
    if meta.get("ticker"):
        ticker = meta["ticker"]
    asset_type = (meta.get("asset_type") or "").lower() or "stock"
    return {
        "subject_id": meta.get("subject_id"),
        "kind": meta.get("kind"),
        "name": meta.get("name"),
        "ticker": ticker,
        "asset_type": asset_type,
        "coingecko_id": meta.get("coingecko_id") or None,
        "thesis_text": meta.get("thesis_text"),
        "invalidation_price": meta.get("invalidation_price"),
        "manual_invalidation": meta.get("manual_invalidation") or 0,
        "moon_target": meta.get("moon_target"),
        "exit_ladder": meta.get("exit_ladder"),
    }


def build_ctx(portfolio_id: Optional[int] = None, ticker: str = "",
              asset_type: Optional[str] = None) -> dict:
    """The context every metric receives: asset identity plus, when a portfolio
    is given, the position so cost basis relative metrics can be computed."""
    info = resolve_asset(ticker)
    ctx: dict = {
        "portfolio_id": portfolio_id,
        "ticker": info["ticker"],
        "asset_type": (asset_type or info["asset_type"]).lower(),
        "coingecko_id": info["coingecko_id"],
        "asset_meta": info,
        "subject_id": info.get("subject_id"),
        "position": None,
    }
    if portfolio_id is not None:
        try:
            psvc = _book.current()
            for row in psvc.holdings(portfolio_id):
                if row["ticker"] == ctx["ticker"]:
                    ctx["position"] = row
                    break
        except Exception as exc:
            log.warning("holdings lookup failed for %s: %r", ticker, exc)
    return ctx


# ---------------------------------------------------------------------------
# Source fetchers
# ---------------------------------------------------------------------------

def yf_info(ticker: str) -> dict:
    """yfinance .info, memoised for the process. Empty dict when it fails."""

    def produce() -> dict:
        if not yfinance_enabled():
            return {}
        try:
            import yfinance as yf

            return yf.Ticker(ticker).info or {}
        except Exception as exc:
            log.warning("yfinance info failed for %s: %r", ticker, exc)
            return {}

    return _memo(f"yf_info:{ticker}", TTL_YF_MEMO, produce)


def yf_history(ticker: str, period: str = "1y", interval: str = "1d"):
    """Daily or weekly bars from Yahoo chart JSON in place of yfinance
    history; the same Frame shape the metrics read (series.Frame)."""
    return yahoo_history(ticker, period=period, interval=interval, ttl=TTL_YF_MEMO)


def yf_calendar(ticker: str) -> Any:
    def produce():
        if not yfinance_enabled():
            return None
        try:
            import yfinance as yf

            return yf.Ticker(ticker).calendar
        except Exception as exc:
            log.warning("yfinance calendar failed for %s: %r", ticker, exc)
            return None

    return _memo(f"yf_cal:{ticker}", TTL_YF_MEMO, produce)


def _cg_request_headers() -> dict:
    """The CoinGecko key header for the configured plan (none without a key)."""
    from ..data import cg_headers
    return {"User-Agent": GENERIC_UA, **cg_headers()}


def _cg_take() -> Optional[str]:
    """One call from the CoinGecko day shared with the core, or the sentence
    that refuses it."""
    from ..data import cg_refusal
    return cg_refusal()


def coingecko_coin(coin_id: str) -> tuple[Optional[dict], Optional[str], Optional[str]]:
    """Full CoinGecko coin record: market data, community data, developer data."""
    if not coin_id:
        return None, None, "no coingecko_id on this asset"
    from ..data import cg_api
    url = (cg_api() + "/coins/" + urllib.parse.quote(coin_id) +
           "?localization=false&tickers=false&market_data=true"
           "&community_data=true&developer_data=true&sparkline=false")

    def check(payload: Any) -> Optional[str]:
        if not isinstance(payload, dict) or "market_data" not in payload:
            return f"CoinGecko returned no market_data for id '{coin_id}'"
        return None

    payload, as_of, err = cached_json("coingecko", coin_id, url, TTL_COINGECKO, headers=_cg_request_headers(),
                                      timeout=25, validator=check, before_fetch=_cg_take)
    if payload is not None:
        _snapshot_counters(coin_id, payload)
    return payload, as_of, err


def coingecko_chart(coin_id: str, days: int = 365) -> tuple[Optional[dict], Optional[str], Optional[str]]:
    """Daily price, market cap and volume series. The free tier caps days at
    365, so anything needing multi year history is not available for crypto."""
    if not coin_id:
        return None, None, "no coingecko_id on this asset"
    from ..data import cg_api
    url = (cg_api() + "/coins/" + urllib.parse.quote(coin_id) +
           f"/market_chart?vs_currency=usd&days={days}")

    def check(payload: Any) -> Optional[str]:
        if not isinstance(payload, dict) or not payload.get("prices"):
            return f"CoinGecko market_chart empty for id '{coin_id}'"
        return None

    return cached_json("coingecko_chart", f"{coin_id}_{days}", url, TTL_COINGECKO, headers=_cg_request_headers(),
                       timeout=30, validator=check, before_fetch=_cg_take)


def defillama_protocols() -> tuple[Optional[list], Optional[str], Optional[str]]:
    """The protocol table, cached for a day. Slugs must come from here, since
    /tvl/{wrong-slug} answers 'Protocol not found' rather than erroring."""

    def check(payload: Any) -> Optional[str]:
        if not isinstance(payload, list) or not payload:
            return "DefiLlama /protocols returned nothing usable"
        return None

    return cached_json("defillama", "protocols", "https://api.llama.fi/protocols",
                       TTL_DEFILLAMA_SLUGS, timeout=40, validator=check)


def defillama_chains() -> tuple[Optional[list], Optional[str], Optional[str]]:
    def check(payload: Any) -> Optional[str]:
        if not isinstance(payload, list) or not payload:
            return "DefiLlama /v2/chains returned nothing usable"
        return None

    return cached_json("defillama", "chains", "https://api.llama.fi/v2/chains",
                       TTL_DEFILLAMA, timeout=30, validator=check)


def resolve_llama_chain(name: str) -> tuple[Optional[str], Optional[float], Optional[str], Optional[str]]:
    """Match a chain name or token symbol against the DefiLlama chain table.

    Returns (canonical_name, tvl, as_of, error). Matching is done here rather
    than by guessing a slug, because a guessed slug fails silently.
    """
    chains, as_of, err = defillama_chains()
    if chains is None:
        return None, None, None, err
    want = (name or "").strip().lower()
    for row in chains:
        if str(row.get("name", "")).lower() == want:
            return row.get("name"), _num(row.get("tvl")), as_of, None
    for row in chains:
        if str(row.get("gecko_id", "")).lower() == want or str(row.get("tokenSymbol", "")).lower() == want:
            return row.get("name"), _num(row.get("tvl")), as_of, None
    return None, None, as_of, f"'{name}' is not a chain DefiLlama tracks"


def resolve_llama_protocol(name: str) -> tuple[Optional[str], Optional[float], Optional[str], Optional[str]]:
    """Match a protocol name, slug or symbol to a DefiLlama slug plus its TVL."""
    protos, as_of, err = defillama_protocols()
    if protos is None:
        return None, None, None, err
    want = (name or "").strip().lower()
    exact, loose = None, None
    for row in protos:
        slug = str(row.get("slug") or row.get("name", "")).lower().replace(" ", "-")
        if slug == want or str(row.get("name", "")).lower() == want:
            exact = row
            break
        if str(row.get("symbol", "")).lower() == want and loose is None:
            loose = row
    row = exact or loose
    if row is None:
        return None, None, as_of, f"'{name}' is not a protocol DefiLlama tracks"
    slug = str(row.get("slug") or row.get("name", "")).lower().replace(" ", "-")
    return slug, _num(row.get("tvl")), as_of, None


def defillama_chain_history(chain: str) -> tuple[Optional[list], Optional[str], Optional[str]]:
    url = "https://api.llama.fi/v2/historicalChainTvl/" + urllib.parse.quote(chain)

    def check(payload: Any) -> Optional[str]:
        if not isinstance(payload, list) or not payload:
            return f"DefiLlama has no TVL history for chain '{chain}'"
        return None

    return cached_json("defillama_hist", chain, url, TTL_DEFILLAMA, timeout=40, validator=check)


def fear_greed() -> tuple[Optional[dict], Optional[str], Optional[str]]:
    def check(payload: Any) -> Optional[str]:
        if not isinstance(payload, dict) or not payload.get("data"):
            return "alternative.me returned no fear and greed data"
        return None

    payload, as_of, err = cached_json("fear_greed", "latest",
                                      "https://api.alternative.me/fng/?limit=1",
                                      TTL_FEAR_GREED, timeout=20, validator=check)
    if payload is None:
        return None, as_of, err
    return (payload.get("data") or [{}])[0], as_of, None


def alpha_vantage_news(symbol: str) -> tuple[Optional[dict], Optional[str], Optional[str]]:
    """NEWS_SENTIMENT for one symbol, cached for 6 hours.

    The free tier is roughly 25 requests a day for the whole key, so the cache
    is the difference between this working and this being unusable. A response
    carrying only an 'Information' key means a rate limit or a symbol the
    endpoint does not cover, and is never written to the cache as if it were
    data.
    """
    key = _env("ALPHA_VANTAGE_KEY")
    if not key:
        return None, None, "ALPHA_VANTAGE_KEY is not set (secret file ALPHA_VANTAGE_KEY_FILE)"
    url = ("https://www.alphavantage.co/query?function=NEWS_SENTIMENT"
           f"&tickers={urllib.parse.quote(symbol)}&limit=50&apikey={key}")

    def check(payload: Any) -> Optional[str]:
        if not isinstance(payload, dict):
            return "Alpha Vantage returned an unexpected shape"
        if payload.get("feed"):
            return None
        note = payload.get("Information") or payload.get("Note") or payload.get("Error Message")
        if note:
            return f"Alpha Vantage: {str(note)[:180]}"
        return f"Alpha Vantage returned no articles for '{symbol}'"

    return cached_json("alpha_vantage", symbol, url, TTL_ALPHA_VANTAGE,
                       timeout=30, validator=check)


def sec_cik_map() -> tuple[Optional[dict], Optional[str], Optional[str]]:
    """Ticker to CIK, cached for a week. The file is about 10k rows."""

    def check(payload: Any) -> Optional[str]:
        if not isinstance(payload, dict) or not payload:
            return "SEC company_tickers.json returned nothing usable"
        return None

    payload, as_of, err = cached_json("sec", "company_tickers",
                                      "https://www.sec.gov/files/company_tickers.json",
                                      TTL_SEC_TICKERS, headers={"User-Agent": SEC_UA},
                                      timeout=40, validator=check)
    if payload is None:
        return None, as_of, err
    table = {}
    for row in payload.values():
        try:
            table[str(row["ticker"]).upper()] = int(row["cik_str"])
        except Exception:
            continue
    return table, as_of, None


def sec_submissions(ticker: str) -> tuple[Optional[dict], Optional[str], Optional[str]]:
    """The EDGAR submissions record for a ticker, resolved through the CIK map."""
    table, _, err = sec_cik_map()
    if table is None:
        return None, None, err
    cik = table.get(ticker.upper())
    if cik is None:
        return None, None, f"'{ticker}' has no CIK in the SEC company_tickers table"
    url = f"https://data.sec.gov/submissions/CIK{cik:010d}.json"

    def check(payload: Any) -> Optional[str]:
        if not isinstance(payload, dict) or "filings" not in payload:
            return f"SEC submissions for CIK {cik} carried no filings block"
        return None

    payload, as_of, err = cached_json("sec_submissions", f"CIK{cik:010d}", url,
                                      TTL_SEC_SUBMISSIONS, headers={"User-Agent": SEC_UA},
                                      timeout=40, validator=check)
    if payload is not None:
        payload = dict(payload)
        payload["_cik"] = cik
    return payload, as_of, err


def sec_recent_filings(ticker: str, days: int = 90) -> tuple[Optional[list], Optional[str], Optional[str]]:
    """Flatten the EDGAR recent filings block into rows filed within `days`."""
    subs, as_of, err = sec_submissions(ticker)
    if subs is None:
        return None, as_of, err
    recent = ((subs.get("filings") or {}).get("recent") or {})
    forms = recent.get("form") or []
    dates = recent.get("filingDate") or []
    accs = recent.get("accessionNumber") or []
    docs = recent.get("primaryDocument") or []
    items = recent.get("items") or []
    cutoff = _now().date() - timedelta(days=days)
    out = []
    for i, form in enumerate(forms):
        try:
            filed = date.fromisoformat(dates[i])
        except Exception:
            continue
        if filed < cutoff:
            continue
        out.append({
            "form": form,
            "filed": dates[i],
            "accession": accs[i] if i < len(accs) else None,
            "document": docs[i] if i < len(docs) else None,
            "items": items[i] if i < len(items) else None,
            "cik": subs.get("_cik"),
        })
    return out, as_of, None


def _form4_sale_shares(cik: int, accession: str, document: str) -> Optional[float]:
    """Shares sold on the open market in one Form 4, or None if unreadable.

    primaryDocument points at the XSL rendered HTML, which carries no
    transaction codes. Stripping the xslF345XNN/ prefix gives the raw XML.
    Transaction code S is an open market sale. F, the tax withholding code, is
    deliberately excluded, because withholding is not a decision to sell.
    Filings are immutable, so a parsed result is cached forever.
    """
    if not accession or not document:
        return None
    acc = accession.replace("-", "")
    cached, _ = cache_read("form4", acc, ttl=-1)
    if cached is not None:
        return _num(cached.get("sold_shares"))

    raw_doc = re.sub(r"^xsl[^/]*/", "", document)
    url = f"https://www.sec.gov/Archives/edgar/data/{cik}/{acc}/{raw_doc}"
    _NET_CALLS["form4"] = _NET_CALLS.get("form4", 0) + 1
    time.sleep(0.12)  # SEC asks for no more than 10 requests a second
    body, err = _http(url, timeout=20, headers={"User-Agent": SEC_UA})
    if body is None:
        log.warning("Form 4 fetch failed %s: %s", url, err)
        return None
    blocks = re.findall(r"<nonDerivativeTransaction>(.*?)</nonDerivativeTransaction>", body, re.S)
    sold = 0.0
    for block in blocks:
        code = re.search(r"<transactionCode>\s*(\w+)\s*</transactionCode>", block)
        if not code or code.group(1).upper() != "S":
            continue
        shares = re.search(r"<transactionShares>\s*<value>\s*([\d.]+)", block)
        if shares:
            sold += float(shares.group(1))
    cache_write("form4", acc, {"sold_shares": sold})
    return sold


# ---------------------------------------------------------------------------
# Counter history, for the metrics that need a 30 day delta
# ---------------------------------------------------------------------------
#
# CoinGecko reports cumulative developer counters and a point in time reddit
# activity number. Neither carries its own 30 day change, so we snapshot the
# counters once a day into data/cache/thesis/counters and difference them. Until
# a month of snapshots exists these metrics honestly return None with a reason,
# which is the correct answer rather than a guess.

_COUNTER_FIELDS = ("reddit_subscribers", "reddit_accounts_active_48h",
                   "pull_requests_merged", "total_issues", "closed_issues",
                   "commit_count_4_weeks", "stars", "forks")


def _snapshot_counters(coin_id: str, payload: dict) -> None:
    try:
        community = payload.get("community_data") or {}
        dev = payload.get("developer_data") or {}
        merged = {**community, **dev}
        row = {"date": _now().date().isoformat()}
        for field in _COUNTER_FIELDS:
            row[field] = _num(merged.get(field))
        path = COUNTER_DIR / f"{_safe_key(coin_id)}.json"
        history: list = []
        if path.exists():
            with path.open("r", encoding="utf-8") as fh:
                history = json.load(fh) or []
        if history and history[-1].get("date") == row["date"]:
            history[-1] = row
        else:
            history.append(row)
        history = history[-800:]
        path.parent.mkdir(parents=True, exist_ok=True)
        tmp = path.with_suffix(".tmp")
        with tmp.open("w", encoding="utf-8") as fh:
            json.dump(history, fh)
        tmp.replace(path)
    except Exception as exc:
        log.warning("counter snapshot failed for %s: %r", coin_id, exc)


def _counter_delta(coin_id: str, field: str, days: int = 30,
                   tolerance: int = 12) -> tuple[Optional[float], Optional[str]]:
    """Change in a snapshotted counter over `days`, or (None, reason)."""
    path = COUNTER_DIR / f"{_safe_key(coin_id)}.json"
    try:
        if not path.exists():
            return None, f"no counter history yet for {coin_id}, needs {days} days of daily snapshots"
        with path.open("r", encoding="utf-8") as fh:
            history = json.load(fh) or []
    except Exception as exc:
        return None, f"counter history unreadable: {exc}"
    rows = [r for r in history if _num(r.get(field)) is not None]
    if len(rows) < 2:
        return None, f"only {len(rows)} snapshot(s) of {field} for {coin_id}, needs {days} days of history"
    today = _now().date()
    target = today - timedelta(days=days)
    best, best_gap = None, None
    for row in rows[:-1]:
        try:
            when = date.fromisoformat(row["date"])
        except Exception:
            continue
        gap = abs((when - target).days)
        if best_gap is None or gap < best_gap:
            best, best_gap = row, gap
    if best is None or best_gap is None or best_gap > tolerance:
        span = (today - date.fromisoformat(rows[0]["date"])).days if rows else 0
        return None, (f"counter history for {coin_id} spans {span} days, "
                      f"needs a snapshot within {tolerance} days of {days} days ago")
    now_val = _num(rows[-1].get(field))
    then_val = _num(best.get(field))
    if now_val is None or then_val is None:
        return None, f"{field} missing from one of the snapshots"
    return now_val - then_val, None


# ---------------------------------------------------------------------------
# Price history, one shape for both asset classes
# ---------------------------------------------------------------------------





# --- GitHub (the dev metrics) ---------------------------------------------------
# The same reads as the repo_activity tool (worker/worker/data/tools.py):
# api.github.com, anonymously. The worker holds no GitHub credential (the
# core's github_api_token is mounted in the core only), so these share the
# anonymous limit of 60 calls an hour and 10 searches a minute; six hours of
# cache keeps a fact pack and the nightly monitor to a few calls a coin.
# The repo comes from CoinMarketCap's urls.source_code (cmc_asset_info).

GITHUB_API = "https://api.github.com"
TTL_GITHUB = 6 * 3600
GITHUB_HEADERS = {"User-Agent": GENERIC_UA, "Accept": "application/vnd.github+json"}
GITHUB_COMMIT_PAGES = 3


def _gh(path: str, key: str) -> tuple[Optional[Any], Optional[str], Optional[str]]:
    return cached_json("github", key, GITHUB_API + path, TTL_GITHUB, headers=GITHUB_HEADERS, timeout=20)


def github_main_repo(owner_or_repo: str) -> tuple[Optional[str], Optional[str]]:
    """owner/repo for a source_code link: the repo itself, or for a bare
    owner its most starred own repository among the ten pushed last."""
    if "/" in owner_or_repo:
        return owner_or_repo, None
    owner = owner_or_repo
    data, _, err = _gh(f"/users/{urllib.parse.quote(owner)}/repos?sort=pushed&per_page=10", f"repos_{owner}")
    if not isinstance(data, list) or not data:
        return None, err or f"GitHub lists no public repositories for {owner}"
    own = [r for r in data if isinstance(r, dict) and not r.get("fork") and not r.get("archived")]
    if not own:
        return None, f"{owner}'s recent GitHub repositories are all forks or archived"
    best = max(own, key=lambda r: r.get("stargazers_count") or 0)
    return best.get("full_name"), None


def github_commits_since(repo: str, days: int) -> tuple[Optional[int], bool, Optional[str]]:
    """Commits on the default branch in the last `days` days, (count, capped,
    error); capped means more than the pages read hold."""
    since = (_now() - timedelta(days=days)).strftime("%Y-%m-%dT00:00:00Z")
    total = 0
    for page in range(1, GITHUB_COMMIT_PAGES + 1):
        data, _, err = _gh(f"/repos/{repo}/commits?since={since}&per_page=100&page={page}",
                           f"commits{page}_{days}_{since[:10]}_{repo}")
        if not isinstance(data, list):
            return (total, False, None) if page > 1 else (None, False, err or f"GitHub returned no commit list for {repo}")
        total += len(data)
        if len(data) < 100:
            return total, False, None
    return total, True, None


def github_search_count(q: str, key: str) -> tuple[Optional[int], Optional[str]]:
    data, _, err = _gh("/search/issues?per_page=1&q=" + urllib.parse.quote(q), key)
    if not isinstance(data, dict) or data.get("total_count") is None:
        return None, err or "GitHub search returned no count"
    return int(data["total_count"]), None


# The package is one module split by concern; its private helpers are shared
# between the parts, so every name is exported to the sibling modules.
__all__ = [n for n in dir() if not n.startswith("__")]
