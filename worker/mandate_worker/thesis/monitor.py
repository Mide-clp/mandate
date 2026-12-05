"""Carried from crypto-research-harness worker/worker/thesis/monitor.py.

Predicate evaluation and the daily pass over a coin's active thesis, run as
the worker job kind predicate_check; the core queues one a coin a day.

No AI runs here for a hard predicate. It names a metric from the closed
registry in mandate_worker.facts, the registry returns a number, and this
module compares it to the threshold the thesis committed to when it was
written. A soft predicate is judged from searched evidence by the bound
model caller, against the rubric written with the thesis.

The three rules that make this trustworthy, in order of importance:

1. Absence of data is not evidence. A metric that cannot be read makes the
   predicate `unevaluable`. It never breaches, and it never resets a trip
   streak that was already building.
2. Persistence before breach. A predicate that compares true is `tripping`,
   not breached. It only breaches once it has tripped on
   `consecutive_checks` separate daily checks and at least `min_hours` have
   passed since the first of them.
3. how_met is written by code from the evaluation trace, never by a model.

A predicate is counted at most once per UTC day, so a second pass on the
same day re-reads the metric but cannot manufacture a breach.

What changed: there is no database here. The pass reads the active theses
from the core (GET /internal/thesis/active) and posts each thesis's results
in one call (POST /internal/thesis/theses/{id}/checks), which also writes
the readings of the note's conditions. A condition's trip streak (its first
trip and the time of each counted check) is stored on its row, in place of
the harness's trip events. The locked trade conditions and the evening
schedule are gone (Mandate holds nothing; the core schedules the pass).
"""
import json
import logging
import math
from datetime import datetime, timedelta, timezone

from . import figures as _figures
from ..facts import llm as _llm

log = logging.getLogger("mandate.thesis.monitor")

# Used only when a predicate arrives with no persistence block. Persistence is
# mandatory in the spec, so this is a floor rather than a normal path.
DEFAULT_PERSISTENCE = {"consecutive_checks": 3, "min_hours": 0}

COMPARISON_OPS = ("lt", "lte", "gt", "gte", "eq", "ne", "pct_change_lt", "pct_change_gt")

_OP_PHRASE = {
    "lt": "below",
    "lte": "at or below",
    "gt": "above",
    "gte": "at or above",
    "eq": "equal to",
    "ne": "different from",
    "pct_change_lt": "a fall past",
    "pct_change_gt": "a rise past",
}

_facts_cache = {"mod": None}


# ---------------------------------------------------------------------------
# Time helpers
# ---------------------------------------------------------------------------

def _utcnow() -> datetime:
    return datetime.now(timezone.utc)


def _iso(dt: datetime) -> str:
    return dt.astimezone(timezone.utc).strftime("%Y-%m-%dT%H:%M:%S.000Z")


def _parse_iso(value) -> datetime | None:
    """Tolerant ISO parse. Returns None rather than raising, since a bad
    timestamp must never stop an evaluation."""
    if value in (None, ""):
        return None
    if isinstance(value, datetime):
        return value if value.tzinfo else value.replace(tzinfo=timezone.utc)
    try:
        s = str(value).strip().replace("Z", "+00:00")
        dt = datetime.fromisoformat(s)
        return dt if dt.tzinfo else dt.replace(tzinfo=timezone.utc)
    except (ValueError, TypeError):
        return None


def _same_utc_day(a, b: datetime) -> bool:
    da = _parse_iso(a)
    if da is None:
        return False
    return da.astimezone(timezone.utc).date() == b.astimezone(timezone.utc).date()


def _fmt_ts(value) -> str:
    dt = _parse_iso(value)
    if dt is None:
        return str(value)
    dt = dt.astimezone(timezone.utc)
    return f"{dt.day} {dt.strftime('%b')} {dt.strftime('%H:%M')}"


# ---------------------------------------------------------------------------
# Value formatting for how_met
# ---------------------------------------------------------------------------

def _fmt_number(value) -> str:
    if isinstance(value, bool):
        return "true" if value else "false"
    if not isinstance(value, (int, float)):
        return str(value)
    a = abs(value)
    if a >= 1_000_000_000:
        return f"{value / 1_000_000_000:.2f}B"
    if a >= 1_000_000:
        return f"{value / 1_000_000:.1f}M"
    if a >= 1_000:
        return f"{value:,.0f}"
    if a >= 1:
        return f"{value:,.2f}".rstrip("0").rstrip(".")
    return f"{value:.4f}".rstrip("0").rstrip(".")


