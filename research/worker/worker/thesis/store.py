"""Thesis storage on Postgres.

One immutable row per version in `thesis`, its predicates with live state in
`thesis_predicate`, an append only timeline in `thesis_event`:

  * a thesis belongs to a subject, and to a portfolio or to none (a
    watchlist thesis has portfolio_id null);
  * a version may be written as `proposed` (re-research output) and becomes
    `active` on accept; `closed` is set by the Go ledger when a position exits;
  * the fatal breach stamp lives on subjects.invalidated, so a watchlist
    only subject has somewhere to land.

Every function takes the connection from the bound book (facts.book), which
the engine, monitor and review share. Each write runs in its own
transaction.
"""
from __future__ import annotations

import json
import logging
from datetime import datetime, timezone
from typing import Any, Optional

from ..facts import book as _book

log = logging.getLogger("thesis.store")

WATCHLIST_PORTFOLIO_ID = None
VALID_STATUS = ("proposed", "active", "superseded", "broken", "closed")
VALID_STATE = ("holding", "tripping", "breached", "unevaluable")
VALID_SEVERITY = ("fatal", "structural", "watch")
VALID_KIND = ("hard", "soft")


def now_iso() -> str:
    return datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


def _conn():
    return _book.current().conn


def _jdump(value) -> str:
    return json.dumps(value, default=str)


