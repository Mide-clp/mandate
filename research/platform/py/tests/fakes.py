"""A fake app for the platform tests: the smallest Host the gateway runs on."""
from __future__ import annotations

import json
from types import SimpleNamespace
from typing import Any

from research_platform.host import Host


class ProviderOff(Exception):
    pass


def live(off: tuple[str, ...] = ()) -> SimpleNamespace:
    def guard(provider: str) -> None:
        if provider in off:
            raise ProviderOff(f"{provider} turned off")
    return SimpleNamespace(guard=guard, ProviderOff=ProviderOff, stop_reason=lambda p: None,
                           all_off=lambda: False, NO_AI="no AI", CURRENT=None)


def settings() -> SimpleNamespace:
    return SimpleNamespace(anthropic_api_key="a-test", anthropic_workspace_id=None, deepseek_api_key="d-test",
                           gemini_api_key="g-test", allowed_domains=[])


def host(**over: Any) -> Host:
    written: list = []
    base = dict(settings=settings(), live=live(), ledger_writer=lambda conn, run_id, row: written.append((run_id, row)))
    base.update(over)
    h = Host(name="test app", **base)
    h.written = written  # type: ignore[attr-defined]
    return h


class Response:
    def __init__(self, status: int, body: dict[str, Any]):
        self.status_code, self._body = status, body
        self.text = json.dumps(body)

    def json(self) -> dict[str, Any]:
        return self._body


def anthropic_reply(text: str) -> Response:
    return Response(200, {"id": "msg_1", "content": [{"type": "text", "text": text}],
                          "usage": {"input_tokens": 10, "output_tokens": 5}})


def gemini_reply(text: str) -> Response:
    return Response(200, {"responseId": "r1", "candidates": [{"content": {"parts": [{"text": text}]}}],
                          "usageMetadata": {"promptTokenCount": 10, "candidatesTokenCount": 5}})


def deepseek_reply(text: str) -> Response:
    return Response(200, {"id": "c1", "choices": [{"message": {"content": text}, "finish_reason": "stop"}],
                          "usage": {"prompt_tokens": 10, "completion_tokens": 5}})
