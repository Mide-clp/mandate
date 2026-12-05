"""The history card: what Mandate already stores about one validated
asset, computed in code and rendered compactly for the analysts, the final
review and the thesis build (audit, 22 Oct 2026: "the analysts work blind to
the history we already store").

Sections, each with its sample size:
  PRICE      the 365 day range, the drawdown from the high, returns against
             BTC (SPY for a stock) over 30, 90 and 365 days, realised
             volatility, the volume and market cap trend
  CYCLES     the asset's own swings of 25% or more, and its drawdowns of 30%
             or more with how long each took to recover
  PRIOR CALLS  earlier reports on the asset and how each call turned out
             (retro_outcomes), with the record per horizon
  THESIS     past breaks of its theses and what the price did after each
  THEME      the adopted themes it belongs to: stage, basket, breadth, its
             own strength and rank inside the theme, radar persistence
  CATEGORY   CoinMarketCap's daily figures for its categories
  SENTIMENT  its stored community readings as daily series with their
             trend, the tone of its social claims, its themes' news count
             and the market's mood (sentiment.py)

One year of stored data is one market regime: the card says so whenever its
series is shorter than two years, and every base rate carries its n. Only a
validated asset gets a card (validated.py); anything else gets "".
"""
from __future__ import annotations

import json
from dataclasses import dataclass, field
from datetime import date, datetime, timedelta, timezone
from statistics import median
from typing import Any, Optional

from . import calc, series as ser
from .validated import validation

CARD_MAX_CHARS = 9000      # about 2,250 tokens at four characters a token
ONE_REGIME_DAYS = 730


@dataclass
class Card:
    subject_id: str
    reason: Optional[str]
    sections: dict[str, list[str]] = field(default_factory=dict)
    facts: dict[str, Any] = field(default_factory=dict)
    header: str = ""

    @property
    def text(self) -> str:
        if not self.reason:
            return ""
        lines = [self.header]
        for name in ("PRICE", "CYCLES", "PRIOR CALLS", "THESIS", "THEME", "CATEGORY", "SENTIMENT"):
            body = self.sections.get(name)
            if body:
                lines += body
        text = "\n".join(lines)
        if len(text) > CARD_MAX_CHARS:
            text = text[:CARD_MAX_CHARS - 40].rsplit("\n", 1)[0] + "\n  (card cut at its size limit)"
        return text

    @property
    def tokens(self) -> int:
        return (len(self.text) + 3) // 4


def _today(today: Optional[date]) -> date:
    return today or datetime.now(timezone.utc).date()


def _day(v: Any) -> str:
    return str(v)[:10] if v else "?"


# ---- PRICE and CYCLES -------------------------------------------------------

def price_lines(k: ser.Keys, d: ser.Daily, bench_sym: str, bench: ser.Daily, today: date) -> tuple[list[str], dict]:
    if d.n < 2:
        return [f"PRICE: no stored daily series for {k.label} (0 or 1 day); history is unknown here."], {"days": d.n}
    end = d.last
    facts: dict[str, Any] = {"days": d.n, "first": d.first.isoformat(), "last": end.isoformat(), "source": d.source}
    src = ser.SOURCE_WORDS.get(d.source, d.source)
    head = f"PRICE ({src}, {d.n} daily closes {d.first} to {end}"
    head += f", {d.filled} filled from other stored sources" if d.filled else ""
    head += f"; benchmark {bench_sym}, {bench.n} closes)" if bench.n else f"; no stored {bench_sym} series)"
    lines = [head]
    now = d.price[end]
    hi, lo, n_hl = calc.high_low(d.price, end, 365)
    if hi and lo:
        dd = (now / hi.value - 1) * 100
        facts.update(high=hi.value, high_day=hi.day.isoformat(), low=lo.value, low_day=lo.day.isoformat(), from_high=dd,
                     days_since_high=(end - hi.day).days, range_days=n_hl)
        lines.append(f"  Now {calc.money(now)} ({end}). High {calc.money(hi.value)} ({hi.day}), low {calc.money(lo.value)} ({lo.day}) "
                     f"over {n_hl} days. {abs(dd):.1f}% below the high, {(end - hi.day).days} days since it; "
                     f"{(now / lo.value - 1) * 100:.0f}% above the low.")
    rets = []
    for w in (30, 90, 365):
        r = calc.change(d.price, end, w)
        b = calc.change(bench.price, end, w) if bench.n else None
        facts[f"ret_{w}d"] = r
        facts[f"excess_{w}d"] = (r - b) if r is not None and b is not None else None
        if r is None:
            rets.append(f"{w} days n/a (series too short)")
        elif b is None:
            rets.append(f"{w} days {calc.pct(r)}")
        else:
            rets.append(f"{w} days {calc.pct(r)} ({r - b:+.1f} pts against {bench_sym})")
    lines.append("  Returns: " + "; ".join(rets) + ".")
    vol, n_vol = calc.realized_vol(d.price, end, 90, 252 if k.stock else 365)
    facts.update(vol=vol, vol_n=n_vol)
    bits = [f"realised volatility {vol:.0f}% a year ({n_vol} daily returns)" if vol is not None else f"volatility n/a ({n_vol} daily returns)"]
    vr, n_v = calc.ratio(d.volume, end, 7, 30)
    facts["volume_ratio"] = vr
    if vr is not None:
        bits.append(f"volume, 7 day mean {vr:.2f}x the 30 day ({n_v} days)")
    for w in (30, 90):
        m = calc.change(d.mcap, end, w)
        if m is not None:
            bits.append(f"market cap {w} days {calc.pct(m)}")
            facts[f"mcap_{w}d"] = m
    lines.append("  " + "; ".join(bits).capitalize() + ".")
    return lines, facts


