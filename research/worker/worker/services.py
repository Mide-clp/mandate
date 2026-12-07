"""AI service caps before every claim (13 Oct 2026).

Each AI service has its own switch and its own daily (and monthly) cap in
provider_settings, set on the AI services page. On 13 Oct DeepSeek had spent
$2.09 of its own $2.00 across every stage and Anthropic was off, so every
deep dive resolved nothing it could use: the worker claimed each one, found
"agent_research: deepseek/deepseek-flash: service over its own cap;
anthropic/claude-haiku-5-5: turned off by you", put it back for 20 minutes
and logged "claimed ... finished" for each, every 20 minutes, while Controls
showed Deep research with budget left.

Now, before every claim, the worker walks each step's chain for every job
kind (KIND_TASKS): the step's own rows, then, with the setting ai_fallback
on, the automatic fallback's other services (worker/fallback.py). A kind is
held, like a paused stage, only when one of its steps has no service left
with room: every one is turned off or at its own cap. A kind that runs on
another service than its step's first is a move (Switch: "DeepSeek reached
its cap; deep dives now run on Gemini 3.8 Flash"), logged once per stage per
hour; when that service is dearer, a deep dive must still fit what is left
of the research budget and the daily cap at its rates (fit), else it is held
too. Only the operator's settings or the reset can change a hold, so the
kind is claimed again as soon as a cap is raised, a service is switched on
or the day (or month) turns: live.load reads the switches and the spend on
every pass, and the jobs that waited are made due at once when their kind is
released. A service in a cooldown, with no key or at its most sessions at
once is not counted here; those waits are short and keep the deferral path.

The core makes the same computation for Controls, the queue and the other
pages (core/internal/controls/fallback.go and services.go; a core test keeps
the tables equal and both read testdata/fallback_cases.json).
"""
from __future__ import annotations

import os
import time
from dataclasses import dataclass
from typing import Any

# The model policy tasks a job of each kind must resolve before it spends
# anything (core/internal/controls KindTasks). A deep dive resolves its
# researchers, the devil's advocate and the final review before any money
# is spent (pipeline.run_bundle); fact packs and thesis checks call AI only
# for some steps, so they are not held.
KIND_TASKS: dict[str, tuple[str, ...]] = {
    "scout": ("classify",),
    "research": ("agent_research", "agent_research_light", "contrarian", "compile"),
    "research_single": ("agent_research",),
    "synthesis": ("compile",),
    "thesis_build": ("compile",),
    "book_review": ("compile",),
    "theme_draft": ("classify",),
    "theme_note": ("classify",),
    "theme_upside": ("classify",),
    "lead_plan": ("compile",),
    "asset_ask": ("compile",),
    "position_note": ("classify",),
    "idea_lines": ("classify",),
}

# What the stage's words call a job of each kind ("deep dives now run on
# Gemini 3.8 Flash"); core/internal/controls KindNoun says the same.
KIND_NOUNS: dict[str, str] = {
    "scout": "scout checks",
    "research": "deep dives",
    "research_single": "single researcher runs",
    "synthesis": "final reviews",
    "thesis_build": "thesis builds",
    "book_review": "book reviews",
    "theme_draft": "theme drafts",
    "theme_note": "theme notes",
    "theme_upside": "theme upside picks",
    "lead_plan": "lead readings",
    "asset_ask": "asset questions",
    "position_note": "position notes",
    "idea_lines": "idea lines",
}

# One log line per stage per hour (and one when it changes).
LOG_EVERY_SECONDS = 3600.0


@dataclass(frozen=True)
class Block:
    """A kind whose every usable service is capped (capped) or off (off),
    or (fit) whose only service with room is too dear for what is left."""
    kind: str
    capped: tuple[str, ...]
    off: tuple[str, ...]
    fit: str = ""

    def words(self) -> str:
        if self.fit:
            return self.fit
        parts = [f"{p} over its own cap" for p in self.capped] + [f"{p} turned off by you" for p in self.off]
        return "; ".join(parts)


