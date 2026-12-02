"""A fake core (httpx MockTransport over the internal routes) and a fake
model runner: the whole team runs with no network and no key.

All addresses, names and figures here are placeholders."""
from __future__ import annotations

import asyncio
import itertools
import json
import re
import time
from dataclasses import dataclass, field
from datetime import datetime, timezone
from typing import Any, Callable

import httpx
from harness_platform import prices
from harness_platform.loops import LoopResult, price_call

from mandate_worker.config import Settings
from mandate_worker.core_api import CoreAPI

MINT = "Tok1111111111111111111111111111111111111111"     # placeholder, not a real mint
POOL = "Poo11111111111111111111111111111111111111111"     # placeholder, not a real pool


class FakeCore:
    """The core's internal routes, in memory."""

    def __init__(self, *, controls: dict[str, Any] | None = None, memo_verdicts: list[dict[str, Any]] | None = None,
                 sessions: list[dict[str, Any]] | None = None, begin_refused: str | None = None,
                 asks: list[dict[str, Any]] | None = None):
        self.controls_body = controls or {"killed": False, "investigate_paused": False, "budget_left_usd": 5.0}
        self.memo_verdicts = list(memo_verdicts or [{"ok": True, "number_check": {"ok": True, "checked": 3}, "status": "done"}])
        self.begin_refused = begin_refused
        self.fact_ids = itertools.count(1001)
        self.claim_ids = itertools.count(501)
        self.call_ids = itertools.count(1)
        self.run_facts: set[int] = set()
        self.claims: dict[int, dict[str, Any]] = {}
        self.attacks: list[dict[str, Any]] = []
        self.memos: list[dict[str, Any]] = []
        self.finished: dict[int, dict[str, Any]] = {}
        self.started: list[int] = []
        self.calls_begun: list[dict[str, Any]] = []
        self.calls_ended: dict[int, dict[str, Any]] = {}
        self.costs: list[dict[str, Any]] = []
        self.tool_hits: list[tuple[str, dict[str, Any]]] = []
        self.asks = list(asks or [])
        self.answers: dict[int, dict[str, Any]] = {}
        self.requests: list[tuple[str, str]] = []
        self.auth: set[str] = set()
        self.sessions = sessions or [{"id": 11, "role": "market", "status": "pending"},
                                     {"id": 12, "role": "token", "status": "pending"},
                                     {"id": 13, "role": "challenger", "status": "pending"},
                                     {"id": 14, "role": "memo", "status": "pending"}]
        self.claimable = True

    def claimed(self) -> dict[str, Any]:
        return {"run": {"id": 27, "line_number": 2, "line_sentence": "The largest position stays at or below the ceiling.",
                        "metric": "largest_position_share", "mint": MINT, "symbol": "TOKA", "model_policy": None,
                        "attempt": 1},
                "sessions": [dict(s) for s in self.sessions]}

    def handler(self, request: httpx.Request) -> httpx.Response:
        path, method = request.url.path, request.method
        self.requests.append((method, path))
        self.auth.add(request.headers.get("authorization", ""))
        body = json.loads(request.content) if request.content else {}
        if path == "/internal/controls":
            return httpx.Response(200, json=self.controls_body)
        if path == "/internal/runs/claim":
            if not self.claimable:
                return httpx.Response(204)
            self.claimable = False
            return httpx.Response(200, json=self.claimed())
        m = re.fullmatch(r"/internal/sessions/(\d+)/(start|heartbeat|finish)", path)
        if m:
            sid, what = int(m.group(1)), m.group(2)
            if what == "start":
                self.started.append(sid)
            elif what == "finish":
                self.finished[sid] = body
            return httpx.Response(200, json={"ok": True})
        m = re.fullmatch(r"/internal/tools/(\w+)", path)
        if m:
            name = m.group(1)
            self.tool_hits.append((name, body))
            if body.get("args", {}).get("mint") == "missing":
                return httpx.Response(404, json={"error": "not_found", "sentence": "No such token."})
            facts = []
            for label in ("price", "change_30d"):
                fid = next(self.fact_ids)
                self.run_facts.add(fid)
                facts.append({"id": fid, "name": f"{name}_{label}", "label": f"TOKA {label}", "subject": MINT,
                              "value": 0.5, "text_value": None, "unit": "usd", "display": "$0.5000",
                              "as_of": "2026-12-01T10:00:00Z"})
            return httpx.Response(200, json={"facts": facts, "text": f"{name} answered.",
                                             "sources": [{"endpoint": f"/fake/{name}", "fetched_at": "2026-12-01T10:00:00Z",
                                                          "recorded": True}]})
        if path == "/internal/tool_calls" and method == "POST":
            cid = next(self.call_ids)
            self.calls_begun.append({**body, "id": cid})
            return httpx.Response(200, json={"id": cid, "refused": self.begin_refused})
        m = re.fullmatch(r"/internal/tool_calls/(\d+)", path)
        if m:
            self.calls_ended[int(m.group(1))] = body
            return httpx.Response(200, json={"ok": True})
        m = re.fullmatch(r"/internal/runs/(\d+)/claims", path)
        if m:
            kept, dropped = [], 0
            for c in body["claims"]:
                if c["fact_ids"] and set(c["fact_ids"]) <= self.run_facts:
                    cid = next(self.claim_ids)
                    self.claims[cid] = {**c, "session_id": body["session_id"]}
                    kept.append(cid)
                else:
                    dropped += 1
            return httpx.Response(200, json={"kept": kept, "dropped": dropped})
        m = re.fullmatch(r"/internal/runs/(\d+)/attacks", path)
        if m:
            kept = [a for a in body["attacks"] if a["claim_id"] in self.claims]
            self.attacks.extend(kept)
            return httpx.Response(200, json={"kept": len(kept), "dropped": len(body["attacks"]) - len(kept)})
        m = re.fullmatch(r"/internal/runs/(\d+)/memo", path)
        if m:
            self.memos.append(body["memo"])
            verdict = self.memo_verdicts.pop(0) if self.memo_verdicts else {"ok": False, "status": "held"}
            return httpx.Response(200, json=verdict)
        if path == "/internal/costs":
            self.costs.append(body)
            return httpx.Response(200, json={"ok": True})
        if path == "/internal/asks/claim":
            if not self.asks:
                return httpx.Response(204)
            return httpx.Response(200, json={"ask": self.asks.pop(0)})
        m = re.fullmatch(r"/internal/asks/(\d+)/answer", path)
        if m:
            self.answers[int(m.group(1))] = body
            return httpx.Response(200, json={"ok": True, "status": body.get("status")})
        return httpx.Response(404, json={"error": "not_found", "sentence": f"no route {method} {path}"})

    def api(self, settings: Settings) -> CoreAPI:
        return CoreAPI(settings, transport=httpx.MockTransport(self.handler), base_url="http://core.test",
                       token="test-internal-token")


