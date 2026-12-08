"""Thin Postgres access. One connection per worker, plain SQL."""
from __future__ import annotations

import json
import os
import re
import uuid
from contextlib import nullcontext
from decimal import Decimal
from typing import Any

import psycopg
from psycopg.rows import dict_row

from .config import SETTINGS


def connect() -> psycopg.Connection:
    return psycopg.connect(SETTINGS.dsn, row_factory=dict_row, autocommit=True)


def kill_switch_on(conn) -> bool:
    row = conn.execute("select value from settings where key = 'kill_switch'").fetchone()
    return bool(row and row["value"] is True)


# What the budget counts per ledger row: the priced cost, else the estimate
# an unpriced row carries (it is still flagged by its unpriced_reason).
COUNTED = "coalesce(cost_usd, estimated_usd, 0)"


def spent_today_usd(conn) -> float:
    """Today's spend, the UTC billing day, from the ledger: priced rows plus
    the estimates of unpriced ones, so an unpriced call is never free."""
    row = conn.execute(
        f"select coalesce(sum({COUNTED}), 0) as spent from cost_ledger where day_utc = (now() at time zone 'UTC')::date"
    ).fetchone()
    return float(row["spent"])


def unpriced_calls_today(conn) -> int:
    row = conn.execute(
        "select count(*) as n from cost_ledger where day_utc = (now() at time zone 'UTC')::date and cost_usd is null"
    ).fetchone()
    return int(row["n"])


def _money(d: Decimal | None) -> str | None:
    return format(d, ".8f") if d is not None else None


def insert_ledger_row(conn, row) -> int:
    """One cost_ledger row per provider response, as price_call built it."""
    r = conn.execute(
        """insert into cost_ledger (run_id, bundle_id, subject_id, job_id, kind, provider, model, called_at, turn, request_id,
               usage_raw, uncached_input, cache_write_5m, cache_write_1h, cache_read, output, thoughts, web_searches,
               rate_tier, price_table_version, cost_uncached_input, cost_cache_write, cost_cache_read, cost_output, cost_tools,
               cost_usd, unpriced_reason, estimated_usd)
           values (%s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s,
                   %s::numeric, %s::numeric, %s::numeric, %s::numeric, %s::numeric, %s::numeric, %s, %s::numeric) returning id""",
        (row.run_id, row.bundle_id, row.subject_id, row.job_id, row.kind, row.provider, row.model, row.called_at, row.turn,
         row.request_id, json.dumps(row.usage_raw, default=str), row.uncached_input, row.cache_write_5m, row.cache_write_1h,
         row.cache_read, row.output, row.thoughts, row.web_searches, row.rate_tier, row.price_table_version,
         _money(row.cost_uncached_input), _money(row.cost_cache_write), _money(row.cost_cache_read), _money(row.cost_output),
         _money(row.cost_tools), _money(row.cost_usd), row.unpriced_reason,
         _money(row.estimated_usd) if row.cost_usd is None else None),
    ).fetchone()
    return int(r["id"])


def _run_context(conn, run_id: str) -> dict[str, Any]:
    return conn.execute("select job_id::text as job_id, bundle_id::text as bundle_id, subject_id::text as subject_id from runs where id = %s",
                        (run_id,)).fetchone() or {}


def _insert_for_run(conn, run_id: str, row, ctx: dict[str, Any]) -> None:
    row.run_id = run_id
    row.job_id = row.job_id or ctx.get("job_id")
    row.bundle_id = row.bundle_id or ctx.get("bundle_id")
    row.subject_id = row.subject_id or ctx.get("subject_id")
    row.ledger_id = insert_ledger_row(conn, row)


def refresh_run_cost(conn, run_id: str) -> Decimal | None:
    """runs.cost_usd as the cache of the run's priced ledger rows."""
    cached = conn.execute(
        "update runs set cost_usd = (select sum(cost_usd) from cost_ledger where run_id = %s) where id = %s returning cost_usd",
        (run_id, run_id)).fetchone()
    return cached["cost_usd"] if cached else None


def write_ledger_row_now(conn, run_id: str, row) -> None:
    """One row the moment its call returned, and the run's cache with it, so
    the spend survives a time limit, the reaper or a crash."""
    _insert_for_run(conn, run_id, row, _run_context(conn, run_id))
    refresh_run_cost(conn, run_id)


