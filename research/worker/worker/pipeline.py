"""The research bundle: four researchers in parallel, each on the provider
your policy picks, then the Contrarian on their evidence, then Synthesis with
no network. Every role is its own run row; claims outside a role's components
are dropped; the report may only cite bundle claims."""
from __future__ import annotations

import asyncio
import json
import os
import re
from pathlib import Path
from typing import Any

from . import db, live, shutdown
from .agents import ALL_RESEARCHERS, RESEARCHERS, AgentSpec, bundle_roles, load_registry, market_of
from .claims import drop_unknown_claims
from .config import SETTINGS
from .hooks import Audit
from .loops import LedgerRow, LoopResult, ledger_sink, tag
from .loops import claude_sdk as sdk_loop
from .loops import native as native_loop
from .models import ProviderUnavailable, choose, is_provider_outage, load_policy, outage_class, policy_from_db_value
from .oneshot import OneShotError, complete
from .schemas import Report, json_schema
from .tools import ToolContext

def researchers(market: str = "crypto") -> tuple[str, ...]:
    """The researchers on a case: a crypto case's as the operator set them
    (research_roles), in the registry's order; a stock's are always the four
    equity researchers (research_roles names crypto roles)."""
    if market == "equity":
        return bundle_roles("equity")[0]
    chosen = set(live.CURRENT.research_roles or RESEARCHERS)
    roles = tuple(r for r in RESEARCHERS if r in chosen)
    return roles or RESEARCHERS
JOB_RETRY_MINUTES = 20
LEDGER_KINDS = ("project", "social", "narrative", "onchain", "contrarian", "synthesis", "business", "fundamentals", "ownership", "news")
# The equity Contrarian and Synthesis bill as their crypto counterparts.
LEDGER_ALIASES = {"contrarian_equity": "contrarian", "synthesis_equity": "synthesis"}


def ledger_kind(name: str) -> str:
    name = LEDGER_ALIASES.get(name, name)
    return name if name in LEDGER_KINDS else "other"


def stock_lines(subject: dict[str, Any]) -> list[str]:
    """A stock's identity lines for the task text: exchange, ticker and CIK,
    sector, from the subject (migration 0036: chain is the MIC, meta the
    resolver's block)."""
    meta = subject.get("_meta") or subject.get("meta") or {}
    ticker = (subject.get("identifier") or subject.get("symbol") or "").upper()
    exch = meta.get("exchange") or ""
    mic = subject.get("chain") or ""
    venue = f"{exch} ({mic})" if exch and mic else exch or mic or "not resolved yet"
    cik = f" (SEC CIK {meta['cik']})" if meta.get("cik") else " (CIK not resolved yet: company_profile finds it)"
    lines = [f"Exchange: {venue}. Ticker: {ticker}{cik}."]
    sector = ", ".join(x for x in (meta.get("sector"), meta.get("industry")) if x) or meta.get("sic_description")
    if sector:
        lines.append(f"Sector: {sector}.")
    lines.append("Typed data tools: SEC EDGAR filings, XBRL fundamentals, Form 4 insiders and 13D/G holders for any US filer; "
                 "FMP profile for sector and industry; the price from Yahoo's chart (unofficial), or FMP's end of day history when Yahoo has none.")
    return lines


def _task_text(subject: dict[str, Any], spec: AgentSpec, run_dir: Path, extra: str = "") -> str:
    name = subject.get("name") or subject.get("identifier") or "the subject"
    stock = market_of(subject) == "equity"
    lines = [f"Research subject: {name} (kind: {subject.get('kind', 'project')})."]
    if stock:
        lines += stock_lines(subject)
    else:
        lines.append(f"Chain: {subject.get('chain') or 'unknown'}. Identifier: {subject.get('identifier') or 'none given'}.")
    lines += [
        f"Starting URL: {subject.get('url') or 'none given'}.",
        f"Your role: {spec.role}. Components you own: {', '.join(spec.components) or 'none'}.",
        f"Your workspace is {run_dir}. Write questions.md first and evidence.jsonl as you go.",
    ]
    if spec.runner == "agentic" and not stock:
        from .data import coverage_note
        lines.append(coverage_note(subject.get("chain")))
    if subject.get("research_questions"):
        lines.append("Questions the Scout raised: " + "; ".join(subject["research_questions"]))
    if extra:
        lines.append(extra)
    return "\n".join(lines)


