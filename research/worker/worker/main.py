"""Worker entry point: poll the jobs table, run one job at a time, honour the
kill switch and the daily budget. `--selfcheck` prints the environment."""
from __future__ import annotations

import asyncio
import os
import socket
import subprocess
import sys
import time

from . import budgets, db, deadline, heartbeat, live, prices, services, shutdown
from .models import ProviderUnavailable
from .config import SETTINGS

# The job the loop is running, so a JobTimeout that escapes the event loop
# itself can still be pinned on it.
CURRENT: dict = {}


def selfcheck() -> int:
    ok = True
    print(f"worker      {socket.gethostname()} uid={os.getuid()} home={os.environ.get('HOME')}")
    print(f"prompt      {SETTINGS.prompt_version}")
    print("keys        " + ", ".join(f"{p}={'present' if SETTINGS.has_key(p) else 'missing'}" for p in ("anthropic", "google", "deepseek")))
    print(f"workspace   {'set' if SETTINGS.anthropic_workspace_id else 'unset (needed only for a multi-workspace Claude key)'}")
    print(f"caps        {SETTINGS.run_budget_usd:.2f} USD/run, {SETTINGS.run_max_turns} turns, "
          f"{SETTINGS.run_wall_seconds}s wall, {SETTINGS.daily_budget_usd:.2f} USD/day")
    print("job limits  " + ", ".join(f"{k}={deadline.limit_for(k)}s" for k in deadline.KIND_DEFAULTS)
          + f" (WORKER_WALL_SECONDS {deadline.wall_seconds()}s)")
    print(f"egress      {', '.join(SETTINGS.allowed_domains) or 'NONE'}")
    try:
        from .agents import check_versions
        problems = check_versions()
        print("versions    " + ("every agent matches agents/versions.lock.json" if not problems else "; ".join(problems)))
        if problems:
            ok = False
    except Exception as exc:
        print(f"versions    FAILED to check: {exc}")
        ok = False
    if not any(SETTINGS.has_key(p) for p in ("anthropic", "google", "deepseek")):
        ok = False
    try:
        conn = db.connect()
        row = conn.execute("select count(*) as n from jobs").fetchone()
        print(f"database    ok, {row['n']} jobs, kill_switch={'on' if db.kill_switch_on(conn) else 'off'}")
        prov = conn.execute("select provider, available, cooldown_until from provider_status order by provider").fetchall()
        print("providers   " + ", ".join(f"{r['provider']}={'ok' if db.provider_usable(conn, r['provider']) else 'cooldown'}" for r in prov))
        from .models import load_policy, policy_from_db_value, resolve
        override = policy_from_db_value(db.model_policy_override(conn))
        policy = load_policy(SETTINGS.model_policy_file, override)
        print(f"policy      {'database override' if override else SETTINGS.model_policy_file}")
        try:
            from .agents import load_registry
            reg = load_registry()
            print("agents      " + ", ".join(f"{v.agent_version}" for v in reg.values()))
        except Exception as exc:
            print(f"agents      FAILED to load: {exc}")
            ok = False
        for task in policy:
            choice, skipped = resolve(task, policy, share_left=1.0,
                                      usable=lambda p: db.provider_usable(conn, p), has_key=SETTINGS.has_key)
            picked = f"{choice.provider}/{choice.model}" if choice else "NOTHING USABLE"
            why = "; ".join(f"{s.choice.provider}/{s.choice.model} skipped: {s.reason}" for s in skipped)
            print(f"  {task:16s} -> {picked}" + (f"   ({why})" if why else ""))
    except Exception as exc:
        print(f"database    FAILED: {exc}")
        ok = False
    try:
        subprocess.run(["bwrap", "--ro-bind", "/", "/", "--dev", "/dev", "true"], check=True,
                       capture_output=True, timeout=10)
        print("sandbox     bubblewrap can start user namespaces here")
    except Exception as exc:
        print(f"sandbox     bubblewrap cannot start here ({type(exc).__name__}); the SDK falls back to the "
              "weaker nested sandbox and the container boundary stays primary")
    try:
        from claude_agent_sdk import __version__ as v  # type: ignore
        print(f"agent sdk   {v}")
    except Exception:
        print("agent sdk   installed (version attribute unavailable)")
    ws = SETTINGS.workspace
    try:
        ws.mkdir(parents=True, exist_ok=True)
        probe = ws / ".probe"
        probe.write_text("ok")
        probe.unlink()
        print(f"workspace   {ws} writable")
    except Exception as exc:
        print(f"workspace   {ws} NOT writable: {exc}")
        ok = False
    try:
        open("/app/.probe", "w").close()
        print("rootfs      WRITABLE (expected read-only in compose)")
    except Exception:
        print("rootfs      read-only")
    print("docker sock", "PRESENT (must not be)" if os.path.exists("/var/run/docker.sock") else "absent")
    return 0 if ok else 1


