"""theme_draft: the one cheap call that names a detected theme and drafts
its thesis.

The core's detector (no AI) found a candidate theme: a CoinGecko category or
a cluster whose leader or breadth signal fired. This job hands one
classify-tier call the evidence numbers, the members table, the other
candidate themes (for merge advice) and up to 20 headlines, and gets back a
short name, merge advice, a one sentence claim with drivers, search terms
for news velocity, expressions with roles, and plain invalidation lines.
Everything is validated in code. The theme becomes 'proposed': nothing is
researched until the operator adopts it, and its coins still need sign-off.

At most themes_daily_ai_cap drafts a day (UTC, default 3): past it the job
finishes with no call. The call is ledgered as kind 'theme', on the themes
stage's own budget.
"""
from __future__ import annotations

import json
import re
import time
import traceback
from typing import Any, Callable, Optional

from .. import db, live
from . import metrics as tm

VERSION = "theme-draft-v1"
DEFAULT_CAP = 3
MAX_NAME = 48
MAX_HEADLINES = 20
MAX_SHOVELS = 3
ROLES = ("leader", "catch_up", "shovel")
_ID = re.compile(r"^[a-z0-9][a-z0-9-]{0,80}$")
_DASHES = re.compile("[\u2012\u2013\u2014\u2015\u2212]")

SYSTEM = ("You name and frame crypto market themes from numbers computed in code and a few headlines. "
          "You never invent a number, a date or a coin id. You reply with one JSON object and nothing else. "
          "Never use an em dash or an en dash.")
SYSTEM_STOCKS = ("You name and frame US stock market themes from numbers computed in code and a few headlines. "
                 "You never invent a number, a date or a ticker. You write research notes, never advice: no buy or "
                 "sell wording. You reply with one JSON object and nothing else. Never use an em dash or an en dash.")
_TICKER = re.compile(r"^[A-Z][A-Z0-9]{0,5}([.-][A-Z]{1,2})?$")


def is_stocks(theme: dict) -> bool:
    return (theme.get("market") or "crypto") == "stocks"


def _stock_key(t: str) -> str:
    return "us:" + t.strip().upper().replace(".", "-")


def _clean_text(v: Any, limit: int) -> str:
    s = _DASHES.sub(",", str(v or "")).strip()
    s = re.sub(r"\s+", " ", s)
    return s[:limit].rstrip()


def daily_cap(conn) -> int:
    v = live._knob(conn, "themes_daily_ai_cap")
    try:
        n = int(v if v is not None else DEFAULT_CAP)
    except (TypeError, ValueError):
        n = DEFAULT_CAP
    return max(0, min(50, n))


def drafts_today(conn) -> int:
    """Drafts that made a model call today (UTC)."""
    row = conn.execute(
        """select count(*) as n from runs r join jobs j on j.id = r.job_id
           where j.kind = 'theme_draft' and r.prompt_version = %s
             and r.started_at >= (now() at time zone 'utc')::date at time zone 'utc'
             and coalesce((r.report->>'called')::boolean, false)""", (VERSION,)).fetchone()
    return int(row["n"] if row else 0)


# ---------------------------------------------------------------------------
# The prompt
# ---------------------------------------------------------------------------

def _num(v: Any, places: int = 1) -> str:
    try:
        f = float(v)
    except (TypeError, ValueError):
        return "n/a"
    if abs(f) >= 1e9:
        return f"{f / 1e9:.2f}B"
    if abs(f) >= 1e6:
        return f"{f / 1e6:.1f}M"
    return f"{f:.{places}f}"


