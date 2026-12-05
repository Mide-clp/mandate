"""What a thesis condition compared, in plain words, and whether it could
ever have been a fair test (operator, 18 Oct 2026: "for when thesis breaks,
we don't see the data compared, for instance pump thesis just broke, but I
don't know by what figures it does").

The worker's copy of core/internal/figures: the monitor writes each locked
condition's reading line ("Revenue floor: total value locked read $347.5M on
16 Oct, below the $400.0M floor (2 checks in a row). At lock it read
$349.7M.") and the build check refuses a faulty condition (faults). The
shared cases in core/internal/figures/testdata keep the two equal; see
tests/test_thesis_figures.py. No model is called here.
"""
from __future__ import annotations

import math
import re
from datetime import datetime, timezone
from typing import Any, Optional

from ..facts.labels import METRIC_LABELS


def _registry_units() -> dict[str, str]:
    try:
        from ..facts.registry import METRIC_REGISTRY
    except Exception:  # the registry may fail to import; units fall back to the spec
        return {}
    return {n: str(e.get("unit") or "") for n, e in METRIC_REGISTRY.items()}


_UNITS: dict[str, str] | None = None


def metric_label(metric: str) -> str:
    return METRIC_LABELS.get(metric or "", metric or "")


def metric_unit(metric: str, fallback: str = "") -> str:
    global _UNITS
    if _UNITS is None:
        _UNITS = _registry_units()
    return _UNITS.get(metric or "") or fallback or ""


# ---- numbers as people say them ----

def _trim(s: str) -> str:
    if "." in s:
        s = s.rstrip("0").rstrip(".")
    return s


def _go_round(v: float) -> float:
    """math.Round: half away from zero."""
    return math.floor(abs(v) + 0.5) * (1 if v >= 0 else -1)


def _commas(v: float) -> str:
    r = _go_round(v)
    s = f"{abs(r):,.0f}"
    return ("-" + s) if r < 0 else s


def _small(v: float) -> str:
    if v == 0:
        return "0"
    d = 3 - math.floor(math.log10(abs(v)))
    d = max(d, 0)
    return _trim(f"{v:.{d}f}")


def money(v: float) -> str:
    sign = ""
    if v < 0:
        sign, v = "-", -v
    if v >= 1e12:
        return f"{sign}${v / 1e12:.2f}T"
    if v >= 1e9:
        return f"{sign}${v / 1e9:.2f}B"
    if v >= 1e6:
        return f"{sign}${v / 1e6:.1f}M"
    if v >= 1000:
        return f"{sign}${_commas(v)}"
    if v >= 1:
        return f"{sign}${v:.2f}"
    if v == 0:
        return "$0"
    return f"{sign}${_small(v)}"


def value(v: float, unit: str | None) -> str:
    """A reading in its unit, as core/internal/figures.Value says it."""
    u = (unit or "").strip().lower()
    if u in ("usd", "$", "dollars"):
        return money(v)
    if u in ("percent", "pct", "%", "percentage", "pct_change", "percentile"):
        if abs(v) >= 100:
            return f"{v:.0f}%"
        return _trim(f"{v:.1f}") + "%"
    if u in ("ratio", "x", "multiple"):
        a = abs(v)
        if a >= 100:
            return f"{v:.0f}x"
        if a >= 10:
            return _trim(f"{v:.1f}") + "x"
        return _trim(f"{v:.2f}") + "x"
    if u == "index":
        return _trim(f"{v:.1f}")
    if u == "score":
        return f"{v:.2f}"
    if u == "count":
        return _commas(v)
    if u in ("days", "day"):
        n = _commas(v)
        return f"{n} day" if n in ("1", "-1") else f"{n} days"
    if u in ("boolean", "bool"):
        return "yes" if v >= 0.5 else "no"
    a = abs(v)
    if a >= 1e9:
        return f"{v / 1e9:.2f}B"
    if a >= 1e6:
        return f"{v / 1e6:.1f}M"
    if a >= 1000:
        return _commas(v)
    if a >= 1:
        return _trim(f"{v:.2f}")
    return _small(v)