def rows_for(model: str) -> list:
    return [price_call("anthropic", model, {"input_tokens": 1000, "output_tokens": 200},
                       datetime.now(timezone.utc), prices.embedded())]


async def sdk_step(call, name: str, args: dict[str, Any]) -> str:
    """One tool call the way the SDK makes it: the pre hook, the guard, the
    MCP handler (dispatch), the post hook."""
    from mandate_worker.tools import dispatch
    full = f"mcp__data__{name}" if not name[0].isupper() else name
    tid = f"tu-{time.monotonic_ns()}"
    pre = await call.audit.pre({"tool_name": full, "tool_input": args}, tid, None)
    if pre:
        return "denied: " + pre["hookSpecificOutput"]["permissionDecisionReason"]
    guard = call.host.sandbox.make_guard(call.run_dir)
    verdict = await guard(full, args, None)
    if getattr(verdict, "behavior", "allow") == "deny":
        return "denied: " + verdict.message
    text, allowed = await dispatch(call.ctx, name, args)
    await call.audit.post({"tool_name": full, "tool_input": args,
                           "tool_response": {"content": [{"type": "text", "text": text}], "is_error": not allowed}}, tid, None)
    return text


def fact_ids_in(text: str) -> list[int]:
    return [int(x) for x in re.findall(r"fact:(\d+)", text)]


