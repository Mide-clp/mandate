"""A simulated research session for the spend tests: the real native loop
against a scripted provider. No AI service is reached: httpx.AsyncClient,
the tool dispatch, the kill switch and the service switch are replaced.

The scripted provider counts tokens the way a provider bills them, at 4
characters per token: prompt tokens are the request's messages, and the
cache hit is the longest prefix of messages identical to an earlier
request (DeepSeek's automatic prefix cache). Each research turn it asks for
`fetches` pages and records one claim with evidence_append; pages are
`page_chars` characters of distinct text."""
from __future__ import annotations

import asyncio
import json
import random
import tempfile
from dataclasses import dataclass, field
from datetime import datetime, timezone
from decimal import Decimal
from pathlib import Path
from typing import Any
from unittest import mock

CHARS_PER_TOKEN = 4
# A weekday at 02:00 UTC: DeepSeek's peak tier, so every figure is the dearer one.
PEAK = datetime(2026, 10, 12, 2, 0, tzinfo=timezone.utc)
# The same weekday at 12:00 UTC: DeepSeek's off-peak tier, half the price.
OFF_PEAK = datetime(2026, 10, 12, 12, 0, tzinfo=timezone.utc)


def frozen_datetime(at: datetime):
    """A datetime class whose now() is always `at`, for patching over a
    module's `datetime` name so pricing never reads the wall clock."""
    class Frozen(datetime):
        @classmethod
        def now(cls, tz=None):
            return at if tz is None else at.astimezone(tz)
    return Frozen


def serial(messages: list[dict[str, Any]]) -> list[str]:
    return [json.dumps(m, ensure_ascii=False, sort_keys=True) for m in messages]


def page(url: str, chars: int) -> str:
    rng = random.Random(url)
    words = ["supply", "holders", "fees", "revenue", "liquidity", "pool", "unlock", "team", "audit", "volume",
             "token", "chain", "users", "growth", "price", "market", "venue", "staking", "yield", "treasury"]
    out, n = [], 0
    while n < chars:
        w = rng.choice(words) + str(rng.randint(0, 9999))
        out.append(w)
        n += len(w) + 1
    return " ".join(out)[:chars]


def claim(role: str, n: int) -> dict[str, Any]:
    return {"claim_id": f"{role}-{n}", "claim": f"Finding {n} about the subject's {role}.", "component": {
        "project": "project_quality", "social": "social", "narrative": "narrative", "onchain": "onchain"}.get(role, "risk"),
        "source_url": f"https://example.org/{role}/{n}", "retrieved_at": "2026-10-11T09:00:00Z", "source_opened": True,
        "excerpt": f"The page says finding {n}.", "supports": True, "reliability": "primary"}


def final_report(role: str, n_claims: int) -> str:
    return json.dumps({"role": role, "summary": f"{role} findings.", "claims": [claim(role, i) for i in range(1, n_claims + 1)],
                       "unknowns": [], "blocked_fetches": [], "questions_answered": []})


@dataclass
class Scripted:
    role: str = "project"
    turns: int = 12                 # research turns before it answers
    fetches: int = 3                # page fetches asked for per turn
    page_chars: int = 12000         # characters of each fetched page
    reasoning_chars: int = 1500     # thinking passed back on every turn
    turn_output: int = 600          # output tokens billed per research turn
    final_output: int = 3000        # output tokens of a final answer
    final: list[str] = field(default_factory=lambda: ["json"])  # per final call: json, prose, truncate
    answer_in_loop: str = "json"    # the turn after research: json or prose
    error_at: int | None = None     # request number (1-based) answered with an HTTP error
    error: tuple[int, str] = (402, '{"error":{"message":"Insufficient Balance"}}')
    no_usage: bool = False
    requests: list[list[str]] = field(default_factory=list)
    bodies: list[dict[str, Any]] = field(default_factory=list)
    usages: list[dict[str, Any]] = field(default_factory=list)
    research_turns: int = 0
    final_calls: int = 0

    def answer(self, body: dict[str, Any]) -> tuple[int, dict[str, Any]]:
        msgs = body["messages"]
        ser = serial(msgs)
        n = len(self.requests) + 1
        hit_chars = 0
        for prev in self.requests:
            same = 0
            for a, b in zip(ser, prev):
                if a != b:
                    break
                same += 1
            hit_chars = max(hit_chars, sum(len(s) for s in ser[:same]))
        self.requests.append(ser)
        self.bodies.append(json.loads(json.dumps(body)))
        if self.error_at is not None and n >= self.error_at:
            return self.error[0], {"error": self.error[1]}
        # the tool definitions are billed as input too, ahead of the messages
        tools_chars = len(json.dumps(body.get("tools"))) if body.get("tools") else 0
        if hit_chars and tools_chars:
            hit_chars += tools_chars
        prompt = (sum(len(s) for s in ser) + tools_chars) // CHARS_PER_TOKEN
        hit = hit_chars // CHARS_PER_TOKEN
        finish = "stop"
        if "response_format" in body:
            mode = self.final[min(self.final_calls, len(self.final) - 1)]
            self.final_calls += 1
            out = self.final_output
            if mode == "truncate":
                content, finish = final_report(self.role, 10)[:2000], "length"
            elif mode == "prose":
                content = "Here is my summary in words."
            else:
                content = final_report(self.role, 5)
            message: dict[str, Any] = {"role": "assistant", "content": content}
        elif self.research_turns < self.turns:
            self.research_turns += 1
            t = self.research_turns
            calls = [{"id": f"c{t}-{i}", "type": "function", "function": {"name": "fetch", "arguments": json.dumps(
                {"url": f"https://example.org/{self.role}/{t}/{i}"})}} for i in range(self.fetches)]
            calls.append({"id": f"c{t}-ev", "type": "function", "function": {"name": "evidence_append", "arguments": json.dumps(
                {"claim": claim(self.role, t)})}})
            message = {"role": "assistant", "content": "", "reasoning_content": "r" * self.reasoning_chars, "tool_calls": calls}
            out = self.turn_output
            finish = "tool_calls"
        else:
            out = self.final_output
            content = final_report(self.role, 8) if self.answer_in_loop == "json" else "My findings, in prose."
            message = {"role": "assistant", "content": content, "reasoning_content": "r" * self.reasoning_chars}
        usage = {} if self.no_usage else {"prompt_tokens": prompt, "prompt_cache_hit_tokens": hit,
                                          "prompt_cache_miss_tokens": prompt - hit, "completion_tokens": out}
        self.usages.append(usage)
        return 200, {"id": f"sim-{n}", "choices": [{"index": 0, "message": message, "finish_reason": finish}], "usage": usage}


