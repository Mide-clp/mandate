"""Stage runs for the Go workflow engine.

The core's driver dispatches every agent and model_call stage as a jobs row
of kind `stage`. jobs.subject carries the stage payload:

    {"agent": "<registry name>", "runner": "agentic|single_shot",
     "subject": {...} | null, "subject_id": "<uuid>" | null, "name": "...",
     "input": {"workflow", "workflow_run_id", "stage", "stage_run_id", "attempt",
               "fan_index", "tools": [...], "budget_usd": n, "depends": {...},
               "output": {"required": [...], "validate": "..."}, "proposal": {...}}}

This module loads the agent registry, runs the named agent with the stage
input, validates the output against the agent's schema and the stage's
required keys, and writes it to runs.report through db.finish_run, which
also closes the job. The core polls the job, reads runs.report and copies it
into the stage output after its own validation. Nothing here decides what
runs next: that is the core's state machine.

Dispatch line for main.py, next to the other kinds:

    elif job.get("kind") == "stage":
        from .stages import run_stage
        await run_stage(conn, job)
"""
from __future__ import annotations

import json
import logging
import os
from typing import Any

from . import calls, db, live
from .agents import AgentSpec, load_registry
from .claims import claim_ids_in, drop_unknown_claims
from .config import SETTINGS
from .hooks import Audit
from .loops import ledger_sink, LedgerRow, tag
from .loops import claude_sdk as sdk_loop
from .loops import native as native_loop
from .models import ProviderUnavailable, choose, is_provider_outage, load_policy, policy_from_db_value
from .oneshot import OneShotError, complete
from .schemas import SCHEMAS, json_schema
from .tools import ToolContext

log = logging.getLogger("worker.stages")
JOB_RETRY_MINUTES = 20
LEDGER_KINDS = ("project", "social", "narrative", "onchain", "contrarian", "synthesis", "scout")
EVIDENCE_ROLES = ("project", "social", "narrative", "onchain", "contrarian")


class StageError(Exception):
    """A stage that cannot run; the job fails with this message."""


def _payload(job: dict[str, Any]) -> dict[str, Any]:
    raw = job.get("subject")
    if isinstance(raw, str):
        raw = json.loads(raw)
    if not isinstance(raw, dict) or not raw.get("agent"):
        raise StageError("stage job carries no agent")
    return raw


CRYPTO_KINDS = ("coin", "token", "memecoin", "protocol", "project")


def crypto_card(conn, market: str, subject: dict[str, Any], subject_id: str | None) -> str:
    """CoinMarketCap's card for a crypto deep dive (the core's tables; no
    network), or "" for a stock, a theme or a coin with no match. Both deep
    dive paths use it: the bundle (pipeline.run_bundle) and these stages."""
    if market != "crypto" or (subject.get("kind") or "coin") not in CRYPTO_KINDS or conn is None:
        return ""
    try:
        from .facts import cmc
        return cmc.asset_card(conn, subject_id=subject_id)
    except Exception as exc:  # the card is context, never a reason to fail the stage
        log.warning("asset card for %s: %r", subject_id, exc)
        return ""


def _asset_card(conn, spec: AgentSpec, payload: dict[str, Any], subject_id: str | None) -> str:
    return crypto_card(conn, spec.market, payload.get("subject") or {}, subject_id)


def _task_text(spec: AgentSpec, payload: dict[str, Any], run_dir, card: str = "") -> str:
    """The user turn: the subject, the stage's dependencies from the run
    state, and the output contract. The agent's own prompt is its system
    prompt, as in the bundle pipeline."""
    inp = payload.get("input") or {}
    subject = payload.get("subject") or {}
    lines = [f"Workflow {inp.get('workflow')} stage {inp.get('stage')} (attempt {inp.get('attempt', 1)})."]
    if subject:
        name = subject.get("name") or subject.get("identifier") or "the subject"
        lines += [
            f"Subject: {name} (kind: {subject.get('kind', 'project')}).",
            f"Chain: {subject.get('chain') or 'unknown'}. Identifier: {subject.get('identifier') or 'none given'}.",
            f"Starting URL: {subject.get('url') or 'none given'}.",
        ]
        if card:
            lines.append(card)
    lines.append(f"Your role: {spec.role}. Components you own: {', '.join(spec.components) or 'none'}.")
    if spec.runner == "agentic":
        lines.append(f"Your workspace is {run_dir}. Write evidence.jsonl as you go.")
    if inp.get("proposal"):
        lines.append("The proposal this run works on: " + json.dumps(inp["proposal"], default=str))
    deps = inp.get("depends") or {}
    if deps:
        lines.append("Outputs of the stages this one depends on, as JSON:")
        lines.append(json.dumps(deps, default=str)[:60000])
    req = (inp.get("output") or {}).get("required") or []
    if req:
        lines.append("Your output must contain the keys: " + ", ".join(req) + ".")
    return "\n".join(lines)


def _validate(spec: AgentSpec, payload: dict[str, Any], output: dict[str, Any] | None) -> dict[str, Any]:
    if output is None:
        raise ValueError("agent returned no output")
    model = SCHEMAS.get(spec.output_schema)
    if model is not None:
        output = model.model_validate(output).model_dump()
    req = ((payload.get("input") or {}).get("output") or {}).get("required") or []
    missing = [k for k in req if k not in output]
    if missing:
        raise ValueError("output lacks required keys: " + ", ".join(missing))
    return output


def _owned_claims(spec: AgentSpec, output: dict[str, Any]) -> list[dict[str, Any]]:
    claims = output.get("claims") or output.get("new_risk_claims") or []
    return [c for c in claims if c.get("component") in spec.components]