def write_ledger_rows(conn, run_id: str, rows) -> Decimal | None:
    """Insert a run's rows not yet written (filling run, job, bundle and
    subject from the run) and write runs.cost_usd as the cache of the sum.
    Returns the cache: None when no row is priced."""
    ctx = None
    for row in rows or []:
        if getattr(row, "ledger_id", None) is not None:
            continue
        if ctx is None:
            ctx = _run_context(conn, run_id)
        _insert_for_run(conn, run_id, row, ctx)
    return refresh_run_cost(conn, run_id)


def refresh_job_costs(conn, job_id: str) -> None:
    """Refresh the cost cache of every run and bundle of a job: after a time
    limit or a crash, whose rows were written as their calls returned."""
    conn.execute("""update runs r set cost_usd = (select sum(cost_usd) from cost_ledger l where l.run_id = r.id)
                    where r.job_id = %s""", (job_id,))
    conn.execute("""update run_bundles b set cost_usd = (select sum(cost_usd) from cost_ledger l where l.bundle_id = b.id)
                    where b.job_id = %s""", (job_id,))


def ledger_cost(conn, *, run_id: str | None = None, bundle_id: str | None = None, kinds: tuple[str, ...] | None = None,
                exclude_kinds: tuple[str, ...] | None = None) -> Decimal | None:
    where, args = [], []
    if run_id:
        where.append("run_id = %s"); args.append(run_id)
    if bundle_id:
        where.append("bundle_id = %s"); args.append(bundle_id)
    if kinds:
        where.append("kind = any(%s)"); args.append(list(kinds))
    if exclude_kinds:
        where.append("not (kind = any(%s))"); args.append(list(exclude_kinds))
    row = conn.execute("select sum(cost_usd) as s from cost_ledger where " + " and ".join(where), tuple(args)).fetchone()
    return row["s"] if row else None


# Every job kind the worker has a handler for (main.execute). The core's
# POST /api/jobs accepts these and no others (core/internal/api/jobkinds.go
# keeps the same list; a test compares them).
KNOWN_KINDS = ("research", "research_single", "synthesis", "scout", "stage", "retro",
               "fact_pack", "predicate_check", "thesis_build", "book_review", "eval_replay", "theme_draft",
               "position_note", "idea_lines", "theme_note", "theme_upside", "lead_plan", "asset_ask")
# Kinds the core writes as records of its own work, never queued for a worker.
CORE_KINDS = ("gate",)


# The job kinds each pausable section holds (migration 0032; Controls in
# the console). Must equal the Kinds of core/internal/controls Stages; a
# core test compares them. Sections with no kinds (Find new, Safety check,
# Verdict) are core loops the worker never sees.
STAGE_KINDS: dict[str, tuple[str, ...]] = {
    "scout": ("scout",),
    "research": ("research", "research_single", "synthesis"),
    "portfolio": ("fact_pack", "predicate_check", "thesis_build", "book_review", "position_note", "idea_lines"),
    "themes": ("theme_draft", "theme_note", "theme_upside"),
    "lead": ("lead_plan",),
    "asks": ("asset_ask",),
}

# Stages whose switch is a knob rather than a pause row: off (or missing)
# holds the stage's kinds. Themes is off until the user turns it on
# (themes_enabled, the same switch as Controls' Themes stage).
KNOB_STAGES: dict[str, str] = {"themes": "themes_enabled", "lead": "lead_enabled", "asks": "asks_enabled"}


def paused(conn) -> tuple[bool, frozenset[str]]:
    """Whether everything is paused, and the job kinds of every paused
    section. A pause only stops claiming: a job already running finishes."""
    rows = conn.execute("select key, value from settings where key like 'pause!_%' escape '!'").fetchall()
    everything = False
    held: set[str] = set()
    for r in rows:
        v = r["value"] if isinstance(r["value"], dict) else {}
        if v.get("paused") is not True:
            continue
        stage = r["key"][len("pause_"):]
        if stage == "all":
            everything = True
        held.update(STAGE_KINDS.get(stage, ()))
    for stage, knob in KNOB_STAGES.items():
        row = conn.execute("select value from settings where key = %s", (knob,)).fetchone()
        if not row or row["value"] is not True:
            held.update(STAGE_KINDS.get(stage, ()))
    return everything, frozenset(held)


# A worker that takes only some kinds (MANDATE_RESEARCH_ONLY_KINDS, comma
# separated): research-asks takes only questions, so a question never waits
# behind a deep dive. Empty: every kind.
ONLY_KINDS = frozenset(k.strip() for k in os.environ.get("MANDATE_RESEARCH_ONLY_KINDS", "").split(",") if k.strip())