def _fmt_value(value, unit: str | None) -> str:
    """Render a metric value the way the breach record should read it."""
    if value is None:
        return "no reading"
    u = (unit or "").lower()
    if isinstance(value, bool):
        return "true" if value else "false"
    if not isinstance(value, (int, float)):
        return str(value)
    if u in ("usd", "$", "dollars"):
        return f"${_fmt_number(value)}"
    if u in ("pct", "percent", "%", "pct_change", "percentage"):
        return f"{value:.2f}".rstrip("0").rstrip(".") + "%"
    if u in ("days", "day"):
        n = _fmt_number(value)
        return f"{n} day" if str(n) == "1" else f"{n} days"
    if u in ("count", "articles", "prs", "n"):
        return _fmt_number(value)
    if u in ("score", "ratio", "x", "index"):
        return _fmt_number(value)
    return _fmt_number(value)


# ---------------------------------------------------------------------------
# The metric registry, imported lazily
# ---------------------------------------------------------------------------

def _facts_module():
    """Import mandate_worker.facts on first use and cache it.

    Imported lazily and never at module scope so the monitor still loads, and
    every predicate still degrades to `unevaluable` rather than crashing, if the
    registry is missing or itself fails to import.
    """
    if _facts_cache["mod"] is not None:
        return _facts_cache["mod"]
    try:
        from ..facts import pack as thesis_facts
    except Exception as e:
        log.warning("metric registry unavailable: %s", e)
        return None
    _facts_cache["mod"] = thesis_facts
    return thesis_facts


def metric_registry() -> dict:
    mod = _facts_module()
    if mod is None:
        return {}
    return getattr(mod, "METRIC_REGISTRY", {}) or {}


def _blank_reading(error: str) -> dict:
    return {"value": None, "unit": None, "source": None, "as_of": None,
            "ok": False, "error": error}


def read_metric(name: str, ticker: str, params: dict, ctx: dict) -> dict:
    """Call the registry for one metric. Always returns a reading dict, never
    raises. {value, unit, source, as_of, ok, error}."""
    if not name:
        return _blank_reading("predicate names no metric")

    # A caller may inject its own evaluator, which is how a prebuilt fact pack
    # gets reused instead of every predicate re-fetching the same numbers.
    injected = (ctx or {}).get("metric_evaluator")
    if callable(injected):
        try:
            res = injected(name, ticker, params or {}, ctx or {})
        except Exception as e:
            return _blank_reading(f"injected evaluator raised: {e}")
        return _normalise_reading(res, name)

    mod = _facts_module()
    if mod is None:
        return _blank_reading("metric registry not available "
                              "(mandate_worker.facts is not importable)")
    registry = getattr(mod, "METRIC_REGISTRY", {}) or {}
    if name not in registry:
        return _blank_reading(f"metric {name!r} is not in the registry")
    fn = getattr(mod, "evaluate_metric", None)
    if not callable(fn):
        return _blank_reading("thesis_facts.evaluate_metric is missing")
    try:
        res = fn(name, ticker, params or {}, ctx or {})
    except Exception as e:
        log.warning("metric %s for %s raised: %s", name, ticker, e)
        return _blank_reading(f"metric raised: {e}")
    return _normalise_reading(res, name)


def _normalise_reading(res, name: str) -> dict:
    if not isinstance(res, dict):
        return _blank_reading(f"metric {name!r} returned {type(res).__name__}, expected dict")
    out = {
        "value": res.get("value"),
        "unit": res.get("unit"),
        "source": res.get("source"),
        "as_of": res.get("as_of"),
        "ok": bool(res.get("ok", res.get("value") is not None)),
        "error": res.get("error"),
    }
    # Some metrics hand back their own baseline for the pct_change ops.
    if "baseline" in res:
        out["baseline"] = res.get("baseline")
    if out["value"] is None and not out["error"]:
        out["error"] = f"metric {name!r} returned no value"
    return out


# ---------------------------------------------------------------------------
# Comparison
# ---------------------------------------------------------------------------

def _as_float(x) -> float:
    if isinstance(x, bool):
        return 1.0 if x else 0.0
    return float(x)


def compare(value, op: str, threshold, baseline=None) -> tuple[bool, dict]:
    """Apply one comparison operator. Raises ValueError when the comparison
    cannot honestly be made, which the caller turns into `unevaluable`."""
    if op not in COMPARISON_OPS:
        raise ValueError(f"unknown comparison op {op!r}")
    if threshold is None:
        raise ValueError("predicate has no threshold")

    if op in ("eq", "ne"):
        if isinstance(value, (int, float)) and isinstance(threshold, (int, float)) \
                and not isinstance(value, bool) and not isinstance(threshold, bool):
            same = math.isclose(float(value), float(threshold), rel_tol=1e-9, abs_tol=1e-12)
        else:
            same = value == threshold
        return (same if op == "eq" else not same), {"compared_value": value}

    if op in ("pct_change_lt", "pct_change_gt"):
        if baseline is None:
            raise ValueError("a pct_change op needs a baseline, none was supplied")
        try:
            base = _as_float(baseline)
            cur = _as_float(value)
        except (TypeError, ValueError):
            raise ValueError("pct_change needs numeric value and baseline")
        if base == 0:
            raise ValueError("pct_change baseline is zero")
        pct = (cur - base) / abs(base) * 100.0
        thr = _as_float(threshold)
        hit = pct < thr if op == "pct_change_lt" else pct > thr
        return hit, {"compared_value": pct, "baseline": base, "pct_change": pct}

    try:
        v = _as_float(value)
        t = _as_float(threshold)
    except (TypeError, ValueError):
        raise ValueError(f"op {op!r} needs a numeric value, got {value!r}")
    hit = {"lt": v < t, "lte": v <= t, "gt": v > t, "gte": v >= t}[op]
    return hit, {"compared_value": v}


