"""The native tool loop: OpenAI-style chat completions with function calling,
the shared tool registry, the same guard and audit as the SDK loop, a kill
switch check between calls, turn, wall-clock, fetch and cost caps, and a
final JSON answer validated against the role's schema.

Spend guards (the 9 Oct 2026 review):
- the budget is checked before every call against what the call is
  projected to cost plus a reserve for the final answer, so a session stops
  while it can still afford to write its report;
- page fetches are capped per session and per turn (live knobs);
- a provider error (out of credit, rate limit, outage), the kill switch or a
  service turned off ends the session at once with no further call;
- the final answer never resends the conversation (see finalize.py), and a
  session that cannot produce one keeps its evidence as a partial report."""
from __future__ import annotations

import asyncio
import json
import time
from dataclasses import dataclass
from datetime import datetime, timezone
from decimal import Decimal
from typing import Any

import httpx

from .. import calls as call_limits
from ..host import Host, Ref, current, using
from ..models import Choice, outage_class
from .. import prices
from . import LedgerRow, LoopResult, call_rates, counted, emit_row, price_call, timeout_row
from .finalize import (FINAL_MAX_TOKENS, FINAL_RESERVE_OUTPUT_TOKENS, NO_DATA, compact_messages, ensure_json_word,
                       evidence_count, is_researcher, market_of_schema, no_data_report, partial_report)

# The caller's database helpers (the kill switch), shutdown, settings (API
# keys) and tool registry, read at call time (host.py).
db = Ref("db")
shutdown = Ref("shutdown")
SETTINGS = Ref("settings")
_tools = Ref("tools")


def ToolContext(*args: Any, **kwargs: Any) -> Any:
    return _tools.ToolContext(*args, **kwargs)


async def dispatch(ctx: Any, name: str, args: dict[str, Any]) -> tuple[str, bool]:
    return await _tools.dispatch(ctx, name, args)


def to_openai(names: Any) -> list[dict[str, Any]]:
    return _tools.to_openai(names)


ENDPOINTS = {
    "deepseek": "https://api.deepseek.com/chat/completions",
    "google": "https://generativelanguage.googleapis.com/v1beta/openai/chat/completions",
}


def _still_on(provider: str) -> bool:
    live = current().need("live")
    try:
        live.guard(provider)
        return True
    except live.ProviderOff:
        return False


def _stop_reason(provider: str) -> str | None:
    """Why the session may make no further call: the service turned off by
    you, or at its own daily or monthly cap (fallback.CAP_STOP: the role
    then moves to the next service with room, pipeline.py). Read again every
    few seconds, so a cap the other researchers just reached stops this one
    at its next turn."""
    live = current().need("live")
    if not _still_on(provider):
        return "turned off by you"
    return live.stop_reason(provider)


# Gemini's function declarations refuse an object with no properties
# ("properties: should be non-empty for OBJECT type"), which evidence_append's
# free-form claim is; the claim's fields are named for Gemini instead.
GEMINI_CLAIM = {"type": "object", "properties": {
    "claim_id": {"type": "string"}, "claim": {"type": "string"}, "component": {"type": "string"},
    "source_url": {"type": "string"}, "retrieved_at": {"type": "string"}, "as_of": {"type": "string"},
    "source_opened": {"type": "boolean"}, "snapshot": {"type": "string"}, "published_at": {"type": "string"},
    "excerpt": {"type": "string"}, "supports": {"type": "boolean"}, "reliability": {"type": "string"}},
    "required": ["claim", "component", "source_url", "retrieved_at", "excerpt", "reliability"]}


def tools_for(provider: str, tool_defs: list[dict[str, Any]]) -> list[dict[str, Any]]:
    """The tool definitions as a service accepts them: unchanged for
    DeepSeek; for Gemini every object with no properties gets named ones
    (the claim's, or one free text field)."""
    if provider != "google":
        return tool_defs
    import copy

    def fix(schema: Any, name: str) -> Any:
        if isinstance(schema, dict):
            if schema.get("type") == "object" and not schema.get("properties"):
                return copy.deepcopy(GEMINI_CLAIM) if name == "claim" else {"type": "object", "properties": {"text": {"type": "string"}}}
            out = {}
            for k, v in schema.items():
                if k == "properties" and isinstance(v, dict):
                    out[k] = {pk: fix(pv, pk) for pk, pv in v.items()}
                else:
                    out[k] = fix(v, name) if isinstance(v, (dict, list)) else v
            return out
        if isinstance(schema, list):
            return [fix(v, name) for v in schema]
        return schema
    return [{**d, "function": {**d["function"], "parameters": fix(d["function"].get("parameters") or {}, "")}} for d in tool_defs]