def claim_job(conn, worker: str, skip: frozenset[str] | set[str] | tuple = ()) -> dict[str, Any] | None:
    """The next due job of a kind this worker handles, leaving the kinds in
    skip (a paused section's) in the queue."""
    kinds = [k for k in KNOWN_KINDS if k not in skip and (not ONLY_KINDS or k in ONLY_KINDS)]
    if not kinds:
        return None
    return conn.execute(
        """
        update jobs set status = 'running', started_at = now(), worker = %s
        where id = (
            select id from jobs where status = 'queued' and kind = any(%s)
              and (not_before is null or not_before <= now())
            order by priority desc, created_at
            for update skip locked limit 1
        )
        returning *
        """,
        (worker, kinds),
    ).fetchone()


def fail_unknown_kinds(conn) -> int:
    """A queued job of a kind no handler knows fails loudly with its kind
    named, instead of waiting forever or falling through to research."""
    rows = conn.execute(
        """update jobs set status = 'failed', finished_at = now(),
                  error = 'no handler for job kind ' || quote_literal(kind) || '; nothing was run'
           where status = 'queued' and not (kind = any(%s)) and not (kind = any(%s))
           returning id::text, kind""", (list(KNOWN_KINDS), list(CORE_KINDS))).fetchall()
    for r in rows:
        print(f"job {r['id']} failed: no handler for job kind {r['kind']!r}", flush=True)
        emit(conn, "job.finished", "job", r["id"], {"kind": r["kind"], "status": "failed",
                                                   "error": f"no handler for job kind {r['kind']}"},
             actor="Scheduler", verb="errored")
    return len(rows)


def upsert_subject(conn, subject: dict[str, Any]) -> str:
    """One row per (kind, chain, identifier, name); returns its id. A subject
    named by its address (a token's mint) is the row already kept for that
    address whatever its name: a job that carries no name, or another one,
    must not start a second row for the same coin (8 Dec: a JUP dive with no
    name wrote its report on a new, unnamed JUP, and the coin page never saw
    it)."""
    ident = (subject.get("identifier") or "").strip()
    if ident:
        found = conn.execute(
            """
            select id::text from subjects
            where kind = %s and coalesce(chain, '') = coalesce(%s, '') and identifier = %s
            order by (symbol is null), (name is null), created_at
            limit 1
            """,
            (subject.get("kind", "project"), subject.get("chain"), ident),
        ).fetchone()
        if found:
            if subject.get("url"):
                conn.execute("update subjects set url = coalesce(url, %s), updated_at = now() where id = %s",
                             (subject["url"], found["id"]))
            return found["id"]
    row = conn.execute(
        """
        insert into subjects (kind, chain, identifier, name, url)
        values (%s, %s, %s, %s, %s)
        on conflict (kind, coalesce(chain, ''), coalesce(identifier, ''), coalesce(name, ''))
        do update set url = coalesce(excluded.url, subjects.url), updated_at = now()
        returning id::text
        """,
        (subject.get("kind", "project"), subject.get("chain"), subject.get("identifier"),
         subject.get("name"), subject.get("url")),
    ).fetchone()
    return row["id"]


def set_subject_status(conn, subject_id: str, status: str) -> None:
    conn.execute("update subjects set status = %s, updated_at = now() where id = %s", (status, subject_id))


# Stages a finished deep dive lifts a subject from. A watched, promoted or
# held coin keeps its stage when it is researched again (from a watchlist,
# or by the re-research trigger): before this, a deep dive set every
# subject back to researched, so a watched coin fell out of Watching.
RESEARCH_LIFTS_FROM = ("candidate", "scouted", "researched", "dropped")


def mark_researched(conn, subject_id: str) -> None:
    """researched after a report lands, unless the coin is further along."""
    conn.execute("update subjects set status = 'researched', updated_at = now() where id = %s and status = any(%s)",
                 (subject_id, list(RESEARCH_LIFTS_FROM)))


