"""Research, compile, the freeze and the cooldown: the coin's thesis.

Two passes, then a freeze that happens in code:

    1. RESEARCH   The bound model reads the news corpus assembled in code
                  and writes a dated brief. Grounded search is optional
                  enrichment (grounding.py) and is off.
    2. COMPILE    The bound model, no tools, one JSON object, from the fact
                  pack and the brief only. One retry names the offences.
    3. FREEZE     Validation in code, never by a model. Every hard predicate
                  must name a metric from the closed registry, carry a
                  persistence rule, read today and not already break. Every
                  figure in the case for and the case against is a fact
                  token naming a pack fact. If it still fails after the
                  retry, nothing is stored.

Nothing here computes a number the fact pack could have computed.

The subject is a coin and nothing is held. The compile returns Mandate's
call (ahead of its benchmark, behind it, or within 5 points over 7 days,
with how sure out of 100) and the case for and the case against, whose
every figure is {fact:<id>}, the id the core gave that pack fact. The thesis is
stored through the core (POST /internal/thesis/theses), which also writes
the coin's note from it. The 30 day cooldown keeps its length for a coin
whose facts have not moved; when the trigger hash moved, a new version may
follow after 24 hours.

Public surface:

    build_thesis_blocking(...)       the whole pipeline, synchronous
    run_research(pack, corpus, ...)  pass 1 on its own
    compile_thesis(...)              pass 2 on its own
    validate_thesis(obj, pack, ctx)  the freeze, no AI, no writes
"""
from __future__ import annotations

import json
import logging
import re
import time
from datetime import datetime, timezone
from typing import Any, Callable, Optional

from ..facts import pack as facts
from ..facts import llm as _llm
from ..facts.corpus import build_corpus as _build_corpus
from . import figures as _figures
from .grounding import run_grounding

log = logging.getLogger("mandate.thesis.engine")

# The two characters this project never emits. Written as escapes so the source
# file itself stays clean of them.
EM_DASH = "\u2014"
EN_DASH = "\u2013"

# A thesis is superseded deliberately, never refreshed: inside the window a
# rebuild needs force (a note asking for one) or facts that moved.
COOLDOWN_DAYS = 30
COOLDOWN_MOVED_HOURS = 24

# What goes into the research prompt. The corpus routinely returns 150 articles
# and most of them are the same wire story; the newest slice carries the signal
# and keeps the call cheap.
MAX_CORPUS_ARTICLES = 45
MAX_SUMMARY_CHARS = 260
RESEARCH_WORD_CAP = 500
# The most a call may write. A thesis object written to the lengths asked
# for below is about 1,800 tokens, a brief about 900.
RESEARCH_MAX_TOKENS = 2000
COMPILE_MAX_TOKENS = 4000

# Mandate's call on the coin against its benchmark.
VALID_CALL = ("ahead", "behind", "within")
CALL_DAYS = 7
CALL_BAND_POINTS = 5
VALID_CONFIDENCE = ("high", "medium", "low")
VALID_SEVERITY = ("fatal", "structural", "watch")
VALID_KIND = ("hard", "soft")

MIN_PREDICATES = 3
MAX_PREDICATES = 10
MAX_SOFT = 2
CASE_MAX_CHARS = 1200

# Kept in step with monitor.COMPARISON_OPS, read from it at import time
# so the two can never drift. The literal is only the fallback.
COMPARISON_OPS = ("lt", "lte", "gt", "gte", "eq", "ne", "pct_change_lt", "pct_change_gt")
PCT_CHANGE_OPS = ("pct_change_lt", "pct_change_gt")
try:  # pragma: no cover, import guard only
    from . import monitor as _monitor

    COMPARISON_OPS = tuple(_monitor.COMPARISON_OPS)
except Exception as _exc:  # the engine must not die because the monitor moved
    log.warning("could not read COMPARISON_OPS from the monitor: %r", _exc)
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
# The model, through the bound caller
# ---------------------------------------------------------------------------

def model_name(task: str = "compile") -> str:
    """The model the policy's task resolves to right now."""
    caller = _llm.current()
    if caller is not None and hasattr(caller, "models"):
        return caller.models(task) or "unresolved"
    return "unresolved"


def _chat(system: str, user: str, *, temperature: float, json_mode: bool,
          max_tokens: int = 24000, model: str | None = None, task: str = "compile") -> tuple[str, dict]:
    """One model call through the bound caller on the policy's `task`.
    Returns (text, usage). The compile retry relies on the corrective prompt,
    not on a warmer sample."""
    caller = _llm.current()
    if caller is None:
        raise RuntimeError("no model caller bound; the thesis engine runs inside a worker job")
    started = time.time()
    before = len(getattr(caller, "rows", []) or [])
    cost_before = float(getattr(caller, "cost_usd", 0.0) or 0.0)
    if json_mode:
        text = json.dumps(caller.json(task, system, user, max_tokens=min(max_tokens, 32000)))
    else:
        text = caller.text(task, system, user, max_tokens=min(max_tokens, 16000))
    rows = (getattr(caller, "rows", []) or [])[before:]
    usage = {"model": model_name(task), "task": task, "temperature": temperature,
             "seconds": round(time.time() - started, 1), "responses": len(rows),
             "cost_usd": round(float(getattr(caller, "cost_usd", 0.0) or 0.0) - cost_before, 6)}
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

