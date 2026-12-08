"""Time limits for each model call.

Each provider call goes through `post` (synchronous) or `apost` (async), with:

- a connect limit and a read limit. The read limit is the idle limit: the
  longest wait for the next bytes. There is also an overall limit for each
  call, so a server that sends bytes slowly cannot hold a call past it;
- limits for each role (the table below). The environment variable
  WORKER_CALL_SECONDS_<ROLE> overrides each one, for example
  WORKER_CALL_SECONDS_SCOUT=60;
- a plain error at the limit: CallTimeout. Its text says "the AI service did
  not answer in 75 s", and it counts as an outage (models.outage_class).
  Thus the policy cools the service, and the next AI in the list of the
  operator takes the job.

The httpx read error ("The read operation timed out") is not a OneShotError.
Without CallTimeout, a stalled call does not close its session, and the run
stays at "running" with no ledger row until the reaper fails it.

The caller does the one retry on the same model (oneshot.complete and the
native loop). The caller also writes the ledger row for a call that never
answered (an unpriced no_result row with an estimate, loops.timeout_row).
"""
from __future__ import annotations

import asyncio
import os
import threading
import time
from typing import Any

import httpx

# The seconds that a call can take, for each role. A scout or a
# classification is a short JSON answer. A research turn reads a long context
# and can think. A final report or synthesis writes thousands of tokens with
# thinking on.
ROLE_SECONDS: dict[str, float] = {
    "scout": 75,          # The verdict of the Scout (classify).
    "classify": 75,
    "extract": 90,
    "other": 90,          # Any single shot not named here.
    "research": 180,      # One turn of the tool loop of a researcher.
    "final": 180,         # The compact final answer of the loop.
    "contrarian": 180,
    "stage": 300,
    "synthesis": 300,     # The final review, with thinking on.
    "compile": 300,
    "grounded": 120,      # A Gemini call with Google Search.
}
CONNECT_SECONDS = 10.0
WRITE_SECONDS = 30.0
# One retry on the same model after this pause, then the fallback.
RETRY_BACKOFF_SECONDS = 2.0
# The full job of the Scout, with all attempts and fallbacks. It is well below
# its 300 s job limit and the 1200 s wall clock, so a scout never reaches them.
SCOUT_DEADLINE_SECONDS = 240.0
# Do not start an attempt with less than this time left before a deadline.
MIN_ATTEMPT_SECONDS = 10.0
# The overall limit fires this much after the read limit. Thus the read limit
# (with its precise httpx error) usually ends a stalled call.
OVERALL_SLACK_SECONDS = 5.0

TIMEOUT_PHRASE = "did not answer in"


def _env_float(name: str) -> float | None:
    raw = os.environ.get(name, "").strip()
    if not raw:
        return None
    try:
        v = float(raw)
    except ValueError:
        return None
    return v if v > 0 else None


def env_override(role: str | None) -> float | None:
    """WORKER_CALL_SECONDS_<ROLE>, when the operator set it."""
    return _env_float(f"WORKER_CALL_SECONDS_{(role or 'other').upper()}")


def seconds_for(role: str | None, fallback: float | None = None) -> float:
    """The call limit for a role: WORKER_CALL_SECONDS_<ROLE> when set, else
    the figure of the caller, else the table value, else "other" in the table."""
    key = (role or "other").lower()
    env = env_override(key)
    if env is not None:
        return env
    if fallback is not None and fallback > 0:
        return float(fallback)
    return float(ROLE_SECONDS.get(key, ROLE_SECONDS["other"]))


def backoff_seconds() -> float:
    v = os.environ.get("WORKER_CALL_RETRY_BACKOFF_SECONDS", "").strip()
    try:
        return max(float(v), 0.0) if v else RETRY_BACKOFF_SECONDS
    except ValueError:
        return RETRY_BACKOFF_SECONDS


def scout_deadline_seconds() -> float:
    return _env_float("WORKER_SCOUT_DEADLINE_SECONDS") or SCOUT_DEADLINE_SECONDS


def limits(seconds: float) -> httpx.Timeout:
    """httpx limits for a call of `seconds`. Connect, write and pool are short.
    Read (the idle limit) is the limit of the call."""
    connect = min(_env_float("WORKER_CALL_CONNECT_SECONDS") or CONNECT_SECONDS, seconds)
    return httpx.Timeout(connect=connect, read=seconds, write=min(WRITE_SECONDS, seconds), pool=connect)


