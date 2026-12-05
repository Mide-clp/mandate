"""The thesis engine: research, compile, freeze
validation and the 30 day cooldown, with every model call through the bound
caller (thesis/llm.py) on the policy's compile task.

The AI layer of the thesis engine.

Two passes, then a freeze that happens in code:

    1. RESEARCH   DeepSeek reads the corpus we assembled in thesis_facts and
                  writes prose. Gemini search grounding is attempted first as
                  optional enrichment; its quota is spent, so a 429 is treated
                  as the normal case and the run continues as corpus_only.
    2. COMPILE    DeepSeek, no tools, JSON mode, temperature 0 on the first
                  attempt and 0.4 on the retry, because a temperature 0 call
                  would reproduce the same malformed answer.
    3. FREEZE     Validation in code, never by a model. Every predicate must
                  name a metric from the closed registry, must carry a
                  persistence rule, and must actually evaluate today. One retry
                  naming the offence. If it still fails, nothing is persisted.
                  A missing thesis is better than a broken one.

Nothing here computes a number the fact pack could have computed. The model is
handed ground truth and is forbidden from recomputing it, which is what makes
two runs on the same day cite identical figures.

Public surface:

    build_thesis(portfolio_id, ticker, ...)      async, the whole pipeline
    build_thesis_blocking(...)                   the same, synchronous
    run_research(pack, corpus, ...)              pass 1 on its own
    compile_thesis(...)                          pass 2 on its own
    validate_thesis(obj, pack, ctx)              the freeze, no AI, no writes
    set_deepseek_client(client)                  inject a stub for testing

This module is not wired into main.py. The API endpoints import it.
"""
from __future__ import annotations

import json
import logging
import os
import re
import time
from datetime import datetime, timezone
from typing import Any, Callable, Optional

from ..facts import pack as facts
from ..facts import llm as _llm
from ..facts.corpus import build_corpus as _build_corpus
from . import deepdive, store
from . import figures as _figures
from .grounding import run_grounding

log = logging.getLogger("portfolio.thesis.engine")

# The two characters this project never emits. Written as escapes so the source
# file itself stays clean of them.
EM_DASH = "\u2014"
EN_DASH = "\u2013"

DEEPSEEK_BASE_URL = "https://api.deepseek.com"
GEMINI_NATIVE_ROOT = "https://generativelanguage.googleapis.com/v1beta/models"

# Section 7.2: generation is deliberate and rare. Rebuilding inside the window
# needs force=True, which records why.
COOLDOWN_DAYS = 30

# What goes into the research prompt. The corpus routinely returns 150 articles
# and most of them are the same wire story; the newest slice carries the signal
# and keeps the call cheap.
MAX_CORPUS_ARTICLES = 45
MAX_SUMMARY_CHARS = 260
MAX_LOG_ROWS = 25
RESEARCH_WORD_CAP = 800

VALID_STANCE = ("accumulate", "hold", "trim", "exit", "avoid")
VALID_CONFIDENCE = ("high", "medium", "low")
VALID_SEVERITY = ("fatal", "structural", "watch")
VALID_KIND = ("hard", "soft")

MIN_PREDICATES = 3
MAX_PREDICATES = 10

# Kept in step with thesis_monitor.COMPARISON_OPS, read from it at import time
# so the two can never drift. The literal is only the fallback.
COMPARISON_OPS = ("lt", "lte", "gt", "gte", "eq", "ne", "pct_change_lt", "pct_change_gt")
PCT_CHANGE_OPS = ("pct_change_lt", "pct_change_gt")
try:  # pragma: no cover, import guard only
    from . import monitor as _monitor

    COMPARISON_OPS = tuple(_monitor.COMPARISON_OPS)
except Exception as _exc:  # the engine must not die because the monitor moved
    log.warning("could not read COMPARISON_OPS from thesis_monitor: %r", _exc)

BANNED_PHRASES = (
    "well positioned", "well-positioned", "strong fundamentals",
    "attractive valuation", "poised to benefit", "long term play",
    "long-term play", "solid company", "strong candidate", "stands out",
    "compelling opportunity", "robust growth",
)


# ---------------------------------------------------------------------------
# Small helpers
# ---------------------------------------------------------------------------

def _now() -> datetime:
    return datetime.now(timezone.utc)


def _today_line() -> str:
    return f"Today is {_now().strftime('%d %B %Y')}. Treat anything older than that as history."


def _num(value: Any) -> Optional[float]:
    if value is None or isinstance(value, bool):
        return None
    try:
        f = float(value)
    except (TypeError, ValueError):
        return None
    if f != f or f in (float("inf"), float("-inf")):
        return None
    return f


def _round(value: Any, places: int = 4) -> Any:
    f = _num(value)
    if f is None:
        return value
    if abs(f) >= 1000:
        return round(f, 2)
    return round(f, places)


def dedash(text: Any) -> Any:
    """Strip em and en dashes out of anything the model produced.

    The prompt forbids them and the model still reaches for one now and then, so
    this is the belt to the prompt's braces. A dash between digits becomes
    " to " because that is what a range means; everywhere else it becomes a
    comma, which is what the dash was standing in for.
    """
    if isinstance(text, dict):
        return {k: dedash(v) for k, v in text.items()}
    if isinstance(text, list):
        return [dedash(v) for v in text]
    if not isinstance(text, str):
        return text
    if EM_DASH not in text and EN_DASH not in text:
        return text
    out = re.sub(r"(?<=\d)\s*[" + EM_DASH + EN_DASH + r"]\s*(?=\d)", " to ", text)
    out = re.sub(r"\s*[" + EM_DASH + EN_DASH + r"]\s*", ", ", out)
    out = re.sub(r",\s*,", ",", out)
    return out.strip()


def _slug(text: str, fallback: str = "predicate") -> str:
    s = re.sub(r"[^a-z0-9]+", "_", (text or "").lower()).strip("_")
    return s[:48] or fallback


def _word_count(text: str) -> int:
    return len(re.findall(r"\S+", text or ""))


def _stage(callback: Optional[Callable[[str, dict], None]], name: str, **detail) -> None:
    """Progress labels for the UI. A broken callback must never take a build
    down, so every exception is swallowed."""
    log.info("thesis stage: %s %s", name, detail or "")
    if callback is None:
        return
    try:
        callback(name, detail)
    except Exception as exc:
        log.warning("stage callback failed at %s: %r", name, exc)


# ---------------------------------------------------------------------------
# The DeepSeek client
# ---------------------------------------------------------------------------

_client_override: Any = None


def set_deepseek_client(client: Any) -> None:
    """Inject a client, or None to go back to the real one.

    Exists so the prompt wiring can be exercised against a stub that returns
    canned JSON without spending anything.
    """
    global _client_override
    _client_override = client


def deepseek_model() -> str:
    """The model the policy's compile task resolves to right now (the legacy
    name is kept because the stored models block reads it)."""
    caller = _llm.current()
    if caller is not None and hasattr(caller, "models"):
        return caller.models("compile") or "unresolved"
    return "unresolved"


def _chat(system: str, user: str, *, temperature: float, json_mode: bool,
          max_tokens: int = 24000, model: str | None = None, task: str = "compile") -> tuple[str, dict]:
    """One model call through the bound caller on the policy's `task` (the
    legacy called DeepSeek directly). Returns (text, usage). Temperature is
    the single shot's own (0 for the JSON runners); the compile retry relies
    on the corrective prompt, not on a warmer sample."""
    caller = _llm.current()
    if caller is None:
        raise RuntimeError("no model caller bound; the thesis engine runs inside a worker job")
    started = time.time()
    before = len(getattr(caller, "rows", []) or [])
    if json_mode:
        text = json.dumps(caller.json(task, system, user, max_tokens=min(max_tokens, 32000)))
    else:
        text = caller.text(task, system, user, max_tokens=min(max_tokens, 16000))
    rows = (getattr(caller, "rows", []) or [])[before:]
    usage = {"model": deepseek_model() if task == "compile" else task, "temperature": temperature,
             "seconds": round(time.time() - started, 1), "responses": len(rows),
             "cost_usd": float(sum((r.cost_usd or 0) for r in rows if getattr(r, "cost_usd", None) is not None)) if rows else None}
    return text, usage


def _parse_json_object(text: str) -> tuple[Optional[dict], Optional[str]]:
    """JSON mode is reliable but not guaranteed. Returns (obj, error)."""
    if not text:
        return None, "the model returned an empty response"
    try:
        obj = json.loads(text)
    except ValueError:
        start, end = text.find("{"), text.rfind("}")
        if start == -1 or end <= start:
            return None, "the response contained no JSON object"
        try:
            obj = json.loads(text[start:end + 1])
        except ValueError as exc:
            return None, f"the response was not valid JSON: {exc}"
    if not isinstance(obj, dict):
        return None, f"the response parsed to {type(obj).__name__}, not an object"
    return obj, None


# ---------------------------------------------------------------------------
# Rendering the ground truth for the prompt
# ---------------------------------------------------------------------------

def _fact_line(label: str, node: Any) -> Optional[str]:
    if not isinstance(node, dict) or "value" not in node:
        return None
    value = node.get("value")
    if value is None:
        return f"  {label} = NOT AVAILABLE ({node.get('reason') or 'no reason recorded'})"
    return f"  {label} = {_round(value)}  [{node.get('source')}]"


# The holder's own prose thesis and invalidation live in asset_meta. They are
# an opinion, not evidence, so they are rendered separately from the position
# facts. Left inside the POSITION block the model read them as the spec and
# transcribed the prose into predicates instead of deriving its own.
PRIOR_VIEW_KEYS = ("asset_thesis_text", "asset_invalidation_text")


def render_position(pack: dict) -> str:
    lines = ["POSITION (yours, from the register, this is what the thesis is about)"]
    for key, node in (pack.get("position") or {}).items():
        if key in PRIOR_VIEW_KEYS:
            continue
        line = _fact_line(key, node)
        if line:
            lines.append(line)

    rows = pack.get("position_log") or []
    if rows:
        lines.append("")
        lines.append(f"POSITION LOG ({len(rows)} entries, oldest first)")
        for row in rows[-MAX_LOG_ROWS:]:
            delta = _num(row.get("qty_delta")) or 0.0
            verb = "added" if delta > 0 else ("trimmed" if delta < 0 else "adjusted")
            lines.append(
                f"  {str(row.get('timestamp'))[:10]} {verb} {abs(delta):.6g} units at "
                f"{_round(row.get('price_used'))}, holding {_round(row.get('qty_total'))} after"
                + (f", note: {row['note']}" if row.get("note") else "")
            )
    return "\n".join(lines)


def _prior_view_snapshot(pack: dict) -> dict:
    """The holder's own thesis and invalidation, recorded but never prompted.

    Blind generation means the model never saw these. Storing them next to the
    result is what makes the comparison honest: any agreement is convergence,
    not an echo.
    """
    pos = pack.get("position") or {}
    prior = pack.get("prior_thesis") or {}
    return {
        "their_thesis": ((pos.get("asset_thesis_text") or {}).get("value") or None),
        "their_invalidation": ((pos.get("asset_invalidation_text") or {}).get("value") or None),
        "had_prior_ai_thesis": bool(prior.get("present")),
        "shown_to_model": False,
    }