async def _run_role(conn, bundle_id: str, job_id: str, subject: dict[str, Any], subject_id: str | None, spec: AgentSpec,
                    policy, share_left: float, extra: str = "",
                    files: dict[str, str] | None = None) -> tuple[str, LoopResult, dict[str, str]]:
    """Returns (run_id, result, snapshots url->hash).

    files are written into the session's own run directory before it
    starts (name -> text): the only place workspace_read and the SDK guard
    let a role read. The devil's advocate gets the bundle's claims this way.

    A session whose AI service reaches its own cap mid dive (the native
    loop checks before every turn) stops there; the role then moves to the
    next service in the step's chain with room (its list, then the
    automatic fallback, worker/fallback.py) as a new session that starts
    from the evidence the stopped one recorded, with what is left of the
    role's budget. Each session is its own run row with its own model and
    ledger rows, so the transcript and the ledger say which model ran each
    part. With no service left the role ends with the cap error and the
    bundle waits (provider_stop)."""
    from .fallback import CAP_STOP, model_name
    budget = role_budget(spec)
    kind = ledger_kind(spec.name)
    carried: Path | None = None       # the stopped session's run directory
    moved_from: tuple[str, str] | None = None
    spent = 0.0
    run_id, res, snaps = "", LoopResult(None, 0, "not run"), {}
    refused: set[str] = set()   # models that answered "high demand" in this role
    for attempt in range(3):
        _, kw = live.resolution(conn)
        try:
            # a model that refused is left out; the step's next model runs
            mine = {**policy, spec.task_class: [c for c in policy.get(spec.task_class, []) if c.model not in refused]} if refused else policy
            choice = choose(spec.task_class, mine, **kw)
        except ProviderUnavailable:
            if attempt == 0:
                raise
            break   # no service left with room: the last session's cap error stands
        run_id = db.start_run(conn, job_id, choice.model, spec.agent_version, subject_id,
                              bundle_id=bundle_id, role=spec.name, provider=choice.provider,
                              loop="claude_sdk" if choice.provider == "anthropic" else "native")
        run_dir = SETTINGS.workspace / "runs" / run_id
        run_dir.mkdir(parents=True, exist_ok=True)
        for fname, text in (files or {}).items():
            (run_dir / fname).write_text(text)
        audit = Audit(run_id, run_dir, conn)
        task = _task_text(subject, spec, run_dir, extra)
        left = max(0.0, budget - spent)
        if carried is not None and moved_from is not None:
            n = _carry_evidence(carried, run_dir)
            note = (f"This session continues the {spec.name} role: an earlier session on {model_name(moved_from[1])} stopped when "
                    f"{moved_from[0]} reached its own daily cap. Its {n} recorded claim(s) are already in evidence.jsonl in your "
                    "workspace: build on them, do not record them again.")
            task += "\n" + note
            with (run_dir / "transcript.log").open("a") as fh:
                fh.write(f"[moved] {note}\n")
        # one ledger row per provider response, tagged with the role as its kind,
        # written as each call returns
        with ledger_sink(conn, run_id, kind):
            if choice.provider == "anthropic":
                ctx = ToolContext(run_id, run_dir, conn, SETTINGS.allowed_domains, snapshots=audit.snapshots, market=spec.market)
                res = await sdk_loop.run(choice.model, spec.system_prompt, task, spec.output_schema, run_dir, audit,
                                         max_turns=spec.max_turns, wall_seconds=spec.wall_seconds, budget_usd=left, role=spec.name,
                                         ctx=ctx, tools=spec.tools)
                snaps = audit.snapshots
            else:
                ctx = ToolContext(run_id, run_dir, conn, SETTINGS.allowed_domains, replay=os.environ.get("MANDATE_RESEARCH_REPLAY") == "1", snapshots={}, market=spec.market)
                res = await native_loop.run(choice, spec.system_prompt, task, spec.tools, spec.output_schema, ctx,
                                            max_turns=spec.max_turns, wall_seconds=spec.wall_seconds, budget_usd=left, audit=audit,
                                            role=spec.name)
                snaps = ctx.snapshots or {}
        if res.output is not None:
            (run_dir / "output.json").write_text(json.dumps(res.output, indent=2))
        busy = False
        if res.error and (res.hard_stop or res.output is None) and is_provider_outage(res.error):
            others = [c for c in policy.get(spec.task_class, []) if c.provider == choice.provider and c.model != choice.model and c.model not in refused]
            if others and _model_busy(res.error):
                # one model is overloaded, not the service: the next model of
                # the step's list takes the role now, and the service stays open
                refused.add(choice.model)
                busy = True
            else:
                db.cool_provider(conn, choice.provider, res.error)
        tag(res.rows, kind)
        capped = bool(res.hard_stop and res.error and CAP_STOP in res.error)
        error = res.error
        if capped:
            error = f"{choice.provider}: {CAP_STOP}; the role moves to the next AI service with room"
        # a partial report (built from the role's evidence after it stopped
        # short) is a finished role, flagged in the report itself; a session
        # stopped from outside keeps its partial report on a failed run
        db.finish_run(conn, run_id, None, "done" if res.ok else "failed", res.rows, res.turns, res.output, error)
        if busy:
            print(f"bundle {bundle_id}: role {spec.name}: {choice.model} is overloaded; the next model takes it", flush=True)
            continue
        if not capped:
            break
        spent += float(res.counted_usd)
        carried, moved_from = run_dir, (_name(choice.provider), choice.model)
        print(f"bundle {bundle_id}: role {spec.name} stopped, {choice.provider} reached its own cap; moving on", flush=True)
    return run_id, res, snaps


def _model_busy(error: str) -> bool:
    """A refusal that is about one model's load ("high demand", 503 or 529),
    not about the key, the account or the network."""
    e = error.lower()
    return "high demand" in e or " 503" in e or "overloaded" in e or " 529" in e


BUNDLE_EVIDENCE = "bundle_evidence.jsonl"
BRIEF_MAX_IDS = 120


def contrarian_brief(all_claims: dict[str, dict[str, Any]]) -> str:
    """The devil's advocate's pointer to the claims: the file in its own
    workspace, and the ids it may attack, so a target is never a guess."""
    ids = list(all_claims)
    shown = ", ".join(ids[:BRIEF_MAX_IDS]) + (f" and {len(ids) - BRIEF_MAX_IDS} more" if len(ids) > BRIEF_MAX_IDS else "")
    return (f"The bundle's {len(ids)} claims are in {BUNDLE_EVIDENCE} in your workspace (workspace_read path "
            f"\"{BUNDLE_EVIDENCE}\", one JSON claim a line). Attack them by claim_id; every target_claim_id must be one of: "
            f"{shown or 'none'}.")


def _name(provider: str) -> str:
    from .fallback import name
    return name(provider)


def _carry_evidence(src: Path, dst: Path) -> int:
    """Copy a stopped session's evidence (and its questions) into the next
    session's workspace; returns how many claims came over."""
    n = 0
    for f in ("evidence.jsonl", "questions.md"):
        p = src / f
        if p.exists():
            text = p.read_text()
            (dst / f).write_text(text)
            if f == "evidence.jsonl":
                n = len([ln for ln in text.splitlines() if ln.strip()])
    return n


def role_budget(spec: AgentSpec) -> float:
    """A role's budget: its share of the case budget, never above the per
    session budget."""
    share = round(live.CURRENT.bundle_budget_usd * spec.budget_share, 2)
    return min(share, live.CURRENT.run_budget_usd) if live.CURRENT.run_budget_usd else share


