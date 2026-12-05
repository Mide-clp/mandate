"""Theme conditions written in code (the trend radar, 20 Oct 2026).

A theme's hard conditions are claims about theme.* metrics. Two live theses
carried a breadth rule that could hardly fail and a claim that named no
figure, so here:

  - every metric a draft may watch comes from a list built in code
    (WATCHABLE, with today's reading and 90 days of history);
  - each metric has one claim template (TEMPLATES), so a claim always says
    what its metric measures, in its unit, at its threshold;
  - the threshold is set in code from today's reading and the history
    (propose), and every condition must pass two checks before it is kept:
    it has room against today's reading (it does not already fail) and it
    can realistically fail (figures.loose_reason, the core's figures.Loose).

The theme build applies the templates to every hard condition on a templated
metric and refuses a loose one (engine.validate_thesis). No model is called
here.
"""
from __future__ import annotations

import math
from typing import Any, Optional

from . import metrics as tm
from ..thesis import figures


# One claim per metric: a floor (the rule breaks below) or a ceiling.
TEMPLATES: dict[str, dict[str, str]] = {
    "theme.basket_rel_btc_30d": {"floor": "The basket stays above {t} against BTC over 30 days",
                                 "ceiling": "The basket stays below {t} against BTC over 30 days"},
    "theme.basket_rel_btc_7d": {"floor": "The basket stays above {t} against BTC over 7 days",
                                "ceiling": "The basket stays below {t} against BTC over 7 days"},
    "theme.basket_rel_spy_30d": {"floor": "The basket stays above {t} against SPY over 30 days",
                                 "ceiling": "The basket stays below {t} against SPY over 30 days"},
    "theme.basket_rel_spy_7d": {"floor": "The basket stays above {t} against SPY over 7 days",
                                "ceiling": "The basket stays below {t} against SPY over 7 days"},
    "theme.breadth_30d": {"floor": "Breadth stays above {t} of members up over 30 days",
                          "ceiling": "Breadth stays below {t} of members up over 30 days"},
    "theme.volume_ratio_7v30": {"floor": "Member volume stays above {t} its 30 day average",
                                "ceiling": "Member volume stays below {t} its 30 day average"},
    "theme.etf_rel_spy_30d": {"floor": "The theme's ETF stays above {t} against SPY over 30 days",
                              "ceiling": "The theme's ETF stays below {t} against SPY over 30 days"},
    "theme.leader_drawdown_pct": {"ceiling": "The leader stays within {t} of its high since adoption"},
    "theme.mcap_share_change_30d": {"floor": "The theme's share of crypto market cap changes by more than {t} over 30 days"},
    "theme.news_velocity_7v28": {"floor": "News volume stays above {t} its 4 week rate"},
    "theme.tvl_change_30d": {"floor": "TVL in the category changes by more than {t} over 30 days"},
}

UNITS = {"theme.volume_ratio_7v30": "ratio", "theme.news_velocity_7v28": "ratio"}

# The metrics a draft may watch, by market, with the rule set in code.
WATCHABLE = {
    "crypto": ("theme.basket_rel_btc_30d", "theme.basket_rel_btc_7d", "theme.breadth_30d", "theme.volume_ratio_7v30"),
    "stocks": ("theme.basket_rel_spy_30d", "theme.basket_rel_spy_7d", "theme.breadth_30d", "theme.volume_ratio_7v30",
               "theme.etf_rel_spy_30d"),
}
SEVERITY = {"theme.basket_rel_btc_30d": "structural", "theme.basket_rel_spy_30d": "structural", "theme.etf_rel_spy_30d": "structural"}
# The least room under today's reading, by metric and market.
ROOM = {("theme.basket_rel_btc_30d", "crypto"): 10.0, ("theme.basket_rel_btc_7d", "crypto"): 8.0,
        ("theme.basket_rel_spy_30d", "stocks"): 5.0, ("theme.basket_rel_spy_7d", "stocks"): 4.0,
        ("theme.etf_rel_spy_30d", "stocks"): 5.0, ("theme.breadth_30d", "crypto"): 20.0, ("theme.breadth_30d", "stocks"): 20.0,
        ("theme.volume_ratio_7v30", "crypto"): 0.15, ("theme.volume_ratio_7v30", "stocks"): 0.15}
HISTORY_DAYS = 90


def unit_of(metric: str) -> str:
    return UNITS.get(metric) or figures.metric_unit(metric, "percent") or "percent"


def template_claim(metric: str, op: str, threshold: Any, unit: str = "") -> Optional[str]:
    """The metric's one claim at this rule, or None when it has no template
    for the rule's direction."""
    t = TEMPLATES.get(metric or "")
    th = figures._num(threshold)
    if not t or th is None:
        return None
    side = "floor" if op in ("lt", "lte") else "ceiling" if op in ("gt", "gte") else ""
    if side not in t:
        return None
    return t[side].format(t=figures.value(th, unit or unit_of(metric)))


# ---- readings in code ----

def _days(bench: dict, end, n: int) -> list:
    days = sorted(d for d in bench if tm._price(bench, d) is not None and (end is None or d <= end))
    return days[-n:]


