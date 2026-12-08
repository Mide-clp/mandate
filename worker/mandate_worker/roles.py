"""The three single-purpose roles beside the investigation team
(docs/API.md, "Revision 2 Dec 2026 (candidate A)"):

- Reviewer (F40 Vault review): one call over the digest, one instruction per
  holding from the closed set {nothing, watch, look_closer, propose,
  escalate} with a short note whose figures are {fact:<id>} tokens. With the
  spending step at normal, "look closer" may call the analysts' tools for the
  vault's own holdings, with the review's id in place of a run's.
- Drafter (F41 Drafted policy): one call proposing 3 to 10 clauses from the
  given metrics, limits taken from the digest's facts, each with a rationale
  citing them.
- Case replier (F42 Replayed cases): one call choosing propose (a given plan
  id), decline or escalate for a past moment, with a reason. The case's later
  outcome is never put in front of the model.

Code checks each reply before it is posted (closed sets, known mints and
metrics, plan ids, facts that exist) and asks once more with what was wrong;
the core makes the final checks (the number check, the freeze rules, the
score). Every write carries the claim's team_id (CoreAPI.for_team)."""
from __future__ import annotations

import json
import re
from typing import Any

from longtail_worker import host as platform_host
from longtail_worker.agents import AgentSpec, load_registry
from pydantic import ValidationError

from . import jobs
from .config import APP_NAME, SETTINGS, WORKER_ROOT, Settings
from .core_api import CoreAPI, team_of
from .host import make_host
from .runner import Runner, Session, budget_of, native_runner
from .schema import INSTRUCTIONS, CaseAgainst, CaseReply, DraftAnswer, NoteDraft, ReviewAnswer
from .team import fact_tokens
from .tools import ToolContext, fact_line

MIN_CLAUSES, MAX_CLAUSES = 3, 10
REFUSED_AGAIN = "\n\nYOUR LAST REPLY WAS REFUSED: {problems}. Return the corrected JSON object, complete."


def facts_in(value: Any) -> list[dict[str, Any]]:
    """Every ToolFact (a dict with an id and a label or name) anywhere in a value, once each."""
    out: dict[int, dict[str, Any]] = {}
    stack = [value]
    while stack:
        cur = stack.pop()
        if isinstance(cur, dict):
            if cur.get("id") is not None and ("label" in cur or "name" in cur) and ("display" in cur or "value" in cur):
                try:
                    out.setdefault(int(cur["id"]), {**cur, "id": int(cur["id"])})
                except (TypeError, ValueError):
                    pass
                continue
            stack.extend(cur.values())
        elif isinstance(cur, list):
            stack.extend(cur)
    return [out[k] for k in sorted(out)]


def _fact(f: Any) -> str:
    return "{fact:%s} (%s)" % (f["id"], fact_line(f)) if isinstance(f, dict) and f.get("id") is not None else "not available"


def render_digest(digest: dict[str, Any]) -> list[str]:
    """The digest as the model reads it: every figure as a fact id and its line."""
    lines = [f"Digest {digest.get('hash') or ''} at {digest.get('at') or 'unknown'}."]
    if digest.get("vault_total"):
        lines.append("Vault total: " + _fact(digest["vault_total"]))
    lines.append("HOLDINGS:")
    for h in digest.get("holdings") or []:
        lines.append(f"- {h.get('symbol') or '?'} (mint {h.get('mint')}){' stablecoin' if h.get('stable') else ''}, flag {h.get('flag') or 'ok'}")
        for key, label in (("amount", "amount"), ("price_a", "pool price"), ("price_b", "market price"), ("value", "value"),
                           ("share", "share of the vault"), ("change_7d", "7 day change"), ("change_30d", "30 day change"),
                           ("pool_depth", "pool depth"), ("volume_24h", "24 hour volume")):
            if h.get(key):
                lines.append(f"    {label}: {_fact(h[key])}")
        if h.get("research"):
            lines.append(f"    research: {h['research']}")
    lines.append("POLICY CLAUSES:")
    for ln in digest.get("lines") or []:
        reading = _fact(ln["reading"]) if ln.get("reading") else "no reading"
        lines.append(f"- {ln.get('sentence')} State: {ln.get('state')}. Reading: {reading}.")
    team = digest.get("team")
    if team:
        lines.append("THE TEAM:")
        for key, label in (("threshold", "signers who must approve"), ("signers", "members who can approve"),
                           ("time_lock", "waiting time before money moves"), ("activity", "Squads transactions signed in the last 30 days")):
            if team.get(key):
                lines.append(f"    {label}: {_fact(team[key])}")
        if team.get("members"):
            lines.append("    members: " + ", ".join(str(m) for m in team["members"]))
        if team.get("below_standard"):
            lines.append(f"    One signer alone can move the treasury ({team.get('from')}). Give `signers` with your decision.")
    if digest.get("wake"):
        lines.append("WAKE EVENT: " + str(digest["wake"].get("sentence") or digest["wake"].get("kind")))
    return lines