def _key(provider: str) -> str:
    return {"deepseek": SETTINGS.deepseek_api_key, "google": SETTINGS.gemini_api_key}.get(provider) or ""


# Every turn re-sends the whole conversation, so the cost of a run grows with
# the square of its length. A tool result is shown whole on the turn after it
# was fetched and is a stub from then on: the role has written what it
# needed into evidence.jsonl by then.
#
# Why one turn and not two: the provider caches the longest unchanged prefix
# of the request, at about a thirtieth of the uncached price. Stubbing a
# result changes the request from that message on, so with a window of two
# turns every page was billed uncached twice (once new, once again on the
# turn its predecessor was stubbed); a session cost more than with no
# pruning at all (the spend test measures it: 0.34 against 0.23 USD on V4
# Pro). With a window of one, a page is billed uncached once, then only its
# stub. A stub is written once and never changes again, so the prefix up to
# the newest stub stays byte-identical from one turn to the next.
# TOOL_RESULT_CHARS is the fallback for the live knob research_fetch_chars.
TOOL_RESULT_CHARS = 6000
STUB_CHARS = 500
KEEP_RECENT_TURNS = 1
STUB_MARK = "\n[trimmed to save context: read on an earlier turn; what you recorded from it is in evidence.jsonl]"
WEB_TOOLS = ("fetch", "search", "x_search")
# The typed data tools (worker/worker/data) return small facts, so they do
# not count against the page caps; turns, budget and failure memory bound them.
RESEARCH_MAX_TOKENS = 8000
# Characters per token for projections. Text is closer to 4; JSON and
# non-English pages run lower, so 3.5 errs towards stopping early.
CHARS_PER_TOKEN = 3.5
# Output a research turn is assumed to need when there is no earlier turn
# to go by (reasoning plus the tool calls).
TURN_OUTPUT_TOKENS = 1000


@dataclass(frozen=True)
class Limits:
    fetch_cap_session: int = 15
    fetch_cap_turn: int = 3
    tool_result_chars: int = TOOL_RESULT_CHARS
    no_data_turns: int = 4      # a researcher with no evidence after this many turns stops

    @classmethod
    def from_live(cls) -> "Limits":
        c = current().need("live").CURRENT
        return cls(int(c.fetch_cap_session), int(c.fetch_cap_turn), int(c.fetch_chars), int(c.no_data_turns))


def _prune(messages: list[dict[str, Any]]) -> None:
    assistant_idx = [i for i, m in enumerate(messages) if m.get("role") == "assistant"]
    if len(assistant_idx) <= KEEP_RECENT_TURNS:
        return
    cutoff = assistant_idx[-KEEP_RECENT_TURNS]
    for m in messages[:cutoff]:
        if m.get("role") == "tool":
            c = m.get("content") or ""
            if len(c) > STUB_CHARS + len(STUB_MARK) and not c.endswith(STUB_MARK):
                m["content"] = c[:STUB_CHARS] + STUB_MARK


def _extract_json(text: str) -> dict[str, Any] | None:
    text = text.strip()
    if text.startswith("```"):
        text = text.strip("`")
        text = text.split("\n", 1)[1] if "\n" in text else text
    start, end = text.find("{"), text.rfind("}")
    if start < 0 or end < 0:
        return None
    try:
        return json.loads(text[start:end + 1])
    except json.JSONDecodeError:
        return None


def _serial(messages: list[dict[str, Any]]) -> list[str]:
    return [json.dumps(m, ensure_ascii=False, sort_keys=True) for m in messages]


async def _post(client, url: str, headers: dict[str, str], body: dict[str, Any], choice: Choice, seconds: float,
                on_timeout, time_left) -> tuple[Any, datetime]:
    """One model call under its limit (calls.py), tried once more on the
    same model after a short pause when it gets no answer. Returns the
    response and when it was asked; raises calls.CallTimeout after the
    second miss (or the first, with too little time left to try again).
    `on_timeout(exc, called_at)` books each miss."""
    last: call_limits.CallTimeout | None = None
    for attempt in range(2):
        if attempt:
            left = time_left()
            if left is not None and left < call_limits.MIN_ATTEMPT_SECONDS + call_limits.backoff_seconds():
                break
            await asyncio.sleep(call_limits.backoff_seconds())
            shutdown.checkpoint()  # the worker is stopping: no second try
        called_at = datetime.now(timezone.utc)
        try:
            r = await call_limits.apost(client, url, seconds=seconds, provider=choice.provider, model=choice.model,
                                        headers=headers, json=body)
            return r, called_at
        except call_limits.CallTimeout as exc:
            exc.tries = attempt + 1
            last = exc
            print(f"native: {choice.provider}/{choice.model} {exc.plain()} (attempt {attempt + 1})", flush=True)
            on_timeout(exc, called_at)
    assert last is not None
    raise last