def cycle_lines(d: ser.Daily) -> tuple[list[str], dict]:
    if d.n < 30:
        return [], {}
    pts = d.points()
    legs = calc.swings(pts, 0.25)
    dds = calc.drawdowns(pts, 0.30)
    facts = {"swings": len(legs), "drawdowns": len(dds)}
    span = (d.last - d.first).days
    lines = [f"CYCLES (swings of 25% or more over {span} days: {len(legs)}; newest last)"]
    for leg in legs[-5:]:
        lines.append(f"  {leg.start} to {leg.end}: {'up' if leg.pct > 0 else 'down'} {leg.pct:+.0f}% in {leg.days} days"
                     + (" (still open)" if leg is legs[-1] and leg.end == d.last else ""))
    if not legs:
        lines.append("  No move of 25% or more in either direction.")
    if dds:
        depths = [x.depth for x in dds]
        rec = [x.days_to_recover for x in dds if x.recovered]
        facts.update(dd_median=median(depths), dd_recovered=len(rec), dd_recover_median=median(rec) if rec else None)
        line = (f"  Drawdowns of 30% or more: {len(dds)} (median depth {median(depths):.0f}%, deepest {min(depths):.0f}%); "
                f"recovered to the prior peak {len(rec)} of {len(dds)}")
        line += f", median {median(rec):.0f} days from the trough (n={len(rec)})." if rec else "."
        open_dd = [x for x in dds if not x.recovered]
        if open_dd:
            x = open_dd[-1]
            line += f" Still open: it fell {x.depth:.0f}% from the {x.peak} peak to the {x.trough} trough and has not regained that peak."
        lines.append(line)
    else:
        lines.append("  No drawdown of 30% or more in the stored series.")
    if span < ONE_REGIME_DAYS:
        lines.append(f"  {span} days is one market regime (about one cycle): read these as this asset's own record, not a base rate.")
    return lines, facts


# ---- PRIOR CALLS ------------------------------------------------------------

