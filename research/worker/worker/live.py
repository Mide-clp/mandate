"""Live settings: what the operator set in the console, read from the
database at the start of every job (migration 0016). Environment variables
are only first-start defaults: a missing row is filled once from this
process's environment, and after that the database wins.

Two things here guard money:

- `load(conn)` refreshes the budgets, per session limits, tier gates,
  allowed websites, research team, each AI service's switch and caps, and
  the model policy with its version, and copies the limits onto SETTINGS so
  every existing reader sees them.
- `guard(provider)` is called immediately before every request to an AI
  service. A service the operator turned off raises ProviderOff and nothing
  is sent: no session, no retry after a cooldown, no web search tool call.
"""
from __future__ import annotations

import json
import os
import threading
import time
from dataclasses import dataclass, field
from typing import Any

from .config import SETTINGS
from .models import ProviderUnavailable

PROVIDERS = ("anthropic", "deepseek", "google")

# The values the core's registry uses when a row is missing (core/internal/knobs).
KNOB_DEFAULTS: dict[str, Any] = {
    "research_max_turns": 60,
    "research_wall_seconds": 1200,
    "research_allowed_domains": ["*"],
    "research_roles": ["project", "social", "narrative", "onchain"],
    "research_team": {},
    "budget_day": "utc",
    "time_zone": "UTC",
    "running_jobs_when_stopped": "abort",
    # Spend guards for one research session (the native tool loop): most
    # page fetches (fetch and search) in the session and in one turn, and
    # the characters of a fetched page the model is shown.
    "research_fetch_cap_session": 15,
    "research_fetch_cap_turn": 3,
    "research_fetch_chars": 6000,
    # A researcher that has recorded no evidence after this many turns
    # stops and reports "no usable data" with what it tried.
    "research_no_data_turns": 4,
    # Sign-off before deep research (migration 0032): a find the Scout rates
    # 2 or more waits for the operator instead of queueing its deep dive.
    "deep_dive_signoff": True,
    # Move to another AI service when one reaches its cap (13 Oct 2026,
    # worker/fallback.py): the automatic fallback after each step's own list.
    "ai_fallback": True,
}

# The per session budget a new install starts with (budgets.per_session_usd
# when nothing has filled it). An existing install keeps its row: this is a
# proposal to the operator there, never a silent change.
DEFAULT_RUN_BUDGET_USD = "0.50"

# Knobs this process seeds from its environment on first start.
KNOB_ENV = {
    "research_max_turns": ("MANDATE_RESEARCH_RUN_MAX_TURNS", int),
    "research_wall_seconds": ("MANDATE_RESEARCH_RUN_WALL_SECONDS", int),
    "research_allowed_domains": ("MANDATE_RESEARCH_ALLOWED_DOMAINS", lambda v: [d.strip() for d in v.split(",") if d.strip()] or ["*"]),
}

# What every waiting AI job says when the operator turned every service off
# (the same sentence as core/internal/settings.NoAI).
NO_AI = "No AI service is on: AI jobs wait in the queue and nothing is spent until you turn one back on."

# How old the cached switch may be before guard() asks the database again.
GUARD_TTL_SECONDS = 5.0


class ProviderOff(ProviderUnavailable):
    """The operator turned this AI service off: nothing may be sent to it."""

    def __init__(self, provider: str):
        super().__init__(f"{provider}: turned off by you")
        self.provider = provider


@dataclass
class ProviderLive:
    enabled: bool = True
    daily_cap_usd: float | None = None
    monthly_cap_usd: float | None = None
    max_concurrent: int | None = None
    spent_today: float = 0.0
    spent_month: float = 0.0

    def over_cap(self) -> bool:
        return ((self.daily_cap_usd is not None and self.spent_today >= self.daily_cap_usd)
                or (self.monthly_cap_usd is not None and self.spent_month >= self.monthly_cap_usd))