def render_prior_view(pack: dict) -> str:
    """The holder's own words. NOT sent to the model during generation.

    Kept because the divergence report compares the finished thesis against it
    after the fact. Generation runs blind on purpose: an opinion in the prompt
    anchors the model, and a transcribed condition looks identical to a derived
    one while resting on nothing measured.
    """
    pos = pack.get("position") or {}
    thesis = ((pos.get("asset_thesis_text") or {}).get("value") or "").strip()
    inval = ((pos.get("asset_invalidation_text") or {}).get("value") or "").strip()
    if not thesis and not inval:
        return ("THE HOLDER'S PRIOR VIEW\n"
                "  None on file. Derive everything from the evidence.")
    lines = ["THE HOLDER'S PRIOR VIEW (opinion, not evidence, and possibly stale)"]
    if thesis:
        lines.append(f"  Their thesis: {thesis}")
    if inval:
        lines.append(f"  What they said would break it: {inval}")
    lines.append("")
    lines.append("  Treat this as a claim to be tested, never as a template. Derive your")
    lines.append("  own conditions from the fact pack and the research, as if this block")
    lines.append("  were absent. You may land on one of their conditions only when your")
    lines.append("  own evidence independently takes you there, and then you must say so")
    lines.append("  and attach a real metric and threshold. If your analysis contradicts")
    lines.append("  their view, say that plainly in the body: that disagreement is the")
    lines.append("  most useful thing this note can contain.")
    return "\n".join(lines)


def render_market(pack: dict) -> str:
    lines = [f"MARKET FACTS for {pack.get('ticker')} ({pack.get('asset_type')})"]
    for key, node in (pack.get("market") or {}).items():
        if key == "cmc" and isinstance(node, dict) and "value" not in node:
            continue
        line = _fact_line(key, node)
        if line:
            lines.append(line)
        elif isinstance(node, dict) and node.get("value") is None and "valuation" in key:
            continue
    cmc = (pack.get("market") or {}).get("cmc")
    if isinstance(cmc, dict) and "value" not in cmc:
        lines += render_cmc(cmc)
    return "\n".join(lines)


def render_cmc(block: dict) -> list[str]:
    """The fact pack's CoinMarketCap block, compact: the page every field is
    sourced to is named once in the heading, and a field from anywhere else,
    or one that is a claim or an estimate, carries its own label."""
    nodes = [(k, n) for k, n in block.items() if isinstance(n, dict) and n.get("value") is not None]
    if not nodes:
        return []
    page = next((n["source"].split(" (", 1)[0] for _, n in nodes if str(n.get("source", "")).startswith("coinmarketcap.com/currencies/")),
                "coinmarketcap.com")
    out = [f"COINMARKETCAP CONTEXT (read by the core; every field from {page} unless labelled)"]
    for key, node in nodes:
        src = str(node.get("source") or "")
        if src == page:
            tag = ""
        elif src.startswith(page + " ("):
            tag = src[len(page) + 2:].rstrip(")")
            tag = "" if tag.startswith("nightly quote") else tag
        else:
            tag = src
        if key == "fear_greed_label" and "fear_greed" in block:
            continue
        v = _round(node["value"])
        if isinstance(v, float) and v.is_integer() and abs(v) < 1e15:
            v = int(v)
        if key == "fear_greed" and isinstance(block.get("fear_greed_label"), dict) and block["fear_greed_label"].get("value"):
            v = f"{v} ({block['fear_greed_label']['value']})"
        out.append(f"  cmc.{key} = {v}" + (f"  [{tag}]" if tag else ""))
    return out


def render_metrics(pack: dict) -> str:
    """Every registry metric with the value the monitor will read tomorrow.

    The model sets thresholds against these exact numbers, so a predicate is
    born knowing how much room it has.
    """
    lines = ["LIVE METRIC READINGS (the monitor reads these same metrics daily)"]
    for name, result in sorted((pack.get("metrics") or {}).items()):
        if result.get("ok"):
            lines.append(f"  {name} = {_round(result.get('value'))} {result.get('unit') or ''}".rstrip())
        else:
            lines.append(f"  {name} = UNAVAILABLE TODAY ({result.get('error')}), "
                         f"do not build a predicate on it")
    return "\n".join(lines)


def render_gaps(pack: dict) -> str:
    lines = []
    missing = pack.get("missing") or []
    failures = pack.get("failures") or []
    coverage = pack.get("coverage") or {}
    lines.append(
        f"COVERAGE: {coverage.get('metrics_available')} of {coverage.get('metrics_legal')} "
        f"metrics available, {coverage.get('fields_missing')} fields missing."
    )
    if failures:
        lines.append("SOURCE FAILURES on this run:")
        for f in failures[:12]:
            lines.append(f"  {f.get('source')}: {f.get('error')}")
    if missing:
        lines.append("ABSENT FIELDS (say so rather than guessing, and score conservatively):")
        for m in missing[:20]:
            lines.append(f"  {m.get('field')}: {m.get('reason')}")
    return "\n".join(lines)


PRIOR_DIGEST_MAX = 1800


def render_prior_thesis(pack: dict) -> str:
    """A breaks-only digest of the earlier versions: which conditions broke,
    when, after how many trips, and what the monitor saw, plus what the price
    did next when the history card has it. Never the earlier headline, body,
    stance or conviction: the build stays an independent view (compile rule
    0) and only learns how the last version failed."""
    prior = pack.get("prior_thesis") or {}
    if not prior.get("present"):
        return "HOW EARLIER VERSIONS BROKE: there is no earlier version of this thesis."
    versions = prior.get("versions") or []
    followed = {(f.get("version"), f.get("predicate_id")): f for f in (prior.get("followed") or [])}
    lines = ["HOW EARLIER VERSIONS BROKE (breaks only; their claims and prose are withheld on purpose)"]
    any_break = False
    for v in versions:
        head = f"  v{v.get('version')} ({v.get('status')}, from {str(v.get('created_at') or '')[:10]}"
        if v.get("superseded_at"):
            head += f", closed {str(v['superseded_at'])[:10]}"
            if v.get("supersede_reason"):
                head += f": {v['supersede_reason']}"
        head += f"; {v.get('trips', 0)} trip(s) in all)"
        breaks = v.get("breaks") or []
        if not breaks:
            lines.append(head + ": no condition breached.")
            continue
        any_break = True
        lines.append(head + ":")
        for b in breaks:
            line = (f"    broke {str(b.get('at') or '')[:10]}: {b.get('claim') or b.get('predicate_id')} "
                    f"[{b.get('severity') or 'severity unknown'}"
                    + (f", {b['trips']} trip(s)" if b.get("trips") else "") + "]")
            if b.get("how_met"):
                line += f". Monitor: {b['how_met']}"
            f = followed.get((v.get("version"), b.get("predicate_id")))
            if f and f.get("line"):
                line += f". After it: {f['line']}"
            lines.append(line)
    if not versions:
        lines.append("  An earlier version exists but its history could not be read.")
    if any_break:
        lines.append("  Use this only to avoid a condition that already failed for a reason that still applies, or to set its "
                     "threshold with more room. Derive every condition afresh from the evidence below.")
    text = "\n".join(lines)
    return text if len(text) <= PRIOR_DIGEST_MAX else text[:PRIOR_DIGEST_MAX - 3] + "..."


def attach_history(pack: dict, today=None) -> None:
    """The history card for a validated asset (worker.history), and what the
    price did after each earlier break, onto the pack after its hashes are
    taken: context for the compile pass, never a fact the hashes or the
    monitor read. Nothing is attached for an asset that is not validated."""
    sid = pack.get("subject_id")
    if not sid:
        return
    try:
        from .. import history
        conn = _book_conn()
        card = history.safe_build(conn, sid, today=today)
    except Exception as exc:  # context only
        log.warning("history card for %s: %r", pack.get("ticker"), exc)
        return
    if not card.reason:
        return
    pack["history_card"] = card.text
    pack["history_tokens"] = card.tokens
    pack["analogues"], _ = history.analogue_block(conn, sid, today)
    prior = pack.get("prior_thesis")
    if isinstance(prior, dict) and prior.get("present"):
        pid = pack.get("portfolio_id")
        prior["followed"] = [f for f in card.facts.get("followed") or [] if (f.get("portfolio_id") or None) == (pid or None)]


def _book_conn():
    from ..facts import book
    return book.current().conn


def render_history(pack: dict) -> str:
    text = pack.get("history_card") or ""
    if not text:
        return ""
    if pack.get("analogues"):
        text += "\n" + pack["analogues"]
    return ("\n=== HISTORY CARD, COMPUTED IN CODE FROM STORED DATA ===\n" + text + "\n"
            "Use it for base rates and context: where the price sits in its own range and cycles, how earlier calls on this "
            "asset turned out, and what followed earlier breaks. Every figure carries its sample size; a single year is one "
            "regime, so weigh it as such, and never let it replace the evidence above.\n")


def corpus_digest(corpus: dict, max_articles: int = MAX_CORPUS_ARTICLES) -> str:
    """The corpus as the research pass sees it: dated, sourced, deduplicated."""
    sentiment = corpus.get("sentiment") or {}
    lines = []
    if sentiment.get("available"):
        lines.append(
            "NUMERIC NEWS SENTIMENT (Alpha Vantage, relevance weighted, roughly -1 to 1): "
            f"7 day {_round(sentiment.get('news_score_7d'))} over "
            f"{sentiment.get('article_count_7d')} articles, 30 day "
            f"{_round(sentiment.get('news_score_30d'))} over "
            f"{sentiment.get('article_count_30d')} articles."
        )
    else:
        lines.append(f"NUMERIC NEWS SENTIMENT: not available ({sentiment.get('reason')}).")

    filings = corpus.get("filings") or {}
    if filings.get("available"):
        lines.append(
            f"SEC FILINGS: {filings.get('form_8k_7d')} 8-K in 7 days, "
            f"{filings.get('form_8k_30d')} in 30 days, {filings.get('form_8k_90d')} in 90 days. "
            f"Form 4: {filings.get('form_4_30d')} in 30 days, {filings.get('form_4_90d')} in 90 days."
        )
        recent = filings.get("recent") or []
        for f in recent[:10]:
            lines.append(f"  filed {f.get('filed')} {f.get('form')} {f.get('items') or ''}".rstrip())
    else:
        lines.append(f"SEC FILINGS: not available ({filings.get('reason')}).")

    articles = (corpus.get("articles") or [])[:max_articles]
    lines.append("")
    lines.append(f"NEWS CORPUS: {corpus.get('article_count')} deduplicated articles, "
                 f"the {len(articles)} most recent shown. This is the only news you have. "
                 f"Do not cite a story that is not in this list.")
    for art in articles:
        summary = (art.get("summary") or "").strip().replace("\n", " ")
        if len(summary) > MAX_SUMMARY_CHARS:
            summary = summary[:MAX_SUMMARY_CHARS] + "..."
        score = art.get("sentiment_score")
        score_txt = f" [sentiment {_round(score, 2)}]" if _num(score) is not None else ""
        lines.append(
            f"- {str(art.get('published'))[:16]} ({art.get('source') or art.get('provider')})"
            f"{score_txt} {art.get('title')}"
        )
        if summary:
            lines.append(f"    {summary}")
        if art.get("url"):
            lines.append(f"    {art['url']}")
    return "\n".join(lines)


