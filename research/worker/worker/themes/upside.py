"""theme_upside: the best upside now in one adopted theme (migration 0059),
as a recommendation.

Once a day, after the theme review, the core queues one job per adopted
theme. This job:

1. ranks every member in code, each signal shown with its figure:
   catch-up      how far the member trails the theme's median strength while
                 the basket is up (room to catch up)
   trend         whether its strength is improving: the last 7 days against
                 its 30 day pace
   participation up against the benchmark over 30 days, and volume against
                 its month
   base rate     the analogues: how setups like its own resolved over 30
                 days, with n (worker.history.analogues)
   valuation     the value gap of its newest report, when there is one
   liquidity     floors on market cap and traded volume; a member below them
                 is ranked but never picked
   safety        the gate's screen: a member the gate dropped or failed is
                 ranked but never picked
2. picks the best one, and a second when it scores within 5 points;
3. makes one cheap AI call (the classify tier, the Themes budget) for the
   reasoning: the bull case with a catalyst and a horizon, the risks, and
   what would invalidate it. At most one call per theme per UTC day.

Nothing is bought or queued: the theme page offers Add to paper book (you
choose quantity and price), Research this and Add to watchlist. When the
top pick changes, the event theme.upside raises a worth knowing
notification in the core."""
from __future__ import annotations

import json
import time
import traceback
from datetime import date, datetime, timezone
from statistics import median
from typing import Any, Optional

from .. import db
from ..history import analogues, series as ser
from ..review import clean
from ..review_check import dated

VERSION = "theme-upside-v1"
PICK_TOKENS = 1100
SECOND_WITHIN = 5.0
BASE_RATE_FULL_N = 30
FLOORS = {"crypto": {"market_cap": 20e6, "volume": 1e6}, "stocks": {"market_cap": 300e6, "volume": 5e6}}
WEIGHTS = {"base_rate": 0.30, "trend": 0.20, "catch_up": 0.15, "valuation": 0.15, "participation": 0.10, "liquidity": 0.10}

SYSTEM = ("You explain, from figures computed in code, why one member of a market theme has the best expected upside "
          "among its peers right now, and what could go wrong. You never invent a number, a date, an event, a coin, a "
          "ticker or a source: you use only what you are given. A catalyst must come from the facts given; when they "
          "hold no dated event, say so in its when field. You reply with one JSON object and nothing else. Never use an "
          "em dash or an en dash.")


def _clamp(x: Optional[float]) -> float:
    if x is None:
        return 0.5
    return max(0.0, min(1.0, x))


def _num(v: Any) -> Optional[float]:
    try:
        return float(v)
    except (TypeError, ValueError):
        return None


def load_theme(conn, theme_id: str) -> Optional[dict]:
    return conn.execute(
        """select t.id::text as id, t.name, t.market, t.status, t.adopted_at, t.benchmark, t.subject_id::text as subject_id, t.draft,
                  (select i.stage from theme_review_items i where i.theme_id = t.id order by i.created_at desc limit 1) as stage,
                  (select i.facts from theme_review_items i where i.theme_id = t.id order by i.created_at desc limit 1) as facts,
                  (select i.changes from theme_review_items i where i.theme_id = t.id order by i.created_at desc limit 1) as changes
           from themes t where t.id = %s""", (theme_id,)).fetchone()


def members_of(conn, theme_id: str) -> list[dict]:
    return conn.execute(
        """select m.coingecko_id, coalesce(m.symbol, '') as symbol, coalesce(m.name, '') as name, m.role, m.numbers,
                  coalesce(m.subject_id::text, (select s.id::text from subjects s where (s.kind = 'coin' and s.identifier = m.coingecko_id)
                       or (s.kind = 'stock' and m.coingecko_id = 'us:' || upper(s.identifier)) order by s.created_at limit 1)) as subject_id
           from theme_members m where m.theme_id = %s and m.removed_at is null and m.role <> 'excluded'
           order by m.coingecko_id""", (theme_id,)).fetchall()


def _report(conn, subject_id: Optional[str]) -> Optional[dict]:
    if not subject_id:
        return None
    return conn.execute(
        """select r.id::text as id, r.created_at, r.direction, r.value_word, r.value_gap_pct, r.summary,
                  r.valuation->'catalysts' as catalysts
           from reports r where r.subject_id = %s order by r.created_at desc limit 1""", (subject_id,)).fetchone()