def _fact_line(label: str, node: Any, fact_id: Any = None) -> Optional[str]:
    if not isinstance(node, dict) or "value" not in node:
        return None
    value = node.get("value")
    if value is None:
        return f"  {label} = NOT AVAILABLE ({node.get('reason') or 'no reason recorded'})"
    tag = f"{{fact:{fact_id}}} " if fact_id else ""
    return f"  {tag}{label} = {_round(value)}  [{node.get('source')}]"


def _ids(pack: dict) -> dict:
    return pack.get("_fact_ids") or {}


def render_market(pack: dict) -> str:
    ids = _ids(pack)
    lines = [f"MARKET FACTS for {pack.get('ticker')} ({pack.get('asset_type')})"]
    for block_name, title in (("market", None), ("onchain", "ONCHAIN FACTS (Solana, CoinGecko onchain)"),
                              ("social", "SOCIAL FACTS (Mandate's own daily readings of the public Telegram channel and Discord server)")):
        nodes = pack.get(block_name) or {}
        if title and nodes:
            lines += ["", title]
        for key, node in nodes.items():
            line = _fact_line(key, node, ids.get(f"{block_name}.{key}"))
            if line:
                lines.append(line)
    return "\n".join(lines)


def render_metrics(pack: dict) -> str:
    """Every registry metric with the value the monitor will read tomorrow.

    The model sets thresholds against these exact numbers, so a predicate is
    born knowing how much room it has.
    """
    ids = _ids(pack)
    lines = ["LIVE METRIC READINGS (the monitor reads these same metrics daily)"]
    for name, result in sorted((pack.get("metrics") or {}).items()):
        if result.get("ok"):
            fid = ids.get(f"metrics.{name}")
            tag = f"{{fact:{fid}}} " if fid else ""
            lines.append(f"  {tag}{name} = {_round(result.get('value'))} {result.get('unit') or ''}".rstrip())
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
    model only needs the values, their fact ids and where they came from.
    """
    blocks = [
        f"FACT PACK for {pack.get('ticker')} ({pack.get('name') or pack.get('ticker')}, Solana mint {pack.get('mint')}), "
        f"built {pack.get('generated_at')}, fact_hash {str(pack.get('fact_hash'))[:12]}.",
        "Every number below was computed in code. Cite these. Never recompute one, "
        "never estimate one, never introduce a number that is not here. A line that starts "
        "with {fact:<id>} is a fact you may cite by that token.",
        "",
        "POSITION: none. Mandate holds nothing; this is research on a coin, not a holding.",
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
                          horizon_months: int = 12) -> str:
    ticker = pack.get("ticker")
    name = ((pack.get("market") or {}).get("name") or {}).get("value") or pack.get("name") or ticker
    reason_block = (
        f"\nWHY THIS THESIS IS BEING WRITTEN: {user_reason}\n"
        "Weigh the evidence against that specifically.\n" if user_reason else ""
    )
    grounding_block = (
        f"\nLIVE SEARCH NOTES (Google grounded, treat as one more source, not as truth):\n"
        f"{grounding_text}\n" if grounding_text else ""
    )
    return f"""{_today_line()}

You are reading a news corpus about {name} ({ticker}), a coin on Solana, that was
assembled in code from Google News and the Cointelegraph, Decrypt and The Block feeds.
A thesis on this coin is about to be written, to be checked daily for {horizon_months} months.
{reason_block}
Write a brief of UNDER {RESEARCH_WORD_CAP} words with these six short sections and nothing else:

1. CONSENSUS. What the market currently believes about this asset, in one paragraph.
2. WHAT CHANGED IN 90 DAYS. Dated and sourced. Material only. If the corpus does not
   show a material change, say that plainly rather than inflating a minor story.
3. THE BEAR CASE. Put it as an informed bear would put it, at full strength. No strawman.
4. SENTIMENT. What the tone of coverage is, naming the numeric sentiment score where the
   corpus gives one, and flagging that headline tone is qualitative.
5. SCHEDULED EVENTS in the next 12 months: product launches, upgrades, court dates,
   regulatory decisions, unlocks. Dates where the corpus gives them.
6. FALSIFIERS. This is the section that matters. List 5 to 8 observable things that would
   most damage the bull case. Each one must be an observation, not an opinion, and must
   be phrased so that a machine reading a number could tell whether it happened. Prefer
   things that map onto measurable quantities: holders and how concentrated they are,
   money in pools, trading volume, total value locked, fees, supply unlocks, developer
   activity, Telegram and Discord activity.

RULES
- Evidence or it did not happen. Every claim ties to a dated article in the corpus below.
- Do not invent a story, a date, a number or a source. The corpus is all you have.
- Do not give a recommendation, a price target or a valuation opinion. That is the next
  pass's job, not yours.
