"""A daily AI budget per stage (migration 0033), enforced before every claim.

With one daily cap, deep dives could spend it all early in the day and
leave cheap scout jobs unable to run. Each stage that spends on AI has its
own allowance, a settings row budget_<stage>
{usd, by, at, note} set from Controls, and a cheap stage is never starved by
an expensive one.

The rules (the same arithmetic as core/internal/controls Compute and Holds):

1. A stage whose spend today reached its own budget claims nothing more
   today, like a paused stage; the other stages keep flowing.
2. The daily cap stays the ceiling. It counts each stage's spend only up to
   that stage's own budget, so a stage that ran over (a deep dive already
   running may finish, bounded by the per case cap) never uses another
   stage's allowance; spend outside the stages counts in full.
3. A new deep dive starts only while the research budget (and the daily cap)
   has what one usually costs left: the median of the deep dives finished
   in the last 14 days when at least five did, else the per case cap, and
   never more than the whole research budget. A single researcher or a
   final review needs one session's cap left.
4. Stage budgets summing above the daily cap are allowed; Controls warns and
   the daily cap wins (rule 2 then stops everything at the ceiling).
5. At a stage's budget, at_cap "wait" waits for the next budget day; "stop"
   pauses that stage (pause_<stage>, by Mandate) and says so.

Spend per stage is the cost_ledger rows (priced cost, else the estimate an
unpriced row carries) whose job is of one of the stage's kinds, on the same
budget day as the daily cap.
"""
from __future__ import annotations

import json
from dataclasses import dataclass, field
from datetime import datetime, timedelta, timezone
from typing import Any

from . import db

EPS = 1e-9
LABELS = {"scout": "Scouting", "research": "Deep research", "portfolio": "Portfolio jobs", "themes": "Themes", "lead": "Lead", "asks": "Asks"}
# The deep dive median needs this many finished deep dives (signoff.MinSamples).
MIN_SAMPLES = 5


@dataclass
class Decision:
    """What the budgets allow now."""
    skip: frozenset[str] = frozenset()        # job kinds not to claim now
    at_cap: bool = False                      # the daily cap is reached on counted spend
    reached: tuple[str, ...] = ()             # stages at their own budget
    counted: float = 0.0                      # what the daily cap counts (rule 2)
    daily: float = 0.0
    over: bool = False                        # stage budgets add up to more than the cap
    budgets: dict[str, float] = field(default_factory=dict)
    spent: dict[str, float] = field(default_factory=dict)
    # what a deep dive usually costs and one session's cap (rule 3), for a
    # dearer fallback's check (services.fit)
    deep_dive: float = 0.0
    session: float = 0.0

    def left(self, stage: str) -> float | None:
        b = self.budgets.get(stage)
        if b is None:
            return None
        return max(0.0, b - self.spent.get(stage, 0.0))

    def share_for(self, kind: str) -> float | None:
        """The share of its own stage's budget left, for the model tier gates
        of a job of this kind; None when its stage has no budget (the daily
        share applies). With the stage budgets over the cap, the smaller of
        the stage's share and the day's."""
        stage = stage_of(kind)
        b = self.budgets.get(stage) if stage else None
        if not b or b <= 0:
            return None
        share = (self.left(stage) or 0.0) / b
        if self.over and self.daily > 0:
            share = min(share, max(0.0, self.daily - self.counted) / self.daily)
        return share


def stage_of(kind: str) -> str | None:
    for stage, kinds in db.STAGE_KINDS.items():
        if kind in kinds:
            return stage
    return None


