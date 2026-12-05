"""theme_note: the daily theme review's one cheap call per changed theme
(core/internal/themes/review.go).

The core already worked out, in code, what changed in a theme (its leader,
members, breadth, strength against BTC or SPY, the category's share, the
volume, its conditions, news) and its stage word. This call only says what
changed and why, in at most two sentences, from those facts and nothing
else, so it cannot invent a number. The note is written onto the review
item and shown on the theme's card.

At most themes_review_ai_cap notes a day (UTC, default 2): past it the job
finishes with no call. The call is the classify tier through the bound
policy's fallback chain, ledgered as kind 'theme' and paid from the Themes
budget (its job kind sits in that stage). A research note, never advice: a
buy or sell wording, an em dash or an en dash is rewritten in code.
"""
from __future__ import annotations

import json
import time
import traceback
from typing import Any, Optional

from .. import db, live
from ..review import clean

VERSION = "theme-note-v1"
DEFAULT_CAP = 2
NOTE_MAX = 360
NOTE_TOKENS = 400

SYSTEM = ("You write short research notes on a market theme, from facts that were computed in code: what changed "
          "in the theme today and why it matters for its thesis. You never invent a number, a date, a coin, a "
          "ticker or a source; you use only what you are given. You write research notes, never advice: no buy, "
          "sell, add, trim, hold or exit wording, no recommendation. You reply with one JSON object and nothing "
          "else. Never use an em dash or an en dash.")


def daily_cap(conn) -> int:
    v = live._knob(conn, "themes_review_ai_cap")
    try:
        n = int(v if v is not None else DEFAULT_CAP)
    except (TypeError, ValueError):
        n = DEFAULT_CAP
    return max(0, min(10, n))


def notes_today(conn) -> int:
    """Notes that made a model call today (UTC)."""
    row = conn.execute(
        """select count(*) as n from runs r join jobs j on j.id = r.job_id
           where j.kind = 'theme_note' and r.prompt_version = %s
             and r.started_at >= (now() at time zone 'utc')::date at time zone 'utc'
             and coalesce((r.report->>'called')::boolean, false)""", (VERSION,)).fetchone()
    return int(row["n"] if row else 0)


def load_item(conn, item_id: str) -> Optional[dict]:
    return conn.execute(
        """select i.id::text as id, i.theme_id::text as theme_id, i.stage, coalesce(i.prev_stage, '') as prev_stage,
                  i.changes, i.facts, i.line, coalesce(i.note, '') as note, t.name, t.market, t.status,
                  t.subject_id::text as subject_id
           from theme_review_items i join themes t on t.id = i.theme_id where i.id = %s""", (item_id,)).fetchone()


def _num(v: Any, places: int = 1) -> str:
    try:
        f = float(v)
    except (TypeError, ValueError):
        return "n/a"
    return f"{f:+.{places}f}" if places == 1 else f"{f:.{places}f}"


STAGES = {"emerging": "Emerging", "building": "Building", "leading": "Leading", "fading": "Fading", "ended": "Ended"}


def note_prompt(item: dict) -> str:
    f = item.get("facts") or {}
    if isinstance(f, str):
        f = json.loads(f or "{}")
    changes = item.get("changes") or []
    if isinstance(changes, str):
        changes = json.loads(changes or "[]")
    bench = f.get("benchmark") or ("SPY" if item.get("market") == "stocks" else "BTC")
    lines = [f"THEME: {item['name']} ({item.get('market') or 'crypto'}), measured against {bench}.",
             f"Status: {item.get('status')}. Stage the review gave it: {STAGES.get(item['stage'], item['stage'])}"
             + (f" (yesterday {STAGES.get(item['prev_stage'], item['prev_stage'])})." if item.get("prev_stage") else "."),
             f"Members: {f.get('members')}; leader: {f.get('leader') or 'none'}"
             + (f" (before: {f.get('prev_leader')})" if f.get("prev_leader") and f.get("prev_leader") != f.get("leader") else "") + "."]
    if f.get("basket_30d") is not None:
        lines.append(f"Basket against {bench}: {_num(f.get('basket_30d'))}% over 30 days (a week ago {_num(f.get('basket_30d_7d_ago'))}%), "
                     f"{_num(f.get('basket_7d'))}% over 7 days.")
    if f.get("breadth_30d") is not None:
        lines.append(f"Breadth: {f.get('breadth_30d')}% of members up (a week ago {f.get('breadth_30d_7d_ago')}%).")
    if f.get("volume_ratio") is not None:
        lines.append(f"Volume against its month: {f.get('volume_ratio')}x (the day before {f.get('volume_ratio_day_before')}x).")
    conds = f.get("conditions") or []
    if conds:
        lines.append("Thesis conditions:")
        for c in conds[:8]:
            extra = ""
            if c.get("loose"):
                extra = f" (can hardly fail: {c['loose']})"
            elif c.get("faulty"):
                extra = f" (faulty: {c['faulty']})"
            lines.append(f"  {c.get('state')} ({c.get('severity')}): {c.get('claim')}{extra}")
    lines += ["", "WHAT CHANGED (computed in code, most important first):"] + [f"  {c.get('line')}" for c in changes[:8]]
    lines += ["", "Return exactly this JSON object:",
              '{"note": "at most two sentences, under 300 characters: what changed in this theme today and what it '
              'means for its thesis, in plain words"}',
              "Rules: only the facts above; a research note, never advice; no em dash or en dash."]
    return "\n".join(lines)


