"""Live web evidence for the research pass, the book review and the soft
predicate judge.

The legacy called Gemini with the google_search tool directly. The worker's
single shot (oneshot.complete) has no grounded runner, so grounding sits
behind MANDATE_RESEARCH_THESIS_GROUNDING (default off). When it is off, evidence comes
from the news corpus already fetched (Google News RSS per query plus the
asset's corpus), which keeps soft predicates evaluable through the policy's
classify task. When it is on, the call goes to the provider the policy's
grounded_search task names (Google only today) and its usage is priced into
the bound caller's ledger rows like every other call.
"""
from __future__ import annotations

import os
import urllib.parse
from datetime import datetime, timezone
from typing import Any

from ..facts import llm as _llm

REASON_OFF = ("grounded search is behind MANDATE_RESEARCH_THESIS_GROUNDING (off): the worker's single shot has no "
              "grounded runner, so evidence comes from the fetched news corpus instead")


def enabled() -> bool:
    return os.environ.get("MANDATE_RESEARCH_THESIS_GROUNDING", "false").lower() in ("1", "true", "yes")


def _gemini_grounded(prompt: str, timeout: float = 120.0) -> dict[str, Any]:
    from .. import prices
    from ..config import SETTINGS
    from ..loops import emit_row, price_call

    caller = _llm.current()
    if caller is None or not hasattr(caller, "choice"):
        return {"brief": "", "reason": "no model caller bound", "mode": "off"}
    from .. import live
    try:
        choice = caller.choice("grounded_search")
        live.guard(choice.provider)
    except live.ProviderUnavailable as exc:
        return {"brief": "", "reason": str(exc), "mode": "off"}
    from .. import calls
    from ..loops import timeout_row
    called = datetime.now(timezone.utc)
    seconds = calls.seconds_for("grounded", timeout)
    try:
        r = calls.post(f"https://generativelanguage.googleapis.com/v1beta/models/{choice.model}:generateContent",
                       seconds=seconds, provider="google", model=choice.model,
                       headers={"x-goog-api-key": SETTINGS.gemini_api_key or "", "content-type": "application/json"},
                       json={"contents": [{"parts": [{"text": prompt}]}], "tools": [{"google_search": {}}]})
    except calls.CallTimeout as exc:
        row = timeout_row(choice.provider, choice.model, called, exc.plain(), prompt_chars=len(prompt), table=prices.table())
        row.kind = "other"
        caller.rows.append(row)
        emit_row(row)
        return {"brief": "", "reason": exc.plain(), "mode": "grounded"}
    if r.status_code >= 400:
        return {"brief": "", "reason": f"grounded search HTTP {r.status_code}", "mode": "grounded", "status": r.status_code}
    data = r.json()
    row = price_call(choice.provider, choice.model, data.get("usageMetadata") or {}, called, prices.table())
    row.kind = "other"
    caller.rows.append(row)
    emit_row(row)
    cand = (data.get("candidates") or [{}])[0]
    text = "".join(p.get("text", "") for p in (cand.get("content") or {}).get("parts", [])).strip()
    seen, sources = set(), []
    for chunk in (cand.get("groundingMetadata") or {}).get("groundingChunks", []):
        web = chunk.get("web") or {}
        if web.get("uri") and web["uri"] not in seen:
            seen.add(web["uri"])
            sources.append({"title": web.get("title") or web["uri"], "url": web["uri"]})
    return {"brief": text, "sources": sources[:10], "mode": "grounded", "model": choice.model, "status": r.status_code}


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
            return _gemini_grounded(prompt)
        except Exception as exc:
            if not queries:
                return {"brief": "", "reason": f"grounded search failed: {exc}", "mode": "grounded"}
    if queries:
        return corpus_evidence(queries, since)
    return {"brief": "", "reason": REASON_OFF, "mode": "off"}


def run_grounding(ticker: str, asset_type: str, company_name: str | None = None, timeout: int = 90) -> dict:
    """The grounding result for the research pass."""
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