def provider_stop(conn, job_id: str, bundle_id: str, error: str, stage: str) -> bool:
    """A provider error ended a role: out of credit parks the job at once (a
    retry would only fail again until the operator tops up); a rate limit or
    an outage defers it briefly. Either way the bundle waits and the retry
    resumes it, re-running only the roles that did not finish. Returns False
    when the error is not the provider's."""
    from .fallback import CAP_STOP
    kind = outage_class(error)
    if kind is None and CAP_STOP in (error or ""):
        # every service with room is used up: the bundle waits, and the
        # claim skip (services.py) holds it until a cap or switch changes
        kind = "cap"
    if kind is None:
        return False
    db.finish_bundle(conn, bundle_id, "waiting", f"{stage}: {error}"[:500])
    if kind == "billing":
        db.park_job(conn, job_id, f"{stage}: {error}"[:400])
    else:
        db.requeue_job(conn, job_id, JOB_RETRY_MINUTES, f"waiting: {stage}: {error}"[:500])
    return True


def _for_synthesis(output: dict[str, Any]) -> dict[str, Any]:
    """A role report as Synthesis reads it: its claims are already in
    bundle_claims, so here they are named by claim_id only (the whole claim
    twice doubled the input)."""
    out = {k: v for k, v in output.items() if k not in ("claims", "new_risk_claims")}
    for k in ("claims", "new_risk_claims"):
        if isinstance(output.get(k), list):
            out[k + "_ids"] = [c.get("claim_id") for c in output[k] if isinstance(c, dict)]
    if not output.get("partial"):
        out.pop("partial", None)
        out.pop("stopped_because", None)
    return out


def _owned_claims(spec: AgentSpec, output: dict[str, Any]) -> list[dict[str, Any]]:
    claims = output.get("claims") or output.get("new_risk_claims") or []
    kept = [c for c in claims if c.get("component") in spec.components]
    return kept


def _subject_of(conn, job: dict[str, Any]) -> tuple[dict[str, Any], str]:
    """The job's subject and its id. A job queued for a subject (the
    watchlist, the re-research trigger) names it by subject_id, and the
    subject's current row wins over the job's copy: a stock's identity may
    have been resolved (exchange, legal name) after the job was queued, and
    upserting the old copy would make a second subject."""
    subject = job["subject"] if isinstance(job["subject"], dict) else json.loads(job["subject"])
    sid = job.get("subject_id")
    if sid:
        row = conn.execute("select id::text, kind, chain, identifier, name, url, symbol, meta from subjects where id = %s",
                           (str(sid),)).fetchone()
        if row:
            cur = {k: row[k] for k in ("kind", "chain", "identifier", "name", "url", "symbol") if row[k] is not None}
            merged = {**subject, **cur}
            if row["meta"]:
                merged["_meta"] = {k: v for k, v in dict(row["meta"]).items()
                                   if k in ("cik", "exchange", "sector", "industry", "sic", "sic_description", "legal_name")}
            return merged, row["id"]
    subject_id = db.upsert_subject(conn, subject)
    if market_of(subject) == "equity":
        row = conn.execute("select meta from subjects where id = %s", (subject_id,)).fetchone()
        if row and row["meta"]:
            subject = {**subject, "_meta": dict(row["meta"])}
    return subject, subject_id


async def _technicals(conn, job_id: str, bundle_id: str, subject: dict[str, Any], subject_id: str,
                      reused: dict[str, dict[str, Any]]) -> tuple[list[dict[str, Any]], str]:
    """A stock's technicals, in code: moving averages, the 52 week range,
    relative strength against SPY, ATR and dollar volume from the price
    history. Recorded as a run of their own (no model, no cost) whose claims
    join the bundle, so Synthesis can cite them; a retry reuses them."""
    from .data import equity
    if "technicals" in reused:
        rep = reused["technicals"]["report"] or {}
        return list(rep.get("claims") or []), rep.get("text") or ""
    ticker = (subject.get("identifier") or subject.get("symbol") or "").upper()
    run_id = db.start_run(conn, job_id, "code", "technicals-v1", subject_id, bundle_id=bundle_id, role="technicals",
                          provider="code", loop="code")
    run_dir = SETTINGS.workspace / "runs" / run_id
    run_dir.mkdir(parents=True, exist_ok=True)
    ctx = ToolContext(run_id, run_dir, conn, SETTINGS.allowed_domains, replay=os.environ.get("MANDATE_RESEARCH_REPLAY") == "1", snapshots={})
    tech, why = await equity.price_technicals(ctx, ticker)
    claims = equity.technical_claims(ticker, tech) if tech else []
    text = (f"Technicals computed in code ({equity.source_words(tech)}): " +
            json.dumps({k: (round(v, 4) if isinstance(v, float) else v) for k, v in tech.items() if k not in ("source_url", "retrieved_at", "source")})
            if tech else f"Technicals: not available ({why}).")
    if claims:
        db.record_evidence(conn, run_id, {k: v for k, v in subject.items() if not k.startswith("_")}, claims, subject_id,
                           ctx.snapshots, role="technicals")
    db.finish_run(conn, run_id, None, "done", [], 0, {"claims": claims, "text": text, "technicals": tech}, None if tech else why)
    return claims, text


