"""Carried from crypto-research-harness worker/worker/facts/rss.py.
RSS and Atom parsing with the standard library, in place of feedparser.
Entries expose the attributes the corpus code reads: title, link, summary,
source (a dict with a title) and published_parsed (a time.struct_time)."""
from __future__ import annotations

import re
import xml.etree.ElementTree as ET
from datetime import timezone
from email.utils import parsedate_to_datetime
from datetime import datetime
from typing import Any, Optional

_TAG = re.compile(r"<[^>]+>")


class Entry:
    def __init__(self, title: str, link: Optional[str], summary: str, source: Optional[str], when: Optional[datetime]):
        self.title = title
        self.link = link
        self.summary = summary
        self.source = {"title": source} if source else {}
        self.published_parsed = when.astimezone(timezone.utc).timetuple() if when else None
        self.updated_parsed = None


def _local(tag: str) -> str:
    return tag.rsplit("}", 1)[-1]


def _text(el: Optional[ET.Element]) -> str:
    return (el.text or "").strip() if el is not None else ""


def _when(raw: str) -> Optional[datetime]:
    raw = (raw or "").strip()
    if not raw:
        return None
    try:
        d = parsedate_to_datetime(raw)
    except (TypeError, ValueError):
        try:
            d = datetime.fromisoformat(raw.replace("Z", "+00:00"))
        except ValueError:
            return None
    return d if d.tzinfo else d.replace(tzinfo=timezone.utc)


def parse_feed(body: str) -> list[Any]:
    try:
        root = ET.fromstring(body.encode("utf-8") if isinstance(body, str) else body)
    except ET.ParseError:
        return []
    out: list[Any] = []
    for el in root.iter():
        name = _local(el.tag)
        if name not in ("item", "entry"):
            continue
        fields = {_local(c.tag): c for c in el}
        link = None
        if "link" in fields:
            link_el = fields["link"]
            link = link_el.get("href") or _text(link_el) or None
        summary = _TAG.sub("", _text(fields.get("description")) or _text(fields.get("summary")) or _text(fields.get("content")))
        when = _when(_text(fields.get("pubDate")) or _text(fields.get("published")) or _text(fields.get("updated")))
        out.append(Entry(_text(fields.get("title")), link, summary, _text(fields.get("source")) or None, when))
    return out
