"""The ten treasury tools (FEATURES F6) and their dispatch.

Every tool is a thin call to POST /internal/tools/{name} on the core: the
core makes the CoinGecko, chain or store read, records the facts under the
calling investigation (or review) and returns them with their ids. The
worker never reaches a data source itself.

Dispatch is where a step is written down: harness_platform's native tool
loop calls `dispatch(ctx, name, args)` for every tool call the model makes,
so each call is recorded with the core before it runs (POST
/internal/tool_calls), refused when Stop everything is on, when the core
refuses it or when the guard (policy.refusal) does, and closed after with
its facts.

Kept from the harness registry: ToolDenied, ToolFailed, FAILURE_REPEATS,
ToolContext, ToolSpec, REGISTRY, to_openai and dispatch with its failure
memory (an identical call that failed twice is refused without running)."""
from __future__ import annotations

import json
import time
from collections.abc import Awaitable, Callable
from dataclasses import dataclass, field
from pathlib import Path
from typing import Any

from .core_api import CoreAPI, CoreError
from .policy import mint_refusal, redact_text, refusal


class ToolDenied(Exception):
    """The guard refused the call; the refusal is returned to the model as the result."""


class ToolFailed(Exception):
    """The call ran and failed (the core refused it, data that does not exist):
    the message goes back to the model and the session's failure memory counts it."""


# An identical request that failed this many times is refused without
# running it again, with the original error.
FAILURE_REPEATS = 2
FACTS_SHOWN = 60
TEXT_CHARS = 2400
EXCERPT_CHARS = 2000


class Switches:
    """The session's view of Stop everything, read by the native loop
    between turns as `db.kill_switch_on(ctx.conn)` (synchronous). Set by a
    step that finds the switch on, and by the session's heartbeat."""

    def __init__(self) -> None:
        self.killed = False


@dataclass
class ToolContext:
    core: CoreAPI
    run_id: int | None = None
    session_id: int | None = None
    review_id: int | None = None
    role: str = ""
    run_dir: Path | None = None
    # read by the native loop: the kill switch view, its failure memory and tried list, paid side calls
    conn: Switches = field(default_factory=Switches)
    # the step recorder (hooks.Audit); None records nothing (unit tests of the registry)
    audit: Any = None
    # the role's tools, and for a review the mints it may look at
    allowed: frozenset[str] | None = None
    mints: frozenset[str] | None = None
    run_facts: set[int] = field(default_factory=set)
    session_facts: list[int] = field(default_factory=list)
    by_call: dict[str, list[int]] = field(default_factory=dict)
    failures: dict[str, list[Any]] = field(default_factory=dict)
    tried: list[str] = field(default_factory=list)
    memo: dict[str, Any] = field(default_factory=dict)
    side_rows: list[Any] = field(default_factory=list)
    snapshots: dict[str, str] | None = None

    def refs(self) -> dict[str, Any]:
        """The caller's ids, as the core's routes take them."""
        out: dict[str, Any] = {"run_id": self.run_id, "session_id": self.session_id}
        if self.review_id is not None:
            out["review_id"] = self.review_id
        return out


@dataclass(frozen=True)
class ToolSpec:
    name: str
    description: str
    parameters: dict[str, Any]
    handler: Callable[[ToolContext, dict[str, Any]], Awaitable[str]]
    readonly: bool = True


def _obj(props: dict[str, Any] | None = None, required: tuple[str, ...] = ()) -> dict[str, Any]:
    return {"type": "object", "properties": props or {}, "required": list(required)}


MINT = {"type": "string", "description": "The token's mint address, as given in the brief or returned by vault_holdings"}
POOL = {"type": "string", "description": "A pool address returned by token_pools"}
DAYS = {"type": "integer", "description": "How many days back, 1 to 90 (default 30)"}


def fact_line(f: dict[str, Any]) -> str:
    label = f.get("label") or f.get("name") or "fact"
    subject = f.get("subject_label") or ""
    shown = f.get("display") or (f.get("text_value") if f.get("text_value") is not None else f.get("value"))
    return (f"fact:{f['id']} {label}" + (f" [{subject}]" if subject and subject not in str(label) else "")
            + f" = {shown} (as of {f.get('as_of') or 'unknown'})")


