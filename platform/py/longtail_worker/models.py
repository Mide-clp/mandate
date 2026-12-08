"""Model policy: the ordered preferences of the user for each task, resolved
at run time against availability, budget, mounted keys and the runners that
exist.

The policy comes from config/models.yaml, or from the settings row
`model_policy` in Postgres when it exists. Thus it can change live through
the core API without a rebuild. WORKER_MODEL still pins the agent model.
"""
from __future__ import annotations

import json
import os
from collections.abc import Callable
from dataclasses import dataclass
from pathlib import Path
from typing import Any

import yaml


class ProviderUnavailable(Exception):
    """No usable entry for this task now. The job must wait."""


# Error text that shows that the provider, not the task, is the problem. There
# are three classes, each with a different cooldown:
#   billing  out of credit, a spend or plan quota. Nothing changes until the
#            operator adds credit. Thus a long cooldown, which the operator
#            (the switch, Use it now) or a newer balance check releases
#   rate     too many requests: a short cooldown
#   outage   overloaded or down: a short cooldown
BILLING_PATTERNS = ("insufficient", "credit", "billing", "quota", "402", "payment required")
RATE_PATTERNS = ("rate_limit", "rate limit", "ratelimit", "429", "too many requests")
# "did not answer in" and "dropped the connection" are the words of
# calls.CallTimeout. A call with no answer is a problem of the service, not of the task.
TRANSIENT_PATTERNS = ("overloaded", "529", "503", "service unavailable", "capacity", "did not answer in",
                      "dropped the connection")
# A quota counted for each minute is a rate limit, not a bill.
PER_MINUTE_PATTERNS = ("per minute", "perminute", "per_minute", "requests per", "retry in", "retrydelay")
OUTAGE_PATTERNS = BILLING_PATTERNS + RATE_PATTERNS + TRANSIENT_PATTERNS

# Cooldown minutes for each class. A billing cooldown is long on purpose. It
# ends early when the operator acts or a balance check shows credit.
COOLDOWN_MINUTES = {"rate": 15, "outage": 15, "billing": 24 * 60}


def outage_class(text: str | None) -> str | None:
    """billing, rate or outage for an error that is a problem of the provider.
    None for an error that is a problem of the task."""
    t = (text or "").lower()
    if any(p in t for p in BILLING_PATTERNS):
        if any(p in t for p in PER_MINUTE_PATTERNS) and "credit" not in t and "insufficient" not in t:
            return "rate"
        return "billing"
    if any(p in t for p in RATE_PATTERNS):
        return "rate"
    if any(p in t for p in TRANSIENT_PATTERNS):
        return "outage"
    return None


def is_provider_outage(text: str | None) -> bool:
    return outage_class(text) is not None


# The task classes of a trading desk: the single shot of the head trader, the
# tool loop of the entry and position specialists, and the lookup. Their
# automatic fallback is off (fallback.turn_off_auto_fallback, at the start of
# the desk worker). The list of the operator in models.yaml orders them.
DESK_TASKS = ("meme_supervisor", "meme_specialist", "meme_lookup")

# The providers that have a runner for each task.
RUNNERS: dict[str, set[str]] = {
    "agent_research": {"anthropic", "deepseek", "google"},
    "contrarian": {"anthropic", "deepseek", "google"},
    "classify": {"anthropic", "google", "deepseek"},
    "extract": {"anthropic", "google", "deepseek"},
    "compile": {"anthropic", "google", "deepseek"},
    "grounded_search": {"google"},
    "meme_supervisor": {"anthropic", "deepseek", "google"},
    "meme_specialist": {"anthropic", "deepseek", "google"},
    "meme_lookup": {"anthropic", "deepseek", "google"},
}

TIER_MIN_SHARE = {"deep": 0.5, "standard": 0.2, "cheap": 0.0}

# The skip reason of a row that the operator turned off for one step.
ROW_OFF = "turned off for this step by you"


@dataclass(frozen=True)
class Choice:
    provider: str
    model: str
    tier: str
    # Added by the automatic fallback (worker/fallback.py), not a row of the operator.
    auto: bool = False
    # A row that the operator turned off for this step. It is never used, and
    # its service is also removed from the automatic fallback of the step.
    off: bool = False


@dataclass(frozen=True)
class Skipped:
    choice: Choice
    reason: str


def load_policy(path: str | None = None, override: dict[str, Any] | None = None) -> dict[str, list[Choice]]:
    """The policy as ordered Choice lists for each task. A database override,
    when given, replaces the full file."""
    raw: dict[str, Any]
    if override:
        raw = override
    else:
        p = Path(path or os.environ.get("WORKER_MODEL_POLICY_FILE", "/app/config/models.yaml"))
        raw = yaml.safe_load(p.read_text()) or {}
    policy: dict[str, list[Choice]] = {}
    for task, entries in raw.items():
        if not isinstance(entries, list):
            continue
        policy[task] = [Choice(str(e["provider"]), str(e["model"]), str(e.get("tier", "standard")), off=bool(e.get("off")))
                        for e in entries]
    return policy


