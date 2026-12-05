"""Price series without yfinance or pandas.

Daily and weekly bars come from Yahoo's public chart JSON (the endpoint
yfinance itself scrapes, and the one the Go price loop already uses for
quotes), and RSI is Wilder's, computed in plain Python to the same number
pandas_ta prints.

`Frame` is the smallest stand-in for the DataFrame shape the metrics
touch: frame["Close"].tolist(), .iloc[-1], .max(), .min(), len(frame) and
"Volume" in frame.
"""
from __future__ import annotations

import json
import math
import os
import time
import urllib.parse
import urllib.request
from typing import Any, Optional

YAHOO_BASE = os.environ.get("MANDATE_RESEARCH_YAHOO_BASE", "https://query1.finance.yahoo.com")

# yfinance is a scraper with no replacement for fundamentals (.info, calendar,
# revenue estimates, news). It is not in the worker image; when someone
# installs it, set MANDATE_RESEARCH_FACTS_YFINANCE=true and those metrics come back.
# Off, they report "unavailable" with this reason and the pack stays honest.
YFINANCE_REASON = ("yfinance fundamentals are behind MANDATE_RESEARCH_FACTS_YFINANCE (off): the worker image "
                   "carries no yfinance, and Yahoo's quoteSummary needs a session crumb a plain "
                   "HTTP client cannot get")


def yfinance_enabled() -> bool:
    if os.environ.get("MANDATE_RESEARCH_FACTS_YFINANCE", "false").lower() not in ("1", "true", "yes"):
        return False
    try:
        import yfinance  # noqa: F401
        return True
    except Exception:
        return False


class _Iloc:
    def __init__(self, values: list[float]):
        self._v = values

    def __getitem__(self, i):
        return self._v[i]


class Column:
    def __init__(self, values: list[float]):
        self._v = values
        self.iloc = _Iloc(values)

    def tolist(self) -> list[float]:
        return list(self._v)

    def max(self) -> float:
        return max(self._v)

    def min(self) -> float:
        return min(self._v)

    def __len__(self) -> int:
        return len(self._v)


class Frame:
    def __init__(self, columns: dict[str, list[float]], timestamps: list[int] | None = None):
        self._c = columns
        self.timestamps = timestamps or []
        self.empty = not columns or not any(columns.values())

    def __getitem__(self, key: str) -> Column:
        return Column(self._c[key])

    def __contains__(self, key: str) -> bool:
        return key in self._c

    def __len__(self) -> int:
        return len(self._c.get("Close", []))


_RANGE = {"1y": "1y", "5y": "5y", "max": "max", "1mo": "1mo", "5d": "5d", "2y": "2y"}
_MEMO: dict[str, tuple[float, Any]] = {}


def parse_chart(payload: dict) -> Frame:
    """Yahoo chart JSON to a Frame, dropping bars with no close."""
    result = ((payload or {}).get("chart") or {}).get("result") or []
    if not result:
        return Frame({})
    r0 = result[0]
    ts = r0.get("timestamp") or []
    quote = ((r0.get("indicators") or {}).get("quote") or [{}])[0]
    cols = {"Open": [], "High": [], "Low": [], "Close": [], "Volume": []}
    keep_ts = []
    for i, t in enumerate(ts):
        c = _at(quote.get("close"), i)
        if c is None:
            continue
        keep_ts.append(t)
        cols["Close"].append(c)
        cols["Open"].append(_at(quote.get("open"), i) or c)
        cols["High"].append(_at(quote.get("high"), i) or c)
        cols["Low"].append(_at(quote.get("low"), i) or c)
        cols["Volume"].append(_at(quote.get("volume"), i) or 0.0)
    return Frame(cols, keep_ts)


def _at(values, i) -> Optional[float]:
    try:
        v = values[i]
    except (TypeError, IndexError):
        return None
    if v is None:
        return None
    try:
        f = float(v)
    except (TypeError, ValueError):
        return None
    return None if math.isnan(f) or math.isinf(f) else f


def yahoo_history(symbol: str, period: str = "1y", interval: str = "1d", ttl: float = 900.0) -> Frame:
    """Daily or weekly bars from the chart endpoint, memoised for the process."""
    key = f"{symbol}:{period}:{interval}"
    hit = _MEMO.get(key)
    if hit and time.time() - hit[0] < ttl:
        return hit[1]
    url = (f"{YAHOO_BASE}/v8/finance/chart/{urllib.parse.quote(symbol)}"
           f"?range={_RANGE.get(period, period)}&interval={interval}&includePrePost=false")
    req = urllib.request.Request(url, headers={"User-Agent": "Mozilla/5.0 (mandate-research)"})
    try:
        with urllib.request.urlopen(req, timeout=20) as resp:
            frame = parse_chart(json.loads(resp.read().decode("utf-8", "replace")))
    except Exception:
        frame = Frame({})
    _MEMO[key] = (time.time(), frame)
    return frame


def _rma(values: list[float], alpha: float) -> float:
    """pandas Series.ewm(alpha=a, adjust=False).mean() at the last point,
    which is pandas_ta's rma: seeded with the first value, then
    y = (1 - a) * y + a * x."""
    y = values[0]
    for v in values[1:]:
        y = (1.0 - alpha) * y + alpha * v
    return y


def rsi(closes: list[float], length: int = 14) -> Optional[float]:
    """Wilder RSI as pandas_ta 0.4 computes it (no TA-Lib): rma, an
    unadjusted exponential mean with alpha 1/length, over the gains and
    losses of every bar since the first. None below length + 2 closes."""
    if len(closes) < length + 2:
        return None
    diffs = [closes[i] - closes[i - 1] for i in range(1, len(closes))]
    gains = [d if d > 0 else 0.0 for d in diffs]
    losses = [-d if d < 0 else 0.0 for d in diffs]
    a = 1.0 / length
    up, down = _rma(gains, a), _rma(losses, a)
    if up + down == 0:
        return None
    val = 100.0 * up / (up + down)
    return None if math.isnan(val) else val