@dataclass(frozen=True)
class Switch:
    """A kind that runs, but not on its step's first service: the services
    before the one that runs are at their own cap (capped) or turned off by
    you (off). `to` is what runs; `ratio` what it costs against the first
    row, at the MIX (fallback.ratio)."""
    kind: str
    task: str
    capped: tuple[str, ...]
    off: tuple[str, ...]
    to: Any
    ratio: float = 1.0

    def sentence(self) -> str:
        """"DeepSeek reached its cap; deep dives now run on Gemini 3.8 Flash."
        (core/internal/controls Switch.Sentence, the same words)."""
        from .fallback import model_name, name
        causes = [f"{name(p)} reached its cap" for p in self.capped] + [f"{name(p)} is off" for p in self.off]
        return f"{_and(causes)}; {KIND_NOUNS.get(self.kind, self.kind)} now run on {model_name(self.to.model)}."


def _and(xs: list[str]) -> str:
    if len(xs) <= 1:
        return "".join(xs)
    return ", ".join(xs[:-1]) + " and " + xs[-1]


def _blocked(pl: Any) -> bool:
    """Off, or at its own daily or monthly cap. A service with no row is on
    with no cap (live.ProviderLive's defaults)."""
    if pl is None:
        return False
    return (not pl.enabled) or pl.over_cap()


@dataclass
class Plan:
    """What the services' own caps and switches do to each kind now: the
    kinds held (blocks) and the kinds that run on another service than
    their step's first (switches)."""
    blocks: dict[str, Block]
    switches: dict[str, Switch]


def plan(policy: dict[str, list[Any]], providers: dict[str, Any], *, override: str | None = None,
         fallback: bool = True, table: dict[str, Any] | None = None) -> Plan:
    """Walk each step's chain (its own rows, then the automatic fallback's
    when `fallback` is on) against the services' switches and own caps.
    Pure: the tests drive it. `override` is MANDATE_RESEARCH_MODEL: research then
    runs on Anthropic whenever Anthropic itself is usable (models.choose).
    A row turned off for the step, or a service that cannot do it, is
    passed over without counting; a service in a cooldown, with no key or
    at its most sessions at once is not counted here (short waits with
    their own words)."""
    from . import fallback as fb
    blocks: dict[str, Block] = {}
    switches: dict[str, Switch] = {}
    for kind, tasks in KIND_TASKS.items():
        capped: list[str] = []
        off: list[str] = []
        seen: set[str] = set()
        held = False
        switch: Switch | None = None
        for task in tasks:
            if task == "agent_research" and override and not _blocked(providers.get("anthropic")):
                continue
            links = [c for c in fb.chain(task, policy, enabled=fallback, table=table)
                     if not c.off and fb.cannot(task, c.provider) is None]
            if not links:
                continue
            first = links[0]
            runs = next((c for c in links if not _blocked(providers.get(c.provider))), None)
            if runs is not None:
                if runs.provider != first.provider and switch is None:
                    before = links[:links.index(runs)]
                    sc = tuple(dict.fromkeys(c.provider for c in before if providers[c.provider].enabled))
                    so = tuple(dict.fromkeys(c.provider for c in before if not providers[c.provider].enabled))
                    switch = Switch(kind, task, sc, so, runs, fb.ratio(first, runs, table))
                continue
            held = True
            for c in links:
                if c.provider in seen:
                    continue
                seen.add(c.provider)
                (capped if providers[c.provider].enabled else off).append(c.provider)
        if held:
            blocks[kind] = Block(kind, tuple(capped), tuple(off))
        elif switch is not None:
            switches[kind] = switch
    return Plan(blocks, switches)


def blocked(policy: dict[str, list[Any]], providers: dict[str, Any], *, override: str | None = None,
            fallback: bool = True, table: dict[str, Any] | None = None) -> dict[str, Block]:
    """The kinds the services' own caps and switches hold now (plan)."""
    return plan(policy, providers, override=override, fallback=fallback, table=table).blocks


