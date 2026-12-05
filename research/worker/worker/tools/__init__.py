"""One tool registry rendered three ways: for the Claude Agent SDK (in-process
MCP), for OpenAI-style function calling (DeepSeek, Gemini's compatible
endpoint), and for direct calls from the native loop."""
from __future__ import annotations

import hashlib
import html
import json
import re
import time
from collections.abc import Awaitable, Callable
from dataclasses import dataclass, field
from pathlib import Path
from typing import Any
from urllib.parse import urljoin, urlparse

import httpx

from ..config import SETTINGS


class ToolDenied(Exception):
    """The guard refused the call; the refusal is returned to the model as the result."""


class ToolFailed(Exception):
    """The call ran and failed (an HTTP error, data that does not exist): the
    message goes back to the model and the session's failure memory counts it."""


# An identical request that failed this many times is refused without
# running it again, with the original error.
FAILURE_REPEATS = 2


@dataclass
class ToolContext:
    run_id: str
    run_dir: Path
    conn: Any
    allowed_domains: list[str]
    replay: bool = False
    snapshots: dict[str, str] | None = None   # url -> sha256, filled as fetches happen
    # per session: decoded data-tool answers (worker.data), failed requests
    # (canonical call -> [count, error]) and every call with its outcome
    memo: dict[str, Any] = field(default_factory=dict)
    failures: dict[str, list[Any]] = field(default_factory=dict)
    tried: list[str] = field(default_factory=list)
    # ledger rows for paid calls a tool made (grounded search), already
    # written when a ledger sink is open; the native loop moves them into
    # the session's rows so its budget counts them
    side_rows: list[Any] = field(default_factory=list)
    # crypto or equity (the role's AgentSpec.market): which claim shape
    # evidence_append accepts, so a stock role's components validate
    market: str = "crypto"


@dataclass(frozen=True)
class ToolSpec:
    name: str
    description: str
    parameters: dict[str, Any]
    handler: Callable[[ToolContext, dict[str, Any]], Awaitable[str]]
    readonly: bool = True


def _domain_allowed(url: str, allowed: list[str]) -> bool:
    from ..policy import _domain_allowed as policy_allowed
    return policy_allowed(url)


def _inside(run_dir: Path, path: str) -> Path:
    p = (run_dir / path).resolve() if not path.startswith("/") else Path(path).resolve()
    if not p.is_relative_to(run_dir.resolve()):
        raise ToolDenied("path is outside the run workspace")
    return p


def _to_text(body: str, content_type: str) -> str:
    if "html" in content_type:
        body = re.sub(r"<(script|style)[^>]*>.*?</\1>", " ", body, flags=re.S | re.I)
        body = re.sub(r"<[^>]+>", " ", body)
        body = html.unescape(body)
        body = re.sub(r"[ \t]+", " ", body)
        body = re.sub(r"\n\s*\n+", "\n", body)
    return body.strip()


# A fetched body is read up to this many bytes; the rest is dropped and the
# result says so. Research pages are text; nothing it needs is larger.
MAX_FETCH_BYTES = 2 * 1024 * 1024
MAX_REDIRECTS = 5


def _client(ua: str) -> httpx.AsyncClient:
    """The fetch client. Redirects are followed by hand so every hop is
    checked. Tests replace this to serve recorded responses."""
    return httpx.AsyncClient(timeout=20, follow_redirects=False, trust_env=False,
                             headers={"User-Agent": ua, "Accept": "application/json, text/html;q=0.9, */*;q=0.5"})


async def _check_hop(url: str) -> None:
    """Refuse a hop whose name is blocked, is off the allowlist, or resolves
    to a private, loopback or link-local address (the docker networks too)."""
    from .. import policy
    if not _domain_allowed(url, []):
        raise ToolDenied(f"domain not on the egress allowlist: {urlparse(url).hostname}")
    why = await policy.resolve_allowed(url)
    if why:
        raise ToolDenied(f"refused: {why}")