# ---------------------------------------------------------------------------
# how_met, built in code from the trace
# ---------------------------------------------------------------------------

def build_how_met(spec: dict, ticker: str, value, unit, timestamps: list[str],
                  required_checks: int, first_trip_at, breached_on) -> str:
    """The sentence the breach record leads with. Section 6 of the design doc.

    Names the metric, the observed value, the threshold, how many consecutive
    checks it took and the exact timestamps of each one. Every part of it comes
    from what the monitor actually recorded.
    """
    metric = spec.get("metric") or spec.get("id") or "the metric"
    op = spec.get("op") or "lt"
    threshold = spec.get("threshold")
    phrase = _OP_PHRASE.get(op, op)
    subject = (spec.get("params") or {}).get("chain") \
        or (spec.get("params") or {}).get("slug") or ticker

    if op in ("pct_change_lt", "pct_change_gt"):
        observed = f"moved {_fmt_value(value, 'pct')}"
        bar = f"the {_fmt_value(threshold, 'pct')} bar"
    else:
        observed = f"read {_fmt_value(value, unit)}"
        bar = f"the {_fmt_value(threshold, unit)} threshold"

    n = len(timestamps) or required_checks
    start = _parse_iso(first_trip_at) or _parse_iso(timestamps[0] if timestamps else None)
    end = _parse_iso(breached_on) or _utcnow()
    hours = int(round((end - start).total_seconds() / 3600)) if start else 0
    when = ", ".join(_fmt_ts(t) for t in timestamps) if timestamps else _fmt_ts(breached_on)

    check_word = "check" if n == 1 else "checks"
    return (f"{metric} for {subject} {observed}, {phrase} {bar}, "
            f"on {n} consecutive daily {check_word} spanning {hours} hours ({when}).")


# ---------------------------------------------------------------------------
# The evaluator
# ---------------------------------------------------------------------------

SOFT_JUDGE_SYSTEM = (
    "You decide whether a specific, named event has actually happened. You are "
    "not forecasting and not giving an opinion on the investment. You read the "
    "supplied evidence and answer one question: does the evidence show the event "
    "occurred, judged strictly against the rubric? Absence of evidence is not "
    "evidence that it happened. You never use an em dash or an en dash."
)

SOFT_JUDGE_RULES = """Answer with a single JSON object, no prose outside it.

{{
  "occurred": true or false,
  "confidence": "high", "medium" or "low",
  "sources_confirming": integer, how many DISTINCT sources in the evidence
                        report it, 0 if none,
  "evidence": "the specific fact and its date, quoted or closely paraphrased,
               or an explicit statement that the evidence does not show it",
  "reasoning": "one or two sentences applying the rubric"
}}

THE STANDARD IS STRICT, AND THE DEFAULT IS false.

1. The rubric decides, not your general knowledge. It names what counts and
   what explicitly does not. Something that resembles the event but fails the
   rubric is false.
2. {confirm} distinct sources are required to answer true. If fewer report it,
   answer false and say so in evidence.
3. Old news is not new news. The event must be dated on or after {since}.
   Anything earlier was already known when the thesis was written.
4. If the evidence is silent, thin or only speculative, answer false with low
   confidence. Saying a fatal condition was met when it was not would mark a
   sound thesis broken in public, which is the worst outcome here.

THE CLAIM BEING MONITORED: {claim}

This claim is written as the thing that should REMAIN TRUE. You are detecting
its violation, described here: {event}

THE RUBRIC: {rubric}
"""


