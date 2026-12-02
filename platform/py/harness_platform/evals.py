"""The eval set and its replay (ROADMAP phase 5, M8).

A case (worker/evals/cases/<slug>.json) is a subject frozen on a date: the
source pages research read (snapshots), every model reply the roles gave
(recorded, the same chat completion shape the M2 replay fixtures use), the
agent versions those replies were recorded for, the dated outcome, the
findings a good case should reach, the claims it must never make, and the
attacks a good Contrarian makes.

Replay never calls an AI service. `run_set` scores each case from its
recorded replies through the same code research uses: the role and
Report schemas, and the synthesis claim check. A case whose replies were
recorded for an agent version the registry no longer has is reported as
`needs_recording`, not scored: replaying a changed prompt needs new
replies, and recording them is a paid, operator approved step that this
module does not take. The full pipeline replay (run_bundle on a test
database, every fetch served from the case's snapshots) is in
tests/test_evals.py.

Metrics per case: finding recall (expected findings the report's claims
reach), citation validity (claims whose source is a case snapshot and
whose excerpt is in it), forbidden claim rate, direction correctness and
Brier against the outcome, Contrarian hit rate (expected attacks made),
claims the check dropped, turns, tokens and cost at the embedded price
table. The core's ReplayEval (core/internal/workflow/replay.go) reads the
rows this writes to eval_runs and computes the score metrics from the
claim rows with the Go scorer.

    python -m worker.evals [--set m8-v1]           print the summary
    python -m worker.evals --record --set m8-v1     also write eval_runs (DATABASE_URL)
"""
from __future__ import annotations

import hashlib
import json
import os
import re
import sys
from datetime import datetime, timezone
from decimal import Decimal
from pathlib import Path
from typing import Any

from .agents import RESEARCHERS, Team, load_registry
from .host import current


def drop_unknown_claims(*args: Any, **kwargs: Any) -> Any:
    """The caller's claim check (host.py: claims)."""
    return current().need("claims").drop_unknown_claims(*args, **kwargs)

ROOT = Path(os.environ.get("HARNESS_APP_ROOT", "/app"))
DEFAULT_SET = "m8-v1"
DEFAULT_BAND_PCT = 15.0
PRICED_AS = ("deepseek", "deepseek-v4-pro")  # the replay policy's model, for a cost figure


def cases_dir() -> Path:
    return ROOT / "evals" / "cases"


def load_cases(set_tag: str | None = None, directory: Path | None = None) -> list[dict[str, Any]]:
    out = []
    for path in sorted((directory or cases_dir()).glob("*.json")):
        case = json.loads(path.read_text())
        if set_tag is None or case.get("set_tag") == set_tag:
            out.append(case)
    return out


def set_hash(registry=None) -> str:
    """One hash for the prompts and schemas of every agent: the eval_runs
    prompt_hash, so two runs on the same prompts compare."""
    registry = registry or load_registry(overrides=False)
    parts = [f"{n}:{s.version}:{s.prompt_hash}:{s.schema_hash}" for n, s in sorted(registry.items())]
    return hashlib.sha256("|".join(parts).encode()).hexdigest()[:12]


def _final(reply: Any) -> tuple[dict[str, Any] | None, int, dict[str, Any]]:
    """The last reply's JSON content, the number of replies (turns), and
    the summed usage."""
    replies = reply if isinstance(reply, list) else [reply]
    usage: dict[str, int] = {}
    for r in replies:
        for k, v in (r.get("usage") or {}).items():
            if isinstance(v, int):
                usage[k] = usage.get(k, 0) + v
    content = (replies[-1].get("choices") or [{}])[0].get("message", {}).get("content") or ""
    try:
        return json.loads(content), len(replies), usage
    except (TypeError, ValueError):
        return None, len(replies), usage


def _norm(s: str) -> str:
    return re.sub(r"\s+", " ", (s or "").lower()).strip()


def _cost(usages: list[dict[str, Any]], as_of: datetime) -> float:
    from . import prices
    from .loops import price_call
    table = prices.embedded()
    total = Decimal(0)
    for u in usages:
        row = price_call(PRICED_AS[0], PRICED_AS[1], u, as_of, table)
        total += row.cost_usd if row.cost_usd is not None else (row.estimated_usd or Decimal(0))
    return float(total)


def direction_correct(direction: str, excess_pct: float, band_pct: float) -> bool | None:
    """The retro's rule (core/internal/retro/grade.go DirectionCorrect)."""
    if direction == "undervalued":
        return excess_pct > band_pct
    if direction == "overvalued":
        return excess_pct < -band_pct
    if direction == "neutral":
        return abs(excess_pct) <= band_pct
    return None


