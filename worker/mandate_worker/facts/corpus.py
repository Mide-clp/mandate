"""Carried from crypto-research-harness worker/worker/facts/corpus.py.

The news corpus: Google News RSS and the crypto wire feeds (Cointelegraph,
Decrypt, The Block), fetched live and deduplicated on the normalised
headline. Alpha Vantage, yfinance news and SEC EDGAR are left out (no key,
and coins only), so there is no numeric sentiment.
"""
from .cache import *  # noqa: F401,F403
from .sources import *  # noqa: F401,F403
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


def build_corpus(ticker: str, asset_type: str) -> dict:
    """Assemble the news corpus for one asset.

    Everything here is free and logged: the sources it read and what each
    gave are kept with the thesis. Returns
    {articles, sentiment, filings, sources_used, failures}.
    """
    ticker = (ticker or "").strip()
    asset_type = (asset_type or "").lower()
    failures: list = []
    sources_used: list = []
    articles: list = []

    sentiment: dict = {"available": False, "reason": "no numeric news sentiment source is read"}

    # Free news: Google News for the coin, the wire feeds filtered to it.
    meta = resolve_asset(ticker)
    coin, _, _ = coingecko_coin(meta.get("coingecko_id") or "")
    coin_name = (coin or {}).get("name") or meta.get("name")
    query = f"{coin_name} crypto" if coin_name else f"{ticker} crypto"
    articles += _google_news(query, failures, sources_used)
    articles += _crypto_feeds(ticker, coin_name, failures, sources_used)
    filings = {"available": False, "reason": "SEC EDGAR covers US registrants, not coins"}

    # Deduplicate on the normalised headline, keeping the richest copy.
    rank = {"crypto_rss": 1, "google_news": 0}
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


# The package is one module split by concern; its private helpers are shared
# between the parts, so every name is exported to the sibling modules.
__all__ = [n for n in dir() if not n.startswith("__")]
