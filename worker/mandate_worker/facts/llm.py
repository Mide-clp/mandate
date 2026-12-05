"""Carried from crypto-research-harness worker/worker/facts/llm.py.
The one door every model call in facts and thesis goes through.

A job binds a `Caller` (worker.thesis.llm) for its duration; the ported
legacy code asks for a completion by task class and never names a provider,
so the user's model policy order applies and every response's ledger row
lands on the caller for db.finish_run. With nothing bound (unit tests, a
fact pack built outside a job) a model backed metric reports itself
unavailable instead of calling anything.
"""
from __future__ import annotations

import contextvars
from typing import Any, Optional, Protocol


class ModelCaller(Protocol):
    def json(self, task: str, system: str, user: str, *, max_tokens: int = 1200,
             thinking: bool = False, label: str = "") -> dict[str, Any]: ...


_CURRENT: contextvars.ContextVar[Optional[ModelCaller]] = contextvars.ContextVar("facts_llm", default=None)


def bind(caller: Optional[ModelCaller]):
    return _CURRENT.set(caller)


def unbind(token) -> None:
    _CURRENT.reset(token)


def current() -> Optional[ModelCaller]:
    return _CURRENT.get()


class NoCaller(RuntimeError):
    pass


def complete_json(task: str, system: str, user: str, *, max_tokens: int = 1200,
                  thinking: bool = False, label: str = "") -> dict[str, Any]:
    caller = current()
    if caller is None:
        raise NoCaller("no model caller bound; model backed facts run only inside a worker job")
    return caller.json(task, system, user, max_tokens=max_tokens, thinking=thinking, label=label)
