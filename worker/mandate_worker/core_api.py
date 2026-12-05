"""The core's internal routes, the worker's only way to data and storage
(docs/API.md, "Internal routes" and "Revision 2 Dec 2026"). Bearer
MANDATE_INTERNAL_TOKEN, JSON.

Many teams: every claim reply names a team_id. `for_team(team_id)` gives a
client that puts that team_id into every write and reads the team's own
controls (GET /internal/controls?team_id=). The core round-robins claims
across teams; the worker runs one item at a time.

A test passes an httpx transport (MockTransport) instead of a network."""
from __future__ import annotations

from typing import Any

import httpx

from .config import SETTINGS, USER_AGENT, Settings


class CoreError(RuntimeError):
    """The core answered with an error, or could not be reached."""

    def __init__(self, message: str, status: int | None = None):
        super().__init__(message)
        self.status = status


def team_of(claimed: dict[str, Any], inner: str) -> Any:
    """The team_id of a claim reply: at the top level, else inside its item."""
    tid = claimed.get("team_id")
    if tid is None and isinstance(claimed.get(inner), dict):
        tid = claimed[inner].get("team_id")
    return tid


class CoreAPI:
    def __init__(self, settings: Settings | None = None, *, transport: httpx.AsyncBaseTransport | None = None,
                 base_url: str | None = None, token: str | None = None, team_id: Any = None,
                 _shared: "CoreAPI | None" = None):
        self.settings = settings or SETTINGS
        self._base = (base_url or self.settings.core_url).rstrip("/")
        self._token = token
        self._transport = transport
        self._client: httpx.AsyncClient | None = None
        self._shared = _shared
        self.team_id = team_id

    def for_team(self, team_id: Any) -> "CoreAPI":
        """The same connection, scoped to one team."""
        root = self._shared or self
        return CoreAPI(self.settings, transport=self._transport, base_url=self._base, token=self._token,
                       team_id=team_id, _shared=root)

    def _headers(self) -> dict[str, str]:
        token = self._token if self._token is not None else (self.settings.internal_token or "")
        return {"Authorization": f"Bearer {token}", "User-Agent": USER_AGENT, "Accept": "application/json"}

    @property
    def client(self) -> httpx.AsyncClient:
        if self._shared is not None:
            return self._shared.client
        if self._client is None or self._client.is_closed:
            self._client = httpx.AsyncClient(base_url=self._base, transport=self._transport,
                                             timeout=self.settings.http_seconds, follow_redirects=False)
        return self._client

    async def aclose(self) -> None:
        if self._shared is None and self._client is not None:
            await self._client.aclose()

    async def _call(self, method: str, path: str, body: Any = None, *, timeout: float | None = None,
                    params: dict[str, Any] | None = None) -> Any:
        if method == "POST" and self.team_id is not None:
            body = {**(body or {}), "team_id": self.team_id}
        try:
            r = await self.client.request(method, path, json=body, params=params, headers=self._headers(),
                                          timeout=timeout or self.settings.http_seconds)
        except httpx.HTTPError as exc:
            raise CoreError(f"{method} {path}: core unreachable ({type(exc).__name__})") from exc
        if r.status_code == 204:
            return None
        if r.status_code >= 400:
            sentence = ""
            try:
                got = r.json() or {}
                sentence = got.get("sentence") or got.get("error") or ""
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
        """{killed, investigate_paused, budget_left_usd}: the team's when scoped, the service's otherwise."""
        params = {"team_id": self.team_id} if self.team_id is not None else None
        return await self._call("GET", "/internal/controls", params=params) or {}

    # --- claims (unscoped: the core picks the team) ---

    async def claim_run(self) -> dict[str, Any] | None:
        return await self._call("POST", "/internal/runs/claim")

    async def claim_review(self) -> dict[str, Any] | None:
        return await self._call("POST", "/internal/reviews/claim")

    async def claim_draft(self) -> dict[str, Any] | None:
        return await self._call("POST", "/internal/drafts/claim")

    async def claim_case(self) -> dict[str, Any] | None:
        return await self._call("POST", "/internal/cases/claim")

    async def claim_note(self) -> dict[str, Any] | None:
        """A coin's note waiting for words: {note, measures, facts, unread, ...}."""
        return await self._call("POST", "/internal/notes/claim")

    async def claim_thesis(self, kinds: list[str]) -> dict[str, Any] | None:
        """A thesis job due now, of the kinds named: {job, note, model_policy, budget_left_usd}."""
        return await self._call("POST", "/internal/thesis/claim", {"kinds": kinds})

    async def answer_note(self, note_id: int, body: dict[str, Any]) -> dict[str, Any]:
        """{ok, retry, status, problems, sha256, verdict}"""
        return await self._call("POST", f"/internal/notes/{note_id}/answer", body) or {}

    # --- investigations ---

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

    # --- reviews, drafts, cases ---

    async def answer_review(self, review_id: int, body: dict[str, Any]) -> dict[str, Any]:
        """{ok, status, refused: [{mint, reason}], number_check}"""
        return await self._call("POST", f"/internal/reviews/{review_id}/answer", body) or {}

    async def answer_draft(self, draft_id: int, body: dict[str, Any]) -> dict[str, Any]:
        """{ok, accepted, refused: [{n, reason}]}"""
        return await self._call("POST", f"/internal/drafts/{draft_id}/answer", body) or {}

    async def reply_case(self, case_id: int, body: dict[str, Any]) -> dict[str, Any]:
        return await self._call("POST", f"/internal/cases/{case_id}/reply", body) or {}

    # --- steps ---

    async def tool(self, name: str, *, args: dict[str, Any], refs: dict[str, Any]) -> dict[str, Any]:
        """{facts: ToolFact[], sources: [...], text}. `refs` are the caller's
        ids: run_id and session_id, or review_id."""
        return await self._call("POST", f"/internal/tools/{name}", {**refs, "args": args},
                                timeout=self.settings.tool_seconds) or {}

    async def tool_call_begin(self, *, refs: dict[str, Any], seq: int, tool: str, input: dict[str, Any]) -> dict[str, Any]:
        """{id, refused}"""
        return await self._call("POST", "/internal/tool_calls", {**refs, "seq": seq, "tool": tool, "input": input}) or {}

    async def tool_call_end(self, call_id: int, *, ok: bool, result_excerpt: str, fact_ids: list[int], ms: int | None,
                            refused_reason: str | None) -> Any:
        return await self._call("POST", f"/internal/tool_calls/{call_id}",
                                {"ok": ok, "result_excerpt": result_excerpt, "fact_ids": fact_ids, "ms": ms,
                                 "refused_reason": refused_reason})

    async def post_cost(self, *, refs: dict[str, Any], role: str, model: str, tokens_in: int, tokens_out: int,
                        usd: float) -> Any:
        if refs.get("note_id"):
            # a note's cost counts against the notes' own daily limit
            return await self._call("POST", "/internal/notes/costs",
                                    {"note_id": refs["note_id"], "role": role, "model": model, "tokens_in": tokens_in,
                                     "tokens_out": tokens_out, "usd": round(usd, 8)})
        return await self._call("POST", "/internal/costs",
                                {**refs, "role": role, "model": model, "tokens_in": tokens_in,
                                 "tokens_out": tokens_out, "usd": round(usd, 8)})