def _safety(conn, subject_id: Optional[str]) -> tuple[bool, str]:
    """The gate's screen for a member: a member the gate failed or dropped is
    never picked. A coin with no candidate record was never screened, which
    is said, not counted against it (the on-chain safety check applies to
    Solana tokens only)."""
    if not subject_id:
        return True, "not screened (no record yet)"
    row = conn.execute(
        """select c.status, c.gate_passed from candidates c where c.subject_id = %s order by c.last_seen desc nulls last limit 1""",
        (subject_id,)).fetchone()
    status = conn.execute("select status from subjects where id = %s", (subject_id,)).fetchone()
    if status and status["status"] == "dropped":
        return False, "dropped by Mandate"
    if row and row.get("gate_passed") is False:
        return False, "failed the code gate"
    if row:
        return True, "passed the code gate"
    return True, "not screened (no candidate record)"


def keys_for(m: dict) -> ser.Keys:
    cg = m["coingecko_id"]
    stock = cg.startswith("us:")
    return ser.Keys(m.get("subject_id") or "", "stock" if stock else "coin", cg[3:] if stock else cg, m.get("name") or "",
                    m.get("symbol") or "", None if stock else cg, None)


def rank(conn, theme: dict, members: list[dict], today: date) -> list[dict]:
    """Every member with its signals, figures and score, best first."""
    market = theme.get("market") or "crypto"
    facts = theme.get("facts") or {}
    if isinstance(facts, str):
        facts = json.loads(facts or "{}")
    basket = _num(facts.get("basket_30d"))
    rel_key = "rel_spy" if market == "stocks" else "rel_btc"
    rows = []
    for m in members:
        nums = m.get("numbers") or {}
        if isinstance(nums, str):
            nums = json.loads(nums or "{}")
        rows.append({"m": m, "nums": nums, "rel30": _num(nums.get(f"{rel_key}_30d")), "rel7": _num(nums.get(f"{rel_key}_7d"))})
    rels = [r["rel30"] for r in rows if r["rel30"] is not None]
    med = median(rels) if rels else None
    cache: dict = {}
    floors = FLOORS["stocks" if market == "stocks" else "crypto"]
    out = []
    for r in rows:
        m, nums, rel30, rel7 = r["m"], r["nums"], r["rel30"], r["rel7"]
        sig: dict[str, float] = {}
        fig: dict[str, Any] = {"rel_30d": rel30, "rel_7d": rel7, "vol_ratio": _num(nums.get("vol_ratio")),
                               "market_cap": _num(nums.get("market_cap")),
                               "volume": _num(nums.get("volume_24h") if market != "stocks" else nums.get("dollar_volume_20d")),
                               "theme_median_30d": med, "basket_30d": basket}
        sig["catch_up"] = _clamp((med - rel30) / 25) if (basket is not None and basket > 0 and med is not None and rel30 is not None) else 0.0
        sig["trend"] = _clamp((rel7 - rel30 * 7 / 30 + 10) / 20) if (rel7 is not None and rel30 is not None) else 0.5
        vr = fig["vol_ratio"]
        sig["participation"] = 0.5 * (1.0 if (rel30 or 0) > 0 else 0.0) + 0.5 * (_clamp((vr - 0.7) / 0.8) if vr is not None else 0.5)
        try:
            res = analogues.for_keys(conn, keys_for(m), today, cache)
        except Exception as exc:  # a base rate is a signal, not a reason to fail the pass
            print(f"theme upside: analogues for {m['coingecko_id']}: {exc!r}", flush=True)
            res = None
        sp = (res.forward.get(30) if res else None) or {"n": 0}
        if sp["n"] >= analogues.MIN_N:
            raw = 0.5 * _clamp((sp["median"] + 15) / 30) + 0.5 * sp["above_15"]
            # a small sample moves the signal less: full weight from 30 matches
            sig["base_rate"] = 0.5 + (raw - 0.5) * min(1.0, sp["n"] / BASE_RATE_FULL_N)
            fig.update(base_median_30d=round(sp["median"], 1), base_above_15=round(sp["above_15"], 2), base_n=sp["n"])
        else:
            sig["base_rate"] = 0.5
            fig.update(base_median_30d=None, base_n=sp["n"])
        rep = _report(conn, m.get("subject_id"))
        gap = _num(rep.get("value_gap_pct")) if rep else None
        sig["valuation"] = _clamp((gap + 30) / 60) if gap is not None else 0.5
        fig.update(value_gap_pct=gap, value_word=(rep or {}).get("value_word"), report_day=str((rep or {}).get("created_at") or "")[:10] or None)
        cap, vol = fig["market_cap"], fig["volume"]
        liquid = (cap or 0) >= floors["market_cap"] and (vol or 0) >= floors["volume"]
        sig["liquidity"] = 1.0 if liquid else 0.0
        safe, safety = _safety(conn, m.get("subject_id"))
        score = round(100 * sum(WEIGHTS[k] * sig[k] for k in WEIGHTS), 1)
        out.append({"coingecko_id": m["coingecko_id"], "symbol": (m.get("symbol") or "").upper(), "name": m.get("name"),
                    "subject_id": m.get("subject_id"), "role": m.get("role"), "score": score,
                    "signals": {k: round(v, 3) for k, v in sig.items()}, "figures": fig, "liquid": liquid,
                    "safe": safe, "safety": safety, "eligible": liquid and safe, "report_id": (rep or {}).get("id"),
                    "catalysts": [str(c)[:200] for c in ((rep or {}).get("catalysts") or [])][:4] if rep else []})
    out.sort(key=lambda x: (-x["eligible"], -x["score"], x["coingecko_id"]))
    return out


