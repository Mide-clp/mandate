"""The Scout: a cheap single-shot verdict on a gated candidate that sets its
priority and, at 2 or above, either waits for the operator's sign-off
(deep_dive_signoff on, the default) or queues a research job. No agent loop."""
from __future__ import annotations

import json
from typing import Any

from pydantic import ValidationError

from . import calls, db, live
from . import deadline as job_deadline
from .loops import LoopResult, ledger_sink
from .models import ProviderUnavailable, choose, is_provider_outage, next_cheaper
from .schemas import ScoutVerdict, clean_labels, json_schema
from .oneshot import OneShotError, OneShotTimeout, complete

JOB_RETRY_MINUTES = 20


def _spec(kind: str | None = None):
    """The Scout's registry entry: prompt, task class and version
    (agents/scout.yaml; the version is name, file version and a hash of the
    prompt and schema, so a prompt change shows on every run). A stock gets
    the equity Scout (agents/scout_equity.yaml): the same verdict, framed
    as a research note on a listed company."""
    from .agents import load_registry
    reg = load_registry(overrides=False)
    if (kind or "").lower() == "stock" and "scout_equity" in reg:
        return reg["scout_equity"]
    return reg["scout"]


def _candidate(conn, candidate_id: str) -> dict[str, Any] | None:
    return conn.execute(
        """select id::text, kind, chain, identifier, name, symbol, url, feeds, seen_count, first_seen, last_seen,
                  signals, links, gate_passed, gate_result, gate_run_id::text, subject_id::text,
                  coalesce(labels, '{}') as labels, coalesce(reason, '') as reason
           from candidates where id = %s""", (candidate_id,)
    ).fetchone()


def _gate_evidence(conn, run_id: str | None) -> list[dict[str, Any]]:
    if not run_id:
        return []
    return conn.execute(
        "select component, claim, excerpt, supports, reliability from evidence where run_id = %s order by id", (run_id,)
    ).fetchall()


def _user_prompt(c: dict[str, Any], ev: list[dict[str, Any]]) -> str:
    if (c.get("kind") or "") == "stock":
        head = (f"Candidate: {c.get('name') or c.get('identifier')} (a US listed stock, ticker {c.get('identifier')}, "
                f"listing {str(c.get('chain') or 'not resolved').upper()})")
    else:
        head = f"Candidate: {c.get('name') or c.get('identifier')} (kind {c.get('kind')}, chain {c.get('chain')}, identifier {c.get('identifier')})"
    lines = [
        head,
        f"URL: {c.get('url') or 'none'}",
        f"Seen on feeds: {', '.join(c.get('feeds') or [])} ({c.get('seen_count')} sightings, first {c.get('first_seen')}, last {c.get('last_seen')})",
        f"Why a feed listed it: {c.get('reason') or 'not recorded'}",
        f"Labels from rules: {', '.join(c.get('labels') or []) or 'none'}",
        f"Signals: {json.dumps(c.get('signals') or {}, default=str)}",
        f"Links: {json.dumps(c.get('links') or {}, default=str)}",
        f"Gate passed: {c.get('gate_passed')}",
        "Gate evidence (one line per check):",
    ]
    for e in ev:
        mark = "PASS" if e["supports"] else "FAIL"
        lines.append(f"- [{mark}] {e['component']}: {e['claim']} ({e['reliability']}) {str(e['excerpt'])[:200]}")
    lines.append("Return the verdict JSON now.")
    return "\n".join(lines)


