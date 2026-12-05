"""The worker's heartbeat.

The poll loop calls beat() at the top of every pass. That writes a small
JSON file (MANDATE_RESEARCH_HEARTBEAT_FILE, default /tmp/worker-heartbeat, the
container's tmpfs) and, at most once a minute, the worker's loop_runs row
(name 'worker:<host>') so the core can see a silent worker.

Two things read it:

* the docker healthcheck, `python -m worker.heartbeat --check`, which exits 1
  when the file is missing or older than stale_after(), so `docker ps` and
  the deploy script see an unhealthy worker;
* the in-process watchdog (start_watchdog), which exits the process when the
  loop has not beaten for stale_after() seconds, so `restart: unless-stopped`
  brings a hung worker back. Compose does not restart a container for being
  unhealthy, so the watchdog is what actually recovers it.

A job holds the loop for up to its own limit (never above WORKER_WALL_SECONDS),
so stale_after() is that wall plus five minutes unless
MANDATE_RESEARCH_HEARTBEAT_STALE_SECONDS says otherwise.

The pulse (start_pulse) writes the same loop_runs row every PULSE_SECONDS
from its own thread and connection, also while a job holds the loop, so a
fresh row means the process is alive; shutdown.recover_orphans requeues a
job whose worker's row has gone quiet. It never touches the file or the
watchdog's clock, so a hung job still trips the watchdog.

Standard library only, so the healthcheck starts fast and needs no database.
"""
from __future__ import annotations

import json
import os
import socket
import sys
import threading
import time

PATH_ENV = "MANDATE_RESEARCH_HEARTBEAT_FILE"
DEFAULT_PATH = "/tmp/worker-heartbeat"
DB_EVERY_SECONDS = 60
PULSE_SECONDS = 30

_state = {"last": time.monotonic(), "db_at": 0.0, "state": "starting"}

UPSERT = """insert into loop_runs (name, last_started, last_finished, last_ok, last_error, runs, updated_at)
            values (%s, now(), now(), true, %s, 1, now())
            on conflict (name) do update set last_finished = now(), last_ok = true,
                last_error = excluded.last_error, runs = loop_runs.runs + 1, updated_at = now()"""


def name() -> str:
    """The worker's loop_runs row."""
    return f"worker:{socket.gethostname()}"


def path() -> str:
    return os.environ.get(PATH_ENV, "").strip() or DEFAULT_PATH


def _positive_int(name: str) -> int | None:
    raw = os.environ.get(name, "").strip()
    try:
        n = int(raw)
    except ValueError:
        return None
    return n if n > 0 else None


def stale_after() -> int:
    """Seconds without a beat before the worker counts as hung."""
    explicit = _positive_int("MANDATE_RESEARCH_HEARTBEAT_STALE_SECONDS")
    if explicit:
        return explicit
    wall = _positive_int("WORKER_WALL_SECONDS") or _positive_int("MANDATE_RESEARCH_RUN_WALL_SECONDS") or 1200
    return wall + 300


def beat(state: str = "polling", conn=None, job_id: str | None = None, now: float | None = None,
         force: bool = False) -> None:
    """Record that the loop is alive. Never raises. `force` writes the
    database row now, whatever the minute's throttle says (the final
    "stopped" beat, which recovery reads)."""
    now = time.time() if now is None else now
    _state["last"] = time.monotonic()
    _state["state"] = state
    target = path()
    try:
        tmp = target + ".tmp"
        with open(tmp, "w") as fh:
            json.dump({"ts": now, "state": state, "job": job_id, "pid": os.getpid()}, fh)
        os.replace(tmp, target)
    except OSError:
        pass
    if conn is not None and (force or now - _state["db_at"] >= DB_EVERY_SECONDS):
        _state["db_at"] = now
        try:
            conn.execute(UPSERT, (name(), state[:200]))
        except Exception:
            # loop_runs not migrated yet, or no grant: the file still works
            pass


def age(now: float | None = None) -> float | None:
    """Seconds since the last beat in the file, or None when there is none."""
    now = time.time() if now is None else now
    try:
        with open(path()) as fh:
            ts = float(json.load(fh)["ts"])
    except (OSError, ValueError, KeyError, TypeError):
        return None
    return max(0.0, now - ts)


def check(now: float | None = None) -> int:
    """0 when the last beat is fresh, 1 otherwise (the healthcheck)."""
    a = age(now)
    limit = stale_after()
    if a is None:
        print(f"no heartbeat at {path()}")
        return 1
    if a > limit:
        print(f"heartbeat {a:.0f}s old, limit {limit}s")
        return 1
    print(f"heartbeat {a:.0f}s old")
    return 0


def start_watchdog(interval: float = 30.0, exit_code: int = 70) -> threading.Thread:
    """Exit the process when the loop stops beating, so the restart policy
    restarts it. A daemon thread: it never keeps the process alive."""
    limit = stale_after()

    def run() -> None:
        while True:
            time.sleep(interval)
            idle = time.monotonic() - _state["last"]
            if idle > limit:
                print(f"watchdog: no heartbeat for {idle:.0f}s (limit {limit}s); exiting so the worker restarts",
                      flush=True)
                os._exit(exit_code)

    t = threading.Thread(target=run, name="heartbeat-watchdog", daemon=True)
    t.start()
    return t


def start_pulse(connect, interval: float = PULSE_SECONDS, stop: threading.Event | None = None) -> threading.Thread:
    """Write the loop_runs row every `interval` seconds from a daemon thread
    on its own connection (connect() makes one), job or no job, until
    `stop` is set. Failures are retried on a new connection; it never
    raises."""
    stop = stop or threading.Event()

    def run() -> None:
        conn = None
        while not stop.is_set():
            try:
                if conn is None:
                    conn = connect()
                conn.execute(UPSERT, (name(), str(_state.get("state") or "alive")[:200]))
            except Exception:
                try:
                    if conn is not None:
                        conn.close()
                except Exception:
                    pass
                conn = None
            stop.wait(interval)

    t = threading.Thread(target=run, name="heartbeat-pulse", daemon=True)
    t.start()
    return t


if __name__ == "__main__":
    if "--check" in sys.argv:
        sys.exit(check())
    print(__doc__)