def fit(switch: Switch, decision: Any, bundle_budget: float) -> str | None:
    """Why a deep dive on a dearer fallback does not fit what is left, or
    None when it fits (or is not dearer). A deep dive usually costs
    decision.deep_dive (the median of recent ones, else the per case cap);
    on the fallback it costs that times the price ratio, never more than
    the per case cap (every session stops at its own budget), and never
    more than the stage's whole budget. It must fit what is left of the
    stage's budget and of the daily cap (budgets.py rule 3, at the
    fallback's rates)."""
    from .fallback import model_name
    if switch.kind != "research" or switch.ratio <= 1.0 + 1e-9 or decision is None:
        return None
    base = float(getattr(decision, "deep_dive", 0.0) or 0.0)
    if base <= 0:
        return None
    b = decision.budgets.get("research")
    if b is None:
        return None   # no budget of its own: the daily cap alone, as rule 3
    need = min(base * switch.ratio, bundle_budget) if bundle_budget > 0 else base * switch.ratio
    need = min(need, b)
    room = max(0.0, decision.daily - decision.counted) if decision.daily > 0 else float("inf")
    left = min(room, max(0.0, b - decision.spent.get("research", 0.0)))
    if left + 1e-9 >= need:
        return None
    return (f"a deep dive on {model_name(switch.to.model)} costs about ${need:.2f} at its rates, "
            f"more than the ${left:.2f} left")


def start_fit(policy: dict[str, list[Any]], task: str, choice: Any, current: Any) -> str | None:
    """At a deep dive's start: why the service its researchers resolved to
    is too dear for what is left (fit), or None. The comparison is with the
    step's first row the operator left on."""
    from . import fallback as fb
    if choice is None or choice.tier == "override":
        return None
    rows = [c for c in policy.get(task, []) if not c.off and fb.cannot(task, c.provider) is None]
    if not rows or (rows[0].provider == choice.provider and rows[0].model == choice.model):
        return None
    try:
        from . import prices
        table = prices.table()
    except Exception:
        table = None
    sw = Switch("research", task, (), (), choice, fb.ratio(rows[0], choice, table))
    return fit(sw, getattr(current, "budget", None), float(getattr(current, "bundle_budget_usd", 0.0) or 0.0))


def release(conn, kinds: set[str] | frozenset[str]) -> int:
    """Make the jobs of kinds that were held by the services due now: a
    job deferred or parked for a cap or a switch waits no longer once the
    cap is raised, the service is on or the day turned."""
    if not kinds:
        return 0
    rows = conn.execute(
        """update jobs set not_before = now(), parked_at = null, deferrals = 0
           where status = 'queued' and kind = any(%s) and error like 'waiting:%%'
             and (not_before > now() or parked_at is not null)
           returning id""", (sorted(kinds),)).fetchall()
    return len(rows)


class Holder:
    """What the services hold between passes of the poll loop: which kinds,
    when each stage last said so in the log, and the release when a kind
    is free again."""

    def __init__(self) -> None:
        self.held: dict[str, Block] = {}
        self.logged: dict[str, tuple[str, float]] = {}
        self.switches: dict[str, Switch] = {}
        self.switch_logged: dict[str, tuple[str, float]] = {}

    def update(self, conn, current: Any, *, quiet: frozenset[str] | set[str] = frozenset(), now: float | None = None) -> frozenset[str]:
        """The kinds not to claim now. `quiet` are kinds already held for
        another reason (a pause, a stage budget): no log line for them."""
        from .config import SETTINGS
        from .models import load_policy
        now = time.time() if now is None else now
        policy = load_policy(SETTINGS.model_policy_file, current.policy)
        try:
            from . import prices
            table = prices.table()
        except Exception:
            table = None
        p = plan(policy, current.providers, override=os.environ.get("MANDATE_RESEARCH_MODEL") or None,
                 fallback=getattr(current, "fallback", True), table=table)
        held = dict(p.blocks)
        for kind, sw in p.switches.items():
            why = fit(sw, getattr(current, "budget", None), float(getattr(current, "bundle_budget_usd", 0.0) or 0.0))
            if why:
                held[kind] = Block(kind, sw.capped, sw.off, fit=why)
        freed = set(self.held) - set(held)
        if freed:
            n = release(conn, freed)
            print(f"AI service caps: {', '.join(sorted(freed))} can start again"
                  + (f"; {n} waiting {'job is' if n == 1 else 'jobs are'} due now" if n else ""), flush=True)
        self.held = held
        self.switches = {k: v for k, v in p.switches.items() if k not in held}
        self._log(conn, held, quiet, now)
        self._log_switches(quiet, now)
        return frozenset(held)

    def _log_switches(self, quiet, now: float) -> None:
        """One line per stage per hour (and one when it changes) while one of
        its kinds runs on another service than its step's first."""
        from .budgets import LABELS, stage_of
        from .db import STAGE_KINDS
        by_stage: dict[str, Switch] = {}
        for stage, kinds in STAGE_KINDS.items():
            for k in kinds:
                if k in self.switches and k not in quiet:
                    by_stage.setdefault(stage, self.switches[k])
        for stage in list(self.switch_logged):
            if stage not in by_stage:
                del self.switch_logged[stage]
        for stage, sw in by_stage.items():
            key = sw.sentence()
            last = self.switch_logged.get(stage)
            if last and last[0] == key and now - last[1] < LOG_EVERY_SECONDS:
                continue
            print(f"{LABELS.get(stage, stage)} moved to another AI service: {key}", flush=True)
            self.switch_logged[stage] = (key, now)

    def _log(self, conn, held: dict[str, Block], quiet, now: float) -> None:
        from .budgets import LABELS, stage_of
        by_stage: dict[str, list[Block]] = {}
        for kind, b in sorted(held.items()):
            if kind in quiet:
                continue
            by_stage.setdefault(stage_of(kind) or kind, []).append(b)
        for stage in list(self.logged):
            if stage not in by_stage:
                del self.logged[stage]
        for stage, blocks in by_stage.items():
            key = "; ".join(f"{b.kind}: {b.words()}" for b in blocks)
            last = self.logged.get(stage)
            if last and last[0] == key and now - last[1] < LOG_EVERY_SECONDS:
                continue
            kinds = [b.kind for b in blocks]
            try:
                n = int(conn.execute("select count(*) as n from jobs where status = 'queued' and kind = any(%s)", (kinds,)).fetchone()["n"])
            except Exception:
                n = -1
            queued = f"; {n} queued" if n >= 0 else ""
            print(f"{LABELS.get(stage, stage)} waits for an AI service ({key}){queued}; not claimed until a cap or switch changes or the day turns",
                  flush=True)
            self.logged[stage] = (key, now)