def member_rows(conn, theme_id: str) -> list[dict]:
    """The members with their numbers against the theme's benchmark (rel_30d
    and rel_7d: against BTC for coins, SPY for stocks)."""
    rows = tm.members(conn, theme_id)
    out = []
    for m in rows:
        n = m.get("numbers") or {}
        stock = str(m["coingecko_id"]).startswith("us:")
        k = "spy" if stock else "btc"
        out.append({"coingecko_id": m["coingecko_id"], "symbol": m.get("symbol"), "name": m.get("name"),
                    "role": m["role"], "rank": m.get("rank"),
                    "rel_30d": n.get(f"rel_{k}_30d"), "rel_7d": n.get(f"rel_{k}_7d"),
                    f"rel_{k}_30d": n.get(f"rel_{k}_30d"), f"rel_{k}_7d": n.get(f"rel_{k}_7d"),
                    "vol_ratio": n.get("vol_ratio"), "corr_leader": n.get("corr_leader"),
                    "market_cap": n.get("market_cap"),
                    "volume_24h": n.get("dollar_volume_20d") if stock else n.get("volume_24h"),
                    "ticker": m["coingecko_id"][3:] if stock else None})
    return out


def other_candidates(conn, theme_id: str) -> list[dict]:
    return conn.execute(
        """select slug, name, category_ids from themes where id <> %s and status in ('candidate', 'proposed')
           order by first_detected_at desc limit 15""", (theme_id,)).fetchall()


def signals_of(conn, theme_id: str) -> list[dict]:
    return conn.execute(
        """select day::text as day, kind, key, score, evidence from theme_signals where theme_id = %s
           order by day desc, id desc limit 10""", (theme_id,)).fetchall()


def default_headlines(theme: dict, members: list[dict]) -> list[dict]:
    """Up to 20 headlines from Google News RSS (the thesis corpus's source)
    for the category's name and the top 3 coins. Free; a failure is no
    headlines, never a failed draft."""
    from ..facts.corpus import _google_news, _norm_title
    ev = theme.get("evidence") or {}
    if is_stocks(theme):
        queries = [f"{ev.get('etf_name') or theme['name']} stocks"]
        queries += [f"{m.get('name') or m.get('ticker') or m['coingecko_id']} stock" for m in members[:3]]
    else:
        queries = [f"{ev.get('category_name') or theme['name']} crypto"]
        queries += [f"{m.get('name') or m['coingecko_id']} crypto" for m in members[:3]]
    seen: set[str] = set()
    out: list[dict] = []
    for q in queries:
        try:
            arts = _google_news(q, [], [])
        except Exception:
            continue
        for a in arts:
            k = _norm_title(a.get("title") or "")
            if k and k not in seen:
                seen.add(k)
                out.append({"title": a.get("title"), "url": a.get("url"), "published": a.get("published"),
                            "source": a.get("source")})
    out.sort(key=lambda a: a.get("published") or "", reverse=True)
    return out[:MAX_HEADLINES]


def is_radar(theme: dict) -> bool:
    return theme.get("source") == "radar"


def radar_lines(theme: dict, watch: list[dict]) -> list[str]:
    """The trend radar's evidence and the code-built list of metrics a radar
    draft may watch (core/internal/themes/radar.go; worker.themes.conditions)."""
    ev = theme.get("evidence") or {}
    radar = ev.get("radar") or {}
    kind = "running now" if ev.get("radar_kind") == "now" else "early and unconfirmed"
    lines = [f"TREND RADAR (computed in code): seen on {ev.get('days_seen')} of the last 5 days, {kind}."]
    for sig in radar.get("signals") or []:
        lines.append(f"  {sig.get('label')}: {sig.get('line')}")
    lines.append("")
    lines.append("METRICS YOU MAY WATCH (choose 2 to 4 ids from this list only; the thresholds and claims are set in code):")
    for w in watch:
        lines.append(f"  {w['metric']}: {w['label']}, today {_num(w['today'], 2)}, 90 day mean {_num(w['mean_90d'], 2)}")
    if not watch:
        lines.append("  none has a reading yet; return an empty watch list")
    lines.append("")
    return lines