def choose(ranked: list[dict]) -> list[dict]:
    eligible = [r for r in ranked if r["eligible"]]
    if not eligible:
        return []
    picks = [eligible[0]]
    if len(eligible) > 1 and eligible[0]["score"] - eligible[1]["score"] <= SECOND_WITHIN:
        picks.append(eligible[1])
    return picks


def ensure_subject(conn, pick: dict) -> str:
    """A pick the console can act on needs a subject: found by its coin id
    or ticker, else made (status candidate, as a list add makes one)."""
    if pick.get("subject_id"):
        return pick["subject_id"]
    cg = pick["coingecko_id"]
    kind, ident = ("stock", cg[3:]) if cg.startswith("us:") else ("coin", cg)
    row = conn.execute("select id::text from subjects where kind = %s and identifier = %s order by created_at limit 1", (kind, ident)).fetchone()
    if row:
        return row["id"]
    return conn.execute("""insert into subjects (kind, identifier, name, symbol, status) values (%s, %s, %s, %s, 'candidate')
                           returning id::text""", (kind, ident, pick.get("name") or pick.get("symbol") or ident, pick.get("symbol") or None)).fetchone()["id"]


def _f(v: Any, unit: str = "", places: int = 1) -> str:
    if v is None:
        return "n/a"
    if unit == "%":
        return f"{v:+.{places}f}%"
    if unit == "pts":
        return f"{v:+.{places}f} pts"
    if unit == "$":
        return f"${v / 1e6:,.1f}M" if abs(v) < 1e9 else f"${v / 1e9:,.2f}B"
    return f"{v:.{places}f}"


def prompt(theme: dict, ranked: list[dict], picks: list[dict]) -> str:
    bench = "SPY" if theme.get("market") == "stocks" else (theme.get("benchmark") or "BTC")
    draft = theme.get("draft") or {}
    if isinstance(draft, str):
        draft = json.loads(draft or "{}")
    changes = theme.get("changes") or []
    if isinstance(changes, str):
        changes = json.loads(changes or "[]")
    f0 = (picks[0]["figures"] if picks else {})
    lines = [f"THEME: {theme['name']} ({theme.get('market') or 'crypto'}), stage {theme.get('stage') or 'not reviewed'}, "
             f"basket {_f(f0.get('basket_30d'), '%')} against {bench} over 30 days, member median {_f(f0.get('theme_median_30d'), 'pts')}.",
             "THESIS DRIVERS: " + "; ".join(str(d) for d in (draft.get("drivers") or [])[:5]) if draft.get("drivers") else "THESIS DRIVERS: none stored.",
             "WHAT CHANGED TODAY: " + "; ".join(str(c.get("line")) for c in changes[:5] if isinstance(c, dict)) if changes else "WHAT CHANGED TODAY: nothing recorded."]
    lines.append("")
    lines.append("RANKED BY CODE (best first; score 0 to 100 from the weights " +
                 ", ".join(f"{k} {int(w * 100)}%" for k, w in WEIGHTS.items()) + "):")
    for r in ranked[:6]:
        f = r["figures"]
        lines.append(f"  {r['symbol'] or r['coingecko_id']} score {r['score']}: 30 days {_f(f['rel_30d'], 'pts')} against {bench}, 7 days "
                     f"{_f(f['rel_7d'], 'pts')}, volume {_f(f['vol_ratio'])}x its month, market cap {_f(f['market_cap'], '$')}; base rate "
                     + (f"median {_f(f.get('base_median_30d'), '%')} over 30 days, above +15% in {int((f.get('base_above_15') or 0) * 100)}% (n={f.get('base_n')})"
                        if f.get("base_median_30d") is not None else f"too few comparable setups (n={f.get('base_n')})")
                     + (f"; report {f['report_day']} value gap {_f(f['value_gap_pct'], '%')} ({f.get('value_word')})" if f.get("value_gap_pct") is not None else "; no report")
                     + ("" if r["eligible"] else f"; NOT ELIGIBLE: {'below the liquidity floors' if not r['liquid'] else r['safety']}"))
    lines.append("")
    lines.append("THE PICKS, chosen in code: " + ", ".join(p["symbol"] or p["coingecko_id"] for p in picks))
    for p in picks:
        if p["catalysts"]:
            lines.append(f"  Catalysts its newest report named for {p['symbol']}: " + "; ".join(p["catalysts"]))
        else:
            lines.append(f"  No stored report names a catalyst for {p['symbol']}.")
    lines += ["", "Return exactly this JSON object:",
              '{"picks": [{"coingecko_id": "the pick\'s id as given", "bull_case": "two sentences: why this member has the most room '
              'to rise among its peers, from the figures above", "catalyst": {"event": "what would bring it about, from the facts given", '
              '"when": "a date, month or quarter from the facts, or \'no dated catalyst in the stored facts\'"}, "horizon_days": 30, '
              '"risks": ["up to three, each one sentence"], "invalidation": "the one observable fact that would drop the pick"}]}',
              "Rules: one entry per pick, in the order given; only the facts above; never advice to the reader, describe the case; "
              "no em dash or en dash."]
    return "\n".join(lines)