async def loop() -> None:
    conn = db.connect()
    worker = socket.gethostname()
    print(f"worker {worker} polling every {SETTINGS.poll_seconds}s", flush=True)
    table = prices.table()
    print(f"pricing calls with price table {table.get('version')}", flush=True)
    heartbeat.beat("starting", conn)
    _watchdog()
    _pulse()
    # A job this worker's previous instance left running (a deploy, a crash,
    # the watchdog) goes back in line now, not when the reaper finds it.
    swept = _recover(conn, worker)
    while not shutdown.requested():
        heartbeat.beat("polling", conn)
        try:
            from .data import USAGE
            USAGE.maybe_log()   # once a UTC day: metered data calls and Blockscout credits
        except Exception:
            pass
        if time.monotonic() - swept >= RECOVER_EVERY_SECONDS:
            swept = _recover(conn, worker)
        if db.kill_switch_on(conn):
            _sleep(SETTINGS.poll_seconds)
            continue
        try:
            # Controls (0032): Pause everything claims nothing; a paused
            # section's kinds stay queued while the others flow.
            everything, held = db.paused(conn)
        except Exception:
            everything, held = False, frozenset()
        if everything:
            _sleep(SETTINGS.poll_seconds)
            continue
        try:
            current = live.load(conn)
            prices.refresh(conn)
        except Exception as exc:  # schema not applied yet, or the database restarted
            print(f"settings load failed ({type(exc).__name__}: {exc}); retrying", flush=True)
            _sleep(SETTINGS.poll_seconds)
            conn = _reconnect(conn)
            continue
        over = current.over_budget()
        if over:
            _at_cap(conn, current, over)
            _sleep(60)
            continue
        # Stage budgets (0033): a stage at its own budget, or a deep dive
        # that needs more than is left, stays queued like a paused section
        # while the other stages flow.
        if current.budget is not None:
            held = held | current.budget.skip
            try:
                budgets.announce(conn, current.budget, current.at_cap)
            except Exception as exc:
                print(f"stage budget notice failed ({type(exc).__name__}: {exc})", flush=True)
        # AI service caps (13 Oct 2026): a kind whose every usable service is
        # at its own cap or turned off (its step's own list, then the
        # automatic fallback's other services, worker/fallback.py), or whose
        # only service with room is too dear for what is left, stays queued
        # like a paused stage until a cap or a switch changes or the day
        # turns; one log line per stage per hour instead of a claim and a
        # requeue every 20 minutes per job.
        try:
            held = held | services.HOLDER.update(conn, current, quiet=held)
        except Exception as exc:
            print(f"AI service caps not checked ({type(exc).__name__}: {exc})", flush=True)
        if shutdown.requested():
            break
        try:
            db.fail_unknown_kinds(conn)
            if db.unpark_jobs(conn):
                print("parked jobs returned to the queue: an AI service came back", flush=True)
            job = db.claim_job(conn, worker, skip=held)
        except Exception as exc:  # schema not applied yet, or the database restarted
            print(f"claim failed ({type(exc).__name__}); retrying", flush=True)
            _sleep(SETTINGS.poll_seconds)
            try:
                conn = db.connect()
            except Exception:
                pass
            continue
        if not job:
            _sleep(SETTINGS.poll_seconds)
            continue
        current.job_share = current.budget.share_for(job.get("kind") or "") if current.budget is not None else None
        current.job_kind = job.get("kind")
        try:
            conn = await run_claimed(conn, job)
        finally:
            current.job_share = None
            current.job_kind = None
    # "stopped" on the loop_runs row tells a worker that starts next that
    # anything still running under this name is an orphan (recover_orphans)
    heartbeat.beat("stopped", conn, force=True)
    print("worker stopped: nothing is running", flush=True)