def build_stock_prompt(theme: dict, members: list[dict], signals: list[dict], headlines: list[dict],
                       others: list[dict], watch: Optional[list[dict]] = None) -> str:
    """The stock variant: the ETF is the yardstick, SPY the benchmark, members by ticker."""
    ev = theme.get("evidence") or {}
    etf = tm.etf_of(theme) or "none (an operator's theme)"
    lines = [f"A detector working only on numbers flagged a possible US stock market theme from the sector or "
             f"thematic ETF {etf} ({ev.get('etf_name') or theme['name']}) and its holdings.",
             f"Working name: {theme['name']}. Source: {theme['source']}. All returns are against SPY.",
             "", "DETECTOR EVIDENCE (computed in code):", json.dumps(ev, default=str, sort_keys=True)[:2500], ""]
    if is_radar(theme):
        lines += radar_lines(theme, watch or [])
    if signals:
        lines.append("SIGNALS THAT FIRED:")
        for x in signals:
            lines.append(f"  {x['day']} {x['kind']} {x['key']} score {_num(x.get('score'), 2)}: "
                         + json.dumps(x.get("evidence") or {}, default=str, sort_keys=True)[:300])
        lines.append("")
    lines.append("MEMBERS (ticker, name, role so far, 30d vs SPY %, 7d vs SPY %, dollar volume 5d/21d, "
                 "correlation to the leader, market cap, 20 day dollar volume):")
    for m in members[:25]:
        lines.append(f"  {m.get('ticker') or m['coingecko_id']} {m.get('name') or ''} {m['role']} {_num(m.get('rel_30d'))} "
                     f"{_num(m.get('rel_7d'))} {_num(m.get('vol_ratio'), 2)} {_num(m.get('corr_leader'), 2)} "
                     f"{_num(m.get('market_cap'))} {_num(m.get('volume_24h'))}")
    lines.append("")
    if others:
        lines.append("OTHER CANDIDATE THEMES (merge only with the same narrative):")
        for o in others:
            lines.append(f"  {o['slug']}: {o['name']} [{', '.join(o.get('category_ids') or [])}]")
        lines.append("")
    lines.append(f"HEADLINES ({len(headlines)}, newest first):")
    for h in headlines[:MAX_HEADLINES]:
        lines.append(f"  {str(h.get('published') or '')[:10]} {h.get('source') or ''}: {h.get('title')}")
    if not headlines:
        lines.append("  none could be read; say the claim is unconfirmed by news")
    lines += ["", "Return exactly this JSON object:",
              "{", f'  "name": "a short plain name for the theme, at most {MAX_NAME} characters, such as AI power demand",',
              '  "merge": ["category ids (etf:XXX) from the lists above that are the same theme"],',
              '  "claim": "one sentence: what is re-rating against SPY and why",',
              '  "drivers": ["2 to 5 short drivers, each tied to a headline or a number above"],',
              '  "search_terms": ["1 to 6 news search terms that track this theme"],',
              '  "expressions": [{"ticker": "a US ticker", "role": "leader | catch_up | shovel", "why": "one line"}],',
              '  "invalidation": ["2 to 5 plain sentences: what would mean the theme is over"]'
              + (',\n  "watch": ["2 to 4 metric ids from METRICS YOU MAY WATCH"]' if is_radar(theme) else ""),
              "}",
              ("Every expression, a shovel too, must be one of the members above. " if is_radar(theme) else "") +
              "Rules: a leader or catch_up must be one of the members above, by its ticker. A shovel is a US listed "
              "company the theme runs through (a supplier, a service, equipment), named by its ticker, at most 3, only "
              "when you are confident of the ticker, never an ETF or a fund. Use only numbers given above. This is a "
              "research note: no buy or sell wording. No em dash or en dash."]
    return "\n".join(lines)