def run_scout(conn, job: dict[str, Any]) -> None:
    subject = job["subject"] if isinstance(job["subject"], dict) else json.loads(job["subject"])
    cand = _candidate(conn, subject["candidate_id"])
    if not cand:
        conn.execute("update jobs set status = 'failed', finished_at = now(), error = 'candidate gone' where id = %s", (job["id"],))
        return
    spec = _spec(cand.get("kind"))
    policy, kw = live.resolution(conn)
    try:
        choice = choose(spec.task_class, policy, **kw)
    except ProviderUnavailable as exc:
        db.requeue_job(conn, job["id"], JOB_RETRY_MINUTES, f"waiting: {exc}"[:500])
        return

    ev = _gate_evidence(conn, cand.get("gate_run_id"))
    prompt = _user_prompt(cand, ev)
    # The whole scout, every try and fallback included, ends well inside its
    # job limit (deadline.KIND_DEFAULTS) and the wall clock: on 11 Oct a
    # Gemini call that never answered left the session open for the reaper.
    budget = min(calls.scout_deadline_seconds(), max(job_deadline.limit_for("scout") - 30, calls.MIN_ATTEMPT_SECONDS))
    left = calls.Deadline(budget)
    while True:
        run_id = db.start_run(conn, job["id"], choice.model, spec.agent_version, cand.get("subject_id"),
                              provider=choice.provider, loop="single_shot")
        rows = []
        try:
            with ledger_sink(conn, run_id, "scout"):  # the call is in the ledger the moment it returns
                raw, rows = complete(choice, spec.system_prompt, prompt, schema=json_schema(spec.output_schema),
                                     kind="scout", deadline=left)
            verdict = ScoutVerdict.model_validate(raw)
        except (OneShotError, ValidationError, ValueError) as exc:
            rows = rows or getattr(exc, "rows", [])
            # a call that never answered says so in plain words; the rest keep the error's own name
            err = (str(exc) if isinstance(exc, OneShotTimeout) else f"{type(exc).__name__}: {exc}")[:500]
            if is_provider_outage(err):
                db.cool_provider(conn, choice.provider, err)
                db.finish_run(conn, run_id, job["id"], "failed", rows, len(rows) or 1, None, err, job_status=None)
                # No answer: the next AI in the operator's list for this task
                # takes it now, while the scout's time allows (the service
                # that missed is cooling, so it is not picked again).
                alt = None
                if isinstance(exc, OneShotTimeout) and left.allows():
                    alt = next_cheaper(spec.task_class, policy, choice, **kw)
                if alt is not None:
                    print(f"scout {job['id']}: {choice.provider}/{choice.model} did not answer; trying {alt.provider}/{alt.model}",
                          flush=True)
                    choice = alt
                    continue
                db.requeue_job(conn, job["id"], JOB_RETRY_MINUTES,
                               f"waiting: {err}"[:500] if isinstance(exc, OneShotTimeout) else "waiting: provider outage")
                return
            db.finish_run(conn, run_id, job["id"], "failed", rows, len(rows) or 1, None, err, job_status="failed")
            return
        break

    # the figure is the ledger's: the sum of this call's priced rows, null when unpriced
    total = LoopResult(None, len(rows), rows=rows).cost_usd
    cost = float(total) if total is not None else None
    report = verdict.model_dump() | {"usage": rows[-1].usage_raw if rows else {}, "model": choice.model,
                                     "version": spec.agent_version, "cost_usd": cost}
    # The Scout's labels replace the rule labels when it returned any (core labels.Merge); the asset gets them too.
    labels = merged_labels(cand.get("labels"), verdict.labels)
    # Sign-off (migration 0032): with deep_dive_signoff on, a find rated 2 or
    # more waits for the operator instead of queueing its deep dive; the core
    # narrates the wait with the deep dive's cost and the operator decides.
    signoff = verdict.priority >= 2 and live.signoff_on(conn)
    # A coin or stock a theme sent reaches sign-off
    # when the Scout rates it 1 too: the theme is the reason to look, and the
    # operator decides. Rated 0 it is still dropped; with sign-off off
    # nothing changes.
    from_theme = "theme" in (cand.get("feeds") or [])
    if from_theme and verdict.priority == 1 and live.signoff_on(conn):
        signoff = True
    if verdict.priority >= 2:
        status = "awaiting_signoff" if signoff else "picked"
    elif signoff:
        status = "awaiting_signoff"
    else:
        status = "scouted" if verdict.priority == 1 else "dropped"
    # The verdict, the candidate's new status and the research job land
    # together: a crash between them can no longer leave a candidate picked
    # with no research queued.
    with conn.transaction():
        db.finish_run(conn, run_id, job["id"], "done", rows, len(rows) or 1, report, None, job_status="done")
        conn.execute(
            """update candidates set scout = %s, priority = %s, scouted_at = now(), status = %s,
                      picked_at = case when %s = 'picked' then now() else picked_at end,
                      signoff_at = case when %s = 'awaiting_signoff' then now() else signoff_at end,
                      signoff_announced_at = case when %s = 'awaiting_signoff' then null else signoff_announced_at end,
                      labels = %s
               where id = %s""",
            (json.dumps(report), verdict.priority, status, status, status, status, labels, cand["id"]),
        )
        if cand.get("subject_id"):
            db.set_subject_status(conn, cand["subject_id"], "scouted")
            if labels:
                conn.execute("update subjects set labels = %s where id = %s", (labels, cand["subject_id"]))
        if verdict.priority >= 2 and not signoff:
            queue_research(conn, cand, verdict.priority, verdict.research_questions)
    db.mark_provider_available(conn, choice.provider)
    # The scout's 0 to 100 score for the tape: priority carries three quarters,
    # the verdict's own confidence the rest; the band rule (70, 40) applies.
    score = min(100, round(verdict.priority * 25 + verdict.confidence * 25))
    band = "strong" if score >= 70 else ("fair" if score >= 40 else "weak")
    label = f"${cand['symbol'].upper()}" if cand.get("symbol") else (cand.get("name") or (cand.get("identifier") or "n/a")[:7])
    db.emit(conn, "scout.verdict", "candidate", cand["id"], {"name": cand.get("name") or cand.get("identifier"), "priority": verdict.priority,
                                                             "attention": verdict.attention, "value": verdict.value, "one_line": verdict.one_line[:140],
                                                             "subject_id": cand.get("subject_id"), "subject": label,
                                                             "score": score, "band": band, "cost_usd": cost, "signoff": signoff,
                                                             "labels": labels, "thesis": verdict.thesis[:200]},
            actor="Scout", verb="scouted")


