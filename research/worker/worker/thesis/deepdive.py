"""The deep dive a thesis build rests on, and what changed against the
version before it.

ONDS, 13 Oct 2026: the deep dive concluded overvalued, with Q2 gross margin
down to 43.1% from 53.1%, the share count up from 69.9M to 570.6M and a GAAP
profit made of a $404.8M non-cash warrant gain, while the standing thesis
(10 Aug) still argued hold on a 9.77 target. The build only linked the
report's id; it never read it. Now the newest report is read and handed to
both passes as the primary evidence, and the build records, in code, what
changed against the previous version in the same scope ("What changed since
v2"): the research it rests on, the stance, the targets, the conviction, the
confidence and the conditions. The compile stays blind to the earlier
version itself; the comparison is made after the freeze, never prompted.
"""
from __future__ import annotations

import json
from datetime import datetime
from typing import Any, Optional

from . import store

MAX_CLAIMS = 14
CLAIM_CHARS = 280


def _iso(v: Any) -> Any:
    return v.isoformat() if hasattr(v, "isoformat") else v


def _day(v: Any) -> str:
    """'13 Oct 2026' from a datetime or an ISO string."""
    if isinstance(v, str):
        try:
            v = datetime.fromisoformat(v.replace("Z", "+00:00"))
        except ValueError:
            return v[:10]
    if hasattr(v, "strftime"):
        return f"{v.day} {v.strftime('%b %Y')}"
    return ""


def load_deep_dive(report_id: Optional[str]) -> Optional[dict]:
    """The report with its researcher's output (call, valuation, scenarios)
    and the claims of its whole deep dive, newest evidence first; None when
    there is no report or it cannot be read."""
    if not report_id:
        return None
    try:
        conn = store._conn()
        row = conn.execute(
            """select p.id::text as id, p.created_at, p.summary, p.thesis, p.counter_thesis, p.confidence, p.direction,
                      p.horizon_days, p.value_word, p.value_gap_pct, p.value_low_pct, p.value_high_pct, p.value_anchor_usd,
                      p.risks, p.run_id::text as run_id, p.bundle_id::text as bundle_id, r.report as output
               from reports p left join runs r on r.id = p.run_id where p.id = %s""", (report_id,)).fetchone()
        if not row:
            return None
        out = dict(row)
        output = out.pop("output") or {}
        if isinstance(output, str):
            output = json.loads(output or "{}")
        for k in ("benchmark", "valuation", "scenarios", "invalidation", "what_market_misses"):
            out[k] = output.get(k)
        claims = conn.execute(
            """select distinct on (coalesce(e.claim_id, e.id::text)) e.claim_id, e.role, e.component, e.claim, e.source_url,
                      e.published_at, e.supports, e.reliability
               from evidence e
               where e.run_id = %s or e.run_id in (select id from runs where bundle_id = %s)
               order by coalesce(e.claim_id, e.id::text), e.id""", (out["run_id"], out["bundle_id"])).fetchall()
        rank = {"official": 0, "primary": 1, "secondary": 2}
        claims = sorted((dict(c) for c in claims), key=lambda c: (rank.get(c.get("reliability") or "", 3), str(c.get("claim_id") or "")))
        out["claims"] = claims
        out["claim_count"] = len(claims)
        out["created_at"] = _iso(out["created_at"])
        for k in ("confidence", "value_gap_pct", "value_low_pct", "value_high_pct", "value_anchor_usd"):
            if out.get(k) is not None:
                out[k] = float(out[k])
        return out
    except Exception as exc:  # a thesis without its report is still a thesis; it just says so
        print(f"deep dive {report_id} could not be read: {type(exc).__name__}: {exc}", flush=True)
        return None


def _pct(v: Any) -> str:
    try:
        return f"{float(v):+.0f}%"
    except (TypeError, ValueError):
        return "n/a"