def start_run(conn, job_id: str | None, model: str, prompt_version: str, subject_id: str | None = None, *,
              bundle_id: str | None = None, role: str | None = None, provider: str | None = None,
              loop: str | None = None) -> str:
    run_id = str(uuid.uuid4())
    from . import live
    # the settings that produced this session: the model policy version in force
    conn.execute(
        """insert into runs (id, job_id, status, model, prompt_version, subject_id, bundle_id, role, provider, loop, agent_version,
                             policy_version_id)
           values (%s, %s, 'running', %s, %s, %s, %s, %s, %s, %s, %s, %s)""",
        (run_id, job_id, model, prompt_version, subject_id, bundle_id, role, provider, loop, prompt_version,
         live.CURRENT.policy_version_id),
    )
    if job_id:
        conn.execute("update jobs set subject_id = coalesce(subject_id, %s) where id = %s", (subject_id, job_id))
    name = None
    if subject_id:
        row = conn.execute("select name from subjects where id = %s", (subject_id,)).fetchone()
        name = row["name"] if row else None
    emit(conn, "run.started", "run", run_id, {"model": model, "role": role, "provider": provider, "loop": loop,
                                             "prompt_version": prompt_version, "subject_id": subject_id, "subject_name": name},
         actor=role_title(role or ("scout" if prompt_version.startswith("scout") else "")))
    conn.execute("update jobs set run_id = %s where id = %s", (run_id, job_id))
    return run_id


def record_skipped_run(conn, job_id: str | None, bundle_id: str | None, subject_id: str | None, role: str,
                       agent_version: str, reason: str) -> str:
    """A researcher the capability check skipped: a run row with status
    skipped and the reason as its error, no model, no cost, no ledger row."""
    run_id = str(uuid.uuid4())
    conn.execute(
        """insert into runs (id, job_id, status, model, prompt_version, subject_id, bundle_id, role, provider, loop,
                             agent_version, finished_at, turns, cost_usd, error)
           values (%s, %s, 'skipped', 'none', %s, %s, %s, %s, null, 'skipped', %s, now(), 0, 0, %s)""",
        (run_id, job_id, agent_version, subject_id, bundle_id, role, agent_version, reason[:1000]))
    return run_id


def finish_run(conn, run_id: str, job_id: str | None, status: str, rows,
               turns: int | None, report: dict[str, Any] | None, error: str | None,
               job_status: str | None = None) -> None:
    """Close a run: its ledger rows are inserted and runs.cost_usd is written
    as the cache of their sum (null when nothing was priced); the figure on
    the tape row is that cache, never a number from the loop."""
    conn.execute(
        """
        update runs set status = %s, finished_at = now(), turns = %s,
               report = %s, error = %s where id = %s
        """,
        (status, turns, json.dumps(report) if report is not None else None, error, run_id),
    )
    cached = write_ledger_rows(conn, run_id, rows)
    cost_usd = float(cached) if cached is not None else None
    unpriced = len([r for r in (rows or []) if r.cost_usd is None])
    if job_status and job_id:
        conn.execute(
            "update jobs set status = %s, finished_at = now(), error = %s where id = %s",
            (job_status, error, job_id),
        )
    row = conn.execute(
        """select r.role, r.subject_id::text as subject_id, r.prompt_version, r.provider, s.name as subject_name,
                  extract(epoch from (now() - r.started_at)) as duration_s
           from runs r left join subjects s on s.id = r.subject_id where r.id = %s""", (run_id,)).fetchone() or {}
    role = row.get("role") or ("scout" if str(row.get("prompt_version") or "").startswith("scout") else None)
    payload = {"status": status, "cost_usd": cost_usd, "turns": turns, "error": (error or "")[:160],
               "role": role, "subject_id": row.get("subject_id"), "subject": row.get("subject_name"),
               "provider": row.get("provider"), "duration_s": float(row.get("duration_s") or 0),
               "unpriced": cost_usd is None and unpriced > 0, "unpriced_calls": unpriced}
    verb = None
    if status == "failed" and role:
        # the error sentence names the provider's own words, never a bare code
        payload["code"], payload["provider_message"] = provider_error(error or "")
        verb = "errored"
    emit(conn, "run.finished", "run", run_id, payload, actor=role_title(role), verb=verb)


def record_tool_call(conn, run_id: str, tool: str, tool_input: dict[str, Any]) -> None:
    conn.execute(
        "insert into tool_calls (run_id, tool, input) values (%s, %s, %s)",
        (run_id, tool, json.dumps(tool_input, default=str)[:20000]),
    )
    summary = tool_input.get("url") or tool_input.get("query") or tool_input.get("file_path") or tool_input.get("path") or tool_input.get("command") or ""
    emit(conn, "execute_tool", "run", run_id, {"tool": tool, "summary": str(summary)[:140]})


