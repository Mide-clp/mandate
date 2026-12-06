"""One AI role's session, shared by the investigation team and the other
roles (reviewer, drafter, case replier).

The model loop is swappable: `runner(call)` runs one session and returns a
longtail_worker LoopResult. The default is longtail_worker's native tool
loop (loops/native.py), which reaches Gemini through Google's
OpenAI-compatible endpoint with function calling; tests pass a fake runner,
or the real loop over a fake provider transport. Neither needs a key or a
network.

`run_session` walks the job's model list (a provider with no key or no
native endpoint is skipped; the next row is tried after a provider
problem), posts each response's cost row to the core with the caller's ids,
beats a heartbeat and keeps the session's view of Stop everything current."""
from __future__ import annotations

import asyncio
from collections.abc import Awaitable, Callable
from dataclasses import dataclass, field, replace
from decimal import Decimal
from pathlib import Path
from typing import Any

from longtail_worker import host as platform_host
from longtail_worker import models as platform_models
from longtail_worker.agents import AgentSpec
from longtail_worker.loops import LedgerRow, LoopResult
from longtail_worker.models import Choice

from . import jobs
from .config import Settings
from .core_api import CoreAPI
from .hooks import Audit
from .host import SHUTDOWN
from .tools import ToolContext


@dataclass
class RoleCall:
    """One role's session, as a runner receives it."""
    role: str
    spec: AgentSpec
    choice: Choice
    system_prompt: str
    task: str
    schema_name: str
    tools: tuple[str, ...]
    run_dir: Path
    audit: Audit
    ctx: ToolContext
    max_turns: int
    wall_seconds: int
    budget_usd: float
    host: platform_host.Host
    attempt: int = 1

    @property
    def model(self) -> str:
        return self.choice.model


Runner = Callable[[RoleCall], Awaitable[LoopResult]]


async def native_runner(call: RoleCall) -> LoopResult:
    """The default runner: longtail_worker's native tool loop."""
    from longtail_worker.loops import native
    return await native.run(call.choice, call.system_prompt, call.task, call.tools, call.schema_name, call.ctx,
                            max_turns=call.max_turns, wall_seconds=call.wall_seconds, budget_usd=call.budget_usd,
                            audit=call.audit, role=call.role, limits=native.Limits(), host=call.host)


def tokens_of(row: LedgerRow) -> tuple[int, int]:
    tin = sum(v or 0 for v in (row.uncached_input, row.cache_write_5m, row.cache_write_1h, row.cache_read))
    return tin, row.output or 0


def row_usd(row: LedgerRow) -> float:
    """What a call cost: its priced cost, else its estimate. A call that has
    no price and used no tokens never reached the model (the connection
    failed), so it cost nothing and is not counted against the day."""
    if tokens_of(row) == (0, 0):
        return 0.0  # Google bills tokens: none read and none written is $0
    if row.cost_usd is not None:
        return float(row.cost_usd)
    return float(row.estimated_usd or Decimal(0))


def budget_of(controls: dict[str, Any]) -> float | None:
    v = controls.get("budget_left_usd")
    if isinstance(v, (int, float)) and not isinstance(v, bool):
        return float(v)
    return None


NO_MODEL = "no model in this job's list can run now (no key for its provider)"


@dataclass
class Session:
    """What one session needs besides its task."""
    core: CoreAPI
    runner: Runner
    host: platform_host.Host
    settings: Settings
    role: str
    spec: AgentSpec
    job: jobs.Job
    ctx: ToolContext
    run_dir: Path
    cost_refs: dict[str, Any]
    budget_left: float | None = None
    heartbeat: Callable[[], Awaitable[Any]] | None = None
    heartbeat_seconds: float = 0
    tools: tuple[str, ...] | None = None
    audit: Audit | None = field(default=None, init=False)

    async def run(self, task: str, *, attempt: int = 1) -> tuple[LoopResult, str]:
        """(result, model used). Shutdown.Interrupted propagates."""
        self.run_dir.mkdir(parents=True, exist_ok=True)
        if self.ctx.run_dir is None:
            self.ctx.run_dir = self.run_dir
        tools = self.spec.tools if self.tools is None else self.tools
        self.ctx.allowed = frozenset(tools)
        if self.audit is None:
            self.audit = Audit(self.core, self.ctx, self.run_dir)
            self.ctx.audit = self.audit
        budget = self.job.budget_usd
        if self.budget_left is not None:
            budget = max(0.0, min(budget, self.budget_left))
        choices = self.job.usable(self.settings)
        res = LoopResult(None, 0, NO_MODEL)
        used = self.job.models[0].model if self.job.models else ""
        beat = asyncio.create_task(self._beat())
        spent = 0.0  # every try's cost, a failed first model's included
        try:
            for choice in choices:
                used = choice.model
                call = RoleCall(role=self.role, spec=self.spec, choice=choice, system_prompt=self.spec.system_prompt,
                                task=task, schema_name=self.spec.output_schema, tools=tuple(tools), run_dir=self.run_dir,
                                audit=self.audit, ctx=self.ctx, max_turns=self.job.max_turns,
                                wall_seconds=self.job.wall_seconds, budget_usd=budget, host=self.host, attempt=attempt)
                try:
                    res = await self.runner(call)
                except SHUTDOWN.Interrupted:
                    raise
                except Exception as exc:
                    res = LoopResult(None, 0, f"{type(exc).__name__}: {exc}")
                await self._post_costs(res.rows, choice.model)
                spent += float(res.counted_usd)
                if res.ok or not platform_models.is_provider_outage(res.error):
                    break
                print(f"{self.role} on {choice.model} hit a provider problem; trying the next model", flush=True)
        finally:
            beat.cancel()
        if self.budget_left is not None:
            self.budget_left -= spent
        if self.audit.killed and res.ok:
            # Stop everything came on during the session: its output is not used
            res = replace(res, output=None, error="Stop everything is on")
        return res, used

    async def _beat(self) -> None:
        if self.heartbeat_seconds <= 0:
            return
        while True:
            await asyncio.sleep(self.heartbeat_seconds)
            try:
                if self.heartbeat is not None:
                    await self.heartbeat()
                controls = await self.core.controls()
                if controls.get("killed"):
                    self.ctx.conn.killed = True     # the native loop stops before its next turn
            except Exception as exc:
                print(f"{self.role}: heartbeat failed: {type(exc).__name__}", flush=True)

    async def _post_costs(self, rows: list[LedgerRow], model: str) -> None:
        for row in rows:
            tin, tout = tokens_of(row)
            try:
                await self.core.post_cost(refs=self.cost_refs, role=self.role, model=row.model or model,
                                          tokens_in=tin, tokens_out=tout, usd=row_usd(row))
            except Exception as exc:
                print(f"{self.role}: a cost row was not recorded: {type(exc).__name__}: {exc}", flush=True)
