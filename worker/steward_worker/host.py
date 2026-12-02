"""The worker's side of the platform seam (harness_platform/host.py).

harness_platform owns the Claude Agent SDK loop, the agent registry, the
model policy walker, the price table and the ledger rows; it imports
nothing from an app. The worker hands it what it needs as a Host, following
the meme desk's gateway (DeskLive, make_host):

- settings: the provider key, read from ANTHROPIC_API_KEY_FILE or
  ANTHROPIC_API_KEY on every use; allowed_domains (empty);
- live: the provider guard (a provider with no key is off);
- shutdown: the worker's stop, so a session ends after the turn in flight;
- tools, data_tool_names: the ten treasury tools (tools.py);
- schemas: the role shapes (schema.py);
- sandbox: the permission guard and sandbox settings (policy.py), bound per
  session to that session's audit so a refusal is recorded;
- extract_json: the last resort parse of a session's text result;
- ledger_writer: rows are posted by the team after each session (the SDK
  reports usage once, at its end), so the writer only collects.
"""
from __future__ import annotations

import importlib.util
import json
import re
import sys
import threading
from pathlib import Path
from typing import Any

# The image copies harness_platform beside steward_worker (/app); a checkout
# keeps it in platform/py, put on the path when nothing else provides it.
if importlib.util.find_spec("harness_platform") is None:
    _checkout = Path(__file__).resolve().parents[2] / "platform" / "py"
    if (_checkout / "harness_platform").is_dir():
        sys.path.append(str(_checkout))

from harness_platform import agents as platform_agents  # noqa: E402
from harness_platform import host as platform_host  # noqa: E402

from . import policy, schema, tools  # noqa: E402
from .config import APP_NAME, SETTINGS, WORKER_ROOT, Settings  # noqa: E402

NO_AI = "no AI service is usable for the investigation"

# agents.py reads prompt and protocol files under its ROOT (HARNESS_APP_ROOT,
# /app by default); point it at the worker's own files.
platform_agents.ROOT = WORKER_ROOT


class ProviderOff(Exception):
    """A provider the worker may not call now."""


class StewardLive:
    """The provider guard (host.py's `live`): a provider is off when its key
    is not set. The kill switch, the Investigate pause and the daily budget
    are the core's, read through GET /internal/controls before a run and
    before every step."""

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
        return not self.settings.has_key("anthropic")

    def agent_limits(self, name: str, share: float, turns: int, wall: int) -> tuple[float, int, int]:
        return share, turns, wall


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


class SessionSandbox:
    """host.py's `sandbox` for one session: the guard is bound to the
    session's audit (refusals become end rows) and to the role's tools."""

    ALLOWED_TOOLS = policy.ALLOWED_TOOLS
    DISALLOWED_TOOLS = policy.DISALLOWED_TOOLS

    def __init__(self, audit: Any = None, allowed: frozenset[str] | None = None):
        self.audit = audit
        self.allowed = allowed

    def make_guard(self, run_dir: Path):
        on_refuse = getattr(self.audit, "guard_refused", None)
        return policy.make_guard(run_dir, allowed=self.allowed, on_refuse=on_refuse)

    @staticmethod
    def sandbox_settings() -> dict[str, Any]:
        return policy.sandbox_settings()


def extract_json(text: str) -> dict[str, Any] | None:
    """The first JSON object in a session's text result, or None."""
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
    """ledger_writer: rows are posted to POST /internal/costs by the team
    after the session (LoopResult.rows), so nothing is written here."""
    return None


SHUTDOWN = Shutdown()


def make_host(*, settings: Settings | None = None, live: Any = None, shutdown: Any = None,
              sandbox: Any = None) -> platform_host.Host:
    s = settings or SETTINGS
    return platform_host.Host(name=f"{APP_NAME} worker", settings=s, live=live or StewardLive(s),
                              shutdown=shutdown or SHUTDOWN, tools=tools, data_tool_names=tools.TOOL_NAMES,
                              schemas=schema, sandbox=sandbox or SessionSandbox(), extract_json=extract_json,
                              ledger_writer=_collect)


def session_host(base: platform_host.Host, audit: Any, allowed_tools: tuple[str, ...]) -> platform_host.Host:
    """The base host with the sandbox bound to one session's audit and tools."""
    allowed = frozenset(f"mcp__data__{n}" for n in allowed_tools)
    return base.replace(sandbox=SessionSandbox(audit, allowed))


def start(**kw: Any) -> platform_host.Host:
    """Install the worker's Host as the process default. Called once at start."""
    h = make_host(**kw)
    platform_host.install(h)
    return h