def _dt(x) -> Optional[datetime]:
    if x in (None, ""):
        return None
    if isinstance(x, datetime):
        return x if x.tzinfo else x.replace(tzinfo=timezone.utc)
    try:
        d = datetime.fromisoformat(str(x).strip().replace("Z", "+00:00"))
        return d if d.tzinfo else d.replace(tzinfo=timezone.utc)
    except ValueError:
        return None


def when(x) -> str:
    d = _dt(x)
    if d is None:
        return ""
    d = d.astimezone(timezone.utc)
    return f"{d.day} {d.strftime('%b')} {d.strftime('%H:%M')}"


def day(x) -> str:
    d = _dt(x)
    if d is None:
        return ""
    d = d.astimezone(timezone.utc)
    return f"{d.day} {d.strftime('%b')}"


def name(pid: str) -> str:
    s = (pid or "").replace("_", " ").replace("-", " ").strip()
    return (s[:1].upper() + s[1:]) if s else "A condition"


# ---- the rule ----

_OP_WORDS = {"lt": "breaks below", "lte": "breaks at or below", "gt": "breaks above", "gte": "breaks at or above",
             "eq": "breaks at", "ne": "breaks away from", "pct_change_lt": "breaks on a fall past",
             "pct_change_gt": "breaks on a rise past"}


def op_words(op: str) -> str:
    return _OP_WORDS.get(op or "", "breaks at")


def _under(op): return op in ("lt", "lte")
def _over(op): return op in ("gt", "gte")
def _pct(op): return op in ("pct_change_lt", "pct_change_gt")


def _num(x) -> Optional[float]:
    if isinstance(x, bool) or x is None:
        return None
    try:
        f = float(x)
    except (TypeError, ValueError):
        return None
    return f if math.isfinite(f) else None


def breaches(op: str, v: float, threshold: float, baseline: Optional[float] = None) -> Optional[bool]:
    if op == "lt":
        return v < threshold
    if op == "lte":
        return v <= threshold
    if op == "gt":
        return v > threshold
    if op == "gte":
        return v >= threshold
    tol = 1e-9 * max(1.0, abs(threshold))
    if op == "eq":
        return abs(v - threshold) <= tol
    if op == "ne":
        return abs(v - threshold) > tol
    if _pct(op):
        if not baseline:
            return None
        ch = (v - baseline) / abs(baseline) * 100
        return ch < threshold if op == "pct_change_lt" else ch > threshold
    return None


def _spec_baseline(spec: dict) -> Optional[float]:
    b = _num(spec.get("baseline"))
    if b is None:
        b = _num((spec.get("params") or {}).get("baseline")) if isinstance(spec.get("params"), dict) else None
    return b


def _side(op):
    return "below" if _under(op) else "above" if _over(op) else "past the bar"


def _bar(op):
    return "floor" if _under(op) else "ceiling" if _over(op) else "bar"


def _checks(n: int) -> str:
    return "1 check" if n == 1 else f"{n} checks"


