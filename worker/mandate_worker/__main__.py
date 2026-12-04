"""The worker's one loop (ARCHITECTURE section 6), every 5 seconds:

1. With no AI key, idle and say so once: "investigation is off: no AI key".
2. Read GET /internal/controls (the service's). With Stop everything off,
   claim one item and run it, in this order: a queued investigation (the
   team), a vault review (F40), a policy draft (F41), a replayed case (F42).
   The core round-robins each claim across teams; every claim reply names
   its team_id, and the item checks that team's own controls and budget.
3. Then a coin's note waiting for words (M3/M4), on the notes' own daily
   limit. MANDATE_WORKER_ONLY=notes claims notes only (the analyst service).

One item at a time; after an item the next pass starts at once. SIGTERM
finishes the turn in flight and exits.
"""
from __future__ import annotations

import asyncio
import signal
import traceback
from typing import Any

from harness_platform import prices

from .config import APP_NAME, NO_AI_KEY, SETTINGS, Settings
from .core_api import CoreAPI, CoreError
from .host import SHUTDOWN, start
from .roles import CaseReplier, Drafter, NoteWriter, Reviewer
from .team import Team


def log(msg: str) -> None:
    print(f"worker: {msg}", flush=True)


class Workers:
    """The four kinds of item and who runs each."""

    def __init__(self, core: CoreAPI, settings: Settings, **kw: Any):
        self.core = core
        self.team = Team(core, settings=settings, **kw)
        self.reviewer = Reviewer(core, settings=settings, **kw)
        self.drafter = Drafter(core, settings=settings, **kw)
        self.cases = CaseReplier(core, settings=settings, **kw)
        self.notes = NoteWriter(core, settings=settings, **kw)


async def tick(workers: Workers, settings: Settings, state: dict) -> bool:
    """One pass of the loop; True when it ran an item."""
    core = workers.core
    if not settings.any_key():
        if not state.get("said_no_key"):
            log(NO_AI_KEY)
            state["said_no_key"] = True
        return False
    state["said_no_key"] = False
    try:
        controls = await core.controls()
    except CoreError as exc:
        log(f"the core is not answering: {exc}")
        return False
    if controls.get("killed"):
        return False
    if settings.only == "notes":
        return await claim_note(workers)
    claimed = await core.claim_run()
    if claimed:
        run = claimed.get("run") or {}
        log(f"investigation {run.get('id')} claimed for team {claimed.get('team_id', run.get('team_id'))}")
        outcome = await workers.team.run(claimed)
        log(f"investigation {run.get('id')}: {outcome.status}: {outcome.sentence}")
        return True
    for kind, claim, worker in (("review", core.claim_review, workers.reviewer), ("draft", core.claim_draft, workers.drafter),
                                ("case", core.claim_case, workers.cases)):
        if SHUTDOWN.requested():
            return False
        claimed = await claim()
        if claimed:
            item = claimed.get(kind) or {}
            status = await worker.run(claimed)
            log(f"{kind} {item.get('id')} for team {claimed.get('team_id', item.get('team_id'))}: {status}")
            return True
    if SHUTDOWN.requested():
        return False
    return await claim_note(workers)


async def claim_note(workers: Workers) -> bool:
    claimed = await workers.core.claim_note()
    if not claimed:
        return False
    note = claimed.get("note") or {}
    token = note.get("token") or {}
    status = await workers.notes.run(claimed)
    log(f"note {note.get('id')} on {token.get('symbol') or 'a token'}: {status}")
    return True


async def main(settings: Settings | None = None) -> None:
    s = settings or SETTINGS
    host = start(settings=s)
    prices.set_table(prices.embedded())   # the dated copy beside harness_platform; the core serves no price route
    core = CoreAPI(s)
    workers = Workers(core, s, host=host)
    loop = asyncio.get_running_loop()
    for sig in (signal.SIGTERM, signal.SIGINT):
        try:
            loop.add_signal_handler(sig, SHUTDOWN.request)
        except (NotImplementedError, RuntimeError):
            pass
    log(f"{APP_NAME} worker started; core at {s.core_url}, polling every {s.poll_seconds:g}s")
    state: dict = {}
    try:
        while not SHUTDOWN.requested():
            did = False
            try:
                did = await tick(workers, s, state)
            except SHUTDOWN.Interrupted:
                break
            except Exception as exc:  # one bad pass never ends the worker
                where = traceback.extract_tb(exc.__traceback__)[-3:]
                log(f"pass failed: {type(exc).__name__}: {exc} (at " + "; ".join(f"{f.filename.rsplit('/', 1)[-1]}:{f.lineno} {f.name}" for f in where) + ")")
            if did:
                continue
            for _ in range(int(max(1, s.poll_seconds * 10))):
                if SHUTDOWN.requested():
                    break
                await asyncio.sleep(0.1)
    finally:
        await core.aclose()
        log("stopped")


if __name__ == "__main__":
    asyncio.run(main())
