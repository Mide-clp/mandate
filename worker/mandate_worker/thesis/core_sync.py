"""The core's thesis routes, synchronously, for the engine's code (which
runs in a thread, as the harness's did): the job's only way to CoinGecko,
to the stored fact packs and theses, and to cost rows. Bearer
MANDATE_INTERNAL_TOKEN, JSON. A test passes an httpx transport.
"""
from __future__ import annotations

from typing import Any

import httpx

from ..config import SETTINGS, USER_AGENT, Settings


class CoreError(RuntimeError):
    def __init__(self, message: str, status: int | None = None, kind: str = ""):
        super().__init__(message)
        self.status = status
        self.kind = kind


class SyncCore:
    def __init__(self, settings: Settings | None = None, *, transport: httpx.BaseTransport | None = None,
                 base_url: str | None = None, token: str | None = None):
        self.settings = settings or SETTINGS
        self._client = httpx.Client(base_url=(base_url or self.settings.core_url).rstrip("/"), transport=transport,
                                    timeout=self.settings.tool_seconds, follow_redirects=False)
        self._token = token
        self.cg_calls = 0

    def close(self) -> None:
        self._client.close()

    def _headers(self) -> dict[str, str]:
        token = self._token if self._token is not None else (self.settings.internal_token or "")
        return {"Authorization": f"Bearer {token}", "User-Agent": USER_AGENT, "Accept": "application/json"}

    def call(self, method: str, path: str, body: Any = None, params: dict[str, Any] | None = None,
             timeout: float | None = None) -> Any:
        try:
            r = self._client.request(method, path, json=body, params=params, headers=self._headers(),
                                     timeout=timeout or self.settings.tool_seconds)
        except httpx.HTTPError as exc:
            raise CoreError(f"{method} {path}: core unreachable ({type(exc).__name__})") from exc
        if r.status_code == 204:
            return None
        if r.status_code >= 400:
            kind, sentence = "", ""
            try:
                got = r.json() or {}
                kind, sentence = got.get("error") or "", got.get("sentence") or ""
            except ValueError:
                sentence = r.text[:200]
            raise CoreError(f"{method} {path}: {r.status_code} {sentence}".strip(), r.status_code, kind)
        if not r.content:
            return {}
        return r.json()

    # --- CoinGecko, on the notes' daily ceiling ---

    def coingecko(self, path: str, query: dict[str, Any] | None = None) -> dict[str, Any]:
        """{status, url, hash, fetched_at, body}; CoreError 429 when the day's reads are used."""
        self.cg_calls += 1
        return self.call("POST", "/internal/thesis/coingecko",
                         {"path": path, "query": {k: str(v) for k, v in (query or {}).items()}}, timeout=60) or {}

    # --- packs ---

    def save_pack(self, body: dict[str, Any]) -> dict[str, Any]:
        return self.call("POST", "/internal/thesis/packs", body, timeout=60) or {}

    def stored_pack(self, mint: str, max_age_hours: float = 36) -> dict[str, Any] | None:
        try:
            return self.call("GET", f"/internal/thesis/packs/{mint}", params={"max_age_hours": max_age_hours})
        except CoreError as exc:
            if exc.status == 404:
                return None
            raise

    # --- social: the core's stored daily readings ---

    def social(self, coin_id: str, days: int = 30) -> list[dict[str, Any]]:
        """The coin's Telegram and Discord readings, newest first (one a source a day)."""
        return (self.call("GET", f"/internal/thesis/social/{coin_id}", params={"days": days}) or {}).get("readings") or []

    # --- theses ---

    def versions(self, mint: str) -> list[dict[str, Any]]:
        return (self.call("GET", f"/internal/thesis/theses/{mint}") or {}).get("versions") or []

    def active(self, mint: str = "") -> list[dict[str, Any]]:
        return (self.call("GET", "/internal/thesis/active", params={"mint": mint} if mint else None) or {}).get("theses") or []

    def save_thesis(self, body: dict[str, Any]) -> dict[str, Any]:
        return self.call("POST", "/internal/thesis/theses", body, timeout=60) or {}

    def post_checks(self, thesis_id: int, checks: list[dict[str, Any]]) -> dict[str, Any]:
        return self.call("POST", f"/internal/thesis/theses/{thesis_id}/checks", {"checks": checks}) or {}

    def save_review(self, job_id: int | None, review: dict[str, Any]) -> dict[str, Any]:
        return self.call("POST", "/internal/thesis/reviews", {"job_id": job_id, "review": review}) or {}

    # --- costs and the job ---

    def post_cost(self, *, note_id: int | None, role: str, model: str, tokens_in: int, tokens_out: int, usd: float) -> Any:
        """A cost row counts against the notes' own daily AI limit."""
        return self.call("POST", "/internal/notes/costs", {"note_id": note_id, "role": role, "model": model,
                                                           "tokens_in": tokens_in, "tokens_out": tokens_out,
                                                           "usd": round(usd, 8)})

    def finish(self, job_id: int, status: str, result: Any = None, error: str = "", wait_seconds: int = 0) -> Any:
        return self.call("POST", f"/internal/thesis/jobs/{job_id}/finish",
                         {"status": status, "result": result, "error": error[:500], "wait_seconds": wait_seconds})
