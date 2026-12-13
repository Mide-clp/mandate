"""Researching a coin again without drifting.

A coin is researched again when a condition broke (the re-research
trigger). A broken condition is a fact to weigh; it is not a verdict, and
it must not make the new research reach different conclusions only because
it was asked again. So the new research is anchored to the one before it:

  * the final review is given the earlier conclusions (the call, the value
    it worked out, what would drop the call) and the broken condition with
    its limit and the number read;
  * the earlier conclusions carry over unless evidence newer than the
    earlier research supports a change, and each change names the claims it
    rests on (Report.changes_since_last);
  * this is checked here, in code. A changed call or value that names no
    fact newer than the earlier research is refused: no new report is
    written, the earlier one stands, and the outcome is recorded as
    researched again, nothing changed, with why. A change of what would
    drop the call with no such fact is undone and the earlier sentence kept.

A fact is newer when its claim is dated after the earlier research (its
published date, else the date its number refers to, else when it was read)
and the earlier research had not already recorded it. A claim with no date
of its own that was first read now counts as new: that is as far as code
can tell, and it is why the claim is named beside the change for a reader
to judge.

The outcome goes on the trigger's own row (rerearch_log.outcome,
outcome_detail), which is what the coin page reads.
"""
from __future__ import annotations

import json
import re
from datetime import date, datetime, timezone
from typing import Any

# A base-case price target within this share of the earlier one is the same
# value: the figures a target is worked from move a little every day.
VALUE_TOLERANCE = 0.10

UNCHANGED, CHANGED, REFUSED = "unchanged", "changed", "refused"
NOTE_CONDITION_BROKEN = "note_condition_broken"

RULES = (
    "This coin was researched before; previous_research holds what that research concluded. It is researched again "
    "because a condition broke. Weigh the broken condition as one fact among the others: it is not a verdict, and it "
    "is no reason by itself to change a conclusion. Keep the earlier direction, the earlier base-case price target and "
    "the earlier invalidation unless evidence dated after previous_research.date supports a change. For every one of "
    "those you change, add an entry to changes_since_last naming the bundle claim ids of the new facts it rests on. A "
    "change that names no fact newer than previous_research.date is refused, and the earlier conclusion is kept. If "
    "nothing new supports a change, repeat the earlier conclusions and leave changes_since_last empty.")


def _subject(job: dict[str, Any]) -> dict[str, Any]:
    s = job.get("subject")
    if isinstance(s, str):
        try:
            s = json.loads(s or "{}")
        except ValueError:
            s = {}
    return s if isinstance(s, dict) else {}


def _json(v: Any) -> Any:
    if isinstance(v, str):
        try:
            return json.loads(v)
        except ValueError:
            return None
    return v


def _when(v: Any) -> datetime | None:
    """A timestamp or a date as a UTC time; None for anything else. A bare
    date is the start of that day."""
    if isinstance(v, datetime):
        return v if v.tzinfo else v.replace(tzinfo=timezone.utc)
    if isinstance(v, date):
        return datetime(v.year, v.month, v.day, tzinfo=timezone.utc)
    s = str(v or "").strip()
    if not s:
        return None
    try:
        d = datetime.fromisoformat(s.replace("Z", "+00:00"))
    except ValueError:
        m = re.match(r"(\d{4})-(\d{2})-(\d{2})", s)
        if not m:
            return None
        try:
            d = datetime(int(m[1]), int(m[2]), int(m[3]))
        except ValueError:
            return None
    return d if d.tzinfo else d.replace(tzinfo=timezone.utc)


def _dated_only(v: Any) -> bool:
    return bool(re.fullmatch(r"\d{4}-\d{2}-\d{2}", str(v or "").strip()))


def _norm(s: Any) -> str:
    return re.sub(r"[^a-z0-9]+", " ", str(s or "").lower()).strip()


def marks(claim: dict[str, Any]) -> set[str]:
    """What a claim is recognised by: its sentence, and its source with the
    words quoted from it."""
    out = set()
    if _norm(claim.get("claim")):
        out.add("c:" + _norm(claim.get("claim")))
    if claim.get("source_url") and _norm(claim.get("excerpt")):
        out.add("s:" + str(claim["source_url"]).strip().lower() + "|" + _norm(claim.get("excerpt")))
    return out


def base_target(report: dict[str, Any] | None) -> float | None:
    """The value a report worked out: its base case's price target."""
    for sc in (report or {}).get("scenarios") or []:
        if isinstance(sc, dict) and sc.get("name") == "base":
            try:
                v = float(sc.get("price_target_usd"))
            except (TypeError, ValueError):
                return None
            return v if v > 0 else None
    return None