def prior_calls(conn, subject_id: str, before: Optional[datetime] = None, limit: int = 5) -> tuple[list[str], dict]:
    rows = conn.execute(
        """select r.id::text as id, r.created_at, r.direction, r.confidence, r.value_word, r.score_total
           from reports r where r.subject_id = %s and (%s::timestamptz is null or r.created_at < %s::timestamptz)
           order by r.created_at desc limit %s""", (subject_id, before, before, limit)).fetchall()
    if not rows:
        return [], {"reports": 0}
    outs = conn.execute(
        """select o.report_id::text as report_id, o.horizon_days, o.excess_return_pct, o.direction_correct, o.benchmark
           from retro_outcomes o where o.report_id = any(%s::uuid[]) order by o.horizon_days""",
        ([r["id"] for r in rows],)).fetchall()
    by: dict[str, list] = {}
    for o in outs:
        by.setdefault(o["report_id"], []).append(o)
    lines = [f"PRIOR CALLS ON THIS ASSET (the newest {len(rows)} reports; outcomes against the report's benchmark)"]
    record: dict[int, list[bool]] = {}
    for r in rows:
        conf = f"{float(r['confidence']):.2f}" if r.get("confidence") is not None else "n/a"
        bits = []
        for o in by.get(r["id"], []):
            if o["excess_return_pct"] is None:
                continue
            ok = o.get("direction_correct")
            if ok is not None:
                record.setdefault(o["horizon_days"], []).append(bool(ok))
            bits.append(f"{o['horizon_days']}d {float(o['excess_return_pct']):+.1f}% ({'right' if ok else 'wrong' if ok is not None else 'not judged'})")
        lines.append(f"  {_day(r['created_at'])} {r.get('direction') or 'no direction'}, confidence {conf}"
                     + (f", value word {r['value_word']}" if r.get("value_word") else "")
                     + (": " + "; ".join(bits) if bits else ": not graded yet") + ".")
    if record:
        lines.append("  Record: " + "; ".join(f"{h} days {sum(v)} of {len(v)} right (n={len(v)})" for h, v in sorted(record.items())) + ".")
    return lines, {"reports": len(rows), "record": {h: [sum(v), len(v)] for h, v in record.items()}}


# ---- THESIS -----------------------------------------------------------------

def after_break(d: ser.Daily, day: date) -> tuple[Optional[float], Optional[float], int]:
    """Price change 7 and 30 days after a break day, and how many of those
    days are priced; None where the window has not passed or is unpriced."""
    p0 = calc.at(d.price, day, 2)
    if not p0:
        return None, None, 0
    out = []
    for w in (7, 30):
        p = calc.at(d.price, day + timedelta(days=w), 2) if d.last and day + timedelta(days=w) <= d.last + timedelta(days=2) else None
        out.append((p / p0 - 1) * 100 if p else None)
    priced = sum(1 for x in d.price if day <= x <= day + timedelta(days=30))
    return out[0], out[1], priced


def after_line(a7: Optional[float], a30: Optional[float], priced: int) -> str:
    if a7 is None and a30 is None:
        return "the price after it is not stored"
    parts = []
    if a7 is not None:
        parts.append(f"{calc.pct(a7)} over 7 days")
    if a30 is not None:
        parts.append(f"{calc.pct(a30)} over 30 days")
    else:
        parts.append("30 days not passed or not priced")
    return "price " + ", ".join(parts) + f" ({priced} days priced)"


def thesis_lines(conn, subject_id: str, d: ser.Daily) -> tuple[list[str], dict, list[dict]]:
    rows = conn.execute(
        """select t.id::text as id, t.version, t.status, t.portfolio_id::text as portfolio_id, t.created_at,
                  (select count(*) from thesis_event e where e.thesis_id = t.id and e.kind = 'trip') as trips
           from thesis t where t.subject_id = %s order by t.created_at""", (subject_id,)).fetchall()
    if not rows:
        return [], {"versions": 0}, []
    breaks = conn.execute(
        """select t.version, t.portfolio_id::text as portfolio_id, e.predicate_id, e.created_at, p.claim, p.severity
           from thesis_event e join thesis t on t.id = e.thesis_id
           left join thesis_predicate p on p.thesis_id = e.thesis_id and p.predicate_id = e.predicate_id
           where t.subject_id = %s and e.kind = 'breach' order by e.created_at""", (subject_id,)).fetchall()
    trips = sum(int(r["trips"] or 0) for r in rows)
    lines = [f"THESIS HISTORY ({len(rows)} version(s), {trips} trip(s), {len(breaks)} breach(es))"]
    followed = []
    for b in breaks[-6:]:
        day = b["created_at"].date() if hasattr(b["created_at"], "date") else date.fromisoformat(str(b["created_at"])[:10])
        a7, a30, priced = after_break(d, day)
        line = after_line(a7, a30, priced)
        followed.append({"version": b["version"], "portfolio_id": b["portfolio_id"], "predicate_id": b["predicate_id"],
                         "after_7d": a7, "after_30d": a30, "priced": priced, "line": line})
        lines.append(f"  v{b['version']} broke {day} on \"{(b.get('claim') or b['predicate_id'] or '')[:140]}\" [{b.get('severity') or '?'}]: "
                     f"after it, {line}.")
    if not breaks:
        lines.append("  No condition has breached yet.")
    return lines, {"versions": len(rows), "trips": trips, "breaches": len(breaks)}, followed


