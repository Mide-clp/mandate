"""Thesis worker jobs: the fact pack, the predicate check, the thesis
build and the book review.

    store     thesis tables on psycopg (create, adopt, accept, record_breach, override_breach)
    engine    research, compile, freeze validation, the 30 day cooldown
    monitor   read_metric with an injectable evaluator, evaluate_predicate, the soft judge
    review    weigh_book, gather_position (36 hour pack reuse), one ranking call
    llm       the model caller every call goes through (policy order, ledger rows)
    grounding live web evidence, behind MANDATE_RESEARCH_THESIS_GROUNDING

`dispatch(conn, job)` runs one job of kind fact_pack, predicate_check,
thesis_build or book_review and closes its run through db.finish_run with
every model response's ledger row.
"""
from __future__ import annotations

import json
import time
import traceback
from datetime import datetime, timedelta, timezone
from typing import Any

from ..facts import book as _book
from ..facts import llm as _llm

KINDS = ("fact_pack", "predicate_check", "thesis_build", "book_review")
VERSIONS = {"fact_pack": "fact-pack-v1", "predicate_check": "thesis-monitor-v1",
            "thesis_build": "thesis-engine-v1", "book_review": "book-review-v1"}
PACK_MAX_AGE_HOURS = 36


def _subject(job: dict) -> dict:
    s = job.get("subject")
    if isinstance(s, str):
        s = json.loads(s or "{}")
    return s or {}


def held_portfolio(conn, subject_id: str) -> str | None:
    """The portfolio holding a subject (the largest open position), or None."""
    row = conn.execute("""select portfolio_id::text from portfolio_positions where subject_id = %s and status = 'open'
                          order by invested desc limit 1""", (subject_id,)).fetchone()
    return row["portfolio_id"] if row else None


def _jsonable(v: Any) -> Any:
    return json.loads(json.dumps(v, default=str))


def store_pack(conn, subject_id: str, pack: dict, run_id: str | None = None) -> dict:
    """Upsert subject_facts and append a fact_pack_runs row whose `changed`
    says whether the trigger hash moved, with the field level diff."""
    from ..facts.hash import trigger_diff

    prev = conn.execute("select fact_pack, trigger_hash from subject_facts where subject_id = %s", (subject_id,)).fetchone()
    old_pack = prev["fact_pack"] if prev else None
    changed = prev is None or prev["trigger_hash"] != pack.get("trigger_hash")
    diff = trigger_diff(old_pack, pack) if changed else {}
    body = json.dumps(_jsonable(pack))
    with conn.transaction():
        conn.execute(
            """insert into subject_facts (subject_id, fact_pack, fact_hash, trigger_hash, built_at, build_seconds, coverage, failures)
               values (%s, %s, %s, %s, now(), %s, %s, %s)
               on conflict (subject_id) do update set fact_pack = excluded.fact_pack, fact_hash = excluded.fact_hash,
                   trigger_hash = excluded.trigger_hash, built_at = now(), build_seconds = excluded.build_seconds,
                   coverage = excluded.coverage, failures = excluded.failures""",
            (subject_id, body, pack.get("fact_hash") or "", pack.get("trigger_hash") or "", pack.get("build_seconds"),
             json.dumps(_jsonable(pack.get("coverage") or {})), json.dumps(_jsonable(pack.get("failures") or []))))
        conn.execute("""insert into fact_pack_runs (subject_id, run_id, fact_hash, trigger_hash, changed, diff)
                        values (%s, %s, %s, %s, %s, %s)""",
                     (subject_id, run_id, pack.get("fact_hash") or "", pack.get("trigger_hash") or "", changed, json.dumps(_jsonable(diff))))
    return {"changed": changed, "diff": diff}


def stored_pack(conn, subject_id: str, max_age_hours: float = PACK_MAX_AGE_HOURS) -> dict | None:
    row = conn.execute("""select fact_pack from subject_facts where subject_id = %s
                          and built_at > now() - make_interval(hours => %s)""", (subject_id, int(max_age_hours))).fetchone()
    return row["fact_pack"] if row else None


# ---- the jobs ----