def fact_digest(pack: dict) -> str:
    """Everything the thesis is allowed to cite, as text rather than raw JSON.

    Raw JSON of the pack costs roughly twice the tokens and reads worse, and the
    model only needs the values and where they came from.
    """
    blocks = [
        f"FACT PACK for {pack.get('ticker')} in portfolio "
        f"{pack.get('portfolio_id')} ({pack.get('portfolio_name')}), "
        f"built {pack.get('generated_at')}, fact_hash {str(pack.get('fact_hash'))[:12]}.",
        "Every number below was computed in code. Cite these. Never recompute one, "
        "never estimate one, never introduce a number that is not here.",
        "",
        render_position(pack) if pack.get("asset_type") != "theme" else
        "POSITION: none. A theme is a market narrative, not a holding.",
        "",

        render_market(pack),
        "",
        render_metrics(pack),
        "",
        render_gaps(pack),
        "",

    ]
    return "\n".join(blocks)


# ---------------------------------------------------------------------------
# Pass 1: research
# ---------------------------------------------------------------------------

RESEARCH_SYSTEM = (
    "You are a research analyst assembling evidence for an investment thesis. "
    "You surface what is observable and dated. You do not conclude, recommend or "
    "value. Never use an em dash or an en dash; use a comma or a period."
)


def build_research_prompt(pack: dict, corpus: dict, grounding_text: str = "",
                          user_reason: Optional[str] = None,
                          horizon_months: int = 12, deep_dive: Optional[dict] = None) -> str:
    ticker = pack.get("ticker")
    name = ((pack.get("market") or {}).get("company_name") or {}).get("value") or ticker
    reason_block = (
        f"\nTHE HOLDER'S STATED REASON FOR HOLDING: {user_reason}\n"
        "Weigh the evidence against that reason specifically.\n" if user_reason else ""
    )
    grounding_block = (
        f"\nLIVE SEARCH NOTES (Google grounded, treat as one more source, not as truth):\n"
        f"{grounding_text}\n" if grounding_text else ""
    )
    dive_block = (
        "\n=== THE NEWEST DEEP DIVE ===\n" + deepdive.render_deep_dive(deep_dive) + "\n"
        "Read the corpus against it: say in WHAT CHANGED IN 90 DAYS where the corpus confirms, "
        "updates or contradicts its figures, and carry its strongest case against into THE BEAR CASE.\n"
        if deep_dive else ""
    )
    return f"""{_today_line()}

You are reading a news corpus about {name} ({ticker}) that was assembled in code from
Alpha Vantage, Google News, yfinance, SEC EDGAR and RSS. Someone already holds this
position and is about to write a thesis they intend to hold for {horizon_months} months.
{reason_block}
Write a brief of UNDER {RESEARCH_WORD_CAP} words with these six short sections and nothing else:

1. CONSENSUS. What the market currently believes about this asset, in one paragraph.
2. WHAT CHANGED IN 90 DAYS. Dated and sourced. Material only. If the corpus does not
   show a material change, say that plainly rather than inflating a minor story.
3. THE BEAR CASE. Put it as an informed bear would put it, at full strength. No strawman.
4. SENTIMENT. What the tone of coverage is, naming the numeric sentiment score where the
   corpus gives one, and flagging that headline tone is qualitative.
5. SCHEDULED EVENTS in the next 12 months: earnings, filings, product launches, court
   dates, regulatory decisions, unlocks. Dates where the corpus gives them.
6. FALSIFIERS. This is the section that matters. List 5 to 8 observable things that would
   most damage the bull case. Each one must be an observation, not an opinion, and must
   be phrased so that a machine reading a number could tell whether it happened. Prefer
   things that map onto measurable quantities: margins, growth, sentiment scores, short
   interest, analyst counts, valuation multiples, filing counts, volume.

RULES
- Evidence or it did not happen. Every claim ties to a dated article in the corpus below.
- Do not invent a story, a date, a number or a source. The corpus is all you have.
- Do not give a recommendation, a price target or a valuation opinion. That is the next
  pass's job, not yours.
- Never use an em dash or an en dash anywhere. Use a comma or a period.
{grounding_block}{dive_block}
=== CORPUS ===
{corpus_digest(corpus)}
"""


def run_research(pack: dict, corpus: dict, user_reason: Optional[str] = None,
                 horizon_months: int = 12, use_grounding: bool = True,
                 on_stage: Optional[Callable[[str, dict], None]] = None,
                 deep_dive: Optional[dict] = None) -> dict:
    """Pass 1. Never raises. Returns the brief plus how it was produced.

    research_mode is `grounded` when the Gemini call added something and
    `corpus_only` otherwise. `starved` is True only when DeepSeek itself failed,
    which forces the thesis to confidence low.
    """
    ticker = pack.get("ticker")
    name = ((pack.get("market") or {}).get("company_name") or {}).get("value")

    theme = pack.get("asset_type") == "theme"
    if theme:
        name = _theme_name(pack)
    grounding = {"ok": False, "text": "", "sources": [], "error": "grounding not attempted",
                 "status": None}
    if use_grounding:
        _stage(on_stage, "Reading the last 90 days", step="grounding")
        grounding = run_grounding(ticker, "market theme" if theme else (pack.get("asset_type") or ""), name)

    mode = "grounded" if grounding.get("ok") else "corpus_only"
    if theme:
        prompt = build_theme_research_prompt(pack, corpus, grounding.get("text") or "", user_reason, horizon_months)
    else:
        prompt = build_research_prompt(pack, corpus, grounding.get("text") or "",
                                       user_reason, horizon_months, deep_dive)

    _stage(on_stage, "Reading the last 90 days", step="brief", mode=mode,
           articles=corpus.get("article_count"))
    brief, usage, error = "", None, None
    try:
        text, usage = _chat(RESEARCH_SYSTEM, prompt, temperature=0.2, json_mode=False,
                            max_tokens=16000)
        brief = dedash(text)
    except Exception as exc:
        error = f"{type(exc).__name__}: {exc}"
        log.warning("research pass failed for %s, continuing research starved: %s", ticker, error)

    sources = list(grounding.get("sources") or [])
    for art in (corpus.get("articles") or [])[:20]:
        if art.get("url"):
            sources.append({"title": art.get("title") or art["url"], "url": art["url"]})

    return {
        "brief": brief,
        "words": _word_count(brief),
        "research_mode": mode,
        "starved": not brief,
        "error": error,
        "grounding": {k: grounding.get(k) for k in ("ok", "status", "error", "model")},
        "sources": sources,
        "usage": usage,
        "model": deepseek_model() if brief else None,
        "corpus_articles": corpus.get("article_count"),
    }


# ---------------------------------------------------------------------------
# Pass 2: compile
# ---------------------------------------------------------------------------

COMPILE_SYSTEM = (
    "You compile investment theses into a strict JSON object. You are handed facts "
    "computed in code and you never recompute or contradict them. You commit in advance "
    "to the measurable conditions that would prove the thesis wrong. You always reply "
    "with a single valid JSON object and nothing else. Never use an em dash or an en dash."
)

REPORT_RULES = """REPORT RULES, hard requirements:
1. EVIDENCE OR IT DID NOT HAPPEN. Every claim names a fact pack field, a live metric
   reading, or a dated article from the research brief. A claim you cannot source does
   not go in.
2. QUANTIFY EVERYTHING. Every material claim carries "measured value versus bar", for
   example "gross margin 69.8% versus the 60% floor the thesis needs" or "P/S 28.4 sits
   dearer than 4 of the last 5 fiscal years". Use the exact numbers given to you.
3. MECHANISM, NOT JUDGEMENT. Never write that a valuation is attractive or a company is
   strong. Write the mechanism and its consequence: what has to happen, to which line of
   the business, for the position to work, and what it is worth if it does.
4. HONEST MAYBES. Where the evidence is genuinely mixed, say so and name the single fact
   that would resolve it. Where a fact pack field is absent, say it is absent and score
   conservatively. Never fill a gap with an estimate.
5. BANNED PHRASES: "well positioned", "strong fundamentals", "attractive valuation",
   "poised to benefit", "long term play", "solid company", "stands out", "compelling
   opportunity", "robust growth". Say the specific thing instead.
6. NEVER use an em dash or an en dash anywhere in any field. Not in the headline, not in
   the body, not in a claim, not in breach_means. Use a comma or a period. This is
   absolute.
7. NO HEDGING FILLER. No "it is worth noting", no "investors should consider". Say it."""


_MARGIN_EXAMPLE = """  {
    "id": "gross_margin_floor",
    "kind": "hard",
    "claim": "Gross margin holds above 60%",
    "metric": "fund.gross_margin",
    "params": {},
    "op": "lt",
    "threshold": 60,
    "unit": "percent",
    "persistence": { "consecutive_checks": 3 },
    "severity": "structural",
    "breach_means": "The thesis rests on pricing power surviving competition. Margin under 60% means the pricing power is going, which is the premise failing rather than a soft quarter.",
    "evidence_source": "yfinance info"
  }"""

# The example when fundamentals cannot be read today: a metric every stock and
# coin has a live reading for, so the example never models a rejected choice.
_PRICE_EXAMPLE = """  {
    "id": "holds_above_52w_low",
    "kind": "hard",
    "claim": "The price holds well clear of its 52 week low",
    "metric": "price.pct_from_52w_low",
    "params": {},
    "op": "lt",
    "threshold": 15,
    "unit": "percent",
    "persistence": { "consecutive_checks": 3 },
    "severity": "structural",
    "breach_means": "The thesis rests on the market already pricing in the recovery. A price back within 15% of its yearly low means the market has stopped believing it, which is the premise failing rather than a soft week.",
    "evidence_source": "Yahoo chart"
  }"""


def _unavailable(pack: dict) -> set[str]:
    """The metrics the fact pack could not read today."""
    return {name for name, r in (pack.get("metrics") or {}).items() if isinstance(r, dict) and not r.get("ok")}


def _predicate_schema_block(unavailable: Optional[set[str]] = None) -> str:
    example = _PRICE_EXAMPLE if "fund.gross_margin" in (unavailable or set()) else _MARGIN_EXAMPLE
    return """A hard predicate, the normal case:
""" + example + """

A soft predicate, for the real risks no number can see:
  {
    "id": "export_ban_widens",
    "kind": "soft",
    "claim": "No new export control that removes a top three revenue geography",
    "search_queries": ["NVIDIA export controls China", "NVIDIA chip export ban"],
    "judge_rubric": "Counts only if a government has issued a binding rule, confirmed by the company or by two independent outlets, that blocks sales of a current product line into a market worth more than 10% of revenue. A proposal, a leak, or a rule the company says it can design around does not count.",
    "confirm_sources": 2,
    "severity": "fatal",
    "breach_means": "..."
  }"""


