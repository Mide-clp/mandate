"""The daily portfolio review's two cheap calls (core/internal/portfolio/review.go).

position_note: one classify-tier call per open position per day. The core
already worked out, in code, what changed (the price on the day and against
the thesis's targets, each condition's state, new SEC filings, the fact
pack's moves, how old the research is) and what would be worth a look; the
call only puts that in at most two sentences. It sees nothing else, so it
cannot invent a number. The note is written onto the review item.

idea_lines: one classify-tier call a day for the similar assets the review
added to Portfolio ideas: one line each on why it fits next to the position
it was found for, from the relations and numbers the core ranked it on.

Both are research notes, never advice: the prompts say so, and anything that
reads as a buy or sell call, or carries an em or en dash, is rewritten in
code before it is stored. Both are ledgered as kind 'other' and paid from the
Portfolio jobs budget (their job kinds sit in that stage). A note already
written, or ideas that already have their line, make no call.
"""
from __future__ import annotations

import json
import re
import time
import traceback
from typing import Any, Optional

from . import db

NOTE_VERSION = "position-note-v1"
LINES_VERSION = "idea-lines-v1"
NOTE_MAX = 360
LINE_MAX = 220
MAX_IDEAS = 20
NOTE_TOKENS = 400
LINES_TOKENS = 1200

_DASHES = re.compile("[\u2012\u2013\u2014\u2015\u2212]")
# The calls a research note never makes, rewritten in place.
ADVICE = re.compile(r"\b(strong buy|buy(ing)? more|buy now|buy the (stock|coin|dip)|sell now|sell (the|some|it|half)\b[\w ]{0,12}|"
                    r"take profits?|trim(ming)? (the )?position|add(ing)? to (the )?position|exit the position|accumulate|"
                    r"(we|i) recommend|you should (buy|sell|hold|add|trim))\b", re.I)

NOTE_SYSTEM = ("You write short research notes on one position of a paper portfolio, from facts that were computed in "
               "code. You never invent a number, a date, a filing or a source; you use only what you are given. "
               "You write research notes, never advice: no buy, sell, add, trim, hold or exit wording, no "
               "recommendation. You reply with one JSON object and nothing else. Never use an em dash or an en dash.")
LINES_SYSTEM = ("You explain in one line each why an asset is worth researching next to a position a paper portfolio "
                "already holds, from relations and numbers computed in code. You never invent a number, a date or a "
                "ticker. You write research notes, never advice: no buy or sell wording, no recommendation. You reply "
                "with one JSON object and nothing else. Never use an em dash or an en dash.")


def clean(text: Any, limit: int) -> str:
    """One stored sentence: no dashes, no advice wording, single spaced,
    cut at a word under the limit."""
    s = _DASHES.sub(",", str(text or "")).strip()
    s = ADVICE.sub("look into it", s)
    s = re.sub(r"\s+", " ", s)
    if len(s) > limit:
        cut = s[:limit].rsplit(" ", 1)[0].rstrip(",;: ")
        s = cut + "."
    return s


def _subject(job: dict) -> dict:
    s = job.get("subject")
    if isinstance(s, str):
        s = json.loads(s or "{}")
    return s or {}


def _num(v: Any, places: int = 2) -> str:
    try:
        f = float(v)
    except (TypeError, ValueError):
        return "n/a"
    if abs(f) >= 1e9:
        return f"{f / 1e9:.1f}B"
    if abs(f) >= 1e6:
        return f"{f / 1e6:.1f}M"
    return f"{f:.{places}f}"


# ---------------------------------------------------------------------------
# position_note
# ---------------------------------------------------------------------------

def load_item(conn, item_id: str) -> Optional[dict]:
    return conn.execute(
        """select i.id::text as id, i.subject_id::text as subject_id, i.status, i.thesis_state, i.facts, i.changes,
                  coalesce(i.action, '') as action, coalesce(i.escalation, '') as escalation, coalesce(i.note, '') as note,
                  coalesce(s.symbol, s.name, s.identifier, '') as ticker, s.kind
           from portfolio_review_items i join subjects s on s.id = i.subject_id where i.id = %s""", (item_id,)).fetchone()