- Never use an em dash or an en dash anywhere. Use a comma or a period.
{grounding_block}
=== CORPUS ===
{corpus_digest(corpus)}
"""


def run_research(pack: dict, corpus: dict, user_reason: Optional[str] = None,
                 horizon_months: int = 12, use_grounding: bool = True,
                 on_stage: Optional[Callable[[str, dict], None]] = None) -> dict:
    """Pass 1. Never raises. Returns the brief plus how it was produced.

    research_mode is `grounded` when the Gemini call added something and
    `corpus_only` otherwise. `starved` is True only when the model call itself
    failed, which forces the thesis to confidence low.
    """
    ticker = pack.get("ticker")
    name = ((pack.get("market") or {}).get("name") or {}).get("value") or pack.get("name")
    grounding = {"ok": False, "text": "", "sources": [], "error": "grounding not attempted",
                 "status": None}
    if use_grounding:
        _stage(on_stage, "Reading the last 90 days", step="grounding")
        grounding = run_grounding(ticker, pack.get("asset_type") or "", name)

    mode = "grounded" if grounding.get("ok") else "corpus_only"
    prompt = build_research_prompt(pack, corpus, grounding.get("text") or "", user_reason, horizon_months)

    _stage(on_stage, "Reading the last 90 days", step="brief", mode=mode,
           articles=corpus.get("article_count"))
    brief, usage, error = "", None, None
    try:
        text, usage = _chat(RESEARCH_SYSTEM, prompt, temperature=0.2, json_mode=False,
                            max_tokens=RESEARCH_MAX_TOKENS, task="research")
        brief = dedash(text)
    except Exception as exc:
        error = f"{type(exc).__name__}: {exc}"
        from longtail_worker.models import is_provider_outage
        from .llm import LimitSpent, NoModel
        if isinstance(exc, (LimitSpent, NoModel)) or is_provider_outage(error):
            # No model answered or the day has no room: the job waits. It
            # never goes on to pay for a thesis written without its research.
            raise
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
        "model": model_name("research") if brief else None,
        "corpus_articles": corpus.get("article_count"),
    }


# ---------------------------------------------------------------------------
# Pass 2: compile
# ---------------------------------------------------------------------------

COMPILE_SYSTEM = (
    "You compile research theses on coins into a strict JSON object. You are handed facts "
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
3. MECHANISM, NOT JUDGEMENT. Never write that a valuation is attractive or a project is
   strong. Write the mechanism and its consequence: what has to happen, to which part of
   the project, for the thesis to hold, and what the coin is worth if it does.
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


# The example metric every Solana coin has a live reading for, so the
# example never models a rejected choice.
_HOLDERS_EXAMPLE = """  {
    "id": "top_holders_stay_below_45",
    "kind": "hard",
    "claim": "The 10 largest wallets hold under 45% of supply",
    "metric": "onchain.top10_pct",
    "params": {},
    "op": "gt",
    "threshold": 45,
    "unit": "percent",
    "persistence": { "consecutive_checks": 3 },
    "severity": "structural",
    "breach_means": "The case rests on ownership spreading as trading grows. The 10 largest wallets passing 45% means supply is concentrating again, which is the premise failing rather than a quiet week.",
    "evidence_source": "CoinGecko onchain token info"
  }"""


def _unavailable(pack: dict) -> set[str]:
    """The metrics the fact pack could not read today."""
    return {name for name, r in (pack.get("metrics") or {}).items() if isinstance(r, dict) and not r.get("ok")}


def _predicate_schema_block(unavailable: Optional[set[str]] = None) -> str:
    return """A hard predicate, the normal case:
""" + _HOLDERS_EXAMPLE + """

A soft predicate, for the real risks no number can see:
  {
    "id": "no_exploit_or_pause",
    "kind": "soft",
    "claim": "No exploit drains the protocol and no pause of its contracts",
    "search_queries": ["Jupiter exploit", "Jupiter hack paused"],
    "judge_rubric": "Counts only if the team or two independent outlets confirm that funds were taken through a flaw in the protocol's own contracts, or that its contracts were paused. A front end outage, a phishing site or a hack of another protocol does not count.",
    "confirm_sources": 2,
    "severity": "fatal",
    "breach_means": "..."
  }"""


def build_compile_prompt(pack: dict, research: dict, corpus: dict, horizon_months: int,
                         user_reason: Optional[str] = None,
                         offences: Optional[list[str]] = None,
                         benchmark: str = "SOL") -> str:
    asset_type = pack.get("asset_type") or "crypto"
    ticker = pack.get("ticker")
    unavailable = _unavailable(pack)
    registry = facts.registry_for_prompt(asset_type, unavailable=unavailable)

    brief_block = research.get("brief") or (
        "NO RESEARCH BRIEF WAS AVAILABLE. The research pass failed. Work from the fact "
        "pack alone, set confidence to low, say explicitly in the body that no news "
        "research was available on this run, and never invent a news event."
    )
    reason_block = (
        f"\nWHY THIS THESIS IS BEING WRITTEN: \"{user_reason}\"\n"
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

    return f"""{_today_line()}

