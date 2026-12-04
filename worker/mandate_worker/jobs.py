"""Which AI does each job, and its caps (FEATURES F28).

The policy keeps the harness's shape, `{job: [{provider, model, tier}]}`
plus a `caps` block, so another provider can be added later by adding a
row (and its key). Today the rows are Gemini's: the worker runs every role
on harness_platform's native tool loop, which serves Google (and DeepSeek)
through their OpenAI-compatible endpoints.

A claimed item may carry the model policy it started with
(`model_policy`), so a running investigation keeps its models after a
change. Both forms are read:

- the core's: {"jobs": [{"job", "models": [...], "max_turns", "wall_seconds", "budget_usd"}]}
  where a model is a name ("gemini-3.8-flash") or {provider, model, tier};
- the file's: {"<job>": [{provider, model, tier}], "caps": {"<job>": {...}}}.
"""
from __future__ import annotations

from dataclasses import dataclass
from pathlib import Path
from typing import Any

import yaml
from harness_platform import models as platform_models
from harness_platform.loops import native
from harness_platform.models import Choice

from .config import SETTINGS, Settings

JOBS = ("market", "token", "challenger", "memo", "reviewer", "drafter", "case", "analyst", "note_doubter")
# Providers the native loop has an endpoint for.
RUNNABLE = frozenset(native.ENDPOINTS)

DEFAULT_CAPS: dict[str, dict[str, float]] = {
    "market": {"max_turns": 12, "wall_seconds": 300, "budget_usd": 0.10},
    "token": {"max_turns": 12, "wall_seconds": 300, "budget_usd": 0.10},
    "challenger": {"max_turns": 8, "wall_seconds": 300, "budget_usd": 0.30},
    "memo": {"max_turns": 6, "wall_seconds": 240, "budget_usd": 0.30},
    "reviewer": {"max_turns": 6, "wall_seconds": 240, "budget_usd": 0.10},
    "drafter": {"max_turns": 1, "wall_seconds": 180, "budget_usd": 0.20},
    "case": {"max_turns": 1, "wall_seconds": 180, "budget_usd": 0.10},
    "analyst": {"max_turns": 1, "wall_seconds": 180, "budget_usd": 0.10},
    "note_doubter": {"max_turns": 1, "wall_seconds": 180, "budget_usd": 0.05},
}


def provider_of(model: str) -> str:
    m = model.lower()
    if m.startswith("gemini"):
        return "google"
    if m.startswith("deepseek"):
        return "deepseek"
    if m.startswith("claude"):
        return "anthropic"
    return "unknown"


@dataclass(frozen=True)
class Job:
    job: str
    models: tuple[Choice, ...]
    max_turns: int
    wall_seconds: int
    budget_usd: float

    def usable(self, settings: Settings | None = None) -> list[Choice]:
        """The rows the worker can run now, in order: the platform's walker
        (models.resolve) over the list, keeping providers with a key and a
        native endpoint."""
        s = settings or SETTINGS
        rest = list(self.models)
        out: list[Choice] = []
        while rest:
            c, _ = platform_models.resolve(self.job, {self.job: rest}, share_left=1.0, usable=lambda p: True,
                                           has_key=s.has_key, only=RUNNABLE)
            if c is None:
                break
            out.append(c)
            rest = rest[rest.index(c) + 1:]
        return out


def _caps(job: str, given: dict[str, Any] | None) -> dict[str, float]:
    base = dict(DEFAULT_CAPS.get(job, DEFAULT_CAPS["memo"]))
    for k in ("max_turns", "wall_seconds", "budget_usd"):
        v = (given or {}).get(k)
        if isinstance(v, (int, float)) and not isinstance(v, bool) and v > 0:
            base[k] = v
    return base


def _choices(rows: Any) -> tuple[Choice, ...]:
    out: list[Choice] = []
    for r in rows or []:
        if isinstance(r, str):
            c = Choice(provider_of(r), r, "standard")
        elif isinstance(r, Choice):
            c = r
        elif isinstance(r, dict) and r.get("model"):
            c = Choice(str(r.get("provider") or provider_of(str(r["model"]))), str(r["model"]),
                       str(r.get("tier", "standard")), off=bool(r.get("off")))
        else:
            continue
        if c not in out:
            out.append(c)
    return tuple(out)


def read_file(path: Path | None = None) -> dict[str, Any]:
    p = Path(path or SETTINGS.model_policy_file)
    try:
        return yaml.safe_load(p.read_text()) or {}
    except OSError:
        return {}


def _job(job: str, models: tuple[Choice, ...], caps: dict[str, Any] | None) -> Job:
    c = _caps(job, caps)
    return Job(job, models, int(c["max_turns"]), int(c["wall_seconds"]), float(c["budget_usd"]))


def parse(body: dict[str, Any] | None) -> dict[str, Job]:
    """Every job the body names, in either form (a bare list of jobs is
    the core's active policy as stored)."""
    if isinstance(body, list):
        body = {"jobs": body}
    if not isinstance(body, dict):
        body = {}
    out: dict[str, Job] = {}
    if isinstance(body.get("jobs"), list):
        for j in body["jobs"]:
            if isinstance(j, dict) and j.get("job"):
                out[str(j["job"])] = _job(str(j["job"]), _choices(j.get("models")), j)
        return out
    caps = body.get("caps") if isinstance(body.get("caps"), dict) else {}
    for job, entry in body.items():
        if job == "caps":
            continue
        if isinstance(entry, list):
            out[job] = _job(job, _choices(entry), caps.get(job))
        elif isinstance(entry, dict):
            out[job] = _job(job, _choices(entry.get("models")), entry)
    return out


def resolve(run_policy: dict[str, Any] | None, file_body: dict[str, Any] | None = None) -> dict[str, Job]:
    """The item's own policy first, job by job, then the file's, then the defaults."""
    from_run = parse(run_policy)
    from_file = parse(file_body if file_body is not None else read_file())
    out: dict[str, Job] = {}
    for job in JOBS:
        j = from_run.get(job)
        if j is None or not j.models:
            j = from_file.get(job) or j
        out[job] = j if j is not None else _job(job, (), None)
    return out