async def _chain_facts(conn, job_id: str, bundle_id: str, subject: dict[str, Any], subject_id: str,
                       reused: dict[str, dict[str, Any]]) -> tuple[list[dict[str, Any]], str]:
    """A Solana coin's on-chain facts, in code (data/solana_facts.py): who
    can make more or freeze, how concentrated the holders are, the money in
    its pools and how much of its supply is out. Recorded as a run of their
    own (no model, no cost) whose claims join the dive, so the case against
    and the final review read them like any other evidence; a retry reuses
    them. Nothing for a subject that is not a Solana token."""
    from .data import solana_facts
    if solana_facts.ROLE in reused:
        rep = reused[solana_facts.ROLE]["report"] or {}
        return list(rep.get("claims") or []), rep.get("text") or ""
    if (subject.get("chain") or "").lower() != "solana" or subject.get("kind") != "token":
        return [], ""
    run_id = db.start_run(conn, job_id, "code", solana_facts.VERSION, subject_id, bundle_id=bundle_id, role=solana_facts.ROLE,
                          provider="code", loop="code")
    run_dir = SETTINGS.workspace / "runs" / run_id
    run_dir.mkdir(parents=True, exist_ok=True)
    ctx = ToolContext(run_id, run_dir, conn, SETTINGS.allowed_domains, replay=os.environ.get("MANDATE_RESEARCH_REPLAY") == "1", snapshots={})
    try:
        claims, text = await solana_facts.claims(ctx, subject)
    except Exception as exc:  # the dive goes on without them
        db.finish_run(conn, run_id, None, "failed", [], 0, None, f"{type(exc).__name__}: {exc}"[:300])
        return [], ""
    if claims:
        db.record_evidence(conn, run_id, {k: v for k, v in subject.items() if not k.startswith("_")}, claims, subject_id,
                           ctx.snapshots, role=solana_facts.ROLE)
    db.finish_run(conn, run_id, None, "done", [], 0, {"role": "onchain", "claims": claims, "text": text,
                                                     "summary": text or "No on-chain facts could be read."}, None)
    return claims, text


