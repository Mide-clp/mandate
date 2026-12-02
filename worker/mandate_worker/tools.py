"""The ten treasury tools (FEATURES F6) and their dispatch.

Every tool is a thin call to POST /internal/tools/{name} on the core: the
core makes the CoinGecko, chain or store read, records the facts under the
calling investigation and returns them with their ids. The worker never
reaches a data source itself.

Kept from the harness registry: ToolDenied, ToolFailed, FAILURE_REPEATS,
ToolContext, ToolSpec, REGISTRY, to_openai and dispatch with its failure
memory (an identical call that failed twice is refused without running)."""
from __future__ import annotations

import json
from collections.abc import Awaitable, Callable
from dataclasses import dataclass, field
from typing import Any

from .core_api import CoreAPI, CoreError
from .policy import redact_text


class ToolDenied(Exception):
    """The guard refused the call; the refusal is returned to the model as the result."""


class ToolFailed(Exception):
    """The call ran and failed (the core refused it, data that does not exist):
    the message goes back to the model and the session's failure memory counts it."""


# An identical request that failed this many times is refused without
# running it again, with the original error.
FAILURE_REPEATS = 2
# How many facts one tool answer shows the model.
FACTS_SHOWN = 60
TEXT_CHARS = 2400


@dataclass
class ToolContext:
    core: CoreAPI
    run_id: int | None
    session_id: int | None
    ask_id: int | None = None
    role: str = ""
    # every fact id a tool returned in this investigation (shared by its
    # sessions in this process), and in this session alone
    run_facts: set[int] = field(default_factory=set)
    session_facts: list[int] = field(default_factory=list)
    # the fact ids of the latest answer per canonical call, for the audit's end row
    by_call: dict[str, list[int]] = field(default_factory=dict)
    # per session: failed requests (canonical call -> [count, error]) and
    # every call with its outcome (read by the SDK loop as ctx.tried)
    failures: dict[str, list[Any]] = field(default_factory=dict)
    tried: list[str] = field(default_factory=list)
    memo: dict[str, Any] = field(default_factory=dict)
    side_rows: list[Any] = field(default_factory=list)


@dataclass(frozen=True)
class ToolSpec:
    name: str
    description: str
    parameters: dict[str, Any]
    handler: Callable[[ToolContext, dict[str, Any]], Awaitable[str]]
    readonly: bool = True


def _obj(props: dict[str, Any] | None = None, required: tuple[str, ...] = ()) -> dict[str, Any]:
    return {"type": "object", "properties": props or {}, "required": list(required), "additionalProperties": False}


MINT = {"type": "string", "description": "The token's mint address, as given in the brief or returned by vault_holdings"}
POOL = {"type": "string", "description": "A pool address returned by token_pools"}
DAYS = {"type": "integer", "description": "How many days back, 1 to 90 (default 30)"}


def format_result(name: str, body: dict[str, Any]) -> tuple[str, list[int]]:
    """The model's view of a tool answer: each fact as `fact:<id>` with its
    label, display and time, then the core's note and the sources. Returns
    (text, fact ids)."""
    facts = [f for f in (body.get("facts") or []) if isinstance(f, dict) and f.get("id") is not None]
    ids: list[int] = []
    lines = [f"{name}: {len(facts)} fact(s). Cite a figure as {{fact:<id>}}; never retype its value."]
    for f in facts:
        try:
            fid = int(f["id"])
        except (TypeError, ValueError):
            continue
        ids.append(fid)
        if len(ids) > FACTS_SHOWN:
            continue
        label = f.get("label") or f.get("name") or "fact"
        subject = f.get("subject_label") or f.get("subject") or ""
        shown = f.get("display") or (f.get("text_value") if f.get("text_value") is not None else f.get("value"))
        lines.append(f"- fact:{fid} {label}" + (f" [{subject}]" if subject and subject not in str(label) else "")
                     + f" = {shown} (as of {f.get('as_of') or 'unknown'})")
    if len(ids) > FACTS_SHOWN:
        lines.append(f"... {len(ids) - FACTS_SHOWN} more fact(s) not shown")
    text = (body.get("text") or "").strip()
    if text:
        lines.append("note: " + text[:TEXT_CHARS])
    sources = body.get("sources") or []
    if sources:
        lines.append("sources: " + "; ".join(
            f"{s.get('endpoint') or '?'} at {s.get('fetched_at') or '?'}" + (" (recorded)" if s.get("recorded") else "")
            for s in sources[:6] if isinstance(s, dict)))
    return redact_text("\n".join(lines)), ids


