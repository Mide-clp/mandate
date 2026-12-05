"""The theme block a deep dive's task text gains when its coin came from a
theme (the theme feed listed it, or it is a live member of a theme that is
proposed, active or weakening): the theme's name and status, its claim and
the lines that would end it, and the instruction to argue the coin as an
expression of the theme or say plainly that it is not one."""
from __future__ import annotations

from typing import Any, Optional

LIVE = ("proposed", "active", "weakening")


def _stock_key(ticker: str) -> str:
    return "us:" + str(ticker).strip().upper().replace(".", "-")


def _coin_id(conn, subject: dict[str, Any], subject_id: Optional[str]) -> Optional[str]:
    """The member key: a coin's CoinGecko id, or a stock's 'us:TICKER'."""
    kind = subject.get("kind") or ""
    if kind == "coin" and subject.get("identifier"):
        return subject["identifier"]
    if kind == "stock" and subject.get("identifier"):
        return _stock_key(subject["identifier"])
    if subject_id:
        row = conn.execute("select kind, identifier, meta->>'coingecko_id' as cg from subjects where id = %s",
                           (subject_id,)).fetchone()
        if row:
            if row["kind"] == "stock" and row["identifier"]:
                return _stock_key(row["identifier"])
            return row["cg"] or (row["identifier"] if row["kind"] == "coin" else None)
    return None


def theme_for(conn, subject: dict[str, Any], subject_id: Optional[str]) -> Optional[dict]:
    """The theme this coin expresses, with its role, or None."""
    coin = _coin_id(conn, subject, subject_id)
    from_feed = False
    cid = subject.get("candidate_id")
    if cid:
        row = conn.execute("select feeds, identifier, kind from candidates where id = %s", (cid,)).fetchone()
        if row:
            from_feed = "theme" in (row["feeds"] or [])
            if not coin and row["identifier"]:
                coin = _stock_key(row["identifier"]) if row["kind"] == "stock" else row["identifier"]
    if not coin:
        return None
    statuses = list(LIVE) + (["candidate"] if from_feed else [])
    return conn.execute(
        """select t.id::text as id, t.name, t.status, t.draft, t.market, m.role, m.reason,
                  (select h.headline from thesis h where h.subject_id = t.subject_id and h.status = 'active'
                   order by h.version desc limit 1) as headline,
                  (select h.id::text from thesis h where h.subject_id = t.subject_id and h.status = 'active'
                   order by h.version desc limit 1) as thesis_id
           from theme_members m join themes t on t.id = m.theme_id
           where m.coingecko_id = %s and m.removed_at is null and m.role <> 'excluded' and t.status = any(%s)
           order by case t.status when 'active' then 0 when 'weakening' then 1 when 'proposed' then 2 else 3 end,
                    t.status_at desc limit 1""", (coin, statuses)).fetchone()


ROLE_WORDS = {"leader": "the leader", "catch_up": "a coin catching up to the leader",
              "shovel": "a pick and shovel (a venue, rail or infrastructure the theme runs through, not verified yet)",
              "member": "a member"}
STOCK_ROLE_WORDS = {"leader": "the leader", "catch_up": "a company catching up to the leader",
                    "shovel": "a pick and shovel (a supplier the theme runs through, not verified yet)",
                    "member": "a member"}


def block(conn, subject: dict[str, Any], subject_id: Optional[str]) -> str:
    """The block, or "" when the coin expresses no live theme."""
    try:
        t = theme_for(conn, subject, subject_id)
    except Exception:
        return ""
    if not t:
        return ""
    draft = t["draft"] or {}
    status = "not adopted yet" if t["status"] in ("proposed", "candidate") else t["status"]
    claim = t["headline"] or draft.get("claim") or "no claim written yet"
    stocks = (t.get("market") or "crypto") == "stocks"
    what, words = ("stock", STOCK_ROLE_WORDS) if stocks else ("coin", ROLE_WORDS)
    lines = [f"THEME: this {what} came to you as {words.get(t['role'], 'a member')} of the "
             f"{'US stock ' if stocks else ''}market theme \"{t['name']}\" ({status}"
             f"{', measured against SPY' if stocks else ''}).",
             f"The theme's claim: {claim}"]
    if t["reason"]:
        lines.append(f"Why it was ranked: {t['reason']}")
    inval: list[str] = []
    if t["thesis_id"]:
        inval = [r["claim"] for r in conn.execute(
            "select claim from thesis_predicate where thesis_id = %s order by severity, predicate_id", (t["thesis_id"],)).fetchall()]
    if not inval:
        inval = [str(x) for x in (draft.get("invalidation") or [])]
    if inval:
        lines.append("What would end the theme: " + "; ".join(inval[:6]) + ".")
    lines.append(f"Argue this {what} as an expression of the theme: does its own evidence tie it to the theme's drivers, "
                 "and how strongly. If it is not a real expression of the theme, say so plainly.")
    return "\n".join(lines)