def load(conn, job: dict[str, Any], subject_id: str | None) -> dict[str, Any] | None:
    """The anchor of a re-research job: the report before it, the claims
    already recorded on the coin, and the broken condition. None for any
    other job, and for a coin with no earlier report."""
    if conn is None or not subject_id or (_subject(job).get("trigger") or "") != "rerearch":
        return None
    prev = conn.execute(
        """select r.id::text as id, r.created_at, r.direction, r.confidence, r.horizon_days, r.summary, r.thesis, u.report as full
           from reports r left join runs u on u.id = r.run_id
           where r.subject_id = %s and (%s::timestamptz is null or r.created_at < %s::timestamptz)
           order by r.created_at desc limit 1""", (subject_id, job.get("created_at"), job.get("created_at"))).fetchone()
    if not prev:
        return None
    full = _json(prev.get("full")) or {}
    known: set[str] = set()
    for e in conn.execute("""select claim, source_url, excerpt from evidence
                             where subject_id = %s and (%s::timestamptz is null or created_at < %s::timestamptz)""",
                          (subject_id, job.get("created_at"), job.get("created_at"))).fetchall():
        known |= marks(dict(e))
    for c in full.get("claims") or []:
        if isinstance(c, dict):
            known |= marks(c)
    log = conn.execute("select reason, detail from rerearch_log where job_id = %s order by id desc limit 1", (job["id"],)).fetchone() or {}
    detail = _json(log.get("detail")) or {}
    reason = log.get("reason") or _subject(job).get("reason") or ""
    condition = None
    if reason == NOTE_CONDITION_BROKEN and detail.get("sentence"):
        condition = {"condition": detail.get("sentence"), "limit": detail.get("limit") or "", "number_read": detail.get("reading") or "",
                     "broke_on": str(detail.get("broke_at") or "")[:10]}
    return {
        "job_id": str(job["id"]), "reason": reason, "condition": condition, "since": _when(prev["created_at"]), "known": known,
        "previous": {
            "report_id": prev["id"], "date": str(prev["created_at"])[:10],
            "direction": prev.get("direction") or full.get("direction"), "benchmark": full.get("benchmark") or "",
            "horizon_days": prev.get("horizon_days") or full.get("horizon_days"),
            "confidence": float(prev["confidence"]) if prev.get("confidence") is not None else None,
            "base_price_target_usd": base_target(full), "invalidation": full.get("invalidation") or "",
            "summary": prev.get("summary") or full.get("summary") or "", "thesis": prev.get("thesis") or full.get("thesis") or "",
            "scenarios": [{k: sc.get(k) for k in ("name", "probability", "assumption", "price_target_usd", "implied_change_pct")}
                          for sc in full.get("scenarios") or [] if isinstance(sc, dict)],
        },
    }


def brief(anchor: dict[str, Any] | None) -> dict[str, Any]:
    """What the final review is shown: the earlier conclusions, the broken
    condition, and the rule."""
    if not anchor:
        return {}
    out: dict[str, Any] = {"previous_research": anchor["previous"], "carry_over_rule": RULES}
    if anchor.get("condition"):
        out["broken_condition"] = anchor["condition"]
    return out


def lines(anchor: dict[str, Any] | None) -> str:
    """The same for the researchers' task text, in a few lines."""
    if not anchor:
        return ""
    p = anchor["previous"]
    out = []
    c = anchor.get("condition")
    if c:
        read = f"; the number read was {c['number_read']}" if c.get("number_read") else ""
        limit = f" (limit {c['limit']})" if c.get("limit") else ""
        out.append(f"A condition of this coin's daily note broke on {c['broke_on'] or 'a recent day'}: \"{c['condition']}\"{limit}{read}. "
                   "It is one fact to weigh, not a verdict.")
    out.append(f"The research of {p['date']} stands unless evidence dated after it supports a change: look for what is new since "
               f"{p['date']}, and give each claim its published date or the date its number refers to.")
    return "\n".join(out)


def is_new(claim: dict[str, Any] | None, anchor: dict[str, Any]) -> bool:
    """The claim is a fact newer than the earlier research."""
    if not claim or marks(claim) & anchor["known"]:
        return False
    since: datetime | None = anchor.get("since")
    if since is None:
        return False
    for key in ("published_at", "as_of"):
        raw = claim.get(key)
        d = _when(raw)
        if d is not None:
            # a bare date says the day, not the hour: the day itself must be later
            return d.date() > since.date() if _dated_only(raw) else d > since
    d = _when(claim.get("retrieved_at"))
    return d is not None and d > since


