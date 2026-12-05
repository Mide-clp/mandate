"""Graceful stop and restart recovery for the worker.

On 11 Oct 2026 every "worker lost (reaped)" session in a day had started
minutes before a deploy: `docker compose up -d --force-recreate` sent the
worker SIGTERM mid-session, the worker (PID 1 with no handler) ignored it
until Docker killed it, and the job and its sessions stayed "running" until
the core's reaper failed them some 22 minutes later.

Now:

* SIGTERM or SIGINT asks the worker to stop (install). It stops claiming,
  lets the call in flight finish (each loop calls checkpoint() between model
  and tool calls, which raises Interrupted once a stop is asked), and after
  grace_seconds() cuts the job anyway: an async job is cancelled, and the
  job's alarm (deadline.alarm) fires in blocking code a few seconds later.
* interrupt_job puts the job back in line (queued, its place kept, no
  attempt counted) and marks its running sessions "interrupted" (not failed)
  with their ledger rows kept; a deep dive's bundle waits, and the retry
  reuses the roles that finished (db.resumable_bundle).
* recover_orphans, on start and then once a minute, does the same for jobs a
  previous instance of this worker left running (same worker name), or whose
  worker's heartbeat (loop_runs, written by heartbeat.start_pulse even while
  a job runs) has gone quiet, instead of waiting for the reaper.

The core's reaper stays for a worker that stops responding while it still
holds a job; it labels its sessions "lost: the worker stopped responding".
"""
from __future__ import annotations

import os
import signal
import threading
import time
from typing import Any, Callable

# The reason written on the job and its sessions; the core and the console
# read the prefix (api.plainError, queue.Build, the run page).
REASON = "interrupted by a restart, picked up again"
GRACE_SECONDS = 45
# The alarm backstop fires this long after the cancel: an async job unwinds
# by cancellation first; a job blocked in synchronous code is cut by the
# alarm. GRACE_SECONDS plus this stays under compose's stop_grace_period.
ALARM_AFTER_CANCEL = 5.0
# A heartbeat older than this means the worker that holds a job is gone
# (heartbeat.start_pulse writes every PULSE_SECONDS, three missed beats).
STALE_SECONDS = 180


class Interrupted(BaseException):
    """The worker is stopping: the job goes back in line. A BaseException,
    so the generic `except Exception` blocks in job code cannot swallow it."""

    def __init__(self, why: str = "the worker is stopping"):
        super().__init__(why)


_state: dict[str, Any] = {"requested": None, "signal": None, "cancel": None, "alarm": None, "timer": None, "grace": None}
_lock = threading.Lock()


def grace_seconds() -> float:
    """WORKER_STOP_GRACE_SECONDS, else 45: how long a call in flight may
    take to finish once a stop is asked. Compose's stop_grace_period (60 s)
    must stay above it."""
    raw = os.environ.get("WORKER_STOP_GRACE_SECONDS", "").strip()
    try:
        n = float(raw)
        if n > 0:
            return n
    except ValueError:
        pass
    return float(GRACE_SECONDS)


def requested() -> bool:
    return _state["requested"] is not None


def reset() -> None:
    """Forget a stop request (tests; a fresh process starts clear)."""
    with _lock:
        _drop_timer()
        _state.update(requested=None, signal=None, cancel=None, alarm=None, grace=None)


def alarm_left() -> float | None:
    """Seconds until a job should be cut by its alarm, once a stop has been
    asked (the grace plus ALARM_AFTER_CANCEL from the request); None before."""
    at = _state["requested"]
    if at is None:
        return None
    return max(0.001, at + (_state.get("grace") or grace_seconds()) + ALARM_AFTER_CANCEL - time.monotonic())


def checkpoint() -> None:
    """Called between model and tool calls: raises Interrupted once a stop
    has been asked, so the call that just finished is the last one."""
    if _state["requested"] is not None:
        raise Interrupted()


def on_job(cancel: Callable[[], None] | None, alarm: Callable[[float], None] | None) -> None:
    """The running job's hooks: cancel() cancels its task; alarm(s) brings
    its wall clock alarm forward to s seconds. None when no job runs."""
    with _lock:
        if cancel is None:
            _drop_timer()  # the job ended: nothing left to cut
        _state["cancel"], _state["alarm"] = cancel, alarm
        pending = _state["requested"] is not None and cancel is not None
    if pending:
        # a stop asked between claim and start: cut the job at the grace too
        _arm(grace_seconds())


