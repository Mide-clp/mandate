"""Source fetchers for the fact pack: CoinGecko (the coin, its chart, the
global market, search, and for a Solana token its onchain info and pools),
DefiLlama, alternative.me, the community counters, GitHub, and the core's
stored daily Telegram and Discord readings.

CoinGecko is read through the core (POST
/internal/thesis/coingecko), which counts each read on the notes' daily
ceiling and stores every answer, so a number can point at the answer it
came from (its sha256 rides along as the field's response_hash). The disk
cache keeps a read for an hour, so one pack and the monitor's reads that
day cost one call each. Social activity is never fetched here:
the core reads each watch-set coin's public Telegram channel and Discord
server once a day, and the pack reads those stored rows (social_readings).
"""
from .cache import *  # noqa: F401,F403
from . import book as _book

# sha256 of the stored CoinGecko answer behind each cached read, by
# namespace and key, so a pack field can name it.
_CG_HASH: dict[str, str] = {}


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
    return {
        "subject_id": meta.get("subject_id"),
        "kind": meta.get("kind"),
        "name": meta.get("name"),
        "ticker": ticker,
        "asset_type": (meta.get("asset_type") or "crypto").lower(),
        "coingecko_id": meta.get("coingecko_id") or None,
        "mint": meta.get("mint") or meta.get("subject_id"),
        "thesis_text": None,
        "invalidation_price": None,
        "manual_invalidation": 0,
    }


def build_ctx(portfolio_id=None, ticker: str = "", asset_type: Optional[str] = None) -> dict:
    """The context every metric receives: the coin's identity. Mandate holds
    nothing, so there is never a position."""
    info = resolve_asset(ticker)
    return {
        "portfolio_id": portfolio_id,
        "ticker": info["ticker"],
        "asset_type": (asset_type or info["asset_type"]).lower(),
        "coingecko_id": info["coingecko_id"],
        "mint": info.get("mint"),
        "asset_meta": info,
        "subject_id": info.get("subject_id"),
        "position": None,
    }


# ---------------------------------------------------------------------------
# CoinGecko, through the core
# ---------------------------------------------------------------------------

def cg_hash(namespace: str, key: str) -> Optional[str]:
    return _CG_HASH.get(f"{namespace}/{key}")


def _cg(namespace: str, key: str, path: str, query: Optional[dict], ttl: float,
        validator: Optional[Callable[[Any], Optional[str]]] = None) -> tuple[Optional[Any], Optional[str], Optional[str]]:
    """One CoinGecko read through the core and the disk cache. Returns
    (payload, as_of, error), as cached_json does."""
    cached, fetched_at = cache_read(namespace, key, ttl)
    if isinstance(cached, dict) and "body" in cached:
        if cached.get("hash"):
            _CG_HASH[f"{namespace}/{key}"] = cached["hash"]
        return cached["body"], fetched_at, None
    try:
        core = _book.current().core
    except Exception as exc:
        return None, None, f"CoinGecko cannot be read outside a job ({type(exc).__name__})"
    _NET_CALLS[namespace] = _NET_CALLS.get(namespace, 0) + 1
    try:
        got = core.coingecko(path, query)
    except Exception as exc:
        stale, stale_at = cache_read_stale(namespace, key)
        why = str(exc)
        if getattr(exc, "status", None) == 429:
            why = "CoinGecko's reads for today are used"
        if isinstance(stale, dict) and "body" in stale:
            return stale["body"], stale_at, f"{why} (served stale cache from {stale_at})"
        return None, None, why
    status, body = got.get("status"), got.get("body")
    if status and int(status) >= 400:
        return None, None, f"CoinGecko answered {status} for {path}"
    problem = validator(body) if validator else None
    if problem:
        return None, None, problem
    if got.get("hash"):
        _CG_HASH[f"{namespace}/{key}"] = got["hash"]
    at = cache_write(namespace, key, {"body": body, "hash": got.get("hash"), "url": got.get("url")})
    return body, got.get("fetched_at") or at, None


def coingecko_coin(coin_id: str) -> tuple[Optional[dict], Optional[str], Optional[str]]:
    """Full CoinGecko coin record: market data, community data, developer data."""
    if not coin_id:
        return None, None, "no coingecko_id on this asset"

    def check(payload: Any) -> Optional[str]:
        if not isinstance(payload, dict) or "market_data" not in payload:
            return f"CoinGecko returned no market_data for id '{coin_id}'"
        return None

    payload, as_of, err = _cg("coingecko", coin_id, "/api/v3/coins/" + urllib.parse.quote(coin_id),
                              {"localization": "false", "tickers": "false", "market_data": "true",
                               "community_data": "true", "developer_data": "true", "sparkline": "false"},
                              TTL_COINGECKO, check)
    if payload is not None:
        _snapshot_counters(coin_id, payload)
    return payload, as_of, err


SOCIAL_MEMO_SECONDS = 600


def social_readings(coin_id: str, days: int = 30) -> tuple[Optional[list], Optional[str], Optional[str]]:
    """The coin's stored Telegram and Discord readings from the core, newest
    first. Returns (rows, as_of, error); an empty list is no reading yet."""
    if not coin_id:
        return None, None, "no coingecko_id on this asset"
    try:
        rows = _memo(f"social/{coin_id}/{days}", SOCIAL_MEMO_SECONDS,
                     lambda: _book.current().core.social(coin_id, days))
    except Exception as exc:
        return None, None, f"the stored social readings could not be read: {type(exc).__name__}"
    return list(rows or []), _iso(), None