def note_prompt(item: dict) -> str:
    f = item.get("facts") or {}
    if isinstance(f, str):
        f = json.loads(f or "{}")
    lines = [f"POSITION: {item['ticker']} ({item.get('kind')}), held in the paper book {f.get('book') or ''}.",
             f"Status the review gave it: {item['status']}. Thesis state: {item['thesis_state']}."]
    if f.get("price") is not None:
        lines.append(f"Price now {_num(f.get('price'))}; the day before {_num(f.get('prev_price'))}; "
                     f"move on the day {_num(f.get('move_pct'), 1)}%; against the average cost {_num(f.get('gain_pct'), 1)}%.")
    if f.get("target_mid") is not None:
        lines.append(f"Thesis targets: low {_num(f.get('target_low'))}, mid {_num(f.get('target_mid'))}, high {_num(f.get('target_high'))}; "
                     f"stance {f.get('stance') or 'n/a'}.")
    conds = f.get("conditions") or []
    if conds:
        lines.append("Thesis conditions:")
        for c in conds[:8]:
            lines.append(f"  {c.get('state')}{' (new since yesterday)' if c.get('new_trip') else ''}: {c.get('claim')}")
    if f.get("stale"):
        lines.append(f"Out of date because: {f['stale']}.")
    for fl in f.get("filings") or []:
        lines.append(f"New SEC filing: {fl.get('form')} filed {str(fl.get('filed') or '')[:10]}"
                     f"{' (results)' if fl.get('material') else ''}.")
    if f.get("facts_moved"):
        lines.append("The fact pack moved on: " + ", ".join(f["facts_moved"][:6]) + ".")
    if f.get("last_report"):
        lines.append(f"Newest research: {str(f['last_report'])[:10]} ({f.get('research_age_days')} days old), call: {f.get('report_call') or 'n/a'}.")
    else:
        lines.append("No deep dive on file yet.")
    lines += ["", "WHAT CHANGED (computed in code):"] + [f"  {c}" for c in (item.get("changes") or [])]
    lines += ["", f"WHAT THE REVIEW SUGGESTS LOOKING AT: {item.get('action') or 'nothing'}",
              "", "Return exactly this JSON object:",
              '{"note": "at most two sentences, under 300 characters: what changed for this position and what it means '
              'for its thesis, in plain words"}',
              "Rules: only the facts above; a research note, never advice; no em dash or en dash."]
    return "\n".join(lines)


def validate_note(obj: Any) -> tuple[Optional[str], list[str]]:
    if not isinstance(obj, dict):
        return None, ["the reply was not a JSON object"]
    note = clean(obj.get("note"), NOTE_MAX)
    if not note:
        return None, ["note is empty"]
    return note, []