def project_call_usd(messages: list[dict[str, Any]], previous: list[str] | None, rates: tuple[Decimal, Decimal, Decimal],
                     output_tokens: int) -> Decimal:
    """What the next call is projected to cost: the messages the provider
    cached from the previous request (the unchanged prefix) at the cache
    rate, everything after the first changed message at the uncached rate,
    and `output_tokens` at the output rate."""
    unc, cache, out = rates
    now = _serial(messages)
    same = 0
    if previous:
        for a, b in zip(now, previous):
            if a != b:
                break
            same += 1
    cached_chars = sum(len(s) for s in now[:same])
    fresh_chars = sum(len(s) for s in now[same:])
    return (Decimal(cached_chars) / Decimal(str(CHARS_PER_TOKEN)) * cache
            + Decimal(fresh_chars) / Decimal(str(CHARS_PER_TOKEN)) * unc
            + Decimal(output_tokens) * out)


async def run(choice: Choice, system_prompt: str, task: str, tools: tuple[str, ...], schema_name: str,
              ctx: ToolContext, *, max_turns: int, wall_seconds: int, budget_usd: float, audit,
              role: str | None = None, limits: Limits | None = None, host: Host | None = None,
              provider_schema: bool = False) -> LoopResult:
    """One role's session. `host` is the caller's dependencies (host.py)
    for this session; the installed one when None. `provider_schema` (opt
    in) sends Gemini's final answer the role's schema (in the
    portable form, portable.py) as a json_schema response format instead of
    plain JSON mode; off, every request is as it was."""
    with using(host):
        return await _run(choice, system_prompt, task, tools, schema_name, ctx, max_turns=max_turns,
                          wall_seconds=wall_seconds, budget_usd=budget_usd, audit=audit, role=role, limits=limits,
                          provider_schema=provider_schema)