def _soft_evidence(ticker: str, spec: dict, ctx: dict) -> dict:
    """Search the queries the thesis wrote for this predicate.

    Through grounding.grounded_search: live search when it is switched on,
    else the dated headlines Google News gives for each query.
    """
    injected = (ctx or {}).get("soft_evidence")
    if callable(injected):
        try:
            return injected(ticker, spec, ctx)
        except Exception as exc:
            return {"ok": False, "error": f"injected evidence gatherer raised: {exc}", "text": ""}

    queries = [q for q in (spec.get("search_queries") or []) if str(q).strip()][:4]
    if not queries:
        return {"ok": False, "error": "the predicate names no search queries", "text": ""}
    from . import grounding as br

    prompt = (
        f"Today is {_utcnow().strftime('%d %B %Y')}. Search for recent, factual reporting "
        f"on {ticker} relating to each of these:\n"
        + "\n".join(f"  - {q}" for q in queries)
        + "\n\nReport only what you find, with dates and outlets. State plainly if you "
          "find nothing on a point. Do not speculate, do not give investment advice, "
          "and do not draw a conclusion. Facts and dates only."
    )
    try:
        out = br.grounded_search(prompt, label=f"{ticker} soft predicate", queries=queries,
                                 since=str((ctx or {}).get("thesis_created_at") or "")[:10] or None)
    except Exception as exc:
        return {"ok": False, "error": f"grounded search failed: {exc}", "text": ""}
    if not out.get("brief"):
        return {"ok": False, "error": out.get("reason") or "no grounded evidence returned",
                "text": "", "mode": out.get("mode")}
    return {"ok": True, "text": out["brief"], "sources": out.get("sources") or [],
            "mode": out.get("mode")}


def judge_soft_predicate(predicate: dict, ticker: str, ctx: dict) -> dict:
    """Did the adverse event this predicate watches for actually happen?

    Two passes: the evidence is searched, then the bound model judges it
    strictly against the rubric. Returns {ok, occurred, ...}; ok False means
    unevaluable, which never breaches and never resets a streak.
    """
    spec = predicate.get("spec") if isinstance(predicate.get("spec"), dict) else predicate
    claim = predicate.get("claim") or spec.get("claim") or ""
    rubric = (spec.get("judge_rubric") or "").strip()
    if not rubric:
        return {"ok": False, "error": "the predicate carries no judge rubric"}

    # One verdict per condition per pass, so the same question is never
    # paid for twice.
    cache = (ctx or {}).get("soft_cache")
    key = soft_key(ticker, claim, spec)
    if isinstance(cache, dict) and key in cache:
        return dict(cache[key], reused=True)
    verdict = _judge_soft(spec, claim, rubric, ticker, ctx)
    if isinstance(cache, dict) and verdict.get("ok"):
        cache[key] = verdict
    return verdict


def soft_key(ticker: str, claim: str, spec: dict) -> str:
    """What makes two soft conditions the same question: the asset, the
    claim, the rubric and the searches."""
    return json.dumps([str(ticker or "").upper(), str(claim or "").strip(), (spec.get("judge_rubric") or "").strip(),
                       [str(q) for q in (spec.get("search_queries") or [])], spec.get("confirm_sources") or 1], sort_keys=True)


def _judge_soft(spec: dict, claim: str, rubric: str, ticker: str, ctx: dict) -> dict:

    evidence = _soft_evidence(ticker, spec, ctx)
    if not evidence.get("ok"):
        return {"ok": False, "error": evidence.get("error") or "no evidence could be gathered"}

    injected = (ctx or {}).get("soft_judge")
    since = str(ctx.get("thesis_created_at") or "")[:10] or "the date the thesis was written"
    rules = SOFT_JUDGE_RULES.format(
        confirm=int(spec.get("confirm_sources") or 1),
        since=since, claim=claim,
        event=spec.get("breach_means") or "the claim above ceasing to be true",
        rubric=rubric,
    )
    prompt = f"{rules}\n\nTHE EVIDENCE:\n{evidence['text']}\n"

    if callable(injected):
        try:
            verdict = injected(prompt, spec, ctx)
        except Exception as exc:
            return {"ok": False, "error": f"injected judge raised: {exc}"}
    else:
        try:
            verdict = _llm.complete_json("classify", SOFT_JUDGE_SYSTEM, prompt, max_tokens=800,
                                         label=f"{ticker} soft judge {spec.get('id')}")
        except Exception as exc:
            log.warning("soft judge failed for %s/%s: %s", ticker, spec.get("id"), exc)
            return {"ok": False, "error": f"the judge call failed: {exc}"}

    if not isinstance(verdict, dict):
        return {"ok": False, "error": "the judge returned no object"}

    occurred = bool(verdict.get("occurred"))
    confirming = verdict.get("sources_confirming")
    try:
        confirming = int(confirming)
    except (TypeError, ValueError):
        confirming = None
    required_sources = int(spec.get("confirm_sources") or 1)
    # The corroboration bar is enforced here as well as in the prompt, because a
    # fatal condition must not turn on a model forgetting to count.
    if occurred and confirming is not None and confirming < required_sources:
        log.info("soft predicate %s claimed occurred on %s of %s sources, holding it back",
                 spec.get("id"), confirming, required_sources)
        occurred = False
        verdict["reasoning"] = (f"only {confirming} of {required_sources} required sources "
                                f"confirm it. {verdict.get('reasoning') or ''}").strip()

    return {
        "ok": True,
        "occurred": occurred,
        "confidence": str(verdict.get("confidence") or "low").lower(),
        "sources_confirming": confirming,
        "evidence": str(verdict.get("evidence") or "").strip() or None,
        "reasoning": str(verdict.get("reasoning") or "").strip() or None,
        "searched": evidence.get("mode"),
        "citations": [s.get("url") or s.get("uri") for s in (evidence.get("sources") or [])][:6],
    }