def validate_note(obj: Any) -> tuple[Optional[str], list[str]]:
    if not isinstance(obj, dict):
        return None, ["the reply was not a JSON object"]
    note = clean(obj.get("note"), NOTE_MAX)
    if not note:
        return None, ["note is empty"]
    return note, []


def _subject(job: dict) -> dict:
    s = job.get("subject")
    if isinstance(s, str):
        s = json.loads(s or "{}")
    return s or {}


def _skip(conn, job: dict, subject_id: Optional[str], why: str, **extra) -> dict:
    run_id = db.start_run(conn, job["id"], "none", VERSION, subject_id)
    db.finish_run(conn, run_id, job["id"], "done", [], 0, {"called": False, "reason": why, **extra}, None, job_status="done")
    return {"ok": True, "called": False, "reason": why}


def run_theme_note(conn, job: dict, *, caller=None) -> dict:
    """Run one theme_note job end to end. `caller` is injectable (tests);
    by default the bound policy's classify model with its fallbacks."""
    from ..loops import ledger_sink
    from ..models import ProviderUnavailable, is_provider_outage

    s = _subject(job)
    item = load_item(conn, s.get("review_item_id")) if s.get("review_item_id") else None
    if item is None:
        conn.execute("update jobs set status = 'failed', finished_at = now(), error = %s where id = %s",
                     ("theme_note: no review item with that id", job["id"]))
        return {"ok": False, "error": "no item"}
    if item["note"]:
        return _skip(conn, job, item["subject_id"], "the note is already written")
    cap, used = daily_cap(conn), notes_today(conn)
    if used >= cap:
        return _skip(conn, job, item["subject_id"], f"the daily cap of {cap} theme notes is reached ({used} today); no AI call made", cap=cap)
    if caller is None:
        from ..thesis.llm import Caller
        caller = Caller(conn)
    model = caller.models("classify") or "none"
    run_id = db.start_run(conn, job["id"], model, VERSION, item["subject_id"])
    started = time.time()
    try:
        with ledger_sink(conn, run_id, "theme"):
            obj = caller.json("classify", SYSTEM, note_prompt(item), max_tokens=NOTE_TOKENS, label=f"theme note {item['name']}")
        note, offences = validate_note(obj)
        if note is None:
            err = "the note failed validation: " + "; ".join(offences)
            db.finish_run(conn, run_id, job["id"], "failed", caller.rows, len(caller.rows) or 1,
                          {"called": True, "offences": offences}, err, job_status="failed")
            return {"ok": False, "called": True, "offences": offences}
        conn.execute("update theme_review_items set note = %s, note_model = %s, note_at = now() where id = %s",
                     (note, model, item["id"]))
        report = {"called": True, "note": note, "seconds": round(time.time() - started, 1)}
        db.finish_run(conn, run_id, job["id"], "done", caller.rows, len(caller.rows) or 1, report, None, job_status="done")
        return {"ok": True, **report}
    except ProviderUnavailable as exc:
        db.finish_run(conn, run_id, job["id"], "failed", caller.rows, len(caller.rows) or 1, None, str(exc)[:500], job_status=None)
        db.requeue_job(conn, job["id"], 20, f"waiting: {exc}"[:500])
        return {"ok": False, "error": str(exc)}
    except Exception as exc:
        err = f"{type(exc).__name__}: {exc}"[:500]
        traceback.print_exc()
        if is_provider_outage(err):
            db.finish_run(conn, run_id, job["id"], "failed", caller.rows, len(caller.rows) or 1, None, err, job_status=None)
            db.requeue_job(conn, job["id"], 20, "waiting: provider outage")
        else:
            db.finish_run(conn, run_id, job["id"], "failed", caller.rows, len(caller.rows) or 1, {"called": True}, err, job_status="failed")
        return {"ok": False, "error": err}
