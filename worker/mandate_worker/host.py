"""The worker's side of the platform seam (harness_platform/host.py).

harness_platform owns the native tool loop (loops/native.py: OpenAI-style
function calling, which it uses for Gemini through Google's compatible
endpoint), the agent registry, the model policy walker, the price table and
the ledger rows; it imports nothing from an app. The worker hands it what
it needs as a Host, following the meme desk's gateway (DeskLive, make_host):

- settings: the Gemini key, read at each use (config.py);
- live: the provider guard (a provider with no key is off);
- db: kill_switch_on(conn), read by the native loop between turns; `conn`
  is the session's Switches (tools.py), kept current by its steps and its
  heartbeat;
- shutdown: the worker's stop, so a session ends after the turn in flight;
- tools, data_tool_names: the ten treasury tools (tools.py);
- schemas: the role shapes (schema.py);
- extract_json: the last resort parse of a text result;
- ledger_writer: the team posts each session's rows (LoopResult.rows) to
  the core after the session, so the writer only satisfies the contract.
"""
from __future__ import annotations

import importlib.util
import json
import re
import sys
import threading
from pathlib import Path
from typing import Any

# The image copies harness_platform beside mandate_worker (/app); a checkout
# keeps it in platform/py, put on the path when nothing else provides it.
if importlib.util.find_spec("harness_platform") is None:
    _checkout = Path(__file__).resolve().parents[2] / "platform" / "py"
    if (_checkout / "harness_platform").is_dir():
        sys.path.append(str(_checkout))

from harness_platform import agents as platform_agents  # noqa: E402
from harness_platform import host as platform_host  # noqa: E402

from . import schema, tools  # noqa: E402
from .config import APP_NAME, SETTINGS, WORKER_ROOT, Settings  # noqa: E402

NO_AI = "no AI service is usable"

# agents.py reads prompt and protocol files under its ROOT (HARNESS_APP_ROOT,
# /app by default); point it at the worker's own files.
platform_agents.ROOT = WORKER_ROOT


class ProviderOff(Exception):
    """A provider the worker may not call now."""


class MandateLive:
    """The provider guard (host.py's `live`): a provider is off when its key
    is not set. Stop everything, the pauses and each team's budget are the
    core's, read through GET /internal/controls."""

    ProviderOff = ProviderOff
    NO_AI = NO_AI
    CURRENT = None

    def __init__(self, settings: Settings):
        self.settings = settings

    def guard(self, provider: str) -> None:
        if not self.settings.has_key(provider):
            raise ProviderOff(f"{provider}: no key set")

    def stop_reason(self, provider: str) -> str | None:
        return None if self.settings.has_key(provider) else "no key set"

    def all_off(self) -> bool:
        return not self.settings.any_key()

    def agent_limits(self, name: str, share: float, turns: int, wall: int) -> tuple[float, int, int]:
        return share, turns, wall


class SwitchDB:
    """host.py's `db`: only the kill switch, from the session's Switches."""

    @staticmethod
    def kill_switch_on(conn: Any) -> bool:
        return bool(getattr(conn, "killed", False))


class Shutdown:
    """The worker's stop (host.py's `shutdown`): set on SIGTERM; the turn in
    flight finishes, no new one starts."""

    class Interrupted(Exception):
        pass

    def __init__(self) -> None:
        self.event = threading.Event()

    def request(self) -> None:
        self.event.set()

    def requested(self) -> bool:
        return self.event.is_set()

    def checkpoint(self) -> None:
        if self.event.is_set():
            raise self.Interrupted(f"the {APP_NAME} worker is stopping")

    def alarm_left(self) -> float | None:
        return None


def extract_json(text: str) -> dict[str, Any] | None:
    """The first JSON object in a text result, or None."""
    text = (text or "").strip()
    if text.startswith("```"):
        text = re.sub(r"^```[a-z]*\n?", "", text)
        text = re.sub(r"\n?```$", "", text)
    m = re.search(r"\{.*\}", text, re.S)
    if not m:
        return None
    try:
        got = json.loads(m.group(0))
    except json.JSONDecodeError:
        return None
    return got if isinstance(got, dict) else None


def _collect(conn: Any, run_id: str, row: Any) -> None:
    """ledger_writer: rows are posted to POST /internal/costs after the session."""
    return None


SHUTDOWN = Shutdown()


def make_host(*, settings: Settings | None = None, live: Any = None, shutdown: Any = None) -> platform_host.Host:
    s = settings or SETTINGS
    return platform_host.Host(name=f"{APP_NAME} worker", settings=s, live=live or MandateLive(s), db=SwitchDB(),
                              shutdown=shutdown or SHUTDOWN, tools=tools, data_tool_names=tools.TOOL_NAMES,
                              schemas=schema, extract_json=extract_json, ledger_writer=_collect)


def start(**kw: Any) -> platform_host.Host:
    """Install the worker's Host as the process default. Called once at start."""
    h = make_host(**kw)
    platform_host.install(h)
    return h