async def run_bundle(conn, job: dict[str, Any]) -> None:
    subject, subject_id = _subject_of(conn, job)
    registry = load_registry()
    policy, kw = live.resolution(conn)
    share_left = kw["share_left"]
    market = market_of(subject)
    roles = researchers(market)
    _, contrarian_name, synthesis_name = bundle_roles(market)

    # Everything must be resolvable before any money is spent.
    try:
        chosen = {name: choose(registry[name].task_class, policy, **kw) for name in (*roles, contrarian_name, synthesis_name)}
    except ProviderUnavailable as exc:
        db.requeue_job(conn, job["id"], JOB_RETRY_MINUTES, f"waiting: {exc}"[:500])
        return
    # A dearer service than the step's first (the fallback after a cap) is
    # priced at its own rates first: the deep dive must still fit what is
    # left of the research budget and the daily cap, else it waits.
    from . import services
    why = services.start_fit(policy, registry[roles[0]].task_class if roles else "agent_research",
                             chosen[roles[0]] if roles else None, live.CURRENT)
    if why:
        db.requeue_job(conn, job["id"], JOB_RETRY_MINUTES, f"waiting: research: {why}"[:500])
        return

    versions = {n: registry[n].agent_version for n in registry}
    # A retried job resumes its unfinished bundle: roles that already
    # finished with a report (by the agent version in force) are reused and
    # only the failed or missing ones run again, so no finished role is paid for
    # twice.
    bundle_id, reused = db.resumable_bundle(conn, job["id"], versions)
    if bundle_id:
        db.reopen_bundle(conn, bundle_id)
        if reused:
            print(f"bundle {bundle_id}: resumed, reusing {', '.join(sorted(reused))}", flush=True)
    else:
        bundle_id = db.start_bundle(conn, subject_id, job["id"], live.CURRENT.bundle_budget_usd, versions, roles=len(roles))
    clean = {k: v for k, v in subject.items() if not k.startswith("_")}
    if subject.get("_meta"):
        clean["meta"] = subject["_meta"]   # a stock's exchange, CIK and sector, for the task text and Synthesis
    all_claims: dict[str, dict[str, Any]] = {}
    role_outputs: dict[str, dict[str, Any]] = {}
    role_runs: dict[str, str] = {}

    to_run = [n for n in roles if n not in reused]
    # Capability check: a researcher none of whose data can be had for this
    # subject's chain is skipped with the reason recorded, at no model cost
    # (the coin is still researched by the others).
    from .data import capability_gap
    skipped: dict[str, str] = {}
    for n in list(to_run):
        gap = capability_gap(registry[n].data_needs, subject.get("chain"))
        if gap:
            skipped[n] = f"skipped: none of the data this role needs ({', '.join(registry[n].data_needs)}) is available: {gap}"
            db.record_skipped_run(conn, job["id"], bundle_id, subject_id, n, registry[n].agent_version, skipped[n])
            print(f"bundle {bundle_id}: role {n} {skipped[n]}", flush=True)
            to_run.remove(n)
    from .themes.research import block as theme_block
    from .stages import crypto_card
    theme_extra = theme_block(conn, subject, subject_id)
    # the CoinMarketCap card, as the workflow path has had it (stages.py)
    card = crypto_card(conn, market, subject, subject_id)
    # why this deep dive runs now and how the last call played out (code)
    from . import anchor as anchoring, research_context
    why = research_context.block(conn, job, subject_id)
    # a re-research is held to the research before it (worker.anchor)
    anchor = anchoring.load(conn, job, subject_id)
    why = "\n".join(x for x in (why, anchoring.lines(anchor)) if x)
    # the history card, for a validated asset only (worker.history; rule:
    # discoveries stay light), computed in code
    from . import history
    hist = history.safe_build(conn, subject_id, before=job.get("created_at"))
    if hist.reason:
        print(f"bundle {bundle_id}: history card ({hist.reason}), about {hist.tokens} tokens", flush=True)
    ana_text, base_rates = history.analogue_block(conn, subject_id) if hist.reason else ("", {})
    role_extra = "\n".join(x for x in (why, hist.text, card, theme_extra) if x)
    ran = await asyncio.gather(*[_run_role(conn, bundle_id, job["id"], clean, subject_id, registry[n], policy, share_left, role_extra)
                                 for n in to_run],
                               return_exceptions=True)
    by_role = dict(zip(to_run, ran))
    # A stop (shutdown.Interrupted) or the job's time limit in one role ends
    # the whole job, not that role; the roles that finished first record
    # their evidence below, so the retry can reuse them.
    halt: BaseException | None = None
    failures = 0
    stopped: str | None = None
    for name in roles:
        if name in skipped:
            continue
        if name in reused:
            # its evidence rows were recorded when it finished
            prior = reused[name]
            role_runs[name] = prior["run_id"]
            role_outputs[name] = prior["report"]
            for c in _owned_claims(registry[name], prior["report"]):
                all_claims[c["claim_id"]] = c
            continue
        res = by_role[name]
        if isinstance(res, BaseException) and not isinstance(res, Exception):
            halt = halt or res
            continue
        if isinstance(res, Exception):
            print(f"bundle {bundle_id}: role {name} crashed: {type(res).__name__}: {res}", flush=True)
            failures += 1
            continue
        run_id, result, snaps = res
        role_runs[name] = run_id
        if result.hard_stop and result.error and (outage_class(result.error) or "over its own cap" in result.error):
            stopped = stopped or result.error
        if not result.ok:
            failures += 1
            continue
        role_outputs[name] = result.output
        kept = _owned_claims(registry[name], result.output)
        db.record_evidence(conn, run_id, clean, kept, subject_id, snaps, role=name)
        for c in kept:
            all_claims[c["claim_id"]] = c
    if halt is not None:
        raise halt
    if stopped and provider_stop(conn, job["id"], bundle_id, stopped, "research"):
        return
    if failures > 1 or not all_claims:
        db.finish_bundle(conn, bundle_id, "failed", f"{failures} researcher(s) failed, {len(all_claims)} claims",
                         failed_at="research")
        conn.execute("update jobs set status = 'failed', finished_at = now(), error = %s where id = %s",
                     (f"bundle {bundle_id}: {failures} researchers failed", job["id"]))
        return

    shutdown.checkpoint()  # the worker is stopping: the researchers' work is kept for the retry
    tech_text = ""
    if market != "equity":
        chain_claims, chain_text = await _chain_facts(conn, job["id"], bundle_id, clean, subject_id, reused)
        for c in chain_claims:
            all_claims[c["claim_id"]] = c
        if chain_claims:
            tech_text = chain_text
            role_outputs["chainfacts"] = {"role": "onchain", "summary": chain_text, "claims": chain_claims}
    if market == "equity":
        tech_claims, tech_text = await _technicals(conn, job["id"], bundle_id, clean, subject_id, reused)
        for c in tech_claims:
            all_claims[c["claim_id"]] = c
    # Contrarian: the whole evidence table in its own workspace (its run
    # directory, the only place it may read), risk claims only. Outside that
    # directory, reads guess other paths and attacks name claim ids that do
    # not exist.
    spec = registry[contrarian_name]
    extra = contrarian_brief(all_claims)
    if tech_text:
        extra += " " + tech_text
    if role_extra:
        extra += "\n" + role_extra
    claims_file = {BUNDLE_EVIDENCE: "\n".join(json.dumps(c, default=str) for c in all_claims.values()) + "\n"}
    if contrarian_name in reused:
        run_id, contrarian_out, snaps = reused[contrarian_name]["run_id"], reused[contrarian_name]["report"], {}
        fresh = False
    else:
        run_id, cres, snaps = await _run_role(conn, bundle_id, job["id"], clean, subject_id, spec, policy, share_left, extra,
                                              files=claims_file)
        if cres.hard_stop and cres.error and provider_stop(conn, job["id"], bundle_id, cres.error, "contrarian"):
            return
        contrarian_out = cres.output if cres.ok else None
        fresh = True
    role_runs[contrarian_name] = run_id
    haircut = 0.0
    if contrarian_out:
        haircut = float(contrarian_out.get("confidence_haircut") or 0)
        kept = _owned_claims(spec, contrarian_out)
        if fresh:
            db.record_evidence(conn, run_id, clean, kept, subject_id, snaps, role="contrarian")
        for c in kept:
            all_claims[c["claim_id"]] = c
        for a in contrarian_out.get("attacks", []):
            ev = a.get("evidence")
            if ev and ev.get("claim_id"):
                all_claims[ev["claim_id"]] = ev
                if fresh:
                    db.record_evidence(conn, run_id, clean, [ev], subject_id, snaps, role="contrarian")
            if fresh:
                db.record_attack(conn, bundle_id, run_id, a)

    await synthesize(conn, bundle_id, job["id"], clean, subject_id, role_outputs, contrarian_out, all_claims, haircut, registry, policy,
                     share_left, skipped=skipped, synthesis_name=synthesis_name, extra=tech_text,
                     context={"why_now": why, "history_card": hist.text, "analogues": ana_text, "base_rates": base_rates,
                              "value_bases": value_bases_for(conn, subject_id)},
                     anchor=anchor)


def value_bases_for(conn, subject_id: str | None) -> dict[str, Any] | None:
    """A coin's value bases, computed in code (facts.value_bases); None for
    anything that is not a coin or token. Never raises."""
    if not subject_id:
        return None
    s = conn.execute("select kind, identifier, symbol, meta from subjects where id = %s", (subject_id,)).fetchone()
    if not s or s["kind"] not in ("token", "coin"):
        return None
    meta = s["meta"] if isinstance(s["meta"], dict) else json.loads(s["meta"] or "{}")
    from .facts import value_bases
    try:
        cid = meta.get("coingecko_id") or (s["identifier"] if s["kind"] == "coin" else "") or value_bases.resolve_id(s["identifier"] or "")
        return value_bases.build(cid or "", s["symbol"] or "")
    except Exception as exc:  # the final review still runs; it is told there is no basis
        print(f"value bases for {subject_id}: {type(exc).__name__}: {exc}", flush=True)
        return {"bases": [], "peers": [], "missing": ["Mandate could not read the figures to value it on"]}