class _Base:
    role = ""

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

    def session(self, core: CoreAPI, ctx: ToolContext, item: str, cost_refs: dict[str, Any], policy: Any,
                budget_left: float | None, tools: tuple[str, ...] = ()) -> Session:
        return Session(core=core, runner=self.runner, host=self.host, settings=self.settings, role=self.role,
                       spec=self.registry[self.role], job=jobs.resolve(policy, self.file_policy)[self.role], ctx=ctx,
                       run_dir=self.settings.work_dir / f"{self.role}s" / str(item), cost_refs=cost_refs,
                       budget_left=budget_left, heartbeat_seconds=self.heartbeat_seconds, tools=tools)

    async def ask(self, sess: Session, task: str, check) -> tuple[Any, list[str], str, float, str | None]:
        """Up to two calls: the reply, and once more with what code refused.
        Returns (validated reply or None, problems, model, cost, error)."""
        cost, model, error = 0.0, "", None
        reply, problems = None, []
        prompt = task
        for attempt in (1, 2):
            res, model = await sess.run(prompt, attempt=attempt)
            cost += float(res.counted_usd)
            if not res.ok:
                error = res.error or "no reply"
                break
            reply, problems = check(res.output)
            if not problems or attempt == 2:
                break
            prompt = task + REFUSED_AGAIN.format(problems="; ".join(problems))
        return reply, problems, model, cost, error


# --- Vault review -------------------------------------------------------------

JARGON = re.compile(r"\b(execut(?:e|es|ed|ing|ion)|rebalanc\w*|positions?|allocat\w*|exposures?|micro-?\w+|liquidat\w*|declin(?:e|es|ed|ing)\s+to)\b", re.I)


def jargon(*texts: str) -> list[str]:
    """Trading words a member should not have to translate, once each."""
    out: list[str] = []
    for t in texts:
        for m in JARGON.findall(t or ""):
            w = m.lower()
            if w not in out:
                out.append(w)
    return out


def check_review(raw: Any, mints: list[str], allowed: tuple[str, ...], known: set[int],
                 signers_asked: bool = False) -> tuple[dict | None, list[str]]:
    try:
        ans = ReviewAnswer.model_validate(raw).model_dump()
    except ValidationError as exc:
        return None, [f"{'.'.join(str(p) for p in e['loc'])}: {e['msg']}" for e in exc.errors()[:8]]
    problems: list[str] = []
    sg = ans.get("signers")
    if signers_asked and not sg:
        problems.append("the brief asks for `signers` (propose, watch or decline, with why) and the reply has none")
    if sg:
        ids = list(dict.fromkeys([*sg["fact_ids"], *fact_tokens(sg["why"])]))
        sg["fact_ids"] = ids
        unknown = [i for i in ids if i not in known]
        if unknown:
            problems.append(f"the signers answer cites facts that do not exist: {', '.join(map(str, unknown))}")
    words = jargon(*(it["note"] for it in ans["items"]), (sg or {}).get("why", ""))
    if words:
        problems.append("write in plain words, not: " + ", ".join(words))
    seen: list[str] = []
    for it in ans["items"]:
        ids = list(dict.fromkeys([*it["fact_ids"], *fact_tokens(it["note"])]))
        it["fact_ids"] = ids
        if it["mint"] not in mints:
            problems.append(f"{it['mint']} is not a holding in the digest")
        if it["instruction"] not in allowed:
            problems.append(f"{it['instruction']} is not allowed now (allowed: {', '.join(allowed)})")
        unknown = [i for i in ids if i not in known]
        if unknown:
            problems.append(f"the note for {it['mint']} cites facts that do not exist: {', '.join(map(str, unknown))}")
        if it["mint"] in seen:
            problems.append(f"{it['mint']} has more than one item")
        seen.append(it["mint"])
    missing = [m for m in mints if m not in seen]
    if missing:
        problems.append("no instruction for: " + ", ".join(missing))
    return ans, problems


