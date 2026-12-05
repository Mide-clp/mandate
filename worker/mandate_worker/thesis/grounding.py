"""Carried from crypto-research-harness worker/worker/thesis/grounding.py.

Live web evidence for the research pass and the soft predicate judge.

Grounded search (Gemini with the google_search tool) sits behind
MANDATE_THESIS_GROUNDING, off by default. When it is off, evidence comes
from the news already fetched (Google News RSS per query plus the coin's
corpus), which keeps soft predicates judgeable through the bound caller.

What changed: the grounded call itself is not carried yet. Mandate's single
shot has no grounded runner, and a grounded request is priced apart from
tokens, so it stays off until it is priced and capped at one a thesis. With
the switch on, the research pass and the judge say so and fall back to the
fetched news; nothing is called.
"""
from __future__ import annotations

import os
import urllib.parse
from datetime import datetime, timezone
from typing import Any

REASON_OFF = ("grounded search is off (MANDATE_THESIS_GROUNDING): evidence comes from the fetched news "
              "instead")
REASON_NOT_CARRIED = "grounded search is not carried into Mandate yet: evidence comes from the fetched news instead"


def enabled() -> bool:
    return os.environ.get("MANDATE_THESIS_GROUNDING", "off").strip().lower() in ("1", "true", "yes", "on")


def _gemini_grounded(prompt: str, timeout: float = 120.0) -> dict[str, Any]:
    return {"brief": "", "reason": REASON_NOT_CARRIED, "mode": "off"}


def corpus_evidence(queries: list[str], since: str | None = None, fetch=None) -> dict[str, Any]:
    """Headlines for each query from Google News RSS, dated, newest first."""
    from ..facts.rss import parse_feed
    from ..facts.cache import cached_text, TTL_RSS

    lines, sources = [], []
    for q in queries:
        url = "https://news.google.com/rss/search?q=" + urllib.parse.quote(q) + "&hl=en-US&gl=US&ceid=US:en"
        if fetch is not None:
            body = fetch(q)
        else:
            body, _, _ = cached_text("google_news", q, url, TTL_RSS, timeout=25)
        entries = parse_feed(body or "")
        lines.append(f"Query: {q}")
        kept = 0
        for e in entries[:12]:
            when = datetime(*e.published_parsed[:6], tzinfo=timezone.utc).strftime("%Y-%m-%d") if e.published_parsed else "undated"
            if since and when != "undated" and when < since[:10]:
                continue
            outlet = (e.source or {}).get("title") or ""
            lines.append(f"  {when} {outlet}: {e.title}")
            if e.link:
                sources.append({"title": e.title, "url": e.link})
            kept += 1
        if not kept:
            lines.append("  nothing found")
    return {"brief": "\n".join(lines), "sources": sources[:20], "mode": "corpus"}


def grounded_search(prompt: str, label: str = "", queries: list[str] | None = None, since: str | None = None) -> dict[str, Any]:
    if enabled():
        try:
            got = _gemini_grounded(prompt)
            if got.get("brief"):
                return got
        except Exception as exc:
            if not queries:
                return {"brief": "", "reason": f"grounded search failed: {exc}", "mode": "grounded"}
    if queries:
        return corpus_evidence(queries, since)
    return {"brief": "", "reason": REASON_OFF if not enabled() else REASON_NOT_CARRIED, "mode": "off"}


def run_grounding(ticker: str, asset_type: str, company_name: str | None = None, timeout: int = 90) -> dict:
    """The research pass's live search notes, when grounded search is on."""
    out = {"ok": False, "text": "", "sources": [], "status": None, "error": None, "model": None}
    if not enabled():
        out["error"] = REASON_OFF
        return out
    subject = company_name or ticker
    prompt = (f"Today is {datetime.now(timezone.utc).strftime('%d %B %Y')}.\n"
              f"Using web search, report the current market narrative around {subject} ({ticker}, {asset_type}) in under 350 words.\n"
              "Cover only: what the market believes right now and why, what changed in the last 90 days with dates, "
              "and the strongest bear argument being made by people who are actually short or negative. Skip anything "
              "you cannot support with a source. Do not give a recommendation. Never use an em dash or an en dash.")
    try:
        res = _gemini_grounded(prompt, timeout)
    except Exception as exc:
        out["error"] = f"{type(exc).__name__}: {exc}"
        return out
    out.update({"ok": bool(res.get("brief")), "text": res.get("brief") or "", "sources": res.get("sources") or [],
                "status": res.get("status"), "model": res.get("model"), "error": res.get("reason")})
    return out
