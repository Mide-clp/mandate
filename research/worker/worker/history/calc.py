"""Pure calculations over a daily series, for the history card and the
analogues: no database, no network, so the tests drive them with synthetic
series. Every figure that leaves here carries the number of points it came
from; a caller never shows a figure without its sample size.

A series is a list of (day, value) pairs, oldest first, one per UTC day,
with gaps allowed."""
from __future__ import annotations

import math
from dataclasses import dataclass
from datetime import date, timedelta
from statistics import median, pstdev
from typing import Iterable, Optional, Sequence

Point = tuple[date, float]


def by_day(points: Iterable[Point]) -> dict[date, float]:
    return {d: v for d, v in points if v is not None and v > 0}


def at(series: dict[date, float], day: date, tolerance: int = 3) -> Optional[float]:
    """The value on day, else the nearest within tolerance days (earlier
    first: a figure as of a day never looks ahead of it)."""
    if day in series:
        return series[day]
    for k in range(1, tolerance + 1):
        for d in (day - timedelta(days=k), day + timedelta(days=k)):
            if d in series:
                return series[d]
    return None


def change(series: dict[date, float], end: date, days: int, tolerance: int = 3) -> Optional[float]:
    """Percent change over days to end, or None without both ends."""
    a, b = at(series, end - timedelta(days=days), tolerance), at(series, end, 0) or at(series, end, tolerance)
    if not a or not b:
        return None
    return (b / a - 1) * 100


def log_returns(series: dict[date, float], start: date, end: date) -> list[float]:
    """Daily log returns on consecutive days inside [start, end]."""
    out = []
    d = start + timedelta(days=1)
    while d <= end:
        p0, p1 = series.get(d - timedelta(days=1)), series.get(d)
        if p0 and p1:
            out.append(math.log(p1 / p0))
        d += timedelta(days=1)
    return out


def realized_vol(series: dict[date, float], end: date, window: int = 90, periods: int = 365) -> tuple[Optional[float], int]:
    """Annualised volatility in percent over the window, and its returns."""
    rets = log_returns(series, end - timedelta(days=window), end)
    if len(rets) < 10:
        return None, len(rets)
    return pstdev(rets) * math.sqrt(periods) * 100, len(rets)


@dataclass
class Extreme:
    value: float
    day: date


def high_low(series: dict[date, float], end: date, window: int = 365) -> tuple[Optional[Extreme], Optional[Extreme], int]:
    days = [d for d in series if end - timedelta(days=window) <= d <= end]
    if not days:
        return None, None, 0
    hi = max(days, key=lambda d: series[d])
    lo = min(days, key=lambda d: series[d])
    return Extreme(series[hi], hi), Extreme(series[lo], lo), len(days)


@dataclass
class Leg:
    start: date
    end: date
    pct: float

    @property
    def days(self) -> int:
        return (self.end - self.start).days


def swings(points: Sequence[Point], threshold: float = 0.25) -> list[Leg]:
    """Zigzag legs: a move of at least threshold (0.25 is 25%) from the last
    turning point starts a leg, and a reversal of at least threshold from
    the leg's running extreme closes it. The last, still open leg is
    included."""
    pts = [(d, v) for d, v in points if v and v > 0]
    if len(pts) < 2:
        return []
    legs: list[Leg] = []
    hi_d, hi_v = pts[0]
    lo_d, lo_v = pts[0]
    piv_d = piv_v = ext_d = ext_v = None
    direction = 0
    for d, v in pts[1:]:
        if direction == 0:
            if v > hi_v:
                hi_d, hi_v = d, v
            if v < lo_v:
                lo_d, lo_v = d, v
            if v / lo_v - 1 >= threshold and lo_d < d:
                direction, piv_d, piv_v, ext_d, ext_v = 1, lo_d, lo_v, d, v
            elif 1 - v / hi_v >= threshold and hi_d < d:
                direction, piv_d, piv_v, ext_d, ext_v = -1, hi_d, hi_v, d, v
            continue
        if direction == 1:
            if v > ext_v:
                ext_d, ext_v = d, v
            elif 1 - v / ext_v >= threshold:
                legs.append(Leg(piv_d, ext_d, (ext_v / piv_v - 1) * 100))
                piv_d, piv_v, ext_d, ext_v, direction = ext_d, ext_v, d, v, -1
        else:
            if v < ext_v:
                ext_d, ext_v = d, v
            elif v / ext_v - 1 >= threshold:
                legs.append(Leg(piv_d, ext_d, (ext_v / piv_v - 1) * 100))
                piv_d, piv_v, ext_d, ext_v, direction = ext_d, ext_v, d, v, 1
    if direction != 0 and ext_d != piv_d:
        legs.append(Leg(piv_d, ext_d, (ext_v / piv_v - 1) * 100))
    return legs