async def run_claimed(conn, job: dict):
    """Run one claimed job under its wall clock limit and close it however
    it ends. A stop asked while it runs (SIGTERM, a deploy) ends it after
    its current call, or at the stop grace, and puts it back in line.
    Returns the connection to go on with (a fresh one after a timeout or a
    stop, whose interrupted query can leave the old one unusable)."""
    print(f"job {job['id']} claimed: {job['subject']}", flush=True)
    heartbeat.beat("running", conn, str(job["id"]))
    subj = job["subject"] if isinstance(job["subject"], dict) else {}
    db.emit(conn, "job.claimed", "job", job["id"], {"kind": job.get("kind"), "name": subj.get("name") or subj.get("identifier"), "priority": job.get("priority")},
            actor="Scheduler")
    kind = job.get("kind")
    limit = deadline.limit_for(kind, subj)
    CURRENT["job"] = job
    running = asyncio.get_running_loop()
    task = asyncio.ensure_future(deadline.run_limited(kind, limit, lambda: execute(conn, job)))
    shutdown.on_job(lambda: running.call_soon_threadsafe(task.cancel), deadline.bring_forward)
    try:
        await task
    except shutdown.Interrupted as exc:
        return _interrupted(conn, job, str(exc))
    except asyncio.CancelledError:
        if not shutdown.requested():
            raise
        return _interrupted(conn, job, "cancelled at the end of the stop grace")
    except ProviderUnavailable as exc:
        # a service turned off (or paused) between resolution and the call:
        # nothing was sent; the job waits like any other parked job
        print(f"job {job['id']} parked: {exc}", flush=True)
        db.requeue_job(conn, job["id"], 20, f"waiting: {exc}"[:500])
    except deadline.JobTimeout as exc:
        print(f"job {job['id']} stopped: {exc}", flush=True)
        conn = _reconnect(conn)
        deadline.fail_timed_out(conn, job, exc)
    except Exception as exc:
        print(f"job {job['id']} crashed: {exc}", flush=True)
        conn.execute("update jobs set status = 'failed', finished_at = now(), error = %s where id = %s",
                     (str(exc)[:500], job["id"]))
        conn.execute("""update runs set status = 'failed', finished_at = now(), error = %s
                        where job_id = %s and status = 'running'""", (f"crashed: {exc}"[:500], job["id"]))
        # the calls it made are in the ledger already; the caches follow them
        db.refresh_job_costs(conn, job["id"])
    finally:
        shutdown.on_job(None, None)
    row = conn.execute("select status, left(coalesce(error,''),160) as error from jobs where id = %s", (job["id"],)).fetchone() or {}
    # Research and scout failures already have their errored row (bundle.finished,
    # run.finished); a cancelled job is the one outcome only the job knows.
    db.emit(conn, "job.finished", "job", job["id"], {"kind": job.get("kind"), "status": row.get("status"), "error": row.get("error"),
                                                    "name": subj.get("name") or subj.get("identifier"), "subject": subj.get("name") or subj.get("identifier")},
            actor="Scheduler", verb="cancelled" if row.get("status") == "cancelled" else None)
    CURRENT.clear()
    print(f"job {job['id']} finished", flush=True)
    return conn


def _interrupted(conn, job: dict, why: str):
    """The stop reached the job: back in line, its sessions interrupted."""
    conn = _reconnect(conn)
    done = shutdown.interrupt_job(conn, str(job["id"]))
    CURRENT.clear()
    print(f"job {job['id']} interrupted ({why}): back in line, {len(done['runs'])} session(s) marked interrupted", flush=True)
    return conn


RECOVER_EVERY_SECONDS = 60


def _recover(conn, worker: str) -> float:
    """Requeue jobs a gone worker left running; returns when it ran."""
    try:
        shutdown.recover_orphans(conn, worker)
    except Exception as exc:  # loop_runs not migrated yet, or the database restarted
        print(f"recovery check failed ({type(exc).__name__}: {exc}); the reaper still covers it", flush=True)
    return time.monotonic()


def _sleep(seconds: float) -> None:
    """Sleep, waking early when a stop is asked."""
    end = time.monotonic() + seconds
    while not shutdown.requested():
        left = end - time.monotonic()
        if left <= 0:
            return
        time.sleep(min(left, 0.5))


