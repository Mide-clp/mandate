"""validated(subject): the one rule (migration 0058, subject_validation),
called from the worker exactly as the core calls it, so the two can never
disagree. A validated asset gets the heavier context (the history card, the
asset_history tool, analogues, the sentiment trend); anything else stays
light and cheap."""
from __future__ import annotations

from typing import Optional


def validation(conn, subject_id: Optional[str]) -> Optional[str]:
    """The reason the subject is validated, in words, or None."""
    if not subject_id or conn is None:
        return None
    try:
        row = conn.execute("select subject_validation(%s::uuid) as why", (subject_id,)).fetchone()
    except Exception:
        return None
    return (row or {}).get("why")


def is_validated(conn, subject_id: Optional[str]) -> bool:
    return validation(conn, subject_id) is not None