def _peer_allowed(r: httpx.Response) -> bool:
    """The address the connection actually reached, when the transport says;
    this closes the gap between the check and the connect (DNS rebinding)."""
    from .. import policy
    stream = r.extensions.get("network_stream")
    if stream is None:
        return True
    try:
        addr = stream.get_extra_info("server_addr")
    except Exception:
        return True
    if not addr:
        return True
    return policy.address_allowed(str(addr[0]))


async def _get(url: str, ua: str) -> tuple[str, int, str, bytes, bool]:
    """GET with every redirect hop checked and the body capped. Returns the
    final URL, status, content type, body bytes and whether it was cut."""
    async with _client(ua) as client:
        for _ in range(MAX_REDIRECTS + 1):
            await _check_hop(url)
            async with client.stream("GET", url) as r:
                if not _peer_allowed(r):
                    raise ToolDenied(f"refused: {urlparse(url).hostname} connected to a private address")
                if r.is_redirect and r.headers.get("location"):
                    url = urljoin(url, r.headers["location"])
                    continue
                buf = bytearray()
                cut = False
                async for chunk in r.aiter_bytes():
                    room = MAX_FETCH_BYTES - len(buf)
                    if len(chunk) > room:
                        buf.extend(chunk[:room])
                        cut = True
                        break
                    buf.extend(chunk)
                return url, r.status_code, r.headers.get("content-type", ""), bytes(buf), cut
    raise ToolDenied(f"more than {MAX_REDIRECTS} redirects")


# A JSON answer from a host without a typed tool is shown as an outline of
# this many characters, not as its raw text.
JSON_SUMMARY_CHARS = 3000


def summarise_json(value: Any, budget: int = JSON_SUMMARY_CHARS) -> str:
    """An outline of a JSON value: scalars kept (strings cut), lists shown
    by length with their first items, nesting to depth 3."""
    def walk(v: Any, depth: int) -> Any:
        if isinstance(v, dict):
            if depth >= 3:
                return f"{{object with {len(v)} keys: {', '.join(list(v)[:8])}}}"
            return {k: walk(x, depth + 1) for k, x in list(v.items())[:25]}
        if isinstance(v, list):
            if depth >= 3 or not v:
                return f"[list of {len(v)}]"
            head = [walk(x, depth + 1) for x in v[:3]]
            return head + ([f"... {len(v) - 3} more"] if len(v) > 3 else [])
        if isinstance(v, str):
            return v if len(v) <= 200 else v[:200] + "..."
        return v
    text = json.dumps(walk(value, 0), ensure_ascii=False, default=str)
    return text if len(text) <= budget else text[:budget] + " ...(outline cut)"