def _unwrap_report(raw: dict[str, Any], subject_name: str) -> dict[str, Any]:
    """Tolerate the two shapes models produce instead of the Report: a wrapper
    with a report key, and a subject given as the subject object."""
    if "report" in raw and isinstance(raw["report"], dict) and "thesis" not in raw:
        raw = raw["report"]
    if isinstance(raw.get("subject"), dict):
        raw["subject"] = raw["subject"].get("name") or raw["subject"].get("identifier") or subject_name
    if not raw.get("subject"):
        raw["subject"] = subject_name
    val = raw.get("valuation")
    if isinstance(val, dict):
        mech = str(val.get("mechanism", "none")).strip().lower()
        if mech not in ("information", "attention", "liquidity", "time", "none"):
            val["mechanism"] = "none" if "none" in mech else next((m for m in ("information", "attention", "liquidity", "time") if m in mech), "none")
    if raw.get("direction") not in ("undervalued", "overvalued", "neutral"):
        raw["direction"] = "neutral"
    return raw


async def synthesize(conn, bundle_id: str, job_id: str, clean: dict[str, Any], subject_id: str | None,
                     role_outputs: dict[str, Any], contrarian_out: dict[str, Any] | None,
                     all_claims: dict[str, dict[str, Any]], haircut: float, registry, policy, share_left: float,
                     skipped: dict[str, str] | None = None, synthesis_name: str = "synthesis", extra: str = "",
                     context: dict[str, Any] | None = None, anchor: dict[str, Any] | None = None) -> None:
    """Synthesis: single shot, no network, bundle claims only. One retry that
    feeds the validation errors back to the model. A stock's runs the equity
    Synthesis (synthesis_equity) and validates against EquityReport.

    anchor (worker.anchor.load) is set for a re-research: the report is then
    held to the one before it. A changed call or value that names no fact
    newer than the earlier research is refused: no report is written, the
    earlier one stands, and the deep dive ends done with that recorded."""
    sspec = registry[synthesis_name]
    from . import anchor as anchoring
    from .schemas import SCHEMAS
    model = SCHEMAS.get(sspec.output_schema, Report)
    stock = sspec.market == "equity"
    subject_name = clean.get("name") or clean.get("identifier") or "the subject"
    try:
        _, kw = live.resolution(conn)
        choice = choose(sspec.task_class, policy, **kw)
    except ProviderUnavailable as exc:
        db.finish_bundle(conn, bundle_id, "waiting", f"synthesis: {exc}")
        db.requeue_job(conn, job_id, JOB_RETRY_MINUTES, f"waiting: {exc}"[:500])
        return
    srun = db.start_run(conn, job_id, choice.model, sspec.agent_version, subject_id, bundle_id=bundle_id,
                        role="synthesis", provider=choice.provider, loop="single_shot")
    user = json.dumps({
        "subject_record": clean,
        "subject_name": subject_name,
        "role_reports": {k: _for_synthesis(v) for k, v in role_outputs.items()},
        "contrarian": _for_synthesis(contrarian_out) if contrarian_out else None,
        "bundle_claims": list(all_claims.values()),
        "skipped_roles": skipped or {},
        "instruction": "Write the Report object itself (no wrapper key) as a JSON object. subject is the subject_name string. "
                       f"confidence must already include the contrarian's haircut of {haircut:.2f}. "
                       "claims must be a subset of bundle_claims copied verbatim with their claim_id. "
                       "A role report marked partial stopped before its own conclusion: use its claims. Where a role "
                       "found nothing, or is in skipped_roles, say in unknowns what is therefore not known about the coin "
                       "(for example 'Who the largest holders are'), in the reader's words: never mention roles, sessions, "
                       "tools or that a part of the research did not finish."
                       + (" This is a research note on a listed stock for the operator's own decisions: no buy or sell "
                          "wording, benchmark SPY unless a sector ETF is named, and risks ends with 'Generated research, may "
                          "be wrong, not financial advice.'" if stock else ""),
        **({"technicals": extra} if extra else {}),
        **{k: v for k, v in (context or {}).items() if v},
        **anchoring.brief(anchor),
    }, default=str)
    report: dict[str, Any] | None = None
    verdict: dict[str, Any] | None = None
    error: str | None = None
    schema = json_schema(sspec.output_schema)
    srows: list[LedgerRow] = []
    # the scenario check (review_check): one more call when the scenarios
    # lack a dated catalyst, a horizon, an implied change, their evidence or
    # their probability's basis; a report still short after it is kept
    from . import review_check
    bases = ((context or {}).get("value_bases") or {}).get("bases") or []
    first_pass: dict[str, Any] | None = None
    gaps: list[str] = []
    for attempt in range(2):
        try:
            with ledger_sink(conn, srun, "synthesis"):
                raw, rows = complete(choice, sspec.system_prompt, user, max_tokens=8000, timeout=300, schema=schema,
                                     thinking=True, kind="synthesis")
            srows.extend(rows)
            raw = _unwrap_report(raw, subject_name)
            report = model.model_validate(raw).model_dump()
            if stock:
                note_line(report)
            error = None
            gaps = review_check.offences(report, all_claims, bases)
            if gaps and attempt == 0:
                first_pass, report = report, None
                user = user + "\n\nYour previous Report failed the scenario check:\n- " + "\n- ".join(gaps) + \
                       "\nReturn the whole Report object again with these fixed. Do not change your direction to satisfy the check."
                continue
            break
        except (OneShotError, ValueError) as exc:
            # a failed call still billed its responses; complete() hands them over on the exception
            srows.extend(getattr(exc, "rows", []))
            error = f"{type(exc).__name__}: {str(exc)[:1500]}"
            if isinstance(exc, OneShotError) and _model_busy(error):
                # this model is overloaded: the next model of the list writes it
                nxt = [c for c in policy.get(sspec.task_class, []) if c.provider == choice.provider and c.model != choice.model]
                if nxt and attempt == 0:
                    print(f"bundle {bundle_id}: synthesis: {choice.model} is overloaded; {nxt[0].model} writes it", flush=True)
                    choice = nxt[0]
                    continue
            if isinstance(exc, OneShotError):
                break
            user = user + "\n\nYour previous JSON failed validation against the Report schema:\n" + str(exc)[:2500] + \
                   "\nReturn the Report object again with exactly the required fields and types."
    if report is None and first_pass is not None:
        # the second call failed outright: the first, short of the check, stands
        report, error = first_pass, None
        gaps = review_check.offences(report, all_claims, bases)
    if report is not None:
        review_check.note(report, gaps)
        drop_unknown_claims(report, all_claims)
        if (context or {}).get("value_bases"):
            # what the targets had to rest on, kept with them (engine scoring, the coin page)
            report["value_bases"] = context["value_bases"]
        if anchor:
            verdict = anchoring.judge(anchor, report, all_claims)
            report["anchor_check"] = {k: verdict[k] for k in ("outcome", "why", "previous_report_id", "previous_date")}
        else:
            report.pop("changes_since_last", None)
    db.finish_run(conn, srun, None, "done" if report else "failed", srows, len(srows) or 1, report, error)
    if report is None and error and error.startswith("OneShot") and outage_class(error):
        db.cool_provider(conn, choice.provider, error)
        if provider_stop(conn, job_id, bundle_id, error, "synthesis"):
            return
    if report is None:
        db.finish_bundle(conn, bundle_id, "failed", error, failed_at="synthesis")
        conn.execute("update jobs set status = 'failed', finished_at = now(), error = %s where id = %s", (error[:500] if error else None, job_id))
        return
    if verdict and verdict["outcome"] == anchoring.REFUSED:
        # the earlier report stands: this one is kept on its run only
        anchoring.record(conn, anchor, verdict, None)
        print(f"bundle {bundle_id}: researched again, nothing changed: {verdict['why']}", flush=True)
        db.finish_bundle(conn, bundle_id, "done", None)
        conn.execute("update jobs set status = 'done', finished_at = now(), run_id = %s where id = %s", (srun, job_id))
        return
    report_id = db.insert_report(conn, subject_id, srun, report, bundle_id=bundle_id)
    if verdict:
        anchoring.record(conn, anchor, verdict, report_id)
    if subject_id:
        db.mark_researched(conn, subject_id)
        queue_thesis_after_research(conn, subject_id, report_id)
    db.finish_bundle(conn, bundle_id, "done", None)
    conn.execute("update jobs set status = 'done', finished_at = now(), run_id = %s where id = %s", (srun, job_id))
    # a final review run on its own (the synthesis kind) may be the first thing this workspace holds
    (SETTINGS.workspace / "runs").mkdir(parents=True, exist_ok=True)
    (SETTINGS.workspace / "runs" / f"bundle-{bundle_id}-report.json").write_text(json.dumps(report, indent=2))


