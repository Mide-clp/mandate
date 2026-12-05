"""Wall clock limits for every worker job kind.

Each job runs under an overall limit: the kind's default below, capped at
WORKER_WALL_SECONDS, the same setting the core's reaper uses (it reaps a
job running longer than that plus two minutes, so the worker always stops
its own job first). Two mechanisms together cover both shapes of job:

    asyncio.wait_for   cancels an async job waiting on I/O at the limit
    SIGALRM            interrupts a job blocked in synchronous code (a
                       thesis kind, the scout, a blocking HTTP call inside
                       an async job) at the limit, or the limit plus a
                       grace for async jobs, which wait_for normally ends

A job past its limit raises JobTimeout, a BaseException, so the generic
`except Exception` blocks inside the job code cannot swallow it. The main
loop then marks the job, its running run and its running bundle failed with
a clear error and emits the errored row.
"""
from __future__ import annotations

import asyncio
import os
import signal
from contextlib import contextmanager
from typing import Any, Awaitable, Callable

# Per kind defaults, seconds; WORKER_WALL_SECONDS caps every one of them.
KIND_DEFAULTS: dict[str, int] = {
    "scout": 300,
    "synthesis": 600,
    "predicate_check": 900,
    "fact_pack": 900,
    "thesis_build": 1200,
    "book_review": 1200,
    "stage": 1200,
    "research_single": 1200,
    "research": 1200,  # the bundle
    "retro": 120,
    "eval_replay": 300,
    "position_note": 180,
    "theme_note": 180,
    "theme_upside": 240,
    "lead_plan": 360,  # room for the longest answer, at 10 chains
    "asset_ask": 180,  # stored data and one call; FRESH_DEFAULTS when it searches the web
    "idea_lines": 180,
}
SYNC_KINDS = ("scout", "retro", "fact_pack", "predicate_check", "thesis_build", "book_review", "eval_replay",
              "position_note", "idea_lines", "theme_note", "theme_upside", "lead_plan", "asset_ask")
# Kinds whose job may ask for fresh web research (its subject's "fresh"):
# up to two grounded searches before the call need more room.
FRESH_DEFAULTS: dict[str, int] = {
    "asset_ask": 360,
}
GRACE_SECONDS = 30.0


class JobTimeout(BaseException):
    """The job ran past its wall clock limit."""

    def __init__(self, kind: str, seconds: float):
        self.kind, self.seconds = kind, seconds
        super().__init__(f"wall clock limit of {format_seconds(seconds)} reached for a {kind} job")


def wall_seconds() -> int:
    """WORKER_WALL_SECONDS, else MANDATE_RESEARCH_RUN_WALL_SECONDS, else 1200."""
    for name in ("WORKER_WALL_SECONDS", "MANDATE_RESEARCH_RUN_WALL_SECONDS"):
        raw = os.environ.get(name, "").strip()
        if raw:
            try:
                n = int(raw)
                if n > 0:
                    return n
            except ValueError:
                pass
    return 1200


def limit_for(kind: str | None, subject: dict | None = None) -> int:
    """The kind's limit: its default (its fresh default when the job's
    subject asks for fresh web research), never above WORKER_WALL_SECONDS."""
    cap = wall_seconds()
    if kind in FRESH_DEFAULTS and isinstance(subject, dict) and subject.get("fresh") is True:
        return min(FRESH_DEFAULTS[kind], cap)
    return min(KIND_DEFAULTS.get(kind or "research", cap), cap)


def format_seconds(seconds: float) -> str:
    s = int(round(seconds))
    if s < 60:
        return f"{s} s"
    if s % 60 == 0:
        return f"{s // 60} min"
    return f"{s // 60} min {s % 60} s"


_ACTIVE: dict = {}


