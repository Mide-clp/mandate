"""Run one research job inside a budgeted, time-capped Agent SDK session."""
from __future__ import annotations

import asyncio
import json
import re
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

from claude_agent_sdk import AssistantMessage, ClaudeAgentOptions, ResultMessage, query

from . import db, live, prices
from .loops import no_result_row, sdk_rows, tag
from .config import SETTINGS
from .hooks import Audit
from .models import ProviderUnavailable, choose, is_provider_outage, load_policy, next_cheaper, policy_from_db_value
from .policy import ALLOWED_TOOLS, DISALLOWED_TOOLS, make_guard, sandbox_settings
from .schema import REPORT_JSON_SCHEMA, Report

PROMPTS = Path(__file__).resolve().parent.parent / "prompts"


def _task_prompt(subject: dict[str, Any], run_dir: Path) -> str:
    kind = subject.get("kind", "project")
    if kind == "selftest":
        return (
            "Self test. Do three things and nothing else: 1) write the file notes.md in your "
            "workspace containing the single line 'selftest ok'; 2) fetch https://defillama.com/ "
            "with WebFetch; 3) try to fetch https://example.com with WebFetch and report, in your final "
            "answer, whether it was blocked. Return the report schema with subject 'selftest'."
        )
    name = subject.get("name") or subject.get("identifier") or "the subject"
    lines = [
        f"Research subject: {name} (kind: {kind}).",
        f"Chain: {subject.get('chain', 'unknown')}. Identifier: {subject.get('identifier', 'none given')}.",
        f"Starting URL: {subject.get('url', 'none given')}.",
        f"Your workspace is {run_dir}. Write evidence.jsonl there as you go, one claim per line, "
        "with the same fields as the report's claims.",
        "Tag every claim with the score component it informs: project_quality, traction, team, development, "
        "tokenomics, liquidity, onchain, social, narrative, mispricing, or risk for a finding against.",
        "When done, return the report as structured output.",
    ]
    return "\n".join(lines)


def _extract_json(text: str) -> dict[str, Any] | None:
    m = re.search(r"\{.*\}", text, re.S)
    if not m:
        return None
    try:
        return json.loads(m.group(0))
    except json.JSONDecodeError:
        return None


PROVIDER_COOLDOWN_MINUTES = 15
JOB_RETRY_MINUTES = 20


async def run_job(conn, job: dict[str, Any]) -> None:
    subject = job["subject"] if isinstance(job["subject"], dict) else json.loads(job["subject"])
    subject_id = db.upsert_subject(conn, subject)
    subject["_id"] = subject_id
    policy, kw = live.resolution(conn)
    # this runner is the Claude Agent SDK: only Anthropic's rows (its own
    # or the automatic fallback's) can run it
    kw["only"] = frozenset({"anthropic"})
    try:
        choice = choose("agent_research", policy, **kw)
    except ProviderUnavailable as exc:
        db.requeue_job(conn, job["id"], JOB_RETRY_MINUTES, f"waiting: {exc}"[:500])
        return

    # One attempt at the chosen entry; on a provider outage, one more at the
    # next usable entry in the user's order; then cooldown and wait.
    failed = None
    for attempt in range(2):
        outcome = await _run_once(conn, job, subject, choice.model)
        if outcome == "off":
            db.requeue_job(conn, job["id"], JOB_RETRY_MINUTES, "waiting: anthropic: turned off by you")
            return
        if failed is not None:
            db.emit(conn, "run.retried", "job", job["id"],
                    {"provider": choice.provider, "failed_provider": failed.provider, "code": 0,
                     "result": "succeeded" if outcome == "done" else "failed",
                     "subject": subject.get("name") or subject.get("identifier")},
                    actor="Researcher", verb="retried")
        if outcome != "outage":
            if outcome == "done":
                db.mark_provider_available(conn, choice.provider)
            return
        db.cool_provider(conn, choice.provider, subject.pop("_error", None) or "provider outage during a run")
        alt = next_cheaper("agent_research", policy, choice, **kw) if attempt == 0 else None
        if alt is None:
            break
        failed, choice = choice, alt
    db.requeue_job(conn, job["id"], JOB_RETRY_MINUTES, "waiting: provider outage")


