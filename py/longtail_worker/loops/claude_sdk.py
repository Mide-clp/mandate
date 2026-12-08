"""One Claude Agent SDK session for each role.

The session has the composed prompt of the role, the built-in tools under the
permission guard, and the typed data tools as an in-process MCP server
("data"). The data tools use the same dispatch and failure memory as the
native loop. The session also has the audit hooks, the nested sandbox and the
caps of the role. A researcher with no evidence after the no-data turn limit
stops and reports "no usable data", as on the native loop."""
from __future__ import annotations

import asyncio
from datetime import datetime, timezone
from typing import Any

from claude_agent_sdk import AssistantMessage, ClaudeAgentOptions, ResultMessage, SdkMcpTool, create_sdk_mcp_server, query

from .. import calls, prices
from ..host import Host, Ref, current, using
from . import LoopResult, emit_row, no_result_row, sdk_rows
from .finalize import NO_DATA, evidence_count, is_researcher, market_of_schema, no_data_report, partial_report

# The settings (API keys and allowed domains) and shutdown of the caller, read
# at call time (host.py).
SETTINGS = Ref("settings")
shutdown = Ref("shutdown")


def data_server(ctx, names: tuple[str, ...]):
    """The typed data tools named in the tools of the role, as an in-process
    MCP server. Each call goes through tools.dispatch, so failure memory and
    the fetch rules are the same as in the native loop."""
    h = current()
    NAMES = h.data_tool_names or ()
    tools_mod = h.need("tools") if names else None

    def wrap(name: str):
        async def handler(args: dict[str, Any]) -> dict[str, Any]:
            text, allowed = await tools_mod.dispatch(ctx, name, args or {})
            return {"content": [{"type": "text", "text": text}], "is_error": not allowed}
        return handler

    chosen = [n for n in names if n in NAMES]
    if not chosen:
        return None, []
    REGISTRY = tools_mod.REGISTRY
    tools = [SdkMcpTool(n, REGISTRY[n].description, REGISTRY[n].parameters, wrap(n)) for n in chosen]
    return create_sdk_mcp_server("data", tools=tools), [f"mcp__data__{n}" for n in chosen]


async def run(model: str, system_prompt: str, task: str, schema_name: str, run_dir, audit, *,
              max_turns: int, wall_seconds: int, budget_usd: float, role: str | None = None,
              ctx=None, tools: tuple[str, ...] = (), no_data_turns: int | None = None,
              host: Host | None = None) -> LoopResult:
    """The session of one role. `audit` is the audit of the caller (hooks:
    matchers(), snapshots, run_id, conn). `host` is the dependencies of the
    caller (host.py) for this session. None uses the installed host."""
    with using(host):
        return await _run(model, system_prompt, task, schema_name, run_dir, audit, max_turns=max_turns,
                          wall_seconds=wall_seconds, budget_usd=budget_usd, role=role, ctx=ctx, tools=tools,
                          no_data_turns=no_data_turns)