def _trip_timestamps(ctx: dict, thesis_id, predicate_id: str, since, now_iso_str: str) -> list[str]:
    """Every trip already on record for this streak, plus today's, so the
    breach record can name the exact check times. The streak's times are
    stored on the condition's row (trip_at) and handed in as trip_history."""
    supplied = (ctx or {}).get("trip_history")
    stamps: list[str] = []
    if isinstance(supplied, list):
        stamps = [str(s) for s in supplied]
    start = _parse_iso(since)
    if start is not None:
        stamps = [t for t in stamps if (_parse_iso(t) or start) >= start]
    stamps = sorted(set(stamps))
    if now_iso_str not in stamps:
        stamps.append(now_iso_str)
    return stamps


def evaluate_predicate(predicate: dict, ticker: str, ctx: dict) -> dict:
    """Evaluate one predicate and return the full trace, including the state it
    should now be persisted with.

    `predicate` is a thesis_predicate row (spec plus the live trip state) or a
    bare spec dict for a first evaluation. `ctx` carries optional keys:
      now              datetime, overrides the clock
      thesis_id        the thesis the predicate belongs to
      trip_history     list of ISO timestamps of the streak's counted checks
      metric_evaluator callable, an injected registry
      baselines        {predicate_id: number} for the pct_change ops

    This function performs no writes. The caller persists what it returns.
    """
    ctx = ctx if isinstance(ctx, dict) else {}
    now = ctx.get("now") or _utcnow()
    if not isinstance(now, datetime):
        now = _parse_iso(now) or _utcnow()
    now_s = _iso(now)

    raw_spec = predicate.get("spec")
    spec = raw_spec if isinstance(raw_spec, dict) else predicate
    pid = str(predicate.get("predicate_id") or spec.get("id") or spec.get("predicate_id") or "")
    kind = predicate.get("kind") or spec.get("kind") or "hard"
    severity = predicate.get("severity") or spec.get("severity") or "watch"
    claim = predicate.get("claim") or spec.get("claim") or pid
    thesis_id = ctx.get("thesis_id") or predicate.get("thesis_id")

    prior_state = predicate.get("state") or "holding"
    prior_count = int(predicate.get("trip_count") or 0)
    first_trip_at = predicate.get("first_trip_at")
    last_checked_at = predicate.get("last_checked_at")

    persistence = spec.get("persistence") or {}
    required = int(persistence.get("consecutive_checks",
                                   DEFAULT_PERSISTENCE["consecutive_checks"]) or 1)
    min_hours = float(persistence.get("min_hours", DEFAULT_PERSISTENCE["min_hours"]) or 0)
    if not spec.get("persistence"):
        log.warning("predicate %s has no persistence block, defaulting to %s checks",
                    pid, required)

    metric = spec.get("metric")
    op = spec.get("op")
    threshold = spec.get("threshold")

    trace = {
        "predicate_id": pid,
        "kind": kind,
        "claim": claim,
        "severity": severity,
        "ticker": ticker,
        "spec": spec,
        "metric": metric,
        "op": op,
        "threshold": threshold,
        "persistence": {"consecutive_checks": required, "min_hours": min_hours},
        "prior_state": prior_state,
        "prior_trip_count": prior_count,
        "trip_count": prior_count,
        "first_trip_at": first_trip_at,
        "counted": False,
        "compared": None,
        "value": None,
        "unit": spec.get("unit"),
        "source": None,
        "as_of": None,
        "error": None,
        "reason": None,
        "state": prior_state,
        "breached": False,
        "untripped": False,
        "how_met": None,
        "checked_at": now_s,
    }

    if kind == "soft":
        # A soft predicate has no metric to read, so the judge supplies the
        # boolean the state machine needs. Everything after this point is then
        # shared with the hard path: the same daily trip counting, the same
        # persistence window, the same breach record. A soft watch is not a
        # weaker kind of condition, it just gets its answer from evidence
        # rather than arithmetic.
        verdict = judge_soft_predicate(predicate, ticker, ctx)
        trace["judge"] = verdict
        trace["source"] = "grounded search, judged against the rubric"
        trace["as_of"] = now_s
        if not verdict.get("ok"):
            trace["state"] = "unevaluable"
            trace["error"] = verdict.get("error") or "the predicate could not be judged"
            trace["reason"] = trace["error"]
            return trace
        hit = bool(verdict.get("occurred"))
        trace["value"] = "occurred" if hit else "not occurred"
        trace["unit"] = "event"
        trace["compared"] = hit
        trace["reason"] = verdict.get("reasoning")
        trace["evidence"] = verdict.get("evidence")
        reading = {"ok": True, "value": trace["value"]}
        detail: dict = {}
    else:
        reading = read_metric(metric, ticker, spec.get("params") or {}, ctx)
        trace["value"] = reading.get("value")
        trace["unit"] = reading.get("unit") or spec.get("unit")
        trace["source"] = reading.get("source")
        trace["as_of"] = reading.get("as_of")

        # Rule 1: no reading means unevaluable. Never a breach, never a reset.
        if not reading.get("ok") or reading.get("value") is None:
            trace["state"] = "unevaluable"
            trace["error"] = reading.get("error") or "metric returned no value"
            trace["reason"] = trace["error"]
            return trace

    baseline = spec.get("baseline")
    if baseline is None:
        baseline = (spec.get("params") or {}).get("baseline")
    if baseline is None:
        baseline = reading.get("baseline")
    if baseline is None:
        baseline = (ctx.get("baselines") or {}).get(pid)

    if kind != "soft":
        try:
            hit, detail = compare(reading["value"], op, threshold, baseline)
        except ValueError as e:
            trace["state"] = "unevaluable"
            trace["error"] = str(e)
            trace["reason"] = str(e)
            return trace
        except Exception as e:  # a broken predicate must not take the others down
            trace["state"] = "unevaluable"
            trace["error"] = f"comparison failed: {e}"
            trace["reason"] = trace["error"]
            return trace

        trace["compared"] = bool(hit)
        trace.update({k: v for k, v in detail.items() if k in ("baseline", "pct_change")})

    if not hit:
        # Rule: a false comparison resets the streak outright.
        trace["state"] = "holding"
        trace["trip_count"] = 0
        trace["first_trip_at"] = None
        trace["untripped"] = prior_state == "tripping" or prior_count > 0
        return trace

    # True. Count it, but at most once per UTC day, because persistence is
    # expressed in consecutive daily checks.
    counted = not _same_utc_day(last_checked_at, now)
    if counted:
        trace["trip_count"] = prior_count + 1
        if not first_trip_at:
            trace["first_trip_at"] = now_s
    trace["counted"] = counted
    trace["state"] = "tripping"

    first_dt = _parse_iso(trace["first_trip_at"])
    elapsed_h = (now - first_dt).total_seconds() / 3600.0 if first_dt else 0.0
    trace["hours_since_first_trip"] = round(elapsed_h, 2)

    if trace["trip_count"] >= required and elapsed_h >= min_hours:
        stamps = _trip_timestamps(ctx, thesis_id, pid, trace["first_trip_at"], now_s)
        trace["breached"] = True
        trace["state"] = "breached"
        trace["check_timestamps"] = stamps
        if kind == "soft":
            # There is no metric and no threshold to recite, so the record is
            # the evidence the judge acted on and how many sources carried it.
            judge = trace.get("judge") or {}
            n = len(stamps)
            trace["how_met"] = (
                f"{ticker}: {trace['claim']} no longer holds. "
                f"{judge.get('evidence') or 'the judge found the event reported'}. "
                f"Confirmed by {judge.get('sources_confirming') or 'an unstated number of'} "
                f"sources, judged {judge.get('confidence') or 'low'} confidence, on "
                f"{n} consecutive daily {'check' if n == 1 else 'checks'} "
                f"({', '.join(_fmt_ts(t) for t in stamps)})."
            )
        else:
            trace["how_met"] = build_how_met(
                spec, ticker, reading["value"], trace["unit"], stamps,
                required, trace["first_trip_at"], now_s,
            )
    else:
        why = []
        if trace["trip_count"] < required:
            why.append(f"{trace['trip_count']} of {required} consecutive checks")
        if elapsed_h < min_hours:
            why.append(f"{elapsed_h:.1f} of {min_hours} hours elapsed")
        trace["reason"] = "tripping, not yet breached: " + "; ".join(why)

    return trace