async def fetch(ctx: ToolContext, args: dict[str, Any]) -> str:
    from ..policy import redact_text, safe_url, typed_tool_for, typed_tool_refusal
    url = str(args.get("url", ""))
    if typed_tool_for(url):
        raise ToolDenied(typed_tool_refusal(url))
    if not _domain_allowed(url, ctx.allowed_domains):
        raise ToolDenied(f"domain not on the egress allowlist: {urlparse(url).hostname}")
    if ctx.replay:
        row = ctx.conn.execute("select hash, path from snapshots where url = %s order by fetched_at desc limit 1", (url,)).fetchone()
        if not row or not row["path"] or not Path(row["path"]).exists():
            raise ToolDenied("replay mode: no snapshot for this url")
        text = Path(row["path"]).read_text(errors="replace")
        return text[:12000]
    import os
    ua = os.environ.get("MANDATE_RESEARCH_USER_AGENT", "python:mandate:0.2 (by /u/mandate)")
    final_url, status, content_type, raw, cut = await _get(url, ua)
    charset = "utf-8"
    m = re.search(r"charset=([\w.-]+)", content_type, re.I)
    if m:
        charset = m.group(1)
    try:
        body = raw.decode(charset, errors="replace")
    except LookupError:
        body = raw.decode("utf-8", errors="replace")
    fetched_at = time.strftime('%Y-%m-%dT%H:%M:%SZ', time.gmtime())
    digest = hashlib.sha256(body.encode("utf-8", "replace")).hexdigest()
    shown = safe_url(url)
    snap_dir = ctx.run_dir / "snapshots"
    snap_dir.mkdir(parents=True, exist_ok=True)
    path = snap_dir / f"{digest}.txt"
    if not path.exists():
        extra = f"# final_url: {safe_url(final_url)}\n" if final_url != url else ""
        extra += f"# truncated_at_bytes: {MAX_FETCH_BYTES}\n" if cut else ""
        path.write_text(f"# url: {shown}\n{extra}# fetched_at: {fetched_at}\n# status: {status}\n\n{body}")
    if ctx.snapshots is not None:
        ctx.snapshots[shown] = digest
    from .. import db
    if ctx.conn is not None:
        db.record_snapshot(ctx.conn, ctx.run_id, shown, digest, len(body), str(path))
    if status >= 400:
        # an error page is a failure the session remembers, not a page to cite
        raise ToolFailed(f"HTTP {status} from {shown}: {redact_text(_to_text(body, content_type))[:300]}")
    parsed: Any = None
    if "json" in content_type or body.lstrip()[:1] in ("{", "["):
        try:
            parsed = json.loads(body)
        except ValueError:
            parsed = None
    note = f", cut at {MAX_FETCH_BYTES} bytes" if cut else ""
    if parsed is not None:
        outline = summarise_json(parsed)
        return (f"[status {status}, fetched_at {fetched_at}, snapshot {digest[:12]}, JSON of {len(body)} chars shown as an "
                f"outline{note}; cite the URL with the values you read here]\n{outline}")
    text = _to_text(body, content_type)
    if len(text) < 200 and "html" in content_type:
        note += "; almost no text: the page likely renders with JavaScript, so its content is not readable here"
    return f"[status {status}, fetched_at {fetched_at}, snapshot {digest[:12]}, {len(text)} chars of {len(body)}{note}]\n{text[:12000]}"


# --- Grounded search -------------------------------------------------------------

# Gemini with the google_search tool. The 11 Oct 2026 live test of the old
# call (maxOutputTokens 1200, default thinking) answered HTTP 200 with no
# grounding sources and a cut-off answer: on Gemini 3 Flash models thinking
# counts against maxOutputTokens and the default level is medium. The
# lowest level 3.8 Flash accepts is "low" (ai.google.dev/gemini-api/docs/thinking).
SEARCH_MODEL = "gemini-3.8-flash"
SEARCH_THINKING = {"thinkingLevel": "low"}
SEARCH_MAX_OUTPUT = 4096
# Google bills grounding on Gemini 3 and later per search query the model
# runs (one prompt usually runs two): 5,000 queries a month free on the paid
# tier, shared across Gemini 3 models and every use of the key, then 14 USD
# per 1,000 (ai.google.dev/gemini-api/docs/pricing, read 11 Oct 2026). The
# ledger counts this month's grounded queries; the first
# GROUNDING_FREE_COUNTED are recorded at 0 USD (the rest of the allowance is
# left for other uses of the key), every later one at the price. The price
# table's web_search_usd_per_1000 for the model wins when it has one
# (migration 0030 adds it). Without a database the list price is used.
GROUNDING_USD_PER_1000 = "14.00"
GROUNDING_FREE_PER_MONTH = 5000
GROUNDING_FREE_COUNTED = 4000
# Grounded searches per session: each one costs about as much as a whole
# deepseek-flash research session.
SEARCH_CAP_SESSION = 2
SEARCH_SOURCES_SHOWN = 8
REDIRECT_HOST = "vertexaisearch.cloud.google.com"
SEARCH_INSTRUCTION = (
    "You are a search assistant for a research tool. Always run Google Search before answering and answer only from what "
    "the search results say. Give short factual lines, each with its date and the site or account it came from. Quote "
    "short phrases verbatim where the wording matters. If the results say nothing relevant, say 'nothing found'. "
    "No opinions, no advice.")