def reading_at(metric: str, m_: "tm.Measure", ms: dict, bench: dict, etf: Optional[dict], at) -> Optional[float]:
    if metric.endswith("_30d") and metric.startswith("theme.basket_rel_"):
        return m_.basket(ms, bench, 30, at)
    if metric.endswith("_7d") and metric.startswith("theme.basket_rel_"):
        return m_.basket(ms, bench, 7, at)
    if metric == "theme.breadth_30d":
        return m_.breadth(ms, bench, at)
    if metric == "theme.volume_ratio_7v30":
        return m_.volume(ms, bench, at)
    if metric == "theme.etf_rel_spy_30d" and etf:
        return tm.rel_td(etf, bench, 30, at)
    return None


def _theme_data(conn, theme: dict):
    m_ = tm.measure_of(theme)
    mem = tm.members(conn, theme["id"])
    ids = [m["coingecko_id"] for m in mem]
    etf = tm.etf_of(theme) if m_.stocks else None
    series = tm.load_series(conn, ids + [m_.bench] + (["us:" + etf] if etf else []))
    bench = series.get(m_.bench, {})
    ms = {i: series.get(i, {}) for i in ids if i != m_.bench}
    return m_, ms, bench, (series.get("us:" + etf) if etf else None)


def history(conn, theme: dict, metric: str, days: int = HISTORY_DAYS) -> list[float]:
    """The metric's daily readings over the last `days` days the benchmark
    traded, oldest first (the loose check's history)."""
    m_, ms, bench, etf = _theme_data(conn, theme)
    out = []
    for d in _days(bench, None, days):
        v = reading_at(metric, m_, ms, bench, etf, d)
        if v is not None:
            out.append(float(v))
    return out


def watchable(conn, theme: dict) -> list[dict]:
    """The code-built list a draft may choose from: each metric with today's
    reading and its 90 day mean and spread."""
    market = "stocks" if (theme.get("market") or "crypto") == "stocks" else "crypto"
    m_, ms, bench, etf = _theme_data(conn, theme)
    days = _days(bench, None, HISTORY_DAYS)
    out = []
    for metric in WATCHABLE[market]:
        if metric == "theme.etf_rel_spy_30d" and not etf:
            continue
        hist = [float(v) for v in (reading_at(metric, m_, ms, bench, etf, d) for d in days) if v is not None]
        if not hist:
            continue
        mean, sd = figures.stats(hist)
        out.append({"metric": metric, "label": figures.metric_label(metric), "unit": unit_of(metric), "today": hist[-1],
                    "mean_90d": mean, "sd_90d": sd, "history": hist})
    return out


def _round_for(metric: str, v: float) -> float:
    if metric == "theme.volume_ratio_7v30":
        return round(v, 2)
    if metric == "theme.breadth_30d":
        return float(5 * math.floor(v / 5))
    return float(math.floor(v))


def propose(w: dict, market: str) -> tuple[Optional[dict], Optional[str]]:
    """One condition for a watched metric: a floor with room under today's
    reading and within reach of its history, the template's claim, then the
    two checks. (condition, None) or (None, why it was refused)."""
    metric, today, mean, sd = w["metric"], w["today"], w["mean_90d"], w["sd_90d"]
    room = max(1.5 * sd, ROOM.get((metric, market), 0.0))
    t = today - room
    if sd > 0:
        t = max(t, mean - 2.5 * sd)  # never further from its history than it can reach
    if metric == "theme.volume_ratio_7v30":
        t = min(t, 0.8)
    t = _round_for(metric, t)
    unit = w["unit"]
    spec = {"metric": metric, "op": "lt", "threshold": t, "unit": unit, "value_at_freeze": today}
    if figures.breaches("lt", today, t):
        return None, f"no room: today's {figures.value(today, unit)} already breaks a floor of {figures.value(t, unit)}"
    loose = figures.loose_reason(spec, w.get("history"))
    if loose:
        return None, loose
    claim = template_claim(metric, "lt", t, unit)
    severity = SEVERITY.get(metric, "watch")
    return {**spec, "claim": claim, "severity": severity,
            "persistence": {"consecutive_checks": 5 if severity == "structural" else 3},
            "room": round(today - t, 4)}, None


def conditions_for(conn, theme: dict, chosen: list[str]) -> tuple[list[dict], list[dict]]:
    """The conditions for the metrics a draft chose (only from watchable),
    and those refused with why."""
    market = "stocks" if (theme.get("market") or "crypto") == "stocks" else "crypto"
    by = {w["metric"]: w for w in watchable(conn, theme)}
    kept, refused = [], []
    for metric in chosen:
        w = by.get(metric)
        if w is None:
            refused.append({"metric": metric, "why": "not on the list built in code, or no reading yet"})
            continue
        c, why = propose(w, market)
        if c is None:
            refused.append({"metric": metric, "why": why})
        else:
            kept.append(c)
    return kept, refused


def check(spec: dict, today: Optional[float], hist: Optional[list[float]]) -> list[str]:
    """The build's two checks on one hard condition: it has room against
    today's reading, and it can realistically fail."""
    out = []
    if today is not None and figures._num(spec.get("threshold")) is not None:
        hit = figures.breaches(spec.get("op") or "", float(today), float(spec["threshold"]), figures._spec_baseline(spec))
        if hit:
            out.append(f"it has no room: today's reading of {figures.value(float(today), unit_of(spec.get('metric') or ''))} already breaks it")
    loose = figures.loose_reason(spec, hist)
    if loose:
        out.append(loose[:1].lower() + loose[1:])
    return out