async def resynthesize(conn, job: dict[str, Any]) -> None:
    """Job kind synthesis: rerun only the compile step for an existing bundle,
    from the stored role outputs and evidence rows: one model call, no
    researcher runs again. The operator queues it from the console (Try this
    step again, core api/retry.go), which leaves the bundle queued; it runs
    as running here. When the report lands, the deep dive's own research job,
    failed at its final review, is closed as done with it, so the coin is no
    longer marked failed."""
    subject = job["subject"] if isinstance(job["subject"], dict) else json.loads(job["subject"])
    bundle_id = subject["bundle_id"]
    b = conn.execute("select id::text, subject_id::text, job_id::text from run_bundles where id = %s", (bundle_id,)).fetchone()
    if not b:
        conn.execute("update jobs set status = 'failed', finished_at = now(), error = 'bundle not found' where id = %s", (job["id"],))
        return
    db.reopen_bundle(conn, bundle_id)
    subj = conn.execute("select kind, chain, identifier, name, url from subjects where id = %s", (b["subject_id"],)).fetchone() or {}
    clean = {k: v for k, v in dict(subj).items() if v is not None}
    _, contrarian_name, synthesis_name = bundle_roles(market_of(clean))
    rows = conn.execute("""select role, status, report, error from runs where bundle_id = %s
                           and ((status = 'done' and report is not null) or status = 'skipped')
                           order by finished_at nulls first, started_at""", (bundle_id,)).fetchall()
    done = [r for r in rows if r["status"] == "done"]
    role_outputs = {r["role"]: r["report"] for r in done if r["role"] in ALL_RESEARCHERS}
    contrarian_out = next((r["report"] for r in reversed(done) if r["role"] == contrarian_name), None)
    tech = next((r["report"] for r in reversed(done) if r["role"] == "technicals"), None) or {}
    skipped = {r["role"]: r["error"] or "skipped" for r in rows if r["status"] == "skipped" and r["role"] not in role_outputs}
    haircut = float((contrarian_out or {}).get("confidence_haircut") or 0)
    ev = conn.execute("""select claim_id, claim, component, source_url, retrieved_at, published_at, excerpt, supports, reliability
                         from evidence where run_id in (select id from runs where bundle_id = %s) and claim_id is not null""", (bundle_id,)).fetchall()
    all_claims = {e["claim_id"]: dict(e) for e in ev}
    registry = load_registry()
    policy, kw = live.resolution(conn)
    share_left = kw["share_left"]
    from . import anchor as anchoring, research_context
    first = conn.execute("select * from jobs where id = %s", (b["job_id"],)).fetchone() if b["job_id"] else None
    why = research_context.block(conn, dict(first), b["subject_id"]) if first else ""
    anchor = anchoring.load(conn, dict(first), b["subject_id"]) if first else None
    from . import history
    hist = history.safe_build(conn, b["subject_id"], before=(first or {}).get("created_at"))
    ana_text, base_rates = history.analogue_block(conn, b["subject_id"]) if hist.reason else ("", {})
    await synthesize(conn, bundle_id, job["id"], clean, b["subject_id"], role_outputs, contrarian_out, all_claims, haircut,
                     registry, policy, share_left, skipped=skipped, synthesis_name=synthesis_name, extra=tech.get("text") or "",
                     context={"why_now": why, "history_card": hist.text, "analogues": ana_text, "base_rates": base_rates,
                              "value_bases": value_bases_for(conn, b["subject_id"])},
                     anchor=anchor)
    if b["job_id"] and b["job_id"] != str(job["id"]):
        conn.execute("""update jobs j set status = 'done', finished_at = now(), run_id = r.run_id, error = null
                        from (select run_id from reports where bundle_id = %s order by created_at desc limit 1) r
                        where j.id = %s and j.status = 'failed'
                          and exists (select 1 from run_bundles where id = %s and status = 'done')""",
                     (bundle_id, b["job_id"], bundle_id))