@dataclass
class Drawdown:
    peak: date
    trough: date
    depth: float               # percent, negative
    recovered: Optional[date]  # first day back at the peak, None while it is not

    @property
    def days_to_recover(self) -> Optional[int]:
        return (self.recovered - self.trough).days if self.recovered else None


def drawdowns(points: Sequence[Point], min_depth: float = 0.30) -> list[Drawdown]:
    """Peak to trough falls of at least min_depth (0.30 is 30%), each with
    the day the price first stood at its peak again, if it has."""
    pts = [(d, v) for d, v in points if v and v > 0]
    out: list[Drawdown] = []
    if not pts:
        return out
    peak_d, peak_v = pts[0]
    trough_d, trough_v = pts[0]
    in_dd = False
    for d, v in pts[1:]:
        if v >= peak_v:
            if in_dd:
                out.append(Drawdown(peak_d, trough_d, (trough_v / peak_v - 1) * 100, d))
                in_dd = False
            peak_d, peak_v = d, v
            trough_d, trough_v = d, v
            continue
        if v < trough_v:
            trough_d, trough_v = d, v
        if 1 - trough_v / peak_v >= min_depth:
            in_dd = True
    if in_dd:
        out.append(Drawdown(peak_d, trough_d, (trough_v / peak_v - 1) * 100, None))
    return out


def ratio(series: dict[date, float], end: date, short: int = 7, long: int = 30) -> tuple[Optional[float], int]:
    """Mean over the last short days against the mean over the last long."""
    s = [v for d, v in series.items() if end - timedelta(days=short) < d <= end]
    lg = [v for d, v in series.items() if end - timedelta(days=long) < d <= end]
    if len(s) < max(2, short // 2) or len(lg) < max(5, long // 2):
        return None, len(lg)
    m = sum(lg) / len(lg)
    return (sum(s) / len(s) / m if m else None), len(lg)


def spread(values: Sequence[float]) -> dict:
    """Median, quartiles, hit rates and n of a sample of percent moves."""
    vals = sorted(v for v in values if v is not None and not math.isnan(v))
    n = len(vals)
    if not n:
        return {"n": 0}

    def q(p: float) -> float:
        if n == 1:
            return vals[0]
        k = (n - 1) * p
        f = math.floor(k)
        c = min(f + 1, n - 1)
        return vals[f] + (vals[c] - vals[f]) * (k - f)
    return {"n": n, "median": median(vals), "p25": q(0.25), "p75": q(0.75),
            "up_share": sum(1 for v in vals if v > 0) / n, "above_15": sum(1 for v in vals if v > 15) / n,
            "below_minus_15": sum(1 for v in vals if v < -15) / n}


def pct(v: Optional[float], places: int = 1, sign: bool = True) -> str:
    if v is None:
        return "n/a"
    return f"{v:+.{places}f}%" if sign else f"{v:.{places}f}%"


def money(v: Optional[float]) -> str:
    if v is None:
        return "n/a"
    a = abs(v)
    if a >= 1e9:
        return f"${v / 1e9:.2f}B"
    if a >= 1e6:
        return f"${v / 1e6:.2f}M"
    if a >= 1:
        return f"${v:,.2f}"
    return f"${v:.6g}"
