"""The operator's book read from Postgres, in the one shape the fact pack,
monitor and book review read.

The Go core owns writes to the book (core/internal/portfolio); this module
only reads. `replay_costs` is the same average cost replay, kept here for the
holdings the worker values and pinned by the same legacy fixture as the Go
port.

Tickers: the legacy keyed everything by an upper case ticker. Here a ticker
is the subject's label (symbol, else name, else identifier), and every row
also carries subject_id, which is what the writes use.
"""
from __future__ import annotations

import contextvars
import json
from datetime import datetime, timezone
from typing import Any, Optional

EPS = 1e-12


def replay_costs(rows: list[dict]) -> dict:
    """Average cost accounting over one position's ordered log rows, the
    same replay as the Go core's portfolio.ReplayCosts."""
    qty = invested = realized = 0.0
    for r in rows:
        d, px = r["qty_delta"], (r.get("price_used") or 0.0)
        if d >= 0:
            invested += r["value_delta"] if r.get("value_delta") is not None else d * px
        else:
            avg = invested / qty if qty > EPS else 0.0
            invested += d * avg
            realized += (-d) * (px - avg)
        qty = r["qty_total"]
    return {"qty": qty, "invested": max(invested, 0.0), "realized": realized}


def asset_type_of(kind: str | None) -> str:
    """Subject kind to the legacy asset_type."""
    k = (kind or "").lower()
    if k in ("stock", "fx", "cash", "theme"):
        return k
    return "crypto"


def label_of(row: dict) -> str:
    for key in ("symbol", "name", "identifier"):
        v = row.get(key)
        if v:
            return str(v).upper() if key != "identifier" or len(str(v)) <= 12 else str(v)
    return str(row.get("id"))


def _iso(ts: Any) -> Optional[str]:
    if ts is None:
        return None
    if isinstance(ts, datetime):
        if ts.tzinfo is None:
            ts = ts.replace(tzinfo=timezone.utc)
        return ts.astimezone(timezone.utc).strftime("%Y-%m-%dT%H:%M:%S.000Z")
    return str(ts)


def _f(v: Any) -> Optional[float]:
    return None if v is None else float(v)