def merged_labels(rules: Any, scout: list[str]) -> list[str]:
    """The Scout refines the rule labels: its own replace them when it returned any, else the rules' stand."""
    return clean_labels(list(scout or [])) or clean_labels(list(rules or []))


# Mandate's own work stays at 2 or below: 3 is the operator's lane (jobs
# they queue from the console go first; migration 0029, core queue package).
# A scout verdict of 3 still marks the candidate priority 3; only the job's
# claim priority is capped.
MANDATE_RESEARCH_TOP_PRIORITY = 2


def queue_research(conn, cand: dict[str, Any], priority: int, questions: list[str]) -> str | None:
    """The research job for a picked candidate, once: a second call for the
    same candidate while one is queued, running or done is a no-op."""
    priority = min(int(priority), MANDATE_RESEARCH_TOP_PRIORITY)
    research_subject = {"kind": cand.get("kind") or "project", "chain": cand.get("chain"),
                        "identifier": cand.get("identifier"), "name": cand.get("name"),
                        "url": cand.get("url"), "candidate_id": cand["id"],
                        "research_questions": list(questions or [])}
    row = conn.execute(
        """insert into jobs (kind, subject, priority, subject_id)
           select 'research', %s, %s, %s
           where not exists (select 1 from jobs where kind = 'research' and subject->>'candidate_id' = %s
                             and status in ('queued', 'running', 'done'))
           returning id::text""",
        (json.dumps(research_subject), priority, cand.get("subject_id"), cand["id"]),
    ).fetchone()
    return row["id"] if row else None