HOLDER = Holder()


def announce_switch(conn, kind: str, task: str, policy: dict[str, list[Any]], choice: Any, skipped: list[Any]) -> bool:
    """The tape line when a job's stage moves to another AI service because
    one before it in the step's list is at its own cap: once per stage, per
    move (from the capped services to the one that runs), per budget day.
    Topic controls.fallback, verb switched, actor Budget; the core words it
    (core/internal/narrate). Returns True when the line was written now."""
    from datetime import timedelta
    from .budgets import LABELS, next_reset, stage_of
    from .fallback import CAP_STOP, model_name, name
    capped = list(dict.fromkeys(s.choice.provider for s in skipped
                                if s.reason == CAP_STOP and s.choice.provider != choice.provider))
    if not capped:
        return False
    off = list(dict.fromkeys(s.choice.provider for s in skipped
                             if s.reason == "turned off by you" and s.choice.provider != choice.provider))
    stage = stage_of(kind) or kind
    sw = Switch(kind, task, tuple(capped), tuple(off), choice)
    key = f"{'+'.join(capped)}>{choice.provider}"
    resets = next_reset(conn)
    payload = {"stage": stage, "label": LABELS.get(stage, stage), "kind": kind, "task": task, "reason": "cap",
               "from": capped, "off": off, "from_names": [name(p) for p in capped], "to": choice.provider,
               "to_name": name(choice.provider), "to_model": choice.model, "to_model_name": model_name(choice.model),
               "auto": bool(getattr(choice, "auto", False)), "key": key, "sentence": sw.sentence(),
               "resets_at": resets.strftime("%Y-%m-%dT%H:%M:%SZ")}
    import json
    try:
        tx = getattr(conn, "transaction", None)
        from contextlib import nullcontext
        with (tx() if callable(tx) else nullcontext()):
            row = conn.execute(
                """insert into events (topic, entity, entity_id, payload, actor, verb)
                   select 'controls.fallback', 'controls', %s, %s, 'Budget', 'switched'
                   where not exists (select 1 from events where topic = 'controls.fallback' and entity_id = %s
                                     and payload->>'key' = %s and ts >= %s)
                   returning seq""", (stage, json.dumps(payload), stage, key, resets - timedelta(days=1))).fetchone()
    except Exception as exc:
        print(f"AI service switch notice failed ({type(exc).__name__}: {exc})", flush=True)
        return False
    if row:
        print(f"{LABELS.get(stage, stage)}: {sw.sentence()}", flush=True)
    return bool(row)
