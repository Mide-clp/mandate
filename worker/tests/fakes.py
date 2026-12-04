"""A fake core (httpx MockTransport over the internal routes), a fake model
runner, and a fake Gemini endpoint for harness_platform's real native tool
loop: everything runs with no network and no real key.

All addresses, names, team ids and figures here are placeholders."""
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
MINT_B = "Tok2222222222222222222222222222222222222222"   # placeholder, not a real mint
TEAM = 7                                                   # placeholder team id


def tool_fact(fid: int, label: str, display: str = "$0.5000") -> dict[str, Any]:
    return {"id": fid, "name": label.replace(" ", "_"), "label": label, "subject": MINT, "value": 0.5,
            "text_value": None, "unit": "usd", "display": display, "as_of": "2026-12-01T10:00:00Z"}


def digest() -> dict[str, Any]:
    return {"hash": "d-0001", "at": "2026-12-01T10:00:00Z", "step": "normal", "vault_total": tool_fact(2001, "vault total"),
            "holdings": [{"mint": MINT, "symbol": "TOKA", "stable": False, "amount": tool_fact(2002, "TOKA amount", "1,000"),
                          "price_a": tool_fact(2003, "TOKA pool price"), "price_b": tool_fact(2004, "TOKA market price"),
                          "value": None, "share": tool_fact(2005, "TOKA share", "52.0%"), "change_7d": None,
                          "change_30d": tool_fact(2006, "TOKA 30 day change", "+31%"), "pool_depth": None,
                          "volume_24h": None, "flag": "ok"},
                         {"mint": MINT_B, "symbol": "STBL", "stable": True, "amount": tool_fact(2007, "STBL amount", "900"),
                          "price_a": None, "price_b": tool_fact(2008, "STBL price", "$1.00"), "value": None,
                          "share": tool_fact(2009, "STBL share", "48.0%"), "change_7d": None, "change_30d": None,
                          "pool_depth": None, "volume_24h": None, "flag": "ok"}],
            "lines": [{"number": 1, "sentence": "The largest position stays at or below the ceiling.", "state": "tripping",
                       "reading": tool_fact(2005, "TOKA share", "52.0%"), "trip_count": 2}],
            "wake": None, "allowed": ["nothing", "watch", "look_closer", "propose", "escalate"]}