def run_position_note(conn, job: dict, *, caller=None) -> dict:
    from .loops import ledger_sink
    from .models import ProviderUnavailable, is_provider_outage

    s = _subject(job)
    item = load_item(conn, s.get("review_item_id")) if s.get("review_item_id") else None
    if item is None:
        conn.execute("update jobs set status = 'failed', finished_at = now(), error = %s where id = %s",
                     ("position_note: no review item with that id", job["id"]))
        return {"ok": False, "error": "no item"}
    if item["note"]:
        run_id = db.start_run(conn, job["id"], "none", NOTE_VERSION, item["subject_id"])
        db.finish_run(conn, run_id, job["id"], "done", [], 0, {"called": False, "reason": "the note is already written"}, None,
                      job_status="done")
        return {"ok": True, "called": False}
    if caller is None:
        from .thesis.llm import Caller
        caller = Caller(conn)
    model = caller.models("classify") or "none"
    run_id = db.start_run(conn, job["id"], model, NOTE_VERSION, item["subject_id"])
    started = time.time()
    try:
        with ledger_sink(conn, run_id, "other"):
            obj = caller.json("classify", NOTE_SYSTEM, note_prompt(item), max_tokens=NOTE_TOKENS, label=f"position note {item['ticker']}")
        note, offences = validate_note(obj)
        if note is None:
            err = "the note failed validation: " + "; ".join(offences)
            db.finish_run(conn, run_id, job["id"], "failed", caller.rows, len(caller.rows) or 1,
                          {"called": True, "offences": offences}, err, job_status="failed")
            return {"ok": False, "called": True, "offences": offences}
        conn.execute("update portfolio_review_items set note = %s, note_model = %s, note_at = now() where id = %s",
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


# ---------------------------------------------------------------------------
# idea_lines
# ---------------------------------------------------------------------------

def load_ideas(conn, ids: list[str]) -> list[dict]:
    if not ids:
        return []
    return conn.execute(
        """select p.id::text as id, p.key, p.market, p.reason, p.sources, p.signals, coalesce(p.why_line, '') as why_line,
                  coalesce(s.symbol, s.identifier, '') as symbol, coalesce(s.name, '') as name,
                  coalesce(src.symbol, src.name, src.identifier, '') as source_ticker
           from portfolio_ideas p join subjects s on s.id = p.subject_id join subjects src on src.id = p.source_subject_id
           where p.id = any(%s::uuid[]) order by p.score desc""", (ids[:MAX_IDEAS],)).fetchall()


def lines_prompt(ideas: list[dict]) -> str:
    out = ["Mandate ranked these assets as similar to positions a paper portfolio holds. For each, write one line "
           "on why it is worth researching next to its position.", "", "IDEAS (key, symbol, name, next to, relations and numbers):"]
    for i in ideas:
        sig = i.get("signals") or {}
        if isinstance(sig, str):
            sig = json.loads(sig or "{}")
        bench = "SPY" if i["market"] == "stocks" else "BTC"
        nums = []
        if sig.get("market_cap") is not None:
            nums.append(f"market cap {_num(sig['market_cap'])}")
        if sig.get("rel_30d") is not None:
            nums.append(f"{_num(sig['rel_30d'], 1)}% against {bench} over 30 days")
        if sig.get("value_word"):
            nums.append(f"Mandate's research calls it {sig['value_word']}")
        out.append(f"  {i['key']} | {i['symbol']} | {i['name']} | next to {i['source_ticker']} | "
                   f"{'; '.join(sig.get('relations') or []) or i['reason']} | {', '.join(nums) or 'no numbers'}")
    out += ["", "Return exactly this JSON object:",
            '{"lines": [{"key": "a key from the list", "line": "one sentence under 200 characters: why it fits next to its position"}]}',
            "Rules: one line per key above, only the keys above; only the relations and numbers given; a research note, "
            "never advice; no em dash or en dash."]
    return "\n".join(out)


def validate_lines(obj: Any, keys: set[str]) -> tuple[dict[str, str], list[str]]:
    if not isinstance(obj, dict) or not isinstance(obj.get("lines"), list):
        return {}, ["the reply had no list of lines"]
    got: dict[str, str] = {}
    notes: list[str] = []
    for x in obj["lines"]:
        if not isinstance(x, dict):
            continue
        k = str(x.get("key") or "").strip()
        line = clean(x.get("line"), LINE_MAX)
        if k not in keys:
            notes.append(f"dropped a line for {k or '?'}: not one of the ideas")
            continue
        if not line:
            notes.append(f"dropped an empty line for {k}")
            continue
        got.setdefault(k, line)
    if not got:
        return {}, ["no usable line"] + notes
    return got, notes


def run_idea_lines(conn, job: dict, *, caller=None) -> dict:
    from .loops import ledger_sink
    from .models import ProviderUnavailable, is_provider_outage

    s = _subject(job)
    ideas = [i for i in load_ideas(conn, [str(x) for x in (s.get("idea_ids") or [])]) if not i["why_line"]]
    if not ideas:
        run_id = db.start_run(conn, job["id"], "none", LINES_VERSION, None)
        db.finish_run(conn, run_id, job["id"], "done", [], 0, {"called": False, "reason": "every idea has its line"}, None,
                      job_status="done")
        return {"ok": True, "called": False}
    if caller is None:
        from .thesis.llm import Caller
        caller = Caller(conn)
    model = caller.models("classify") or "none"
    run_id = db.start_run(conn, job["id"], model, LINES_VERSION, None)
    started = time.time()
    try:
        with ledger_sink(conn, run_id, "other"):
            obj = caller.json("classify", LINES_SYSTEM, lines_prompt(ideas), max_tokens=LINES_TOKENS, label=f"idea lines x{len(ideas)}")
        got, notes = validate_lines(obj, {i["key"] for i in ideas})
        if not got:
            err = "the lines failed validation: " + "; ".join(notes)
            db.finish_run(conn, run_id, job["id"], "failed", caller.rows, len(caller.rows) or 1,
                          {"called": True, "offences": notes}, err[:500], job_status="failed")
            return {"ok": False, "called": True, "offences": notes}
        by_key = {i["key"]: i["id"] for i in ideas}
        for k, line in got.items():
            conn.execute("update portfolio_ideas set why_line = %s, why_model = %s, why_at = now() where id = %s",
                         (line, model, by_key[k]))
        report = {"called": True, "lines": got, "notes": notes, "seconds": round(time.time() - started, 1)}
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


def dispatch(conn, job: dict) -> dict:
    kind = job.get("kind")
    if kind == "position_note":
        return run_position_note(conn, job)
    if kind == "idea_lines":
        return run_idea_lines(conn, job)
    raise ValueError(f"review.dispatch cannot run {kind!r}")
