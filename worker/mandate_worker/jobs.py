"""Which AI does each job, and its caps (FEATURES F28).

A claimed investigation carries the model policy version it started with
(`run.model_policy`), so a running investigation keeps its models after a
change in Settings. With none, the worker reads config/models.yaml. Both
forms are read:

- the core's: {"jobs": [{"job", "models": [...], "max_turns", "wall_seconds", "budget_usd"}]}
  or {"<job>": {"models": [...], ...}};
- the file's: {"<job>": [{provider, model, tier}], "caps": {"<job>": {...}}},
  whose rows harness_platform.models.load_policy reads.
"""
from __future__ import annotations

from dataclasses import dataclass
from pathlib import Path
from typing import Any

import yaml
from harness_platform import models as platform_models

from .config import SETTINGS

JOBS = ("market", "token", "challenger", "memo", "ask")

# Used only when neither the run nor the file names caps for a job.
DEFAULT_CAPS: dict[str, dict[str, float]] = {
    "market": {"max_turns": 12, "wall_seconds": 300, "budget_usd": 0.15},
    "token": {"max_turns": 12, "wall_seconds": 300, "budget_usd": 0.15},
    "challenger": {"max_turns": 8, "wall_seconds": 300, "budget_usd": 0.30},
    "memo": {"max_turns": 6, "wall_seconds": 240, "budget_usd": 0.30},
    "ask": {"max_turns": 1, "wall_seconds": 120, "budget_usd": 0.05},
}


@dataclass(frozen=True)
class Job:
    job: str
    models: tuple[str, ...]
    max_turns: int
    wall_seconds: int
    budget_usd: float


def _caps(job: str, given: dict[str, Any] | None) -> dict[str, float]:
    base = dict(DEFAULT_CAPS.get(job, DEFAULT_CAPS["memo"]))
    for k in ("max_turns", "wall_seconds", "budget_usd"):
        v = (given or {}).get(k)
        if isinstance(v, (int, float)) and not isinstance(v, bool) and v > 0:
            base[k] = v
    return base


def _model_names(rows: Any) -> tuple[str, ...]:
    out: list[str] = []
    for r in rows or []:
        if isinstance(r, str):
            name = r
        elif isinstance(r, dict) and not r.get("off") and str(r.get("provider", "anthropic")) == "anthropic":
            name = str(r.get("model") or "")
        else:
            continue
        if name and name not in out:
            out.append(name)
    return tuple(out)


def read_file(path: Path | None = None) -> dict[str, Any]:
    p = Path(path or SETTINGS.model_policy_file)
    try:
        return yaml.safe_load(p.read_text()) or {}
    except OSError:
        return {}


def parse(body: dict[str, Any] | None) -> dict[str, Job]:
    """Every job the body names, in either form."""
    body = body or {}
    out: dict[str, Job] = {}
    if isinstance(body.get("jobs"), list):
        for j in body["jobs"]:
            if isinstance(j, dict) and j.get("job"):
                c = _caps(str(j["job"]), j)
                out[str(j["job"])] = Job(str(j["job"]), _model_names(j.get("models")), int(c["max_turns"]),
                                         int(c["wall_seconds"]), float(c["budget_usd"]))
        return out
    caps = body.get("caps") if isinstance(body.get("caps"), dict) else {}
    file_rows = platform_models.load_policy(override={k: v for k, v in body.items() if isinstance(v, list)}) \
        if any(isinstance(v, list) for v in body.values()) else {}
    for job in set(file_rows) | {k for k, v in body.items() if isinstance(v, dict) and k != "caps"}:
        entry = body.get(job)
        if isinstance(entry, dict):
            names = _model_names(entry.get("models"))
            c = _caps(job, entry)
        else:
            names = tuple(ch.model for ch in file_rows.get(job, []) if ch.provider == "anthropic" and not ch.off)
            c = _caps(job, caps.get(job))
        out[job] = Job(job, names, int(c["max_turns"]), int(c["wall_seconds"]), float(c["budget_usd"]))
    return out


def resolve(run_policy: dict[str, Any] | None, file_body: dict[str, Any] | None = None) -> dict[str, Job]:
    """The run's own policy first, job by job, then the file's, then the defaults."""
    from_run = parse(run_policy)
    from_file = parse(file_body if file_body is not None else read_file())
    out: dict[str, Job] = {}
    for job in JOBS:
        j = from_run.get(job)
        if j is None or not j.models:
            j = from_file.get(job) or j
        if j is None:
            c = _caps(job, None)
            j = Job(job, (), int(c["max_turns"]), int(c["wall_seconds"]), float(c["budget_usd"]))
        out[job] = j
    return out