def render_deep_dive(dd: Optional[dict]) -> str:
    """The deep dive as both passes read it."""
    if not dd:
        return ("THE NEWEST DEEP DIVE: none on file for this asset. Work from the fact pack and "
                "the corpus, and say in the body that no deep dive informed this version.")
    bench = dd.get("benchmark") or "its benchmark"
    lines = [f"THE NEWEST DEEP DIVE, PRIMARY EVIDENCE: Mandate's own research on this asset, written "
             f"{_day(dd.get('created_at'))} from {dd.get('claim_count', 0)} sourced claims. It read the filings and "
             "sources itself, so its dated figures are newer than anything in the corpus where they differ."]
    call = f"  Call: {dd.get('direction') or 'none'} against {bench}"
    if dd.get("horizon_days"):
        call += f" within {dd['horizon_days']} days"
    if dd.get("confidence") is not None:
        call += f", chance it is right {dd['confidence']:.2f}"
    lines.append(call + ".")
    if dd.get("value_word"):
        v = f"  Value verdict: {dd['value_word']}, gap {_pct(dd.get('value_gap_pct'))}"
        if dd.get("value_anchor_usd") and dd.get("value_low_pct") is not None and dd.get("value_high_pct") is not None:
            a = float(dd["value_anchor_usd"])
            v += (f", value range {a * (1 + dd['value_low_pct'] / 100):.2f} to {a * (1 + dd['value_high_pct'] / 100):.2f} "
                  f"around a price of {a:.2f}")
        lines.append(v + ".")
    for label, key in (("Summary", "summary"), ("Its thesis", "thesis"), ("The case against", "counter_thesis"),
                       ("What the market misses", "what_market_misses"), ("What would prove it wrong", "invalidation")):
        if dd.get(key):
            lines.append(f"  {label}: {str(dd[key]).strip()}")
    val = dd.get("valuation") or {}
    if isinstance(val, dict):
        for label, key in (("Measured in", "value_measured_in"), ("Fair value basis", "fair_value_basis"),
                           ("What the price implies", "market_implied"), ("Gap", "gap"), ("Supply and dilution", "horizon_adjusted_supply")):
            if val.get(key):
                lines.append(f"  {label}: {str(val[key]).strip()}")
    for sc in dd.get("scenarios") or []:
        if not isinstance(sc, dict):
            continue
        move = sc.get("implied_change_pct")
        extra = f", move {_pct(move)} against {bench}" if move is not None else ""
        if sc.get("implied_value"):
            extra += f", value {sc['implied_value']}"
        prob = sc.get("probability")
        prob_txt = f" {float(prob) * 100:.0f}%" if isinstance(prob, (int, float)) else ""
        lines.append(f"  Scenario {sc.get('name')}{prob_txt}{extra}: {sc.get('assumption') or ''}".rstrip())
    claims = dd.get("claims") or []
    if claims:
        lines.append(f"  Claims it rests on, the {min(len(claims), MAX_CLAIMS)} most reliable of {len(claims)}:")
        for c in claims[:MAX_CLAIMS]:
            text = str(c.get("claim") or "").strip().replace("\n", " ")
            if len(text) > CLAIM_CHARS:
                text = text[:CLAIM_CHARS - 3].rstrip() + "..."
            when = f", published {c['published_at'][:10]}" if c.get("published_at") else ""
            side = "" if c.get("supports", True) else " (against)"
            lines.append(f"  - [{c.get('component') or c.get('role') or 'claim'}{side}] {text} ({c.get('source_url') or 'no url'}{when})")
    lines.append("  Use it: build the thesis on this research. Where your stance differs from its call, say so in the body "
                 "and why, in one paragraph. Cite its figures with their source and date; the fact pack stays the ground "
                 "truth for the predicates and the valuation arithmetic.")
    return "\n".join(lines)


# ---- what changed ----

def prior_version(subject_id: Optional[str], portfolio_id) -> Optional[dict]:
    """The version a new build follows in the same scope: the active one,
    else the newest. With its targets and conditions."""
    if not subject_id:
        return None
    try:
        conn = store._conn()
        row = conn.execute(
            """select t.id::text as id, t.version, t.status, t.stance, t.conviction, t.confidence, t.headline, t.valuation,
                      t.report_id::text as report_id, t.created_at, p.created_at as report_at, p.direction as report_direction
               from thesis t left join reports p on p.id = t.report_id
               where t.subject_id = %s and t.portfolio_id is not distinct from %s
               order by (t.status = 'active') desc, t.version desc limit 1""", (subject_id, portfolio_id)).fetchone()
        if not row:
            return None
        out = dict(row)
        if isinstance(out.get("valuation"), str):
            out["valuation"] = json.loads(out["valuation"] or "null")
        preds = conn.execute("select predicate_id, claim, spec from thesis_predicate where thesis_id = %s order by id", (out["id"],)).fetchall()
        out["predicates"] = [dict(p) for p in preds]
        return out
    except Exception as exc:
        print(f"prior thesis for {subject_id} could not be read: {type(exc).__name__}: {exc}", flush=True)
        return None