Compile one thesis for {ticker} (a coin on Solana), checked daily for {horizon_months} months.
Reply with a single JSON object and nothing else.
{reason_block}{retry_block}
=== GROUND TRUTH, COMPUTED IN CODE ===
{fact_digest(pack)}

=== {render_prior_thesis(pack)}

=== RESEARCH BRIEF, research_mode {research.get('research_mode')} ===
{brief_block}

=== METRICS YOU MAY USE, THIS LIST IS CLOSED ===
{registry}

=== WHAT TO RETURN ===
{{
  "headline":      "one sentence under 180 characters, the thesis itself, falsifiable and specific to this coin",
  "body":          "markdown, 120 to 180 words, no headings and no lists. The argument: what has to be true, the mechanism, the numbers that support it, the bear case put fairly, and what would change your mind. Never repeat a sentence of case_for or case_against.",
  "case_for":      "two or three plain sentences, at most 450 characters: what the facts say for this coin now. Every figure is a fact token such as {{fact:123}} copied from the fact pack, never a typed number. Write no digit outside a fact token, apart from 7-day or 30-day. A fact token is printed with its own unit and sign ($885.5M, 51.6%, -15.7%), so never write USD, percent, a dollar sign or a minus beside one, and never down, fell or lost in front of a token that prints a minus: write 'changed {{fact:123}}'.",
  "case_against":  "two or three plain sentences, at most 450 characters, the bear case at full strength, under the same fact token rule.",
  "call":          {{
      "benchmark":  "{benchmark}",
      "said":       "one of ahead, behind, within: over the next {CALL_DAYS} days, the coin's price change beats {benchmark}'s by more than {CALL_BAND_POINTS} percentage points (ahead), trails it by more than {CALL_BAND_POINTS} (behind), or the two end within {CALL_BAND_POINTS} points (within)",
      "confidence": "how sure, a whole number from 0 to 100. 50 is a coin toss. Facts this thin rarely justify more than 65."
  }},
  "horizon_months": {horizon_months},
  "confidence":    "one of high, medium, low. low is correct when research or facts were thin.",
  "predicates":    [ 4 or 5 objects, at least 3 of them kind hard, never more than 5 ]
}}

=== PREDICATE RULES, these are enforced in code and a breach of them is rejected ===
0. THIS IS AN INDEPENDENT VIEW. You have deliberately not been shown the claims and
   prose of any earlier version of this thesis, so that nothing anchors you. You have
   been shown only how earlier versions broke. Derive every condition from the fact
   pack and the research in front of you. Each condition must trace to a number in the
   pack or a dated item in the research, and breach_means must say which. A condition that repeats one that
   already broke must say in breach_means why it should hold this time.
A. Every hard predicate MUST use a metric name copied exactly from the registry above.
   Inventing a metric name, or using one marked UNAVAILABLE TODAY, is a hard failure.
   Set "params": {{}} on every hard predicate. The readings above are this coin's own and
   are the ones checked each day; a chain or protocol named in params is looked up
   afresh, and the predicate is refused when that lookup finds nothing.
B. `op` is one of {", ".join(COMPARISON_OPS)}. The predicate fires when the comparison is
   TRUE, so write the condition that means the thesis is BREAKING, not the condition that
   means it is fine. "The 10 largest wallets hold under 45%" is metric onchain.top10_pct,
   op gt, threshold 45.
C. Every hard predicate MUST carry "persistence": {{"consecutive_checks": N}} with N
   between 2 and 5. Checks are DAILY, so N is a number of days. Do not set min_hours.
D. A pct_change_lt or pct_change_gt predicate MUST also carry "baseline", the numeric
   value the change is measured from. Take it from the live metric readings above.
E. "severity" is exactly one of fatal, structural, watch. fatal means the thesis is dead
   and is marked broken automatically, so reserve it for premises that cannot survive.
   Give at least one fatal and at least one watch.
F. Set the threshold with real room. Look at the live reading and ask what distance from
   here means the premise failed rather than the market wobbled. A predicate that is
   already true today is a broken predicate, and the build refuses it.
   The claim says what the metric measures, in its unit, at the threshold: a revenue
   claim on chain.tvl, or "$1B" on a ratio metric, is refused.
   Never write the word "liquidity" in a claim: onchain.pool_liquidity_usd is "money in
   its largest pools", and a claim that says liquidity is refused.
   Write the figure in a claim as a person reads it: $450 million, 75%, 700,000 wallets.
   Never 450000000 USD or 75 percent.
   A claim states what stays true while the thesis stands, as the examples do: "Holders
   stay above 700,000 wallets", "The 10 largest wallets hold under 45% of supply". Never
   the break itself ("drops below", "falls under"): the reader sees each claim marked as
   holding or broken.
G. "breach_means" is two short sentences, under 45 words together: why this specific number carries the thesis, and what
   its breach proves about the premise rather than about the price.
   A percent metric is in percent (45% is 45), as the readings above show it.
H. Include at most 1 soft predicate, for the risks no number can see. Each needs
   search_queries (at most 2), judge_rubric (one sentence) and confirm_sources.
I. BE BRIEF. No field is longer than asked. The whole object is under 1,400 words.