def build_compile_prompt(pack: dict, research: dict, corpus: dict, horizon_months: int,
                         user_reason: Optional[str] = None,
                         offences: Optional[list[str]] = None,
                         deep_dive: Optional[dict] = None) -> str:
    asset_type = pack.get("asset_type") or "stock"
    ticker = pack.get("ticker")
    unavailable = _unavailable(pack)
    registry = facts.registry_for_prompt(asset_type, unavailable=unavailable)
    sentiment = (corpus.get("sentiment") or {})
    held = bool(((pack.get("position") or {}).get("held") or {}).get("value"))

    brief_block = research.get("brief") or (
        "NO RESEARCH BRIEF WAS AVAILABLE. The research pass failed. Work from the fact "
        "pack alone, set confidence to low, say explicitly in the body that no news "
        "research was available on this run, and never invent a news event."
    )
    reason_block = (
        f"\nTHE HOLDER'S STATED REASON FOR HOLDING, in their words: \"{user_reason}\"\n"
        "The thesis must be argued and invalidated on those terms specifically.\n"
        if user_reason else ""
    )
    retry_block = ""
    if offences:
        retry_block = (
            "\n=== YOUR PREVIOUS ATTEMPT WAS REJECTED ===\n"
            "Fix every one of these and return the whole object again:\n"
            + "\n".join(f"  - {o}" for o in offences) + "\n"
        )

    position_rule = (
        "8. THE POSITION IS THE POINT. The holder owns this already. The thesis must state, "
        "in its own words, what the position is (quantity, average cost, unrealized P&L, "
        "weight in the portfolio) and how that specific entry shapes the call. Use the "
        "actual numbers from the fact pack in entry_context. A thesis that would read "
        "identically for someone holding nothing is a failure and will be rejected."
        if held else
        "8. THE HOLDER DOES NOT OWN THIS YET. Say so in entry_context and write the call as "
        "an entry decision, naming the price or condition at which it becomes one."
    )

    def _peer_block(p: dict) -> str:
        """The comparables table, or an honest statement that there is none.

        Every multiple here was computed in code from quoted prices and
        published estimates. Only the choice of which companies compare is a
        judgement, and each carries the reason it was picked so the set can be
        argued with.
        """
        pv = p.get("peer_valuation") or {}
        if not pv or pv.get("reason"):
            return (f"No peer comparison is available ({pv.get('reason') or 'not attempted'}). "
                    "Value this on its own history and say that no peer anchor was available.")
        rows = [f"  subject {p.get('ticker')}: "
                f"EV/revenue this year {_round(pv['subject'].get('ev_to_revenue_cy'), 2)}x, "
                f"next year {_round(pv['subject'].get('ev_to_revenue_ny'), 2)}x"]
        for peer in pv.get("peers") or []:
            if peer.get("unavailable_reason"):
                rows.append(f"  {peer['ticker']}: not priced, {peer['unavailable_reason']}")
                continue
            rows.append(f"  {peer['ticker']}: this year "
                        f"{_round(peer.get('ev_to_revenue_cy'), 2)}x, next year "
                        f"{_round(peer.get('ev_to_revenue_ny'), 2)}x"
                        f"{'  (' + peer['why'] + ')' if peer.get('why') else ''}")
        rows.append(f"  peer median: this year {_round(pv.get('median_ev_to_revenue_cy'), 2)}x, "
                    f"next year {_round(pv.get('median_ev_to_revenue_ny'), 2)}x")
        if pv.get("verdict"):
            rows.append(f"  {pv['verdict']}")
        rows.append("  The peers were named by a model and every multiple was computed in code. "
                    "If a comparable looks wrong for this business, say so and weight it down.")
        return "\n".join(rows)

    sentiment_block = (
        f"Numeric news sentiment, relevance weighted, roughly -1 to 1: 7 day "
        f"{_round(sentiment.get('news_score_7d'))} over {sentiment.get('article_count_7d')} "
        f"articles, 30 day {_round(sentiment.get('news_score_30d'))} over "
        f"{sentiment.get('article_count_30d')} articles. This is a metric in the registry, "
        f"so a turn in the story can be a hard predicate."
        if sentiment.get("available")
        else f"Numeric news sentiment is not available ({sentiment.get('reason')}). "
             f"Do not build a predicate on sentiment metrics."
    )

    return f"""{_today_line()}

Compile one investment thesis for {ticker} ({asset_type}), horizon {horizon_months} months.
Reply with a single JSON object and nothing else.
{reason_block}{retry_block}
=== GROUND TRUTH, COMPUTED IN CODE ===
{fact_digest(pack)}

=== PEER VALUATION, MULTIPLES COMPUTED IN CODE ===
{_peer_block(pack)}

=== NEWS SENTIMENT ===
{sentiment_block}

=== {"THE NEWEST DEEP DIVE, THE PRIMARY EVIDENCE" if deep_dive else "THE NEWEST DEEP DIVE"} ===
{deepdive.render_deep_dive(deep_dive)}

=== {render_prior_thesis(pack)}
{render_history(pack)}
=== RESEARCH BRIEF, research_mode {research.get('research_mode')} ===
{brief_block}

=== METRICS YOU MAY USE, THIS LIST IS CLOSED ===
{registry}

=== WHAT TO RETURN ===
{{
  "headline":      "one sentence under 180 characters, the thesis itself, falsifiable and specific to this position",
  "body":          "markdown, 300 to 550 words. The argument: what has to be true, the mechanism, the numbers that support it, the bear case put fairly and answered or conceded, and what would change your mind.",
  "entry_context": "3 to 5 sentences on this holder's actual position and how it shapes the call. Cite their quantity, average cost, unrealized P&L and portfolio weight by number.",
  "stance":        "one of accumulate, hold, trim, exit, avoid",
  "conviction":    "integer 1 to 5, where 5 means you would size this up",
  "horizon_months": {horizon_months},
  "confidence":    "one of high, medium, low. low is correct when research or facts were thin.",
  "valuation":     {{
      "target_low":   "number or null, USD per share, your bear case",
      "target_mid":   "number or null, USD per share, the one you would actually use",
      "target_high":  "number or null, USD per share, your bull case",
      "method":       "how you got there, naming the multiple, the revenue year and the share count, with the arithmetic",
      "anchor":       "the exact signal names you used, such as est.revenue_ny and the peer median",
      "vs_consensus": "one sentence on where this sits against the analyst mean and WHY you differ or agree"
  }},
  "predicates":    [ 4 to 7 objects, at least 3 of them kind hard ]
}}

=== VALUATION RULES ===
V1. DERIVE THE TARGET, DO NOT COPY IT. The analyst mean is an input. If your
    target lands on it, say in vs_consensus what in the numbers convinced you the
    street has it right, because arriving at their figure without a reason is
    transcription and it is rejected in code.
V2. SHOW THE ARITHMETIC IN "method". A usable method reads like "peer median 4.58x
    on est.revenue_ny of 981.4M gives EV 4.49B, plus val.net_cash 1.46B is equity
    5.95B, over val.shares_outstanding 569.8M is 10.44 per share". Every number in
    it must come from the pack.
V3. THE YEAR IS PART OF THE ARGUMENT. A name can be dear on this year's revenue and
    the cheapest of its peers on next year's. If val.ev_to_revenue_cy and
    val.ev_to_revenue_ny disagree, that gap IS the thesis, so say which year you are
    valuing on and why.
V4. USE THE PUBLISHED RANGE FOR THE SPREAD. est.revenue_ny_low and
    est.revenue_ny_high are real analyst estimates, so a bear and bull case built on
    them is grounded. Do not invent a wider range than the evidence supports.
V5. RETURN NULLS IF YOU CANNOT GROUND IT. With no forward estimate and no peer
    median, a target would be a guess. Nulls plus a method that says why are a real
    answer; an invented number is not.

=== PREDICATE RULES, these are enforced in code and a breach of them is rejected ===
0. THIS IS AN INDEPENDENT VIEW. You have deliberately not been shown the holder's own
   thesis, their invalidation notes, or the claims and prose of any earlier version of
   this thesis, so that nothing anchors you. You have been shown only how earlier
   versions broke. Derive every condition from the fact pack and the research in
   front of you. Do not speculate about what the holder already believes or try to
   agree with it. Each condition must trace to a number in the pack or a dated item in
   the research, and breach_means must say which. A condition that repeats one that
   already broke must say in breach_means why it should hold this time.
A. Every hard predicate MUST use a metric name copied exactly from the registry above.
   Inventing a metric name, or using one marked UNAVAILABLE TODAY, is a hard failure.
B. `op` is one of {", ".join(COMPARISON_OPS)}. The predicate fires when the comparison is
   TRUE, so write the condition that means the thesis is BREAKING, not the condition that
   means it is fine. "Margin holds above 60%" is metric fund.gross_margin, op lt,
   threshold 60.
C. Every hard predicate MUST carry "persistence": {{"consecutive_checks": N}} with N
   between 2 and 5. Checks are DAILY, so N is a number of days. Do not set min_hours.
D. A pct_change_lt or pct_change_gt predicate MUST also carry "baseline", the numeric
   value the change is measured from. Take it from the live metric readings above.
E. "severity" is exactly one of fatal, structural, watch. fatal means the thesis is dead
   and the position gets stamped invalidated automatically, so reserve it for premises
   that cannot survive. Give at least one fatal and at least one watch.
F. Set the threshold with real room. Look at the live reading and ask what distance from
   here means the premise failed rather than the market wobbled. A predicate that is
   already true today is a broken predicate, and the build refuses it.
   The claim says what the metric measures, in its unit, at the threshold: a revenue
   claim on chain.tvl, or "$1B" on a ratio metric, is refused.
G. "breach_means" is two sentences: why this specific number carries the thesis, and what
   its breach proves about the premise rather than about the price.
H. Include at most 2 soft predicates, for the risks no number can see. Each needs
   search_queries, judge_rubric and confirm_sources.

{_predicate_schema_block(unavailable)}

{REPORT_RULES}
{position_rule}
"""


# ---------------------------------------------------------------------------
# Themes: the same two passes and freeze, on a market
# narrative instead of a holding. The claim is the headline, the drivers and
# the coins that express it are the body, invalidation is in theme.* metrics.
# ---------------------------------------------------------------------------

def _ctx_key(pack: dict) -> str:
    """What build_ctx resolves: a theme by its subject id (its label is its
    name, which a coin could share), anything else by its ticker."""
    if pack.get("asset_type") == "theme" and pack.get("subject_id"):
        return pack["subject_id"]
    return pack.get("ticker") or ""


def _market_value(pack: dict, key: str) -> Any:
    cell = (pack.get("market") or {}).get(key)
    return cell.get("value") if isinstance(cell, dict) else cell


def _theme_name(pack: dict) -> str:
    return _market_value(pack, "theme_name") or pack.get("ticker") or "the theme"


def _stock_theme(pack: dict) -> bool:
    """A stock theme (market stocks, measured against SPY)."""
    return pack.get("asset_type") == "theme" and (pack.get("theme_market") or _market_value(pack, "theme_market")) == "stocks"


def _theme_queries(pack: dict) -> list[str]:
    name = _theme_name(pack)
    terms = [t for t in (_market_value(pack, "search_terms") or []) if t]
    coins = [m.get("name") or m.get("symbol") for m in (_market_value(pack, "members") or [])
             if m.get("role") in ("leader", "catch_up")][:3]
    word = "stocks" if _stock_theme(pack) else "crypto"
    out = [f"{name} {word}"] + terms[:3] + [f"{c} {'stock' if word == 'stocks' else 'crypto'}" for c in coins if c]
    seen, uniq = set(), []
    for q in out:
        if q.lower() not in seen:
            seen.add(q.lower())
            uniq.append(q)
    return uniq[:7]


def _theme_corpus(pack: dict) -> dict:
    from ..facts.corpus import build_theme_corpus
    return build_theme_corpus(_theme_name(pack), _theme_queries(pack))