def build_prompt(theme: dict, members: list[dict], signals: list[dict], headlines: list[dict],
                 others: list[dict], watch: Optional[list[dict]] = None) -> str:
    if is_stocks(theme):
        return build_stock_prompt(theme, members, signals, headlines, others, watch)
    ev = theme.get("evidence") or {}
    lines = [f"A detector working only on numbers flagged a possible crypto market theme from CoinGecko "
             f"categories {', '.join(theme.get('category_ids') or []) or 'none (a co-movement cluster)'}.",
             f"Working name: {theme['name']}. Source: {theme['source']}. All returns are against BTC.",
             "", "DETECTOR EVIDENCE (computed in code):", json.dumps(ev, default=str, sort_keys=True)[:2500], ""]
    if is_radar(theme):
        lines += radar_lines(theme, watch or [])
    if signals:
        lines.append("SIGNALS THAT FIRED:")
        for s in signals:
            lines.append(f"  {s['day']} {s['kind']} {s['key']} score {_num(s.get('score'), 2)}: "
                         + json.dumps(s.get("evidence") or {}, default=str, sort_keys=True)[:300])
        lines.append("")
    lines.append("MEMBERS (coingecko_id, symbol, role so far, 30d vs BTC %, 7d vs BTC %, volume 7d/30d, "
                 "correlation to the leader, market cap, 24h volume):")
    for m in members[:25]:
        lines.append(f"  {m['coingecko_id']} {m.get('symbol') or ''} {m['role']} {_num(m.get('rel_btc_30d'))} "
                     f"{_num(m.get('rel_btc_7d'))} {_num(m.get('vol_ratio'), 2)} {_num(m.get('corr_leader'), 2)} "
                     f"{_num(m.get('market_cap'))} {_num(m.get('volume_24h'))}")
    lines.append("")
    if others:
        lines.append("OTHER CANDIDATE THEMES (merge only with the same narrative):")
        for o in others:
            lines.append(f"  {o['slug']}: {o['name']} [{', '.join(o.get('category_ids') or [])}]")
        lines.append("")
    lines.append(f"HEADLINES ({len(headlines)}, newest first):")
    for h in headlines[:MAX_HEADLINES]:
        lines.append(f"  {str(h.get('published') or '')[:10]} {h.get('source') or ''}: {h.get('title')}")
    if not headlines:
        lines.append("  none could be read; say the claim is unconfirmed by news")
    lines += ["", "Return exactly this JSON object:",
              "{", f'  "name": "a short plain name for the theme, at most {MAX_NAME} characters, such as Privacy re-rating",',
              '  "merge": ["CoinGecko category ids from the lists above that are the same theme"],',
              '  "claim": "one sentence: what is re-rating against BTC and why",',
              '  "drivers": ["2 to 5 short drivers, each tied to a headline or a number above"],',
              '  "search_terms": ["1 to 6 news search terms that track this theme"],',
              '  "expressions": [{"coingecko_id": "an id", "symbol": "SYM", "role": "leader | catch_up | shovel", '
              '"why": "one line"}],',
              '  "invalidation": ["2 to 5 plain sentences: what would mean the theme is over"]'
              + (',\n  "watch": ["2 to 4 metric ids from METRICS YOU MAY WATCH"]' if is_radar(theme) else ""),
              "}",
              ("Every expression, a shovel too, must be one of the members above. " if is_radar(theme) else "") +
              "Rules: a leader or catch_up must be one of the members above. A shovel is a venue, rail or "
              "infrastructure coin the theme flows through, named by its CoinGecko id, at most 3, and only when "
              "you are confident of the id. Use only numbers given above. No em dash or en dash."]
    return "\n".join(lines)


# ---------------------------------------------------------------------------
# Validation, in code
# ---------------------------------------------------------------------------

YARDSTICKS = {"SPY", "QQQ"}


