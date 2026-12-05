"""Carried from crypto-research-harness worker/worker/thesis/__init__.py.

The thesis engine's four job kinds, run in Mandate's worker:

    fact_pack        build the coin's fact pack and store it through the core
    thesis_build     research, compile, the freeze and the cooldown; the
                     frozen thesis writes the coin's note
    predicate_check  the daily pass over a coin's active thesis

The harness's fourth kind, book_review (ranking a portfolio), is not carried.

What changed: there is no database here. A job is claimed from the core
(POST /internal/thesis/claim), every read and write goes through the core's
internal routes (core_sync.SyncCore), and each model response's cost row is
posted to the core as it returns (thesis/llm.py). `dispatch` runs one claimed
job in a thread and closes it with POST /internal/thesis/jobs/{id}/finish.
"""
from __future__ import annotations

import json
import time
import traceback
from typing import Any

from ..facts import book as _book
from ..facts import llm as _llm

KINDS = ("fact_pack", "predicate_check", "thesis_build")
AI_KINDS = ("predicate_check", "thesis_build")
VERSIONS = {"fact_pack": "fact-pack-v1", "predicate_check": "thesis-monitor-v1", "thesis_build": "thesis-engine-v1"}
PACK_MAX_AGE_HOURS = 36


def _subject(job: dict) -> dict:
    s = job.get("subject")
    if isinstance(s, str):
        s = json.loads(s or "{}")
    return s or {}


def _jsonable(v: Any) -> Any:
    return json.loads(json.dumps(v, default=str))


def coin_of(job: dict, claimed: dict | None = None) -> dict:
    """The job's coin: {mint, symbol, name, coin_id}, from the subject, else the note."""
    s = _subject(job)
    tok = ((claimed or {}).get("note") or {}).get("token") or {}
    return {"mint": s.get("mint") or tok.get("mint") or job.get("mint"), "symbol": s.get("symbol") or tok.get("symbol"),
            "name": s.get("name") or tok.get("name"), "coin_id": s.get("coin_id") or tok.get("coin_id")}


def store_pack(core, mint: str, pack: dict, job_id: int | None = None) -> dict:
    """Store the coin's newest pack and its build run, with whether the
    trigger hash moved and the field level diff; its facts become the
    facts a note may cite. Returns {changed, diff, fact_ids}."""
    from ..facts.hash import trigger_diff
    from ..facts.pack import facts_for_note

    prev = core.stored_pack(mint, max_age_hours=24 * 3650)
    old_pack = (prev or {}).get("pack")
    changed = prev is None or (old_pack or {}).get("trigger_hash") != pack.get("trigger_hash")
    diff = trigger_diff(old_pack, pack) if changed else {}
    got = core.save_pack({"job_id": job_id, "mint": mint, "coin_id": pack.get("coingecko_id") or "",
                          "pack": _jsonable(pack), "fact_hash": pack.get("fact_hash") or "",
                          "trigger_hash": pack.get("trigger_hash") or "", "build_seconds": pack.get("build_seconds"),
                          "coverage": _jsonable(pack.get("coverage") or {}), "failures": _jsonable(pack.get("failures") or []),
                          "changed": changed, "diff": _jsonable(diff), "facts": _jsonable(facts_for_note(pack))})
    return {"changed": changed, "diff": diff, "fact_ids": got.get("fact_ids") or {}, "queued": got.get("queued")}


def stored_pack(core, mint: str, max_age_hours: float = PACK_MAX_AGE_HOURS) -> tuple[dict | None, dict]:
    got = core.stored_pack(mint, max_age_hours=max_age_hours)
    if not got:
        return None, {}
    return got.get("pack"), got.get("fact_ids") or {}


# ---- the jobs ----