def reading(pid: str, kind: str, spec: dict | None, state: str = "", last_value: Any = None, last_checked_at: Any = None,
            last_reason: str = "", trip_count: int = 0, needed: int = 1, at_word: str = "at lock") -> dict:
    """A condition's reading: the numbers and their words (core figures.Build)."""
    spec = spec if isinstance(spec, dict) else {}
    needed = max(int(needed or 1), 1)
    trip_count = int(trip_count or 0)
    words = {"measures": "", "rule": "", "latest": "", "at_lock": "", "gap": "", "streak": "", "line": ""}
    if kind == "soft":
        verdict = "" if last_value is None else str(last_value)
        reason = (last_reason or "").strip()
        words["measures"] = "Judged from the news against its rubric"
        if last_checked_at:
            words["latest"] = f"The judge said {verdict or 'no verdict'} on {when(last_checked_at)}"
        if trip_count > 0:
            words["streak"] = f"{trip_count} of {needed} checks"
        line = name(pid) + ": "
        line += (words["latest"][:1].lower() + words["latest"][1:] + ".") if words["latest"] else "not judged yet."
        if reason:
            line += " " + reason.rstrip(".") + "."
        words["line"] = line
        return {"kind": "soft", "metric_label": "judged from the news", "op_words": "", "threshold": None, "unit": "event",
                "last_value": None, "last_checked_at": last_checked_at, "value_at_lock": None, "gap_pct": None,
                "streak": trip_count, "needed": needed, "verdict": verdict, "reason": reason, "words": words}
    metric, op = spec.get("metric") or "", spec.get("op") or ""
    unit = metric_unit(metric, spec.get("unit") or "")
    thr, at_freeze, base = _num(spec.get("threshold")), _num(spec.get("value_at_freeze")), _spec_baseline(spec)
    v = _num(last_value) if not isinstance(last_value, str) else _num(last_value.strip())
    label = metric_label(metric) if metric else "no metric named"
    words["measures"] = "Measures: " + label
    ow = op_words(op)
    if thr is not None:
        if _pct(op):
            words["rule"] = f"{ow} {value(abs(thr), 'percent')}" + (f" from {value(base, unit)}" if base is not None else "")
        else:
            words["rule"] = f"{ow} {value(thr, unit)}"
    else:
        words["rule"] = "has no number to break at"
    if v is not None:
        words["latest"] = value(v, unit) + (f" on {when(last_checked_at)}" if last_checked_at else "")
    if at_freeze is not None:
        words["at_lock"] = f"{value(at_freeze, unit)} {at_word}"
    gap = None
    if v is not None and thr is not None:
        if _pct(op) and base:
            gap = (v - base) / abs(base) * 100
            words["gap"] = f"{'down' if gap < 0 else 'up'} {value(abs(gap), 'percent')} from {value(base, unit)}"
        elif (_under(op) or _over(op)) and thr != 0:
            gap = (v - thr) / abs(thr) * 100
            words["gap"] = f"{value(abs(gap), 'percent')} {'below' if gap < 0 else 'above'} the {_bar(op)}"
    words["streak"] = f"{trip_count} of {needed} checks {_side(op)}"
    # the line
    nm = name(pid)
    if v is None:
        line = f"{nm}: {label} has no reading yet; it {words['rule']}."
        if state == "unevaluable" and (last_reason or "").strip():
            line = f"{nm}: {label} could not be read ({last_reason.strip().rstrip('.')}); it {words['rule']}."
    else:
        line = f"{nm}: {label} read {value(v, unit)}" + (f" on {day(last_checked_at)}" if last_checked_at else "")
        if thr is not None:
            if _pct(op):
                if words["gap"]:
                    line += ", " + words["gap"]
                line += f", against a {'rise' if op == 'pct_change_gt' else 'fall'} limit of {value(abs(thr), 'percent')}"
            elif _under(op) or _over(op):
                side = "above"
                if v < thr or (v == thr and op == "lte"):
                    side = "below"
                if v == thr and op not in ("lte", "gte"):
                    side = "at"
                line += f", {side} the {value(thr, unit)} {_bar(op)}"
            else:
                line += f", against a bar of {value(thr, unit)}"
        if trip_count > 0:
            line += " (1 check)" if trip_count == 1 else f" ({_checks(trip_count)} in a row)"
        line += "."
        if at_freeze is not None:
            w = "At lock" if at_word == "at lock" else at_word[:1].upper() + at_word[1:]
            line += f" {w} it read {value(at_freeze, unit)}."
    words["line"] = line
    return {"kind": "hard", "metric_label": label, "op_words": ow, "threshold": thr, "unit": unit, "last_value": v,
            "last_checked_at": last_checked_at, "value_at_lock": at_freeze, "gap_pct": gap, "streak": trip_count,
            "needed": needed, "baseline": base, "words": words}