def validate(obj: Any, members: list[dict], known_categories: set[str], market: str = "crypto",
             closed: bool = False, watch_ids: Optional[set[str]] = None) -> tuple[Optional[dict], list[str]]:
    """The cleaned draft, or None with the offences. Lenient on extras
    (dropped with a note), strict on what the page and the feed rely on."""
    offences: list[str] = []
    if not isinstance(obj, dict):
        return None, ["the reply was not a JSON object"]
    name = _clean_text(obj.get("name"), 200)
    if not name:
        offences.append("name is empty")
    elif len(name) > MAX_NAME:
        offences.append(f"name is {len(name)} characters, at most {MAX_NAME}")
    claim = _clean_text(obj.get("claim"), 400)
    if not claim:
        offences.append("claim is empty")
    drivers = [_clean_text(d, 240) for d in (obj.get("drivers") or []) if _clean_text(d, 240)] \
        if isinstance(obj.get("drivers"), list) else []
    if not 2 <= len(drivers) <= 5:
        offences.append(f"{len(drivers)} drivers, it needs 2 to 5")
    terms = [_clean_text(t, 60) for t in (obj.get("search_terms") or []) if _clean_text(t, 60)] \
        if isinstance(obj.get("search_terms"), list) else []
    if not 1 <= len(terms) <= 6:
        offences.append(f"{len(terms)} search terms, it needs 1 to 6")
    inval = [_clean_text(t, 240) for t in (obj.get("invalidation") or []) if _clean_text(t, 240)] \
        if isinstance(obj.get("invalidation"), list) else []
    if not 2 <= len(inval) <= 5:
        offences.append(f"{len(inval)} invalidation lines, it needs 2 to 5")
    member_ids = {m["coingecko_id"] for m in members}
    merge = [c for c in (obj.get("merge") or []) if isinstance(c, str) and c in known_categories] \
        if isinstance(obj.get("merge"), list) else []
    notes: list[str] = []
    expressions: list[dict] = []
    shovels = 0
    stocks = market == "stocks"
    for e in obj.get("expressions") or [] if isinstance(obj.get("expressions"), list) else []:
        if not isinstance(e, dict):
            continue
        role = str(e.get("role") or "").strip().lower().replace("-", "_").replace(" ", "_")
        if stocks:
            raw = str(e.get("ticker") or e.get("symbol") or e.get("coingecko_id") or "").strip().upper()
            raw = raw[3:] if raw.startswith("US:") else raw.lstrip("$")
            if role not in ROLES or not _TICKER.match(raw):
                notes.append(f"dropped expression {raw or '?'} ({role or 'no role'})")
                continue
            if raw in YARDSTICKS or raw in known_etfs():
                notes.append(f"dropped {role} {raw}: an ETF, not a company")
                continue
            cid = _stock_key(raw)
            e = {**e, "symbol": raw}
        else:
            cid = str(e.get("coingecko_id") or "").strip().lower()
            if role not in ROLES or not _ID.match(cid):
                notes.append(f"dropped expression {cid or '?'} ({role or 'no role'})")
                continue
        if (role in ("leader", "catch_up") or closed) and cid not in member_ids:
            notes.append(f"dropped {role} {cid}: not a member")
            continue
        if role == "shovel":
            if shovels >= MAX_SHOVELS:
                notes.append(f"dropped shovel {cid}: at most {MAX_SHOVELS}")
                continue
            shovels += 1
        expressions.append({"coingecko_id": cid, "symbol": _clean_text(e.get("symbol"), 16).upper() or None,
                            "role": role, "why": _clean_text(e.get("why"), 200)})
    watch: list[str] = []
    if watch_ids is not None:
        for w in obj.get("watch") or [] if isinstance(obj.get("watch"), list) else []:
            w = str(w or "").strip()
            if w in watch_ids and w not in watch:
                watch.append(w)
            elif w:
                notes.append(f"dropped watch metric {w}: not on the list built in code")
        watch = watch[:4]
    if offences:
        return None, offences
    out = {"name": name, "merge": sorted(set(merge)), "claim": claim, "drivers": drivers, "search_terms": terms,
           "expressions": expressions, "invalidation": inval, "notes": notes}
    if watch_ids is not None:
        out["watch"] = watch
    return out, []


def known_etfs() -> set[str]:
    """The curated yardstick ETFs (core/internal/themes/universe.go), which
    are never members."""
    return {"XLK", "XLE", "XLU", "XLF", "XLV", "XLI", "XLB", "XLP", "XLY", "XLC", "XLRE", "SMH", "IGV", "CIBR", "QTUM",
            "URA", "TAN", "GRID", "ITA", "XBI", "COPX", "GDX", "LIT", "XOP", "KRE", "XHB", "JETS", "PAVE", "KWEB", "WGMI"}


# ---------------------------------------------------------------------------
# Writing it down
# ---------------------------------------------------------------------------