def record_evidence(conn, run_id: str, subject: dict[str, Any], claims: list[dict[str, Any]],
                    subject_id: str | None = None, snapshots: dict[str, str] | None = None,
                    role: str | None = None) -> int:
    n = 0
    snapshots = snapshots or {}
    for c in claims:
        url = c.get("source_url")
        # a claim id is stored once per run: a role that records the same
        # claim twice does not double it in the score
        cur = conn.execute(
            """
            insert into evidence (run_id, subject, subject_id, component, source_type, source_url, retrieved_at,
                                  published_at, claim, excerpt, supports, reliability, snapshot_hash, role, claim_id)
            select %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s
            where %s::text is null or not exists (select 1 from evidence where run_id = %s and claim_id = %s)
            """,
            (run_id, json.dumps(subject), subject_id, c.get("component"), c.get("reliability", "unknown"), url,
             c.get("retrieved_at"), c.get("published_at"), c.get("claim"), c.get("excerpt"),
             c.get("supports", True), c.get("reliability", "unknown"), snapshots.get(url or ""), role, c.get("claim_id"),
             c.get("claim_id"), run_id, c.get("claim_id")),
        )
        n += max(cur.rowcount, 0)
    return n


def start_bundle(conn, subject_id: str | None, job_id: str, budget_usd: float, versions: dict[str, str],
                 roles: int = 4) -> str:
    row = conn.execute(
        "insert into run_bundles (subject_id, job_id, budget_usd, versions) values (%s, %s, %s, %s) returning id::text",
        (subject_id, job_id, budget_usd, json.dumps(versions)),
    ).fetchone()
    name = (conn.execute("select name from subjects where id = %s", (subject_id,)).fetchone() or {}).get("name") if subject_id else None
    emit(conn, "bundle.started", "bundle", row["id"], {"subject_id": subject_id, "subject_name": name, "subject": name,
                                                      "budget_usd": budget_usd, "roles": roles},
         actor="Scheduler", verb="started")
    return row["id"]


def finish_bundle(conn, bundle_id: str, status: str, error: str | None, *, failed_at: str | None = None) -> None:
    """Close a bundle: run_bundles.cost_usd is the cache of the ledger sum
    over the bundle's rows (null when nothing was priced)."""
    cached = conn.execute(
        """update run_bundles set status = %s, finished_at = now(), error = %s,
                  cost_usd = (select sum(cost_usd) from cost_ledger where bundle_id = %s) where id = %s returning cost_usd""",
        (status, error, bundle_id, bundle_id),
    ).fetchone()
    cost_usd = float(cached["cost_usd"]) if cached and cached["cost_usd"] is not None else None
    row = conn.execute(
        """select s.name, b.subject_id::text as sid, extract(epoch from (now() - b.started_at)) as duration_s,
                  (select count(distinct role) from runs where bundle_id = b.id and role not in ('contrarian', 'synthesis')) as roles,
                  (select count(*) from contrarian_attacks where bundle_id = b.id and verdict in ('refuted', 'weakened')) as upheld,
                  (select score_total from reports where bundle_id = b.id order by created_at desc limit 1) as score
           from run_bundles b left join subjects s on s.id = b.subject_id where b.id = %s""", (bundle_id,)).fetchone() or {}
    name = row.get("name") or "n/a"
    payload = {"status": status, "cost_usd": cost_usd, "error": (error or "")[:160],
               "subject_name": row.get("name"), "subject": name, "subject_id": row.get("sid"),
               "duration_s": float(row.get("duration_s") or 0), "roles": int(row.get("roles") or 0)}
    verb = None
    if status == "done":
        verb = "finished"
        payload["upheld"] = int(row.get("upheld") or 0)
        if row.get("score") is not None:
            payload["score"] = float(row["score"])
    elif status == "failed":
        verb = "errored"
        payload["failed_at"] = failed_at or ("synthesis" if (error or "").startswith("synthesis") else "research")
        payload["cause"] = (error or "")[:80]
        roles_cost = ledger_cost(conn, bundle_id=bundle_id, exclude_kinds=("synthesis",))
        failed_cost = ledger_cost(conn, bundle_id=bundle_id, kinds=("synthesis",)) if payload["failed_at"] == "synthesis" else None
        payload["roles_cost_usd"] = float(roles_cost) if roles_cost is not None else None
        payload["failed_cost_usd"] = float(failed_cost) if failed_cost is not None else None
    emit(conn, "bundle.finished", "bundle", bundle_id, payload, actor=f"Bundle #{bundle_id[:7]} on {name}", verb=verb)


def record_attack(conn, bundle_id: str, run_id: str, attack: dict[str, Any]) -> None:
    ev = attack.get("evidence") or {}
    conn.execute(
        """insert into contrarian_attacks (bundle_id, run_id, target_claim_id, attack, verdict, resolving_fact, evidence_claim_id)
           values (%s, %s, %s, %s, %s, %s, %s)""",
        (bundle_id, run_id, attack.get("target_claim_id"), attack.get("attack"), attack.get("verdict"),
         attack.get("resolving_fact"), ev.get("claim_id")),
    )