def resolve(task: str, policy: dict[str, list[Choice]], *, share_left: float,
            usable: Callable[[str], bool], has_key: Callable[[str], bool],
            skip: Callable[[str], str | None] | None = None,
            tier_share: dict[str, float] | None = None,
            auto: Callable[[str], list[Choice]] | None = None,
            only: frozenset[str] | set[str] | None = None,
            notify: Callable[..., None] | None = None) -> tuple[Choice | None, list[Skipped]]:
    """Walks the list of the user in order, then the automatic fallback rows
    (`auto`, worker/fallback.py). Returns the first usable entry, and why each
    earlier entry was skipped.

    `skip` gives the database reasons (turned off by you, over its own cap, at
    its maximum sessions at once). They are checked first, so a service that
    is off is never probed. `only` limits the walk to some services (a runner
    that exists only for them). `notify` is the argument of choose. It is not
    used here, so the keyword arguments of live.resolution fit both."""
    skipped: list[Skipped] = []
    gates = tier_share if tier_share is not None else TIER_MIN_SHARE
    for c in [*policy.get(task, []), *(auto(task) if auto else [])]:
        if c.off:
            skipped.append(Skipped(c, ROW_OFF))
            continue
        if (only is not None and c.provider not in only) or (task in RUNNERS and c.provider not in RUNNERS[task]):
            skipped.append(Skipped(c, "no runner yet"))
            continue
        why = skip(c.provider) if skip else None
        if why:
            skipped.append(Skipped(c, why))
            continue
        if not has_key(c.provider):
            skipped.append(Skipped(c, "no key mounted"))
            continue
        if not usable(c.provider):
            skipped.append(Skipped(c, "provider in cooldown"))
            continue
        if share_left < gates.get(c.tier, 0.0):
            skipped.append(Skipped(c, f"tier {c.tier} needs more budget left"))
            continue
        return c, skipped
    return None, skipped


def choose(task: str, policy: dict[str, list[Choice]], *, share_left: float,
           usable: Callable[[str], bool], has_key: Callable[[str], bool],
           skip: Callable[[str], str | None] | None = None, tier_share: dict[str, float] | None = None,
           auto: Callable[[str], list[Choice]] | None = None, only: frozenset[str] | set[str] | None = None,
           notify: Callable[[str, Choice, list[Skipped]], None] | None = None) -> Choice:
    """The entry where a step runs now, or ProviderUnavailable with each
    reason. `notify(task, choice, skipped)` gets the answer (the tape line
    when a stage moves to another service because of a cap)."""
    override = os.environ.get("WORKER_MODEL")
    if task == "agent_research" and override and not (skip and skip("anthropic")) and (only is None or "anthropic" in only):
        return Choice("anthropic", override, "override")
    choice, skipped = resolve(task, policy, share_left=share_left, usable=usable, has_key=has_key, skip=skip,
                              tier_share=tier_share, auto=auto, only=only)
    real = [s for s in skipped if s.reason != ROW_OFF]
    if choice is None and real and all(s.reason == "turned off by you" for s in real):
        from .host import current
        live = current().need("live")
        if live.all_off():
            raise ProviderUnavailable(live.NO_AI)
        raise ProviderUnavailable(f"{task}: every AI in its list is turned off by you")
    if choice is None:
        why = "; ".join(f"{s.choice.provider}/{s.choice.model}: {s.reason}" for s in skipped) or "policy has no entries"
        raise ProviderUnavailable(f"{task}: {why}")
    if notify is not None:
        try:
            notify(task, choice, skipped)
        except Exception:
            pass  # A tape line must never stop the job.
    return choice


def next_cheaper(task: str, policy: dict[str, list[Choice]], current: Choice, **kw: Any) -> Choice | None:
    """After an outage on `current`, the next usable entry for the task that
    is not the same provider+model: in the order of the user, then the
    automatic fallback."""
    rest = [c for c in policy.get(task, []) if c != current]
    full = kw.pop("auto", None)
    kw.pop("notify", None)
    auto = (lambda t: [c for c in full(t) if c != current]) if full is not None else None
    choice, _ = resolve(task, {task: rest}, auto=auto, **kw)
    return choice


def policy_from_db_value(value: Any) -> dict[str, Any] | None:
    if value is None:
        return None
    if isinstance(value, str):
        try:
            value = json.loads(value)
        except json.JSONDecodeError:
            return None
    return value if isinstance(value, dict) and value else None