def apply(conn, theme: dict, draft: dict, model: Optional[str]) -> dict:
    """Name, draft, terms, merged categories, status proposed, the drafted
    event, the shovels, and merged candidates dismissed. One transaction."""
    operator = theme.get("created_by") == "operator"
    name = theme["name"] if operator else draft["name"]
    stored = {**draft, "model": model, "at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime())}
    merged: list[str] = []
    added: list[str] = []
    with conn.transaction():
        cats = sorted(set(theme.get("category_ids") or []) | set(draft["merge"]))
        conn.execute(
            """update themes set name = %s, draft = %s, drafted_at = now(), search_terms = %s, category_ids = %s,
                      status = case when status = 'candidate' then 'proposed' else status end,
                      status_at = case when status = 'candidate' then now() else status_at end,
                      status_reason = case when status = 'candidate' then 'drafted' else status_reason end
               where id = %s""",
            (name, json.dumps(stored), draft["search_terms"], cats, theme["id"]))
        if name != theme["name"]:
            conn.execute("update subjects set name = %s, updated_at = now() where id = %s and kind = 'theme'",
                         (name, theme["subject_id"]))
        for e in draft["expressions"]:
            if e["role"] != "shovel":
                continue
            row = conn.execute(
                """insert into theme_members (theme_id, coingecko_id, symbol, role, set_by, reason, numbers)
                   values (%s, %s, %s, 'shovel', 'draft', %s, '{"unverified": true}')
                   on conflict (theme_id, coingecko_id) do nothing returning coingecko_id""",
                (theme["id"], e["coingecko_id"], e["symbol"], e["why"] or None)).fetchone()
            if row:
                added.append(e["coingecko_id"])
        if draft["merge"]:
            for o in conn.execute(
                    """update themes set status = 'dismissed', status_at = now(), status_reason = %s
                       where id <> %s and status = 'candidate' and category_ids && %s returning id::text, slug""",
                    (f"merged into {theme['slug']}", theme["id"], draft["merge"])).fetchall():
                merged.append(o["slug"])
                conn.execute("insert into theme_event (theme_id, kind, detail) values (%s, 'merged', %s)",
                             (o["id"], json.dumps({"into": theme["slug"], "into_id": theme["id"]})))
        conn.execute("insert into theme_event (theme_id, kind, detail) values (%s, 'drafted', %s)",
                     (theme["id"], json.dumps({"name": name, "claim": draft["claim"], "shovels": added,
                                               "merged": merged, "model": model})))
    line = f"Drafted a possible {'stock ' if is_stocks(theme) else ''}theme: {name}. {draft['claim']}"
    db.emit(conn, "theme.drafted", "theme", theme["id"], {"line": line, "theme": name, "theme_id": theme["id"]},
            actor="Themes", verb="proposed")
    return {"name": name, "shovels_added": added, "merged": merged}


# ---------------------------------------------------------------------------
# The job
# ---------------------------------------------------------------------------

def _subject(job: dict) -> dict:
    s = job.get("subject")
    if isinstance(s, str):
        s = json.loads(s or "{}")
    return s or {}


def run_theme_draft(conn, job: dict, *, caller=None,
                    headlines: Optional[Callable[[dict, list], list]] = None) -> dict:
    """Run one theme_draft job end to end. `caller` and `headlines` are
    injectable (tests); by default the bound policy's classify model and
    Google News RSS."""
    from ..loops import ledger_sink
    from ..models import ProviderUnavailable, is_provider_outage

    s = _subject(job)
    theme = tm.theme_by_id(conn, s.get("theme_id")) if s.get("theme_id") else None
    if theme is None:
        conn.execute("update jobs set status = 'failed', finished_at = now(), error = %s where id = %s",
                     ("theme_draft: no theme with that id", job["id"]))
        return {"ok": False, "error": "no theme"}
    if theme["status"] not in ("candidate", "proposed") or (theme["status"] == "proposed" and theme.get("draft")):
        run_id = db.start_run(conn, job["id"], "none", VERSION, theme["subject_id"])
        why = f"theme is {theme['status']} and already drafted; nothing to do"
        db.finish_run(conn, run_id, job["id"], "done", [], 0, {"called": False, "reason": why}, None, job_status="done")
        return {"ok": True, "called": False, "reason": why}

    cap, used = daily_cap(conn), drafts_today(conn)
    if used >= cap:
        run_id = db.start_run(conn, job["id"], "none", VERSION, theme["subject_id"])
        why = f"the daily cap of {cap} theme drafts is reached ({used} today); no AI call made"
        db.finish_run(conn, run_id, job["id"], "done", [], 0, {"called": False, "reason": why, "cap": cap}, None,
                      job_status="done")
        return {"ok": True, "called": False, "reason": why}

    if caller is None:
        from ..thesis.llm import Caller
        caller = Caller(conn)
    members = member_rows(conn, theme["id"])
    others = other_candidates(conn, theme["id"])
    known = set(theme.get("category_ids") or [])
    for o in others:
        known.update(o.get("category_ids") or [])
    try:
        heads = (headlines or default_headlines)(theme, members)
    except Exception:
        heads = []
    watch: list[dict] = []
    if is_radar(theme):
        from . import conditions as tc
        try:
            watch = tc.watchable(conn, theme)
        except Exception as exc:  # no history yet: the draft watches nothing, the build writes the conditions
            print(f"theme draft {theme['slug']}: watch list: {type(exc).__name__}: {exc}", flush=True)
    prompt = build_prompt(theme, members, signals_of(conn, theme["id"]), heads, others, watch)
    system = SYSTEM_STOCKS if is_stocks(theme) else SYSTEM
    model = caller.models("classify") or "none"
    run_id = db.start_run(conn, job["id"], model, VERSION, theme["subject_id"])
    started = time.time()
    try:
        with ledger_sink(conn, run_id, "theme"):
            obj = caller.json("classify", system, prompt, max_tokens=1500, label=f"theme draft {theme['slug']}")
        draft, offences = validate(obj, members, known, theme.get("market") or "crypto", closed=is_radar(theme),
                                   watch_ids={w["metric"] for w in watch} if is_radar(theme) else None)
        if draft is not None and is_radar(theme):
            from . import conditions as tc
            chosen = draft.get("watch") or [w["metric"] for w in watch]
            kept, refused = tc.conditions_for(conn, theme, chosen) if chosen else ([], [])
            draft["conditions"], draft["refused_conditions"] = kept, refused
        if draft is None:
            err = "the draft failed validation: " + "; ".join(offences)
            db.finish_run(conn, run_id, job["id"], "failed", caller.rows, len(caller.rows) or 1,
                          {"called": True, "offences": offences}, err[:500], job_status="failed")
            return {"ok": False, "called": True, "offences": offences}
        out = apply(conn, theme, draft, model)
        report = {"called": True, "draft": draft, "headlines": len(heads), "seconds": round(time.time() - started, 1), **out}
        db.finish_run(conn, run_id, job["id"], "done", caller.rows, len(caller.rows) or 1, report, None, job_status="done")
        return {"ok": True, **report}
    except ProviderUnavailable as exc:
        db.finish_run(conn, run_id, job["id"], "failed", caller.rows, len(caller.rows) or 1, None, str(exc)[:500], job_status=None)
        db.requeue_job(conn, job["id"], 20, f"waiting: {exc}"[:500])
        return {"ok": False, "error": str(exc)}
    except Exception as exc:
        err = f"{type(exc).__name__}: {exc}"[:500]
        traceback.print_exc()
        if is_provider_outage(err):
            db.finish_run(conn, run_id, job["id"], "failed", caller.rows, len(caller.rows) or 1, None, err, job_status=None)
            db.requeue_job(conn, job["id"], 20, "waiting: provider outage")
        else:
            db.finish_run(conn, run_id, job["id"], "failed", caller.rows, len(caller.rows) or 1,
                          {"called": True}, err, job_status="failed")
        return {"ok": False, "error": err}