{_predicate_schema_block(unavailable)}

{REPORT_RULES}
9. READS FOR A HOLDER. Name {benchmark} by its symbol, never "the benchmark". In headline,
   case_for, case_against and every claim say "the case" and "the conditions", never
   "thesis", "invalidation", "predicate", "premise" or "vulnerable". The sentence around a
   fact token must read well whatever the token prints: "the 10 largest wallets hold
   {{fact:12}} of the supply", never "at {{fact:12}}" and never "by {{fact:9}}" after shrank,
   fell or rose. A fact whose value is words (can new tokens be made, can holdings be
   frozen) is a sentence of its own without its token: "No one can make new tokens."
8. NO ADVICE. Never tell anyone to buy, sell, hold, avoid, accumulate, trim or exit, never
   name a "stance", and give no price target. The call is a comparison against {benchmark} over {CALL_DAYS} days,
   nothing more.
"""


def compile_thesis(pack: dict, research: dict, corpus: dict, horizon_months: int = 12,
                   user_reason: Optional[str] = None, offences: Optional[list[str]] = None,
                   temperature: float = 0.0, benchmark: str = "SOL") -> tuple[Optional[dict], Optional[str], Optional[dict]]:
    """One compile attempt. Returns (object, error, usage). Never raises."""
    prompt = build_compile_prompt(pack, research, corpus, horizon_months, user_reason, offences, benchmark)
    try:
        text, usage = _chat(COMPILE_SYSTEM, prompt, temperature=temperature, json_mode=True,
                            max_tokens=COMPILE_MAX_TOKENS)
    except Exception as exc:
        from longtail_worker.models import is_provider_outage
        from .llm import LimitSpent, NoModel
        if isinstance(exc, (LimitSpent, NoModel)) or is_provider_outage(f"{type(exc).__name__}: {exc}"):
            raise  # the job waits; a second attempt now would only be refused again
        return None, f"the compile call failed: {type(exc).__name__}: {exc}", None
    obj, error = _parse_json_object(text)
    if obj is None:
        return None, error, usage
    return dedash(obj), None, usage


# ---------------------------------------------------------------------------
# Stage 3: the freeze. Code only, no model, no writes.
# ---------------------------------------------------------------------------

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


_FACT_TOKEN = re.compile(r"\{fact:(\d+)\}")
# Words a case may carry digits in without typing a figure.
_ALLOWED_DIGITS = re.compile(r"\b(?:7|30|90|24)[- ]days?\b|\b24[- ]?(?:hours?|h)\b|\b(?:10|20) largest\b|\btop[- ]?10\b|\bRSI ?14\b", re.I)
# A unit typed beside a fact token that already prints it: "${fact:1}",
# "{fact:1} USD", "{fact:2}%", "{fact:2} percent".
_TOKEN_UNITS = re.compile(r"(\$ ?)?\{fact:(\d+)\}( ?%| (?:percent|per cent)\b| (?:USD|US dollars|dollars)\b)?", re.I)


def _fact_displays(pack: dict) -> dict[int, str]:
    """How each of the pack's facts is printed in a note, by fact id."""
    ids = _ids(pack)
    out: dict[int, str] = {}
    for f in facts.facts_for_note(pack):
        fid = ids.get(f.get("key"))
        if fid is not None and str(fid).isdigit():
            out[int(fid)] = str(f.get("display") or "")
    return out


def tidy_fact_units(text: str, displays: dict[int, str]) -> str:
    """Drop a unit typed beside a fact token that prints the same unit, so a
    note never reads "$$205.8M", "$885.5M USD" or "51.6% percent"."""
    def fix(m: re.Match) -> str:
        before, after = m.group(1) or "", m.group(3) or ""
        shown = displays.get(int(m.group(2)), "")
        money, percent = shown.lstrip("-+").startswith("$"), shown.endswith("%")
        if before and money:
            before = ""
        typed_percent = "%" in after or "per" in after.lower()
        if after and (percent if typed_percent else money):
            after = ""
        return f"{before}{{fact:{m.group(2)}}}{after}"
    return _TOKEN_UNITS.sub(fix, text or "")


def _case_offences(name: str, text: str, fact_ids: set[int]) -> list[str]:
    """Every figure in a case is a fact token naming one of the pack's facts."""
    out: list[str] = []
    if not text:
        return [f"{name} is empty, it must say in two to four sentences what the facts show"]
    if len(text) > CASE_MAX_CHARS:
        out.append(f"{name} is {len(text)} characters, keep it under 900")
    cited = [int(m) for m in _FACT_TOKEN.findall(text)]
    if not cited:
        out.append(f"{name} cites no fact. Every figure is a fact token such as {{fact:123}} from the fact pack")
    unknown = sorted({c for c in cited if c not in fact_ids})
    if unknown:
        out.append(f"{name} cites {', '.join(f'{{fact:{c}}}' for c in unknown)}, which "
                   f"{'is' if len(unknown) == 1 else 'are'} not in the fact pack. Copy the token from a fact line")
    bare = _ALLOWED_DIGITS.sub("", _FACT_TOKEN.sub("", text))
    typed = re.findall(r"\d[\d,.]*%?", bare)
    if typed:
        out.append(f"{name} types the figure{'s' if len(typed) > 1 else ''} {', '.join(typed[:4])} instead of citing "
                   "a fact token. Replace each number with the {fact:<id>} of the fact it comes from")
    return out