@dataclass
class Live:
    daily_budget_usd: float = 20.0
    monthly_budget_usd: float | None = None
    run_budget_usd: float = 0.5
    bundle_budget_usd: float = 6.0
    run_max_turns: int = 60
    run_wall_seconds: int = 1200
    allowed_domains: list[str] = field(default_factory=lambda: ["*"])
    tier_min_share: dict[str, float] = field(default_factory=lambda: {"deep": 0.5, "standard": 0.2, "cheap": 0.0})
    at_cap: str = "wait"
    providers: dict[str, ProviderLive] = field(default_factory=dict)
    policy: dict[str, Any] | None = None
    policy_version_id: int | None = None
    research_roles: list[str] = field(default_factory=lambda: list(KNOB_DEFAULTS["research_roles"]))
    research_team: dict[str, dict[str, Any]] = field(default_factory=dict)
    fetch_cap_session: int = 15
    fetch_cap_turn: int = 3
    fetch_chars: int = 6000
    no_data_turns: int = 4
    spent_today: float = 0.0
    spent_month: float = 0.0
    loaded_at: float = 0.0
    # The stage budgets (migration 0033, worker/budgets.py): None until read,
    # or when they could not be read (then only the daily cap applies).
    budget: Any = None
    # The claimed job's share of its own stage's budget left, for the model
    # tier gates; None outside a job or for a kind with no stage budget.
    job_share: float | None = None
    # The claimed job's kind, for the tape line when its stage moves to
    # another AI service; None outside a job.
    job_kind: str | None = None
    # ai_fallback: move to another AI service when the step's own list has
    # none with room (worker/fallback.py).
    fallback: bool = True

    def counted_today(self) -> float:
        """What the daily cap counts: each stage's spend up to its own budget
        (rule 2 of worker/budgets.py), else every ledger row today."""
        return self.budget.counted if self.budget is not None else self.spent_today

    def share_left(self) -> float:
        if self.job_share is not None:
            return self.job_share
        if self.daily_budget_usd <= 0:
            return 0.0
        return (self.daily_budget_usd - self.counted_today()) / self.daily_budget_usd

    def over_budget(self) -> str | None:
        """Why Mandate must not start a job now, or None."""
        if self.counted_today() >= self.daily_budget_usd:
            return "daily"
        if self.monthly_budget_usd is not None and self.spent_month >= self.monthly_budget_usd:
            return "monthly"
        return None

    def provider(self, name: str) -> ProviderLive:
        return self.providers.get(name) or ProviderLive()


CURRENT = Live()
_lock = threading.Lock()
_guard_conn = None
_guard_checked: dict[str, float] = {}


def _f(v) -> float | None:
    return float(v) if v is not None else None


def _knob(conn, key: str) -> Any:
    row = conn.execute("select value from settings where key = %s", (key,)).fetchone()
    if row is None or row["value"] is None:
        return KNOB_DEFAULTS.get(key)
    return row["value"]


def signoff_on(conn) -> bool:
    """deep_dive_signoff: on unless the operator turned it off. A malformed
    row reads as on, the cheaper side."""
    return _knob(conn, "deep_dive_signoff") is not False


def _int_knob(conn, key: str, lo: int, hi: int) -> int:
    """A whole number knob, clamped; a malformed row reads as the default."""
    try:
        v = int(_knob(conn, key))
    except (TypeError, ValueError):
        v = int(KNOB_DEFAULTS[key])
    return max(lo, min(hi, v))


def seed_from_env(conn) -> None:
    """First start: fill what only this process knows from its environment."""
    for key, (env, conv) in KNOB_ENV.items():
        raw = os.environ.get(env)
        if raw is None or not raw.strip():
            continue
        try:
            value = conv(raw.strip())
        except (TypeError, ValueError):
            continue
        conn.execute("insert into settings (key, value) values (%s, %s) on conflict (key) do nothing", (key, json.dumps(value)))
    conn.execute("insert into budgets (id) values (1) on conflict (id) do nothing")
    conn.execute(
        """update budgets set daily_usd = coalesce(daily_usd, %s), per_session_usd = coalesce(per_session_usd, %s),
                  per_bundle_usd = coalesce(per_bundle_usd, %s) where id = 1""",
        (float(os.environ.get("MANDATE_RESEARCH_DAILY_BUDGET_USD", "20.00")), float(os.environ.get("MANDATE_RESEARCH_RUN_BUDGET_USD", DEFAULT_RUN_BUDGET_USD)),
         float(os.environ.get("MANDATE_RESEARCH_BUNDLE_BUDGET_USD", "6.00"))))


def _day_where(conn) -> tuple[str, str, str]:
    """The ledger predicates for today and this month, and the zone."""
    if _knob(conn, "budget_day") == "local":
        tz = _knob(conn, "time_zone") or "UTC"
        return ("(called_at at time zone %s)::date = (now() at time zone %s)::date",
                "date_trunc('month', called_at at time zone %s) = date_trunc('month', now() at time zone %s)", tz)
    return ("day_utc = (now() at time zone %s)::date",
            "date_trunc('month', day_utc::timestamp) = date_trunc('month', now() at time zone %s)", "UTC")