def _search_model() -> str:
    """The grounded_search model from the policy in force, else the default."""
    try:
        from .. import live
        from ..models import load_policy
        for c in load_policy(SETTINGS.model_policy_file, live.CURRENT.policy).get("grounded_search", []):
            if c.provider == "google" and not c.off:
                return c.model
    except Exception:
        pass
    return SEARCH_MODEL


def grounding_queries_this_month(conn: Any) -> int | None:
    """Grounded search queries the ledger holds for this UTC month, or None
    when there is no database to ask."""
    if conn is None:
        return None
    try:
        row = conn.execute("""select coalesce(sum(web_searches), 0) as n from cost_ledger
                              where provider = 'google' and web_searches is not null
                                and date_trunc('month', day_utc::timestamp) = date_trunc('month', now() at time zone 'UTC')""").fetchone()
        return int(row["n"])
    except Exception:
        return None


def grounding_row(model: str, usage: dict[str, Any], queries: int, called_at: Any, conn: Any = None) -> Any:
    """One ledger row: the tokens at the model's rates plus each search
    query at the grounding price, or at 0 while this month's queries are
    inside the free allowance as the ledger counts them."""
    from decimal import Decimal

    from .. import prices
    from ..loops import find_price, price_call
    table = prices.table()
    row = price_call("google", model, usage, called_at, table)
    per_1000 = (find_price(table, "google", model) or {}).get("web_search_usd_per_1000") or GROUNDING_USD_PER_1000
    n = max(int(queries), 1)   # a grounded answer is never free of queries: at least one
    used = grounding_queries_this_month(conn)
    free = used is not None and used + n <= GROUNDING_FREE_COUNTED
    row.web_searches = n
    row.usage_raw = {**(row.usage_raw or {}), "grounding": {"queries": n, "usd_per_1000": str(per_1000),
                                                            "inside_free_allowance": free, "month_queries_before": used}}
    row.cost_tools = Decimal(0) if free else Decimal(n) * Decimal(str(per_1000)) / Decimal(1000)
    if row.cost_usd is not None:
        row.cost_usd += row.cost_tools
    else:
        row.estimated_usd = (row.estimated_usd or Decimal(0)) + row.cost_tools
    return row


async def _resolve_sources(urls: list[str]) -> dict[str, str]:
    """Grounding sources come as vertexaisearch redirect links; the
    Location of each is the real page. Not followed, never fetched."""
    import asyncio

    async def one(u: str) -> tuple[str, str]:
        if urlparse(u).hostname != REDIRECT_HOST:
            return u, u
        try:
            await _check_hop(u)
            async with _client("mandate") as client:
                r = await client.get(u)
            loc = r.headers.get("location")
            return u, (urljoin(u, loc) if r.is_redirect and loc else u)
        except Exception:
            return u, u
    return dict(await asyncio.gather(*(one(u) for u in urls)))


async def _grounded_call(model: str, query: str) -> tuple[int, dict[str, Any] | None, str]:
    """The HTTP call; tests replace it."""
    from .. import calls
    seconds = calls.seconds_for("grounded")
    async with httpx.AsyncClient(timeout=calls.limits(seconds)) as client:
        r = await calls.apost(
            client, f"https://generativelanguage.googleapis.com/v1beta/models/{model}:generateContent",
            seconds=seconds, provider="google", model=model,
            headers={"x-goog-api-key": SETTINGS.gemini_api_key, "content-type": "application/json"},
            json={"systemInstruction": {"parts": [{"text": SEARCH_INSTRUCTION}]},
                  "contents": [{"role": "user", "parts": [{"text": query}]}],
                  "tools": [{"google_search": {}}],
                  "generationConfig": {"maxOutputTokens": SEARCH_MAX_OUTPUT, "thinkingConfig": SEARCH_THINKING}},
        )
    try:
        return r.status_code, r.json(), r.text[:300]
    except ValueError:
        return r.status_code, None, r.text[:300]