def build_theme_research_prompt(pack: dict, corpus: dict, grounding_text: str = "",
                                user_reason: Optional[str] = None, horizon_months: int = 3) -> str:
    name = _theme_name(pack)
    reason_block = (f"\nTHE OPERATOR'S STATED REASON: {user_reason}\nWeigh the evidence against that reason.\n"
                    if user_reason else "")
    grounding_block = (f"\nLIVE SEARCH NOTES (Google grounded, treat as one more source, not as truth):\n"
                       f"{grounding_text}\n" if grounding_text else "")
    if _stock_theme(pack):
        return f"""{_today_line()}

You are reading a news corpus about the US stock market theme "{name}", assembled in code
from Google News for the theme's search terms and its leading companies. The theme was found
by measuring a sector or thematic ETF and its holdings against SPY; those numbers were computed
in code and are in the fact digest below. Someone is deciding whether to treat this as a real
narrative for the next {horizon_months} months. This is a research note, not advice.
{reason_block}
Write a brief of UNDER {RESEARCH_WORD_CAP} words with these six short sections and nothing else:

1. THE CLAIM. What the market is trading on, in one paragraph: why these companies move together
   against SPY.
2. DRIVERS. Dated and sourced: earnings and guidance, orders and capex, prices of what they sell,
   policy and regulation, deals. Material only.
3. WHO EXPRESSES IT. Which company leads, which lag, and which suppliers the theme runs through.
   Say where the evidence for a company's link to the theme is thin.
4. THE BEAR CASE. A crowded trade, valuation, a guidance cut, a policy turn, rates. Full strength.
5. SCHEDULED EVENTS in the next {horizon_months} months with dates where the corpus gives them
   (earnings dates, policy decisions, contract awards).
6. FALSIFIERS. 5 to 8 observable things that would mean the theme has ended: the basket and the
   ETF giving back against SPY, breadth collapsing to the leader alone, volume and attention
   fading, the leader breaking down, and the events no number sees (a guidance cut, a policy reversal).

RULES
- Evidence or it did not happen. Every claim ties to a dated article in the corpus below.
- Do not invent a story, a date, a number or a source.
- No recommendation, no buy or sell wording and no price target.
- Never use an em dash or an en dash anywhere. Use a comma or a period.
{grounding_block}
=== FACT DIGEST ===
{fact_digest(pack)}

=== CORPUS ===
{corpus_digest(corpus)}
"""
    return f"""{_today_line()}

You are reading a news corpus about the crypto market theme "{name}", assembled in code
from Google News for the theme's search terms and its leading coins. The numbers that
started this theme were computed in code and are in the fact digest below. Someone is
deciding whether to treat this as a real narrative for the next {horizon_months} months.
{reason_block}
Write a brief of UNDER {RESEARCH_WORD_CAP} words with these six short sections and nothing else:

1. THE CLAIM. What the market is trading on, in one paragraph: why these coins move together.
2. DRIVERS. Dated and sourced: usage, flows, listings, regulation, products. Material only.
3. WHO EXPRESSES IT. Which coin leads, which lag, and which venues, rails or infrastructure
   the theme flows through. Say where the evidence for a coin's link to the theme is thin.
4. THE BEAR CASE. A crowded trade, a single holder, a delisting, a regulatory turn. Full strength.
5. SCHEDULED EVENTS in the next {horizon_months} months with dates where the corpus gives them.
6. FALSIFIERS. 5 to 8 observable things that would mean the theme has ended: the basket giving
   back against BTC, breadth collapsing to the leader alone, volume and attention fading, the
   leader breaking down, and the events no number sees (an exchange delisting, a ban).

RULES
- Evidence or it did not happen. Every claim ties to a dated article in the corpus below.
- Do not invent a story, a date, a number or a source.
- No recommendation and no price target.
- Never use an em dash or an en dash anywhere. Use a comma or a period.
{grounding_block}
=== FACT DIGEST ===
{fact_digest(pack)}

=== CORPUS ===
{corpus_digest(corpus)}
"""


def _stock_theme_predicate_examples() -> str:
    return """A hard predicate on the basket:
  {
    "id": "basket_gives_back",
    "kind": "hard",
    "claim": "The basket keeps pace with SPY over 30 days",
    "metric": "theme.basket_rel_spy_30d",
    "params": {},
    "op": "lt",
    "threshold": -8,
    "unit": "percent",
    "persistence": { "consecutive_checks": 5 },
    "severity": "structural",
    "breach_means": "The theme is a claim that these companies re-rate against the market together. A basket 8 percent behind SPY for a week means the re-rating has reversed, not that one day was weak."
  }

A hard predicate on the yardstick ETF:
  {
    "id": "etf_lags",
    "kind": "hard",
    "claim": "The theme's ETF stays ahead of SPY over 30 days",
    "metric": "theme.etf_rel_spy_30d",
    "params": {},
    "op": "lt",
    "threshold": -5,
    "persistence": { "consecutive_checks": 5 },
    "severity": "structural",
    "breach_means": "..."
  }

A hard predicate on one company (params name its ticker):
  {
    "id": "leader_breaks",
    "kind": "hard",
    "claim": "The leader holds within 25 percent of its high since adoption",
    "metric": "theme.leader_drawdown_pct",
    "params": {"ticker": "<ticker of the leader>"},
    "op": "gt",
    "threshold": 25,
    "persistence": { "consecutive_checks": 3 },
    "severity": "watch",
    "breach_means": "..."
  }

A soft predicate, for what no number sees (judged weekly):
  {
    "id": "no_guidance_cut",
    "kind": "soft",
    "claim": "The theme's leading companies do not cut their guidance",
    "search_queries": ["<leader> guidance cut", "<leader> lowers outlook"],
    "judge_rubric": "Counts only with a dated company announcement or 8-K lowering revenue or earnings guidance, confirmed by the company or by 2 independent outlets. An analyst downgrade or a rumour does not count.",
    "confirm_sources": 2,
    "severity": "structural",
    "breach_means": "..."
  }"""


def _theme_predicate_examples() -> str:
    return """A hard predicate on the basket:
  {
    "id": "basket_gives_back",
    "kind": "hard",
    "claim": "The basket keeps pace with BTC over 30 days",
    "metric": "theme.basket_rel_btc_30d",
    "params": {},
    "op": "lt",
    "threshold": -15,
    "unit": "percent",
    "persistence": { "consecutive_checks": 5 },
    "severity": "structural",
    "breach_means": "The theme is a claim that these coins re-rate against BTC together. A basket 15 percent behind BTC for a week means the re-rating has reversed, not that one day was weak."
  }

A hard predicate on one coin (params name it):
  {
    "id": "leader_breaks",
    "kind": "hard",
    "claim": "The leader holds within 40 percent of its high since adoption",
    "metric": "theme.leader_drawdown_pct",
    "params": {"coin": "<coingecko id of the leader>"},
    "op": "gt",
    "threshold": 40,
    "persistence": { "consecutive_checks": 3 },
    "severity": "watch",
    "breach_means": "..."
  }

A soft predicate, for what no number sees (judged weekly):
  {
    "id": "no_major_delisting",
    "kind": "soft",
    "claim": "No top 5 exchange delists the theme's leading coins in a major market",
    "search_queries": ["<leader> delisting exchange", "<leader> delisted Binance OR Coinbase OR OKX"],
    "judge_rubric": "Counts only with a dated delisting announcement by a top 5 spot exchange for a major market, confirmed by the exchange or by 2 independent outlets. A rumour, a review or a single small market does not count.",
    "confirm_sources": 2,
    "severity": "fatal",
    "breach_means": "..."
  }"""


def build_theme_compile_prompt(pack: dict, research: dict, corpus: dict, horizon_months: int,
                               user_reason: Optional[str] = None,
                               offences: Optional[list[str]] = None) -> str:
    name = _theme_name(pack)
    stocks = _stock_theme(pack)
    registry = facts.registry_for_prompt("theme", "stocks" if stocks else "crypto", unavailable=_unavailable(pack))
    brief_block = research.get("brief") or (
        "NO RESEARCH BRIEF WAS AVAILABLE. Work from the fact digest alone, set confidence to low, "
        "say in the body that no news research was available, and never invent a news event.")
    reason_block = (f"\nTHE OPERATOR'S STATED REASON, in their words: \"{user_reason}\"\n" if user_reason else "")
    retry_block = ""
    if offences:
        retry_block = ("\n=== YOUR PREVIOUS ATTEMPT WAS REJECTED ===\nFix every one of these and return the whole object again:\n"
                       + "\n".join(f"  - {o}" for o in offences) + "\n")
    kind_words = "US stock market theme" if stocks else "crypto market theme"
    bench, unit, one = ("SPY", "companies", "company") if stocks else ("BTC", "coins", "coin")
    etf_rule = ("\n   Include the theme's ETF against SPY (theme.etf_rel_spy_30d) when the digest has a reading for it."
                if stocks else "")
    soft_words = "a guidance cut, a policy reversal" if stocks else "a delisting, a ban"
    coded = _theme_draft_conditions(pack)
    coded_block = ""
    if coded:
        rows = "\n".join(f"  {c.get('metric')} {c.get('op')} {c.get('threshold')} ({c.get('severity')}, "
                         f"{(c.get('persistence') or {}).get('consecutive_checks')} checks): {c.get('claim')}" for c in coded)
        coded_block = ("\n=== CONDITIONS SET IN CODE FROM THE TREND RADAR ===\nInclude each of these as a hard predicate with "
                       "exactly this metric, op, threshold, severity and persistence; write its breach_means. They were set "
                       "with room against today's readings and within reach of their last 90 days.\n" + rows + "\n")
    advice_rule = ("\nI. This is a research note on public companies: no buy or sell wording in the headline, body "
                   "or entry_context. Stance words are the schema's only.") if stocks else ""
    return f"""{_today_line()}

Compile one thesis for the {kind_words} "{name}", horizon {horizon_months} months, benchmark {bench}.
Reply with a single JSON object and nothing else.
{reason_block}{retry_block}
=== GROUND TRUTH, COMPUTED IN CODE ===
{fact_digest(pack)}

=== RESEARCH BRIEF, research_mode {research.get('research_mode')} ===
{brief_block}

=== METRICS YOU MAY USE, THIS LIST IS CLOSED ===
{registry}
{coded_block}
=== WHAT TO RETURN ===
{{
  "headline":      "the claim, one sentence under 180 characters: what is re-rating against {bench} and why",
  "body":          "markdown, 300 to 550 words: the drivers with dates, the mechanism, which {unit} express it (leader, catch-up, picks and shovels) and why each, the bear case put fairly, and what would change your mind",
  "entry_context": "3 to 5 sentences on how to express the theme: which {one} leads, which lag and could catch up, which need a deep dive before anyone acts",
  "stance":        "one of accumulate, hold, avoid",
  "conviction":    "integer 1 to 5",
  "horizon_months": {horizon_months},
  "confidence":    "one of high, medium, low. low is correct when research or history was thin.",
  "predicates":    [ 4 to 7 objects, at least 3 of them kind hard on theme.* metrics ]
}}

=== PREDICATE RULES, these are enforced in code and a breach of them is rejected ===
A. Every hard predicate MUST use a metric name copied exactly from the registry above.
B. `op` is one of {", ".join(COMPARISON_OPS)}. The predicate fires when the comparison is
   TRUE, so write the condition that means the theme is ENDING.
C. Every hard predicate MUST carry "persistence": {{"consecutive_checks": N}} with N between
   2 and 7. Checks are daily.
D. "severity" is exactly one of fatal, structural, watch. Give at least one fatal and one
   watch. Two structural breaches invalidate the theme; one structural trip weakens it.
E. Set thresholds with real room against today's readings: a predicate already true today
   is broken, and the build refuses it. The claim says what the metric measures, in its
   unit, at the threshold.
F. Cover the basket against {bench}, breadth (only the leader still moving), the leader's own
   drawdown, and attention (volume or news velocity) where those readings exist.{etf_rule}
G. At most 2 soft predicates, for the events no number sees ({soft_words}). Each needs
   search_queries, judge_rubric and confirm_sources. They are judged once a week.
H. "breach_means" is two sentences: why this number carries the theme, and what its breach
   proves about the narrative rather than about one day's price.{advice_rule}

{_stock_theme_predicate_examples() if stocks else _theme_predicate_examples()}

{REPORT_RULES}
"""