# ---- THEME ------------------------------------------------------------------

STAGE_WORDS = {"emerging": "emerging", "building": "building", "leading": "leading", "fading": "fading", "ended": "ended"}


def theme_lines(conn, k: ser.Keys) -> tuple[list[str], dict]:
    rows = conn.execute(
        """select t.id::text as id, t.name, t.status, t.benchmark, m.role, m.numbers, m.coingecko_id,
                  (select i.stage from theme_review_items i where i.theme_id = t.id order by i.created_at desc limit 1) as stage,
                  (select i.prev_stage from theme_review_items i where i.theme_id = t.id order by i.created_at desc limit 1) as prev_stage,
                  (select i.facts from theme_review_items i where i.theme_id = t.id order by i.created_at desc limit 1) as facts,
                  (select max(r.days_seen) from trend_radar r where r.theme_id = t.id and r.day > current_date - 7) as radar_days
           from theme_members m join themes t on t.id = m.theme_id
           where m.removed_at is null and m.role <> 'excluded' and t.adopted_at is not null and t.status in ('active', 'weakening')
             and (m.subject_id = %s or m.coingecko_id = %s)
           order by t.adopted_at""", (k.subject_id, k.archive_key or "")).fetchall()
    if not rows:
        return [], {"themes": 0}
    lines = ["THEME (adopted themes this asset belongs to; figures from the daily theme review)"]
    facts_out = []
    for r in rows[:3]:
        f = r["facts"] or {}
        if isinstance(f, str):
            f = json.loads(f or "{}")
        nums = r["numbers"] or {}
        if isinstance(nums, str):
            nums = json.loads(nums or "{}")
        peers = conn.execute(
            """select coingecko_id, (numbers->>'rel_btc_30d')::float8 as rel from theme_members
               where theme_id = %s and removed_at is null and role <> 'excluded' and numbers ? 'rel_btc_30d'""", (r["id"],)).fetchall()
        rels = sorted((p["rel"] for p in peers if p["rel"] is not None), reverse=True)
        mine = nums.get("rel_btc_30d")
        rank = (rels.index(mine) + 1) if mine is not None and mine in rels else None
        bench = f.get("benchmark") or r["benchmark"] or "BTC"
        stage = STAGE_WORDS.get(r.get("stage") or "", "not reviewed yet")
        if r.get("prev_stage") and r.get("prev_stage") != r.get("stage"):
            stage += f" (was {r['prev_stage']})"
        head = f"  {r['name']} ({r['status']}), stage {stage}"
        if f.get("basket_30d") is not None:
            head += f", basket {f['basket_30d']:+.1f}% against {bench} over 30 days ({f.get('basket_7d', 0):+.1f}% over 7)"
        if f.get("breadth_30d") is not None:
            head += f", breadth {f['breadth_30d']}% of {f.get('members', '?')} members up"
        if f.get("leader"):
            head += f", leader {f['leader']}"
        lines.append(head + ".")
        own = []
        if mine is not None:
            own.append(f"30 days {mine:+.1f} pts against {bench}" + (f" (rank {rank} of {len(rels)})" if rank else ""))
        if nums.get("rel_btc_7d") is not None:
            own.append(f"7 days {nums['rel_btc_7d']:+.1f} pts")
        if nums.get("vol_ratio") is not None:
            own.append(f"volume {nums['vol_ratio']}x its month")
        if own:
            lines.append(f"    This member (role {r['role']}): " + ", ".join(own) + ".")
        if r.get("radar_days"):
            lines.append(f"    Trend radar: seen on {r['radar_days']} of the last 5 days.")
        facts_out.append({"theme_id": r["id"], "name": r["name"], "stage": r.get("stage"), "rank": rank, "of": len(rels),
                          "rel_30d": mine, "basket_30d": f.get("basket_30d"), "breadth_30d": f.get("breadth_30d")})
    return lines, {"themes": facts_out}


