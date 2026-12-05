"""The model caller a thesis job binds for its duration.

Every model call in the fact pack, the thesis engine, the monitor and the
book review asks this object for a completion by task class (compile,
extract, classify). It resolves the user's model policy with choose(), so
the provider order, cooldowns, mounted keys and the budget tier apply, makes
one oneshot.complete call, keeps every response's ledger row for
db.finish_run, and on a provider outage marks the provider unavailable and
retries once on the next entry of the user's list.
"""
from __future__ import annotations

import json
from typing import Any

from .. import db, live
from ..config import SETTINGS
from ..models import ProviderUnavailable, choose, is_provider_outage, load_policy, next_cheaper, policy_from_db_value
from ..oneshot import OneShotError, complete

LEDGER_KIND = "other"  # the ledger's kind check has no thesis value; thesis work books as other


class Caller:
    def __init__(self, conn, *, policy: dict | None = None, share_left: float | None = None):
        self.conn = conn
        live_policy, self._live_kw = live.resolution(conn)
        self.policy = policy if policy is not None else live_policy
        if share_left is None:
            share_left = self._live_kw["share_left"]
        self.share_left = share_left
        self.rows: list = []
        self.calls: list[dict[str, Any]] = []

    def _kw(self) -> dict[str, Any]:
        return {**self._live_kw, "share_left": self.share_left}

    def choice(self, task: str):
        return choose(task, self.policy, **self._kw())

    def json(self, task: str, system: str, user: str, *, max_tokens: int = 1200,
             thinking: bool = False, label: str = "") -> dict[str, Any]:
        choice = self.choice(task)
        for attempt in range(2):
            try:
                obj, rows = complete(choice, system, user, max_tokens=max_tokens, thinking=thinking, kind=LEDGER_KIND,
                                     role=task)  # the call limit is the task's (calls.py)
                self.rows.extend(rows)
                self.calls.append({"task": task, "provider": choice.provider, "model": choice.model, "label": label})
                db.mark_provider_available(self.conn, choice.provider)
                return obj
            except (OneShotError, json.JSONDecodeError) as exc:
                self.rows.extend(getattr(exc, "rows", []) or [])
                err = f"{type(exc).__name__}: {exc}"
                if attempt == 0 and is_provider_outage(err):
                    db.cool_provider(self.conn, choice.provider, err)
                    nxt = next_cheaper(task, self.policy, choice, **self._kw())
                    if nxt is not None:
                        choice = nxt
                        continue
                raise

    def text(self, task: str, system: str, user: str, *, max_tokens: int = 8000, label: str = "") -> str:
        """Free prose through the JSON only single shot: the answer comes back
        wrapped as {"text": ...}."""
        obj = self.json(task, system, user + '\n\nReturn your complete answer as a JSON object {"text": "<the full answer>"}.',
                        max_tokens=max_tokens, label=label)
        return str(obj.get("text") or "")

    def models(self, task: str) -> str | None:
        try:
            c = self.choice(task)
            return f"{c.provider}/{c.model}"
        except ProviderUnavailable:
            return None


class FakeCaller:
    """For tests: canned answers keyed by task, no network, no ledger."""

    def __init__(self, answers: dict[str, Any]):
        self.answers = answers
        self.rows: list = []
        self.calls: list[dict[str, Any]] = []

    def json(self, task: str, system: str, user: str, *, max_tokens: int = 1200, thinking: bool = False, label: str = ""):
        self.calls.append({"task": task, "label": label, "user": user})
        a = self.answers.get(task)
        return a(user) if callable(a) else dict(a or {})

    def text(self, task: str, system: str, user: str, *, max_tokens: int = 8000, label: str = "") -> str:
        return str(self.json(task, system, user, label=label).get("text") or "")

    def models(self, task: str) -> str | None:
        return f"fake/{task}"