async def search(ctx: ToolContext, args: dict[str, Any]) -> str:
    """Grounded web search through Gemini with Google Search. A result
    without grounding sources is a failure, not data. The answer and its
    sources are saved as a snapshot (under the Google search URL of the
    query) so evidence can cite them; each call is a ledger row."""
    from datetime import datetime, timezone
    from urllib.parse import quote_plus
    query = str(args.get("query", "")).strip()
    if not query:
        raise ToolDenied("query is required")
    if not SETTINGS.gemini_api_key:
        raise ToolDenied("search unavailable: no Google key mounted; use the typed tools or fetch known sources directly")
    if ctx.replay:
        raise ToolDenied("replay mode: search disabled")
    from .. import live
    try:
        live.guard("google")
    except live.ProviderOff:
        raise ToolDenied("search unavailable: Google is turned off by the operator; use the typed tools or fetch known sources")
    why = live.skip_reason(ctx.conn, "google")
    if why:
        raise ToolDenied(f"search unavailable: Google is {why}; use the typed tools or fetch known sources")
    used = int(ctx.memo.get("_grounded_searches", 0))
    if used >= SEARCH_CAP_SESSION:
        raise ToolDenied(f"search refused: this session has used its {SEARCH_CAP_SESSION} grounded searches (each one is "
                         "billed); use the typed tools or record the gap under unknowns")
    ctx.memo["_grounded_searches"] = used + 1
    model = _search_model()
    called_at = datetime.now(timezone.utc)
    from .. import calls
    try:
        status, data, raw = await _grounded_call(model, query)
    except calls.CallTimeout as exc:
        # billed as an estimate (it may have run its searches), and the
        # researcher goes on without it rather than waiting again
        from .. import prices
        from ..loops import emit_row, timeout_row
        row = emit_row(timeout_row("google", model, called_at, exc.plain(), prompt_chars=len(query) + len(SEARCH_INSTRUCTION),
                                   max_output=SEARCH_MAX_OUTPUT, table=prices.table()))
        ctx.side_rows.append(row)
        raise ToolFailed(f"grounded search failed: {exc.plain()}; do not retry it this session, use the typed tools or fetch "
                         "known sources")
    if status == 429:
        raise ToolFailed("grounded search is rate limited (HTTP 429): the Google allowance is used up for now; do not retry "
                         "this session")
    if status >= 400 or data is None:
        from ..policy import redact_text
        raise ToolFailed(f"grounded search failed: HTTP {status} {redact_text(raw)[:200]}")
    cand = (data.get("candidates") or [{}])[0]
    meta = cand.get("groundingMetadata") or {}
    queries = [q for q in meta.get("webSearchQueries") or [] if q]
    from ..loops import emit_row
    row = grounding_row(model, data.get("usageMetadata") or {}, len(queries), called_at, ctx.conn)
    row = emit_row(row)
    ctx.side_rows.append(row)
    text = "".join(p.get("text", "") for p in (cand.get("content") or {}).get("parts", []) if not p.get("thought")).strip()
    chunks = [c.get("web") or {} for c in meta.get("groundingChunks") or []]
    chunks = [c for c in chunks if c.get("uri")]
    if not chunks:
        reason = cand.get("finishReason") or "STOP"
        raise ToolFailed(f"grounded search returned no sources (finish {reason}, {len(queries)} search queries): an "
                         "unsourced answer is not evidence. Try a narrower query once, or use the typed tools")
    cut = cand.get("finishReason") == "MAX_TOKENS"
    real = await _resolve_sources([c["uri"] for c in chunks[:SEARCH_SOURCES_SHOWN]])
    sources = []
    for c in chunks[:SEARCH_SOURCES_SHOWN]:
        url = real.get(c["uri"], c["uri"])
        if url not in [s["url"] for s in sources]:
            sources.append({"title": (c.get("title") or "")[:80], "url": url})
    fetched_at = time.strftime('%Y-%m-%dT%H:%M:%SZ', time.gmtime())
    from ..policy import safe_url
    search_url = "https://www.google.com/search?q=" + quote_plus(queries[0] if queries else query)
    listing = "\n".join(f"{i + 1}. {s['title']} {safe_url(s['url'])}" for i, s in enumerate(sources))
    body = (f"# grounded search: Gemini {model} with Google Search; the sources were not opened\n# query: {query}\n"
            f"# search queries run: {'; '.join(queries) or 'not reported'}\n\n{text}\n\nSources:\n{listing}\n")
    digest = hashlib.sha256(body.encode("utf-8", "replace")).hexdigest()
    snap_dir = ctx.run_dir / "snapshots"
    snap_dir.mkdir(parents=True, exist_ok=True)
    path = snap_dir / f"{digest}.txt"
    if not path.exists():
        path.write_text(f"# url: {search_url}\n# fetched_at: {fetched_at}\n# status: {status}\n\n{body}")
    if ctx.snapshots is not None:
        ctx.snapshots[search_url] = digest
        for s_ in sources:   # a page fetched for real keeps its own snapshot
            ctx.snapshots.setdefault(safe_url(s_["url"]), digest)
    if ctx.conn is not None:
        from .. import db
        try:
            db.record_snapshot(ctx.conn, ctx.run_id, search_url, digest, len(body), str(path))
        except Exception:
            pass
    note = "; the answer was cut at the output limit" if cut else ""
    return (f"[grounded search, {len(sources)} sources, fetched_at {fetched_at}, snapshot {digest[:12]}{note}. The sources were "
            "found by search, not opened: cite a source URL with reliability social (or the search URL "
            f"{search_url}), retrieved_at {fetched_at}, and fetch a source first if the claim needs it primary]\n"
            f"{text}\n\nSources:\n{listing}")