def validate(obj: Any, picks: list[dict]) -> tuple[Optional[list[dict]], list[str]]:
    if not isinstance(obj, dict) or not isinstance(obj.get("picks"), list):
        return None, ["the reply has no picks list"]
    want = [p["coingecko_id"] for p in picks]
    got = {str(x.get("coingecko_id")): x for x in obj["picks"] if isinstance(x, dict)}
    out, bad = [], []
    for cg in want:
        x = got.get(cg)
        if not x:
            bad.append(f"no reasoning for {cg}")
            continue
        cat = x.get("catalyst") if isinstance(x.get("catalyst"), dict) else {}
        when = clean(cat.get("when"), 80) or "no dated catalyst in the stored facts"
        try:
            horizon = max(1, min(365, int(x.get("horizon_days") or 30)))
        except (TypeError, ValueError):
            horizon = 30
        item = {"coingecko_id": cg, "bull_case": clean(x.get("bull_case"), 420),
                "catalyst": {"event": clean(cat.get("event"), 200), "when": when, "dated": dated(when)},
                "horizon_days": horizon, "risks": [clean(r, 220) for r in (x.get("risks") or [])[:3] if str(r).strip()],
                "invalidation": clean(x.get("invalidation"), 240)}
        if not item["bull_case"] or not item["catalyst"]["event"] or not item["invalidation"]:
            bad.append(f"{cg}: bull_case, catalyst event and invalidation are required")
            continue
        out.append(item)
    return (out if out and not bad else None), bad


def _subject(job: dict) -> dict:
    s = job.get("subject")
    if isinstance(s, str):
        s = json.loads(s or "{}")
    return s or {}


def calls_today(conn, theme_id: str) -> int:
    row = conn.execute(
        """select count(*) as n from runs r join jobs j on j.id = r.job_id
           where j.kind = 'theme_upside' and r.prompt_version = %s and r.report->>'theme_id' = %s
             and r.started_at >= (now() at time zone 'utc')::date at time zone 'utc'
             and coalesce((r.report->>'called')::boolean, false)""", (VERSION, theme_id)).fetchone()
    return int(row["n"] if row else 0)


