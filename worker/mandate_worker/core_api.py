"""The core's internal routes, the worker's only way to data and storage
(docs/API.md, "Internal routes"). Bearer MANDATE_INTERNAL_TOKEN, JSON.

The core makes every CoinGecko, chain and database call; the worker posts
what its AI roles did and reads what they may use. A test passes an
httpx transport (MockTransport) instead of a network."""
from __future__ import annotations

from typing import Any

import httpx

from .config import SETTINGS, USER_AGENT, Settings


class CoreError(RuntimeError):
    """The core answered with an error, or could not be reached."""

    def __init__(self, message: str, status: int | None = None):
        super().__init__(message)
        self.status = status


class CoreAPI:
    def __init__(self, settings: Settings | None = None, *, transport: httpx.AsyncBaseTransport | None = None,
                 base_url: str | None = None, token: str | None = None):
        self.settings = settings or SETTINGS
        self._base = (base_url or self.settings.core_url).rstrip("/")
        self._token = token
        self._transport = transport
        self._client: httpx.AsyncClient | None = None

    def _headers(self) -> dict[str, str]:
        token = self._token if self._token is not None else (self.settings.internal_token or "")
        return {"Authorization": f"Bearer {token}", "User-Agent": USER_AGENT, "Accept": "application/json"}

    @property
    def client(self) -> httpx.AsyncClient:
        if self._client is None or self._client.is_closed:
            self._client = httpx.AsyncClient(base_url=self._base, transport=self._transport,
                                             timeout=self.settings.http_seconds, follow_redirects=False)
        return self._client

    async def aclose(self) -> None:
        if self._client is not None:
            await self._client.aclose()

    async def _call(self, method: str, path: str, body: Any = None, *, timeout: float | None = None) -> Any:
        try:
            r = await self.client.request(method, path, json=body, headers=self._headers(),
                                          timeout=timeout or self.settings.http_seconds)
        except httpx.HTTPError as exc:
            raise CoreError(f"{method} {path}: core unreachable ({type(exc).__name__})") from exc
        if r.status_code == 204:
            return None
        if r.status_code >= 400:
            sentence = ""
            try:
                sentence = (r.json() or {}).get("sentence") or (r.json() or {}).get("error") or ""
            except ValueError:
                sentence = r.text[:200]
            raise CoreError(f"{method} {path}: {r.status_code} {sentence}".strip(), r.status_code)
        if not r.content:
            return {}
        try:
            return r.json()
        except ValueError as exc:
            raise CoreError(f"{method} {path}: the core's answer was not JSON") from exc

    # --- switches and budget ---

    async def controls(self) -> dict[str, Any]:
        """{killed, investigate_paused, budget_left_usd}"""
        return await self._call("GET", "/internal/controls") or {}

    # --- investigations ---

    async def claim_run(self) -> dict[str, Any] | None:
        """{run: {...}, sessions: [...]} or None when nothing is queued (204)."""
        return await self._call("POST", "/internal/runs/claim")

    async def session_start(self, session_id: int) -> Any:
        return await self._call("POST", f"/internal/sessions/{session_id}/start", {})

    async def session_heartbeat(self, session_id: int) -> Any:
        return await self._call("POST", f"/internal/sessions/{session_id}/heartbeat", {})

    async def session_finish(self, session_id: int, *, status: str, output: Any, turns: int, cost_usd: float,
                             model: str, error: str | None) -> Any:
        return await self._call("POST", f"/internal/sessions/{session_id}/finish",
                                {"status": status, "output": output, "turns": turns, "cost_usd": round(cost_usd, 8),
                                 "model": model, "error": error})

    async def post_claims(self, run_id: int, session_id: int, claims: list[dict[str, Any]]) -> dict[str, Any]:
        """{kept: ID[], dropped: n}; kept is read in the order the claims were sent."""
        return await self._call("POST", f"/internal/runs/{run_id}/claims",
                                {"session_id": session_id, "claims": claims}) or {"kept": [], "dropped": 0}

    async def post_attacks(self, run_id: int, attacks: list[dict[str, Any]]) -> dict[str, Any]:
        return await self._call("POST", f"/internal/runs/{run_id}/attacks", {"attacks": attacks}) or {}

    async def post_memo(self, run_id: int, memo: dict[str, Any]) -> dict[str, Any]:
        """{ok, number_check, status} or {ok: false, retry: true, unsourced}."""
        return await self._call("POST", f"/internal/runs/{run_id}/memo", {"memo": memo}) or {}

    # --- steps ---

    async def tool(self, name: str, *, run_id: int | None, session_id: int | None, ask_id: int | None,
                   args: dict[str, Any]) -> dict[str, Any]:
        """{facts: ToolFact[], sources: [...], text}"""
        body: dict[str, Any] = {"run_id": run_id, "session_id": session_id, "args": args}
        if ask_id is not None:
            body["ask_id"] = ask_id
        return await self._call("POST", f"/internal/tools/{name}", body, timeout=self.settings.tool_seconds) or {}

    async def tool_call_begin(self, *, run_id: int | None, session_id: int | None, ask_id: int | None, seq: int,
                              tool: str, input: dict[str, Any]) -> dict[str, Any]:
        """{id, refused}"""
        return await self._call("POST", "/internal/tool_calls",
                                {"run_id": run_id, "session_id": session_id, "ask_id": ask_id, "seq": seq,
                                 "tool": tool, "input": input}) or {}

    async def tool_call_end(self, call_id: int, *, ok: bool, result_excerpt: str, fact_ids: list[int], ms: int | None,
                            refused_reason: str | None) -> Any:
        return await self._call("POST", f"/internal/tool_calls/{call_id}",
                                {"ok": ok, "result_excerpt": result_excerpt, "fact_ids": fact_ids, "ms": ms,
                                 "refused_reason": refused_reason})

    async def post_cost(self, *, run_id: int | None, session_id: int | None, ask_id: int | None, role: str, model: str,
                        tokens_in: int, tokens_out: int, usd: float) -> Any:
        return await self._call("POST", "/internal/costs",
                                {"run_id": run_id, "session_id": session_id, "ask_id": ask_id, "role": role,
                                 "model": model, "tokens_in": tokens_in, "tokens_out": tokens_out,
                                 "usd": round(usd, 8)})

    # --- questions about a holding ---

    async def claim_ask(self) -> dict[str, Any] | None:
        """{ask: {id, mint, symbol, question, quote_usd, model_policy?}} or None (204)."""
        return await self._call("POST", "/internal/asks/claim")

    async def answer_ask(self, ask_id: int, body: dict[str, Any]) -> dict[str, Any]:
        return await self._call("POST", f"/internal/asks/{ask_id}/answer", body) or {}