def say_seconds(seconds: float) -> str:
    return f"{int(round(seconds))} s"


class CallTimeout(Exception):
    """A model call that got no answer within its limit, or whose
    connection dropped before the answer was complete."""

    def __init__(self, seconds: float, provider: str = "", model: str = "", *, dropped: str | None = None,
                 tries: int = 1):
        self.seconds, self.provider, self.model, self.dropped, self.tries = seconds, provider, model, dropped, tries
        super().__init__(self.plain())

    def plain(self) -> str:
        who = ""
        if self.provider:
            who = f" ({self.provider} {self.model}".rstrip() + (", tried twice" if self.tries > 1 else "") + ")"
        if self.dropped:
            return f"the AI service dropped the connection before it answered{who}: {self.dropped[:160]}"
        return f"the AI service {TIMEOUT_PHRASE} {say_seconds(self.seconds)}{who}"


def _translate(exc: BaseException, seconds: float, provider: str, model: str) -> CallTimeout | None:
    if isinstance(exc, (httpx.TimeoutException, asyncio.TimeoutError, TimeoutError)):
        return CallTimeout(seconds, provider, model)
    if isinstance(exc, (httpx.RemoteProtocolError, httpx.ReadError, httpx.ConnectError, httpx.WriteError)):
        return CallTimeout(seconds, provider, model, dropped=f"{type(exc).__name__}: {exc}")
    return None


def post(url: str, *, seconds: float, provider: str = "", model: str = "", **kwargs: Any) -> Any:
    """httpx.post with the limits of the call and an overall limit.

    The request runs on a helper thread, so the overall limit also holds
    against a server that sends bytes slowly. The thread is a daemon, and its
    own read limit ends it. Raises CallTimeout. Other errors are raised again
    unchanged."""
    box: dict[str, Any] = {}
    done = threading.Event()

    def run() -> None:
        try:
            # Look up httpx.post at call time, so the replay and the tests
            # that patch it continue to work.
            box["r"] = httpx.post(url, timeout=limits(seconds), **kwargs)
        except BaseException as exc:  # Given to the thread of the caller.
            box["e"] = exc
        finally:
            done.set()

    t = threading.Thread(target=run, name="model-call", daemon=True)
    t.start()
    if not done.wait(seconds + OVERALL_SLACK_SECONDS):
        raise CallTimeout(seconds, provider, model)
    if "e" in box:
        mapped = _translate(box["e"], seconds, provider, model)
        if mapped is not None:
            raise mapped from box["e"]
        raise box["e"]
    return box["r"]


async def apost(client: Any, url: str, *, seconds: float, provider: str = "", model: str = "", **kwargs: Any) -> Any:
    """client.post under an overall limit of `seconds`. The client has
    `limits(seconds)` for connect and read. Raises CallTimeout."""
    try:
        return await asyncio.wait_for(client.post(url, **kwargs), seconds + OVERALL_SLACK_SECONDS)
    except (httpx.HTTPError, asyncio.TimeoutError, TimeoutError) as exc:
        mapped = _translate(exc, seconds, provider, model)
        if mapped is not None:
            raise mapped from exc
        raise


class Deadline:
    """An overall time budget across many calls (the job of the Scout)."""

    def __init__(self, seconds: float | None):
        self.seconds = seconds
        self.end = time.monotonic() + seconds if seconds else None

    def left(self) -> float | None:
        return None if self.end is None else self.end - time.monotonic()

    def cap(self, seconds: float) -> float:
        """The limit of a call, never past the deadline."""
        left = self.left()
        return seconds if left is None else max(min(seconds, left), 0.0)

    def allows(self, seconds: float | None = None) -> bool:
        """True when `seconds` (MIN_ATTEMPT_SECONDS) or more are left."""
        left = self.left()
        return left is None or left >= (MIN_ATTEMPT_SECONDS if seconds is None else seconds)


def sleep_backoff(deadline: Deadline | None = None) -> None:
    """The pause before the retry. A stop or the deadline ends it early."""
    from .host import shutdown as caller_shutdown
    shutdown = caller_shutdown()
    pause = backoff_seconds()
    if deadline is not None and deadline.left() is not None:
        pause = min(pause, max(deadline.left() - MIN_ATTEMPT_SECONDS, 0.0))
    end = time.monotonic() + pause
    while time.monotonic() < end:
        shutdown.checkpoint()
        time.sleep(min(0.2, max(end - time.monotonic(), 0)))
    shutdown.checkpoint()