def spend(conn) -> tuple[float, float, dict[str, float], dict[str, float]]:
    """Spend today and this month, overall and per service: priced rows plus
    the estimates unpriced rows carry, so an unpriced call is never free."""
    day, month, tz = _day_where(conn)
    today, by_day = 0.0, {}
    for r in conn.execute(f"select provider, coalesce(sum(coalesce(cost_usd, estimated_usd)), 0) as s from cost_ledger where {day} group by provider",
                          (tz,) * day.count("%s")).fetchall():
        by_day[r["provider"]] = float(r["s"])
        today += float(r["s"])
    m, by_month = 0.0, {}
    for r in conn.execute(f"select provider, coalesce(sum(coalesce(cost_usd, estimated_usd)), 0) as s from cost_ledger where {month} group by provider",
                          (tz,) * month.count("%s")).fetchall():
        by_month[r["provider"]] = float(r["s"])
        m += float(r["s"])
    return today, m, by_day, by_month


def load(conn) -> Live:
    """Read every live setting, copy the limits onto SETTINGS and record the
    keys this worker can read (presence only, never the key)."""
    global CURRENT, _guard_conn
    try:
        seed_from_env(conn)
    except Exception:
        pass
    live = Live()
    b = conn.execute("""select daily_usd, monthly_usd, per_session_usd, per_bundle_usd, tier_deep_share, tier_standard_share, at_cap
                        from budgets where id = 1""").fetchone()
    if b:
        live.daily_budget_usd = _f(b["daily_usd"]) or live.daily_budget_usd
        live.monthly_budget_usd = _f(b["monthly_usd"])
        live.run_budget_usd = _f(b["per_session_usd"]) or live.run_budget_usd
        live.bundle_budget_usd = _f(b["per_bundle_usd"]) or live.bundle_budget_usd
        live.tier_min_share = {"deep": float(b["tier_deep_share"]), "standard": float(b["tier_standard_share"]), "cheap": 0.0}
        live.at_cap = b["at_cap"] or "wait"
    live.run_max_turns = int(_knob(conn, "research_max_turns") or 60)
    # a session never outlives its job: capped at the job wall clock
    # (WORKER_WALL_SECONDS), which the core's reaper also respects
    from .deadline import wall_seconds
    live.run_wall_seconds = min(int(_knob(conn, "research_wall_seconds") or 1200), wall_seconds())
    live.allowed_domains = [str(d) for d in (_knob(conn, "research_allowed_domains") or ["*"])]
    live.research_roles = [str(r) for r in (_knob(conn, "research_roles") or KNOB_DEFAULTS["research_roles"])]
    live.fetch_cap_session = _int_knob(conn, "research_fetch_cap_session", 1, 200)
    live.fetch_cap_turn = _int_knob(conn, "research_fetch_cap_turn", 1, 20)
    live.fetch_chars = _int_knob(conn, "research_fetch_chars", 1000, 40000)
    live.no_data_turns = _int_knob(conn, "research_no_data_turns", 1, 60)
    live.fallback = _knob(conn, "ai_fallback") is not False
    team = _knob(conn, "research_team")
    live.research_team = team if isinstance(team, dict) else {}
    live.spent_today, live.spent_month, by_day, by_month = spend(conn)
    try:
        from . import budgets
        live.budget = budgets.load(conn, live)
    except Exception as exc:  # 0033 not applied yet: the daily cap alone
        print(f"stage budgets not read ({type(exc).__name__}: {exc}); the daily cap applies alone", flush=True)
        live.budget = None
    for r in conn.execute("select provider, enabled, daily_cap_usd, monthly_cap_usd, max_concurrent from provider_settings").fetchall():
        live.providers[r["provider"]] = ProviderLive(
            enabled=bool(r["enabled"]), daily_cap_usd=_f(r["daily_cap_usd"]), monthly_cap_usd=_f(r["monthly_cap_usd"]),
            max_concurrent=r["max_concurrent"], spent_today=by_day.get(r["provider"], 0.0), spent_month=by_month.get(r["provider"], 0.0))
    v = conn.execute("select id, policy from model_policy_versions where active").fetchone()
    if v:
        live.policy_version_id = int(v["id"])
        live.policy = policy_object(v["policy"])
    live.loaded_at = time.time()

    SETTINGS.daily_budget_usd = live.daily_budget_usd
    SETTINGS.run_budget_usd = live.run_budget_usd
    SETTINGS.run_max_turns = live.run_max_turns
    SETTINGS.run_wall_seconds = live.run_wall_seconds
    SETTINGS.allowed_domains = [] if live.allowed_domains == ["*"] else live.allowed_domains
    with _lock:
        CURRENT = live
        _guard_conn = conn
        _guard_checked.clear()
        for p in PROVIDERS:
            _guard_checked[p] = live.loaded_at
            _cap_checked[p] = live.loaded_at
    report_keys(conn)
    report_agents(conn)
    return live