def compile_thesis(pack: dict, research: dict, corpus: dict, horizon_months: int = 12,
                   user_reason: Optional[str] = None, offences: Optional[list[str]] = None,
                   temperature: float = 0.0, deep_dive: Optional[dict] = None) -> tuple[Optional[dict], Optional[str], Optional[dict]]:
    """One compile attempt. Returns (object, error, usage). Never raises."""
    if pack.get("asset_type") == "theme":
        prompt = build_theme_compile_prompt(pack, research, corpus, horizon_months, user_reason, offences)
    else:
        prompt = build_compile_prompt(pack, research, corpus, horizon_months, user_reason, offences, deep_dive)
    try:
        text, usage = _chat(COMPILE_SYSTEM, prompt, temperature=temperature, json_mode=True,
                            max_tokens=32000)
    except Exception as exc:
        return None, f"the compile call failed: {type(exc).__name__}: {exc}", None
    obj, error = _parse_json_object(text)
    if obj is None:
        return None, error, usage
    return dedash(obj), None, usage


# ---------------------------------------------------------------------------
# Stage 3: the freeze. Code only, no model, no writes.
# ---------------------------------------------------------------------------

def _position_tokens(pack: dict) -> list[tuple[str, list[str]]]:
    """Number forms that prove a text is talking about this actual position."""
    pos = pack.get("position") or {}
    out: list[tuple[str, list[str]]] = []
    for field in ("quantity", "avg_cost", "unrealized_pnl", "unrealized_pnl_pct",
                  "market_value", "invested", "weight_in_portfolio_pct"):
        value = _num((pos.get(field) or {}).get("value"))
        if value is None:
            continue
        v = abs(value)
        # Rounded and truncated forms both count: a model quoting an average
        # cost of 188.5852 has cited it just as surely as one quoting 188.59.
        whole = f"{int(v)}"
        forms = {f"{v:.0f}", f"{v:.1f}", f"{v:.2f}", f"{v:.4f}"[:len(whole) + 3],
                 f"{v:.4f}"[:len(whole) + 2]}
        if v >= 1000:
            forms.add(f"{v:,.0f}".replace(",", ""))
            forms.add(f"{v / 1000:.1f}k")
        out.append((field, sorted(forms)))
    return out


def _clean_valuation(raw, pack: dict, offences: list, warnings: list, checks: list):
    """The derived target, with the transcription check the book review taught us.

    A target equal to the analyst mean is the failure mode this whole layer
    exists to prevent: the first ONDS thesis headline promised $19.81, which was
    consensus.target_mean to the cent, dressed up as a conclusion. Agreement is
    allowed, but it has to be argued in vs_consensus rather than arrived at
    silently.
    """
    if not isinstance(raw, dict):
        # Only equities get forward estimates and peers, so only equities are
        # expected to price. Elsewhere the absence is not a fault.
        if (pack.get("asset_type") or "").lower() == "stock":
            warnings.append("no valuation block was returned, so the thesis carries no target")
        return None

    out = {k: _round(_num(raw.get(k)), 4) for k in ("target_low", "target_mid", "target_high")}
    for key in ("method", "anchor", "vs_consensus"):
        out[key] = dedash(str(raw.get(key) or "").strip()) or None

    bounds = sorted(v for v in (out["target_low"], out["target_mid"], out["target_high"])
                    if v is not None)
    if len(bounds) == 3:
        out["target_low"], out["target_mid"], out["target_high"] = bounds

    if out["target_mid"] is None:
        if not out["method"]:
            warnings.append("no target and no explanation of why one could not be formed")
        return out

    if not out["method"]:
        offences.append("a target was given with no method, so nobody can reproduce it")

    # The live price lives in the metric registry as price.spot, not in the
    # market block, which only carries the 52 week and analyst target prices.
    metrics = pack.get("metrics") or {}
    spot = _num((metrics.get("price.spot") or {}).get("value"))
    if spot and out["target_mid"] is not None:
        out["spot"] = _round(spot, 4)
        out["upside_pct"] = _round((out["target_mid"] / spot - 1.0) * 100.0, 1)

    mean = _num((metrics.get("consensus.target_mean") or {}).get("value"))
    if mean and out["target_mid"] is not None:
        # Within a tenth of a percent is the same number, not a coincidence.
        echoed = abs(out["target_mid"] - mean) <= abs(mean) * 0.001
        out["equals_consensus"] = echoed
        if echoed and not out["vs_consensus"]:
            offences.append(
                f"the target {out['target_mid']} is the analyst mean {mean} to the cent with no "
                "reason given for agreeing. Either derive your own number or say in vs_consensus "
                "what convinced you the street has it right")
        elif echoed:
            checks.append({"check": "target equals consensus but the agreement is argued",
                           "detail": out["vs_consensus"][:160]})
        else:
            checks.append({"check": "target departs from the analyst mean",
                           "target_mid": out["target_mid"], "analyst_mean": mean})
    return out


def _references_position(text: str, pack: dict) -> list[str]:
    """Which position numbers a piece of text actually cites."""
    if not text:
        return []
    haystack = text.replace(",", "").lower()
    hits = []
    for field, forms in _position_tokens(pack):
        if any(form in haystack for form in forms):
            hits.append(field)
    return hits


def _clean_predicate(raw: dict, index: int, pack: dict) -> dict:
    """Normalise one predicate into the shape the store and monitor expect."""
    spec = dict(raw)
    spec["id"] = _slug(str(spec.get("id") or spec.get("predicate_id") or
                          spec.get("claim") or f"predicate_{index + 1}"),
                       f"predicate_{index + 1}")
    spec.pop("predicate_id", None)
    spec["kind"] = (spec.get("kind") or "hard").strip().lower()
    spec["severity"] = (spec.get("severity") or "").strip().lower()
    spec["claim"] = (spec.get("claim") or "").strip()

    if spec["kind"] == "hard":
        spec["metric"] = (spec.get("metric") or "").strip()
        spec["op"] = (spec.get("op") or "").strip().lower()
        params = spec.get("params")
        spec["params"] = params if isinstance(params, dict) else {}
        entry = facts.METRIC_REGISTRY.get(spec["metric"])
        if entry and not spec.get("unit"):
            spec["unit"] = entry["unit"]
        if entry and not spec.get("evidence_source"):
            spec["evidence_source"] = entry["source"]

        persistence = spec.get("persistence")
        persistence = dict(persistence) if isinstance(persistence, dict) else {}
        checks = persistence.get("consecutive_checks")
        try:
            checks = int(checks)
        except (TypeError, ValueError):
            checks = None
        if checks is not None:
            persistence["consecutive_checks"] = max(1, min(10, checks))
        # Checks are daily now, so N consecutive checks already span N days on
        # their own. The design doc's `consecutive_checks: 3, min_hours: 72`
        # example is internally inconsistent for that reason, so min_hours is
        # dropped unless the model asked for a genuinely longer window than the
        # count already guarantees.
        min_hours = _num(persistence.get("min_hours"))
        if min_hours is None or min_hours <= 24 * max(1, checks or 1):
            persistence.pop("min_hours", None)
        spec["persistence"] = persistence
    else:
        queries = spec.get("search_queries")
        spec["search_queries"] = [str(q) for q in queries] if isinstance(queries, list) else []
        try:
            spec["confirm_sources"] = max(1, int(spec.get("confirm_sources") or 2))
        except (TypeError, ValueError):
            spec["confirm_sources"] = 2
    return spec


