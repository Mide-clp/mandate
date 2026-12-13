"""Why a deep dive runs now, in code, for the analysts' first turn.

A deep dive queued again (the re-research trigger, the daily review's
escalation, a watchlist add, a retry) used to start blind: the trigger and
its reason sat in jobs.subject and never reached the task text, so a re-run
did not know why it was queued or what the last report said (audit, 22 Oct
2026). This block says both, from stored rows only, at no AI cost:

  Why this deep dive: the trigger in words, with its detail (the breached
  thesis condition and its reading, the fact pack change, the review's
  escalation line).
  The last deep dive on this asset: its date, call, confidence and value
  word, and how that call has played out so far (retro_outcomes), each
  horizon with its excess return. Not its prose: the analysts work from new
  evidence, and say what changed since.
"""
from __future__ import annotations

import json
from typing import Any

TRIGGER_WORDS = {
    "signoff": "you approved it at sign-off",
    "watchlist": "you asked for it from a watchlist",
    "list_add": "it was added to a list that researches on add",
    "portfolio": "you asked for it from the book",
    "retry": "a retry of an earlier deep dive",
    "rerearch": "the re-research trigger queued it again",
    "portfolio_review": "the daily portfolio review escalated it",
}

ESCALATION_WORDS = {
    "no_research": "no deep dive was on file",
    "thesis_broken": "its thesis broke",
    "thesis_tripping": "a thesis condition is tripping",
    "thesis_out_of_date": "newer research disagrees with the thesis it holds",
    "material_filing": "a material filing landed",
    "large_move": "the price made a large move",
    "research_old": "the last research is old",
}


def _subject_of(job: dict[str, Any]) -> dict[str, Any]:
    s = job.get("subject")
    if isinstance(s, str):
        try:
            s = json.loads(s or "{}")
        except ValueError:
            s = {}
    return s if isinstance(s, dict) else {}


def _day(v: Any) -> str:
    return str(v)[:10] if v else "an unknown date"


def _rerearch_detail(conn, job_id: str, reason: str) -> str:
    row = conn.execute("select reason, detail, created_at from rerearch_log where job_id = %s order by id desc limit 1",
                       (job_id,)).fetchone()
    if not row:
        return ""
    detail = row["detail"] or {}
    if isinstance(detail, str):
        detail = json.loads(detail or "{}")
    if (row["reason"] or reason) == "thesis_breach":
        pred = None
        if detail.get("thesis_id") and detail.get("predicate_id"):
            pred = conn.execute("""select claim, severity, last_value from thesis_predicate
                                   where thesis_id = %s and predicate_id = %s""",
                                (detail["thesis_id"], detail["predicate_id"])).fetchone()
        if pred:
            read = f" (last reading {pred['last_value']})" if pred.get("last_value") else ""
            return f"a {pred['severity']} condition of its active thesis was breached: \"{pred['claim']}\"{read}."
        return "a condition of its active thesis was breached."
    if (row["reason"] or reason) == "note_condition_broken":
        if detail.get("sentence"):
            limit = f" (limit {detail['limit']})" if detail.get("limit") else ""
            read = f"; the number read was {detail['reading']}" if detail.get("reading") else ""
            return f"a condition of its daily note broke: \"{detail['sentence']}\"{limit}{read}."
        return "a condition of its daily note broke."
    if (row["reason"] or reason) == "facts_changed":
        diff = detail.get("diff")
        if isinstance(diff, dict) and diff:
            keys = ", ".join(sorted(diff)[:6])
            return f"its fact pack changed ({keys})."
        return "its fact pack changed."
    return ""


def _escalation_detail(conn, job_id: str, reason: str) -> str:
    row = conn.execute("select reason, detail from portfolio_escalations where job_id = %s order by created_at desc limit 1",
                       (job_id,)).fetchone()
    word = ESCALATION_WORDS.get((row or {}).get("reason") or reason, (row or {}).get("reason") or reason or "")
    if not word:
        return ""
    extra = f" ({row['detail']})" if row and row.get("detail") else ""
    return f"{word}{extra}."


def why_line(conn, job: dict[str, Any]) -> str:
    """One line: why this deep dive runs now. "" for a first deep dive with
    no trigger recorded (the scout's own pick)."""
    s = _subject_of(job)
    trigger = (s.get("trigger") or "").strip()
    reason = (s.get("reason") or "").strip()
    if not trigger:
        return ""
    words = TRIGGER_WORDS.get(trigger, f"trigger {trigger}")
    detail = ""
    try:
        if trigger == "rerearch":
            detail = _rerearch_detail(conn, str(job["id"]), reason)
        elif trigger == "portfolio_review":
            detail = _escalation_detail(conn, str(job["id"]), reason)
    except Exception:  # context only: a missing row never fails the dive
        detail = ""
    if not detail and reason:
        detail = ESCALATION_WORDS.get(reason, reason.replace("_", " ")) + "."
    return f"Why this deep dive runs now: {words}" + (f"; {detail}" if detail else ".")


def last_report_line(conn, subject_id: str | None, before_job_created: Any = None, anchored: bool = False) -> str:
    """The newest earlier report on this asset and how its call played out,
    or "" when this is the first. anchored: the dive is a re-research, whose
    earlier conclusions stand unless new evidence changes them
    (worker.anchor), so it is not told to leave the old call behind."""
    if not subject_id:
        return ""
    row = conn.execute(
        """select r.id::text, r.created_at, r.direction, r.confidence, r.value_word
           from reports r where r.subject_id = %s and (%s::timestamptz is null or r.created_at < %s::timestamptz)
           order by r.created_at desc limit 1""", (subject_id, before_job_created, before_job_created)).fetchone()
    if not row:
        return ""
    conf = f"{float(row['confidence']):.2f}" if row.get("confidence") is not None else "not set"
    value = f", value word {row['value_word']}" if row.get("value_word") else ""
    line = (f"The last deep dive on this asset ({_day(row['created_at'])}) called it {row.get('direction') or 'with no direction'}, "
            f"confidence {conf}{value}.")
    outs = conn.execute(
        """select horizon_days, excess_return_pct, direction_correct, benchmark from retro_outcomes
           where report_id = %s order by horizon_days""", (row["id"],)).fetchall()
    if outs:
        bits = []
        for o in outs:
            ex = o.get("excess_return_pct")
            verdict = {True: "right", False: "wrong"}.get(o.get("direction_correct"), "not judged")
            bits.append(f"{o['horizon_days']} days {float(ex):+.1f}% against {o.get('benchmark') or 'the benchmark'} ({verdict})"
                        if ex is not None else f"{o['horizon_days']} days not priced")
        line += " Since then: " + "; ".join(bits) + "."
    else:
        line += " No horizon of that call has been graded yet."
    if anchored:
        return line + " Say what changed since then, from new evidence; where nothing new changes it, the old call stands."
    return line + " Say what changed since then, from new evidence; do not restate the old call."


def block(conn, job: dict[str, Any], subject_id: str | None) -> str:
    """The why-now block for the task text and the final review; "" when
    there is nothing to say."""
    if conn is None:
        return ""
    try:
        anchored = (_subject_of(job).get("trigger") or "") == "rerearch"
        lines = [x for x in (why_line(conn, job), last_report_line(conn, subject_id, job.get("created_at"), anchored)) if x]
    except Exception:
        return ""
    return "\n".join(lines)