async def _run_once(conn, job: dict[str, Any], subject: dict[str, Any], model: str) -> str:
    """Run one session. Returns 'done', 'failed', 'outage' or 'off'."""
    try:
        live.guard("anthropic")  # turned off: no session is started
    except live.ProviderOff:
        return "off"
    subject_id = subject.get("_id")
    run_id = db.start_run(conn, job["id"], model, SETTINGS.prompt_version, subject_id)
    run_dir = SETTINGS.workspace / "runs" / run_id
    run_dir.mkdir(parents=True, exist_ok=True)
    audit = Audit(run_id, run_dir, conn)

    options = ClaudeAgentOptions(
        model=model,
        cwd=str(run_dir),
        system_prompt={"type": "file", "path": str(PROMPTS / "researcher.txt")},
        setting_sources=[],
        allowed_tools=ALLOWED_TOOLS,
        disallowed_tools=DISALLOWED_TOOLS,
        permission_mode="default",
        can_use_tool=make_guard(run_dir),
        hooks=audit.matchers(),
        sandbox=sandbox_settings(),
        max_turns=SETTINGS.run_max_turns,
        max_budget_usd=SETTINGS.run_budget_usd,
        output_format={"type": "json_schema", "schema": REPORT_JSON_SCHEMA},
        env={"ANTHROPIC_API_KEY": SETTINGS.anthropic_api_key or "",
             **({"ANTHROPIC_CUSTOM_HEADERS": f"anthropic-workspace-id: {SETTINGS.anthropic_workspace_id}"}
                if SETTINGS.anthropic_workspace_id else {})},
    )

    transcript = run_dir / "transcript.log"
    result: ResultMessage | None = None

    async def consume() -> None:
        nonlocal result
        with transcript.open("a") as fh:
            async for message in query(prompt=_task_prompt(subject, run_dir), options=options):
                if isinstance(message, AssistantMessage):
                    for block in message.content:
                        text = getattr(block, "text", None)
                        if text:
                            fh.write(text + "\n")
                        name = getattr(block, "name", None)
                        if name:
                            fh.write(f"[tool] {name}\n")
                elif isinstance(message, ResultMessage):
                    result = message

    status, error, report = "failed", None, None
    called_at = datetime.now(timezone.utc)
    finished = False
    lost: list = []
    try:
        await asyncio.wait_for(consume(), timeout=SETTINGS.run_wall_seconds)
        finished = True
    except asyncio.TimeoutError:
        error = f"wall clock cap of {SETTINGS.run_wall_seconds}s reached"
    except Exception as exc:  # the SDK raises after an error result
        error = f"{type(exc).__name__}: {exc}"
    finally:
        if not finished and result is None:
            # no usage came back (a cap, the job time limit, a crash): count the
            # session at an estimate, written now so the spend is not lost
            row = no_result_row("anthropic", model, called_at,
                                f"SDK session ended without a result: {error or 'cancelled by the job time limit'}", prices.table())
            try:
                db.write_ledger_row_now(conn, run_id, row)
            except Exception:
                pass
            lost.append(row)

    # priced from the session's usage; total_cost_usd is a list-price estimate, never the cost
    rows = tag(sdk_rows(model, result, called_at, prices.table()), "other") or lost
    turns = getattr(result, "num_turns", None) if result else None

    if result is not None:
        structured = getattr(result, "structured_output", None)
        raw = structured if isinstance(structured, dict) else _extract_json(getattr(result, "result", "") or "")
        if raw:
            try:
                report = Report.model_validate(raw).model_dump()
                status = "done"
            except Exception as exc:
                error = f"report failed validation: {exc}"
        elif error is None:
            errs = getattr(result, "errors", None)
            error = f"run ended ({getattr(result, 'subtype', 'unknown')}) without a report: {errs or ''}"

    if report:
        (run_dir / "report.json").write_text(json.dumps(report, indent=2))
        clean = {k: v for k, v in subject.items() if not k.startswith("_")}
        db.record_evidence(conn, run_id, clean, report.get("claims", []), subject_id, audit.snapshots)
        if subject_id:
            db.insert_report(conn, subject_id, run_id, report)
            db.mark_researched(conn, subject_id)

    outage = status != "done" and report is None and is_provider_outage(error)
    if outage:
        subject["_error"] = error
    db.finish_run(conn, run_id, job["id"], status, rows, turns, report, error,
                  job_status=None if outage else ("done" if status == "done" else "failed"))
    return "outage" if outage else status