def run_theme_upside(conn, job: dict, *, caller=None, today: Optional[date] = None) -> dict:
    """Run one theme_upside job end to end; returns what it did."""
    from ..loops import ledger_sink
    from ..models import ProviderUnavailable, is_provider_outage

    s = _subject(job)
    today = today or datetime.now(timezone.utc).date()
    theme = load_theme(conn, s.get("theme_id") or "") if s.get("theme_id") else None
    if theme is None:
        conn.execute("update jobs set status = 'failed', finished_at = now(), error = %s where id = %s",
                     ("theme_upside: no theme with that id", job["id"]))
        return {"ok": False, "error": "no theme"}

    def finish(status: str, rows: list, report: dict, err: Optional[str] = None, model: str = "none") -> None:
        run_id = db.start_run(conn, job["id"], model, VERSION, theme["subject_id"])
        db.finish_run(conn, run_id, job["id"], status, rows, len(rows) or 1, {"theme_id": theme["id"], **report}, err,
                      job_status="done" if status == "done" else "failed")

    if not theme.get("adopted_at") or theme.get("status") not in ("active", "weakening"):
        finish("done", [], {"called": False, "reason": "the theme is not adopted"})
        return {"ok": True, "called": False}
    members = members_of(conn, theme["id"])
    ranked = rank(conn, theme, members, today)
    picks = choose(ranked)
    for p in picks:
        p["subject_id"] = ensure_subject(conn, p)
    prev = conn.execute("""select picks->0->>'coingecko_id' as top from theme_upside_picks where theme_id = %s and day < %s
                           order by day desc limit 1""", (theme["id"], today)).fetchone()
    previous_top = prev["top"] if prev else None
    same_day = conn.execute("""select picks->0->>'coingecko_id' as top from theme_upside_picks where theme_id = %s and day = %s""",
                            (theme["id"], today)).fetchone()
    told = same_day["top"] if same_day else previous_top  # what the operator was last told
    row = conn.execute(
        """insert into theme_upside_picks (theme_id, day, status, ranked, picks, previous_top, job_id)
           values (%s, %s, 'ranked', %s, %s, %s, %s)
           on conflict (theme_id, day) do update set ranked = excluded.ranked, picks = excluded.picks, job_id = excluded.job_id,
                previous_top = excluded.previous_top, status = case when theme_upside_picks.status = 'reasoned'
                     and theme_upside_picks.picks->0->>'coingecko_id' = excluded.picks->0->>'coingecko_id' then 'reasoned' else 'ranked' end
           returning id::text, status, reasoning""",
        (theme["id"], today, json.dumps(ranked, default=str), json.dumps(picks, default=str), previous_top, job["id"])).fetchone()
    top = picks[0]["coingecko_id"] if picks else None
    if top and top != told:
        db.emit(conn, "theme.upside", "theme", theme["id"],
                {"theme_id": theme["id"], "theme": theme["name"], "top": top, "top_symbol": picks[0]["symbol"],
                 "subject_id": picks[0]["subject_id"], "previous_top": previous_top, "score": picks[0]["score"],
                 "day": today.isoformat()}, actor="mandate")
    base = {"ranked": len(ranked), "picks": [p["coingecko_id"] for p in picks], "top": top, "previous_top": previous_top}
    if not picks:
        finish("done", [], {**base, "called": False, "reason": "no member clears the liquidity floors and the safety screen"})
        return {"ok": True, "called": False, **base}
    if row["status"] == "reasoned" or calls_today(conn, theme["id"]) >= 1:
        finish("done", [], {**base, "called": False, "reason": "the one call a day for this theme is made"})
        return {"ok": True, "called": False, **base}
    if caller is None:
        from ..thesis.llm import Caller
        caller = Caller(conn)
    model = caller.models("classify") or "none"
    run_id = db.start_run(conn, job["id"], model, VERSION, theme["subject_id"])
    started = time.time()
    try:
        with ledger_sink(conn, run_id, "theme"):
            obj = caller.json("classify", SYSTEM, prompt(theme, ranked, picks), max_tokens=PICK_TOKENS, label=f"theme upside {theme['name']}")
        reasoning, offences = validate(obj, picks)
        cost = sum(float(getattr(r, "cost_usd", None) or getattr(r, "estimated_usd", None) or 0) for r in caller.rows)
        if reasoning is None:
            conn.execute("update theme_upside_picks set error = %s where id = %s", ("; ".join(offences)[:500], row["id"]))
            db.finish_run(conn, run_id, job["id"], "failed", caller.rows, len(caller.rows) or 1,
                          {"theme_id": theme["id"], "called": True, "offences": offences, **base}, "the reasoning failed validation",
                          job_status="failed")
            return {"ok": False, "called": True, "offences": offences}
        conn.execute("""update theme_upside_picks set status = 'reasoned', reasoning = %s, model = %s, cost_usd = %s, reasoned_at = now(),
                        error = null where id = %s""", (json.dumps(reasoning), model, round(cost, 6), row["id"]))
        report = {"theme_id": theme["id"], "called": True, **base, "seconds": round(time.time() - started, 1), "cost_usd": round(cost, 6)}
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
                          {"theme_id": theme["id"], "called": True}, err, job_status="failed")
        return {"ok": False, "error": err}
