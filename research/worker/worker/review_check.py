"""The final review's scenario check, in code.

Each of bear, base and bull must carry a horizon, an implied change, at
least one dated catalyst, the bundle claims it rests on, and where its
probability came from (audit, 22 Oct 2026: 51 of 64 bull cases named no
date, window or event). The probabilities must sum to 1. Unknown claim ids
are dropped first, as the report's own claims are. The check never asks for
a direction: a neutral report with three well formed scenarios passes.

synthesize() feeds the offences back once; a report still short of them
after that is kept, with the gaps named in unknowns and review_check, so the
research already paid for is not thrown away."""
from __future__ import annotations

import re
from typing import Any, Iterable

MONTHS = r"(jan|feb|mar|apr|may|jun|jul|aug|sep|sept|oct|nov|dec)[a-z]*\.?"
DATED = re.compile(
    r"(\b20\d\d-\d\d(-\d\d)?\b"                    # 2026-11-02, 2026-11
    r"|\b[QH][1-4]\s*20\d\d\b"                     # Q1 2027, H2 2026
    r"|\b" + MONTHS + r"\s+20\d\d\b"              # November 2026
    r"|\b\d{1,2}\s+" + MONTHS + r"\s+20\d\d\b"    # 2 Nov 2026
    r"|\b" + MONTHS + r"\s+\d{1,2},?\s+20\d\d\b"  # Nov 2, 2026
    r"|\bwithin\s+\d+\s+(day|week|month)s?\s+of\s+20\d\d-\d\d-\d\d\b)",
    re.I)
NAMES = ("bear", "base", "bull")


def dated(text: Any) -> bool:
    return bool(DATED.search(str(text or "")))


def drop_unknown_ids(report: dict[str, Any], known: Iterable[str]) -> list[str]:
    """Remove scenario and catalyst claim ids that are not bundle claims;
    returns the ids dropped."""
    known = set(known)
    dropped: list[str] = []
    for sc in report.get("scenarios") or []:
        ids = sc.get("evidence_claim_ids") or []
        sc["evidence_claim_ids"] = [i for i in ids if i in known]
        dropped += [i for i in ids if i not in known]
        for cat in sc.get("catalysts") or []:
            cids = cat.get("claim_ids") or []
            cat["claim_ids"] = [i for i in cids if i in known]
            dropped += [i for i in cids if i not in known]
    return dropped


def basis_key(text: Any, keys: Iterable[str]) -> str:
    """The value basis a target names (longest key first: fdv_fees before
    fees), or ''. The same rule as the engine's scoring.basisKey."""
    t = str(text or "").lower()
    for k in sorted(keys, key=lambda k: (-len(k), k)):
        if re.search(r"(^|[^a-z_])" + re.escape(k) + r"($|[^a-z_])", t):
            return k
    return ""


def target_offences(scs: list[dict[str, Any]], bases: list[dict[str, Any]] | None) -> list[str]:
    """With value bases, each case needs a price target naming one, in
    order bear, base, bull; [] when they pass or there are no bases."""
    keys = [b.get("key") for b in (bases or []) if b.get("key")]
    if not keys:
        return []
    out: list[str] = []
    by = {sc.get("name"): sc for sc in scs}
    for n in NAMES:
        sc = by.get(n) or {}
        t = sc.get("price_target_usd")
        if not isinstance(t, (int, float)) or t <= 0:
            out.append(f"{n}: price_target_usd is missing (its price at the end of its horizon, worked from value_bases)")
        elif not basis_key(sc.get("target_basis"), keys):
            out.append(f"{n}: target_basis must start with the value_bases key it rests on ({', '.join(keys)}), "
                       "then the multiple and the figure it is applied to")
    ts = [by.get(n, {}).get("price_target_usd") for n in NAMES]
    if all(isinstance(t, (int, float)) and t > 0 for t in ts) and not ts[0] <= ts[1] <= ts[2]:
        out.append("the price targets must run bear at most base at most bull")
    out += echo_offences(ts, bases or [])
    return out


ECHO_BAND, FAR = 0.05, 0.20


def echo_offences(ts: list, bases: list[dict[str, Any]]) -> list[str]:
    """Every case at today's price while a basis puts the coin far from it:
    the cases echo the price instead of the bases (8 Dec, SOL: fees at the
    peers' median gave $150, the cases sat at $59.8 +/- 2%)."""
    price, far = None, []
    for b in bases:
        imp, mine, med = b.get("implied_price_usd"), b.get("coin_multiple"), b.get("peer_median")
        if not all(isinstance(x, (int, float)) and x > 0 for x in (imp, mine, med)):
            continue
        price = price or imp * mine / med
        if abs(med / mine - 1) > FAR:
            far.append(f"{b.get('key')} puts it at {imp:.4g}")
    if not price or not far or not all(isinstance(t, (int, float)) and t > 0 for t in ts):
        return []
    if all(abs(t / price - 1) <= ECHO_BAND for t in ts):
        return [f"every case sits within {ECHO_BAND:.0%} of today's price ({price:.4g}) while the bases do not "
                f"({'; '.join(far)}): set at least one case from a basis at its peers' median, or say in that case's "
                "target_basis why the market should keep pricing it away from its peers"]
    return []


def offences(report: dict[str, Any], known: Iterable[str], bases: list[dict[str, Any]] | None = None) -> list[str]:
    """What the scenarios lack, one sentence each; [] when they pass."""
    drop_unknown_ids(report, known)
    out: list[str] = []
    scs = report.get("scenarios") or []
    names = [sc.get("name") for sc in scs]
    if sorted(names) != sorted(NAMES):
        out.append(f"scenarios must be exactly one bear, one base and one bull; got {', '.join(map(str, names)) or 'none'}")
    total = sum(float(sc.get("probability") or 0) for sc in scs)
    if scs and abs(total - 1) > 0.02:
        out.append(f"the scenario probabilities sum to {total:.2f}; they must sum to 1")
    for sc in scs:
        n = sc.get("name") or "a scenario"
        if sc.get("horizon_days") is None:
            out.append(f"{n}: horizon_days is missing (how many days this scenario takes to play out)")
        if sc.get("implied_change_pct") is None:
            out.append(f"{n}: implied_change_pct is missing (the rough move against the benchmark over its horizon)")
        cats = sc.get("catalysts") or []
        if not any(dated(c.get("when")) and str(c.get("event") or "").strip() for c in cats):
            out.append(f"{n}: needs at least one catalyst with an event and a dated when (a date, a month, a quarter, "
                       "or a window counted from a date)")
        if not sc.get("evidence_claim_ids"):
            out.append(f"{n}: evidence_claim_ids must name at least one bundle claim this scenario rests on")
        if not str(sc.get("probability_basis") or "").strip():
            out.append(f"{n}: probability_basis must say where the probability comes from (the base rate and each adjustment)")
    return out + target_offences(scs, bases)


def note(report: dict[str, Any], gaps: list[str]) -> None:
    """Record the check on the report: review_check, and the gaps in unknowns."""
    report["review_check"] = {"ok": not gaps, "offences": gaps}
    if gaps:
        unknowns = list(report.get("unknowns") or [])
        unknowns += [f"Final review check: {g}" for g in gaps if f"Final review check: {g}" not in unknowns]
        report["unknowns"] = unknowns