def decide(daily: float, budgets: dict[str, float], by_stage: dict[str, float], other: float, *,
           deep_dive_need: float = 0.0, session_need: float = 0.0, ask_need: float = 0.0) -> Decision:
    """Apply the rules to a day's numbers. Pure: the tests drive it."""
    counted = other
    skip: set[str] = set()
    reached: list[str] = []
    for stage, kinds in db.STAGE_KINDS.items():
        spent = by_stage.get(stage, 0.0)
        b = budgets.get(stage)
        if b is None:
            counted += spent
            continue
        counted += min(spent, b)
    room = max(0.0, daily - counted) if daily > 0 else float("inf")
    for stage, kinds in db.STAGE_KINDS.items():
        b = budgets.get(stage)
        if b is None:
            continue
        spent = by_stage.get(stage, 0.0)
        if spent >= b - EPS:
            skip.update(kinds)
            reached.append(stage)
            continue
        if stage == "research":
            # never more than the whole budget: with no history and a per
            # case cap above it, one deep dive a day starts on an untouched budget
            left = min(b - spent, room)
            dd, ss = min(deep_dive_need, b), min(session_need, b)
            if dd > 0 and left < dd - EPS:
                skip.add("research")
            if ss > 0 and left < ss - EPS:
                skip.update(("research_single", "synthesis"))
        elif stage == "asks":
            # one question needs its cap (without fresh research) left
            need = min(ask_need, b)
            if need > 0 and min(b - spent, room) < need - EPS:
                skip.update(kinds)
    total = sum(budgets.values())
    return Decision(skip=frozenset(skip), at_cap=daily > 0 and counted >= daily - EPS, reached=tuple(reached),
                    counted=counted, daily=daily, over=total > daily + EPS, budgets=dict(budgets), spent=dict(by_stage),
                    deep_dive=deep_dive_need, session=session_need)


def read_budgets(conn) -> dict[str, float]:
    """budget_<stage> rows of the stages that spend on AI; a stage with no
    row (or a malformed one) has no budget of its own."""
    out: dict[str, float] = {}
    for r in conn.execute("select key, value from settings where key like 'budget!_%' escape '!'").fetchall():
        stage = r["key"][len("budget_"):]
        if stage not in db.STAGE_KINDS:
            continue
        v = r["value"] if isinstance(r["value"], dict) else {}
        try:
            usd = float(v.get("usd"))
        except (TypeError, ValueError):
            continue
        if usd >= 0:
            out[stage] = usd
    return out


def spend_by_stage(conn, day: str, tz: str) -> tuple[dict[str, float], float]:
    """Today's spend per stage and outside the stages, the ledger rows joined
    to their job's kind. day is live._day_where's predicate on the ledger."""
    where = day.replace("day_utc", "l.day_utc").replace("called_at", "l.called_at")
    rows = conn.execute(
        f"""select coalesce(j.kind, '') as kind, coalesce(sum({db.COUNTED.replace('cost_usd', 'l.cost_usd').replace('estimated_usd', 'l.estimated_usd')}), 0) as s
            from cost_ledger l left join jobs j on j.id = l.job_id where {where} group by 1""",
        (tz,) * where.count("%s")).fetchall()
    by: dict[str, float] = {}
    other = 0.0
    for r in rows:
        stage = stage_of(r["kind"])
        if stage:
            by[stage] = by.get(stage, 0.0) + float(r["s"])
        else:
            other += float(r["s"])
    return by, other


def deep_dive_need(conn, per_bundle: float) -> float:
    """What one deep dive usually costs (the sign-off quote's median), else
    the per case cap."""
    row = conn.execute(
        """select count(*) as n, percentile_cont(0.5) within group (order by cost_usd) as med from run_bundles
           where status = 'done' and cost_usd is not null and finished_at > now() - interval '14 days'""").fetchone() or {}
    if int(row.get("n") or 0) >= MIN_SAMPLES and row.get("med") and float(row["med"]) > 0:
        return float(row["med"])
    return per_bundle


def load(conn, live_settings) -> Decision:
    """Read the budgets and today's spend and decide. live_settings is the
    Live just loaded (daily cap, per case and per session caps)."""
    from .live import _day_where
    day, _month, tz = _day_where(conn)
    by, other = spend_by_stage(conn, day, tz)
    return decide(live_settings.daily_budget_usd, read_budgets(conn), by, other,
                  deep_dive_need=deep_dive_need(conn, live_settings.bundle_budget_usd),
                  session_need=live_settings.run_budget_usd, ask_need=ask_cap(conn, fresh=False))