def _num(v: Any) -> Optional[float]:
    try:
        return None if v is None else float(v)
    except (TypeError, ValueError):
        return None


def _money(v: Optional[float]) -> str:
    return "none" if v is None else f"{v:.2f}"


def _pred_key(p: dict) -> str:
    spec = p.get("spec") if isinstance(p.get("spec"), dict) else p
    metric = (spec or {}).get("metric")
    return f"{metric}|{(spec or {}).get('op')}" if metric else str(p.get("predicate_id") or p.get("id") or p.get("claim"))


def what_changed(prior: Optional[dict], new: dict, dd: Optional[dict]) -> Optional[dict]:
    """What a new version changes against the one before it in the same
    scope, in plain lines; None when there was none. `new` is the payload
    the engine writes (stance, conviction, confidence, valuation,
    predicates)."""
    if not prior:
        return None
    v = prior.get("version")
    lines: list[str] = []
    # the research it rests on
    if dd:
        call = dd.get("direction") or "no call"
        bench = dd.get("benchmark")
        gap = f", value gap {_pct(dd['value_gap_pct'])}" if dd.get("value_gap_pct") is not None else ""
        before = (f"version {v} rested on the {_day(prior['report_at'])} deep dive ({prior.get('report_direction') or 'no call'})"
                  if prior.get("report_id") and prior.get("report_at") else f"version {v} rested on no deep dive")
        if prior.get("report_id") == dd.get("id"):
            before = f"version {v} rested on the same deep dive"
        lines.append(f"Research: built on the {_day(dd.get('created_at'))} deep dive ({call}{' against ' + bench if bench else ''}{gap}); {before}.")
    # stance and conviction
    old_s, new_s = (prior.get("stance") or "none"), (new.get("stance") or "none")
    lines.append(f"Stance: {old_s} to {new_s}." if old_s != new_s else f"Stance: still {new_s}.")
    oc, nc = prior.get("conviction"), new.get("conviction")
    if oc is not None and nc is not None and oc != nc:
        lines.append(f"Conviction: {oc} to {nc} of 5.")
    if (prior.get("confidence") or "") != (new.get("confidence") or "") and prior.get("confidence") and new.get("confidence"):
        lines.append(f"Confidence in the evidence: {prior['confidence']} to {new['confidence']}.")
    # targets
    ov, nv = prior.get("valuation") or {}, new.get("valuation") or {}
    om, nm = _num(ov.get("target_mid")), _num(nv.get("target_mid"))
    if om is not None or nm is not None:
        if om is not None and nm is not None and abs(om - nm) < 0.005:
            lines.append(f"Mid target: still {_money(nm)} a share.")
        else:
            line = f"Mid target: {_money(om)} to {_money(nm)} a share"
            lo, nlo, hi, nhi = _num(ov.get("target_low")), _num(nv.get("target_low")), _num(ov.get("target_high")), _num(nv.get("target_high"))
            if (lo, hi) != (nlo, nhi) and (lo is not None or nlo is not None):
                line += f" (range {_money(lo)} to {_money(hi)} before, {_money(nlo)} to {_money(nhi)} now)"
            if nm is None:
                line += "; the new version could not ground a target"
            lines.append(line + ".")
    # conditions
    old_p = {_pred_key(p): p for p in prior.get("predicates") or []}
    new_p = {_pred_key(p): p for p in new.get("predicates") or []}
    kept = [k for k in new_p if k in old_p]
    added = [new_p[k] for k in new_p if k not in old_p]
    dropped = [old_p[k] for k in old_p if k not in new_p]
    if old_p or new_p:
        bits = [f"kept {len(kept)}", f"dropped {len(dropped)}", f"added {len(added)}"]
        line = f"Conditions: {', '.join(bits)}"
        if added:
            line += "; new: " + "; ".join(str(p.get("claim") or "").rstrip(".") for p in added[:3])
        if dropped:
            line += "; gone: " + "; ".join(str(p.get("claim") or "").rstrip(".") for p in dropped[:3])
        lines.append(line + ".")
    return {"since_version": v, "since_date": str(_iso(prior.get("created_at")) or "")[:10], "since_headline": prior.get("headline"),
            "lines": [ln.replace("\u2014", ",").replace("\u2013", " to ") for ln in lines]}