def _value_changed(old: float | None, new: float | None) -> bool:
    if old is None:
        return False  # nothing to carry over
    if new is None:
        return True
    return abs(new - old) / old > VALUE_TOLERANCE


def _money(v: float | None) -> str:
    if v is None:
        return "no price target"
    return f"${v:,.2f}" if v >= 1 else f"${v:.6g}"


def judge(anchor: dict[str, Any], report: dict[str, Any], all_claims: dict[str, dict[str, Any]]) -> dict[str, Any]:
    """Hold a new report against the one before it. Returns the outcome
    (unchanged, changed or refused), the supported changes with the new
    facts each rests on, and why. It edits `report`: an unsupported change of
    the invalidation is undone, and changes_since_last keeps only the
    changes that happened and are supported."""
    prev = anchor["previous"]
    declared = [c for c in report.get("changes_since_last") or [] if isinstance(c, dict)]

    def new_facts(what: str) -> list[dict[str, Any]]:
        seen: dict[str, dict[str, Any]] = {}
        for ch in declared:
            if ch.get("what") != what:
                continue
            for cid in ch.get("new_fact_claim_ids") or []:
                claim = all_claims.get(cid)
                if cid not in seen and is_new(claim, anchor):
                    seen[cid] = {"claim_id": cid, "claim": claim.get("claim"), "source_url": claim.get("source_url"),
                                 "date": claim.get("published_at") or claim.get("as_of") or claim.get("retrieved_at")}
        return list(seen.values())

    def why_of(what: str) -> str:
        return next((str(ch.get("why") or "") for ch in declared if ch.get("what") == what and ch.get("why")), "")

    old_dir, new_dir = prev.get("direction") or "", report.get("direction") or ""
    old_val, new_val = prev.get("base_price_target_usd"), base_target(report)
    changes: list[dict[str, Any]] = []
    refused: list[str] = []
    if old_dir and new_dir != old_dir:
        facts = new_facts("call")
        if facts:
            changes.append({"what": "call", "was": old_dir, "now": new_dir, "benchmark": report.get("benchmark") or prev.get("benchmark") or "",
                            "facts": facts, "why": why_of("call")})
        else:
            refused.append(f"the call moved from {old_dir} to {new_dir}")
    if _value_changed(old_val, new_val):
        facts = new_facts("fair_value")
        if facts:
            changes.append({"what": "fair_value", "was": _money(old_val), "now": _money(new_val), "facts": facts, "why": why_of("fair_value")})
        else:
            refused.append(f"the base-case price target moved from {_money(old_val)} to {_money(new_val)}")
    base = {"previous_report_id": prev["report_id"], "previous_date": prev["date"], "reason": anchor.get("reason") or ""}
    if anchor.get("condition"):
        base["condition"] = anchor["condition"]
    if refused:
        return {**base, "outcome": REFUSED, "changes": [],
                "why": f"The new research was not kept: {' and '.join(refused)}, and it named no fact newer than the research of "
                       f"{prev['date']} for it. The research of {prev['date']} stands."}
    old_inv, new_inv = (prev.get("invalidation") or "").strip(), (report.get("invalidation") or "").strip()
    if old_inv and _norm(new_inv) != _norm(old_inv):
        facts = new_facts("conditions")
        if facts:
            changes.append({"what": "conditions", "was": old_inv, "now": new_inv, "facts": facts, "why": why_of("conditions")})
        else:
            report["invalidation"] = old_inv  # carried over: nothing new supports another
    kept = {c["what"] for c in changes}
    report["changes_since_last"] = [ch for ch in declared if ch.get("what") in kept]
    if changes:
        return {**base, "outcome": CHANGED, "changes": changes,
                "why": "Each change rests on at least one fact newer than the research of " + prev["date"] + "."}
    return {**base, "outcome": UNCHANGED, "changes": [],
            "why": f"The call, the value and what would drop the call are as the research of {prev['date']} left them."}


def record(conn, anchor: dict[str, Any], verdict: dict[str, Any], report_id: str | None) -> None:
    """Write the outcome on the trigger's row. A failure here never fails
    the deep dive."""
    try:
        detail = {**verdict, "report_id": report_id}
        detail.pop("outcome", None)
        conn.execute("""update rerearch_log set outcome = %s, outcome_detail = %s, finished_at = now() where job_id = %s""",
                     (verdict["outcome"], json.dumps(detail, default=str), anchor["job_id"]))
    except Exception as exc:
        print(f"re-research outcome for job {anchor.get('job_id')}: {type(exc).__name__}: {exc}", flush=True)
