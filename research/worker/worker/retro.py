"""The retro of a closed position: the job the core's exit transaction
enqueues (kind retro) when a position goes to zero. It grades the trade
against the thesis it was bought on, from numbers already in the database:
no AI call, no fetch, no spend. One position_retros row per job.

Verdict, from the return over the hold and the thesis direction of the
newest report written before the position opened (or, failing that, before
it closed):

    undervalued  right when the return is above +FLAT_PCT, wrong below -FLAT_PCT
    overvalued   right when the return is below -FLAT_PCT, wrong above +FLAT_PCT
    neutral      right inside the flat band, wrong outside it
    any          flat inside the band for a directional thesis
    no report    no_thesis
"""
from __future__ import annotations

import json
from typing import Any

from . import db

FLAT_PCT = 5.0


def grade(direction: str | None, return_pct: float | None) -> str:
    if not direction:
        return "no_thesis"
    if return_pct is None:
        return "flat"
    inside = abs(return_pct) <= FLAT_PCT
    if direction == "neutral":
        return "right" if inside else "wrong"
    if inside:
        return "flat"
    up = return_pct > 0
    if direction == "undervalued":
        return "right" if up else "wrong"
    if direction == "overvalued":
        return "wrong" if up else "right"
    return "no_thesis"


def _num(v: Any) -> float | None:
    try:
        return float(v) if v is not None else None
    except (TypeError, ValueError):
        return None


def run_retro(conn, job: dict[str, Any]) -> None:
    s = job["subject"] if isinstance(job["subject"], dict) else json.loads(job["subject"])
    subject_id = s.get("subject_id") or job.get("subject_id")
    entry, exit_ = _num(s.get("entry_avg")), _num(s.get("exit_avg"))
    return_pct = (exit_ - entry) / entry * 100 if entry and exit_ is not None else None
    report = None
    if subject_id:
        report = conn.execute(
            """select id::text, direction from reports where subject_id = %s and created_at <= coalesce(%s::timestamptz, now())
               order by created_at desc limit 1""", (subject_id, s.get("opened_at"))).fetchone()
        if report is None:
            report = conn.execute(
                """select id::text, direction from reports where subject_id = %s and created_at <= coalesce(%s::timestamptz, now())
                   order by created_at desc limit 1""", (subject_id, s.get("closed_at"))).fetchone()
    direction = report["direction"] if report else None
    verdict = grade(direction, return_pct)
    with conn.transaction():
        conn.execute(
            """insert into position_retros (job_id, subject_id, portfolio_id, thesis_id, report_id, name, entry_avg, exit_avg,
                   realized, return_pct, hold_days, opened_at, closed_at, direction, verdict, predicate_states)
               values (%s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s)
               on conflict (job_id) do nothing""",
            (job["id"], subject_id, s.get("portfolio_id"), s.get("thesis_id"), report["id"] if report else None, s.get("name"),
             entry, exit_, _num(s.get("realized")), return_pct, _num(s.get("hold_days")), s.get("opened_at"), s.get("closed_at"),
             direction, verdict, json.dumps(s.get("predicate_states") or [])))
        conn.execute("update jobs set status = 'done', finished_at = now(), error = null where id = %s", (job["id"],))
    # routing only (no verb): a retro is a record, not a decision for you
    db.emit(conn, "retro.position", "subject", subject_id or str(job["id"]),
            {"subject_id": subject_id, "subject": s.get("name"), "verdict": verdict, "direction": direction,
             "return_pct": return_pct, "realized": _num(s.get("realized")), "hold_days": _num(s.get("hold_days"))},
            actor="Retro")