# ---------------------------------------------------------------------------
# Persisting one predicate's evaluation
# ---------------------------------------------------------------------------

def _breach_record(thesis: dict, trace: dict) -> dict:
    spec = trace.get("spec") if isinstance(trace.get("spec"), dict) else {}
    evidence = []
    for key in ("evidence_source", "evidence", "sources"):
        v = spec.get(key)
        if isinstance(v, str) and v:
            evidence.append(v)
        elif isinstance(v, list):
            evidence.extend([str(x) for x in v if x])
    if trace.get("source"):
        evidence.append(str(trace["source"]))
    return {
        "thesis_id": thesis["id"],
        "predicate_id": trace["predicate_id"],
        "claim_as_written": trace.get("claim"),
        "set_on": thesis.get("created_at"),
        "breached_on": trace.get("checked_at"),
        "observed": {"value": trace.get("value"), "unit": trace.get("unit")},
        "threshold": trace.get("threshold"),
        "metric": trace.get("metric"),
        "op": trace.get("op"),
        "how_met": trace.get("how_met"),
        "evidence": sorted(set(evidence)),
        "severity": trace.get("severity"),
        "persistence": trace.get("persistence"),
        "trip_count": trace.get("trip_count"),
        "first_trip_at": trace.get("first_trip_at"),
        "check_timestamps": trace.get("check_timestamps"),
        "as_of": trace.get("as_of"),
        "breach_means": spec.get("breach_means"),
    }