def validate_thesis(obj: dict, pack: dict, ctx: Optional[dict] = None,
                    evaluate: bool = True) -> dict:
    """The freeze. Returns {ok, thesis, predicates, offences, warnings, checks}.

    An offence is fatal: it triggers the single retry, and if it survives that,
    nothing is persisted. A warning is recorded on the thesis and moves on.
    Nothing here calls a model and nothing here writes.
    """
    offences: list[str] = []
    warnings: list[str] = []
    checks: list[dict] = []

    if not isinstance(obj, dict):
        return {"ok": False, "thesis": None, "predicates": [],
                "offences": ["the compile pass did not return a JSON object"],
                "warnings": [], "checks": []}

    asset_type = (pack.get("asset_type") or "").lower()
    ticker = pack.get("ticker") or ""
    legal_metrics = set(facts.metrics_for_asset(asset_type, pack.get("theme_market") if asset_type == "theme" else None))
    unavailable = {name for name, r in (pack.get("metrics") or {}).items() if not r.get("ok")}

    thesis: dict = {}
    for field in ("headline", "body", "entry_context"):
        value = obj.get(field)
        thesis[field] = dedash(value.strip()) if isinstance(value, str) else ""

    if not thesis["headline"]:
        offences.append("headline is empty, it must be one falsifiable sentence")
    elif len(thesis["headline"]) > 400:
        offences.append(f"headline is {len(thesis['headline'])} characters, "
                        "it must be one sentence under 180")
    body_words = _word_count(thesis["body"])
    if body_words < 120:
        offences.append(f"body is {body_words} words, it must argue the thesis in 300 to 550")

    stance = str(obj.get("stance") or "").strip().lower()
    if stance not in VALID_STANCE:
        offences.append(f"stance {obj.get('stance')!r} is not one of {', '.join(VALID_STANCE)}")
    thesis["stance"] = stance if stance in VALID_STANCE else "hold"

    confidence = str(obj.get("confidence") or "").strip().lower()
    if confidence not in VALID_CONFIDENCE:
        warnings.append(f"confidence {obj.get('confidence')!r} was not one of "
                        f"{', '.join(VALID_CONFIDENCE)}, recorded as medium")
        confidence = "medium"
    thesis["confidence"] = confidence

    conviction = _num(obj.get("conviction"))
    if conviction is None or not 1 <= conviction <= 5:
        warnings.append(f"conviction {obj.get('conviction')!r} was outside 1 to 5, dropped")
        thesis["conviction"] = None
    else:
        thesis["conviction"] = int(round(conviction))

    horizon = _num(obj.get("horizon_months"))
    thesis["horizon_months"] = int(horizon) if horizon and horizon > 0 else None
    if asset_type == "theme" and thesis["horizon_months"] and not 1 <= thesis["horizon_months"] <= 6:
        warnings.append(f"horizon {thesis['horizon_months']} months is outside a theme's 1 to 6, set to 3")
        thesis["horizon_months"] = 3

    # Section 4: the position is context, not decoration.
    held = bool(((pack.get("position") or {}).get("held") or {}).get("value"))
    if held:
        cited = _references_position(thesis["entry_context"], pack)
        if not thesis["entry_context"]:
            offences.append("entry_context is empty, and the holder owns this position, "
                            "so the thesis must state what the position is")
        elif not cited:
            wanted = ", ".join(f"{f} = {_round(( (pack.get('position') or {}).get(f) or {}).get('value'))}"
                               for f, _ in _position_tokens(pack)[:4])
            offences.append(
                "entry_context cites none of the holder's actual position numbers, so this "
                "thesis would read identically for someone holding nothing. Quote the real "
                f"figures: {wanted}")
        else:
            checks.append({"check": "entry_context cites the real position",
                           "fields_cited": cited})

    lowered = (thesis["headline"] + " " + thesis["body"] + " " + thesis["entry_context"]).lower()
    hit_phrases = [p for p in BANNED_PHRASES if p in lowered]
    if hit_phrases:
        warnings.append("banned phrases present: " + ", ".join(hit_phrases))

    thesis["valuation"] = _clean_valuation(obj.get("valuation"), pack, offences, warnings, checks)

    # Predicates, the contract.
    raw_predicates = obj.get("predicates")
    if not isinstance(raw_predicates, list) or not raw_predicates:
        return {"ok": False, "thesis": thesis, "predicates": [],
                "offences": offences + ["predicates is missing or empty, the thesis has no "
                                        "falsification conditions and cannot be stored"],
                "warnings": warnings, "checks": checks}

    if len(raw_predicates) < MIN_PREDICATES:
        offences.append(f"only {len(raw_predicates)} predicates, at least {MIN_PREDICATES} "
                        "are needed for a thesis to be falsifiable")
    if len(raw_predicates) > MAX_PREDICATES:
        offences.append(f"{len(raw_predicates)} predicates is too many, keep it to "
                        f"{MAX_PREDICATES} or fewer that each carry weight")

    ctx = ctx or facts.build_ctx(pack.get("portfolio_id"), _ctx_key(pack), asset_type)
    cleaned: list[dict] = []
    seen_ids: set[str] = set()
    hard_count = 0

    for i, raw in enumerate(raw_predicates):
        if not isinstance(raw, dict):
            offences.append(f"predicate {i + 1} is not an object")
            continue
        spec = _clean_predicate(raw, i, pack)
        pid = spec["id"]
        if pid in seen_ids:
            spec["id"] = pid = f"{pid}_{i + 1}"
        seen_ids.add(pid)

        if spec["kind"] not in VALID_KIND:
            offences.append(f"predicate {pid}: kind {spec['kind']!r} is not hard or soft")
            continue
        if spec["severity"] not in VALID_SEVERITY:
            offences.append(f"predicate {pid}: severity {spec['severity']!r} is not one of "
                            f"{', '.join(VALID_SEVERITY)}")
        if not spec["claim"]:
            offences.append(f"predicate {pid}: claim is empty, it must say in words what "
                            "has to stay true")
        if not (spec.get("breach_means") or "").strip():
            offences.append(f"predicate {pid}: breach_means is empty, it must say what the "
                            "breach proves about the premise")

        if spec["kind"] == "soft":
            if asset_type == "theme":
                # A theme's soft conditions are judged once a week (Mondays),
                # not daily: each costs grounded searches.
                spec["cadence"] = "weekly"
            if not spec["search_queries"]:
                offences.append(f"predicate {pid}: a soft predicate needs search_queries")
            if not (spec.get("judge_rubric") or "").strip():
                offences.append(f"predicate {pid}: a soft predicate needs a judge_rubric, "
                                "written now, so the bar cannot be redefined later")
            cleaned.append(spec)
            checks.append({"predicate": pid, "kind": "soft", "severity": spec["severity"],
                           "evaluable": "deferred to the soft judge"})
            continue

        hard_count += 1
        metric = spec["metric"]
        if not metric:
            offences.append(f"predicate {pid}: a hard predicate must name a metric from the "
                            "registry")
        elif metric not in facts.METRIC_REGISTRY:
            offences.append(f"predicate {pid}: metric {metric!r} is not in the registry. "
                            "Only the metric names listed in the prompt may be used.")
        elif facts.retired_reason(metric):
            offences.append(f"predicate {pid}: metric {metric!r} is retired ({facts.retired_reason(metric)}), "
                            "so the monitor could never read it. Choose a metric that has a live reading.")
        elif metric not in legal_metrics:
            offences.append(f"predicate {pid}: metric {metric!r} does not apply to a "
                            f"{asset_type} position. Choose one legal for this asset type.")
        elif metric in unavailable:
            offences.append(f"predicate {pid}: metric {metric!r} was marked UNAVAILABLE TODAY "
                            "in the fact pack, so the monitor could never evaluate it. "
                            "Choose a metric that has a live reading.")
        elif facts.source_unavailable(metric, asset_type, pack.get("theme_market") if asset_type == "theme" else None):
            # No data source for this kind of asset in this deployment: the
            # monitor could never read it, whatever today's pack says.
            why = facts.source_unavailable(metric, asset_type, pack.get("theme_market") if asset_type == "theme" else None)
            offences.append(f"predicate {pid}: metric {metric!r} has no data source for a {asset_type or 'this'} "
                            f"asset here ({why}), so it could not be evaluated today or on any later check. "
                            "Choose a metric that has a live reading.")

        if spec["op"] not in COMPARISON_OPS:
            offences.append(f"predicate {pid}: op {spec['op']!r} is not one of "
                            f"{', '.join(COMPARISON_OPS)}")
        if _num(spec.get("threshold")) is None:
            offences.append(f"predicate {pid}: threshold {spec.get('threshold')!r} is not a "
                            "number")

        if not spec["persistence"].get("consecutive_checks"):
            offences.append(f"predicate {pid}: a hard predicate must carry "
                            "persistence.consecutive_checks, an integer count of daily "
                            "checks, otherwise one noisy day would break the thesis")

        if spec["op"] in PCT_CHANGE_OPS:
            baseline = spec.get("baseline")
            if baseline is None:
                baseline = spec["params"].get("baseline")
            if _num(baseline) is None:
                offences.append(f"predicate {pid}: op {spec['op']} measures change from a "
                                "baseline and none was given. Add a numeric \"baseline\" "
                                "field taken from the live metric readings.")
            elif _num(baseline) == 0:
                offences.append(f"predicate {pid}: baseline is zero, a percent change from "
                                "zero is undefined")
            else:
                spec["baseline"] = _num(baseline)

        # Section 13: a predicate that cannot be evaluated is rejected before
        # the thesis is saved, not discovered by the monitor months later.
        record = {"predicate": pid, "kind": "hard", "metric": metric, "op": spec["op"],
                  "threshold": spec.get("threshold"), "severity": spec["severity"]}
        if evaluate and metric in facts.METRIC_REGISTRY:
            reading = facts.evaluate_metric(metric, ticker, spec["params"], ctx)
            record["value_at_freeze"] = reading.get("value")
            record["evaluable"] = bool(reading.get("ok"))
            if not reading.get("ok"):
                record["error"] = reading.get("error")
                offences.append(f"predicate {pid}: metric {metric} could not be evaluated "
                                f"today ({reading.get('error')}), so the monitor could never "
                                "check it")
            else:
                spec["value_at_freeze"] = reading.get("value")
                already = _already_tripping(spec, reading.get("value"))
                record["already_tripping"] = already
                if already and _breaks_at_freeze(spec, reading.get("value")):
                    # A condition that breaks on its first check could never
                    # have been a fair test (PUMP, 16 Oct 2026: a $400M floor
                    # measured at $349.7M the day it was written broke the
                    # trade two checks later). The build retries without it.
                    unit = _figures.metric_unit(metric, spec.get("unit") or "")
                    offences.append(
                        f"predicate {pid} already breaks its own rule today: {_figures.metric_label(metric)} "
                        f"({metric}) reads {_figures.value(float(reading.get('value')), unit)} and the rule "
                        f"{_figures.op_words(spec['op'])} {spec.get('threshold')}, so it would fail on its first "
                        "check. Set a threshold the asset meets today, or drop the condition.")
        # A theme's claim comes from its metric's one template, so it always
        # says what the metric measures at the threshold, and a condition
        # that can hardly fail is refused (worker.themes.conditions; the
        # trend radar, 20 Oct 2026).
        if asset_type == "theme" and metric:
            from ..themes import conditions as _tc
            claim = _tc.template_claim(metric, spec.get("op") or "", spec.get("threshold"), spec.get("unit") or "")
            if claim and claim != spec.get("claim"):
                warnings.append(f"predicate {pid}: claim set from the template for {metric}: {claim}")
                spec["claim"] = claim
            loose = _theme_loose(pack, spec)
            if loose:
                record["loose"] = loose
                offences.append(f"predicate {pid} can hardly fail: {loose[:1].lower() + loose[1:]}. Set a threshold within "
                                "reach of its last 90 days of readings, with room against today's.")
        # The claim must say what the metric measures, in its unit and at
        # its threshold (worker.thesis.figures; the same check the core
        # runs on locked conditions).
        mismatch = _figures.claim_mismatch(spec.get("claim") or "", spec)
        if mismatch:
            record["claim_mismatch"] = mismatch
            offences.append(f"predicate {pid}: {mismatch}. Write the claim about what the metric measures, "
                            "with the threshold it uses, or choose the metric the claim names.")
        checks.append(record)
        cleaned.append(spec)

    if hard_count < 2:
        offences.append(f"only {hard_count} hard predicates. At least 2 conditions must be "
                        "checkable in code, otherwise nothing can be monitored automatically.")
    if cleaned and not any(p["severity"] == "fatal" for p in cleaned):
        warnings.append("no predicate is marked fatal, so nothing can invalidate this thesis "
                        "automatically")

    thesis["predicates"] = cleaned
    return {"ok": not offences, "thesis": thesis, "predicates": cleaned,
            "offences": offences, "warnings": warnings, "checks": checks}


_LOOSE_HISTORY: dict = {}


def _theme_loose(pack: dict, spec: dict) -> str:
    """Why a theme's hard condition can hardly fail, or "": the bounds of
    its figure, or a threshold more than 3 standard deviations from its last
    90 days (worker.thesis.figures.loose_reason). A history that cannot be
    read leaves the distance check out, never the bounds."""
    hist = None
    sid = pack.get("subject_id")
    key = (sid, spec.get("metric"))
    if sid:
        if key in _LOOSE_HISTORY:
            hist = _LOOSE_HISTORY[key]
        else:
            try:
                from ..facts import book as _bk
                from ..themes import conditions as _tc, metrics as _tmx
                conn = _bk.current().conn
                theme = _tmx.theme_by_subject(conn, sid)
                hist = _tc.history(conn, theme, spec.get("metric") or "") if theme else None
            except Exception:
                hist = None
            if len(_LOOSE_HISTORY) > 64:
                _LOOSE_HISTORY.clear()
            _LOOSE_HISTORY[key] = hist
    return _figures.loose_reason(spec, hist)


def _theme_draft_conditions(pack: dict) -> list[dict]:
    """The conditions a radar theme's draft set in code, if any."""
    sid = pack.get("subject_id")
    if not sid:
        return []
    try:
        from ..facts import book as _bk
        from ..themes import metrics as _tmx
        theme = _tmx.theme_by_subject(_bk.current().conn, sid)
    except Exception:
        return []
    draft = (theme or {}).get("draft") or {}
    if isinstance(draft, str):
        try:
            draft = json.loads(draft)
        except ValueError:
            draft = {}
    return [c for c in (draft.get("conditions") or []) if isinstance(c, dict)]