# ---- faulty conditions ----

MONEY, RATIO, PERCENT = "money", "ratio", "percent"


def unit_kind(unit: str | None) -> str:
    u = (unit or "").strip().lower()
    if u in ("usd", "$", "dollars"):
        return MONEY
    if u in ("ratio", "x", "multiple"):
        return RATIO
    if u in ("percent", "pct", "%", "percentage", "pct_change", "percentile"):
        return PERCENT
    return ""


_KIND_WORDS = {MONEY: "an amount of money", RATIO: "a multiple", PERCENT: "a percent"}
_SCALE = r"(?:\s*(k|thousand|m|mn|mm|million|b|bn|billion|t|tn|trillion)\b)?"
_NUM = r"(-?\d[\d,]*(?:\.\d+)?|-?\.\d+)"
_MONEY_A = re.compile(r"(-)?\$\s?" + _NUM + _SCALE, re.I)
_MONEY_B = re.compile(r"\b" + _NUM + _SCALE + r"\s*(?:usd|dollars)\b", re.I)
_PCT = re.compile(_NUM + r"\s*(?:%|percent\b|per cent\b|pct\b)", re.I)
_RATIO = re.compile(r"\b" + _NUM + r"\s?x\b", re.I)
_SCALES = {"k": 1e3, "thousand": 1e3, "m": 1e6, "mn": 1e6, "mm": 1e6, "million": 1e6, "b": 1e9, "bn": 1e9,
           "billion": 1e9, "t": 1e12, "tn": 1e12, "trillion": 1e12}


def claim_quantities(claim: str) -> list[tuple[float, str, str]]:
    """(value, kind, text) for each number a claim states with a unit."""
    out: list[tuple[float, str, str]] = []
    taken = [False] * (len(claim) + 1)

    def mark(a, b):
        if any(taken[a:b]):
            return False
        for i in range(a, b):
            taken[i] = True
        return True

    def num(s):
        try:
            return float(s.replace(",", ""))
        except ValueError:
            return None

    for m in _MONEY_A.finditer(claim):
        if not mark(m.start(), m.end()):
            continue
        f = num(m.group(2))
        if f is None:
            continue
        if m.group(3):
            f *= _SCALES[m.group(3).lower()]
        if m.group(1):
            f = -f
        out.append((f, MONEY, m.group(0).strip()))
    for m in _MONEY_B.finditer(claim):
        if not mark(m.start(), m.end()):
            continue
        f = num(m.group(1))
        if f is None:
            continue
        if m.group(2):
            f *= _SCALES[m.group(2).lower()]
        out.append((f, MONEY, m.group(0).strip()))
    for m in _PCT.finditer(claim):
        if not mark(m.start(), m.end()):
            continue
        f = num(m.group(1))
        if f is not None:
            out.append((f, PERCENT, m.group(0).strip()))
    for m in _RATIO.finditer(claim):
        if not mark(m.start(), m.end()):
            continue
        f = num(m.group(1))
        if f is not None:
            out.append((f, RATIO, m.group(0).strip()))
    return out


def _near(a: float, b: float) -> bool:
    a, b = abs(a), abs(b)
    if a == 0 or b == 0:
        return a == b
    return abs(a - b) <= 0.025 * max(a, b)


_DAILY = re.compile(r"\b(daily|per day|a day|each day)\b", re.I)
_WEEKLY = re.compile(r"\b(weekly|per week|a week)\b", re.I)
_YEAR = re.compile(r"\b(annual|annualized|annualised|yearly|per year|a year)\b", re.I)
_MONTH = re.compile(r"\b(monthly|per month|a month)\b", re.I)