async def _run(model: str, system_prompt: str, task: str, schema_name: str, run_dir, audit, *,
               max_turns: int, wall_seconds: int, budget_usd: float, role: str | None,
               ctx, tools: tuple[str, ...], no_data_turns: int | None) -> LoopResult:
    h = current()
    live = h.need("live")
    schemas = h.need("schemas")
    SCHEMAS, json_schema = schemas.SCHEMAS, schemas.json_schema
    sandbox = h.need("sandbox")
    live.guard("anthropic")  # If turned off, the SDK never starts.
    if ctx is None:
        _S = h.need("settings")
        ToolContext = h.need("tools").ToolContext
        ctx = ToolContext(str(getattr(audit, "run_id", "sdk")), run_dir, getattr(audit, "conn", None), _S.allowed_domains,
                          snapshots=audit.snapshots, market=market_of_schema(schema_name))
    server, mcp_names = data_server(ctx, tools)
    if no_data_turns is None:
        no_data_turns = int(getattr(live.CURRENT, "no_data_turns", 4))
    market = market_of_schema(schema_name)
    no_data_exit = is_researcher(schema_name, role) and no_data_turns > 0
    model_cls = SCHEMAS[schema_name]
    # The per request limit of the CLI (Claude Code reads API_TIMEOUT_MS),
    # sized as a native research turn (calls.py). The wall clock above it
    # still ends the session.
    env = {"ANTHROPIC_API_KEY": SETTINGS.anthropic_api_key or "",
           "API_TIMEOUT_MS": str(int(calls.seconds_for("research") * 1000))}
    if SETTINGS.anthropic_workspace_id:
        env["ANTHROPIC_CUSTOM_HEADERS"] = f"anthropic-workspace-id: {SETTINGS.anthropic_workspace_id}"
    options = ClaudeAgentOptions(
        model=model, cwd=str(run_dir), system_prompt=system_prompt, setting_sources=[],
        allowed_tools=sandbox.ALLOWED_TOOLS, disallowed_tools=sandbox.DISALLOWED_TOOLS, permission_mode="default",
        can_use_tool=sandbox.make_guard(run_dir), hooks=audit.matchers(), sandbox=sandbox.sandbox_settings(),
        max_turns=max_turns, max_budget_usd=budget_usd,
        output_format={"type": "json_schema", "schema": json_schema(schema_name)}, env=env,
        **({"mcp_servers": {"data": server}} if server is not None else {}),
    )
    result: ResultMessage | None = None
    called_at = datetime.now(timezone.utc)
    transcript = run_dir / "transcript.log"

    seen_turns = 0
    no_data = False

    async def consume() -> None:
        nonlocal result, seen_turns, no_data
        with transcript.open("a") as fh:
            async for message in query(prompt=task, options=options):
                if isinstance(message, AssistantMessage):
                    shutdown.checkpoint()  # The worker is stopping: end the session after this turn.
                    for block in message.content:
                        text = getattr(block, "text", None)
                        if text:
                            fh.write(text + "\n")
                        name = getattr(block, "name", None)
                        if name and not name.startswith("mcp__data__") and name not in ("Write", "Edit", "Read"):
                            ctx.tried.append(f"{name}({str(getattr(block, 'input', ''))[:140]})")
                    seen_turns += 1
                    if no_data_exit and seen_turns >= no_data_turns and evidence_count(run_dir, market) == 0:
                        no_data = True
                        return  # Closes the session, so nothing more is billed.
                elif isinstance(message, ResultMessage):
                    result = message

    error: str | None = None
    finished = False
    lost: list = []
    try:
        await asyncio.wait_for(consume(), timeout=wall_seconds)
        finished = True
    except asyncio.TimeoutError:
        error = f"wall clock cap of {wall_seconds}s reached"
    except Exception as exc:
        error = f"{type(exc).__name__}: {exc}"
    finally:
        if not finished and result is None:
            # The session ran and possibly billed, but no usage came back (its
            # cap, a cancel from the time limit of the job, a crash). Write one
            # row at an estimate now, so the spend is not lost.
            lost.append(emit_row(no_result_row("anthropic", model, called_at,
                                               f"SDK session ended without a result: {error or 'cancelled by the job time limit'}",
                                               prices.table())))
    # Priced from the usage of the session. total_cost_usd is the local
    # list-price estimate of the SDK, and it goes only to usage_raw for the hover.
    if no_data and result is None and not lost:
        # We stopped it before a result. The turns that it ran are billed, at an estimate.
        lost.append(emit_row(no_result_row("anthropic", model, called_at,
                                           f"SDK session stopped: {NO_DATA} after {seen_turns} turns", prices.table())))
    rows = [emit_row(r) for r in sdk_rows(model, result, called_at, prices.table())] or lost
    turns = getattr(result, "num_turns", 0) if result else seen_turns
    if no_data:
        why = f"{NO_DATA} after {seen_turns} turns"
        return LoopResult(no_data_report(role, seen_turns, ctx.tried, market), seen_turns, f"partial: {why}", rows, partial=True)

    def kept(why: str) -> LoopResult:
        # The session stopped before a valid report (its budget, its turns,
        # the time limit). Keep what it wrote to evidence.jsonl as a partial
        # report, and do not discard the session. A provider error still
        # counts as a failed role.
        from ..models import outage_class
        partial = partial_report(schema_name, role, run_dir, why)
        hard = outage_class(why) is not None
        if partial is not None:
            return LoopResult(partial, turns, why if hard else f"partial: {why}", rows, partial=True, hard_stop=hard)
        return LoopResult(None, turns, why, rows, hard_stop=hard)

    if result is None:
        return kept(error or "no result")
    structured = getattr(result, "structured_output", None)
    raw: dict[str, Any] | None = structured if isinstance(structured, dict) else None
    if raw is None:
        raw = h.need("extract_json")(getattr(result, "result", "") or "")
    if raw is None:
        return kept(error or f"run ended ({getattr(result, 'subtype', '?')}) without structured output")
    try:
        return LoopResult(model_cls.model_validate(raw).model_dump(), turns, None, rows)
    except Exception as exc:
        return kept(f"output failed validation: {str(exc)[:300]}")