def _num_or_none(v):
    if isinstance(v, bool) or not isinstance(v, (int, float)):
        return None
    f = float(v)
    return None if math.isnan(f) or math.isinf(f) else f


def _check_row(thesis: dict, row: dict, trace: dict) -> dict:
    """One evaluation as the core stores it: the state, the streak, the
    reading, a plain line for the note's condition, the trace, and on a
    breach the permanent breach record. In the harness these were separate
    writes (state, trip and untrip events, record_breach)."""
    pid = trace["predicate_id"]
    state = trace["state"]
    stamps = [str(t) for t in (row.get("trip_at") or []) if t]
    if state == "unevaluable":
        # The streak survives intact: no counter and no time is changed.
        count, first = int(row.get("trip_count") or 0), row.get("first_trip_at")
    elif state == "holding":
        count, first, stamps = 0, None, []
    else:
        count, first = int(trace.get("trip_count") or 0), trace.get("first_trip_at")
        if trace.get("counted"):
            stamps = sorted(set(stamps + [trace["checked_at"]]))
    spec = trace.get("spec") if isinstance(trace.get("spec"), dict) else (row.get("spec") or {})
    needed = int(((spec.get("persistence") or {}).get("consecutive_checks")) or DEFAULT_PERSISTENCE["consecutive_checks"])
    value = _num_or_none(trace.get("value"))
    words = _figures.reading(pid, trace.get("kind") or row.get("kind") or "hard", spec, state,
                             trace.get("value") if value is None else value, trace.get("checked_at"),
                             trace.get("error") or trace.get("reason") or "", count, needed, at_word="when written")
    out = {"predicate_id": pid, "state": state, "trip_count": count, "value": value,
           "why": (trace.get("how_met") or words["words"]["line"] or "")[:600],
           "first_trip_at": first, "trip_at": stamps,
           "trace": {k: v for k, v in trace.items() if k != "spec"}}
    if trace.get("breached"):
        out["breach"] = _breach_record(thesis, trace)
    return out


def weekly_due(row: dict, now: datetime) -> tuple[bool, str]:
    """Whether a predicate is due today, and the next Monday (YYYY-MM-DD).
    Only a soft predicate whose spec says cadence weekly is ever not due: it
    is judged on Mondays (UTC), or whenever it was never judged or last
    judged 6 days ago or more."""
    spec = row.get("spec") if isinstance(row.get("spec"), dict) else row
    days_ahead = (7 - now.weekday()) % 7 or 7
    next_on = (now + timedelta(days=days_ahead)).strftime("%Y-%m-%d")
    if (row.get("kind") or spec.get("kind")) != "soft" or (spec.get("cadence") or "daily") != "weekly":
        return True, next_on
    if now.weekday() == 0:
        return True, next_on
    last = _parse_iso(row.get("last_checked_at"))
    if last is None or (now - last) >= timedelta(days=6):
        return True, next_on
    return False, next_on