def run_fact_pack(conn, job: dict, caller, run_id: str) -> dict:
    from ..facts.pack import build_fact_pack

    s = _subject(job)
    sid = s.get("subject_id") or job.get("subject_id")
    if not sid:
        raise ValueError("fact_pack needs subject.subject_id")
    portfolio_id = s.get("portfolio_id") or held_portfolio(conn, sid)
    pack = build_fact_pack(portfolio_id, sid)
    stored = store_pack(conn, sid, pack, run_id)
    return {"subject_id": sid, "portfolio_id": portfolio_id, "fact_hash": pack.get("fact_hash"),
            "trigger_hash": pack.get("trigger_hash"), "coverage": pack.get("coverage"),
            "failures": len(pack.get("failures") or []), "changed": stored["changed"], "diff": stored["diff"]}


def run_predicate_check(conn, job: dict, caller, run_id: str) -> dict:
    from . import monitor

    s = _subject(job)
    sid = s.get("subject_id") or job.get("subject_id")

    def ctx_for(thesis: dict):
        pack = stored_pack(conn, thesis["subject_id"])
        return {"metric_evaluator": monitor.pack_evaluator(pack)} if pack else None

    return monitor.run_daily_pass(sid, ctx_for)


def run_thesis_build(conn, job: dict, caller, run_id: str) -> dict:
    from . import engine

    s = _subject(job)
    sid = s.get("subject_id") or job.get("subject_id")
    if not sid:
        raise ValueError("thesis_build needs subject.subject_id")
    portfolio_id = s["portfolio_id"] if "portfolio_id" in s else held_portfolio(conn, sid)
    # Re-research output is proposed until accepted; a manual build is active.
    status = s.get("status") or ("proposed" if s.get("reason") in ("fact_change", "predicate_trip") else "active")
    out = engine.build_thesis_blocking(portfolio_id, sid, int(s.get("horizon_months") or 12),
                                       user_reason=s.get("user_reason"), force=bool(s.get("force")),
                                       use_grounding=True, persist=True, status=status, report_id=s.get("report_id"))
    if out.get("ok") and out.get("fact_pack") is None:
        pack = stored_pack(conn, sid, 1)
        if pack is None and (out.get("thesis") or {}).get("fact_pack"):
            store_pack(conn, sid, out["thesis"]["fact_pack"], run_id)
    return {k: v for k, v in out.items() if k not in ("fact_pack", "corpus")}


def run_book_review(conn, job: dict, caller, run_id: str) -> dict:
    from . import review

    s = _subject(job)
    pid = s.get("portfolio_id")
    if not pid:
        raise ValueError("book_review needs subject.portfolio_id")
    return review.review_book_blocking(pid, persist=True, run_id=run_id, with_research=s.get("with_research", True))


# After a thesis build. A build that failed only because its draft leaned on
# metrics the fact pack cannot read today (every offence the availability
# kind: "UNAVAILABLE TODAY", "could not be evaluated today") is tried once
# more on its own: the compile prompt now offers only metrics with a live
# reading (ONDS, 13 Oct 2026), so the same build is expected to pass. Any
# other failure stands and shows as failed on the asset's thesis block and
# in What needs you. A retry never retries. Then the next scope the
# research trigger asked for (subject.then) is queued, one build at a time.
AVAILABILITY_MARKS = ("unavailable today", "could not be evaluated today")


def availability_failure(result: Any) -> bool:
    """The failure was only metrics the fact pack could not read today."""
    if not isinstance(result, dict) or result.get("ok") is not False or result.get("stage") != "freeze":
        return False
    offences = [str(o).lower() for o in (result.get("offences") or [])]
    return bool(offences) and all(any(m in o for m in AVAILABILITY_MARKS) for o in offences)


