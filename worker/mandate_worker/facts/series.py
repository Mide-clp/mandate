"""Carried from crypto-research-harness worker/worker/facts/series.py.
Wilder's RSI in plain Python. The Yahoo chart history and the yfinance
switches are left out: Mandate's coins are read from CoinGecko only.
"""
from __future__ import annotations

import math
from typing import Optional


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