def _matches(claim: str, q: float, t: float, kind: str) -> bool:
    if _near(q, t):
        return True
    if kind == PERCENT and (_near(q / 100, t) or _near(q, t / 100)):
        return True
    periods: list[float] = []
    if _DAILY.search(claim):
        periods += [7, 30, 365]
    if _WEEKLY.search(claim):
        periods += [4, 52]
    if _MONTH.search(claim):
        periods += [12]
    if _YEAR.search(claim):
        periods += [12, 365.0 / 30]
    return any(_near(q * p, t) or _near(q / p, t) for p in periods)


_FAMILIES = [
    ("revenue", re.compile(r"\brevenues?\b", re.I), ["revenue.", "fund.revenue_growth_yoy", "fund.gross_margin", "fund.ebitda_margin",
                                                      "est.revenue_", "val.ps_ratio", "val.ps_percentile_5y", "val.ev_to_revenue_",
                                                      "value.mcap_to_fees"]),
    ("fees", re.compile(r"\bfees?\b", re.I), ["revenue.", "value.mcap_to_fees"]),
    ("open interest", re.compile(r"\bopen interest\b", re.I), []),
    ("liquidity", re.compile(r"\bliquidity\b", re.I), ["fund.current_ratio", "val.net_cash"]),
    ("total value locked", re.compile(r"\b(tvl|total value locked)\b", re.I), ["chain.tvl", "chain.tvl_change_30d", "theme.tvl_change_30d"]),
    ("dominance", re.compile(r"\bdominance\b", re.I), ["value.mcap_dominance", "regime.btc_dominance"]),
]


def retired_reason(metric: str) -> str:
    """Why a condition on a retired metric is faulty, or "" (the core's
    figures.RetiredReason)."""
    try:
        from ..facts.registry import METRIC_REGISTRY
    except Exception:
        return ""
    why = (METRIC_REGISTRY.get(metric or "") or {}).get("retired")
    return f"Its metric is no longer read: {why}" if why else ""


def _in_family(metric: str, names: list[str]) -> bool:
    return any(metric == m or (m.endswith((".", "_")) and metric.startswith(m)) for m in names)


def claim_mismatch(claim: str, spec: dict) -> str:
    """Why a hard condition's claim and its metric disagree, or ""."""
    metric = spec.get("metric") or ""
    if not metric:
        return ""
    label = metric_label(metric)
    qs = claim_quantities(claim or "")
    if qs:
        named, fits = [], False
        for word, rx, names in _FAMILIES:
            if rx.search(claim or ""):
                named.append(word)
                fits = fits or _in_family(metric, names)
        if named and not fits:
            return f"The claim says {named[0]}; it measures {label}"
    thr = _num(spec.get("threshold"))
    if thr is None:
        return ""
    unit = metric_unit(metric, spec.get("unit") or "")
    cmp = PERCENT if _pct(spec.get("op")) else unit_kind(unit)
    if not cmp:
        return ""
    same = [q for q in qs if q[1] == cmp]
    other = [q for q in qs if q[1] != cmp and q[1] in (MONEY, RATIO)]
    if any(_matches(claim, q[0], thr, cmp) for q in same):
        return ""
    if not same and other:
        q = other[0]
        return f"The claim states {q[2]}, {_KIND_WORDS[q[1]]}; it measures {label}, {_KIND_WORDS.get(cmp, 'a number')}"
    if same:
        return f"The claim says {same[0][2]}; the rule's threshold is {value(thr, 'percent' if cmp == PERCENT else unit)}"
    return ""


def broken_at_set(spec: dict, when_word: str) -> str:
    """Why a condition's reading when it was set already broke its rule, or ""."""
    at, thr, op = _num(spec.get("value_at_freeze")), _num(spec.get("threshold")), spec.get("op") or ""
    if at is None or thr is None or _pct(op):
        return ""
    if not breaches(op, at, thr):
        return ""
    if _under(op):
        return "Already below its floor " + when_word
    if _over(op):
        return "Already above its ceiling " + when_word
    if op == "eq":
        return "Already at the value it breaks at " + when_word
    return "Already off the value it must hold " + when_word


