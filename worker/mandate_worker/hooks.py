"""The audit: every step is written to the core (POST /internal/tool_calls)
before it runs and closed after; Stop everything is honoured between steps.
The run directory keeps a local audit.jsonl.

harness_platform's native tool loop calls `record` and `record_result`
(synchronous) around each dispatch; those only write the local file. The
core rows are written by `begin` and `end`, which tools.dispatch awaits.

A step the core cannot record does not run: the begin row is the record
the Session page shows, so a step without one would be invisible."""
from __future__ import annotations

import json
import time
from pathlib import Path
from typing import Any

from .core_api import CoreAPI
from .policy import redact_text

KILLED = "Stop everything is on; the step was not run and the work is stopping"


class Audit:
    def __init__(self, core: CoreAPI, ctx: Any, run_dir: Path) -> None:
        self.core = core
        self.ctx = ctx
        self.run_id = ctx.run_id
        self.run_dir = run_dir
        self.path = run_dir / "audit.jsonl"
        self.conn = ctx.conn
        self.snapshots: dict[str, str] = {}
        self.seq = 0
        self.refused: list[tuple[str, str]] = []

    @property
    def killed(self) -> bool:
        return bool(self.ctx.conn.killed)

    def _write(self, record: dict[str, Any]) -> None:
        record["ts"] = time.time()
        try:
            with self.path.open("a") as fh:
                fh.write(json.dumps(record, default=str) + "\n")
        except OSError:
            pass

    # --- the native loop's synchronous calls: the local file only ---

    def record(self, tool: str, tool_input: dict[str, Any]) -> None:
        self._write({"event": "pre", "tool": tool, "input": tool_input})

    def record_result(self, tool: str, result: str, allowed: bool) -> None:
        self._write({"event": "post", "tool": tool, "output_excerpt": redact_text(result)[:500], "allowed": allowed})

    # --- the core rows ---

    async def begin(self, tool: str, tool_input: dict[str, Any]) -> tuple[int | None, str | None]:
        """Write the step before it runs. Returns (call id, refusal or None)."""
        self.seq += 1
        try:
            got = await self.core.tool_call_begin(refs=self.ctx.refs(), seq=self.seq,
                                                  tool=tool.removeprefix("mcp__data__"), input=tool_input)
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
            self.ctx.conn.killed = True
            return call_id, KILLED
        return call_id, None

    async def end(self, call_id: int | None, *, ok: bool, excerpt: str = "", fact_ids: list[int] | None = None,
                  ms: int | None = None, refused_reason: str | None = None) -> None:
        if refused_reason:
            self.refused.append((str(call_id), refused_reason))
        self._write({"event": "end", "call_id": call_id, "ok": ok, "refused_reason": refused_reason})
        if call_id is None:
            return
        try:
            await self.core.tool_call_end(call_id, ok=ok, result_excerpt=redact_text(excerpt), fact_ids=fact_ids or [],
                                          ms=ms, refused_reason=refused_reason)
        except Exception as exc:
            print(f"audit: could not record the end of step {call_id}: {type(exc).__name__}", flush=True)