def ask_cap(conn, *, fresh: bool) -> float:
    """The most one question may cost (asks_cap_usd, or asks_cap_fresh_usd
    with fresh web research), the knob's default when it has no row."""
    from .live import _knob
    key, default = ("asks_cap_fresh_usd", 0.40) if fresh else ("asks_cap_usd", 0.10)
    try:
        v = float(_knob(conn, key))
    except (TypeError, ValueError):
        return default
    return v if v > 0 else default


def next_reset(conn, now: datetime | None = None) -> datetime:
    """When the budget day turns: the next midnight UTC, or local midnight
    when budget_day is local."""
    from .live import _knob
    now = now or datetime.now(timezone.utc)
    zone = timezone.utc
    if _knob(conn, "budget_day") == "local":
        try:
            from zoneinfo import ZoneInfo
            zone = ZoneInfo(str(_knob(conn, "time_zone") or "UTC"))
        except Exception:
            zone = timezone.utc
    t = now.astimezone(zone)
    midnight = datetime(t.year, t.month, t.day, tzinfo=zone) + timedelta(days=1)
    return midnight.astimezone(timezone.utc)


def announce(conn, d: Decision, at_cap_mode: str) -> list[str]:
    """Once per stage per budget day, a tape line when a stage reaches its
    own budget (verb paused, entity controls, actor Budget; the core words
    it). With at_cap "stop" the stage is also paused, by Mandate, until
    the operator resumes it. Returns the stages announced now."""
    done: list[str] = []
    if not d.reached:
        return done
    resets = next_reset(conn)
    day_start = resets - timedelta(days=1)
    for stage in d.reached:
        stopped = at_cap_mode == "stop"
        payload: dict[str, Any] = {"stage": stage, "label": LABELS.get(stage, stage), "reason": "budget",
                                   "budget_usd": round(d.budgets.get(stage, 0.0), 4), "spent_usd": round(d.spent.get(stage, 0.0), 4),
                                   "resets_at": resets.strftime("%Y-%m-%dT%H:%M:%SZ"), "stopped": stopped}
        row = conn.execute(
            """insert into events (topic, entity, entity_id, payload, actor, verb)
               select 'controls.budget', 'controls', %s, %s, 'Budget', 'paused'
               where not exists (select 1 from events where topic = 'controls.budget' and entity_id = %s and ts >= %s)
               returning seq""", (stage, json.dumps(payload), stage, day_start)).fetchone()
        if not row:
            continue
        done.append(stage)
        print(f"{stage} reached its daily budget ({payload['spent_usd']:.4f} of {payload['budget_usd']:.4f} USD); "
              f"{'paused it as set' if stopped else 'its jobs wait for the reset'}", flush=True)
        if stopped:
            pause_stage(conn, stage, f"Reached its ${payload['budget_usd']:.2f} budget for today.")
    return done


def pause_stage(conn, stage: str, note: str) -> None:
    """at_cap "stop and tell me" at a stage's budget: pause that stage, by
    Mandate, with its history row like a pause from Controls."""
    now = datetime.now(timezone.utc).isoformat()
    value = json.dumps({"paused": True, "by": "mandate", "at": now, "note": note})
    old = conn.execute("select value from settings where key = %s", (f"pause_{stage}",)).fetchone()
    if old and isinstance(old["value"], dict) and old["value"].get("paused") is True:
        return
    conn.execute("""insert into settings (key, value) values (%s, %s)
                    on conflict (key) do update set value = excluded.value, updated_at = now()""", (f"pause_{stage}", value))
    conn.execute("""insert into settings_audit (area, key, old_value, new_value, actor, reason)
                    values ('pause', %s, %s, %s, 'mandate', %s)""",
                 (f"pause_{stage}", json.dumps(old["value"]) if old else None, value, note))