def _at_cap(conn, current: "live.Live", which: str) -> None:
    """At the daily or monthly cap: wait (the default), or stop everything
    and say so when the operator chose "stop and tell me"."""
    if current.at_cap == "stop" and not db.kill_switch_on(conn):
        conn.execute("""insert into settings (key, value) values ('kill_switch', 'true')
                        on conflict (key) do update set value = 'true', updated_at = now()""")
        db.emit(conn, "kill_switch", "settings", "kill_switch",
                {"on": True, "reason": f"the {which} budget is spent", "actor": "mandate", "budget": which},
                actor="Scheduler", verb="stopped")
        print(f"{which} budget reached; stopped everything as set", flush=True)
        return
    print(f"{which} budget reached; idling", flush=True)


async def execute(conn, job: dict) -> None:
    """Run one claimed job by kind."""
    kind = job.get("kind")
    if kind == "scout":
        from .scout import run_scout
        run_scout(conn, job)
    elif kind == "synthesis":
        from .pipeline import resynthesize
        await resynthesize(conn, job)
    elif kind == "research_single":
        from .runner import run_job
        await run_job(conn, job)
    elif kind == "stage":
        from .stages import run_stage
        await run_stage(conn, job)
    elif kind in ("fact_pack", "predicate_check", "thesis_build", "book_review"):
        from .thesis import dispatch
        dispatch(conn, job)
    elif kind == "theme_draft":
        from .themes.draft import run_theme_draft
        run_theme_draft(conn, job)
    elif kind == "theme_note":
        from .themes.note import run_theme_note
        run_theme_note(conn, job)
    elif kind == "theme_upside":
        from .themes.upside import run_theme_upside
        run_theme_upside(conn, job)
    elif kind == "lead_plan":
        from .lead import run_lead_plan
        run_lead_plan(conn, job)
    elif kind == "asset_ask":
        from .asks import run_asset_ask
        await run_asset_ask(conn, job)
    elif kind in ("position_note", "idea_lines"):
        from .review import dispatch as review_dispatch
        review_dispatch(conn, job)
    elif kind == "retro":
        from .retro import run_retro
        run_retro(conn, job)
    elif kind == "eval_replay":
        from .evals import run_job as run_eval
        run_eval(conn, job)  # recorded replies only: no AI call
    elif kind == "research":
        from .pipeline import run_bundle
        await run_bundle(conn, job)
    else:
        # claim_job only claims known kinds, so this is a programming error:
        # fail loudly rather than start a paid research run on it
        raise ValueError(f"no handler for job kind {kind!r}; nothing was run")


_WATCHDOG: dict = {}


def _pulse() -> None:
    """Start the database heartbeat once per process."""
    if "pulse" not in _WATCHDOG:
        _WATCHDOG["pulse"] = heartbeat.start_pulse(db.connect)


def _watchdog() -> None:
    """Start the heartbeat watchdog once per process."""
    if "thread" not in _WATCHDOG:
        _WATCHDOG["thread"] = heartbeat.start_watchdog()
        print(f"heartbeat {heartbeat.path()}, watchdog exits after {heartbeat.stale_after()}s without one", flush=True)


def _reconnect(conn):
    """A query the alarm interrupted can leave the connection unusable, so a
    timed-out job is closed on a fresh one."""
    try:
        conn.close()
    except Exception:
        pass
    return db.connect()


def main() -> None:
    if "--selfcheck" in sys.argv:
        sys.exit(selfcheck())
    shutdown.install()
    while True:
        try:
            asyncio.run(loop())
            return
        except shutdown.Interrupted as exc:
            # the stop grace ran out while the event loop itself held the
            # main thread: the job goes back in line on a fresh connection
            job = CURRENT.pop("job", None)
            print(f"job {job and job['id']} interrupted outside its task: {exc}", flush=True)
            if job:
                shutdown.interrupt_job(db.connect(), str(job["id"]))
            return
        except deadline.JobTimeout as exc:
            # the alarm fired while the event loop itself was running (a
            # cancelled job slow to unwind); close the job and start again
            job = CURRENT.pop("job", None)
            print(f"job {job and job['id']} stopped outside its task: {exc}", flush=True)
            if job:
                deadline.fail_timed_out(db.connect(), job, exc)


if __name__ == "__main__":
    main()