def record_snapshot(conn, run_id: str, url: str, content_hash: str, size: int, path: str) -> None:
    conn.execute(
        """
        insert into snapshots (hash, url, run_id, bytes, path) values (%s, %s, %s, %s, %s)
        on conflict (hash) do nothing
        """,
        (content_hash, url, run_id, size, path),
    )


def insert_report(conn, subject_id: str, run_id: str, report: dict[str, Any], bundle_id: str | None = None) -> str:
    row = conn.execute(
        """
        insert into reports (subject_id, run_id, bundle_id, summary, thesis, counter_thesis, confidence, unknowns, risks,
                             blocked_fetches, direction, horizon_days, valuation, claim_ids)
        values (%s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s) returning id::text
        """,
        (subject_id, run_id, bundle_id, report.get("summary"), report.get("thesis"), report.get("counter_thesis"),
         report.get("confidence"), json.dumps(report.get("unknowns", [])), json.dumps(report.get("risks", [])),
         json.dumps(report.get("blocked_fetches", [])), report.get("direction"), report.get("horizon_days"),
         json.dumps(report.get("valuation")) if report.get("valuation") is not None else None,
         [c.get("claim_id") for c in report.get("claims", []) if c.get("claim_id")]),
    ).fetchone()
    # No verb here: the Go scorer emits the synthesised row once the score exists,
    # so the tape shows one Synthesis line per report, with its number.
    emit(conn, "report.created", "report", row["id"], {"subject_id": subject_id, "subject_name": report.get("subject"),
                                                       "direction": report.get("direction"), "confidence": report.get("confidence"),
                                                       "horizon_days": report.get("horizon_days"), "bundle_id": bundle_id},
         actor="Synthesis")
    return row["id"]


def provider_usable(conn, provider: str) -> bool:
    row = conn.execute(
        "select available, cooldown_until, cooldown_kind from provider_status where provider = %s", (provider,)
    ).fetchone()
    if row is None:
        return True
    if row["available"]:
        return True
    if row.get("cooldown_kind") == "billing" and billing_released(conn, provider):
        mark_provider_available(conn, provider)
        return True
    until = row["cooldown_until"]
    if until is None:
        return False
    return conn.execute("select %s < now() as over", (until,)).fetchone()["over"]


def billing_released(conn, provider: str) -> bool:
    """A billing cooldown ends before its timer when the operator acts on the
    service after it began (the on and off switch or any edit of its card
    writes provider_settings.updated_at; Use it now releases it directly), or
    when a balance check newer than it says there is credit (DeepSeek's
    /user/balance, stored by the core's catalog refresh)."""
    row = conn.execute(
        """select s.updated_at > p.cooled_at as touched,
                  s.credit_at > p.cooled_at as checked, s.credit
           from provider_status p join provider_settings s on s.provider = p.provider
           where p.provider = %s and p.cooled_at is not null""", (provider,)).fetchone()
    if not row:
        return False
    if row["touched"]:
        return True
    if row["checked"]:
        return has_credit(row["credit"])
    return False


def has_credit(credit: Any) -> bool:
    """A stored balance check says the service can be used: available, and
    some balance above zero when balances are listed."""
    if isinstance(credit, str):
        try:
            credit = json.loads(credit)
        except json.JSONDecodeError:
            return False
    if not isinstance(credit, dict) or not credit.get("available"):
        return False
    balances = credit.get("balances") or []
    if not balances:
        return True
    for b in balances:
        try:
            if Decimal(str(b.get("total") or "0")) > 0:
                return True
        except Exception:
            continue
    return False


def cool_provider(conn, provider: str, error: str) -> str:
    """Cool a provider down for the class of its error and return the class:
    billing (out of credit or quota) waits long and is released by the
    operator or a balance check; a rate limit or an outage waits briefly."""
    from .models import COOLDOWN_MINUTES, outage_class
    kind = outage_class(error) or "outage"
    mark_provider_unavailable(conn, provider, error, COOLDOWN_MINUTES[kind], kind=kind)
    return kind


