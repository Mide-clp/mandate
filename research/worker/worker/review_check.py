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


def offences(report: dict[str, Any], known: Iterable[str]) -> list[str]:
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
    return out


def note(report: dict[str, Any], gaps: list[str]) -> None:
    """Record the check on the report: review_check, and the gaps in unknowns."""
    report["review_check"] = {"ok": not gaps, "offences": gaps}
    if gaps:
        unknowns = list(report.get("unknowns") or [])
        unknowns += [f"Final review check: {g}" for g in gaps if f"Final review check: {g}" not in unknowns]
        report["unknowns"] = unknowns