def _clean_call(raw: Any, benchmark: str, offences: list) -> dict:
    """Mandate's call on the coin against its benchmark."""
    raw = raw if isinstance(raw, dict) else {}
    said = str(raw.get("said") or "").strip().lower()
    if said not in VALID_CALL:
        offences.append(f"call.said {raw.get('said')!r} is not one of {', '.join(VALID_CALL)}")
    conf = _num(raw.get("confidence"))
    if conf is None or not 0 <= conf <= 100:
        offences.append(f"call.confidence {raw.get('confidence')!r} is not a whole number from 0 to 100")
        conf = None
    return {"benchmark": benchmark, "said": said if said in VALID_CALL else "", "confidence": int(round(conf)) if conf is not None else None}


def validate_thesis(obj: dict, pack: dict, ctx: Optional[dict] = None,
                    evaluate: bool = True, benchmark: str = "SOL") -> dict:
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
    legal_metrics = set(facts.metrics_for_asset(asset_type))
    unavailable = {name for name, r in (pack.get("metrics") or {}).items() if not r.get("ok")}

    thesis: dict = {}
    for field in ("headline", "body", "case_for", "case_against"):
        value = obj.get(field)
        thesis[field] = dedash(value.strip()) if isinstance(value, str) else ""

    if not thesis["headline"]:
        offences.append("headline is empty, it must be one falsifiable sentence")
    elif len(thesis["headline"]) > 400:
        offences.append(f"headline is {len(thesis['headline'])} characters, "
                        "it must be one sentence under 180")
    body_words = _word_count(thesis["body"])
    if body_words < 120:
        offences.append(f"body is {body_words} words, it must argue the thesis in 120 to 180")

    # Every figure in the two cases cites a pack fact (the note's rule).
    fact_ids = {int(v) for v in _ids(pack).values() if isinstance(v, (int, float)) or str(v).isdigit()}
    displays = _fact_displays(pack)
    for field in ("body", "case_for", "case_against"):
        thesis[field] = tidy_fact_units(thesis[field], displays)
    for field in ("case_for", "case_against"):
        offences.extend(_case_offences(field, thesis[field], fact_ids))
    thesis["call"] = _clean_call(obj.get("call"), benchmark, offences)

    confidence = str(obj.get("confidence") or "").strip().lower()
    if confidence not in VALID_CONFIDENCE:
        warnings.append(f"confidence {obj.get('confidence')!r} was not one of "
                        f"{', '.join(VALID_CONFIDENCE)}, recorded as medium")
        confidence = "medium"
    thesis["confidence"] = confidence

    horizon = _num(obj.get("horizon_months"))
    thesis["horizon_months"] = int(horizon) if horizon and horizon > 0 else None
    lowered = " ".join(thesis[k] for k in ("headline", "body", "case_for", "case_against")).lower()
    hit_phrases = [p for p in BANNED_PHRASES if p in lowered]
    if hit_phrases:
        warnings.append("banned phrases present: " + ", ".join(hit_phrases))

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

    ctx = ctx or facts.build_ctx(None, pack.get("mint") or pack.get("ticker") or "", asset_type)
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
        elif facts.source_unavailable(metric, asset_type):
            # No data source for this kind of asset in this deployment: the
            # monitor could never read it, whatever today's pack says.
            why = facts.source_unavailable(metric, asset_type)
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
            # The pack's own reading when it carries one (the same number the
            # monitor reads tomorrow), else the live registry.
            evaluator = ctx.get("metric_evaluator") if callable(ctx.get("metric_evaluator")) else facts.evaluate_metric
            reading = evaluator(metric, ticker, spec["params"], ctx)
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
        # A limit so loose it can never break is no test of the thesis.
        loose = _figures.loose_reason(spec)
        if loose:
            record["loose"] = loose
            offences.append(f"predicate {pid} can hardly fail: {loose[:1].lower() + loose[1:]}. Set a threshold "
                            "within reach, with room against today's reading.")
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

    soft_count = sum(1 for p in cleaned if p.get("kind") == "soft")
    if soft_count > MAX_SOFT:
        offences.append(f"{soft_count} soft predicates, at most {MAX_SOFT}: each is judged from the news every day")
    if hard_count < 2:
        offences.append(f"only {hard_count} hard predicates. At least 2 conditions must be "
                        "checkable in code, otherwise nothing can be monitored automatically.")
    if cleaned and not any(p["severity"] == "fatal" for p in cleaned):
        warnings.append("no predicate is marked fatal, so nothing can invalidate this thesis "
                        "automatically")

    thesis["predicates"] = cleaned
    return {"ok": not offences, "thesis": thesis, "predicates": cleaned,
            "offences": offences, "warnings": warnings, "checks": checks}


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