@contextmanager
def alarm(seconds: float, kind: str, limit: float | None = None):
    """Raise JobTimeout in the main thread after `seconds`. `limit` is the
    figure the error names (the grace is not part of the limit). Once the
    worker is stopping (shutdown.request) the alarm raises Interrupted
    instead, and bring_forward can make it fire sooner."""
    from .host import shutdown as caller_shutdown
    shutdown = caller_shutdown()

    def fire(signum, frame):
        if shutdown.requested():
            raise shutdown.Interrupted("the stop grace ran out before the job reached a checkpoint")
        raise JobTimeout(kind, limit if limit is not None else seconds)

    left = shutdown.alarm_left()
    if left is not None:
        seconds = min(seconds, left)  # a stop was asked before the job started
    previous = signal.signal(signal.SIGALRM, fire)
    signal.setitimer(signal.ITIMER_REAL, seconds)
    _ACTIVE["on"] = True
    try:
        yield
    finally:
        _ACTIVE.clear()
        signal.setitimer(signal.ITIMER_REAL, 0)
        signal.signal(signal.SIGALRM, previous)


def bring_forward(seconds: float) -> None:
    """Make the running job's alarm fire within `seconds` (never later than
    it would have). Main thread only; a no-op when no alarm is set."""
    if not _ACTIVE:
        return
    left, _ = signal.getitimer(signal.ITIMER_REAL)
    if left == 0 or left > seconds:
        signal.setitimer(signal.ITIMER_REAL, max(seconds, 0.001))


async def run_limited(kind: str, seconds: float, job: Callable[[], Awaitable[Any]], *,
                      grace: float = GRACE_SECONDS) -> Any:
    """Await job() under the kind's limit. A synchronous kind is interrupted
    by the alarm at the limit; an async kind is cancelled by wait_for at the
    limit, with the alarm as the backstop for a blocking call inside it."""
    backstop = seconds if kind in SYNC_KINDS else seconds + grace
    with alarm(backstop, kind, seconds):
        try:
            return await asyncio.wait_for(job(), timeout=seconds)
        except asyncio.TimeoutError:
            raise JobTimeout(kind, seconds) from None


def fail_timed_out(conn, job: dict, exc: JobTimeout) -> str:
    """Mark a job that ran past its limit failed: its running runs, its
    running bundle (whose errored row finish_bundle emits) and the job; a
    job with no bundle gets its own errored row. Returns the error text."""
    from .host import current
    db = current().need("db")

    phrase = f"timed out after {format_seconds(exc.seconds)}"
    error = f"{phrase}, the job wall clock limit for {exc.kind} (WORKER_WALL_SECONDS caps every job at {format_seconds(wall_seconds())})"
    job_id = str(job["id"])
    conn.execute("""update runs set status = 'failed', finished_at = now(), error = %s
                    where job_id = %s and status = 'running'""", (error, job_id))
    # the calls the job made were written as they returned; the caches follow
    db.refresh_job_costs(conn, job_id)
    bundle = conn.execute("select id::text as id from run_bundles where job_id = %s and status = 'running' limit 1",
                          (job_id,)).fetchone()
    conn.execute("update jobs set status = 'failed', finished_at = now(), error = %s where id = %s", (error[:500], job_id))
    if bundle:
        db.finish_bundle(conn, bundle["id"], "failed", phrase)
        return error
    subj = job.get("subject") if isinstance(job.get("subject"), dict) else {}
    name = subj.get("name") or subj.get("identifier") or subj.get("ticker") or "n/a"
    cost = conn.execute("""select sum(cost_usd) as cost from cost_ledger
                           where job_id = %s or run_id in (select id from runs where job_id = %s)""", (job_id, job_id)).fetchone()
    payload = {"kind": exc.kind, "role": exc.kind, "status": "failed", "error": error[:160], "subject": name,
               "provider_message": phrase[:1].upper() + phrase[1:], "duration_s": float(exc.seconds),
               "cost_usd": float(cost["cost"]) if cost and cost.get("cost") is not None else None}
    db.emit(conn, "job.finished", "job", job_id, payload, actor=exc.kind.replace("_", " ").capitalize(), verb="errored")
    return error