def score_case(case: dict[str, Any], registry=None, team: Team | None = None) -> dict[str, Any]:
    """One case's item: its status, metrics and the claim rows the Go
    scorer reads. Never calls a model. team names the roles (the research
    app's crypto team when None)."""
    researchers = team.researchers if team else RESEARCHERS
    contrarian_role = team.contrarian if team else "contrarian"
    synthesis_role = team.synthesis if team else "synthesis"
    SCHEMAS = current().need("schemas").SCHEMAS
    registry = registry or load_registry(overrides=False)
    item: dict[str, Any] = {"slug": case["slug"], "label": case.get("label"), "subject_id": case["slug"]}
    recorded = case.get("recorded_for") or {}
    stale = sorted(r for r, v in recorded.items() if r in registry and registry[r].agent_version != v)
    missing = sorted(r for r in (synthesis_role, contrarian_role, *researchers) if r not in (case.get("replies") or {}))
    if stale or missing:
        item["status"] = "needs_recording"
        item["reason"] = ("replies recorded for older prompts: " + ", ".join(f"{r} ({recorded[r]})" for r in stale)) if stale \
            else "no recorded reply for " + ", ".join(missing)
        return item

    usages: list[dict[str, Any]] = []
    turns = 0
    produced: dict[str, dict[str, Any]] = {}
    for r in researchers:
        out, n, u = _final(case["replies"][r])
        turns += n
        usages.append(u)
        if out is not None:
            out = SCHEMAS["RoleReport"].model_validate(out).model_dump()
            for c in out.get("claims", []):
                produced[c["claim_id"]] = c
    contrarian, n, u = _final(case["replies"][contrarian_role])
    turns += n
    usages.append(u)
    if contrarian is not None:
        contrarian = SCHEMAS["ContrarianReport"].model_validate(contrarian).model_dump()
        for c in contrarian.get("new_risk_claims") or []:
            produced[c["claim_id"]] = c
    report, n, u = _final(case["replies"][synthesis_role])
    turns += n
    usages.append(u)
    if report is None:
        item.update(status="failed", reason="the recorded synthesis reply is not JSON")
        return item
    report = SCHEMAS["Report"].model_validate(report).model_dump()
    dropped = drop_unknown_claims(report, produced)
    claims = report.get("claims") or []

    exp = case.get("expected") or {}
    findings = exp.get("findings") or []
    hit = 0
    for f in findings:
        words = [_norm(w) for w in f.get("any", [])]
        if any(c.get("component") == f.get("component") and any(w in _norm(c.get("claim", "") + " " + c.get("excerpt", "")) for w in words)
               for c in claims):
            hit += 1
    snaps = {u: _norm(b) for u, b in (case.get("snapshots") or {}).items()}
    valid = sum(1 for c in claims if c.get("source_url") in snaps and _norm(c.get("excerpt", "")) in snaps[c["source_url"]])
    text = _norm(" ".join([report.get("thesis", ""), report.get("summary", "")] + [c.get("claim", "") for c in claims]))
    forbidden = exp.get("forbidden") or []
    said = [w for w in forbidden if _norm(w) in text]
    attacks = exp.get("attacks") or []
    made = _norm(" ".join(a.get("attack", "") + " " + (a.get("resolving_fact") or "") for a in (contrarian or {}).get("attacks", [])))
    attack_hits = sum(1 for a in attacks if any(_norm(w) in made for w in a.get("any", [])))

    outcome = case.get("outcome") or {}
    excess = outcome.get("excess_return_pct")
    band = float(report.get("outperformance_band_pct") or DEFAULT_BAND_PCT)
    conf = float(report.get("confidence") or 0)
    correct = direction_correct(report.get("direction", ""), float(excess), band) if excess is not None else None
    as_of = datetime.fromisoformat(case.get("as_of", "2026-01-01")).replace(tzinfo=timezone.utc)
    tokens = sum(u.get("total_tokens", 0) for u in usages)
    item.update(
        status="scored",
        direction=report.get("direction"), confidence=conf, band_pct=band, excess_return_pct=excess,
        direction_correct=correct, brier=None if correct is None else round((conf - (1.0 if correct else 0.0)) ** 2, 6),
        # the evidence rows the Go scorer reads: every claim the bundle produced
        rows=[{"component": c.get("component"), "reliability": c.get("reliability", "unknown"), "supports": bool(c.get("supports", True))}
              for c in produced.values()],
        metrics={
            "finding_recall": round(hit / len(findings), 4) if findings else None,
            "citation_validity": round(valid / len(claims), 4) if claims else None,
            "forbidden_claim_rate": round(len(said) / len(forbidden), 4) if forbidden else None,
            "contrarian_hit_rate": round(attack_hits / len(attacks), 4) if attacks else None,
            "claims_dropped": len(dropped), "turns": turns, "tokens": tokens, "cost_usd": round(_cost(usages, as_of), 8),
        },
        forbidden_said=said, dropped_claim_ids=dropped,
    )
    return item