NOT_ADVICE = "Generated research, may be wrong, not financial advice."
# Words a research note on a stock never uses as a call; Synthesis is told
# so, and a report that slips is rewritten in its own words here.
ADVICE_WORDS = re.compile(r"\b(strong buy|buy the stock|buy now|sell now|sell the stock|take profits?|accumulate)\b", re.I)


def note_line(report: dict[str, Any]) -> None:
    """A stock report carries the fixed research note line last in risks,
    and no buy or sell wording in its prose."""
    risks = [r for r in (report.get("risks") or []) if r.strip() != NOT_ADVICE]
    report["risks"] = risks + [NOT_ADVICE]
    for k in ("summary", "thesis", "counter_thesis", "invalidation", "what_market_misses"):
        if isinstance(report.get(k), str):
            report[k] = ADVICE_WORDS.sub("act on it", report[k])


# Theses after research. A deep dive's report on a watched or held asset
# (any watchlist, the book, or the stage watchlist, promoted or position)
# queues the thesis engine (job kind thesis_build, the portfolio stage) to
# build its monitored thesis: the claim, the conditions that would prove it
# wrong (predicates the nightly monitor checks), and the valuation, with the
# report linked as the build's primary evidence. One is not queued when the
# asset is a currency or cash, or when a thesis build is already queued or
# running. The scope the asset sits in now (the book holding it, else the
# watchlists) is built unless its active thesis is younger than the
# engine's 30 day cooldown; an older active thesis gets a proposed
# successor the user accepts or not. Every other scope with an active
# thesis older than 30 days gets a proposed successor too, so a stale
# thesis in another scope does not stand unchanged,
# unless a proposed version already waits there. The builds run one after
# another: the first job carries the rest in subject.then, and the worker
# queues the next when one finishes (worker.thesis.follow_up).
THESIS_COOLDOWN_DAYS = 30


def queue_thesis_after_research(conn, subject_id: str, report_id: str | None) -> str | None:
    """Queue the thesis builds a finished report calls for; the first job's
    id or None."""
    try:
        row = conn.execute(
            """select s.kind, s.status,
                      exists (select 1 from watchlist_items w where w.subject_id = s.id) as listed,
                      (select p.portfolio_id::text from portfolio_positions p where p.subject_id = s.id and p.status = 'open'
                       order by p.invested desc limit 1) as portfolio_id
               from subjects s where s.id = %s""", (subject_id,)).fetchone()
        if not row or (row["kind"] or "") in ("fx", "cash"):
            return None
        if not (row["listed"] or row["portfolio_id"] or row["status"] in ("watchlist", "promoted", "position")):
            return None
        open_job = conn.execute("""select 1 from jobs where kind = 'thesis_build' and subject_id = %s and status in ('queued', 'running')""",
                                (subject_id,)).fetchone()
        if open_job:
            return None
        pid = row["portfolio_id"]
        builds: list[dict[str, Any]] = []
        active = conn.execute("""select version, created_at > now() - make_interval(days => %s) as young from thesis
                                 where subject_id = %s and portfolio_id is not distinct from %s and status = 'active'
                                 order by version desc limit 1""", (THESIS_COOLDOWN_DAYS, subject_id, pid)).fetchone()
        if not (active and active["young"]):
            first: dict[str, Any] = {"portfolio_id": pid, "status": "proposed" if active else "active"}
            if active:
                first["prior_version"] = active["version"]
            builds.append(first)
        others = conn.execute(
            """select distinct on (t.portfolio_id) t.portfolio_id::text as portfolio_id, t.version,
                      t.created_at <= now() - make_interval(days => %s) as old,
                      exists (select 1 from thesis q where q.subject_id = t.subject_id and q.portfolio_id is not distinct from t.portfolio_id
                              and q.status = 'proposed') as waiting
               from thesis t where t.subject_id = %s and t.status = 'active' and t.portfolio_id is distinct from %s
               order by t.portfolio_id, t.version desc""", (THESIS_COOLDOWN_DAYS, subject_id, pid)).fetchall()
        for o in others:
            if o["old"] and not o["waiting"]:
                builds.append({"portfolio_id": o["portfolio_id"], "status": "proposed", "prior_version": o["version"]})
        if not builds:
            return None
        body: dict[str, Any] = {"subject_id": subject_id, "report_id": report_id, "horizon_months": 12, "reason": "research",
                                "user_reason": "a deep dive finished; build the thesis and its invalidation conditions from it", **builds[0]}
        if builds[1:]:
            body["then"] = builds[1:]
        job = conn.execute("""insert into jobs (kind, subject, priority, subject_id) values ('thesis_build', %s, 2, %s) returning id::text""",
                           (json.dumps(body), subject_id)).fetchone()
        db.emit(conn, "thesis.queued", "subject", subject_id, {"job_id": job["id"], "report_id": report_id, "reason": "research",
                                                               "portfolio_id": builds[0]["portfolio_id"],
                                                               "then": [b["portfolio_id"] for b in builds[1:]]}, actor="Scheduler")
        return job["id"]
    except Exception as exc:  # the report is written; a thesis that cannot be queued is not a failed deep dive
        print(f"thesis after research for {subject_id}: {type(exc).__name__}: {exc}", flush=True)
        return None