async def workspace_read(ctx: ToolContext, args: dict[str, Any]) -> str:
    p = _inside(ctx.run_dir, str(args.get("path", "")))
    if not p.exists():
        return "(no such file)"
    return p.read_text(errors="replace")[:20000]


async def workspace_write(ctx: ToolContext, args: dict[str, Any]) -> str:
    p = _inside(ctx.run_dir, str(args.get("path", "")))
    p.parent.mkdir(parents=True, exist_ok=True)
    content = str(args.get("content", ""))
    if args.get("append"):
        with p.open("a") as fh:
            fh.write(content)
    else:
        p.write_text(content)
    return f"wrote {len(content)} chars to {p.relative_to(ctx.run_dir)}"


def claim_model(market: str | None):
    """The claim shape of a market's roles: equity components for a stock's
    roles, the crypto ones otherwise."""
    from ..schemas import EquityRoleClaim, RoleClaim
    return EquityRoleClaim if market == "equity" else RoleClaim


def components_of(market: str | None) -> tuple[str, ...]:
    from ..schema import Component, EquityComponent
    return (EquityComponent if market == "equity" else Component).__args__  # type: ignore[attr-defined]


async def evidence_append(ctx: ToolContext, args: dict[str, Any]) -> str:
    from pydantic import ValidationError
    raw = args.get("claim", args)
    try:
        claim = claim_model(ctx.market).model_validate(raw)
    except ValidationError as exc:
        # said in full so the model can correct the claim on its next call
        comp = raw.get("component") if isinstance(raw, dict) else None
        allowed = ", ".join(components_of(ctx.market))
        bad = f"component {comp!r} is not one of this role's components ({allowed}); " if comp not in components_of(ctx.market) else ""
        raise ValueError(f"claim not recorded: {bad}{str(exc)[:400]}") from None
    with (ctx.run_dir / "evidence.jsonl").open("a") as fh:
        fh.write(json.dumps(claim.model_dump()) + "\n")
    return f"recorded {claim.claim_id}"


