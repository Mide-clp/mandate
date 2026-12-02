"""The synthesis claim check, shared by the bundle pipeline and the
workflow stage runner: a report may cite only claims the researchers
produced (by claim_id); any other is dropped and named in unknowns."""
from __future__ import annotations

from typing import Any, Iterable


def claim_ids_in(obj: Any) -> set[str]:
    """Every claim_id anywhere in a JSON-like value (the stage outputs a
    synthesis stage depends on)."""
    out: set[str] = set()
    stack = [obj]
    while stack:
        cur = stack.pop()
        if isinstance(cur, dict):
            cid = cur.get("claim_id")
            if isinstance(cid, str) and cid:
                out.add(cid)
            stack.extend(cur.values())
        elif isinstance(cur, (list, tuple)):
            stack.extend(cur)
    return out


def drop_unknown_claims(report: dict[str, Any], known: Iterable[str]) -> list[str]:
    """Remove the report's claims whose claim_id is not in known, note them
    in unknowns, and return their ids. Claims with no id are kept (the
    schema allows them; they cite nothing the researchers made)."""
    known = set(known)
    bad = [c["claim_id"] for c in report.get("claims", []) if c.get("claim_id") and c["claim_id"] not in known]
    if bad:
        report["claims"] = [c for c in report["claims"] if not c.get("claim_id") or c["claim_id"] in known]
        report.setdefault("unknowns", []).append(f"synthesis cited unknown claim ids, dropped: {', '.join(bad)}")
    return bad