class FakeCore:
    """The core's internal routes, in memory."""

    def __init__(self, *, controls: dict[str, Any] | None = None, memo_verdicts: list[dict[str, Any]] | None = None,
                 sessions: list[dict[str, Any]] | None = None, begin_refused: str | None = None,
                 reviews: list[dict[str, Any]] | None = None, drafts: list[dict[str, Any]] | None = None,
                 cases: list[dict[str, Any]] | None = None, runs: bool = True,
                 notes: list[dict[str, Any]] | None = None, note_verdicts: list[dict[str, Any]] | None = None):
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
        self.reviews = list(reviews or [])
        self.drafts = list(drafts or [])
        self.cases = list(cases or [])
        self.review_answers: dict[int, dict[str, Any]] = {}
        self.draft_answers: dict[int, dict[str, Any]] = {}
        self.case_replies: dict[int, dict[str, Any]] = {}
        self.requests: list[tuple[str, str]] = []
        self.writes: list[tuple[str, dict[str, Any]]] = []
        self.control_queries: list[str | None] = []
        self.auth: set[str] = set()
        self.sessions = sessions or [{"id": 11, "role": "market", "status": "pending"},
                                     {"id": 12, "role": "token", "status": "pending"},
                                     {"id": 13, "role": "challenger", "status": "pending"},
                                     {"id": 14, "role": "memo", "status": "pending"}]
        self.claimable = runs
        self.notes = list(notes or [])
        self.note_verdicts = list(note_verdicts or [])
        self.note_answers: list[tuple[int, dict[str, Any]]] = []
        self.note_costs: list[dict[str, Any]] = []

    def claimed(self) -> dict[str, Any]:
        return {"team_id": TEAM,
                "run": {"id": 27, "line_number": 2, "line_sentence": "The largest position stays at or below the ceiling.",
                        "metric": "largest_position_share", "mint": MINT, "symbol": "TOKA", "model_policy": None,
                        "attempt": 1},
                "sessions": [dict(s) for s in self.sessions]}

    def _facts(self, name: str, n: int = 2) -> list[dict[str, Any]]:
        out = []
        for label in ("price", "change_30d")[:n]:
            fid = next(self.fact_ids)
            self.run_facts.add(fid)
            out.append(tool_fact(fid, f"TOKA {label}"))
        return out

    def handler(self, request: httpx.Request) -> httpx.Response:
        path, method = request.url.path, request.method
        self.requests.append((method, path))
        self.auth.add(request.headers.get("authorization", ""))
        body = json.loads(request.content) if request.content else {}
        if method == "POST" and not path.endswith("/claim"):
            self.writes.append((path, body))
        if path == "/internal/controls":
            self.control_queries.append(request.url.params.get("team_id"))
            return httpx.Response(200, json=self.controls_body)
        if path == "/internal/runs/claim":
            if not self.claimable:
                return httpx.Response(204)
            self.claimable = False
            return httpx.Response(200, json=self.claimed())
        for route, queue in (("reviews", self.reviews), ("drafts", self.drafts), ("cases", self.cases)):
            if path == f"/internal/{route}/claim":
                return httpx.Response(200, json=queue.pop(0)) if queue else httpx.Response(204)
        if path == "/internal/notes/claim":
            return httpx.Response(200, json=self.notes.pop(0)) if self.notes else httpx.Response(204)
        m = re.fullmatch(r"/internal/notes/(\d+)/answer", path)
        if m:
            self.note_answers.append((int(m.group(1)), body))
            if "error" in body:
                return httpx.Response(200, json={"ok": False, "status": "failed"})
            v = self.note_verdicts.pop(0) if self.note_verdicts else {"ok": True, "status": "ready", "sha256": "ab" * 32}
            return httpx.Response(200, json=v)
        if path == "/internal/notes/costs":
            self.note_costs.append(body)
            return httpx.Response(200, json={"ok": True})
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
            return httpx.Response(200, json={"facts": self._facts(name), "text": f"{name} answered.",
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
        m = re.fullmatch(r"/internal/reviews/(\d+)/answer", path)
        if m:
            self.review_answers[int(m.group(1))] = body
            return httpx.Response(200, json={"ok": "error" not in body, "status": "failed" if "error" in body else "done",
                                             "refused": [], "number_check": {"ok": True, "unsourced": []}})
        m = re.fullmatch(r"/internal/drafts/(\d+)/answer", path)
        if m:
            self.draft_answers[int(m.group(1))] = body
            return httpx.Response(200, json={"ok": True, "accepted": len(body.get("clauses") or []), "refused": []})
        m = re.fullmatch(r"/internal/cases/(\d+)/reply", path)
        if m:
            self.case_replies[int(m.group(1))] = body
            return httpx.Response(200, json={"ok": True})
        return httpx.Response(404, json={"error": "not_found", "sentence": f"no route {method} {path}"})

    def api(self, settings: Settings) -> CoreAPI:
        return CoreAPI(settings, transport=httpx.MockTransport(self.handler), base_url="http://core.test",
                       token="test-internal-token")


def rows_for(model: str) -> list:
    return [price_call("google", model, {"prompt_tokens": 1000, "completion_tokens": 200},
                       datetime.now(timezone.utc), prices.embedded())]


async def step(call, name: str, args: dict[str, Any]) -> str:
    """One tool call the way the native loop makes it: audit.record, dispatch, audit.record_result."""
    from mandate_worker.tools import dispatch
    call.audit.record(name, args)
    text, allowed = await dispatch(call.ctx, name, args)
    call.audit.record_result(name, text, allowed)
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
        text = await step(call, "price_history", {"mint": MINT})
        ids = fact_ids_in(text)
        await asyncio.sleep(self.delay)
        out = {"role": "market", "summary": "The token moved more than the market.",
               "claims": [{"text": f"The token's price is {{fact:{ids[0]}}}.", "kind": "price", "supports": True,
                           "fact_ids": [ids[0]], "as_of": "2026-12-01T10:00:00Z"},
                          {"text": "A figure from memory.", "kind": "context", "supports": True, "fact_ids": [999999]}],
               "unknowns": []}
        return LoopResult(out, 4, None, rows_for(call.model))

    async def token(self, call) -> LoopResult:
        text = await step(call, "token_pools", {"mint": MINT})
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
        text = await step(call, "candidate_plans", {})
        ids = fact_ids_in(text)
        paras = [{"n": n, "heading": h, "text": self.memo_text % ids[0], "fact_ids": []}
                 for n, h in enumerate(("Finding", "Cause", "The case against", "Decision"), start=1)]
        out = {"decision": "propose", "headline": "A small sale restores part of the limit.", "paragraphs": paras,
               "plan_id": 2, "could_not_support": []}
        return LoopResult(out, 3, None, rows_for(call.model))


class FakeGemini:
    """Google's OpenAI-compatible chat completions endpoint, scripted. Each
    entry of `script` is a function of the request body returning the
    assistant message (content and/or tool_calls)."""

    URL = "https://generativelanguage.googleapis.com/v1beta/openai/chat/completions"

    def __init__(self, script: list[Callable[[dict[str, Any]], dict[str, Any]]]):
        self.script = list(script)
        self.requests: list[dict[str, Any]] = []
        self.headers: list[dict[str, str]] = []

    def handler(self, request: httpx.Request) -> httpx.Response:
        assert str(request.url) == self.URL, request.url
        body = json.loads(request.content)
        self.requests.append(body)
        self.headers.append(dict(request.headers))
        msg = self.script.pop(0)(body) if self.script else {"content": "{}"}
        return httpx.Response(200, json={"id": f"resp-{len(self.requests)}",
                                         "choices": [{"message": {"role": "assistant", **msg},
                                                      "finish_reason": "tool_calls" if msg.get("tool_calls") else "stop"}],
                                         "usage": {"prompt_tokens": 800, "completion_tokens": 120, "total_tokens": 920}})

    def install(self, monkeypatch) -> None:
        from harness_platform.loops import native
        real = httpx.AsyncClient
        transport = httpx.MockTransport(self.handler)

        def client(*a, **kw):
            # native.httpx is the httpx module: only clients without their own
            # transport (the native loop's) are pointed at the fake Gemini
            kw.setdefault("transport", transport)
            return real(*a, **kw)
        monkeypatch.setattr(native.httpx, "AsyncClient", client)


def tool_call(name: str, args: dict[str, Any]) -> dict[str, Any]:
    return {"tool_calls": [{"id": "", "type": "function", "function": {"name": name, "arguments": json.dumps(args)}}]}


def answer(obj: dict[str, Any]) -> dict[str, Any]:
    return {"content": json.dumps(obj)}


def last_tool_text(body: dict[str, Any]) -> str:
    return next(m["content"] for m in reversed(body["messages"]) if m["role"] == "tool")