class Book:
    """Read only views of the book over one psycopg connection (dict rows)."""

    def __init__(self, conn):
        self.conn = conn
        self._subjects: dict[str, dict] = {}

    # ---- subjects ----
    def subject(self, subject_id: str) -> Optional[dict]:
        if subject_id in self._subjects:
            return self._subjects[subject_id]
        row = self.conn.execute(
            """select id::text, kind, chain, identifier, symbol, name, status, invalidated, meta
               from subjects where id = %s""", (subject_id,)).fetchone()
        if row:
            row = dict(row)
            row["ticker"] = label_of(row)
            self._subjects[subject_id] = row
        return row

    def subject_by_ticker(self, ticker: str) -> Optional[dict]:
        want = (ticker or "").strip()
        for s in self._subjects.values():
            if s["ticker"].upper() == want.upper():
                return s
        row = self.conn.execute(
            """select id::text from subjects
               where upper(coalesce(symbol, name, identifier)) = upper(%s) or identifier = %s
               order by (exists (select 1 from position_log l where l.subject_id = subjects.id)) desc,
                        (exists (select 1 from watchlist_items w where w.subject_id = subjects.id)) desc, created_at
               limit 1""", (want, want)).fetchone()
        return self.subject(row["id"]) if row else None

    def get_asset(self, ticker_or_id: str) -> Optional[dict]:
        """The legacy asset_meta row for a subject."""
        s = self.subject(ticker_or_id) if _looks_uuid(ticker_or_id) else self.subject_by_ticker(ticker_or_id)
        if not s:
            return None
        meta = s.get("meta") or {}
        if isinstance(meta, str):
            meta = json.loads(meta or "{}")
        kind = s.get("kind")
        return {
            "subject_id": s["id"], "ticker": s["ticker"], "asset_type": asset_type_of(kind), "kind": kind,
            "coingecko_id": s.get("identifier") if kind == "coin" else meta.get("coingecko_id"),
            "chain": s.get("chain"), "identifier": s.get("identifier"),
            "thesis_text": meta.get("thesis_text"), "invalidation_price": meta.get("invalidation_price"),
            "manual_invalidation": 1 if s.get("invalidated") else 0, "moon_target": meta.get("moon_target"),
            "exit_ladder": meta.get("exit_ladder"), "color": meta.get("color"), "name": s.get("name"),
        }

    # ---- the log ----
    def _log(self, portfolio_id: str, subject_id: Optional[str] = None) -> list[dict]:
        sql = """select id, portfolio_id::text, subject_id::text, qty_total::float8 as qty_total,
                        qty_delta::float8 as qty_delta, price_used::float8 as price_used,
                        value_delta::float8 as value_delta, source, note, ts
                 from position_log where portfolio_id = %s"""
        args: list[Any] = [portfolio_id]
        if subject_id:
            sql += " and subject_id = %s"
            args.append(subject_id)
        rows = [dict(r) for r in self.conn.execute(sql + " order by ts, id", args).fetchall()]
        for r in rows:
            r["timestamp"] = _iso(r["ts"])
        return rows

    def position_log(self, portfolio_id: Optional[str], ticker: str) -> list[dict]:
        if not portfolio_id:
            return []
        s = self.subject_by_ticker(ticker) if not _looks_uuid(ticker) else self.subject(ticker)
        if not s:
            return []
        rows = self._log(portfolio_id, s["id"])
        for r in rows:
            r["ticker"] = s["ticker"]
        return rows

    def latest_prices(self, subject_ids: Optional[list[str]] = None) -> dict[str, dict]:
        sql = "select distinct on (subject_id) subject_id::text, price_usd, ts from price_history"
        args: list[Any] = []
        if subject_ids is not None:
            sql += " where subject_id = any(%s::uuid[])"
            args.append(subject_ids)
        rows = self.conn.execute(sql + " order by subject_id, ts desc, id desc", args).fetchall()
        return {r["subject_id"]: {"price": float(r["price_usd"]), "timestamp": _iso(r["ts"])} for r in rows}

    def holdings(self, portfolio_id: Optional[str]) -> list[dict]:
        """Open positions valued at the newest mark, the legacy holdings()
        shape (without the efficiency and moon fields the Go API serves)."""
        if not portfolio_id:
            return []
        grouped: dict[str, list[dict]] = {}
        for r in self._log(portfolio_id):
            grouped.setdefault(r["subject_id"], []).append(r)
        marks = self.latest_prices(list(grouped))
        notes = self.get_position_notes(portfolio_id, by_subject=True)
        out = []
        for sid, rows in grouped.items():
            acct = replay_costs(rows)
            if acct["qty"] <= EPS:
                continue
            s = self.subject(sid) or {"ticker": sid, "kind": None}
            mark = marks.get(sid) or {}
            price = mark.get("price", 0.0)
            value = acct["qty"] * price
            invested = acct["invested"]
            out.append({
                "subject_id": sid, "ticker": s["ticker"], "asset_type": asset_type_of(s.get("kind")),
                "qty": acct["qty"], "avg_price": invested / acct["qty"] if acct["qty"] else 0.0,
                "invested": invested, "realized_pnl": acct["realized"], "current_price": price,
                "price_as_of": mark.get("timestamp"), "value": value, "pnl": value - invested,
                "pnl_percent": (value - invested) / invested * 100 if invested else 0.0,
                "note": notes.get(sid, ""), "last_change": rows[-1]["timestamp"],
            })
        out.sort(key=lambda h: -h["value"])
        return out

    def get_position_notes(self, portfolio_id: Optional[str], by_subject: bool = False) -> dict[str, str]:
        if not portfolio_id:
            return {}
        rows = self.conn.execute("select subject_id::text, note from position_note where portfolio_id = %s",
                                 (portfolio_id,)).fetchall()
        if by_subject:
            return {r["subject_id"]: r["note"] for r in rows}
        out = {}
        for r in rows:
            s = self.subject(r["subject_id"])
            if s:
                out[s["ticker"]] = r["note"]
        return out

    def list_portfolios(self) -> list[dict]:
        return [dict(r) for r in self.conn.execute(
            "select id::text, name, description, legacy_id from portfolios order by created_at").fetchall()]


def _looks_uuid(v: Any) -> bool:
    s = str(v or "")
    return len(s) == 36 and s.count("-") == 4


_CURRENT: contextvars.ContextVar[Optional[Book]] = contextvars.ContextVar("facts_book", default=None)


def bind(book: Optional[Book]):
    return _CURRENT.set(book)


def current() -> Book:
    b = _CURRENT.get()
    if b is None:
        raise RuntimeError("no book bound; fact packs read the portfolio only inside a worker job")
    return b