# ---- CATEGORY ---------------------------------------------------------------

def category_lines(conn, k: ser.Keys) -> tuple[list[str], dict]:
    if not k.cmc_id:
        return [], {}
    info = conn.execute("select category, tags from cmc_asset_info where cmc_id = %s", (k.cmc_id,)).fetchone()
    if not info:
        return [], {}
    tags = info["tags"] or []
    if isinstance(tags, str):
        tags = json.loads(tags or "[]")
    names = [str(t.get("name") or "").lower() for t in tags if isinstance(t, dict) and (t.get("group") or "").upper() != "OTHERS"]
    if info.get("category"):
        names.append(str(info["category"]).lower())
    names = [n for n in dict.fromkeys(names) if n]
    if not names:
        return [], {}
    rows = conn.execute(
        """select lower(name) as key, name, count(*) as n, min(day) as first, max(day) as last,
                  (array_agg(market_cap order by day))[1] as cap0, (array_agg(market_cap order by day desc))[1] as cap1
           from cmc_category_daily where lower(name) = any(%s) and market_cap > 0 group by 1, 2 order by n desc limit 3""",
        (names,)).fetchall()
    if not rows:
        return [], {}
    lines = ["CATEGORY (CoinMarketCap's daily category figures; a short history so far)"]
    out = []
    for r in rows:
        ch = (float(r["cap1"]) / float(r["cap0"]) - 1) * 100 if r["cap0"] and r["cap1"] else None
        out.append({"name": r["name"], "days": r["n"], "change": ch})
        lines.append(f"  {r['name']}: market cap {calc.money(float(r['cap1']))} on {r['last']}, {calc.pct(ch)} since {r['first']} (n={r['n']} days).")
    return lines, {"categories": out}


# ---- the card ---------------------------------------------------------------

def build(conn, subject_id: str, today: Optional[date] = None, before: Optional[datetime] = None,
          reason: Optional[str] = None, check: bool = True) -> Card:
    """The card for a subject; an empty card (text "") when it is not
    validated. check=False skips the rule (the caller already applied it)."""
    reason = reason if not check else validation(conn, subject_id)
    card = Card(subject_id, reason)
    if not reason:
        return card
    k = ser.keys_of(conn, subject_id)
    if k is None:
        card.reason = None
        return card
    today = _today(today)
    d = ser.load(conn, k, 400, today)
    bench_sym, bench = ser.benchmark(conn, k.stock, 400, today)
    span = (d.last - d.first).days if d.n > 1 else 0
    regime = (" One year of stored data is one market regime: every figure carries its sample size; read base rates as weak."
              if span < ONE_REGIME_DAYS else "")
    card.header = (f"HISTORY CARD for {k.label}, computed in code from Mandate's stored data on {today} "
                   f"(validated: {reason}).{regime}")
    card.sections["PRICE"], card.facts["price"] = price_lines(k, d, bench_sym, bench, today)
    card.sections["CYCLES"], card.facts["cycles"] = cycle_lines(d)
    card.sections["PRIOR CALLS"], card.facts["calls"] = prior_calls(conn, subject_id, before)
    card.sections["THESIS"], card.facts["thesis"], card.facts["followed"] = thesis_lines(conn, subject_id, d)
    card.sections["THEME"], card.facts["theme"] = theme_lines(conn, k)
    card.sections["CATEGORY"], card.facts["category"] = category_lines(conn, k)
    from . import sentiment
    theme_ids = [t["theme_id"] for t in (card.facts["theme"].get("themes") or [])] if isinstance(card.facts.get("theme"), dict) else []
    card.sections["SENTIMENT"], card.facts["sentiment"] = sentiment.lines(conn, subject_id, theme_ids, today)
    card.facts["series"] = d
    return card


def safe_build(conn, subject_id: Optional[str], **kw) -> Card:
    """build, never raising: the card is context, not a reason to fail."""
    if not subject_id or conn is None:
        return Card(subject_id or "", None)
    try:
        return build(conn, subject_id, **kw)
    except Exception as exc:  # pragma: no cover - logged and dropped
        print(f"history card for {subject_id}: {type(exc).__name__}: {exc}", flush=True)
        return Card(subject_id, None)