def format_result(name: str, body: dict[str, Any]) -> tuple[str, list[int]]:
    """The model's view of a tool answer: each fact as `fact:<id>` with its
    label, display and time, then the core's note and the sources."""
    facts = [f for f in (body.get("facts") or []) if isinstance(f, dict) and f.get("id") is not None]
    ids: list[int] = []
    lines = [f"{name}: {len(facts)} fact(s). Cite a figure as {{fact:<id>}}; never retype its value."]
    for f in facts:
        try:
            fid = int(f["id"])
        except (TypeError, ValueError):
            continue
        ids.append(fid)
        if len(ids) <= FACTS_SHOWN:
            lines.append("- " + fact_line({**f, "id": fid}))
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
            body = await ctx.core.tool(name, args=args, refs=ctx.refs())
        except CoreError as exc:
            raise ToolFailed(str(exc) if exc.status else f"the core could not answer: {exc}") from exc
        text, ids = format_result(name, body)
        for i in ids:
            ctx.run_facts.add(i)
            if i not in ctx.session_facts:
                ctx.session_facts.append(i)
        ctx.by_call[call_key(name, args)] = ids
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


def call_key(name: str, args: dict[str, Any]) -> str:
    return name.removeprefix("mcp__data__") + " " + json.dumps(args or {}, sort_keys=True, default=str)


def _short(name: str, args: dict[str, Any]) -> str:
    text = ", ".join(f"{k}={v}" for k, v in (args or {}).items())
    return redact_text(f"{name}({text[:140]})")


def _declared(name: str, args: dict[str, Any]) -> dict[str, Any]:
    """Only the arguments the tool declares (Gemini fills an empty object
    schema with a placeholder field; that never reaches the core)."""
    spec = REGISTRY.get(name)
    if spec is None or not isinstance(args, dict):
        return args if isinstance(args, dict) else {}
    props = spec.parameters.get("properties") or {}
    return {k: v for k, v in args.items() if k in props}


async def dispatch(ctx: ToolContext, name: str, args: dict[str, Any]) -> tuple[str, bool]:
    """Record, check and run one tool call. Returns (result text, allowed)."""
    args = _declared(name, args or {})
    audit = ctx.audit
    call_id: int | None = None
    started = time.monotonic()
    if audit is not None:
        call_id, why = await audit.begin(name, args)
        if why is not None:
            await audit.end(call_id, ok=False, refused_reason=why)
            ctx.tried.append(f"{_short(name, args)}: refused, {why}")
            return f"refused: {why}", False
    why = refusal(name, ctx.allowed) or mint_refusal(args, ctx.mints)
    key = call_key(name, args)
    seen = ctx.failures.get(key)
    if why is None and seen and seen[0] >= FAILURE_REPEATS:
        why = (f"this exact request already failed {seen[0]} times in this session ({seen[1]}); "
               "use another tool, or record the gap under unknowns")
    if why is not None:
        if audit is not None:
            await audit.end(call_id, ok=False, refused_reason=why)
        ctx.tried.append(f"{_short(name, args)}: refused, {why}")
        return f"refused without running: {why}", False

    def failed(msg: str) -> None:
        entry = ctx.failures.setdefault(key, [0, msg])
        entry[0] += 1
        entry[1] = msg[:300]
        ctx.tried.append(f"{_short(name, args)}: {msg[:160]}")

    ok = True
    try:
        out, allowed = await REGISTRY[name].handler(ctx, args), True
    except ToolDenied as exc:
        failed(f"denied: {exc}")
        out, allowed, ok = f"denied: {exc}", False, False
    except ToolFailed as exc:
        failed(f"unavailable: {exc}")
        out, allowed, ok = f"unavailable: {exc}", True, False
    except Exception as exc:  # a tool failure is a result, not a crash
        failed(f"error: {type(exc).__name__}: {exc}")
        out, allowed, ok = f"error: {type(exc).__name__}: {exc}", True, False
    else:
        ctx.tried.append(f"{_short(name, args)}: ok")
    if audit is not None:
        await audit.end(call_id, ok=ok, excerpt=out[:EXCERPT_CHARS], fact_ids=ctx.by_call.get(key, []) if ok else [],
                        ms=int((time.monotonic() - started) * 1000))
    return out, allowed
