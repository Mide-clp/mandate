"""Audit hooks: every step is written to the core (POST /internal/tool_calls)
before it runs, and its outcome after; the kill switch is honoured between
steps. The run directory keeps a local audit.jsonl beside the transcript.

A step the core cannot record does not run: the begin row is the record
the Session page shows, so a step without one would be invisible."""
from __future__ import annotations

import json
import time
from pathlib import Path
from typing import Any

from claude_agent_sdk import HookMatcher

from .core_api import CoreAPI
from .policy import path_denial, redact_text
from .tools import ToolContext, call_key, dispatch

EXCERPT_CHARS = 2000
KILLED = "Stop everything is on; the step was not run and the investigation is stopping"


def _deny(reason: str) -> dict[str, Any]:
    return {"hookSpecificOutput": {"hookEventName": "PreToolUse", "permissionDecision": "deny",
                                   "permissionDecisionReason": reason}}


def _tool_label(name: str) -> str:
    return name.removeprefix("mcp__data__")


def _excerpt(response: Any) -> str:
    if response is None:
        return ""
    if isinstance(response, dict) and isinstance(response.get("content"), list):
        texts = [c.get("text", "") for c in response["content"] if isinstance(c, dict)]
        body = "\n".join(t for t in texts if t)
    elif isinstance(response, list):
        texts = [c.get("text", "") for c in response if isinstance(c, dict)]
        body = "\n".join(t for t in texts if t) or json.dumps(response, default=str)
    elif isinstance(response, str):
        body = response
    else:
        body = json.dumps(response, default=str)
    return redact_text(body)[:EXCERPT_CHARS]