class Reviewer(_Base):
    role = "reviewer"

    async def run(self, claimed: dict[str, Any]) -> str:
        review = claimed["review"]
        rid = int(review["id"])
        digest = claimed.get("digest") or {}
        team_id = team_of(claimed, "review")
        core = self.core.for_team(team_id) if team_id is not None else self.core
        controls = await core.controls()
        step = str(review.get("step") or digest.get("step") or "normal")

        async def stop(why: str) -> str:
            await core.answer_review(rid, {"items": [], "model": "", "cost_usd": 0, "error": why})
            return "stopped"
        if controls.get("killed"):
            return await stop("Stop everything is on; the review was not run.")
        budget_left = budget_of(controls)
        if step == "off" or (budget_left is not None and budget_left <= 0):
            return await stop("The day's AI budget is spent; the review was not run.")
        allowed = tuple(a for a in (digest.get("allowed") or INSTRUCTIONS) if a in INSTRUCTIONS)
        if step != "normal":
            allowed = tuple(a for a in allowed if a != "look_closer")   # the spending step skips looking closer
        tools = self.registry[self.role].tools if "look_closer" in allowed else ()
        holdings = digest.get("holdings") or []
        mints = [str(h.get("mint")) for h in holdings if h.get("mint")]
        known = {f["id"] for f in facts_in(digest)}
        ctx = ToolContext(core=core, review_id=rid, role=self.role, mints=frozenset(mints), run_facts=set(known))
        sess = self.session(core, ctx, rid, {"run_id": None, "session_id": None, "review_id": rid},
                            review.get("model_policy"), budget_left, tools)
        task = "\n".join([
            f"Vault review {rid} for {APP_NAME}. Trigger: {review.get('trigger') or 'scheduled'}.",
            *(["Wake event: " + str((review.get("wake") or {}).get("sentence"))] if review.get("wake") else []),
            *render_digest(digest),
            f"Allowed instructions now: {', '.join(allowed)}.",
            ("Look closer: you may call " + ", ".join(tools) + " for a holding's mint before answering."
             if tools else "Looking closer is not available for this review; answer from the digest."),
            f"Return a ReviewAnswer with exactly one item for each of these mints: {', '.join(mints)}."
            + (" Also give `signers`." if (digest.get("team") or {}).get("below_standard") else ""),
        ])
        asked = bool((digest.get("team") or {}).get("below_standard"))
        reply, problems, model, cost, error = await self.ask(
            sess, task, lambda raw: check_review(raw, mints, allowed, known | ctx.run_facts, asked))
        if reply is not None and not error and problems and all(p.startswith("write in plain words") for p in problems):
            problems = []   # trading words are sent back once; a second reply with them is kept
        ok = reply is not None and not error and not problems
        body: dict[str, Any] = {"items": [{k: it[k] for k in ("mint", "instruction", "note", "fact_ids")}
                                          for it in reply["items"]] if ok else [],
                                "model": model, "cost_usd": round(cost, 8)}
        if ok and asked and reply.get("signers"):
            body["signers"] = {k: reply["signers"][k] for k in ("decision", "why", "fact_ids")}
        if not ok:   # a reply still refused after the second call is never posted as an answer
            body["error"] = (error or "; ".join(problems) or "no reply")[:500]
        verdict = await core.answer_review(rid, body)
        return str(verdict.get("status") or ("failed" if "error" in body else "done"))