def _breaks_at_freeze(spec: dict, value: Any) -> bool:
    """Already tripping by more than rounding: a change rule whose baseline
    is today's reading written to four places reads a change of a few
    millionths of a percent, which is no breach (NEAR, 18 Oct 2026)."""
    if spec.get("op") not in PCT_CHANGE_OPS:
        return _already_tripping(spec, value)
    v, base, threshold = _num(value), _num(spec.get("baseline")), _num(spec.get("threshold"))
    if v is None or not base or threshold is None:
        return False
    pct = round((v - base) / abs(base) * 100.0, 2)
    return pct < threshold if spec.get("op") == "pct_change_lt" else pct > threshold


def _already_tripping(spec: dict, value: Any) -> bool:
    """Would this predicate fire on its first check. An offence since 18 Oct
    2026: a condition born breached is a bad threshold, and locked into a
    trade it broke the trade on its second check (PUMP)."""
    op, threshold = spec.get("op"), _num(spec.get("threshold"))
    v = _num(value)
    if v is None or threshold is None:
        return False
    if op in PCT_CHANGE_OPS:
        base = _num(spec.get("baseline"))
        if not base:
            return False
        pct = (v - base) / abs(base) * 100.0
        return pct < threshold if op == "pct_change_lt" else pct > threshold
    return {
        "lt": v < threshold, "lte": v <= threshold,
        "gt": v > threshold, "gte": v >= threshold,
        "eq": abs(v - threshold) < 1e-9, "ne": abs(v - threshold) >= 1e-9,
    }.get(op, False)


# ---------------------------------------------------------------------------
# The pipeline
# ---------------------------------------------------------------------------

def _cooldown_block(portfolio_id: int, ticker: str) -> Optional[dict]:
    """Section 7.2: a thesis is superseded deliberately, never refreshed."""
    try:
        active = store.get_active_thesis(portfolio_id, ticker)
    except Exception as exc:
        log.warning("could not read the active thesis for %s: %r", ticker, exc)
        return None
    if not active:
        return None
    created = active.get("created_at") or ""
    try:
        when = datetime.strptime(created[:19], "%Y-%m-%dT%H:%M:%S").replace(tzinfo=timezone.utc)
    except ValueError:
        return None
    age_days = (_now() - when).total_seconds() / 86400.0
    if age_days >= COOLDOWN_DAYS:
        return None
    return {
        "ok": False,
        "stage": "cooldown",
        "error": (f"version {active.get('version')} was written {age_days:.1f} days ago and the "
                  f"cooldown is {COOLDOWN_DAYS} days. Rebuild with force=True and a reason if "
                  f"you mean to supersede it."),
        "active_thesis_id": active.get("id"),
        "cooldown_days_remaining": round(COOLDOWN_DAYS - age_days, 1),
    }


def build_thesis_blocking(portfolio_id, ticker: str, horizon_months: int = 12,
                          user_reason: Optional[str] = None, force: bool = False,
                          use_grounding: bool = True, persist: bool = True,
                          on_stage: Optional[Callable[[str, dict], None]] = None,
                          research: Optional[dict] = None, status: str = "active",
                          report_id: Optional[str] = None) -> dict:
    """The whole pipeline, synchronously. See build_thesis for the contract.

    `research` accepts an already completed pass 1, in the shape run_research
    returns. Supplying it skips the research call, which is what you want when
    a compile has to be re-run and the brief is still good.
    """
    started = time.time()
    ticker = (ticker or "").strip()
    usage: list[dict] = []

    if not force:
        blocked = _cooldown_block(portfolio_id, ticker)
        if blocked:
            log.info("thesis build for %s blocked by cooldown", ticker)
            return blocked

    # 1. Facts, in code.
    _stage(on_stage, "Gathering the facts", ticker=ticker)
    pack = facts.build_fact_pack(portfolio_id, ticker)
    ticker = pack.get("ticker") or ticker
    asset_type = pack.get("asset_type") or "stock"
    if asset_type not in ("stock", "crypto", "theme"):
        return {"ok": False, "stage": "facts",
                "error": f"{ticker} is a {asset_type} position and the thesis engine covers "
                         "stocks, crypto and market themes only",
                "fact_pack": pack}

    if asset_type == "theme":
        # Themes live 1 to 6 months; the default build asks for 12.
        if not 1 <= horizon_months <= 6:
            horizon_months = 3
        corpus = _theme_corpus(pack)
    else:
        corpus = _build_corpus(ticker, asset_type)
    log.info("fact pack for %s: %s of %s metrics, corpus %s articles", ticker,
             (pack.get("coverage") or {}).get("metrics_available"),
             (pack.get("coverage") or {}).get("metrics_legal"), corpus.get("article_count"))

    # The newest deep dive, the primary evidence for both passes (a theme's
    # thesis rests on its own scan instead).
    deep_dive = deepdive.load_deep_dive(report_id) if asset_type != "theme" else None
    if asset_type != "theme":
        attach_history(pack)

    # 2a. Research.
    if research is None:
        research = run_research(pack, corpus, user_reason, horizon_months, use_grounding, on_stage, deep_dive=deep_dive)
        if research.get("usage"):
            usage.append({"pass": "research", **research["usage"]})
    else:
        log.info("using a supplied research brief of %s words, mode %s",
                 research.get("words"), research.get("research_mode"))

    # 2b. Compile, once at temperature 0 and once at 0.4 if the freeze rejects it.
    ctx = facts.build_ctx(portfolio_id, _ctx_key(pack), asset_type)
    attempts: list[dict] = []
    offences: Optional[list[str]] = None
    result: Optional[dict] = None

    for attempt in range(2):
        temperature = 0.0 if attempt == 0 else 0.4
        _stage(on_stage, "Writing the thesis" if attempt == 0 else "Rewriting the thesis",
               attempt=attempt + 1, temperature=temperature)
        obj, error, call_usage = compile_thesis(pack, research, corpus, horizon_months,
                                                user_reason, offences, temperature, deep_dive=deep_dive)
        if call_usage:
            usage.append({"pass": f"compile_{attempt + 1}", **call_usage})
        if obj is None:
            attempts.append({"attempt": attempt + 1, "temperature": temperature,
                             "offences": [error or "unknown compile failure"]})
            offences = [error or "the response was not a valid JSON object. Return one JSON "
                                 "object and nothing else."]
            continue

        _stage(on_stage, "Setting the invalidation conditions", attempt=attempt + 1)
        result = validate_thesis(obj, pack, ctx)
        attempts.append({"attempt": attempt + 1, "temperature": temperature,
                         "offences": result["offences"], "warnings": result["warnings"],
                         "predicates": len(result["predicates"])})
        if result["ok"]:
            break
        log.warning("freeze rejected attempt %s for %s: %s", attempt + 1, ticker,
                    "; ".join(result["offences"]))
        offences = result["offences"]
        result = None

    if result is None or not result.get("ok"):
        # Section 13: two failures means no thesis is written at all, rather
        # than a broken one.
        return {
            "ok": False,
            "stage": "freeze",
            "error": "the compile pass could not produce a thesis that passes validation, so "
                     "nothing was written",
            "offences": offences or [],
            "attempts": attempts,
            "research_mode": research.get("research_mode"),
            "usage": usage,
            "elapsed_seconds": round(time.time() - started, 1),
        }

    thesis = result["thesis"]
    confidence = thesis["confidence"]
    if research.get("starved") and confidence != "low":
        confidence = "low"
        result["warnings"].append("confidence forced to low: the research pass failed, so the "
                                  "thesis is research starved")

    payload = {
        "portfolio_id": portfolio_id,
        "ticker": ticker,
        "headline": thesis["headline"],
        "body": thesis["body"],
        "entry_context": thesis["entry_context"],
        "stance": thesis["stance"],
        "conviction": thesis["conviction"],
        "horizon_months": thesis["horizon_months"] or horizon_months,
        "confidence": confidence,
        "predicates": result["predicates"],
        "valuation": thesis.get("valuation"),
        "research_brief": research.get("brief") or "",
        "sources": research.get("sources") or [],
        "models": {
            "research": research.get("model"),
            "compile": deepseek_model(),
            "grounding": (research.get("grounding") or {}).get("model"),
            "research_mode": research.get("research_mode"),
        },
        "fact_hash": pack.get("fact_hash") or "",
    }

    if not persist:
        return {"ok": True, "stage": "dry_run", "persisted": False, "thesis": payload,
                "fact_pack": pack, "corpus": corpus, "research": research,
                "validation": result, "attempts": attempts, "usage": usage,
                "research_mode": research.get("research_mode"),
                "elapsed_seconds": round(time.time() - started, 1)}

    # What changed against the version before it in this scope, in code,
    # after the freeze: the compile never saw that version.
    changed = deepdive.what_changed(deepdive.prior_version(pack.get("subject_id"), portfolio_id),
                                    {**payload, "predicates": result["predicates"]}, deep_dive)
    payload["what_changed"] = changed

    supersede_reason = (f"rebuilt on request: {user_reason}" if force and user_reason
                        else "superseded by a newer version")
    stored = store.create_thesis(
        portfolio_id=portfolio_id,
        ticker=ticker,
        headline=payload["headline"],
        body=payload["body"],
        horizon_months=payload["horizon_months"],
        stance=payload["stance"],
        conviction=payload["conviction"],
        entry_context=payload["entry_context"],
        fact_pack=pack,
        fact_hash=payload["fact_hash"],
        research_brief=payload["research_brief"],
        sources=payload["sources"],
        models=payload["models"],
        confidence=payload["confidence"],
        predicates=payload["predicates"],
        valuation=payload.get("valuation"),
        supersede_existing=True,
        supersede_reason=supersede_reason,
        status=status,
        trigger_hash=pack.get("trigger_hash"),
        report_id=report_id,
        subject_id=pack.get("subject_id"),
    )
    thesis_id = stored["id"]

    # The audit trail for why this thesis says what it says.
    store.add_event(thesis_id, "created", {
        "note": "AI build",
        "research_mode": research.get("research_mode"),
        "grounding": research.get("grounding"),
        "corpus_articles": corpus.get("article_count"),
        "corpus_sources": corpus.get("sources_used"),
        "fact_coverage": pack.get("coverage"),
        "fact_hash": payload["fact_hash"],
        "attempts": attempts,
        "warnings": result["warnings"],
        "freeze_checks": result["checks"],
        "usage": usage,
        "user_reason": user_reason,
        "forced": bool(force),
        # Generation ran blind, so the holder's own view is captured here
        # instead. It is a record of what they believed at the time, kept so
        # the panel can show where an independent read agrees or disagrees.
        "prior_view_at_build": _prior_view_snapshot(pack),
        "deep_dive": ({"report_id": deep_dive.get("id"), "written": deep_dive.get("created_at"), "claims": deep_dive.get("claim_count"),
                       "direction": deep_dive.get("direction")} if deep_dive else None),
        "what_changed": changed,
    })

    out = store.thesis_with_predicates(thesis_id) or stored
    log.info("thesis %s v%s written for %s with %s predicates in %.1fs", thesis_id,
             out.get("version"), ticker, len(payload["predicates"]), time.time() - started)
    return {
        "ok": True,
        "stage": "done",
        "persisted": True,
        "thesis_id": thesis_id,
        "thesis": out,
        "what_changed": changed,
        "deep_dive_report_id": (deep_dive or {}).get("id"),
        "research_mode": research.get("research_mode"),
        "warnings": result["warnings"],
        "freeze_checks": result["checks"],
        "attempts": attempts,
        "usage": usage,
        "elapsed_seconds": round(time.time() - started, 1),
    }