def _parse_when(value: Any) -> Optional[datetime]:
    try:
        when = datetime.fromisoformat(str(value).replace("Z", "+00:00"))
    except (TypeError, ValueError):
        return None
    return when if when.tzinfo else when.replace(tzinfo=timezone.utc)


def _cooldown_block(core, mint: str, trigger_hash: str = "") -> Optional[dict]:
    """A thesis is superseded deliberately, never refreshed: COOLDOWN_DAYS
    while the coin's facts have not moved, COOLDOWN_MOVED_HOURS once its
    trigger hash has."""
    try:
        active = next(iter(core.active(mint)), None)
    except Exception as exc:
        log.warning("could not read the active thesis for %s: %r", mint, exc)
        return None
    if not active:
        return None
    when = _parse_when(active.get("created_at"))
    if when is None:
        return None
    age_days = (_now() - when).total_seconds() / 86400.0
    moved = bool(trigger_hash) and trigger_hash != (active.get("trigger_hash") or "")
    window = COOLDOWN_MOVED_HOURS / 24.0 if moved else COOLDOWN_DAYS
    if age_days >= window:
        return None
    return {
        "ok": False,
        "stage": "cooldown",
        "error": (f"version {active.get('version')} was written {age_days:.1f} days ago and the "
                  f"cooldown is {COOLDOWN_MOVED_HOURS} hours once the facts moved, {COOLDOWN_DAYS} days while "
                  "they have not. A note asking for a new version forces it."),
        "active_thesis_id": active.get("id"),
        "cooldown_days_remaining": round(window - age_days, 1),
    }


def _note_answer(thesis: dict, predicates: list[dict], pack: dict, model: str) -> dict:
    """What the frozen thesis gives its note (the core's notes.ThesisAnswer):
    the two cases, the call, and each hard condition with its state today."""
    ids = _ids(pack)
    conds = []
    for p in predicates:
        if p.get("kind") != "hard":
            continue
        fid = ids.get(f"metrics.{p.get('metric')}")
        conds.append({"predicate_id": p["id"], "metric": p.get("metric"), "op": p.get("op"),
                      "threshold": _num(p.get("threshold")), "unit": p.get("unit") or "", "claim": p.get("claim") or "",
                      "why": (p.get("breach_means") or "")[:300], "fact_ids": [int(fid)] if fid else [],
                      "value": _num(p.get("value_at_freeze")), "state": "holding", "state_why": ""})
    call = thesis.get("call") or {}
    return {"case_for": thesis.get("case_for") or "", "case_against": thesis.get("case_against") or "",
            "call": {"benchmark": call.get("benchmark") or "SOL", "said": call.get("said") or "",
                     "confidence": int(call.get("confidence") or 0)},
            "conditions": conds, "model": model}