def run_fact_pack(core, job: dict, claimed: dict) -> dict:
    from ..facts.pack import build_fact_pack

    coin = coin_of(job, claimed)
    if not coin["mint"]:
        raise ValueError("fact_pack needs the coin's mint")
    pack = build_fact_pack(None, coin["mint"])
    stored = store_pack(core, coin["mint"], pack, job.get("id"))
    return {"mint": coin["mint"], "fact_hash": pack.get("fact_hash"), "trigger_hash": pack.get("trigger_hash"),
            "coverage": pack.get("coverage"), "failures": len(pack.get("failures") or []), "changed": stored["changed"],
            "diff": stored["diff"], "facts": len(stored["fact_ids"]), "coingecko_calls": core.cg_calls,
            "queued": stored.get("queued")}


def run_predicate_check(core, job: dict, claimed: dict) -> dict:
    from . import monitor

    coin = coin_of(job, claimed)
    if not coin["mint"]:
        raise ValueError("predicate_check needs the coin's mint")

    def ctx_for(thesis: dict):
        pack, _ = stored_pack(core, thesis["mint"])
        if not pack:
            return None
        if not coin.get("coin_id") and pack.get("coingecko_id"):
            _book.current().add({**coin, "coin_id": pack["coingecko_id"]})
        return {"metric_evaluator": monitor.pack_evaluator(pack)}

    return monitor.run_daily_pass(core, coin["mint"], ctx_for)


def run_thesis_build(core, job: dict, claimed: dict) -> dict:
    from . import engine

    s = _subject(job)
    coin = coin_of(job, claimed)
    if not coin["mint"]:
        raise ValueError("thesis_build needs the coin's mint")
    from .grounding import enabled as grounding_on

    note = claimed.get("note") or {}
    status = s.get("status") or ("proposed" if s.get("reason") in ("fact_change", "predicate_trip") else "active")
    pack, fact_ids = stored_pack(core, coin["mint"])
    return engine.build_thesis_blocking(None, coin["mint"], int(s.get("horizon_months") or 12),
                                        user_reason=s.get("user_reason"), force=bool(s.get("force") or job.get("note_id")),
                                        use_grounding=grounding_on(), persist=True, status=status, core=core,
                                        note_id=job.get("note_id"), benchmark=note.get("benchmark") or "SOL",
                                        pack=pack, fact_ids=fact_ids if pack else None)


RUNNERS = {"fact_pack": run_fact_pack, "predicate_check": run_predicate_check, "thesis_build": run_thesis_build}


def dispatch(core, claimed: dict, caller=None) -> dict:
    """Run one claimed job end to end: bind the book and the model caller,
    do the work, close the job with its result. Returns the result."""
    from .llm import LimitSpent, NoModel

    job = claimed.get("job") or {}
    kind = job.get("kind")
    if kind not in RUNNERS:
        raise ValueError(f"thesis.dispatch does not handle job kind {kind!r}")
    coin = coin_of(job, claimed)
    book = _book.Book(core, [coin] if coin.get("mint") else [])
    btok, ltok = _book.bind(book), _llm.bind(caller)
    started = time.time()
    try:
        result = RUNNERS[kind](core, job, claimed)
        ok = not (isinstance(result, dict) and result.get("ok") is False and result.get("stage") not in ("cooldown",))
        report = {"kind": kind, "version": VERSIONS[kind], "result": _jsonable(result),
                  "calls": getattr(caller, "calls", []), "cost_usd": round(getattr(caller, "cost_usd", 0.0), 6),
                  "seconds": round(time.time() - started, 1)}
        err = "" if ok else str(result.get("error") or "failed")[:500]
        core.finish(job["id"], "done" if ok else "failed", report, err)
        return report
    except (LimitSpent, NoModel) as exc:
        core.finish(job["id"], "retry", None, f"waiting: {exc}", wait_seconds=3600)
        return {"kind": kind, "waiting": str(exc)}
    except Exception as exc:
        err = f"{type(exc).__name__}: {exc}"[:500]
        traceback.print_exc()
        from longtail_worker.models import is_provider_outage
        if is_provider_outage(err):
            core.finish(job["id"], "retry", None, "waiting: provider outage", wait_seconds=1200)
        else:
            core.finish(job["id"], "failed", None, err)
        return {"kind": kind, "error": err}
    finally:
        _llm.unbind(ltok)
        _book.unbind(btok)
