"""The investigation team: the market and token analysts
together, then the challenger over their claims, then the memo writer.

The order of work
(analysts with asyncio.gather, then the challenger with the collected
claims in its brief, then one memo with one retry), the resume rule (a
session that finished is reused, never run or paid for again), the rule
that an attack naming an unknown claim is dropped, and the haircut.
With two analysts, one may fail and the memo names the gap; both
failing ends the investigation as failed.

Many teams: the claim reply names a team_id; every write for the run goes
through a client scoped to it, and the budget is the team's own.

Each role is one session on runner.Session: longtail_worker's native tool
loop by default (Gemini), a fake in tests."""
from __future__ import annotations

import asyncio
import json
import re
from dataclasses import dataclass, field
from typing import Any

from longtail_worker import host as platform_host
from longtail_worker.agents import AgentSpec, Team as PlatformTeam, load_registry
from longtail_worker.loops import LoopResult

from . import jobs
from .config import APP_NAME, SETTINGS, WORKER_ROOT, Settings
from .core_api import CoreAPI, team_of
from .host import SHUTDOWN, make_host
from .runner import Runner, Session, budget_of, native_runner
from .schema import Memo
from .tools import ToolContext

# The platform's team shape (longtail_worker.agents.Team, v0.2): who fans
# out, who waits for them, who runs last.
TEAM = PlatformTeam(("market", "token"), "challenger", "memo")
ANALYSTS = TEAM.researchers
ROLES = TEAM.roles()
ROLE_LABELS = {"market": "market analyst", "token": "token analyst", "challenger": "challenger", "memo": "memo writer"}
FACT_TOKEN = re.compile(r"\{fact:(\d+)\}")
MAX_ERROR = 500


class Stopped(Exception):
    """Stop everything, the Investigate pause or the daily budget ended the
    investigation between sessions; sessions not started stay pending."""


@dataclass
class Outcome:
    status: str                    # done | held | failed | stopped
    sentence: str
    memo: dict[str, Any] | None = None
    gaps: list[str] = field(default_factory=list)


def fact_tokens(text: str) -> list[int]:
    return [int(m) for m in FACT_TOKEN.findall(text or "")]


def drop_unknown_facts(claims: list[dict[str, Any]], known: set[int]) -> tuple[list[dict[str, Any]], list[dict[str, Any]]]:
    """(kept, dropped): a claim with no fact, or citing a fact no tool
    returned in this investigation, is dropped (the core checks again)."""
    kept, dropped = [], []
    for c in claims:
        ids = list(c.get("fact_ids") or [])
        cited = set(ids) | set(fact_tokens(c.get("text", "")))
        if not ids or not cited <= known:
            dropped.append(c)
        else:
            kept.append(c)
    return kept, dropped


def drop_unknown_attacks(attacks: list[dict[str, Any]], claim_ids: set[int]) -> tuple[list[dict[str, Any]], int]:
    """(kept, dropped count): the challenger can attack only claims that exist."""
    kept = [a for a in attacks if a.get("claim_id") in claim_ids]
    return kept, len(attacks) - len(kept)