def mark_provider_unavailable(conn, provider: str, reason: str, minutes: int, *, kind: str = "outage") -> None:
    conn.execute(
        """
        insert into provider_status (provider, available, reason, cooldown_until, cooldown_kind, cooled_at, updated_at)
        values (%s, false, %s, now() + (%s || ' minutes')::interval, %s, now(), now())
        on conflict (provider) do update set available = false, reason = excluded.reason,
            cooldown_until = excluded.cooldown_until, cooldown_kind = excluded.cooldown_kind,
            cooled_at = excluded.cooled_at, updated_at = now()
        """,
        (provider, reason[:500], str(minutes), kind),
    )
    code, phrase = provider_error(reason)
    try:
        recent = conn.execute(
            "select count(*) from events where verb = 'cooled_down' and entity_id = %s and ts > now() - interval '1 hour'",
            (provider,)).fetchone()
        count = int(list(recent.values())[0]) + 1 if recent else 1
    except Exception:
        count = 1
    try:
        # jobs parked on this provider: a cooldown nothing waits on opens no
        # Needs you row (narration skill), and the core's queue reads the same
        waiting = conn.execute(
            "select count(*) as n from jobs where status = 'queued' and error ilike 'waiting:%%' and error ~* %s",
            (f"{provider}/[^:;]+: provider in cooldown",)).fetchone()
        held = int(waiting["n"]) if waiting else 0
    except Exception:
        held = 0
    emit(conn, "provider.cooldown", "provider", provider,
         {"available": False, "provider": provider, "minutes": minutes, "count": count, "code": code, "provider_message": phrase,
          "held": held, "reason": reason[:160], "cooldown_kind": kind}, actor=provider_name(provider), verb="cooled_down")


def mark_provider_available(conn, provider: str) -> None:
    row = conn.execute(
        """update provider_status set available = true, reason = null, cooldown_until = null, cooldown_kind = null,
                  cooled_at = null, updated_at = now()
           where provider = %s and available = false
           returning extract(epoch from (cooldown_until - now())) / 60 as early_min""",
        (provider,),
    ).fetchone()
    if row is None:
        return
    early = max(0, int(row.get("early_min") or 0))
    emit(conn, "provider.cooldown", "provider", provider, {"available": True, "provider": provider, "early_min": early},
         actor="Scheduler", verb="released")


# A job waiting on a provider is deferred, not attempted. Past this many
# deferrals in a row it is parked: still queued, with a plain reason, until a
# provider is released or switched on (unpark_jobs). 36 deferrals at the
# usual 20 minutes is twelve hours of waiting.
MAX_DEFERRALS = 36
PARK_DAYS = 30


def requeue_job(conn, job_id: str, minutes: int, reason: str) -> bool:
    """Defer a job: back to the queue after `minutes`, without counting an
    attempt. Returns True when this deferral parked it."""
    reason = reason[:400]
    row = conn.execute(
        """
        update jobs set status = 'queued', worker = null, deferrals = deferrals + 1,
               not_before = case when deferrals + 1 >= %s then now() + (%s || ' days')::interval
                                 else now() + (%s || ' minutes')::interval end,
               parked_at = case when deferrals + 1 >= %s then now() else null end,
               error = case when deferrals + 1 >= %s
                            then 'waiting: parked after ' || (deferrals + 1) || ' tries; it runs again when an AI service is released or switched on. Last reason: ' || %s
                            else %s end
        where id = %s returning parked_at is not null as parked
        """,
        (MAX_DEFERRALS, str(PARK_DAYS), str(minutes), MAX_DEFERRALS, MAX_DEFERRALS,
         reason.removeprefix("waiting: "), reason, job_id),
    ).fetchone()
    return bool(row and row["parked"])


def park_job(conn, job_id: str, reason: str) -> None:
    """Park a job at once (out of credit: nothing changes until the
    operator tops up). It stays queued with a plain reason and returns to the
    queue when a provider is released or switched on (unpark_jobs), without
    counting an attempt."""
    conn.execute(
        """update jobs set status = 'queued', worker = null, deferrals = deferrals + 1,
                  not_before = now() + (%s || ' days')::interval, parked_at = now(),
                  error = %s
           where id = %s""",
        (str(PARK_DAYS), ("waiting: parked; it runs again when an AI service is released or switched on. Reason: "
                          + reason.removeprefix("waiting: "))[:500], job_id))