def _iso(v: Any) -> Any:
    if isinstance(v, datetime):
        if v.tzinfo is None:
            v = v.replace(tzinfo=timezone.utc)
        return v.astimezone(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
    return v


def _row(d: Optional[dict]) -> Optional[dict]:
    if d is None:
        return None
    out = {k: _iso(v) for k, v in dict(d).items()}
    for key, default in (("fact_pack", {}), ("sources", []), ("models", {}), ("spec", {}), ("detail", {})):
        if key in out and isinstance(out[key], str):
            try:
                out[key] = json.loads(out[key])
            except ValueError:
                out[key] = default
    if "trip_count" in out:
        out["trip_count"] = int(out.get("trip_count") or 0)
    return out


def subject_id_for(ticker_or_id: str) -> str:
    meta = _book.current().get_asset(ticker_or_id)
    if not meta:
        raise LookupError(f"no subject for {ticker_or_id!r}")
    return meta["subject_id"]


THESIS_COLS = """t.id::text as id, t.subject_id::text as subject_id, t.portfolio_id::text as portfolio_id,
    t.report_id::text as report_id, t.version, t.status, t.stance, t.conviction, t.horizon_months, t.headline,
    t.body, t.entry_context, t.fact_pack, t.fact_hash, t.trigger_hash, t.research_brief, t.sources, t.models,
    t.confidence, t.valuation, t.created_at, t.superseded_at, t.supersede_reason, t.legacy_id,
    coalesce(s.symbol, s.name, s.identifier) as ticker, s.kind as subject_kind"""


def _select(where: str, args: tuple, order: str = "") -> list[dict]:
    rows = _conn().execute(f"select {THESIS_COLS} from thesis t join subjects s on s.id = t.subject_id where {where} {order}", args).fetchall()
    return [_row(r) for r in rows]


def create_thesis(portfolio_id, ticker: str, headline: str, body: str, horizon_months: int,
                  stance: str = "hold", conviction: int | None = None, entry_context: str | None = None,
                  fact_pack: dict | None = None, fact_hash: str = "", research_brief: str | None = None,
                  sources: list | None = None, models: dict | None = None, confidence: str = "medium",
                  predicates: list[dict] | None = None, valuation: dict | None = None,
                  supersede_existing: bool = True, supersede_reason: str = "replaced by a newer version",
                  status: str = "active", trigger_hash: str | None = None, report_id: str | None = None,
                  subject_id: str | None = None) -> dict:
    """Write a new immutable version and its predicates in one transaction.
    The version is one past the highest this (subject, portfolio) ever had.
    An active write supersedes the current active version; a proposed write
    leaves it alone until accepted."""
    if not headline:
        raise ValueError("headline is required")
    if status not in ("active", "proposed"):
        raise ValueError("a new thesis is active or proposed")
    sid = subject_id or subject_id_for(ticker)
    conn = _conn()
    locked_trade = False
    with conn.transaction():
        # One locked thesis per trade (migration 0043): while the book holds
        # the asset with a locked thesis, nothing automatic replaces it. A
        # new book version is only a proposal, compared with the lock.
        if status == "active" and portfolio_id is not None and open_lock(sid, portfolio_id, conn) is not None:
            status, locked_trade = "proposed", True
        row = conn.execute("select coalesce(max(version), 0) as v from thesis where subject_id = %s and portfolio_id is not distinct from %s",
                           (sid, portfolio_id)).fetchone()
        version = int(row["v"]) + 1
        if supersede_existing and status == "active":
            for p in conn.execute("select id::text from thesis where subject_id = %s and portfolio_id is not distinct from %s and status = 'active'",
                                  (sid, portfolio_id)).fetchall():
                conn.execute("update thesis set status = 'superseded', superseded_at = now(), supersede_reason = %s where id = %s",
                             (supersede_reason, p["id"]))
                conn.execute("insert into thesis_event (thesis_id, kind, detail) values (%s, 'superseded', %s)",
                             (p["id"], _jdump({"reason": supersede_reason, "superseded_by_version": version})))
        tid = conn.execute(
            """insert into thesis (subject_id, portfolio_id, report_id, version, status, stance, conviction, horizon_months,
                   headline, body, entry_context, fact_pack, fact_hash, trigger_hash, research_brief, sources, models,
                   confidence, valuation)
               values (%s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s, %s) returning id::text as id""",
            (sid, portfolio_id, report_id, version, status, stance, conviction, int(horizon_months), headline, body,
             entry_context, _jdump(fact_pack or {}), fact_hash or "", trigger_hash, research_brief, _jdump(sources or []),
             _jdump(models or {}), confidence, _jdump(valuation) if valuation else None)).fetchone()["id"]
        if predicates:
            _write_predicates(conn, tid, predicates)
        conn.execute("insert into thesis_event (thesis_id, kind, detail) values (%s, %s, %s)",
                     (tid, "created" if status == "active" else "proposed",
                      _jdump({"ticker": ticker, "version": version, "stance": stance, "horizon_months": horizon_months,
                              "confidence": confidence, "predicate_count": len(predicates or []), "status": status,
                              **({"locked_trade": True, "note": "the trade has a locked thesis, so this version is a proposal to compare with it"}
                                 if locked_trade else {})})))
    return get_thesis(tid)


def get_thesis(thesis_id: str) -> Optional[dict]:
    rows = _select("t.id = %s", (thesis_id,))
    return rows[0] if rows else None


def get_active_thesis(portfolio_id, ticker: str) -> Optional[dict]:
    sid = subject_id_for(ticker)
    rows = _select("t.subject_id = %s and t.portfolio_id is not distinct from %s and t.status = 'active'",
                   (sid, portfolio_id), "order by t.version desc limit 1")
    return rows[0] if rows else None


def adopt_watchlist_thesis(portfolio_id, ticker: str) -> Optional[dict]:
    """Move a thesis written before the buy onto the portfolio now holding
    it. The Go ledger does this inside the promotion transaction; this is the
    same rule for a worker side caller."""
    if portfolio_id is None:
        return None
    sid = subject_id_for(ticker)
    conn = _conn()
    with conn.transaction():
        if conn.execute("select 1 from thesis where subject_id = %s and portfolio_id = %s and status = 'active'", (sid, portfolio_id)).fetchone():
            return None
        row = conn.execute("select id::text from thesis where subject_id = %s and portfolio_id is null and status = 'active' order by version desc limit 1",
                           (sid,)).fetchone()
        if not row:
            return None
        conn.execute("update thesis set portfolio_id = %s where id = %s", (portfolio_id, row["id"]))
        conn.execute("insert into thesis_event (thesis_id, kind, detail) values (%s, 'adopted', %s)",
                     (row["id"], _jdump({"from": "watchlist", "portfolio_id": portfolio_id, "ticker": ticker,
                                         "note": "written before the position was opened"})))
    return get_thesis(row["id"])


def kept_subjects() -> set[str] | None:
    """The subjects Mandate's users still have (settings.kept_subjects,
    written by Mandate's core), or None before the core has written it."""
    row = _conn().execute("select value from settings where key = 'kept_subjects'").fetchone()
    if row is None:
        return None
    v = row[0] if not isinstance(row, dict) else row.get("value")
    if isinstance(v, str):
        v = json.loads(v)
    return {str(x) for x in (v or [])}


def list_active_theses() -> list[dict]:
    return _select("t.status = 'active'", (), "order by t.portfolio_id nulls first, ticker")


def list_thesis_versions(ticker: str, portfolio_id: Any = "any") -> list[dict]:
    sid = subject_id_for(ticker)
    if portfolio_id == "any":
        return _select("t.subject_id = %s", (sid,), "order by t.version desc")
    return _select("t.subject_id = %s and t.portfolio_id is not distinct from %s", (sid, portfolio_id), "order by t.version desc")


def accept_thesis(thesis_id: str) -> dict:
    """A proposed version becomes the active one, superseding the previous."""
    conn = _conn()
    with conn.transaction():
        t = conn.execute("select subject_id::text, portfolio_id::text, status, version from thesis where id = %s for update", (thesis_id,)).fetchone()
        if t is None:
            raise LookupError(f"thesis {thesis_id} not found")
        if t["status"] != "proposed":
            raise ValueError(f"thesis {thesis_id} is {t['status']}, only a proposed thesis can be accepted")
        for p in conn.execute("select id::text from thesis where subject_id = %s and portfolio_id is not distinct from %s and status = 'active'",
                              (t["subject_id"], t["portfolio_id"])).fetchall():
            conn.execute("update thesis set status = 'superseded', superseded_at = now(), supersede_reason = 'accepted a newer proposal' where id = %s", (p["id"],))
            conn.execute("insert into thesis_event (thesis_id, kind, detail) values (%s, 'superseded', %s)",
                         (p["id"], _jdump({"reason": "accepted a newer proposal", "superseded_by_version": t["version"]})))
        conn.execute("update thesis set status = 'active' where id = %s", (thesis_id,))
        conn.execute("insert into thesis_event (thesis_id, kind, detail) values (%s, 'accepted', %s)", (thesis_id, _jdump({})))
    return get_thesis(thesis_id)


def supersede_thesis(thesis_id: str, reason: str = "") -> dict:
    conn = _conn()
    with conn.transaction():
        row = conn.execute("select status from thesis where id = %s", (thesis_id,)).fetchone()
        if row is None:
            raise LookupError(f"thesis {thesis_id} not found")
        conn.execute("update thesis set status = 'superseded', superseded_at = now(), supersede_reason = %s where id = %s", (reason, thesis_id))
        conn.execute("insert into thesis_event (thesis_id, kind, detail) values (%s, 'superseded', %s)",
                     (thesis_id, _jdump({"reason": reason, "previous_status": row["status"]})))
    return {"thesis_id": thesis_id, "status": "superseded", "superseded_at": now_iso()}


def mark_thesis_broken(thesis_id: str, predicate_id: str, reason: str = "") -> None:
    conn = _conn()
    with conn.transaction():
        conn.execute("update thesis set status = 'broken' where id = %s", (thesis_id,))
    log.info("thesis %s marked broken by %s: %s", thesis_id, predicate_id, reason)


# ---- predicates ----

def _write_predicates(conn, thesis_id: str, predicates: list[dict]) -> int:
    """Insert or update predicate rows, preserving live state on existing rows."""
    n = 0
    for spec in predicates or []:
        pid = str(spec.get("id") or spec.get("predicate_id") or "").strip()
        if not pid:
            continue
        kind = spec.get("kind") if spec.get("kind") in VALID_KIND else "hard"
        severity = spec.get("severity") if spec.get("severity") in VALID_SEVERITY else "watch"
        claim = spec.get("claim") or pid
        conn.execute(
            """insert into thesis_predicate (thesis_id, predicate_id, kind, claim, spec, severity, state, trip_count)
               values (%s, %s, %s, %s, %s, %s, 'holding', 0)
               on conflict (thesis_id, predicate_id) do update set kind = excluded.kind, claim = excluded.claim,
                   spec = excluded.spec, severity = excluded.severity""",
            (thesis_id, pid, kind, claim, _jdump(spec), severity))
        n += 1
    return n


def upsert_predicates(thesis_id: str, predicates: list[dict]) -> int:
    conn = _conn()
    with conn.transaction():
        if conn.execute("select 1 from thesis where id = %s", (thesis_id,)).fetchone() is None:
            raise LookupError(f"thesis {thesis_id} not found")
        return _write_predicates(conn, thesis_id, predicates)


PRED_COLS = """id, thesis_id::text as thesis_id, predicate_id, kind, claim, spec, severity, state, trip_count,
    first_trip_at, last_checked_at, last_value"""


def get_predicates(thesis_id: str, kind: str | None = None) -> list[dict]:
    sql = f"select {PRED_COLS} from thesis_predicate where thesis_id = %s"
    args: list = [thesis_id]
    if kind:
        sql += " and kind = %s"
        args.append(kind)
    return [_row(r) for r in _conn().execute(sql + " order by id", args).fetchall()]


def get_predicate(thesis_id: str, predicate_id: str) -> Optional[dict]:
    row = _conn().execute(f"select {PRED_COLS} from thesis_predicate where thesis_id = %s and predicate_id = %s",
                          (thesis_id, predicate_id)).fetchone()
    return _row(row)


def update_predicate_state(thesis_id: str, predicate_id: str, state: str, trip_count: int | None = None,
                           first_trip_at: str | None = None, last_checked_at: str | None = None, last_value=None,
                           clear_first_trip: bool = False) -> None:
    """Write back live state; omitted fields are left as they are."""
    if state not in VALID_STATE:
        raise ValueError(f"invalid predicate state {state!r}")
    sets, args = ["state = %s"], [state]
    if trip_count is not None:
        sets.append("trip_count = %s")
        args.append(int(trip_count))
    if clear_first_trip:
        sets.append("first_trip_at = null")
    elif first_trip_at is not None:
        sets.append("first_trip_at = %s")
        args.append(first_trip_at)
    if last_checked_at is not None:
        sets.append("last_checked_at = %s")
        args.append(last_checked_at)
    if last_value is not None:
        sets.append("last_value = %s")
        args.append(str(last_value))
    args += [thesis_id, predicate_id]
    conn = _conn()
    with conn.transaction():
        conn.execute(f"update thesis_predicate set {', '.join(sets)} where thesis_id = %s and predicate_id = %s", args)


# ---- events ----

def add_event(thesis_id: str, kind: str, detail, predicate_id: str | None = None, created_at: str | None = None) -> int:
    conn = _conn()
    with conn.transaction():
        row = conn.execute("insert into thesis_event (thesis_id, predicate_id, kind, detail, created_at) values (%s, %s, %s, %s, coalesce(%s::timestamptz, now())) returning id",
                           (thesis_id, predicate_id, kind, _jdump(detail), created_at)).fetchone()
    return int(row["id"])


def get_events(thesis_id: str, kind: str | None = None, predicate_id: str | None = None,
               since: str | None = None, limit: int = 200) -> list[dict]:
    sql = "select id, thesis_id::text as thesis_id, predicate_id, kind, detail, created_at from thesis_event where thesis_id = %s"
    args: list = [thesis_id]
    if kind:
        sql += " and kind = %s"
        args.append(kind)
    if predicate_id:
        sql += " and predicate_id = %s"
        args.append(predicate_id)
    if since:
        sql += " and created_at >= %s::timestamptz"
        args.append(since)
    sql += " order by created_at desc, id desc limit %s"
    args.append(int(limit))
    return [_row(r) for r in _conn().execute(sql, args).fetchall()]


# ---- breach and override ----

def record_breach(thesis_id: str, predicate_id: str, breach_record: dict) -> dict:
    """The permanent breach record: predicate breached, and on a fatal breach
    the thesis broken and the subject stamped invalidated, in one transaction.
    The prior stamp is kept on the event so an override restores it exactly."""
    ts = breach_record.get("breached_on") or now_iso()
    severity = breach_record.get("severity") or "watch"
    record = dict(breach_record)
    record.setdefault("thesis_id", thesis_id)
    record.setdefault("predicate_id", predicate_id)
    record.setdefault("breached_on", ts)
    conn = _conn()
    with conn.transaction():
        row = conn.execute("""select t.subject_id::text as subject_id, coalesce(s.symbol, s.name, s.identifier) as ticker, s.invalidated
                              from thesis t join subjects s on s.id = t.subject_id where t.id = %s""", (thesis_id,)).fetchone()
        if row is None:
            raise LookupError(f"thesis {thesis_id} not found")
        prior_flag = 1 if row["invalidated"] else 0
        flipped = False
        held = conn.execute("select 1 from trade_theses where subject_id = %s and released_at is null limit 1", (row["subject_id"],)).fetchone()
        if severity == "fatal" and held:
            # A held asset's trade is judged on its locked conditions: this
            # version breaking is the research view changing, not the trade.
            conn.execute("update thesis set status = 'broken' where id = %s", (thesis_id,))
            record.setdefault("action_taken", f"thesis {thesis_id} closed as broken; the held trade keeps its locked conditions, "
                                              "so the position is not stamped")
        elif severity == "fatal":
            conn.execute("update subjects set invalidated = true, updated_at = now() where id = %s", (row["subject_id"],))
            flipped = prior_flag != 1
            record.setdefault("action_taken", f"position marked invalidated; thesis {thesis_id} closed as broken")
            conn.execute("update thesis set status = 'broken' where id = %s", (thesis_id,))
        else:
            record.setdefault("action_taken", f"{severity} breach recorded on thesis {thesis_id}; position left untouched")
        record["prior_manual_invalidation"] = prior_flag
        record["invalidation_flag_flipped"] = flipped
        record["ticker"] = row["ticker"]
        conn.execute("update thesis_predicate set state = 'breached', last_checked_at = %s where thesis_id = %s and predicate_id = %s",
                     (ts, thesis_id, predicate_id))
        ev = conn.execute("insert into thesis_event (thesis_id, predicate_id, kind, detail, created_at) values (%s, %s, 'breach', %s, %s) returning id",
                          (thesis_id, predicate_id, _jdump(record), ts)).fetchone()
        record["event_id"] = int(ev["id"])
    log.warning("THESIS BREACH thesis=%s predicate=%s severity=%s: %s", thesis_id, predicate_id, severity, record.get("how_met"))
    return record


def override_breach(thesis_id: str, predicate_id: str, reason: str) -> dict:
    """The operator disagrees with a breach: the breach row stays, the
    predicate returns to holding with a cleared streak, the thesis to active,
    and the invalidated stamp to what it was before the breach set it."""
    if not reason:
        raise ValueError("an override needs a reason")
    conn = _conn()
    with conn.transaction():
        trow = conn.execute("select subject_id::text as subject_id, status from thesis where id = %s", (thesis_id,)).fetchone()
        if trow is None:
            raise LookupError(f"thesis {thesis_id} not found")
        brow = conn.execute("""select detail from thesis_event where thesis_id = %s and predicate_id = %s and kind = 'breach'
                               order by created_at desc, id desc limit 1""", (thesis_id, predicate_id)).fetchone()
        breach = (_row(brow) or {}).get("detail") or {}
        severity = breach.get("severity") or "watch"
        restored = None
        if severity == "fatal" and breach.get("invalidation_flag_flipped"):
            restored = int(breach.get("prior_manual_invalidation") or 0)
            conn.execute("update subjects set invalidated = %s, updated_at = now() where id = %s", (bool(restored), trow["subject_id"]))
        if trow["status"] == "broken":
            conn.execute("update thesis set status = 'active' where id = %s", (thesis_id,))
        conn.execute("update thesis_predicate set state = 'holding', trip_count = 0, first_trip_at = null where thesis_id = %s and predicate_id = %s",
                     (thesis_id, predicate_id))
        detail = {"reason": reason, "overrode_breach_on": breach.get("breached_on"), "how_met": breach.get("how_met"),
                  "severity": severity, "manual_invalidation_restored_to": restored}
        conn.execute("insert into thesis_event (thesis_id, predicate_id, kind, detail) values (%s, %s, 'override', %s)",
                     (thesis_id, predicate_id, _jdump(detail)))
    return {"thesis_id": thesis_id, "predicate_id": predicate_id, "overridden_at": now_iso(), **detail}


def thesis_with_predicates(thesis_id: str) -> Optional[dict]:
    t = get_thesis(thesis_id)
    if t is None:
        return None
    t["predicates"] = get_predicates(thesis_id)
    return t


# ---- the locked trade thesis (migration 0043) ----
#
# A paper position that opens locks the asset's thesis with its conditions
# frozen in trade_thesis_predicates; the Go ledger writes and releases the
# locks, the monitor checks the frozen conditions here.

# faulty (migration 0046): a condition that could never have been a fair
# test; the core marks it, the monitor still reads it for its figures, and
# nothing here ever writes it back to another state.
VALID_LOCK_STATE = ("holding", "tripping", "broken", "unevaluable", "faulty")


def open_lock(subject_id: str, portfolio_id, conn=None) -> Optional[dict]:
    """The open lock of a position, or None."""
    conn = conn or _conn()
    row = conn.execute("""select id::text as id, thesis_id::text as thesis_id from trade_theses
                          where subject_id = %s and portfolio_id = %s and released_at is null""", (subject_id, portfolio_id)).fetchone()
    return dict(row) if row else None


def list_open_locks(subject_id: str | None = None) -> list[dict]:
    sql = """select l.id::text as id, l.portfolio_id::text as portfolio_id, l.subject_id::text as subject_id,
                    l.thesis_id::text as thesis_id, l.thesis_version, l.locked_at, s.kind as subject_kind,
                    coalesce(s.symbol, s.name, s.identifier) as ticker
             from trade_theses l join subjects s on s.id = l.subject_id where l.released_at is null"""
    args: list = []
    if subject_id:
        sql += " and l.subject_id = %s"
        args.append(subject_id)
    return [_row(r) for r in _conn().execute(sql + " order by ticker", args).fetchall()]


LOCK_PRED_COLS = """id, lock_id::text as lock_id, predicate_id, source_thesis_id::text as source_thesis_id, kind, claim, spec, severity,
    state, trip_count, trip_at, first_trip_at, last_checked_at, last_value, last_reason, broken_at, faulty_reason"""


def get_lock_predicates(lock_id: str) -> list[dict]:
    rows = _conn().execute(f"select {LOCK_PRED_COLS} from trade_thesis_predicates where lock_id = %s order by id", (lock_id,)).fetchall()
    out = []
    for r in rows:
        d = _row(r)
        if isinstance(d.get("trip_at"), str):
            try:
                d["trip_at"] = json.loads(d["trip_at"])
            except ValueError:
                d["trip_at"] = []
        out.append(d)
    return out


def update_lock_predicate(lock_id: str, predicate_id: str, state: str, trip_count: int | None = None,
                          trip_at: list | None = None, first_trip_at: str | None = None, clear_first_trip: bool = False,
                          last_checked_at: str | None = None, last_value=None, last_reason: str | None = None,
                          broken_at: str | None = None) -> None:
    """Write back a locked condition's live state; omitted fields stay. A
    condition the core marked faulty stays faulty and never takes a
    broken_at, even when the core marked it during this pass."""
    if state not in VALID_LOCK_STATE:
        raise ValueError(f"invalid lock predicate state {state!r}")
    sets, args = ["state = case when state = 'faulty' then 'faulty' else %s end"], [state]
    if trip_count is not None:
        sets.append("trip_count = %s")
        args.append(int(trip_count))
    if trip_at is not None:
        sets.append("trip_at = %s")
        args.append(_jdump(trip_at))
    if clear_first_trip:
        sets.append("first_trip_at = null")
    elif first_trip_at is not None:
        sets.append("first_trip_at = %s")
        args.append(first_trip_at)
    if last_checked_at is not None:
        sets.append("last_checked_at = %s")
        args.append(last_checked_at)
    if last_value is not None:
        sets.append("last_value = %s")
        args.append(str(last_value))
    if last_reason is not None:
        sets.append("last_reason = %s")
        args.append(last_reason[:500])
    if broken_at is not None:
        sets.append("broken_at = case when state = 'faulty' then null else %s::timestamptz end")
        args.append(broken_at)
    args += [lock_id, predicate_id]
    conn = _conn()
    with conn.transaction():
        conn.execute(f"update trade_thesis_predicates set {', '.join(sets)} where lock_id = %s and predicate_id = %s", args)