async def _run(choice: Choice, system_prompt: str, task: str, tools: tuple[str, ...], schema_name: str,
               ctx: Any, *, max_turns: int, wall_seconds: int, budget_usd: float, audit,
               role: str | None, limits: Limits | None, provider_schema: bool = False) -> LoopResult:
    h = current()
    live = h.need("live")
    schemas = h.need("schemas")
    SCHEMAS, json_schema = schemas.SCHEMAS, schemas.json_schema
    live.guard(choice.provider)  # turned off: nothing is sent, not even the first turn
    limits = limits or Limits.from_live()
    model_cls = SCHEMAS[schema_name]
    url = ENDPOINTS[choice.provider]
    headers = {"Authorization": f"Bearer {_key(choice.provider)}", "content-type": "application/json"}
    schema_text = json.dumps(json_schema(schema_name))
    response_format: dict[str, Any] = {"type": "json_object"}
    if provider_schema and choice.provider == "google":
        from ..portable import for_provider
        response_format = {"type": "json_schema", "json_schema": {
            "name": schema_name, "schema": for_provider(json_schema(schema_name), "google")}}
    web = [t for t in tools if t in WEB_TOOLS]
    guide = ""
    if web:
        guide = (f"\n\nLimits for this session: at most {limits.fetch_cap_session} page fetches in all and "
                 f"{limits.fetch_cap_turn} per turn; each page is cut to {limits.tool_result_chars} characters. "
                 "Record each claim with evidence_append as you find it: if the session is stopped early, "
                 "your report is built from evidence.jsonl.")
    market = market_of_schema(schema_name)
    no_data_exit = is_researcher(schema_name, role) and limits.no_data_turns > 0
    if no_data_exit:
        guide += (f"\nIf you have recorded no evidence after {limits.no_data_turns} turns, the session stops and reports "
                  "\"no usable data\" with what you tried: record facts as soon as a tool returns them.")
    messages: list[dict[str, Any]] = [
        {"role": "system", "content": system_prompt},
        {"role": "user", "content": task + guide + f"\n\nWhen you are done, reply with only a JSON object matching this schema:\n{schema_text}"},
    ]
    tool_defs = tools_for(choice.provider, to_openai(tools))
    started = time.time()
    turns = 0
    fetches = 0
    # one ledger row per HTTP response, in call order; the budget cap reads
    # their priced sum, with the estimate standing in for an unpriced row
    rows: list[LedgerRow] = []
    table = prices.table()
    budget = Decimal(str(budget_usd))
    previous: list[str] | None = None
    last_output = TURN_OUTPUT_TOKENS
    nudged = False  # told once to record what its tools returned

    def spent() -> Decimal:
        return counted(rows)

    def rates_now() -> tuple[Decimal, Decimal, Decimal]:
        return call_rates(choice.provider, choice.model, datetime.now(timezone.utc), table)

    def record(data: dict[str, Any], called_at: datetime) -> LedgerRow:
        row = price_call(choice.provider, choice.model, data.get("usage") or {}, called_at, table)
        row.turn = len([r for r in rows if not any(r is x for x in ctx.side_rows)]) + 1
        row.request_id = data.get("id")
        rows.append(row)
        emit_row(row)  # in cost_ledger now, so a time limit or crash keeps it
        return row

    def missed(body: dict[str, Any]):
        """Book a call that got no answer: an unpriced row at an estimate."""
        def book(exc: call_limits.CallTimeout, called_at: datetime) -> None:
            row = timeout_row(choice.provider, choice.model, called_at, exc.plain(),
                              prompt_chars=sum(len(x) for x in _serial(body.get("messages") or [])),
                              max_output=int(body.get("max_tokens") or 0), table=table)
            row.turn = len([r for r in rows if not any(r is x for x in ctx.side_rows)]) + 1
            rows.append(row)
            emit_row(row)
        return book

    def wall_left() -> float:
        return wall_seconds - (time.time() - started)

    def last_model_row() -> LedgerRow | None:
        """The last model call's row (a tool's own paid call, such as a
        grounded search, is in rows too but says nothing of the next turn)."""
        return next((r for r in reversed(rows) if not any(r is x for x in ctx.side_rows)), None)

    def unpriced_floor() -> Decimal:
        """When the provider sends no usage, a call is counted at its
        estimate, whatever its size: projections never go below it."""
        last = last_model_row()
        return (last.estimated_usd or Decimal(0)) if last is not None and last.cost_usd is None else Decimal(0)

    def final_reserve(reason: str) -> Decimal:
        msgs = compact_messages(system_prompt, task, schema_text, ctx.run_dir, reason=reason, market=market)
        return max(project_call_usd(msgs, None, rates_now(), FINAL_RESERVE_OUTPUT_TOKENS), unpriced_floor())

    final_text = ""
    stop: str | None = None        # why research ended early, if it did
    hard: str | None = None        # an error that forbids any further call

    turn_seconds = call_limits.seconds_for("research")
    async with httpx.AsyncClient(timeout=call_limits.limits(turn_seconds)) as client:
        while True:
            shutdown.checkpoint()  # the worker is stopping: the last call was the last one
            if turns >= max_turns:
                stop = f"turn cap of {max_turns} reached"
                break
            if time.time() - started > wall_seconds:
                stop = f"wall clock cap of {wall_seconds}s reached"
                break
            if db.kill_switch_on(ctx.conn):
                hard = "kill switch is on"
                break
            why = _stop_reason(choice.provider)
            if why:
                hard = f"{choice.provider}: {why}"
                break
            # Before the call, never after: what is spent, plus what this
            # call is projected to cost, plus the final answer's reserve.
            projected = project_call_usd(messages, previous, rates_now(), last_output)
            last = last_model_row()
            if last is not None:
                # the context only grows, so the next call costs at least
                # what the last one counted (its estimate, when the
                # provider sent no usage)
                projected = max(projected, counted([last]))
            if spent() + projected + final_reserve("budget") > budget:
                stop = f"budget of {budget_usd:.2f} USD reached"
                break
            body: dict[str, Any] = {"model": choice.model, "messages": messages, "temperature": 0, "max_tokens": RESEARCH_MAX_TOKENS}
            if tool_defs:
                body["tools"] = tool_defs
                body["tool_choice"] = "auto"
            previous = _serial(messages)
            try:
                r, called_at = await _post(client, url, headers, body, choice, turn_seconds, missed(body), wall_left)
            except call_limits.CallTimeout as exc:
                # no answer twice: a hard stop that counts as an outage, so
                # the bundle waits and the policy's next AI takes the work
                hard = exc.plain()
                break
            if r.status_code >= 400:
                hard = f"{choice.provider} {r.status_code}: {r.text[:300]}"
                break
            data = r.json()
            row = record(data, called_at)
            if row.output:
                last_output = max(row.output, 200)
            msg = data["choices"][0]["message"]
            finish = data["choices"][0].get("finish_reason")
            turns += 1
            # DeepSeek's thinking mode requires reasoning_content to be passed back on every turn
            assistant: dict[str, Any] = {"role": "assistant", "content": msg.get("content") or ""}
            if msg.get("reasoning_content") is not None:
                assistant["reasoning_content"] = msg["reasoning_content"]
            calls = msg.get("tool_calls") or []
            for i, call in enumerate(calls):
                # Gemini's compatible endpoint may leave the id empty; the
                # tool reply must name one. The call is otherwise sent back
                # as it came (Gemini's thought signature rides in it).
                if not call.get("id"):
                    call["id"] = f"call_{turns}_{i}"
            if calls:
                assistant["tool_calls"] = calls
            messages.append(assistant)
            if not calls:
                final_text = "" if finish == "length" else (msg.get("content") or "")
                if finish == "length":
                    stop = "answer cut off for length"
                break
            turn_web = 0
            refused_web = 0
            for call in calls:
                name = call["function"]["name"]
                try:
                    args = json.loads(call["function"].get("arguments") or "{}")
                except json.JSONDecodeError:
                    args, result, allowed = {}, "error: tool arguments were not valid JSON", False
                else:
                    if name in WEB_TOOLS and fetches >= limits.fetch_cap_session:
                        result, allowed = (f"refused: this session has used all {limits.fetch_cap_session} of its page fetches. "
                                           "Record any remaining claims with evidence_append and give your final answer now."), False
                        refused_web += 1
                    elif name in WEB_TOOLS and turn_web >= limits.fetch_cap_turn:
                        result, allowed = (f"refused: at most {limits.fetch_cap_turn} fetches per turn; "
                                           "ask for this page next turn if you still need it."), False
                    else:
                        if name in WEB_TOOLS:
                            fetches += 1
                            turn_web += 1
                        shutdown.checkpoint()  # the tool before this one finished; start no other
                        audit.record(name, args)
                        result, allowed = await dispatch(ctx, name, args)
                        for side in ctx.side_rows:   # a tool's paid call counts in this session's budget
                            if not any(side is r for r in rows):
                                side.turn = turns
                                rows.append(side)
                audit.record_result(name, result, allowed)
                messages.append({"role": "tool", "tool_call_id": call["id"], "content": result[:limits.tool_result_chars]})
            _prune(messages)
            if no_data_exit and turns >= limits.no_data_turns and evidence_count(ctx.run_dir, market) == 0:
                # Nothing recorded after N turns. A researcher whose data
                # calls answered has facts in hand and has only not written
                # them down yet (6 Dec 2026: the on-chain researcher read
                # authorities, pools and holders in four turns and was
                # stopped with all of it unrecorded). It is told once to
                # record now and given as many turns again; one with no
                # answered call, or still nothing after that, stops here
                # with no final call.
                answered = sum(1 for t in ctx.tried if t.endswith(": ok"))
                if answered and not nudged:
                    nudged = True
                    messages.append({"role": "user", "content": (
                        f"You have {answered} tool results and have recorded no claim. Record them now: call evidence_append "
                        "for every fact those results gave you that answers one of your questions, before any other call. "
                        "The session stops if nothing is recorded.")})
                elif not answered or turns >= 2 * limits.no_data_turns:
                    why = f"{NO_DATA} after {turns} turns"
                    return LoopResult(no_data_report(role, turns, ctx.tried, market), turns, f"partial: {why}", rows, partial=True)
            if refused_web and not turn_web:
                # it asked for pages past the session's cap and got none:
                # research is over (anything else it did this turn, such as
                # recording evidence, is kept)
                stop = f"fetch cap of {limits.fetch_cap_session} reached"
                break

    # --- the final answer ---
    if hard is None:
        parsed = _extract_json(final_text) if final_text else None
        if parsed is not None:
            try:
                return LoopResult(model_cls.model_validate(parsed).model_dump(), turns, None, rows)
            except Exception as exc:
                stop = f"output failed validation: {str(exc)[:200]}"
        elif stop is None:
            stop = "no JSON object in the final answer"

    reason = hard or stop or "stopped"
    note = ""
    if hard is None:
        draft = final_text or next((m.get("content") or "" for m in reversed(messages) if m.get("role") == "assistant"), "")
        out, extra_turns, note, hard = await _final_answer(
            choice, url, headers, system_prompt, task, schema_text, ctx, model_cls, reason, draft, budget, spent, rates_now, record,
            unpriced_floor, missed, response_format)
        turns += extra_turns
        if out is not None:
            return LoopResult(out, turns, None, rows)
    # Nothing valid came back, or no call was allowed: keep the evidence.
    why = hard or (reason + note)
    partial = partial_report(schema_name, role, ctx.run_dir, why)
    if partial is not None:
        return LoopResult(partial, turns, hard or f"partial: {why}", rows, partial=True, hard_stop=hard is not None)
    return LoopResult(None, turns, why, rows, hard_stop=hard is not None)