def _core_tool(name: str) -> Callable[[ToolContext, dict[str, Any]], Awaitable[str]]:
    async def handler(ctx: ToolContext, args: dict[str, Any]) -> str:
        try:
            body = await ctx.core.tool(name, run_id=ctx.run_id, session_id=ctx.session_id, ask_id=ctx.ask_id, args=args)
        except CoreError as exc:
            if exc.status is not None and 400 <= exc.status < 500:
                raise ToolFailed(str(exc)) from exc
            raise ToolFailed(f"the core could not answer: {exc}") from exc
        text, ids = format_result(name, body)
        for i in ids:
            ctx.run_facts.add(i)
            if i not in ctx.session_facts:
                ctx.session_facts.append(i)
        ctx.by_call[_call_key(name, args)] = ids
        return text
    return handler


TOOLS: tuple[tuple[str, str, dict[str, Any]], ...] = (
    ("policy_reading", "The breached clause and its readings over the recent checks, with the reading's facts.", _obj()),
    ("vault_holdings", "Every holding with its two prices (pool and market), value and share of the vault.", _obj()),
    ("price_history", "Daily closes for a token and its 7 and 30 day change.", _obj({"mint": MINT, "days": DAYS}, ("mint",))),
    ("token_pools", "The token's pools with reserve in USD and 24 hour volume.", _obj({"mint": MINT}, ("mint",))),
    ("pool_trades", "Recent trades in one pool and their sizes.", _obj({"pool": POOL}, ("pool",))),
    ("token_info", "Mint and freeze authority, the data provider's score and holder spread.", _obj({"mint": MINT}, ("mint",))),
    ("top_holders", "The largest holders of the token and their share of supply.", _obj({"mint": MINT}, ("mint",))),
    ("coin_insights", "The data provider's dated notes on the coin.", _obj({"mint": MINT}, ("mint",))),
    ("market_context", "Whether a move is market-wide: top movers and category changes.",
     _obj({"mint": {**MINT, "description": "Optional: the token to compare with the market"}})),
    ("candidate_plans", "The trade plans sized in code for this breach, each with its plan id, size, pool share and "
                        "whether it restores the clause.", _obj()),
)

REGISTRY: dict[str, ToolSpec] = {n: ToolSpec(n, d, p, _core_tool(n)) for n, d, p in TOOLS}
TOOL_NAMES: tuple[str, ...] = tuple(REGISTRY)


def to_openai(names: tuple[str, ...]) -> list[dict[str, Any]]:
    return [{"type": "function", "function": {"name": n, "description": REGISTRY[n].description, "parameters": REGISTRY[n].parameters}}
            for n in names if n in REGISTRY]


def _call_key(name: str, args: dict[str, Any]) -> str:
    return name + " " + json.dumps(args or {}, sort_keys=True, default=str)


def call_key(name: str, args: dict[str, Any]) -> str:
    """The canonical call, with or without the mcp__data__ prefix."""
    return _call_key(name.removeprefix("mcp__data__"), args)


def _short(name: str, args: dict[str, Any]) -> str:
    text = ", ".join(f"{k}={v}" for k, v in (args or {}).items())
    return redact_text(f"{name}({text[:140]})")


async def dispatch(ctx: ToolContext, name: str, args: dict[str, Any]) -> tuple[str, bool]:
    """Run a tool. Returns (result text, allowed).

    Failure memory: an identical call (same tool, same arguments) that
    failed FAILURE_REPEATS times in this session is refused without running,
    with its original error, so a model that keeps retrying costs nothing
    more than the turn it spends asking."""
    spec = REGISTRY.get(name)
    if spec is None:
        return f"unknown tool {name}", False
    args = args or {}
    key = _call_key(name, args)
    seen = ctx.failures.get(key)
    if seen and seen[0] >= FAILURE_REPEATS:
        ctx.tried.append(f"{_short(name, args)}: refused, failed {seen[0]} times before")
        return (f"refused without running: this exact request already failed {seen[0]} times in this session "
                f"({seen[1]}). Do not repeat it: use another tool, or record the gap under unknowns."), False

    def failed(msg: str) -> None:
        entry = ctx.failures.setdefault(key, [0, msg])
        entry[0] += 1
        entry[1] = msg[:300]
        ctx.tried.append(f"{_short(name, args)}: {msg[:160]}")

    try:
        out = await spec.handler(ctx, args)
    except ToolDenied as exc:
        failed(f"denied: {exc}")
        return f"denied: {exc}", False
    except ToolFailed as exc:
        failed(f"unavailable: {exc}")
        return f"unavailable: {exc}", True
    except Exception as exc:  # a tool failure is a result, not a crash
        failed(f"error: {type(exc).__name__}: {exc}")
        return f"error: {type(exc).__name__}: {exc}", True
    ctx.tried.append(f"{_short(name, args)}: ok")
    return out, True