def faults(kind: str, claim: str, spec: dict | None, when_word: str = "when locked") -> list[str]:
    """Every reason a hard condition is faulty, claim first; [] when sound."""
    if kind != "hard" or not isinstance(spec, dict):
        return []
    out = []
    r = retired_reason(spec.get("metric") or "")
    if r:
        out.append(r)
    m = claim_mismatch(claim or "", spec)
    if m:
        out.append(m)
    b = broken_at_set(spec, when_word)
    if b:
        out.append(b)
    return out


def fault_reason(reasons: list[str]) -> str:
    return ". ".join(reasons)


# ---- loose conditions (core/internal/figures/loose.go) ----
#
# A hard condition that could hardly ever fail is no test of the thesis: a
# floor at or below the lowest value its figure can take (breadth's 0%), a
# rule that breaks only at exactly one value, or a floor more than 3
# standard deviations below the last 90 days of readings. The theme build
# refuses one; testdata/loose.json keeps the core and this copy equal.

LOOSE_SIGMAS = 3.0
LOOSE_MIN_HISTORY = 30
BOUNDED = {"theme.breadth_30d": (0.0, 100.0), "theme.leader_drawdown_pct": (0.0, 100.0)}


def stats(xs: list[float]) -> tuple[float, float]:
    """Mean and population standard deviation."""
    if not xs:
        return 0.0, 0.0
    mean = sum(xs) / len(xs)
    return mean, math.sqrt(sum((x - mean) ** 2 for x in xs) / len(xs))


def _one_decimal(x: float) -> str:
    return _trim(f"{_go_round(x * 10) / 10:.1f}")


def loose_reason(spec: dict | None, history: Optional[list[float]] = None) -> str:
    """Why a hard condition could hardly ever fail, or "" when it could."""
    if not isinstance(spec, dict):
        return ""
    metric, op, t = spec.get("metric") or "", spec.get("op") or "", _num(spec.get("threshold"))
    if not metric or t is None or _pct(op):
        return ""
    unit = metric_unit(metric, spec.get("unit") or "")
    label = metric_label(metric)
    if metric in BOUNDED:
        lo, hi = BOUNDED[metric]
        if op == "lt" and t <= lo:
            return f"It breaks only below {value(t, unit)}, and {label} cannot go below {value(lo, unit)}, so it can never fail"
        if op == "gt" and t >= hi:
            return f"It breaks only above {value(t, unit)}, and {label} cannot go above {value(hi, unit)}, so it can never fail"
        if op in ("lte", "eq") and t <= lo:
            return f"It breaks only when {label} is exactly {value(lo, unit)}, its lowest possible value, so it can hardly fail"
        if op in ("gte", "eq") and t >= hi:
            return f"It breaks only when {label} is exactly {value(hi, unit)}, its highest possible value, so it can hardly fail"
    if op == "eq" and unit_kind(unit):
        return f"It breaks only when {label} reads exactly {value(t, unit)}, which a moving figure almost never does"
    hist = [float(x) for x in (history or []) if x is not None]
    if len(hist) < LOOSE_MIN_HISTORY or not (_under(op) or _over(op)):
        return ""
    mean, sd = stats(hist)
    if sd <= 0:
        return ""
    if _under(op):
        z = (mean - t) / sd
        if z > LOOSE_SIGMAS:
            return (f"Its floor of {value(t, unit)} sits {_one_decimal(z)} standard deviations below the last 90 days of "
                    f"{label} (mean {value(mean, unit)}), so it can hardly fail")
        return ""
    z = (t - mean) / sd
    if z > LOOSE_SIGMAS:
        return (f"Its ceiling of {value(t, unit)} sits {_one_decimal(z)} standard deviations above the last 90 days of "
                f"{label} (mean {value(mean, unit)}), so it can hardly fail")
    return ""