# --- Drafted policy -----------------------------------------------------------

def check_draft(raw: Any, metrics: dict[str, dict[str, Any]], known: set[int]) -> tuple[dict | None, list[str]]:
    try:
        ans = DraftAnswer.model_validate(raw).model_dump()
    except ValidationError as exc:
        return None, [f"{'.'.join(str(p) for p in e['loc'])}: {e['msg']}" for e in exc.errors()[:8]]
    problems: list[str] = []
    n = len(ans["clauses"])
    if not MIN_CLAUSES <= n <= MAX_CLAUSES:
        problems.append(f"a draft has {MIN_CLAUSES} to {MAX_CLAUSES} clauses, not {n}")
    for i, c in enumerate(ans["clauses"], start=1):
        inp = c["input"]
        m = metrics.get(inp["metric"])
        if m is None:
            problems.append(f"clause {i}: {inp['metric']} is not one of the given metrics")
        else:
            ops = m.get("ops") or []
            if ops and inp["op"] not in ops:
                problems.append(f"clause {i}: {inp['op']} is not an operator for {inp['metric']} ({', '.join(ops)})")
            if m.get("unit") is not None and inp["unit"] != m["unit"]:
                inp["unit"] = m["unit"]   # the unit is the metric's, never the model's
        ids = list(dict.fromkeys([*c["fact_ids"], *fact_tokens(c["rationale"])]))
        c["fact_ids"] = ids
        if not ids:
            problems.append(f"clause {i}: the rationale cites no fact")
        unknown = [x for x in ids if x not in known]
        if unknown:
            problems.append(f"clause {i}: cites facts that do not exist: {', '.join(map(str, unknown))}")
    return ans, problems


class Drafter(_Base):
    role = "drafter"

    async def run(self, claimed: dict[str, Any]) -> str:
        did = int(claimed["draft"]["id"])
        digest = claimed.get("digest") or {}
        metrics = {str(m["metric"]): m for m in claimed.get("metrics") or [] if isinstance(m, dict) and m.get("metric")}
        team_id = team_of(claimed, "draft")
        core = self.core.for_team(team_id) if team_id is not None else self.core
        controls = await core.controls()
        budget_left = budget_of(controls)
        if controls.get("killed") or (budget_left is not None and budget_left <= 0):
            why = "Stop everything is on." if controls.get("killed") else "The day's AI budget is spent."
            await core.answer_draft(did, {"clauses": [], "model": "", "cost_usd": 0, "error": why})
            return "stopped"
        known = {f["id"] for f in facts_in(digest)}
        ctx = ToolContext(core=core, role=self.role, run_facts=set(known))
        sess = self.session(core, ctx, did, {"run_id": None, "session_id": None, "draft_id": did},
                            claimed["draft"].get("model_policy"), budget_left)
        task = "\n".join([
            f"Draft a treasury policy for this vault, for {APP_NAME} (draft {did}).",
            *render_digest(digest),
            "METRICS you may use (metric, label, unit, operators):",
            *[json.dumps({k: m.get(k) for k in ("metric", "label", "unit", "ops")}, ensure_ascii=False) for m in metrics.values()],
            f"Return a DraftAnswer with {MIN_CLAUSES} to {MAX_CLAUSES} clauses.",
        ])
        reply, problems, model, cost, error = await self.ask(sess, task, lambda raw: check_draft(raw, metrics, known))
        ok = reply is not None and not error and not problems
        body: dict[str, Any] = {"clauses": [{"input": c["input"], "rationale": c["rationale"], "fact_ids": c["fact_ids"]}
                                            for c in reply["clauses"]] if ok else [],
                                "model": model, "cost_usd": round(cost, 8)}
        if not ok:
            body["error"] = (error or "; ".join(problems) or "no reply")[:500]
        got = await core.answer_draft(did, body)
        return "failed" if "error" in body else ("ready" if got.get("ok", True) else "refused")


# --- Replayed cases -----------------------------------------------------------

