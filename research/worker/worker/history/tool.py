"""asset_history: the history card as an analyst's tool, for drill-down.

The card's text already sits in a validated asset's task text; this tool
returns one section at a time (or all), for the session's own subject only,
and refuses an asset that is not validated (the operator's rule: discoveries
stay light). Read from stored data; no network, no cost. The answer is
snapshotted under mandate://history/<subject>/<day>, so a claim built on it
cites that URL with source_opened true."""
from __future__ import annotations

from datetime import datetime, timezone
from typing import Any

SECTIONS = ("all", "price", "cycles", "calls", "thesis", "theme", "category", "sentiment", "analogues")
SECTION_KEYS = {"price": "PRICE", "cycles": "CYCLES", "calls": "PRIOR CALLS", "thesis": "THESIS", "theme": "THEME",
                "category": "CATEGORY", "sentiment": "SENTIMENT"}


def source_url(subject_id: str, day: str) -> str:
    return f"mandate://history/{subject_id}/{day}"


async def asset_history(ctx, args: dict[str, Any]) -> str:
    from ..data import DataUnavailable, _snapshot
    from ..data.tools import _run_subject
    from . import card as hcard
    section = str(args.get("section") or "all").strip().lower()
    if section not in SECTIONS:
        raise DataUnavailable(f"section must be one of {', '.join(SECTIONS)}")
    sid = _run_subject(ctx)
    if not sid:
        raise DataUnavailable("no subject for this session: the history is read for the session's own asset only")
    card = hcard.safe_build(ctx.conn, sid)
    if not card.reason:
        raise DataUnavailable("this asset is not validated (not held, watched, approved at sign-off or in an adopted theme), "
                              "so its stored history is not read; work from your own sources")
    if section == "all":
        body = card.text
    elif section == "analogues":
        from . import analogues
        body = analogues.render(analogues.for_subject(ctx.conn, sid)) or "ANALOGUES: no comparable past setups in the stored series."
    else:
        lines = card.sections.get(SECTION_KEYS[section]) or []
        body = "\n".join([card.header] + lines) if lines else f"{SECTION_KEYS[section]}: nothing stored for this asset."
    now = datetime.now(timezone.utc)
    url = source_url(sid, now.date().isoformat())
    digest = _snapshot(ctx, url, body, now.isoformat(), 200)
    return (f"{body}\n\nCite as source_url {url} (snapshot {digest[:12]}), reliability primary: computed in code from Mandate's "
            "stored data, not fetched from the web.")