class Team:
    def __init__(self, core: CoreAPI, *, runner: Runner = native_runner, host: platform_host.Host | None = None,
                 settings: Settings | None = None, registry: dict[str, AgentSpec] | None = None,
                 file_policy: dict[str, Any] | None = None, heartbeat_seconds: float | None = None):
        self.core = core
        self.runner = runner
        self.settings = settings or SETTINGS
        self.host = host or make_host(settings=self.settings)
        self._registry = registry
        self.file_policy = file_policy
        self.heartbeat_seconds = heartbeat_seconds if heartbeat_seconds is not None else self.settings.heartbeat_seconds

    @property
    def registry(self) -> dict[str, AgentSpec]:
        if self._registry is None:
            with platform_host.using(self.host):
                self._registry = load_registry(WORKER_ROOT / "agents", overrides=False)
        return self._registry

    # --- one investigation ---

    async def run(self, claimed: dict[str, Any]) -> Outcome:
        run = claimed["run"]
        run_id = int(run["id"])
        sessions = {s["role"]: s for s in claimed.get("sessions") or [] if s.get("role") in ROLES}
        missing = [r for r in ROLES if r not in sessions]
        if missing:
            return Outcome("failed", f"the core gave no session for {', '.join(missing)}")
        policy = jobs.resolve(run.get("model_policy"), self.file_policy)
        team_id = team_of(claimed, "run")
        core = self.core.for_team(team_id) if team_id is not None else self.core
        state = _RunState(run=run, run_id=run_id, sessions=sessions, policy=policy, core=core, team_id=team_id)
        try:
            return await self._run(state)
        except Stopped as exc:
            return Outcome("stopped", str(exc), gaps=state.gaps)

    async def _check(self, state: "_RunState") -> None:
        """Between sessions: Stop everything, the Investigate pause, the budget."""
        controls = await state.core.controls()
        if controls.get("killed"):
            raise Stopped("Stop everything is on; the investigation stopped between roles")
        if controls.get("investigate_paused"):
            raise Stopped("Investigate is paused; the investigation stopped between roles")
        state.budget_left = budget_of(controls)
        if state.budget_left is not None and state.budget_left <= 0:
            raise Stopped("the day's AI budget is spent; the investigation waits for budget")

    async def _run(self, state: "_RunState") -> Outcome:
        await self._check(state)
        # 1. the two analysts, together; finished ones are reused
        reports: dict[str, dict[str, Any] | None] = {}
        to_run = []
        for role in ANALYSTS:
            s = state.sessions[role]
            if s.get("status") == "done":
                reports[role] = self._reuse(state, role)
            else:
                to_run.append(role)
        ran = await asyncio.gather(*[self._analyst(state, r) for r in to_run], return_exceptions=True)
        for role, res in zip(to_run, ran):
            if isinstance(res, BaseException):
                if isinstance(res, (SHUTDOWN.Interrupted, asyncio.CancelledError)) or not isinstance(res, Exception):
                    raise res
                print(f"run {state.run_id}: the {ROLE_LABELS[role]} crashed: {type(res).__name__}: {res}", flush=True)
                reports[role] = None
            else:
                reports[role] = res
        await self._check(state)   # Stop everything during the analysts ends the run as stopped, not failed
        failed = [r for r in ANALYSTS if reports.get(r) is None]
        for r in failed:
            state.gaps.append(f"The {ROLE_LABELS[r]} did not finish.")
        if len(failed) == len(ANALYSTS):
            why = "Both analysts failed, so there was nothing to challenge or write up."
            for role in ("challenger", "memo"):
                if state.sessions[role].get("status") != "done":
                    await self._finish(state, role, "failed", None, 0, 0.0, "", why)
            return Outcome("failed", why, gaps=state.gaps)

        # 2. the challenger, over the claims that exist
        challenger: dict[str, Any] | None
        if state.sessions["challenger"].get("status") == "done":
            challenger = self._reuse(state, "challenger")
        else:
            challenger = await self._challenger(state, reports)
        if challenger is None:
            state.gaps.append("The challenger did not finish, so no claim was tested.")

        # 3. the memo, with one retry when the number check asks for it
        if state.sessions["memo"].get("status") == "done":
            return Outcome("done", "the memo was already written", gaps=state.gaps)
        await self._check(state)
        return await self._memo(state, reports, challenger)

    def _reuse(self, state: "_RunState", role: str) -> dict[str, Any] | None:
        """A finished session's output, as the core stored it. Its claims and
        facts are known to this run; it is not run again."""
        out = state.sessions[role].get("output")
        if isinstance(out, str):
            try:
                out = json.loads(out)
            except ValueError:
                out = None
        if not isinstance(out, dict):
            state.gaps.append(f"The {ROLE_LABELS[role]} finished earlier but its output was not available.")
            return {"role": role, "summary": "", "claims": [], "unknowns": [], "reused": True} if role in ANALYSTS else None
        for c in out.get("claims") or []:
            state.run_facts.update(int(i) for i in c.get("fact_ids") or [])
            if c.get("id"):
                state.claims[int(c["id"])] = {**c, "role": role}
        for a in out.get("attacks") or []:
            state.run_facts.update(int(i) for i in a.get("fact_ids") or [])
        state.could_not_support.extend(out.get("dropped_claims") or [])
        out["reused"] = True
        return out

    # --- the roles ---

    async def _analyst(self, state: "_RunState", role: str) -> dict[str, Any] | None:
        sess = self._session(state, role)
        res, used_model = await self._run_session(state, sess, self._analyst_task(state, role))
        if not res.ok:
            await self._finish(state, role, _failed(sess), res.output, res.turns, float(res.counted_usd), used_model,
                               res.error or "no report")
            return None
        report = dict(res.output or {})
        claims = [dict(c) for c in report.get("claims") or []]
        kept, dropped = drop_unknown_facts(claims, state.run_facts)
        sent = [{k: c.get(k) for k in ("text", "kind", "supports", "fact_ids", "as_of")} for c in kept]
        dropped_texts = [c.get("text", "") for c in dropped]
        if sent:
            got = await state.core.post_claims(state.run_id, state.sessions[role]["id"], sent)
            ids = list(got.get("kept") or [])
            core_dropped = int(got.get("dropped") or 0)
            if len(ids) == len(sent):
                for c, cid in zip(kept, ids):
                    c["id"] = int(cid)
            else:
                # the core dropped some and the order cannot be matched: keep the text, without ids
                print(f"run {state.run_id}: the core kept {len(ids)} of {len(sent)} {role} claims "
                      f"({core_dropped} dropped); claim ids not matched", flush=True)
        for c in kept:
            if c.get("id"):
                state.claims[int(c["id"])] = {**c, "role": role}
        state.could_not_support.extend(dropped_texts)
        report["claims"] = kept
        report["dropped_claims"] = dropped_texts
        await self._finish(state, role, "done", report, res.turns, float(res.counted_usd), used_model, None)
        return report

    async def _challenger(self, state: "_RunState", reports: dict[str, dict[str, Any] | None]) -> dict[str, Any] | None:
        sess = self._session(state, "challenger")
        res, used_model = await self._run_session(state, sess, self._challenger_task(state, reports))
        if not res.ok:
            await self._finish(state, "challenger", _failed(sess), res.output, res.turns, float(res.counted_usd), used_model,
                               res.error or "no report")
            return None
        report = dict(res.output or {})
        kept, dropped = drop_unknown_attacks([dict(a) for a in report.get("attacks") or []], set(state.claims))
        if kept:
            await state.core.post_attacks(state.run_id, [{k: a.get(k) for k in ("claim_id", "verdict", "reason", "fact_ids")}
                                                        for a in kept])
        for a in kept:
            state.run_facts.update(a.get("fact_ids") or [])
        report["attacks"] = kept
        report["dropped_attacks"] = dropped
        await self._finish(state, "challenger", "done", report, res.turns, float(res.counted_usd), used_model, None)
        return report

    async def _memo(self, state: "_RunState", reports: dict[str, Any], challenger: dict[str, Any] | None) -> Outcome:
        task = self._memo_task(state, reports, challenger)
        turns, spent, used_model = 0, 0.0, ""
        last_error: str | None = None
        verdict: dict[str, Any] = {}
        memo: dict[str, Any] | None = None
        status = "failed"
        sess = self._session(state, "memo")
        for attempt in (1, 2):
            res, used_model = await self._run_session(state, sess, task, attempt=attempt, start=(attempt == 1))
            turns += res.turns
            spent += float(res.counted_usd)
            if not res.ok:
                last_error = res.error or "no memo"
                status = _failed(sess)
                break
            memo = self._finish_memo(state, res.output or {})
            verdict = await state.core.post_memo(state.run_id, memo)
            if verdict.get("retry") and attempt == 1:
                unsourced = verdict.get("unsourced") or []
                lines = "; ".join(f"paragraph {u.get('paragraph')}: \"{u.get('text')}\"" if isinstance(u, dict) else str(u)
                                  for u in unsourced) or "(not listed)"
                problems = [str(p) for p in (verdict.get("problems") or []) if p]
                if unsourced:
                    task = (task + "\n\nYOUR LAST MEMO FAILED THE NUMBER CHECK. These figures have no source: " + lines +
                            ". Write the whole memo again. Every figure must be a {fact:<id>} token citing a fact a tool "
                            "returned; remove any figure you cannot cite.")
                if problems:
                    task = task + "\n\nYOUR LAST MEMO WAS SENT BACK: " + " ".join(problems) + " Write the whole memo again."
                continue
            break
        if memo is None:
            await self._finish(state, "memo", status, None, turns, spent, used_model, last_error)
            if status == "interrupted":
                raise Stopped("Stop everything is on; the memo writer was stopped")
            return Outcome("failed", f"The memo writer did not finish: {last_error}", gaps=state.gaps)
        await self._finish(state, "memo", "done", {"memo": memo, "number_check": verdict.get("number_check"),
                                                    "status": verdict.get("status")},
                           turns, spent, used_model, None)
        if verdict.get("ok"):
            return Outcome("done", f"The memo was accepted ({memo['decision']}).", memo, state.gaps)
        return Outcome("held", "The memo failed the number check twice; the investigation is held.", memo, state.gaps)

    def _finish_memo(self, state: "_RunState", raw: dict[str, Any]) -> dict[str, Any]:
        """Code's part of the memo: gaps from roles that did not finish, the
        claims that could not be supported, and each paragraph's fact_ids
        made to include every {fact:<id>} its text cites."""
        memo = Memo.model_validate(raw).model_dump()
        for p in memo["paragraphs"]:
            ids = list(p.get("fact_ids") or [])
            for i in fact_tokens(p.get("text", "")):
                if i not in ids:
                    ids.append(i)
            p["fact_ids"] = ids
        memo["gaps"] = list(dict.fromkeys([*state.gaps, *(memo.get("gaps") or [])]))
        cns = list(memo.get("could_not_support") or [])
        for t in state.could_not_support:
            if t and t not in cns:
                cns.append(t)
        memo["could_not_support"] = cns
        return memo

    # --- one session ---

    def _session(self, state: "_RunState", role: str) -> Session:
        sid = int(state.sessions[role]["id"])
        ctx = ToolContext(core=state.core, run_id=state.run_id, session_id=sid, role=role, run_facts=state.run_facts)
        return Session(core=state.core, runner=self.runner, host=self.host, settings=self.settings, role=role,
                       spec=self.registry[role], job=state.policy[role], ctx=ctx,
                       run_dir=self.settings.work_dir / "runs" / str(state.run_id) / f"{role}-{sid}",
                       cost_refs={"run_id": state.run_id, "session_id": sid},
                       heartbeat=lambda: state.core.session_heartbeat(sid), heartbeat_seconds=self.heartbeat_seconds)

    async def _run_session(self, state: "_RunState", sess: Session, task: str, *, attempt: int = 1,
                           start: bool = True) -> tuple[LoopResult, str]:
        sid = int(state.sessions[sess.role]["id"])
        if start:
            await state.core.session_start(sid)
        sess.budget_left = state.budget_left
        try:
            res, used = await sess.run(task, attempt=attempt)
        except SHUTDOWN.Interrupted:
            await self._finish(state, sess.role, "interrupted", None, 0, 0.0, "", "the worker stopped")
            raise
        state.budget_left = sess.budget_left
        return res, used

    async def _finish(self, state: "_RunState", role: str, status: str, output: Any, turns: int, cost: float,
                      model: str, error: str | None) -> None:
        sid = int(state.sessions[role]["id"])
        state.sessions[role]["status"] = status
        await state.core.session_finish(sid, status=status, output=output, turns=turns, cost_usd=cost, model=model,
                                       error=(error or None) and error[:MAX_ERROR])

    # --- the briefs ---

    def _header(self, state: "_RunState") -> list[str]:
        run = state.run
        return [
            f"Investigation {state.run_id} for {APP_NAME}.",
            f"Breached clause §{run.get('line_number')}: {run.get('line_sentence') or 'not given'}",
            f"Measure: {run.get('metric') or 'not given'}.",
            f"Token: {run.get('symbol') or 'not given'} (mint {run.get('mint') or 'not given'}).",
        ]

    def _analyst_task(self, state: "_RunState", role: str) -> str:
        spec = self.registry[role]
        return "\n".join(self._header(state) + [
            f"Your role: {ROLE_LABELS[role]}. Your tools: {', '.join(spec.tools)}.",
            "Return a RoleReport. Each claim cites the fact ids its figures come from.",
        ])

    def _challenger_task(self, state: "_RunState", reports: dict[str, Any]) -> str:
        claims = [{"claim_id": cid, "role": c.get("role"), "text": c.get("text"), "kind": c.get("kind"),
                   "supports": c.get("supports"), "fact_ids": c.get("fact_ids")} for cid, c in state.claims.items()]
        summaries = {r: (reports.get(r) or {}).get("summary", "") for r in ANALYSTS if reports.get(r)}
        ids = ", ".join(str(c) for c in state.claims) or "none"
        return "\n".join(self._header(state) + [
            f"Your role: challenger. Your tools: {', '.join(self.registry['challenger'].tools)}.",
            "The analysts' summaries: " + json.dumps(summaries, ensure_ascii=False),
            f"The analysts' {len(claims)} claims (JSON, one per line):",
            *[json.dumps(c, ensure_ascii=False) for c in claims],
            f"Attack them by claim_id; every claim_id must be one of: {ids}.",
            *(["Gaps so far: " + " ".join(state.gaps)] if state.gaps else []),
        ])

    def _memo_task(self, state: "_RunState", reports: dict[str, Any], challenger: dict[str, Any] | None) -> str:
        claims = [{"claim_id": cid, "role": c.get("role"), "text": c.get("text"), "kind": c.get("kind"),
                   "supports": c.get("supports"), "fact_ids": c.get("fact_ids")} for cid, c in state.claims.items()]
        attacks = (challenger or {}).get("attacks") or []
        haircut = float((challenger or {}).get("confidence_haircut") or 0)
        return "\n".join(self._header(state) + [
            f"Your role: memo writer. Your tools: {', '.join(self.registry['memo'].tools)}.",
            "Analyst summaries: " + json.dumps({r: (reports.get(r) or {}).get("summary", "") for r in ANALYSTS
                                                 if reports.get(r)}, ensure_ascii=False),
            f"Claims ({len(claims)}):", *[json.dumps(c, ensure_ascii=False) for c in claims],
            f"The challenger's attacks ({len(attacks)}):", *[json.dumps(a, ensure_ascii=False) for a in attacks],
            "The challenger's case against: " + str((challenger or {}).get("case_against") or "none (the challenger did not finish)"),
            f"The challenger's confidence haircut: {haircut:.2f}.",
            "Gaps (name each in the memo): " + (" ".join(state.gaps) if state.gaps else "none"),
            "Statements that could not be supported: " + (json.dumps(state.could_not_support, ensure_ascii=False)
                                                         if state.could_not_support else "none"),
            "Call candidate_plans before deciding. A propose names one plan id from it; otherwise decline or escalate.",
        ])


@dataclass
class _RunState:
    run: dict[str, Any]
    run_id: int
    sessions: dict[str, dict[str, Any]]
    policy: dict[str, jobs.Job]
    run_facts: set[int] = field(default_factory=set)
    claims: dict[int, dict[str, Any]] = field(default_factory=dict)
    gaps: list[str] = field(default_factory=list)
    could_not_support: list[str] = field(default_factory=list)
    budget_left: float | None = None
    core: CoreAPI | None = None
    team_id: Any = None


def _failed(sess: Session) -> str:
    """interrupted when Stop everything ended the session, failed otherwise."""
    return "interrupted" if sess.audit is not None and sess.audit.killed else "failed"