def _evaluate_thesis_blocking(thesis: dict, ctx: dict | None = None, core=None) -> dict:
    """One full pass over one thesis (a row of the core's active list, with
    its predicates), posted to the core in one call when `core` is given."""
    ctx = dict(ctx or {})
    thesis_id = thesis["id"]
    ticker = ctx.get("ticker") or thesis.get("ticker") or thesis.get("mint")
    ctx.setdefault("thesis_id", thesis_id)
    # The soft judge only counts events dated after the thesis was written,
    # because anything earlier was already known when the claim was made.
    ctx.setdefault("thesis_created_at", thesis.get("created_at"))

    # The registry expects the context build_ctx produces: ticker,
    # asset_type, coingecko_id and the coin's identity.
    if "asset_type" not in ctx:
        mod = _facts_module()
        built = None
        if mod is not None and hasattr(mod, "build_ctx"):
            try:
                built = mod.build_ctx(None, thesis.get("mint") or ticker)
            except Exception:
                log.exception("build_ctx failed for %s, falling back to a bare context", ticker)
        if built:
            for key, value in built.items():
                ctx.setdefault(key, value)
            ticker = ctx.get("ticker") or ticker
        else:
            ctx.setdefault("ticker", ticker)
            ctx.setdefault("asset_type", None)
    now = ctx.get("now") or _utcnow()
    if not isinstance(now, datetime):
        now = _parse_iso(now) or _utcnow()
    ctx["now"] = now

    traces: list[dict] = []
    checks: list[dict] = []
    for row in thesis.get("predicates") or []:
        row = dict(row)
        if isinstance(row.get("spec"), str):
            row["spec"] = json.loads(row["spec"] or "{}")
        if isinstance(row.get("trip_at"), str):
            row["trip_at"] = json.loads(row["trip_at"] or "[]")
        pid = row.get("predicate_id")
        if row.get("state") == "breached":
            # A breach is a permanent record: nothing to re-decide or re-fetch.
            traces.append({"predicate_id": pid, "state": "breached", "skipped": True,
                           "claim": row.get("claim"), "severity": row.get("severity"),
                           "breached": False, "value": row.get("last_value"),
                           "trip_count": row.get("trip_count"),
                           "first_trip_at": row.get("first_trip_at"),
                           "checked_at": _iso(now), "reason": "already breached"})
            continue
        due, next_on = weekly_due(row, now)
        if not due:
            traces.append({"predicate_id": pid, "state": row.get("state"), "skipped": True,
                           "claim": row.get("claim"), "severity": row.get("severity"),
                           "breached": False, "value": row.get("last_value"),
                           "trip_count": row.get("trip_count"),
                           "first_trip_at": row.get("first_trip_at"),
                           "checked_at": _iso(now), "cadence": "weekly",
                           "reason": f"judged weekly, next on Monday {next_on}"})
            continue
        pctx = dict(ctx, trip_history=list(row.get("trip_at") or []))
        try:
            trace = evaluate_predicate(row, ticker, pctx)
        except Exception as e:  # rule 3: one broken predicate, not a broken thesis
            log.exception("predicate %s on thesis %s failed to evaluate", pid, thesis_id)
            trace = {"predicate_id": pid, "state": "unevaluable", "error": str(e), "kind": row.get("kind"),
                     "claim": row.get("claim"), "severity": row.get("severity"),
                     "breached": False, "checked_at": _iso(now), "value": None}
        traces.append(trace)
        checks.append(_check_row(thesis, row, trace))

    counts: dict[str, int] = {}
    for t in traces:
        counts[t.get("state", "unknown")] = counts.get(t.get("state", "unknown"), 0) + 1
    breaches = [t for t in traces if t.get("breached")]
    summary = {
        "thesis_id": thesis_id,
        "ticker": ticker,
        "checked_at": _iso(now),
        "predicates": len(traces),
        "states": counts,
        "breaches": [
            {"predicate_id": b["predicate_id"], "severity": b.get("severity"),
             "how_met": b.get("how_met")}
            for b in breaches
        ],
        "holds": not breaches and counts.get("breached", 0) == 0,
        "traces": traces,
        "checks": checks,
    }
    if core is not None and checks:
        summary["stored"] = core.post_checks(thesis_id, json.loads(json.dumps(checks, default=str)))
    return summary


# ---------------------------------------------------------------------------
# The pass
# ---------------------------------------------------------------------------

def run_daily_pass(core, mint: str | None = None, ctx_for=None) -> dict:
    """Evaluate every active thesis once (or those of one coin). A thesis
    that throws is logged and skipped, never allowed to end the pass.
    `ctx_for(thesis)` may return an injected context, which is how a stored
    fact pack replaces live metric reads."""
    soft_cache: dict = {}
    try:
        theses = core.active(mint or "")
    except Exception as e:
        log.error("could not list active theses: %s", e)
        return {"checked": 0, "failed": 0, "error": str(e)}
    results, failures = [], []
    for t in theses:
        try:
            ctx = dict((ctx_for(t) if ctx_for else None) or {})
            ctx["soft_cache"] = soft_cache
            results.append(_evaluate_thesis_blocking(t, ctx, core))
        except Exception as e:
            log.exception("thesis %s (%s) failed its check", t.get("id"), t.get("mint"))
            failures.append({"thesis_id": t.get("id"), "mint": t.get("mint"), "error": str(e)})
    breached = [b for r in results for b in r.get("breaches", [])]
    return {
        "checked": len(results),
        "failed": len(failures),
        "failures": failures,
        "breaches": breached,
        "results": [{k: v for k, v in r.items() if k not in ("traces", "checks")} for r in results],
        "finished_at": _iso(_utcnow()),
    }


def pack_evaluator(pack: dict):
    """A metric_evaluator reading a stored fact pack: hard predicates then
    cost no network. A metric the pack does not carry falls back to the
    live registry."""
    metrics = (pack or {}).get("metrics") or {}

    def evaluate(name: str, ticker: str, params: dict, ctx: dict) -> dict:
        res = metrics.get(name)
        if isinstance(res, dict) and not params:
            return res
        mod = _facts_module()
        if mod is None:
            return _blank_reading("metric registry not available")
        return mod.evaluate_metric(name, ticker, params or {}, {k: v for k, v in ctx.items() if k != "metric_evaluator"})

    return evaluate