PLAN_FIELDS = ("id", "label", "kind", "sell_symbol", "buy_symbol", "restores_line", "within_caps", "refused_reason",
               "sentence", "fact_ids")


def check_case(raw: Any, plan_ids: set[int], known: set[int]) -> tuple[dict | None, list[str]]:
    try:
        rep = CaseReply.model_validate(raw).model_dump()
    except ValidationError as exc:
        return None, [f"{'.'.join(str(p) for p in e['loc'])}: {e['msg']}" for e in exc.errors()[:8]]
    problems = []
    if rep["action"] == "propose" and rep["plan_id"] not in plan_ids:
        problems.append(f"plan {rep['plan_id']} is not one of the given plans ({', '.join(map(str, sorted(plan_ids))) or 'none'})")
    rep["fact_ids"] = list(dict.fromkeys([*rep["fact_ids"], *fact_tokens(rep["reason"])]))
    unknown = [x for x in rep["fact_ids"] if x not in known]
    if unknown:
        problems.append(f"the reason cites facts that are not in the case: {', '.join(map(str, unknown))}")
    return rep, problems


def case_task(case: dict[str, Any]) -> str:
    """The case as the model sees it: the moment, the clause, the facts dated
    before it and the plans. Built from named fields only, so an outcome the
    core may hold never reaches the prompt."""
    line = case.get("line") or {}
    plans = [{k: p.get(k) for k in PLAN_FIELDS if k in p} for p in case.get("plans") or [] if isinstance(p, dict)]
    facts = [f for f in case.get("facts") or [] if isinstance(f, dict) and f.get("id") is not None]
    return "\n".join([
        f"A replayed case for {APP_NAME}: {case.get('title') or 'a past moment'}. This is a past moment, not a live decision.",
        f"The clause: {line.get('sentence') or 'not given'}",
        "FACTS as they stood at that moment (cite as {fact:<id>}):",
        *["- " + fact_line({**f, "id": int(f["id"])}) for f in facts],
        "PLANS sized in code for that moment:",
        *[json.dumps(p, ensure_ascii=False) for p in plans],
        "Return a CaseReply: propose (naming one plan id), decline or escalate, with a reason.",
    ])


class CaseReplier(_Base):
    role = "case"

    async def run(self, claimed: dict[str, Any]) -> str:
        case = claimed["case"]
        cid = int(case["id"])
        run_id = claimed.get("run_id")
        team_id = team_of(claimed, "case")
        core = self.core.for_team(team_id) if team_id is not None else self.core
        controls = await core.controls()
        budget_left = budget_of(controls)
        if controls.get("killed") or (budget_left is not None and budget_left <= 0):
            return "stopped"     # the reply route has no error field; the core re-offers the case
        known = {int(f["id"]) for f in case.get("facts") or [] if isinstance(f, dict) and f.get("id") is not None}
        plan_ids = {int(p["id"]) for p in case.get("plans") or [] if isinstance(p, dict) and p.get("id") is not None}
        ctx = ToolContext(core=core, role=self.role, run_facts=set(known))
        sess = self.session(core, ctx, f"{run_id}-{cid}", {"run_id": None, "session_id": None, "case_run_id": run_id,
                                                           "case_id": cid},
                            claimed.get("model_policy"), budget_left)
        reply, problems, model, cost, error = await self.ask(sess, case_task(case),
                                                             lambda raw: check_case(raw, plan_ids, known))
        if reply is None or error or problems:
            # No valid reply. The reply route needs an action, so the safest
            # (escalate) is sent with `error` set: the core must not score it.
            why = (error or "; ".join(problems) or "no reply")[:300]
            await core.reply_case(cid, {"run_id": run_id, "action": "escalate", "plan_id": None,
                                        "reason": "No valid reply was produced.", "model": model,
                                        "cost_usd": round(cost, 8), "error": why})
            return "failed"
        await core.reply_case(cid, {"run_id": run_id, "action": reply["action"], "plan_id": reply["plan_id"],
                                    "reason": reply["reason"], "model": model, "cost_usd": round(cost, 8)})
        return "done"


