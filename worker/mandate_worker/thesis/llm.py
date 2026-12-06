"""The model caller a thesis job binds for its duration. Every model call in
the thesis engine and the monitor's soft judge asks this object for a
completion by task class (research, compile, classify, rank).

The task resolves to one of Mandate's jobs in the model
policy (jobs.resolve: the claimed job's policy, then config/models.yaml),
so the provider order and keys are Mandate's; each call is the platform's
single shot (longtail_worker.oneshot.complete); every response's cost row
is posted to the core at once, on the notes' own daily AI limit, and no
call starts once that limit is spent. On a provider outage the next model
of the job's list is tried.
"""
from __future__ import annotations

import json
import time
from typing import Any

from longtail_worker import models as platform_models
from longtail_worker.oneshot import OneShotError, complete

from .. import jobs
from ..runner import row_usd, tokens_of

# Which of Mandate's jobs runs each task class.
TASK_JOB = {
    "research": "analyst",
    "compile": "analyst",
    "grounded_search": "analyst",
    "classify": "note_doubter",
    "rank": "analyst",
}

# A model that refused a call (an outage, "high demand", a closed model) is
# left alone for this long: the next call goes to the next model of the list
# at once instead of asking it again.
REFUSED_SECONDS = 900.0
_refused: dict[str, float] = {}

# USD per million tokens (in, out), for the reserve taken before a call. The
# dearest row stands in for a model not listed, so a reserve is never short.
RESERVE_RATES = {"gemini-3.8-flash": (0.75, 3.75), "gemini-3.5-flash": (1.50, 9.00), "gemini-3.1-flash-lite": (0.25, 1.50)}


def reserve_usd(model: str, prompt_chars: int, max_tokens: int) -> float:
    """The most one call can cost: its whole prompt read and every output
    token it may write, at the model's rate."""
    rin, rout = RESERVE_RATES.get(model, max(RESERVE_RATES.values()))
    return (prompt_chars / 3.0 * rin + max_tokens * rout) / 1_000_000


def refusing(model: str, now: float | None = None) -> bool:
    until = _refused.get(model)
    return until is not None and until > (time.time() if now is None else now)


class NoModel(RuntimeError):
    """No model in the job's list can run now (no key for its provider)."""


class LimitSpent(RuntimeError):
    """The notes' daily AI limit is spent."""


class Caller:
    def __init__(self, core: Any, *, policy: Any = None, note_id: int | None = None, budget_left: float | None = None,
                 settings: Any = None, host: Any = None, file_policy: dict | None = None, complete_fn=None):
        self.core = core
        self.jobs = jobs.resolve(policy, file_policy)
        self.note_id = note_id
        self.budget_left = budget_left
        self.settings = settings
        self.host = host
        self.rows: list = []
        self.calls: list[dict[str, Any]] = []
        self.cost_usd = 0.0
        self._complete = complete_fn or complete

    def job_for(self, task: str) -> jobs.Job:
        return self.jobs[TASK_JOB.get(task, "analyst")]

    def _post(self, rows: list, task: str, model: str) -> None:
        for row in rows:
            usd = row_usd(row)
            self.cost_usd += usd
            if self.budget_left is not None:
                self.budget_left -= usd
            tin, tout = tokens_of(row)
            try:
                self.core.post_cost(note_id=self.note_id, role=f"thesis_{task}", model=row.model or model,
                                    tokens_in=tin, tokens_out=tout, usd=usd)
            except Exception as exc:
                print(f"thesis: a cost row was not recorded: {type(exc).__name__}: {exc}", flush=True)

    def json(self, task: str, system: str, user: str, *, max_tokens: int = 1200,
             thinking: bool = False, label: str = "") -> dict[str, Any]:
        if self.budget_left is not None and self.budget_left <= 0:
            raise LimitSpent("the notes' daily AI limit is spent")
        job = self.job_for(task)
        choices = [c for c in job.usable(self.settings) if not refusing(c.model)]
        if not choices:
            raise NoModel(f"no model in the {job.job} list can run now")
        last: Exception | None = None
        for i, choice in enumerate(choices):
            # The reserve: the call is made only if its dearest outcome fits
            # what is left, so the limit is never passed, and what it really
            # cost is taken off when it returns.
            need = reserve_usd(choice.model, len(system) + len(user), max_tokens)
            if self.budget_left is not None and need > self.budget_left:
                raise LimitSpent("the notes' daily AI limit has no room for this call")
            try:
                obj, rows = self._complete(choice, system, user, max_tokens=max_tokens, thinking=thinking,
                                           kind="other", role=task, host=self.host)
            except (OneShotError, json.JSONDecodeError) as exc:
                rows = getattr(exc, "rows", []) or []
                self.rows.extend(rows)
                self._post(rows, task, choice.model)
                last = exc
                if platform_models.is_provider_outage(f"{type(exc).__name__}: {exc}"):
                    _refused[choice.model] = time.time() + REFUSED_SECONDS
                    if i + 1 < len(choices):
                        continue
                raise
            self.rows.extend(rows)
            self._post(rows, task, choice.model)
            self.calls.append({"task": task, "provider": choice.provider, "model": choice.model, "label": label})
            return obj
        raise last or NoModel("no model answered")

    def text(self, task: str, system: str, user: str, *, max_tokens: int = 8000, label: str = "") -> str:
        """Free prose through the JSON only single shot: the answer comes back
        wrapped as {"text": ...}."""
        obj = self.json(task, system, user + '\n\nReturn your complete answer as a JSON object {"text": "<the full answer>"}.',
                        max_tokens=max_tokens, label=label)
        return str(obj.get("text") or "")

    def models(self, task: str) -> str | None:
        choices = self.job_for(task).usable(self.settings)
        return f"{choices[0].provider}/{choices[0].model}" if choices else None


class FakeCaller:
    """For tests: canned answers keyed by task, no network, no cost rows."""

    def __init__(self, answers: dict[str, Any]):
        self.answers = answers
        self.rows: list = []
        self.calls: list[dict[str, Any]] = []
        self.cost_usd = 0.0

    def json(self, task: str, system: str, user: str, *, max_tokens: int = 1200, thinking: bool = False, label: str = ""):
        self.calls.append({"task": task, "label": label, "user": user})
        a = self.answers.get(task)
        return a(user) if callable(a) else dict(a or {})

    def text(self, task: str, system: str, user: str, *, max_tokens: int = 8000, label: str = "") -> str:
        return str(self.json(task, system, user, label=label).get("text") or "")

    def models(self, task: str) -> str | None:
        return f"fake/{task}"
