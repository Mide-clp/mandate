"""The news corpus: Alpha Vantage, Google News RSS, crypto wire feeds and
SEC EDGAR, deduplicated on the normalised headline. Ported from the legacy
thesis_facts.py (lines 2985 to 3229); feeds are parsed with the standard
library instead of feedparser, and yfinance news sits behind its flag.
"""
from .cache import *  # noqa: F401,F403
from .sources import *  # noqa: F401,F403
from .registry import av_sentiment
from .rss import parse_feed as _stdlib_parse_feed

CRYPTO_FEEDS = [
    ("Cointelegraph", "https://cointelegraph.com/rss"),
    ("Decrypt", "https://decrypt.co/feed"),
    ("The Block", "https://www.theblock.co/rss.xml"),
]

_TITLE_NOISE = re.compile(r"[^a-z0-9 ]+")
_SOURCE_SUFFIX = re.compile(r"\s+-\s+[A-Za-z0-9 .'&]+$")


def _norm_title(title: str) -> str:
    """Normalise a headline for deduplication.

    Google News appends ' - Publisher' to every title, so that is stripped
    before comparison, otherwise the same story from the same wire counts twice.
    """
    text = (title or "").strip()
    text = _SOURCE_SUFFIX.sub("", text)
    text = _TITLE_NOISE.sub(" ", text.lower())
    return " ".join(text.split())


def _parse_feed(body: str) -> list:
    try:
        return _stdlib_parse_feed(body)
    except Exception as exc:
        log.warning("feed parse failed: %r", exc)
        return []


def _entry_time(entry: Any) -> Optional[str]:
    try:
        parsed = getattr(entry, "published_parsed", None) or getattr(entry, "updated_parsed", None)
        if parsed:
            return datetime(*parsed[:6], tzinfo=timezone.utc).isoformat()
    except Exception:
        pass
    return None


def _google_news(query: str, failures: list, sources_used: list) -> list:
    url = ("https://news.google.com/rss/search?q=" + urllib.parse.quote(query) +
           "&hl=en-US&gl=US&ceid=US:en")
    body, as_of, err = cached_text("google_news", query, url, TTL_RSS, timeout=25)
    if body is None:
        failures.append({"source": "Google News RSS", "error": err})
        return []
    entries = _parse_feed(body)
    sources_used.append(f"Google News RSS ({len(entries)} items for '{query}', as of {as_of})")
    out = []
    for entry in entries:
        out.append({
            "title": getattr(entry, "title", None),
            "url": getattr(entry, "link", None),
            "published": _entry_time(entry),
            "source": (getattr(entry, "source", {}) or {}).get("title") if hasattr(entry, "source") else None,
            "provider": "google_news",
            "summary": (getattr(entry, "summary", "") or "")[:600],
        })
    return out


def _yfinance_news(ticker: str, failures: list, sources_used: list) -> list:
    if not yfinance_enabled():
        return []
    try:
        import yfinance as yf

        items = _memo(f"yf_news:{ticker}", TTL_YF_MEMO, lambda: yf.Ticker(ticker).news or [])
    except Exception as exc:
        failures.append({"source": "yfinance news", "error": f"{type(exc).__name__}: {exc}"})
        return []
    out = []
    for item in items:
        content = item.get("content") or item
        url = None
        for key in ("canonicalUrl", "clickThroughUrl"):
            block = content.get(key)
            if isinstance(block, dict) and block.get("url"):
                url = block["url"]
                break
        out.append({
            "title": content.get("title"),
            "url": url,
            "published": content.get("pubDate") or content.get("displayTime"),
            "source": (content.get("provider") or {}).get("displayName") if isinstance(content.get("provider"), dict) else None,
            "provider": "yfinance",
            "summary": (content.get("summary") or content.get("description") or "")[:600],
        })
    sources_used.append(f"yfinance .news ({len(out)} items for {ticker})")
    return out


def _crypto_feeds(ticker: str, coin_name: Optional[str], failures: list, sources_used: list) -> list:
    """Crypto wire feeds, filtered to items naming the coin or its symbol.

    These feeds are general crypto news, so without the filter the corpus would
    be 87 articles about everything and nothing about the position.
    """
    needles = {ticker.lower()}
    if coin_name:
        needles.add(coin_name.lower())
    out = []
    for label, url in CRYPTO_FEEDS:
        body, as_of, err = cached_text("crypto_rss", label, url, TTL_RSS, timeout=25)
        if body is None:
            failures.append({"source": label, "error": err})
            continue
        entries = _parse_feed(body)
        kept = 0
        for entry in entries:
            title = getattr(entry, "title", "") or ""
            summary = getattr(entry, "summary", "") or ""
            haystack = f"{title} {summary}".lower()
            if not any(re.search(rf"\b{re.escape(n)}\b", haystack) for n in needles):
                continue
            kept += 1
            out.append({
                "title": title,
                "url": getattr(entry, "link", None),
                "published": _entry_time(entry),
                "source": label,
                "provider": "crypto_rss",
                "summary": summary[:600],
            })
        sources_used.append(f"{label} RSS ({kept} of {len(entries)} items mention {ticker}, as of {as_of})")
    return out