def coingecko_chart(coin_id: str, days: int = 365) -> tuple[Optional[dict], Optional[str], Optional[str]]:
    """Daily price, market cap and volume series over a year."""
    if not coin_id:
        return None, None, "no coingecko_id on this asset"

    def check(payload: Any) -> Optional[str]:
        if not isinstance(payload, dict) or not payload.get("prices"):
            return f"CoinGecko market_chart empty for id '{coin_id}'"
        return None

    return _cg("coingecko_chart", f"{coin_id}_{days}", f"/api/v3/coins/{urllib.parse.quote(coin_id)}/market_chart",
               {"vs_currency": "usd", "days": days, "interval": "daily"}, TTL_COINGECKO, check)


def coingecko_global() -> tuple[Optional[dict], Optional[str], Optional[str]]:
    """The whole market: total market cap and each large coin's share."""
    def check(payload: Any) -> Optional[str]:
        if not isinstance(payload, dict) or not isinstance(payload.get("data"), dict):
            return "CoinGecko /global returned no data"
        return None

    payload, as_of, err = _cg("coingecko_global", "latest", "/api/v3/global", None, TTL_COINGECKO, check)
    return ((payload or {}).get("data") if payload else None), as_of, err


def coingecko_search(query: str) -> tuple[Optional[list], Optional[str], Optional[str]]:
    payload, as_of, err = _cg("coingecko_search", query.upper(), "/api/v3/search", {"query": query}, 24 * 3600)
    return ((payload or {}).get("coins") if isinstance(payload, dict) else None), as_of, err


def onchain_token_info(mint: str) -> tuple[Optional[dict], Optional[str], Optional[str]]:
    """A Solana token's onchain record: holders and their spread."""
    if not mint:
        return None, None, "no Solana mint on this asset"

    def check(payload: Any) -> Optional[str]:
        if not isinstance(payload, dict) or not isinstance(payload.get("data"), dict):
            return f"CoinGecko has no onchain record for {mint}"
        return None

    payload, as_of, err = _cg("onchain_info", mint, f"/api/v3/onchain/networks/solana/tokens/{mint}/info", None,
                              TTL_COINGECKO, check)
    return (((payload or {}).get("data") or {}).get("attributes") if payload else None), as_of, err


def onchain_pools(mint: str) -> tuple[Optional[list], Optional[str], Optional[str]]:
    """A Solana token's pools, largest first: their money and their trading."""
    if not mint:
        return None, None, "no Solana mint on this asset"

    def check(payload: Any) -> Optional[str]:
        if not isinstance(payload, dict) or not isinstance(payload.get("data"), list):
            return f"CoinGecko lists no pools for {mint}"
        return None

    payload, as_of, err = _cg("onchain_pools", mint, f"/api/v3/onchain/networks/solana/tokens/{mint}/pools", None,
                              TTL_COINGECKO, check)
    return ((payload or {}).get("data") if payload else None), as_of, err


# ---------------------------------------------------------------------------
# DefiLlama, alternative.me
# ---------------------------------------------------------------------------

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
        if slug == want or str(row.get("name", "")).lower() == want or str(row.get("gecko_id") or "").lower() == want:
            exact = row
            break
        if str(row.get("symbol", "")).lower() == want and loose is None:
            loose = row
    row = exact or loose
    if row is None:
        return None, None, as_of, f"'{name}' is not a protocol DefiLlama tracks"
    # One project is often several rows (its lending, its exchange, ...)
    # under one parent: the project's figure is all of them, not the first.
    parent = row.get("parentProtocol")
    if parent:
        parts = [_num(r.get("tvl")) for r in protos if r.get("parentProtocol") == parent]
        parts = [v for v in parts if v is not None]
        if parts:
            return str(parent).split("#", 1)[-1], sum(parts), as_of, None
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


# ---------------------------------------------------------------------------
# The community counters: local daily snapshots of CoinGecko's cumulative
# community and developer counters, so a change over 30 days can be read.
# ---------------------------------------------------------------------------

_COUNTER_FIELDS = ("reddit_subscribers", "reddit_accounts_active_48h", "telegram_channel_user_count",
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


# --- GitHub (the dev metrics) ---------------------------------------------------
# api.github.com, anonymously: 60 calls an hour and 10 searches a minute;
# six hours of cache keeps a fact pack and the daily monitor to a few calls a
# coin. The repository is the one CoinGecko lists under links.repos_url.github.

GITHUB_API = "https://api.github.com"
TTL_GITHUB = 6 * 3600
GITHUB_HEADERS = {"User-Agent": GENERIC_UA, "Accept": "application/vnd.github+json"}
GITHUB_COMMIT_PAGES = 3
_GH = re.compile(r"github\.com/([A-Za-z0-9_.-]+)(?:/([A-Za-z0-9_.-]+))?")


def github_repo(coin: Optional[dict]) -> Optional[str]:
    """owner/repo (or a bare owner) from CoinGecko's links.repos_url.github."""
    for u in (((coin or {}).get("links") or {}).get("repos_url") or {}).get("github") or []:
        m = _GH.search(u or "")
        if m:
            owner, repo = m.group(1), (m.group(2) or "")
            repo = repo.removesuffix(".git")
            return f"{owner}/{repo}" if repo else owner
    return None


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