def resumable_bundle(conn, job_id: str, versions: dict[str, str]) -> tuple[str | None, dict[str, dict[str, Any]]]:
    """The job's latest unfinished bundle and, per role, the run in it that
    finished with a report, when that run was made by the agent version in
    force now. A retried job resumes this bundle and runs only the roles
    missing from the map, instead of paying again for the ones that
    finished. (None, {}) when the job has no bundle to resume."""
    b = conn.execute(
        """select id::text from run_bundles where job_id = %s and status <> 'done'
           order by started_at desc limit 1""", (job_id,)).fetchone()
    if not b:
        return None, {}
    done: dict[str, dict[str, Any]] = {}
    for r in conn.execute(
            """select id::text as run_id, role, agent_version, report from runs
               where bundle_id = %s and status = 'done' and report is not null and role is not null
               order by finished_at""", (b["id"],)).fetchall():
        if versions.get(r["role"]) and r["agent_version"] != versions[r["role"]]:
            continue
        done[r["role"]] = r
    return b["id"], done


def reopen_bundle(conn, bundle_id: str) -> None:
    conn.execute("update run_bundles set status = 'running', finished_at = null, error = null where id = %s", (bundle_id,))


def unpark_jobs(conn) -> int:
    """Return parked jobs to the queue once something changed after they
    were parked: a provider released (or its cooldown ended) or a service
    switched on or edited. Their deferral count starts again."""
    rows = conn.execute(
        """
        update jobs j set not_before = now(), parked_at = null, deferrals = 0,
               error = 'waiting: back in the queue after an AI service came back'
        where j.status = 'queued' and j.parked_at is not null
          and (exists (select 1 from provider_status p where p.available and p.updated_at > j.parked_at)
               or exists (select 1 from provider_status p where not p.available and p.cooldown_until is not null
                          and p.cooldown_until <= now() and p.cooldown_until > j.parked_at)
               or exists (select 1 from provider_settings s where s.enabled and s.updated_at > j.parked_at))
        returning j.id
        """).fetchall()
    return len(rows)


def model_policy_override(conn):
    """Legacy: the settings row the console wrote before 0016. The worker
    now reads model_policy_versions through live.load."""
    row = conn.execute("select value from settings where key = 'model_policy'").fetchone()
    return row["value"] if row else None


VERBS = frozenset({
    "sighted", "passed_gate", "failed_gate", "scouted", "started", "finished", "attacked", "synthesised",
    "promoted", "vetoed", "cooled_down", "released", "retried", "errored", "cancelled", "topped_up",
    "stopped", "resumed",
    # the workflow verbs, migration 0023
    "gated", "approved", "rejected", "proposed", "paused", "opened_pr",
    # the queue verb, migration 0029: the user moved a queued job
    "reordered",
    # migration 0031: a restart stopped a job and it went back in line
    "interrupted",
    # migration 0040: a stage moved to another AI service after a cap
    "switched",
})

PROVIDER_NAMES = {"anthropic": "Anthropic", "deepseek": "DeepSeek", "google": "Google"}


def provider_name(provider: str | None) -> str:
    """The provider as the operator names it in policy, capitalised for a sentence."""
    if not provider:
        return "n/a"
    return PROVIDER_NAMES.get(provider.lower(), provider[:1].upper() + provider[1:])


def role_title(role: str | None) -> str:
    """"project_researcher" to "Project researcher"; no role is Mandate default."""
    if not role:
        return "mandate"
    words = role.replace("_", " ").strip()
    return words[:1].upper() + words[1:]


_STATUS_CODE = re.compile(r"\b([45]\d\d)\b")
_MESSAGE = re.compile(r'"message"\s*:\s*"([^"]+)"')


def provider_error(err: str) -> tuple[int, str]:
    """The status code and the provider's own phrase from an error string,
    so a row never shows a bare code."""
    err = err or ""
    m = _STATUS_CODE.search(err)
    code = int(m.group(1)) if m else 0
    m = _MESSAGE.search(err)
    if m:
        phrase = m.group(1)
    elif code:
        phrase = err.split(str(code), 1)[1]
    else:
        phrase = err
    phrase = phrase.strip(" :").split(". ")[0].strip()
    return code, phrase[:80]


def emit(conn, topic: str, entity: str, entity_id: str, payload: dict[str, Any] | None = None, *,
         actor: str = "mandate", verb: str | None = None) -> None:
    """One Mandate event for the Tape: who did it (actor) and which closed-enum
    verb it is (verb, or None for a routing-only event). Never raises."""
    if verb is not None and verb not in VERBS:
        verb = None
    try:
        # its own savepoint, so a failed insert never aborts a caller's transaction
        tx = getattr(conn, "transaction", None)
        with (tx() if callable(tx) else nullcontext()):
            conn.execute("insert into events (topic, entity, entity_id, payload, actor, verb) values (%s, %s, %s, %s, %s, %s)",
                         (topic, entity, str(entity_id), json.dumps(payload or {}, default=str), actor or "mandate", verb))
    except Exception:
        pass