def build_thesis_blocking(portfolio_id, ticker: str, horizon_months: int = 12,
                          user_reason: Optional[str] = None, force: bool = False,
                          use_grounding: bool = False, persist: bool = True,
                          on_stage: Optional[Callable[[str, dict], None]] = None,
                          research: Optional[dict] = None, status: str = "active",
                          core=None, note_id: Optional[int] = None, benchmark: str = "SOL",
                          pack: Optional[dict] = None, fact_ids: Optional[dict] = None) -> dict:
    """The whole pipeline, synchronously.

    `ticker` is the coin's mint (or symbol, as the bound book knows it).
    `pack` and `fact_ids` hand in the coin's stored fact pack and the ids
    the core gave its facts; without them the pack is built and stored here.
    `research` accepts an already completed pass 1, which skips the research
    call. `core` is the worker's core client; with `persist` the frozen
    thesis is posted to it, and with `note_id` it writes that note.
    """
    started = time.time()
    ticker = (ticker or "").strip()
    usage: list[dict] = []

    # 1. Facts, in code: the coin's stored pack, else a fresh one.
    _stage(on_stage, "Gathering the facts", ticker=ticker)
    if pack is None:
        pack = facts.build_fact_pack(portfolio_id, ticker)
        if core is not None:
            from . import store_pack
            fact_ids = store_pack(core, pack.get("mint") or ticker, pack).get("fact_ids") or {}
    pack = dict(pack)
    pack["_fact_ids"] = dict(fact_ids or {})
    mint = pack.get("mint") or ticker
    ticker = pack.get("ticker") or ticker
    asset_type = pack.get("asset_type") or "crypto"
    if asset_type != "crypto":
        return {"ok": False, "stage": "facts", "error": f"{ticker} is a {asset_type}; the thesis engine covers coins only"}

    if not force and core is not None:
        blocked = _cooldown_block(core, mint, pack.get("trigger_hash") or "")
        if blocked:
            log.info("thesis build for %s blocked by cooldown", ticker)
            return blocked

    corpus = _build_corpus(ticker, asset_type)
    log.info("fact pack for %s: %s of %s metrics, corpus %s articles", ticker,
             (pack.get("coverage") or {}).get("metrics_available"),
             (pack.get("coverage") or {}).get("metrics_legal"), corpus.get("article_count"))

    # 2a. Research.
    if research is None:
        research = run_research(pack, corpus, user_reason, horizon_months, use_grounding, on_stage)
        if research.get("usage"):
            usage.append({"pass": "research", **research["usage"]})
    else:
        log.info("using a supplied research brief of %s words, mode %s",
                 research.get("words"), research.get("research_mode"))

    # 2b. Compile, and once more naming the offences if the freeze rejects it.
    ctx = facts.build_ctx(portfolio_id, mint, asset_type)
    ctx["metric_evaluator"] = _monitor.pack_evaluator(pack)
    attempts: list[dict] = []
    offences: Optional[list[str]] = None
    result: Optional[dict] = None

    for attempt in range(2):
        temperature = 0.0 if attempt == 0 else 0.4
        _stage(on_stage, "Writing the thesis" if attempt == 0 else "Rewriting the thesis",
               attempt=attempt + 1, temperature=temperature)
        obj, error, call_usage = compile_thesis(pack, research, corpus, horizon_months,
                                                user_reason, offences, temperature, benchmark)
        if call_usage:
            usage.append({"pass": f"compile_{attempt + 1}", **call_usage})
        if obj is None:
            attempts.append({"attempt": attempt + 1, "temperature": temperature,
                             "offences": [error or "unknown compile failure"]})
            offences = [error or "the response was not a valid JSON object. Return one JSON "
                                 "object and nothing else."]
            continue

        _stage(on_stage, "Setting the invalidation conditions", attempt=attempt + 1)
        result = validate_thesis(obj, pack, ctx, benchmark=benchmark)
        attempts.append({"attempt": attempt + 1, "temperature": temperature,
                         "offences": result["offences"], "warnings": result["warnings"],
                         "predicates": len(result["predicates"])})
        if result["ok"]:
            break
        log.warning("freeze rejected attempt %s for %s: %s", attempt + 1, ticker,
                    "; ".join(result["offences"]))
        offences = result["offences"]
        result = None

    cost = round(sum(float(u.get("cost_usd") or 0) for u in usage), 6)
    if result is None or not result.get("ok"):
        # Two failures means no thesis is written at all, rather than a
        # broken one.
        return {
            "ok": False,
            "stage": "freeze",
            "error": "the compile pass could not produce a thesis that passes validation, so "
                     "nothing was written",
            "offences": offences or [],
            "attempts": attempts,
            "research_mode": research.get("research_mode"),
            "usage": usage,
            "cost_usd": cost,
            "elapsed_seconds": round(time.time() - started, 1),
        }

    thesis = result["thesis"]
    confidence = thesis["confidence"]
    if research.get("starved") and confidence != "low":
        confidence = "low"
        result["warnings"].append("confidence forced to low: the research pass failed, so the "
                                  "thesis is research starved")

    compile_model = model_name("compile")
    payload = {
        "mint": mint,
        "note_id": note_id,
        "status": status,
        "headline": thesis["headline"],
        "body": thesis["body"],
        "case_for": thesis["case_for"],
        "case_against": thesis["case_against"],
        "call": thesis["call"],
        "horizon_months": thesis["horizon_months"] or horizon_months,
        "confidence": confidence,
        "predicates": result["predicates"],
        "research_brief": research.get("brief") or "",
        "sources": research.get("sources") or [],
        "models": {
            "research": research.get("model"),
            "compile": compile_model,
            "grounding": (research.get("grounding") or {}).get("model"),
            "research_mode": research.get("research_mode"),
        },
        "fact_hash": pack.get("fact_hash") or "",
        "trigger_hash": pack.get("trigger_hash") or "",
    }

    if not persist or core is None:
        return {"ok": True, "stage": "dry_run", "persisted": False, "thesis": payload,
                "fact_pack": pack, "corpus": corpus, "research": research,
                "validation": result, "attempts": attempts, "usage": usage, "cost_usd": cost,
                "research_mode": research.get("research_mode"),
                "elapsed_seconds": round(time.time() - started, 1)}

    payload["supersede_reason"] = (f"rebuilt on request: {user_reason}" if force and user_reason
                                   else "superseded by a newer version")
    # The audit trail for why this thesis says what it says.
    payload["event"] = {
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
        "cost_usd": cost,
        "user_reason": user_reason,
        "forced": bool(force),
    }
    if note_id is not None:
        payload["note"] = _note_answer(thesis, result["predicates"], pack, compile_model)
    stored = core.save_thesis(json.loads(json.dumps(payload, default=str)))
    thesis_id = stored.get("id")
    log.info("thesis %s v%s written for %s with %s predicates in %.1fs", thesis_id,
             stored.get("version"), ticker, len(payload["predicates"]), time.time() - started)
    return {
        "ok": True,
        "stage": "done",
        "persisted": True,
        "thesis_id": thesis_id,
        "version": stored.get("version"),
        "note": stored.get("note"),
        "research_mode": research.get("research_mode"),
        "warnings": result["warnings"],
        "freeze_checks": result["checks"],
        "attempts": attempts,
        "usage": usage,
        "cost_usd": cost,
        "elapsed_seconds": round(time.time() - started, 1),
    }