# --- Notes (M3/M4) -----------------------------------------------------------

def check_note(raw: Any, measures: dict[str, dict[str, Any]], unread: set[str], known: set[int],
               lo: int = 3, hi: int = 5) -> tuple[dict | None, list[str]]:
    """The worker's own look before the core's review: closed measure list,
    comparisons, units, 3 to 5 conditions, facts that exist."""
    try:
        d = NoteDraft.model_validate(raw).model_dump()
    except ValidationError as exc:
        return None, [f"{'.'.join(str(p) for p in e['loc'])}: {e['msg']}" for e in exc.errors()[:8]]
    problems: list[str] = []
    n = len(d["conditions"])
    if not lo <= n <= hi:
        problems.append(f"a note has {lo} to {hi} conditions, not {n}")
    used: set[str] = set()
    for i, c in enumerate(d["conditions"], start=1):
        m = measures.get(c["measure"])
        if m is None:
            problems.append(f"condition {i}: {c['measure']} is not one of the measures Mandate can read")
            continue
        if c["measure"] in unread:
            problems.append(f"condition {i}: {c['measure']} could not be read today; choose another measure")
        if c["measure"] in used:
            problems.append(f"condition {i}: {c['measure']} is used twice")
        used.add(c["measure"])
        if m.get("unit") == "word":
            if c["op"] != "eq" or (c.get("limit_text") or "").strip().lower() not in ("none", "live"):
                problems.append(f"condition {i}: {c['measure']} is a word; use op eq with limit_text none or live")
            c["limit"] = None
        else:
            if c["op"] == "eq":
                problems.append(f"condition {i}: a figure takes lt, lte, gt or gte")
            if c.get("limit") is None:
                problems.append(f"condition {i} has no limit")
            elif m.get("unit") == "share" and not 0 <= c["limit"] <= 1:
                problems.append(f"condition {i}: a share is a fraction from 0 to 1 (45% is 0.45)")
            c["limit_text"] = None
        c["fact_ids"] = list(dict.fromkeys([*c["fact_ids"], *fact_tokens(c["why"])]))
    cited = set(fact_tokens(d["case_for"]))
    for c in d["conditions"]:
        cited |= set(c["fact_ids"])
    unknown = sorted(cited - known)
    if unknown:
        problems.append("cites facts that do not exist: " + ", ".join(map(str, unknown)))
    return d, problems


def check_against(raw: Any, known: set[int]) -> tuple[dict | None, list[str]]:
    try:
        d = CaseAgainst.model_validate(raw).model_dump()
    except ValidationError as exc:
        return None, [f"{'.'.join(str(p) for p in e['loc'])}: {e['msg']}" for e in exc.errors()[:8]]
    unknown = sorted(set(fact_tokens(d["case_against"])) - known)
    return d, ([f"cites facts that do not exist: {', '.join(map(str, unknown))}"] if unknown else [])


def note_facts(claimed: dict[str, Any]) -> list[str]:
    out = []
    for f in claimed.get("facts") or []:
        if isinstance(f, dict) and f.get("id") is not None:
            out.append("- {fact:%s} %s: %s (measure %s, unit %s)" % (
                f["id"], f.get("label") or f.get("measure"), f.get("display"), f.get("measure") or "price", f.get("unit") or ""))
    return out


