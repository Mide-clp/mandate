"""Plain words for why a fact is missing.

A reader works out a raw reason ("CoinGecko reports total_issues=None for
x", "HTTPError: HTTP Error 403"). The pack keeps that as `detail` and gives
the page `reason`: one sentence a person reads, naming the source and what
it lacked, with no field names, codes or ids. The same rules are in core
(internal/desk/reasons.go) for packs written before this.
"""
from __future__ import annotations

import re

COULD_NOT_READ = "Mandate could not read the source when it gathered the facts."

_DAYS = re.compile(r"only (\d+) day\(s\) of Mandate's own (\w+) readings; a condition needs (\d+)")
_HISTORY = re.compile(r"needs (\d+) days of history")
_ERROR = re.compile(r"(?i)http ?error|urlerror|ssl|errno|exception|traceback|timed? ?out|rate limit|status \d{3}|\{")


def _days(n: int) -> str:
    return "1 day" if n == 1 else f"{n} days"


def _one(part: str) -> str | None:
    """The plain line for one raw part, or None when it says nothing a
    person can use (an error the reader hit)."""
    p = part.strip()
    low = p.lower()
    if not p or low == "not available":
        return "The source had no number for it when the facts were gathered."
    if _ERROR.search(p):
        return None
    m = _DAYS.search(p)
    if m:
        have, src, need = int(m.group(1)), m.group(2).capitalize(), int(m.group(3))
        return f"Mandate has read {src} on {_days(have)} so far and needs {_days(need)} before it can use it."
    m = _HISTORY.search(p)
    if m:
        return f"Mandate has not kept this long enough yet: it needs {_days(int(m.group(1)))} of readings."
    if "lists no github repository" in low:
        return "CoinGecko lists no code repository for this coin."
    if "developer_data" in low or "total_issues" in low or "issue counts" in low:
        return "CoinGecko has no code activity for this coin."
    if "defillama" in low or "is not a protocol" in low or "tvl history" in low:
        return "DefiLlama does not track money kept in this coin's app."
    if "no public discord" in low:
        return "The project lists no public Discord."
    if "discord invite" in low and ("invalid" in low or "expired" in low):
        return "The project's Discord invite no longer works."
    if "no public telegram" in low:
        return "The project lists no public Telegram channel."
    if "no reading yet" in low:
        return "Mandate has not read this yet. It reads community counts once a day."
    if "no coingecko_id" in low:
        return "CoinGecko does not list this coin."
    if "sentiment_votes" in low:
        return "CoinGecko has no votes on this coin."
    if "no description" in low:
        return "CoinGecko has no description of this coin."
    if "no start date" in low or "genesis" in low:
        return "CoinGecko gives no start date."
    if "_" in p or "=" in p or "none" in low.split():
        return "The source had no number for it when the facts were gathered."
    p = p.rstrip(".")
    return p[0].upper() + p[1:] + "."


def plain_reason(raw: str | None) -> str:
    """One sentence for a raw reason, which may join several with '; '."""
    m = _DAYS.search(raw or "")
    if m:  # its own "; " is not two parts
        return _one(m.group(0)) or COULD_NOT_READ
    parts = re.split(r";\s*", raw or "")
    for part in parts:
        line = _one(part)
        if line:
            return line
    return COULD_NOT_READ