def report_agents(conn) -> None:
    """Publish the agent files' own numbers so the console can show each
    researcher's defaults beside the overrides."""
    try:
        from .agents import load_registry
        for s in load_registry(overrides=False).values():
            conn.execute(
                """insert into agent_defaults (name, role, agent_version, runner, task_class, max_turns, budget_share, wall_seconds, updated_at)
                   values (%s, %s, %s, %s, %s, %s, %s, %s, now())
                   on conflict (name) do update set role = excluded.role, agent_version = excluded.agent_version, runner = excluded.runner,
                       task_class = excluded.task_class, max_turns = excluded.max_turns, budget_share = excluded.budget_share,
                       wall_seconds = excluded.wall_seconds, updated_at = now()""",
                (s.name, s.role, s.agent_version, s.runner, s.task_class, s.max_turns, s.budget_share, s.wall_seconds))
    except Exception:
        pass


def policy_object(raw: Any) -> dict[str, Any] | None:
    """The stored array form ([{task, entries}]) as the {task: entries}
    object load_policy reads; the object form passes through."""
    if isinstance(raw, str):
        try:
            raw = json.loads(raw)
        except json.JSONDecodeError:
            return None
    if isinstance(raw, list):
        return {t["task"]: t.get("entries") or [] for t in raw if isinstance(t, dict) and t.get("task")}
    if isinstance(raw, dict) and raw:
        return raw
    return None


def report_keys(conn) -> None:
    from .data import report_data_keys
    report_data_keys(conn)
    for p in PROVIDERS:
        try:
            conn.execute(
                """insert into connection_status (name, present, reported_by, updated_at) values (%s, %s, 'worker', now())
                   on conflict (name) do update set present = excluded.present, reported_by = 'worker', updated_at = now()""",
                (f"key_{p}", SETTINGS.has_key(p)))
        except Exception:
            pass


def all_off() -> bool:
    """Every AI service is turned off (as of this job's settings)."""
    return bool(CURRENT.providers) and not any(p.enabled for p in CURRENT.providers.values())


def enabled(provider: str) -> bool:
    return CURRENT.provider(provider).enabled


def guard(provider: str) -> None:
    """Call right before any request to an AI service. Re-reads the switch
    from the database when the cached answer is older than a few seconds,
    so turning a service off stops the next request, not the next job."""
    global CURRENT
    now = time.time()
    with _lock:
        stale = now - _guard_checked.get(provider, 0.0) > GUARD_TTL_SECONDS
        conn = _guard_conn
    if stale and conn is not None:
        try:
            row = conn.execute("select enabled from provider_settings where provider = %s", (provider,)).fetchone()
            with _lock:
                p = CURRENT.providers.setdefault(provider, ProviderLive())
                p.enabled = bool(row["enabled"]) if row else True
                _guard_checked[provider] = now
        except Exception:
            pass  # keep the cached answer; a database hiccup must not open a closed switch
    if not enabled(provider):
        raise ProviderOff(provider)


def usable_now(conn, provider_usable) -> Any:
    """The `usable` callable for policy resolution: a service is usable when
    it is on, under its own caps, under its most sessions at once, and not
    in cooldown."""
    def usable(p: str) -> bool:
        return skip_reason(conn, p) is None and provider_usable(conn, p)
    return usable


def skip_reason(conn, provider: str) -> str | None:
    """The database skip reasons, in the words the console uses. The switch,
    the caps and the service's spend are read again when older than a few
    seconds, so a step chosen mid job (the final review after the
    researchers) sees a cap the researchers just reached."""
    refresh_provider(provider)
    pl = CURRENT.provider(provider)
    if not pl.enabled:
        return "turned off by you"
    if pl.over_cap():
        return "service over its own cap"
    if pl.max_concurrent is not None and conn is not None:
        try:
            n = conn.execute("select count(*) as n from runs where status = 'running' and provider = %s", (provider,)).fetchone()["n"]
            if int(n) >= pl.max_concurrent:
                return "service at its most sessions at once"
        except Exception:
            pass
    return None