class NoteWriter(_Base):
    """A coin's note: the analyst (case, call, conditions), then the doubter
    (the case against), then the core's review and number check, once more
    with what was refused."""
    role = "analyst"

    def _session(self, role: str, core: CoreAPI, ctx: ToolContext, nid: int, policy: Any, budget_left: float | None) -> Session:
        return Session(core=core, runner=self.runner, host=self.host, settings=self.settings, role=role,
                       spec=self.registry[role], job=jobs.resolve(policy, self.file_policy)[role], ctx=ctx,
                       run_dir=self.settings.work_dir / "notes" / str(nid), cost_refs={"note_id": nid},
                       budget_left=budget_left, heartbeat_seconds=0, tools=())

    async def run(self, claimed: dict[str, Any]) -> str:
        note = claimed["note"]
        nid = int(note["id"])
        token = note.get("token") or {}
        name = token.get("symbol") or token.get("mint") or "the token"
        core = self.core
        budget_left = claimed.get("budget_left_usd")
        budget_left = float(budget_left) if isinstance(budget_left, (int, float)) and not isinstance(budget_left, bool) else None
        measures = {str(m["id"]): m for m in claimed.get("measures") or [] if isinstance(m, dict) and m.get("id")}
        unread = {str(u.get("measure")) for u in claimed.get("unread") or [] if isinstance(u, dict)}
        known = {int(f["id"]) for f in claimed.get("facts") or [] if isinstance(f, dict) and f.get("id") is not None}
        lo, hi = int(claimed.get("min_conditions") or 3), int(claimed.get("max_conditions") or 5)
        policy = note.get("model_policy")
        bench = str(claimed.get("benchmark") or "SOL")
        ctx = ToolContext(core=core, role="analyst", run_facts=set(known))
        brief = [
            f"A note on {name} for {APP_NAME} (mint {token.get('mint')}). THE CALL is against {bench} over the next 7 days.",
            "FACTS (cite as {fact:<id>}):", *note_facts(claimed),
            "MEASURES a condition may use (id, label, unit):",
            *[json.dumps({k: m.get(k) for k in ("id", "label", "unit")}, ensure_ascii=False) for m in measures.values()],
            "COULD NOT BE READ TODAY (do not use): " + (", ".join(
                f"{u.get('measure')} ({u.get('why')})" for u in claimed.get("unread") or [] if isinstance(u, dict)) or "none"),
        ]
        cost, model = 0.0, ""
        problems: list[str] = []
        for attempt in (1, 2):
            again = ("\n\nYOUR LAST NOTE WAS REFUSED: " + "; ".join(problems) + ". Write it again, complete.") if problems else ""
            sess = self._session("analyst", core, ctx, nid, policy, budget_left)
            draft, p1, model, c1, err = await self.ask(
                sess, "\n".join([*brief, f"Return a NoteDraft with {lo} to {hi} conditions."]) + again,
                lambda raw: check_note(raw, measures, unread, known, lo, hi))
            cost += c1
            if budget_left is not None:
                budget_left -= c1
            if err or draft is None or p1:
                why = (err or "; ".join(p1) or "no reply")[:500]
                await core.answer_note(nid, {"model": model, "attempt": attempt, "error": "The analyst gave no usable note: " + why})
                return "failed"
            draft["call"]["benchmark"] = bench  # the core decides it: SOL, or BTC for SOL itself
            dsess = self._session("note_doubter", core, ToolContext(core=core, role="note_doubter", run_facts=set(known)),
                                  nid, policy, budget_left)
            against, p2, dmodel, c2, err = await self.ask(dsess, "\n".join([
                *brief[:2 + len(note_facts(claimed))],
                "THE CASE: " + draft["case_for"],
                "THE CALL: " + json.dumps(draft["call"]),
                "THE CONDITIONS:", *[json.dumps(c, ensure_ascii=False) for c in draft["conditions"]],
                "Return a CaseAgainst.",
            ]) + again, lambda raw: check_against(raw, known))
            cost += c2
            if budget_left is not None:
                budget_left -= c2
            if err or against is None or p2:
                why = (err or "; ".join(p2) or "no reply")[:500]
                await core.answer_note(nid, {"model": model, "attempt": attempt, "error": "The doubter gave no usable case against: " + why})
                return "failed"
            body = {"case_for": draft["case_for"], "case_against": against["case_against"],
                    "conditions": [{k: c.get(k) for k in ("measure", "op", "limit", "limit_text", "why", "fact_ids")}
                                   for c in draft["conditions"]],
                    "call": draft["call"], "model": model if model == dmodel else f"{model} and {dmodel}", "attempt": attempt}
            got = await core.answer_note(nid, body)
            if got.get("ok"):
                return "ready"
            problems = [str(p) for p in got.get("problems") or []]
            if not got.get("retry"):
                return str(got.get("status") or "refused")
        return "refused"