def _mean(xs: list[float]) -> float | None:
    xs = [x for x in xs if x is not None]
    return round(sum(xs) / len(xs), 4) if xs else None


def run_set(set_tag: str = DEFAULT_SET, directory: Path | None = None) -> dict[str, Any]:
    """Score every case in the set from its recorded replies."""
    registry = load_registry(overrides=False)
    items = [score_case(c, registry) for c in load_cases(set_tag, directory)]
    scored = [i for i in items if i["status"] == "scored"]
    agg: dict[str, Any] = {}
    for k in ("finding_recall", "citation_validity", "forbidden_claim_rate", "contrarian_hit_rate", "turns", "tokens", "cost_usd"):
        agg[k] = _mean([i["metrics"][k] for i in scored])
    agg["brier"] = _mean([i["brier"] for i in scored])
    agg["direction_accuracy"] = _mean([1.0 if i["direction_correct"] else 0.0 for i in scored if i["direction_correct"] is not None])
    agg["claims_dropped"] = sum(i["metrics"]["claims_dropped"] for i in scored)
    return {"set_tag": set_tag, "prompt_hash": set_hash(registry), "versions": {n: s.agent_version for n, s in sorted(registry.items())},
            "items": items, "scored": len(scored), "needs_recording": sum(1 for i in items if i["status"] == "needs_recording"),
            "aggregate": agg, "mode": "recorded", "ai_calls": 0}


def load_into(conn, set_tag: str = DEFAULT_SET, directory: Path | None = None) -> int:
    """Upsert the set's cases into eval_cases (subject, outcome, expected;
    the replies stay in the files). Returns how many."""
    n = 0
    for c in load_cases(set_tag, directory):
        conn.execute("""insert into eval_cases (slug, subject, as_of, outcome, expected, set_tag, split, frozen_at)
                        values (%s, %s, %s, %s, %s, %s, 'heldout', now())
                        on conflict (slug) do update set subject = excluded.subject, as_of = excluded.as_of, outcome = excluded.outcome,
                            expected = excluded.expected, set_tag = excluded.set_tag""",
                     (c["slug"], json.dumps(c["subject"]), c.get("as_of"), json.dumps(c.get("outcome") or {}),
                      json.dumps(c.get("expected") or {}), c.get("set_tag")))
        n += 1
    return n


def record(conn, summary: dict[str, Any], proposal_id: str | None = None) -> str:
    """Write one eval_runs row of kind replay; the verdict is the core's."""
    row = conn.execute("""insert into eval_runs (kind, set_tag, prompt_hash, proposal_id, metrics, items, cost_usd, finished_at)
                          values ('replay', %s, %s, %s, %s, %s, 0, now()) returning id::text""",
                       (summary["set_tag"], summary["prompt_hash"], proposal_id, json.dumps(summary, default=str), summary["scored"])).fetchone()
    return row["id"] if isinstance(row, dict) else row[0]


def run_job(conn, job: dict[str, Any]) -> None:
    """Job kind eval_replay, queued by the core's ReplayEval: score the set
    from recorded replies and write eval_runs. No AI call is made, so the
    job never waits on a provider."""
    subject = job.get("subject") or {}
    if isinstance(subject, str):
        subject = json.loads(subject)
    set_tag = subject.get("set_tag") or DEFAULT_SET
    try:
        load_into(conn, set_tag)
        summary = run_set(set_tag)
        want = subject.get("prompt_hash")
        if want and want != summary["prompt_hash"]:
            summary["note"] = (f"the proposal's prompts ({want}) are not the ones in this worker ({summary['prompt_hash']}); "
                               "the run scores the worker's prompts")
        eval_id = record(conn, summary, subject.get("proposal_id"))
        conn.execute("update jobs set status = 'done', finished_at = now(), error = null where id = %s", (job["id"],))
        print(f"eval_replay {set_tag}: {summary['scored']} scored, {summary['needs_recording']} need recording, eval_run {eval_id}", flush=True)
    except Exception as exc:  # a broken case file fails the job, not the worker
        conn.execute("update jobs set status = 'failed', finished_at = now(), error = %s where id = %s", (f"{type(exc).__name__}: {exc}"[:500], job["id"]))


def main(argv: list[str]) -> int:
    set_tag = argv[argv.index("--set") + 1] if "--set" in argv else DEFAULT_SET
    summary = run_set(set_tag)
    if "--record" in argv:
        conn = current().need("db").connect()
        load_into(conn, set_tag)
        summary["eval_run_id"] = record(conn, summary)
    print(json.dumps({k: v for k, v in summary.items() if k != "items"} | {"items": [
        {k: i.get(k) for k in ("slug", "status", "direction", "direction_correct", "brier", "metrics", "reason")} for i in summary["items"]]},
        indent=2, default=str))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