class _Resp:
    def __init__(self, status: int, data: dict[str, Any]):
        self.status_code = status
        self._data = data
        self.text = json.dumps(data)

    def json(self) -> dict[str, Any]:
        return self._data


def _client_for(script: Scripted):
    class Client:
        def __init__(self, *a, **k):
            pass

        async def __aenter__(self):
            return self

        async def __aexit__(self, *exc):
            return False

        async def post(self, url, *a, json=None, **k):  # noqa: A002
            status, data = script.answer(json or {})
            return _Resp(status, data)
    return Client


@dataclass
class Session:
    result: Any
    script: Scripted
    run_dir: Path
    dispatched: list[str]

    @property
    def input_tokens(self) -> int:
        return sum(u.get("prompt_tokens", 0) for u in self.script.usages)

    @property
    def cached_tokens(self) -> int:
        return sum(u.get("prompt_cache_hit_tokens", 0) for u in self.script.usages)

    @property
    def output_tokens(self) -> int:
        return sum(u.get("completion_tokens", 0) for u in self.script.usages)

    def cost(self, provider: str, model: str) -> Decimal:
        return price_usages(self.script.usages, provider, model)


def price_usages(usages: list[dict[str, Any]], provider: str, model: str) -> Decimal:
    """The DeepSeek shaped usages priced at the peak tier of `provider`
    and `model`. For Anthropic, the cached prefix is a cache read and the
    rest a five minute cache write (how an Agent SDK session bills)."""
    from worker import prices
    from worker.loops import price_call
    table = prices.embedded()
    total = Decimal(0)
    for u in usages:
        if not u:
            continue
        if provider == "anthropic":
            u = {"input_tokens": 0, "cache_creation_input_tokens": u["prompt_cache_miss_tokens"],
                 "cache_read_input_tokens": u["prompt_cache_hit_tokens"], "output_tokens": u["completion_tokens"]}
        row = price_call(provider, model, u, PEAK, table)
        total += row.cost_usd
    return total


def simulate(script: Scripted, *, limits=None, keep_recent: int | None = None, budget_usd: float = 100.0,
             max_turns: int = 30, model: str = "deepseek-v4-pro", tools=("fetch", "workspace_read", "evidence_append"),
             schema: str = "RoleReport", now: datetime = PEAK) -> Session:
    """`now` is the clock the loop prices its calls at: the peak tier by
    default, so a figure never depends on the time of day the test runs."""
    from worker import prices
    from worker.loops import native
    from worker.models import Choice
    from worker.tools import ToolContext, evidence_append
    prices.set_table(prices.embedded())
    run_dir = Path(tempfile.mkdtemp(prefix="spend-sim-"))
    ctx = ToolContext("sim-run", run_dir, None, [], replay=True, snapshots={})
    dispatched: list[str] = []
    page_chars = script.page_chars

    async def dispatch(c, name, args):
        dispatched.append(name)
        if name == "fetch":
            body = page(args["url"], page_chars)
            return f"[status 200, fetched_at 2026-10-11T09:00:00Z, snapshot abcdef123456, {len(body)} chars of {len(body)}]\n{body}", True
        if name == "evidence_append":
            return await evidence_append(c, args), True
        return "ok", True

    patches = [mock.patch.object(native.httpx, "AsyncClient", _client_for(script)),
               mock.patch.object(native, "dispatch", dispatch),
               mock.patch.object(native, "datetime", frozen_datetime(now)),
               mock.patch.object(native.db, "kill_switch_on", lambda conn: False),
               mock.patch("worker.live.guard", lambda p: None)]
    if keep_recent is not None:
        patches.append(mock.patch.object(native, "KEEP_RECENT_TURNS", keep_recent))
    for p in patches:
        p.start()
    try:
        from worker.agents import load_registry
        spec = load_registry(overrides=False)[script.role]
        task = ("Research subject: Example Token (kind: token).\nChain: solana. Identifier: EXAMPLE.\nStarting URL: https://example.org.\n"
                f"Your role: {spec.role}. Components you own: {', '.join(spec.components)}.\nYour workspace is {run_dir}. "
                "Write questions.md first and evidence.jsonl as you go.\nQuestions the Scout raised: " + "q" * 600)
        res = asyncio.run(native.run(Choice("deepseek", model, "standard"), spec.system_prompt, task,
                                     tuple(tools), schema, ctx, max_turns=max_turns, wall_seconds=3600, budget_usd=budget_usd,
                                     audit=mock.MagicMock(), role=script.role, limits=limits))
    finally:
        for p in patches:
            p.stop()
    return Session(res, script, run_dir, dispatched)
