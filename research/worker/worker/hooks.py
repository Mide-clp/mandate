"""Audit hooks: every tool call is written to the run's audit log and to
Postgres, and the kill switch is honoured between tool calls."""
from __future__ import annotations

import hashlib
import json
import time
from pathlib import Path
from typing import Any

from claude_agent_sdk import HookMatcher

from . import db
from .policy import path_denial


def _deny(reason: str) -> dict[str, Any]:
    return {"hookSpecificOutput": {"hookEventName": "PreToolUse", "permissionDecision": "deny",
                                   "permissionDecisionReason": reason}}


class Audit:
    def __init__(self, run_id: str, run_dir: Path, conn) -> None:
        self.run_id = run_id
        self.run_dir = run_dir
        self.path = run_dir / "audit.jsonl"
        self.conn = conn
        self.snap_dir = run_dir / "snapshots"
        self.snapshots: dict[str, str] = {}  # url -> sha256, filled as fetches happen

    def _write(self, record: dict[str, Any]) -> None:
        record["ts"] = time.time()
        with self.path.open("a") as fh:
            fh.write(json.dumps(record, default=str) + "\n")

    async def pre(self, input_data: dict[str, Any], tool_use_id: str | None, context: Any) -> dict[str, Any]:
        tool = input_data.get("tool_name", "?")
        tool_input = input_data.get("tool_input", {})
        self._write({"event": "pre", "tool": tool, "input": tool_input, "tool_use_id": tool_use_id})
        db.record_tool_call(self.conn, self.run_id, tool, tool_input)
        if db.kill_switch_on(self.conn):
            return _deny("kill switch is on; the run is being stopped")
        # The file tools stay inside the run directory even if a settings
        # change ever pre-approves them (an allowed tool skips the guard).
        why = path_denial(tool, tool_input if isinstance(tool_input, dict) else {}, self.run_dir)
        if why:
            return _deny(why)
        return {}

    async def post(self, input_data: dict[str, Any], tool_use_id: str | None, context: Any) -> dict[str, Any]:
        response = input_data.get("tool_response")
        excerpt = (json.dumps(response, default=str) if response is not None else "")[:2000]
        if input_data.get("tool_name") == "WebFetch":
            self._snapshot(input_data.get("tool_input", {}).get("url"), response)
        self._write({"event": "post", "tool": input_data.get("tool_name", "?"), "output_excerpt": excerpt, "tool_use_id": tool_use_id})
        return {}

    def _snapshot(self, url: str | None, response: Any) -> None:
        """Keep the fetched body under its hash so a cited page survives deletion."""
        if not url or response is None:
            return
        body = response if isinstance(response, str) else json.dumps(response, default=str)
        digest = hashlib.sha256(body.encode("utf-8", "replace")).hexdigest()
        self.snap_dir.mkdir(parents=True, exist_ok=True)
        path = self.snap_dir / f"{digest}.txt"
        if not path.exists():
            path.write_text(f"# url: {url}\n# fetched_at: {time.strftime('%Y-%m-%dT%H:%M:%SZ', time.gmtime())}\n\n{body}")
        self.snapshots[url] = digest
        db.record_snapshot(self.conn, self.run_id, url, digest, len(body), str(path))

    # The native loop has no hooks; it calls these directly.
    def record(self, tool: str, tool_input: dict[str, Any]) -> None:
        self._write({"event": "pre", "tool": tool, "input": tool_input})
        db.record_tool_call(self.conn, self.run_id, tool, tool_input)

    def record_result(self, tool: str, result: str, allowed: bool) -> None:
        self._write({"event": "post", "tool": tool, "output_excerpt": result[:2000], "allowed": allowed})

    def matchers(self) -> dict[str, list[HookMatcher]]:
        return {
            "PreToolUse": [HookMatcher(hooks=[self.pre])],
            "PostToolUse": [HookMatcher(hooks=[self.post])],
        }