def _filings_block(ticker: str, failures: list, sources_used: list) -> dict:
    """8-K counts and Form 4 activity from EDGAR. Equities only."""
    rows, as_of, err = sec_recent_filings(ticker, days=90)
    if rows is None:
        failures.append({"source": "SEC EDGAR", "error": err})
        return {"available": False, "reason": err, "as_of": as_of}
    today = _now().date()

    def count(form_prefix: str, days: int) -> int:
        cutoff = today - timedelta(days=days)
        total = 0
        for row in rows:
            try:
                filed = date.fromisoformat(row["filed"])
            except Exception:
                continue
            if filed >= cutoff and str(row["form"]).upper().startswith(form_prefix):
                total += 1
        return total

    recent = [{"form": r["form"], "filed": r["filed"], "items": r["items"]}
              for r in sorted(rows, key=lambda r: r["filed"], reverse=True)[:30]]
    sources_used.append(f"SEC EDGAR submissions for {ticker} ({len(rows)} filings in 90 days, as of {as_of})")
    return {
        "available": True,
        "as_of": as_of,
        "source": "https://data.sec.gov/submissions/",
        "form_8k_7d": count("8-K", 7),
        "form_8k_30d": count("8-K", 30),
        "form_8k_90d": count("8-K", 90),
        "form_4_30d": count("4", 30),
        "form_4_90d": count("4", 90),
        "recent": recent,
    }


def build_corpus(ticker: str, asset_type: str) -> dict:
    """Assemble the news corpus for one asset.

    Everything here is free and logged, which is the point: the same corpus can
    be replayed later to audit why the thesis said what it said. Returns
    {articles, sentiment, filings, sources_used, failures}.
    """
    ticker = (ticker or "").strip()
    asset_type = (asset_type or "").lower()
    failures: list = []
    sources_used: list = []
    articles: list = []

    # 1. Alpha Vantage, the only source with numeric sentiment.
    sentiment: dict = {"available": False}
    data, av_as_of, av_err = av_sentiment(ticker, asset_type)
    if data is None:
        failures.append({"source": "Alpha Vantage NEWS_SENTIMENT", "error": av_err})
        sentiment = {"available": False, "reason": av_err,
                     "source": "https://www.alphavantage.co/query?function=NEWS_SENTIMENT"}
    else:
        articles += data.pop("articles")
        sentiment = {
            "available": True,
            "as_of": av_as_of,
            "source": f"https://www.alphavantage.co/query?function=NEWS_SENTIMENT&tickers={data['symbol']}",
            **data,
        }
        sources_used.append(f"Alpha Vantage NEWS_SENTIMENT for {data['symbol']} (as of {av_as_of})")

    # 2 and 3. Free news, per asset class.
    coin_name = None
    if asset_type == "crypto":
        meta = resolve_asset(ticker)
        coin, _, _ = coingecko_coin(meta.get("coingecko_id") or "")
        coin_name = (coin or {}).get("name")
        query = f"{coin_name} crypto" if coin_name else f"{ticker} crypto"
        articles += _google_news(query, failures, sources_used)
        articles += _crypto_feeds(ticker, coin_name, failures, sources_used)
    else:
        articles += _google_news(f"{ticker} stock", failures, sources_used)
        articles += _yfinance_news(ticker, failures, sources_used)

    # 4. Filings, equities only.
    if asset_type == "stock":
        filings = _filings_block(ticker, failures, sources_used)
    else:
        filings = {"available": False,
                   "reason": f"SEC EDGAR covers US registrants, not {asset_type} positions"}

    # Deduplicate on the normalised headline, keeping the richest copy. Alpha
    # Vantage entries win ties because they carry the sentiment scores.
    rank = {"alpha_vantage": 3, "yfinance": 2, "crypto_rss": 1, "google_news": 0}
    best: dict[str, dict] = {}
    duplicates = 0
    for art in articles:
        key = _norm_title(art.get("title") or "")
        if not key:
            continue
        current = best.get(key)
        if current is None:
            best[key] = art
        else:
            duplicates += 1
            if rank.get(art.get("provider"), 0) > rank.get(current.get("provider"), 0):
                best[key] = art
    deduped = sorted(best.values(), key=lambda a: a.get("published") or "", reverse=True)

    return {
        "ticker": ticker,
        "asset_type": asset_type,
        "generated_at": _iso(),
        "articles": deduped,
        "article_count": len(deduped),
        "duplicates_dropped": duplicates,
        "sentiment": sentiment,
        "filings": filings,
        "sources_used": sources_used,
        "failures": failures,
    }


def build_theme_corpus(name: str, queries: list) -> dict:
    """The news corpus for a market theme: Google News RSS for each query
    (the theme's name, its search terms, its leading coins) and the crypto
    wire feeds filtered on the theme's name, deduplicated on the headline.
    Free and logged like build_corpus; no numeric sentiment (Alpha Vantage
    has none for a theme)."""
    failures: list = []
    sources_used: list = []
    articles: list = []
    for q in queries or [f"{name} crypto"]:
        articles += _google_news(q, failures, sources_used)
    articles += _crypto_feeds(name, name, failures, sources_used)
    best: dict = {}
    duplicates = 0
    for art in articles:
        key = _norm_title(art.get("title") or "")
        if not key:
            continue
        if key in best:
            duplicates += 1
            continue
        best[key] = art
    deduped = sorted(best.values(), key=lambda a: a.get("published") or "", reverse=True)
    return {
        "ticker": name, "asset_type": "theme", "generated_at": _iso(), "articles": deduped,
        "article_count": len(deduped), "duplicates_dropped": duplicates,
        "sentiment": {"available": False, "reason": "no numeric sentiment source covers a theme"},
        "filings": {"available": False, "reason": "a theme has no filings"},
        "sources_used": sources_used, "failures": failures,
    }


# The package is one module split by concern; its private helpers are shared
# between the parts, so every name is exported to the sibling modules.
__all__ = [n for n in dir() if not n.startswith("__")]