class Audit:
    def __init__(self, core: CoreAPI, ctx: ToolContext, run_dir: Path) -> None:
        self.core = core
        self.ctx = ctx
        self.run_id = ctx.run_id
        self.run_dir = run_dir
        self.path = run_dir / "audit.jsonl"
        self.conn = None              # read by harness_platform; the worker has no database connection
        self.snapshots: dict[str, str] = {}
        self.seq = 0
        # tool_use_id or call key -> (call id, started monotonic, tool, input)
        self._open: dict[str, tuple[int | None, float, str, dict[str, Any]]] = {}
        self.refused: list[tuple[str, str]] = []
        self.killed = False

    def _write(self, record: dict[str, Any]) -> None:
        record["ts"] = time.time()
        try:
            with self.path.open("a") as fh:
                fh.write(json.dumps(record, default=str) + "\n")
        except OSError:
            pass

    async def _begin(self, tool: str, tool_input: dict[str, Any]) -> tuple[int | None, str | None]:
        """Write the step before it runs. Returns (call id, refusal or None)."""
        self.seq += 1
        self._write({"event": "pre", "tool": tool, "input": tool_input, "seq": self.seq})
        try:
            got = await self.core.tool_call_begin(run_id=self.ctx.run_id, session_id=self.ctx.session_id,
                                                  ask_id=self.ctx.ask_id, seq=self.seq, tool=_tool_label(tool),
                                                  input=tool_input)
        except Exception as exc:
            return None, f"the step could not be recorded, so it was not run ({type(exc).__name__})"
        call_id = got.get("id")
        if got.get("refused"):
            return call_id, str(got["refused"])
        try:
            controls = await self.core.controls()
        except Exception as exc:
            return call_id, f"the switches could not be read, so the step was not run ({type(exc).__name__})"
        if controls.get("killed"):
            self.killed = True
            return call_id, KILLED
        return call_id, None

    async def _end(self, call_id: int | None, *, ok: bool, excerpt: str = "", fact_ids: list[int] | None = None,
                   ms: int | None = None, refused_reason: str | None = None) -> None:
        self._write({"event": "post", "call_id": call_id, "ok": ok, "refused_reason": refused_reason,
                     "output_excerpt": excerpt[:500]})
        if call_id is None:
            return
        try:
            await self.core.tool_call_end(call_id, ok=ok, result_excerpt=excerpt, fact_ids=fact_ids or [], ms=ms,
                                          refused_reason=refused_reason)
        except Exception as exc:
            print(f"audit: could not record the end of step {call_id}: {type(exc).__name__}", flush=True)

    # --- the SDK hooks ---

    async def pre(self, input_data: dict[str, Any], tool_use_id: str | None, context: Any) -> dict[str, Any]:
        tool = input_data.get("tool_name", "?")
        tool_input = input_data.get("tool_input") or {}
        if not isinstance(tool_input, dict):
            tool_input = {"value": tool_input}
        call_id, why = await self._begin(tool, tool_input)
        if why is None:
            why = path_denial(tool, tool_input, self.run_dir)
        if why is not None:
            self.refused.append((tool, why))
            await self._end(call_id, ok=False, refused_reason=why)
            return _deny(why)
        entry = (call_id, time.monotonic(), tool, tool_input)
        self._open[tool_use_id or call_key(tool, tool_input)] = entry
        self._open.setdefault(call_key(tool, tool_input), entry)
        return {}

    def _take(self, tool_use_id: str | None, tool: str, tool_input: dict[str, Any]):
        key = call_key(tool, tool_input)
        entry = self._open.pop(tool_use_id, None) if tool_use_id else None
        alt = self._open.pop(key, None)
        return entry or alt

    async def post(self, input_data: dict[str, Any], tool_use_id: str | None, context: Any) -> dict[str, Any]:
        tool = input_data.get("tool_name", "?")
        tool_input = input_data.get("tool_input") or {}
        entry = self._take(tool_use_id, tool, tool_input if isinstance(tool_input, dict) else {})
        response = input_data.get("tool_response")
        is_error = isinstance(response, dict) and bool(response.get("is_error") or response.get("isError"))
        call_id, started = (entry[0], entry[1]) if entry else (None, time.monotonic())
        await self._end(call_id, ok=not is_error, excerpt=_excerpt(response),
                        fact_ids=self.ctx.by_call.get(call_key(tool, tool_input if isinstance(tool_input, dict) else {}), []),
                        ms=int((time.monotonic() - started) * 1000))
        return {}

    async def failure(self, input_data: dict[str, Any], tool_use_id: str | None, context: Any) -> dict[str, Any]:
        tool = input_data.get("tool_name", "?")
        tool_input = input_data.get("tool_input") or {}
        entry = self._take(tool_use_id, tool, tool_input if isinstance(tool_input, dict) else {})
        call_id, started = (entry[0], entry[1]) if entry else (None, time.monotonic())
        await self._end(call_id, ok=False, excerpt=redact_text(str(input_data.get("error") or ""))[:EXCERPT_CHARS],
                        ms=int((time.monotonic() - started) * 1000))
        return {}

    async def guard_refused(self, tool: str, tool_input: dict[str, Any], reason: str) -> None:
        """The permission guard refused a call the pre hook already opened
        (or, if the hook did not run, one that has no row yet)."""
        self.refused.append((tool, reason))
        entry = self._take(None, tool, tool_input)
        if entry is None:
            call_id, _ = await self._begin(tool, tool_input)
        else:
            call_id = entry[0]
        await self._end(call_id, ok=False, refused_reason=reason)

    def matchers(self) -> dict[str, list[HookMatcher]]:
        return {
            "PreToolUse": [HookMatcher(hooks=[self.pre])],
            "PostToolUse": [HookMatcher(hooks=[self.post])],
            "PostToolUseFailure": [HookMatcher(hooks=[self.failure])],
        }

    # --- code-driven steps (the single-call ask gathers its facts this way) ---

    async def run_tool(self, name: str, args: dict[str, Any]) -> tuple[str, bool]:
        """Record, run and close one tool call made by code, not by the model."""
        call_id, why = await self._begin(name, args)
        if why is not None:
            self.refused.append((name, why))
            await self._end(call_id, ok=False, refused_reason=why)
            return f"refused: {why}", False
        started = time.monotonic()
        text, allowed = await dispatch(self.ctx, name, args)
        ok = allowed and not text.startswith(("unavailable:", "error:", "denied:", "refused"))
        await self._end(call_id, ok=ok, excerpt=text[:EXCERPT_CHARS], fact_ids=self.ctx.by_call.get(call_key(name, args), []),
                        ms=int((time.monotonic() - started) * 1000))
        return text, ok