REGISTRY: dict[str, ToolSpec] = {
    "fetch": ToolSpec("fetch", "Fetch a URL on the egress allowlist and return its text; the body is snapshotted under its hash.",
                      {"type": "object", "properties": {"url": {"type": "string"}}, "required": ["url"]}, fetch),
    "search": ToolSpec("search", "Grounded web search; returns an answer with source URLs to fetch and cite.",
                       {"type": "object", "properties": {"query": {"type": "string"}}, "required": ["query"]}, search),
    "workspace_read": ToolSpec("workspace_read", "Read a file in the run workspace.",
                               {"type": "object", "properties": {"path": {"type": "string"}}, "required": ["path"]}, workspace_read),
    "workspace_write": ToolSpec("workspace_write", "Write or append a file in the run workspace.",
                                {"type": "object", "properties": {"path": {"type": "string"}, "content": {"type": "string"}, "append": {"type": "boolean"}},
                                 "required": ["path", "content"]}, workspace_write, readonly=False),
    "evidence_append": ToolSpec("evidence_append", "Record one claim to evidence.jsonl. Fields: claim_id, claim, component, source_url, retrieved_at, excerpt, supports, reliability.",
                                {"type": "object", "properties": {"claim": {"type": "object"}}, "required": ["claim"]}, evidence_append, readonly=False),
}


def _with_data_tools() -> None:
    """The typed data tools (worker/worker/data/tools.py) add themselves to
    REGISTRY when that module is imported; importing it here, on first use
    rather than at load, keeps worker.data and worker.tools free of a cycle."""
    from ..data import tools as _data_tools  # noqa: F401


def to_openai(names: tuple[str, ...]) -> list[dict[str, Any]]:
    _with_data_tools()
    return [{"type": "function", "function": {"name": n, "description": REGISTRY[n].description, "parameters": REGISTRY[n].parameters}}
            for n in names if n in REGISTRY]


def _call_key(name: str, args: dict[str, Any]) -> str:
    return name + " " + json.dumps(args, sort_keys=True, default=str)


def _short(name: str, args: dict[str, Any]) -> str:
    from ..policy import redact_text
    if name == "evidence_append":
        return name
    text = ", ".join(f"{k}={v}" for k, v in args.items() if k not in ("content", "claim"))
    return redact_text(f"{name}({text[:140]})")


async def dispatch(ctx: ToolContext, name: str, args: dict[str, Any]) -> tuple[str, bool]:
    """Run a tool under the guard. Returns (result text, allowed).

    Failure memory: an identical call (same tool, same arguments) that
    failed FAILURE_REPEATS times in this session is refused without running,
    with its original error, so a model that keeps retrying a wrong URL
    costs nothing more than the turn it spends asking."""
    _with_data_tools()
    spec = REGISTRY.get(name)
    if spec is None:
        return f"unknown tool {name}", False
    key = _call_key(name, args)
    seen = ctx.failures.get(key)
    if seen and seen[0] >= FAILURE_REPEATS:
        ctx.tried.append(f"{_short(name, args)}: refused, failed {seen[0]} times before")
        return (f"refused without running: this exact request already failed {seen[0]} times in this session "
                f"({seen[1]}). Do not repeat it: use another tool or source, or record the gap under unknowns."), False

    def failed(msg: str) -> None:
        entry = ctx.failures.setdefault(key, [0, msg])
        entry[0] += 1
        entry[1] = msg[:300]
        ctx.tried.append(f"{_short(name, args)}: {msg[:160]}")

    try:
        out = await spec.handler(ctx, args)
    except ToolDenied as exc:
        failed(f"denied: {exc}")
        return f"denied: {exc}", False
    except ToolFailed as exc:
        failed(f"unavailable: {exc}")
        return f"unavailable: {exc}", True
    except Exception as exc:  # a tool failure is a result, not a crash
        failed(f"error: {type(exc).__name__}: {exc}")
        return f"error: {type(exc).__name__}: {exc}", True
    if name not in ("workspace_read", "workspace_write", "evidence_append"):
        ctx.tried.append(f"{_short(name, args)}: ok")
    return out, True