def follow_up(conn, job: dict, result: Any, ok: bool) -> str | None:
    """Queue what comes after a finished thesis build: its one retry, else
    the next scope; the new job's id or None."""
    from .. import db

    s = _subject(job)
    sid = s.get("subject_id") or job.get("subject_id")
    if not sid:
        return None
    if conn.execute("""select 1 from jobs where kind = 'thesis_build' and subject_id = %s and status in ('queued', 'running') and id <> %s""",
                    (sid, job["id"])).fetchone():
        return None  # another build is already on its way; it decides what follows
    then = list(s.get("then") or [])
    base = {k: v for k, v in s.items() if k not in ("then", "retry_of")}
    if not ok and availability_failure(result) and not s.get("retry_of"):
        body, why = {**base, "retry_of": str(job["id"])}, "retry"
        if then:
            body["then"] = then
    elif then:
        body = {k: v for k, v in base.items() if k not in ("prior_version", "rebuild_of", "force", "status", "portfolio_id")}
        body.update(then[0])
        why = "next scope"
        if then[1:]:
            body["then"] = then[1:]
    else:
        return None
    row = conn.execute("""insert into jobs (kind, subject, priority, subject_id, queued_by) values ('thesis_build', %s, %s, %s, %s) returning id::text""",
                       (json.dumps(body, default=str), job.get("priority") or 2, sid, job.get("queued_by"))).fetchone()
    db.emit(conn, "thesis.queued", "subject", sid, {"job_id": row["id"], "after_job_id": str(job["id"]), "reason": why,
                                                    "report_id": body.get("report_id"), "portfolio_id": body.get("portfolio_id")},
            actor="Scheduler")
    return row["id"]


RUNNERS = {"fact_pack": run_fact_pack, "predicate_check": run_predicate_check,
           "thesis_build": run_thesis_build, "book_review": run_book_review}


def _follow(conn, job: dict, result: Any, ok: bool) -> None:
    try:
        follow_up(conn, job, result, ok)
    except Exception as exc:  # the build is recorded; what follows it never breaks the job
        print(f"thesis follow up after {job.get('id')}: {type(exc).__name__}: {exc}", flush=True)


def dispatch(conn, job: dict) -> None:
    """Run one thesis job end to end: bind the book and the model
    caller, open a run, do the work, close the run with its ledger rows."""
    from .. import db
    from ..models import ProviderUnavailable, is_provider_outage
    from .llm import Caller

    kind = job.get("kind")
    if kind not in RUNNERS:
        raise ValueError(f"thesis.dispatch does not handle job kind {kind!r}")
    s = _subject(job)
    sid = s.get("subject_id") or job.get("subject_id")
    caller = Caller(conn)
    model = caller.models("compile") or "none"
    run_id = db.start_run(conn, job["id"], model, VERSIONS[kind], sid)
    btok, ltok = _book.bind(_book.Book(conn)), _llm.bind(caller)
    from ..loops import ledger_sink
    sink = ledger_sink(conn, run_id, "other")  # rows land as each call returns
    sink.__enter__()
    started = time.time()
    try:
        result = RUNNERS[kind](conn, job, caller, run_id)
        ok = not (isinstance(result, dict) and result.get("ok") is False and result.get("stage") not in ("cooldown",))
        report = {"kind": kind, "result": _jsonable(result), "calls": caller.calls, "seconds": round(time.time() - started, 1)}
        err = None if ok else str(result.get("error") or "failed")[:500]
        db.finish_run(conn, run_id, job["id"], "done" if ok else "failed", caller.rows, len(caller.rows) or 1,
                      report, err, job_status="done" if ok else "failed")
        if kind == "thesis_build":
            _follow(conn, job, result, ok)
    except ProviderUnavailable as exc:
        db.finish_run(conn, run_id, job["id"], "failed", caller.rows, len(caller.rows) or 1, None, str(exc)[:500], job_status=None)
        db.requeue_job(conn, job["id"], 20, f"waiting: {exc}"[:500])
    except Exception as exc:
        err = f"{type(exc).__name__}: {exc}"[:500]
        traceback.print_exc()
        if is_provider_outage(err):
            db.finish_run(conn, run_id, job["id"], "failed", caller.rows, len(caller.rows) or 1, None, err, job_status=None)
            db.requeue_job(conn, job["id"], 20, "waiting: provider outage")
        else:
            db.finish_run(conn, run_id, job["id"], "failed", caller.rows, len(caller.rows) or 1, None, err, job_status="failed")
            if kind == "thesis_build":
                _follow(conn, job, None, False)
    finally:
        sink.__exit__(None, None, None)
        _llm.unbind(ltok)
        _book._CURRENT.reset(btok)