async def _final_answer(choice: Choice, url: str, headers: dict[str, str], system_prompt: str, task: str, schema_text: str,
                        ctx: ToolContext, model_cls, reason: str, draft: str, budget: Decimal, spent, rates_now,
                        record, unpriced_floor, missed=None,
                        response_format: dict[str, Any] | None = None) -> tuple[dict[str, Any] | None, int, str, str | None]:
    """Up to two compact calls: the answer, and on a cut off or invalid
    answer the shorter form. Returns (output or None, calls made, a note
    on why it failed, a hard error that forbids more calls)."""
    turns = 0
    note = ""
    final_seconds = call_limits.seconds_for("final")
    async with httpx.AsyncClient(timeout=call_limits.limits(final_seconds)) as client:
        for short in (False, True):
            msgs = compact_messages(system_prompt, task, schema_text, ctx.run_dir, reason=reason,
                                    draft="" if short else draft, short=short, market=market_of_schema(model_cls.__name__))
            projected = project_call_usd(msgs, None, rates_now(), FINAL_RESERVE_OUTPUT_TOKENS)
            if unpriced_floor():
                projected = max(projected, unpriced_floor())
            if spent() + projected > budget:
                return None, turns, note + " (no budget left for the final answer)", None
            if db.kill_switch_on(ctx.conn):
                return None, turns, note, "kill switch is on"
            why = _stop_reason(choice.provider)
            if why:
                return None, turns, note, f"{choice.provider}: {why}"
            # Formatting work, not research: thinking off (DeepSeek's
            # "thinking" field; the Gemini compatible endpoint ignores it).
            body: dict[str, Any] = {"model": choice.model, "messages": ensure_json_word(msgs), "temperature": 0,
                                    "max_tokens": FINAL_MAX_TOKENS, "response_format": response_format or {"type": "json_object"}}
            if choice.provider == "deepseek":
                body["thinking"] = {"type": "disabled"}
            try:
                r, called_at = await _post(client, url, headers, body, choice, final_seconds,
                                           missed(body) if missed else (lambda exc, at: None), lambda: None)
            except call_limits.CallTimeout as exc:
                return None, turns, note, exc.plain()
            if r.status_code == 400 and choice.provider == "google" and "response_format" in body:
                # JSON mode refused by the compatible endpoint: the same
                # call once more without it (the prompt asks for JSON)
                body.pop("response_format")
                try:
                    r, called_at = await _post(client, url, headers, body, choice, final_seconds,
                                               missed(body) if missed else (lambda exc, at: None), lambda: None)
                except call_limits.CallTimeout as exc:
                    return None, turns, note, exc.plain()
            if r.status_code >= 400:
                err = f"{choice.provider} {r.status_code}: {r.text[:300]}"
                if outage_class(err) is not None:
                    return None, turns, note, err
                return None, turns, f" (final answer refused: {err[:200]})", None
            data = r.json()
            record(data, called_at)
            turns += 1
            choice0 = data["choices"][0]
            if choice0.get("finish_reason") == "length":
                note = f" (final answer truncated at {FINAL_MAX_TOKENS} tokens)"
                continue
            parsed = _extract_json(choice0["message"].get("content") or "")
            if parsed is None:
                note = " (no JSON object in the final answer)"
                continue
            try:
                return model_cls.model_validate(parsed).model_dump(), turns, "", None
            except Exception as exc:
                note = f" (final answer failed validation: {str(exc)[:200]})"
    return None, turns, note, None