def _allowed_tools(spec: AgentSpec, payload: dict[str, Any]) -> tuple[str, ...]:
    """The agent's tools narrowed to the stage's allowlist: a stage can take
    tools away from an agent, never add them."""
    allow = (payload.get("input") or {}).get("tools")
    if allow is None:
        return spec.tools
    allowed = {str(t).lower() for t in allow}
    return tuple(t for t in spec.tools if t.lower() in allowed)


def check_report_claims(spec: AgentSpec, payload: dict[str, Any], report: dict[str, Any]) -> list[str]:
    """The synthesis claim check on the workflow path, as run_bundle does
    it: a Report may cite only claims the stages it depends on produced
    (every claim_id in input.depends). Unknown ones are dropped and named in
    unknowns. Other outputs are left alone."""
    if spec.output_schema != "Report":
        return []
    known = claim_ids_in((payload.get("input") or {}).get("depends") or {})
    return drop_unknown_claims(report, known)


async def run_stage(conn, job: dict[str, Any]) -> None:
    job_id = job["id"]
    try:
        payload = _payload(job)
        registry = load_registry()
        spec = registry.get(payload["agent"])
        if spec is None:
            raise StageError(f"unknown agent {payload['agent']!r}; add worker/agents/{payload['agent']}.yaml")
    except (StageError, ValueError) as exc:
        conn.execute("update jobs set status = 'failed', finished_at = now(), error = %s where id = %s", (str(exc)[:500], job_id))
        return

    subject = payload.get("subject") or {}
    subject_id = payload.get("subject_id") or None
    if subject and not subject_id:
        subject_id = db.upsert_subject(conn, subject)
    inp = payload.get("input") or {}
    budget = float(inp.get("budget_usd") or 0) or round(SETTINGS.run_budget_usd * spec.budget_share, 2)
    policy, kw = live.resolution(conn)
    try:
        choice = choose(spec.task_class, policy, **kw)
    except ProviderUnavailable as exc:
        db.requeue_job(conn, job_id, JOB_RETRY_MINUTES, f"waiting: {exc}"[:500])
        return

    single = spec.runner == "single_shot" or payload.get("runner") == "single_shot"
    loop = "single_shot" if single else ("claude_sdk" if choice.provider == "anthropic" else "native")
    run_id = db.start_run(conn, job_id, choice.model, spec.agent_version, subject_id, role=spec.name,
                          provider=choice.provider, loop=loop)
    run_dir = SETTINGS.workspace / "runs" / run_id
    run_dir.mkdir(parents=True, exist_ok=True)
    task = _task_text(spec, payload, run_dir, card=_asset_card(conn, spec, payload, subject_id))
    kind = spec.name if spec.name in LEDGER_KINDS else "other"

    output: dict[str, Any] | None = None
    error: str | None = None
    rows: list[LedgerRow] = []
    turns = 1
    snaps: dict[str, str] = {}
    with ledger_sink(conn, run_id, kind):  # rows land in cost_ledger as each call returns
        if single:
            try:
                # each call has the stage role's limit, and every try fits in the stage's own wall clock
                raw, rows = complete(choice, spec.system_prompt, task, max_tokens=8000, role="stage",
                                     deadline=calls.Deadline(float(spec.wall_seconds)),
                                     schema=json_schema(spec.output_schema) if spec.output_schema in SCHEMAS else None, kind=kind)
                output = raw
            except OneShotError as exc:
                rows = list(getattr(exc, "rows", []))
                error = f"OneShotError: {str(exc)[:1500]}"
                if is_provider_outage(error):
                    db.cool_provider(conn, choice.provider, error)
            turns = len(rows) or 1
        else:
            audit = Audit(run_id, run_dir, conn)
            if choice.provider == "anthropic":
                sctx = ToolContext(run_id, run_dir, conn, SETTINGS.allowed_domains, snapshots=audit.snapshots, market=spec.market)
                res = await sdk_loop.run(choice.model, spec.system_prompt, task, spec.output_schema, run_dir, audit,
                                         max_turns=spec.max_turns, wall_seconds=spec.wall_seconds, budget_usd=budget, role=spec.name,
                                         ctx=sctx, tools=_allowed_tools(spec, payload))
                snaps = audit.snapshots
            else:
                ctx = ToolContext(run_id, run_dir, conn, SETTINGS.allowed_domains, replay=os.environ.get("MANDATE_RESEARCH_REPLAY") == "1", snapshots={}, market=spec.market)
                res = await native_loop.run(choice, spec.system_prompt, task, _allowed_tools(spec, payload), spec.output_schema, ctx,
                                            max_turns=spec.max_turns, wall_seconds=spec.wall_seconds, budget_usd=budget, audit=audit,
                                            role=spec.name)
                snaps = ctx.snapshots or {}
            # a partial report (the session stopped short and kept its
            # evidence) is a finished stage, flagged partial in the output
            output, error, rows, turns = res.output, (None if res.ok else res.error), list(res.rows), res.turns
            tag(rows, kind)
            if error and is_provider_outage(error):
                db.cool_provider(conn, choice.provider, error)

    report: dict[str, Any] | None = None
    if error is None:
        try:
            report = _validate(spec, payload, output)
        except ValueError as exc:
            error = f"output failed validation: {str(exc)[:1500]}"
    if report is not None:
        check_report_claims(spec, payload, report)
    if report is not None:
        (run_dir / "output.json").write_text(json.dumps(report, indent=2, default=str))
        if spec.name in EVIDENCE_ROLES and subject_id:
            clean = {k: v for k, v in subject.items() if not str(k).startswith("_")}
            db.record_evidence(conn, run_id, clean, _owned_claims(spec, report), subject_id, snaps, role=spec.name)
    db.finish_run(conn, run_id, job_id, "done" if report is not None else "failed", rows, turns, report, error,
                  job_status="done" if report is not None else "failed")
