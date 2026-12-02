"""The worker's one loop (ARCHITECTURE section 6), every 5 seconds:

1. With no AI key, idle and say so once: "investigation is off: no AI key".
2. Read GET /internal/controls. With Stop everything off, Investigate not
   paused and budget left, claim one queued investigation and run its team.
3. Between investigations, answer one queued question about a holding (a
   question that arrives while Investigate is paused, the budget is spent
   or Stop everything is on is refused with the reason).

One investigation at a time. SIGTERM finishes the turn in flight and exits.
"""
from __future__ import annotations

import asyncio
import signal

from harness_platform import prices

from .asks import Asker
from .config import APP_NAME, NO_AI_KEY, SETTINGS, Settings
from .core_api import CoreAPI, CoreError
from .host import SHUTDOWN, start
from .team import Team


def log(msg: str) -> None:
    print(f"worker: {msg}", flush=True)


async def tick(core: CoreAPI, team: Team, asker: Asker, settings: Settings, state: dict) -> bool:
    """One pass of the loop; True when it did any work."""
    if not settings.anthropic_api_key:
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
    did = False
    left = controls.get("budget_left_usd")
    budget_ok = not isinstance(left, (int, float)) or left > 0
    if not controls.get("killed") and not controls.get("investigate_paused") and budget_ok:
        claimed = await core.claim_run()
        if claimed:
            run = claimed.get("run") or {}
            log(f"investigation {run.get('id')} claimed (attempt {run.get('attempt', 1)})")
            outcome = await team.run(claimed)
            log(f"investigation {run.get('id')}: {outcome.status}: {outcome.sentence}")
            did = True
    if SHUTDOWN.requested():
        return did
    asked = await core.claim_ask()
    if asked:
        ask = asked.get("ask") or asked
        status = await asker.answer(asked)
        log(f"question {ask.get('id')}: {status}")
        did = True
    return did


async def main(settings: Settings | None = None) -> None:
    s = settings or SETTINGS
    host = start(settings=s)
    prices.set_table(prices.embedded())   # the core does not serve the platform's price route; use the dated copy
    core = CoreAPI(s)
    team = Team(core, host=host, settings=s)
    asker = Asker(core, host=host, settings=s)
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
            try:
                await tick(core, team, asker, s, state)
            except SHUTDOWN.Interrupted:
                break
            except Exception as exc:  # one bad pass never ends the worker
                log(f"pass failed: {type(exc).__name__}: {exc}")
            for _ in range(int(max(1, s.poll_seconds * 10))):
                if SHUTDOWN.requested():
                    break
                await asyncio.sleep(0.1)
    finally:
        await core.aclose()
        log("stopped")


if __name__ == "__main__":
    asyncio.run(main())