def resolution(conn) -> tuple[dict, dict[str, Any]]:
    """The policy in force and the keyword arguments for models.choose /
    resolve / next_cheaper, from the settings loaded for this job: the
    automatic fallback after each step's own list when ai_fallback is on,
    and the tape line when the job's stage moves to another service."""
    from . import db, fallback, prices
    from .models import load_policy
    policy = load_policy(SETTINGS.model_policy_file, CURRENT.policy)
    try:
        table = prices.table()
    except Exception:
        table = None
    kw: dict[str, Any] = dict(share_left=CURRENT.share_left(), usable=lambda p: db.provider_usable(conn, p),
                              has_key=SETTINGS.has_key, skip=lambda p: skip_reason(conn, p),
                              tier_share=dict(CURRENT.tier_min_share),
                              auto=fallback.auto_for(policy, enabled=CURRENT.fallback, table=table),
                              notify=lambda task, choice, skipped: _switched(conn, policy, task, choice, skipped))
    return policy, kw


def _switched(conn, policy, task: str, choice, skipped) -> None:
    """One tape line per stage, per move, per budget day, when a job runs on
    another AI service because the one before it in the step's list is at
    its own cap or turned off (worker/services.announce_switch)."""
    if conn is None or not CURRENT.job_kind:
        return
    from . import services
    services.announce_switch(conn, CURRENT.job_kind, task, policy, choice, skipped)


# How old a service's cached switch, caps and spend may be before
# refresh_provider reads them again.
CAP_TTL_SECONDS = 5.0
_cap_checked: dict[str, float] = {}


def refresh_provider(provider: str, *, force: bool = False) -> None:
    """Read one service's switch, own caps and spend again (today and this
    month), at most every CAP_TTL_SECONDS. A database hiccup keeps the
    cached answer."""
    now = time.time()
    with _lock:
        conn = _guard_conn
        fresh = not force and now - _cap_checked.get(provider, 0.0) <= CAP_TTL_SECONDS
    if conn is None or fresh:
        return
    try:
        row = conn.execute("select enabled, daily_cap_usd, monthly_cap_usd, max_concurrent from provider_settings where provider = %s",
                           (provider,)).fetchone()
        day, month, tz = _day_where(conn)
        today = conn.execute(f"select coalesce(sum(coalesce(cost_usd, estimated_usd)), 0) as s from cost_ledger where provider = %s and {day}",
                             (provider, *((tz,) * day.count("%s")))).fetchone()
        mon = conn.execute(f"select coalesce(sum(coalesce(cost_usd, estimated_usd)), 0) as s from cost_ledger where provider = %s and {month}",
                           (provider, *((tz,) * month.count("%s")))).fetchone()
        spent_today, spent_month = float(today["s"]), float(mon["s"])
        caps = (bool(row["enabled"]), _f(row["daily_cap_usd"]), _f(row["monthly_cap_usd"]), row["max_concurrent"]) if row else None
    except Exception:
        return
    with _lock:
        p = CURRENT.providers.setdefault(provider, ProviderLive())
        if caps is not None:
            p.enabled, p.daily_cap_usd, p.monthly_cap_usd, p.max_concurrent = caps
        p.spent_today, p.spent_month = spent_today, spent_month
        _cap_checked[provider] = now
        _guard_checked[provider] = now


def stop_reason(provider: str) -> str | None:
    """Why no further call may go to this service now: turned off by you, or
    at its own daily or monthly cap (fallback.CAP_STOP). Checked before
    every turn of a research session."""
    from .fallback import CAP_STOP
    refresh_provider(provider)
    pl = CURRENT.provider(provider)
    if not pl.enabled:
        return "turned off by you"
    if pl.over_cap():
        return CAP_STOP
    return None


def agent_limits(name: str, budget_share: float, max_turns: int, wall_seconds: int) -> tuple[float, int, int]:
    """A researcher's share and limits after the operator's overrides."""
    o = CURRENT.research_team.get(name) or {}
    return (float(o.get("budget_share", budget_share)), int(o.get("max_turns", max_turns)), int(o.get("wall_seconds", wall_seconds)))