def request(signum: int | None = None, *, grace: float | None = None) -> None:
    """Ask the worker to stop. Safe to call from a signal handler: it sets a
    flag and arms timers, nothing that can block."""
    with _lock:
        first = _state["requested"] is None
        if first:
            _state["requested"] = time.monotonic()
            _state["signal"] = signum
            _state["grace"] = grace if grace is not None else grace_seconds()
    if first:
        name = signal.Signals(signum).name if signum else "a stop request"
        print(f"{name}: no new jobs; the job in progress stops after its current call "
              f"(at most {grace if grace is not None else grace_seconds():.0f}s) and goes back in line", flush=True)
        _arm(grace if grace is not None else grace_seconds())


def _drop_timer() -> None:
    t = _state.get("timer")
    if t is not None:
        t.cancel()
    _state["timer"] = None


def _arm(grace: float) -> None:
    cancel, alarm = _state["cancel"], _state["alarm"]
    if cancel is not None:
        t = threading.Timer(grace, cancel)
        t.daemon = True
        _state["timer"] = t
        t.start()
    if alarm is not None:
        # the backstop for a job blocked in synchronous code, a little after
        # the cancel so an async job unwinds by cancellation first
        alarm(grace + ALARM_AFTER_CANCEL)


def install() -> None:
    """SIGTERM (docker stop, compose recreate) and SIGINT ask for a graceful
    stop. Main thread only."""
    def handler(signum, frame):
        request(signum)

    signal.signal(signal.SIGTERM, handler)
    signal.signal(signal.SIGINT, handler)


# --- the database side -------------------------------------------------------


def interrupt_job(conn, job_id: str, *, reason: str = REASON, by: str = "restart") -> dict[str, Any]:
    """Put a job the worker stopped back in line: its running sessions are
    marked interrupted (their ledger rows stay; the run's cost cache follows
    them), its running bundle waits for the retry, and the job is queued
    again in its old place without counting an attempt. Returns what changed."""
    from . import db

    runs = conn.execute(
        """update runs r set status = 'interrupted', finished_at = now(), error = %s,
                  cost_usd = (select sum(l.cost_usd) from cost_ledger l where l.run_id = r.id)
           where job_id = %s and status = 'running' returning id::text as id, role""",
        (reason, job_id)).fetchall()
    conn.execute(
        """update run_bundles b set status = 'waiting', error = %s,
                  cost_usd = (select sum(l.cost_usd) from cost_ledger l where l.bundle_id = b.id)
           where job_id = %s and status = 'running'""", (reason, job_id))
    job = conn.execute(
        """update jobs set status = 'queued', worker = null, not_before = null, error = %s
           where id = %s and status = 'running'
           returning id::text as id, kind, subject, attempts""", (reason, job_id)).fetchone()
    if job:
        subj = job["subject"] if isinstance(job["subject"], dict) else {}
        name = subj.get("name") or subj.get("identifier") or subj.get("ticker")
        db.emit(conn, "job.interrupted", "job", job_id,
                {"kind": job["kind"], "name": name, "subject": name, "reason": reason, "by": by,
                 "sessions": len(runs), "roles": [r["role"] for r in runs if r.get("role")]},
                actor="Scheduler", verb="interrupted")
    return {"job": bool(job), "runs": [r["id"] for r in runs]}


def recover_orphans(conn, worker: str, *, stale_seconds: int = STALE_SECONDS) -> list[str]:
    """Jobs left running by a worker that is gone: this worker's previous
    instance (the same name; a container restarted in place keeps its
    hostname), a worker whose last beat said "stopped" (it exited), or any
    worker whose heartbeat has been quiet for stale_seconds (killed: a
    recreated container gets a new name, so this is how a deploy that had to
    kill the worker is caught, within about three minutes).
    Each goes back in line as interrupted. The heartbeat test runs only when
    this worker's own heartbeat row is fresh, so a database where loop_runs
    cannot be written never requeues a live worker's job."""
    from .db import KNOWN_KINDS

    rows = conn.execute(
        """select j.id::text as id, j.worker from jobs j
           where j.status = 'running' and j.kind = any(%s) and j.worker is not null
             and (j.worker = %s
                  or (exists (select 1 from loop_runs me where me.name = 'worker:' || %s
                              and me.updated_at > now() - make_interval(secs => %s))
                      and j.started_at < now() - make_interval(secs => %s)
                      and not exists (select 1 from loop_runs l where l.name = 'worker:' || j.worker
                                      and l.updated_at > now() - make_interval(secs => %s)
                                      and coalesce(l.last_error, '') <> 'stopped')))""",
        (list(KNOWN_KINDS), worker, worker, stale_seconds, stale_seconds, stale_seconds)).fetchall()
    out = []
    for r in rows:
        why = "its worker restarted" if r["worker"] == worker else f"its worker {r['worker']} stopped beating"
        print(f"job {r['id']}: {why}; back in line", flush=True)
        if interrupt_job(conn, r["id"], by="recovery")["job"]:
            out.append(r["id"])
    return out
