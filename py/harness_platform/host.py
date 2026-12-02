"""The platform seam (M5 WP): what an app hands the model gateway instead of
the gateway importing the app.

Until M5 the gateway reached into the research worker for its settings, live
guard, shutdown, database helpers, tool registry, report schemas and sandbox
policy (`from worker...` in about 25 places), so no other app could import
it (M1.C9). Now an app passes those in as a Host:

- once at start, `host.install(Host(...))`, the process default;
- or per call, `host=` on `oneshot.complete`, `loops.native.run` and
  `loops.claude_sdk.run` (and `using(h)` around any other call), which wins
  over the default for that call and everything it calls, async tasks
  included (a context variable).

The research worker installs its own in `worker/__init__.py`, each field a
`Lazy` reference to the module it used to be imported from, resolved at use
time exactly as the old function level imports were, so test patches of
`worker.live.guard` and the like still reach the gateway.

What each field must offer (duck typed; only what a code path uses is read):

  settings        anthropic_api_key, anthropic_workspace_id, deepseek_api_key,
                  gemini_api_key; allowed_domains (Claude Agent SDK loop)
  live            guard(provider) raising ProviderOff; ProviderOff;
                  stop_reason(provider); all_off(); NO_AI; CURRENT (the live
                  knobs the native loop's Limits.from_live reads);
                  agent_limits(name, share, turns, wall) (agents.load_registry)
  shutdown        checkpoint(); requested(); alarm_left(); Interrupted
                  (optional: none given means the app never stops mid call)
  db              kill_switch_on(conn) (native loop); write_ledger_row_now(conn,
                  run_id, row) (the ledger sink, unless ledger_writer is
                  given); the research job helpers deadline.fail_timed_out and
                  evals use (refresh_job_costs, finish_bundle, emit, connect)
  ledger_writer   optional callable(conn, run_id, row): where emit_row writes
                  a row inside ledger_sink (the desk: platform.record_cost)
  tools           ToolContext, dispatch(ctx, name, args), to_openai(names),
                  REGISTRY, claim_model(market)
  data_tool_names the typed data tools the SDK loop serves over MCP
  schemas         SCHEMAS (name to a class with model_validate and
                  model_dump), json_schema(name); the research report classes
                  and MAX_CLAIMS, MAX_LIST_ITEMS for its partial reports
  sandbox         ALLOWED_TOOLS, DISALLOWED_TOOLS, make_guard(run_dir),
                  sandbox_settings() (the Claude Agent SDK loop)
  claims          drop_unknown_claims (the research eval replay)
  extract_json    callable(text) -> dict or None, the SDK loop's last resort
                  parse of a session's text result

This module imports nothing from any app.
"""
from __future__ import annotations

import contextvars
import importlib
from collections.abc import Iterator
from contextlib import contextmanager
from typing import Any

FIELDS = ("settings", "live", "shutdown", "db", "ledger_writer", "tools", "data_tool_names", "schemas", "sandbox",
          "claims", "extract_json")


class MissingDependency(RuntimeError):
    """A code path needs something its app did not pass in."""


class Lazy:
    """A module, or one attribute of it, resolved on every use (the module
    is cached by the import system; the attribute is read fresh, so a patch
    of it is seen)."""

    def __init__(self, module: str, attr: str | None = None):
        self.module, self.attr = module, attr

    def resolve(self) -> Any:
        m = importlib.import_module(self.module)
        return getattr(m, self.attr) if self.attr else m

    def __repr__(self) -> str:
        return f"Lazy({self.module}{'.' + self.attr if self.attr else ''})"


class Host:
    """An app's dependencies. A field left out is None; `need` names it."""

    def __init__(self, *, name: str = "app", **given: Any):
        unknown = sorted(set(given) - set(FIELDS))
        if unknown:
            raise TypeError(f"Host: unknown field(s) {', '.join(unknown)}; the fields are {', '.join(FIELDS)}")
        self.name = name
        self._given = dict(given)

    def __getattr__(self, field: str) -> Any:
        if field.startswith("_") or field not in FIELDS:
            raise AttributeError(field)
        v = self._given.get(field)
        return v.resolve() if isinstance(v, Lazy) else v

    def need(self, field: str) -> Any:
        v = getattr(self, field)
        if v is None:
            raise MissingDependency(f"harness_platform: the {self.name} passed no {field}; give it in its Host "
                                    f"(harness_platform.host.install, or host= on the call)")
        return v

    def replace(self, **given: Any) -> "Host":
        return Host(name=self.name, **{**self._given, **given})


_DEFAULT: Host | None = None
_CURRENT: contextvars.ContextVar[Host | None] = contextvars.ContextVar("harness_platform_host", default=None)


def install(h: Host | None) -> Host | None:
    """Set the process default (None clears it); returns the previous one."""
    global _DEFAULT
    old, _DEFAULT = _DEFAULT, h
    return old


def installed() -> Host | None:
    return _DEFAULT


def current() -> Host:
    """The host of this call: the one `using` set, else the installed one."""
    h = _CURRENT.get() or _DEFAULT
    if h is None:
        raise MissingDependency("harness_platform: no Host; the app installs one at start "
                                "(harness_platform.host.install) or passes host= on the call")
    return h


@contextmanager
def using(h: Host | None) -> Iterator[Host]:
    """Run a block with `h` as the host (None keeps the current one)."""
    if h is None:
        yield current()
        return
    token = _CURRENT.set(h)
    try:
        yield h
    finally:
        _CURRENT.reset(token)


class _NoShutdown:
    """For an app that passes no shutdown: it never asks a call to stop."""

    class Interrupted(Exception):
        pass

    @staticmethod
    def checkpoint() -> None:
        return None

    @staticmethod
    def requested() -> bool:
        return False

    @staticmethod
    def alarm_left() -> float | None:
        return None


NO_SHUTDOWN = _NoShutdown()


def shutdown() -> Any:
    """The current app's shutdown, or one that never stops."""
    s = current().shutdown
    return s if s is not None else NO_SHUTDOWN


class Ref:
    """A module level stand in for one field of the current host, so code
    written `db.kill_switch_on(conn)` reads the caller's db at call time. An
    attribute set on it (a test's patch.object) shadows the host's until it
    is deleted."""

    def __init__(self, field: str):
        object.__setattr__(self, "_field", field)

    def _target(self) -> Any:
        field = object.__getattribute__(self, "_field")
        if field == "shutdown":
            return shutdown()
        return current().need(field)

    def __getattr__(self, name: str) -> Any:
        return getattr(self._target(), name)

    def __repr__(self) -> str:
        return f"<host {object.__getattribute__(self, '_field')}>"