@dataclass
class FakeRunner:
    """Scripted roles. `fail` names roles that return no output; `events`
    records (role, 'start'|'end', time) for the concurrency test."""
    fail: set[str] = field(default_factory=set)
    delay: float = 0.05
    events: list[tuple[str, str, float]] = field(default_factory=list)
    calls: list[Any] = field(default_factory=list)
    attack_unknown: bool = True
    memo_text: str = "The reading is {fact:%d} against the limit."
    on_role: dict[str, Callable] = field(default_factory=dict)

    async def __call__(self, call) -> LoopResult:
        self.calls.append(call)
        self.events.append((call.role, "start", time.monotonic()))
        try:
            if call.role in self.on_role:
                return await self.on_role[call.role](call)
            if call.role in self.fail:
                await asyncio.sleep(self.delay)
                return LoopResult(None, 3, "wall clock cap of 300s reached", rows_for(call.model))
            return await getattr(self, call.role)(call)
        finally:
            self.events.append((call.role, "end", time.monotonic()))

    async def market(self, call) -> LoopResult:
        text = await sdk_step(call, "price_history", {"mint": MINT})
        ids = fact_ids_in(text)
        await asyncio.sleep(self.delay)
        out = {"role": "market", "summary": "The token moved more than the market.",
               "claims": [{"text": f"The token's price is {{fact:{ids[0]}}}.", "kind": "price", "supports": True,
                           "fact_ids": [ids[0]], "as_of": "2026-12-01T10:00:00Z"},
                          {"text": "A figure from memory.", "kind": "context", "supports": True, "fact_ids": [999999]}],
               "unknowns": []}
        return LoopResult(out, 4, None, rows_for(call.model))

    async def token(self, call) -> LoopResult:
        text = await sdk_step(call, "token_pools", {"mint": MINT})
        ids = fact_ids_in(text)
        await asyncio.sleep(self.delay)
        out = {"role": "token", "summary": "The pools are thin.",
               "claims": [{"text": f"The deepest pool holds {{fact:{ids[0]}}}.", "kind": "depth", "supports": False,
                           "fact_ids": [ids[0]]}],
               "unknowns": ["No trade history was read."]}
        return LoopResult(out, 4, None, rows_for(call.model))

    async def challenger(self, call) -> LoopResult:
        ids = [int(x) for x in re.findall(r'"claim_id": (\d+)', call.task)]
        attacks = [{"claim_id": i, "verdict": "weakened", "reason": "One source only.", "fact_ids": []} for i in ids[:1]]
        if self.attack_unknown:
            attacks.append({"claim_id": 987654, "verdict": "refuted", "reason": "An invented claim.", "fact_ids": []})
        out = {"role": "challenger", "case_against": "The move may reverse.", "attacks": attacks,
               "confidence_haircut": 0.2, "unknowns": []}
        return LoopResult(out, 3, None, rows_for(call.model))

    async def memo(self, call) -> LoopResult:
        text = await sdk_step(call, "candidate_plans", {})
        ids = fact_ids_in(text)
        paras = [{"n": n, "heading": h, "text": self.memo_text % ids[0], "fact_ids": []}
                 for n, h in enumerate(("Finding", "Cause", "The case against", "Decision"), start=1)]
        out = {"decision": "propose", "headline": "A small sale restores part of the limit.", "paragraphs": paras,
               "plan_id": 2, "could_not_support": []}
        return LoopResult(out, 3, None, rows_for(call.model))
