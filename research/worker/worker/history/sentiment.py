"""Sentiment history from what Mandate already fetched and stored (no new
external source).

Daily, per asset:
  - the community counts the typed social tools returned in earlier deep
    dives, read back from the evidence they left (their excerpts are
    "name value unit" pairs: telegram_subscribers 2103 subscribers;
    discord_members 91097; coingecko_watchlist_users 312947 users;
    coingecko_sentiment_up 80.0 percent), one value a metric a day;
  - the tone of its social and attention claims: how many supported the
    case against how many were risks or contradicted it, per day;
  - the news count of its adopted themes (theme_news_daily, GDELT), once
    that table fills;
  - the market's mood, CoinMarketCap's fear and greed (cmc_regime_daily).

The trend says a direction only where two or more dated readings exist, and
always names the readings and their dates; one reading is "no trend yet"."""
from __future__ import annotations

import re
from datetime import date, timedelta
from typing import Any, Optional

METRICS = {
    "telegram_subscribers": ("Telegram subscribers", "count"),
    "telegram_posts_last_7d": ("Telegram posts in 7 days", "count"),
    "telegram_median_views": ("Telegram median views a post", "count"),
    "discord_members": ("Discord members", "count"),
    "discord_online": ("Discord members online", "count"),
    "coingecko_watchlist_users": ("CoinGecko watchlist users", "count"),
    "coingecko_sentiment_up": ("CoinGecko visitors voting up", "percent"),
    "reddit_subscribers": ("Reddit subscribers", "count"),
}
PAIR = re.compile(r"\b([a-z][a-z0-9_]+)\s+(-?\d[\d,]*(?:\.\d+)?)")
WINDOW_DAYS = 120


def parse_pairs(text: Optional[str]) -> dict[str, float]:
    """The known metrics in a typed tool's excerpt, by name."""
    out: dict[str, float] = {}
    for name, raw in PAIR.findall(text or ""):
        if name in METRICS and name not in out:
            try:
                out[name] = float(raw.replace(",", ""))
            except ValueError:
                continue
    return out


def _day(v: Any) -> Optional[date]:
    if isinstance(v, date):
        return v
    try:
        return date.fromisoformat(str(v)[:10])
    except ValueError:
        return None


def series(conn, subject_id: str, today: Optional[date] = None) -> dict[str, dict[date, float]]:
    """Each known metric as a daily series (the newest reading of a day)."""
    today = today or date.today()
    rows = conn.execute(
        """select excerpt, coalesce(nullif(retrieved_at, ''), created_at::text) as at, created_at from evidence
           where subject_id = %s and component in ('social', 'attention') and created_at >= %s
           order by created_at""", (subject_id, today - timedelta(days=WINDOW_DAYS))).fetchall()
    out: dict[str, dict[date, float]] = {}
    for r in rows:
        d = _day(r["at"]) or _day(r["created_at"])
        if d is None:
            continue
        for name, v in parse_pairs(r["excerpt"]).items():
            out.setdefault(name, {})[d] = v
    return out


def tone(conn, subject_id: str, today: Optional[date] = None, days: int = 30) -> tuple[int, int]:
    """Social and attention claims in the window: (supporting, against)."""
    today = today or date.today()
    row = conn.execute(
        """select count(*) filter (where supports) as up, count(*) filter (where not supports) as down from evidence
           where subject_id = %s and component in ('social', 'attention') and created_at >= %s""",
        (subject_id, today - timedelta(days=days))).fetchone()
    return int(row["up"] or 0), int(row["down"] or 0)


def _num(v: float, kind: str) -> str:
    return f"{v:.0f}%" if kind == "percent" else f"{v:,.0f}"


def trend_line(label: str, kind: str, points: dict[date, float]) -> str:
    days = sorted(points)
    last = days[-1]
    now = points[last]
    if len(days) == 1:
        return f"  {label}: {_num(now, kind)} on {last} (one reading: no trend yet)."
    first = days[0]
    then = points[first]
    if kind == "percent":
        change = f"{now - then:+.0f} pts"
    else:
        change = f"{(now / then - 1) * 100:+.1f}%" if then else "n/a"
    word = "up" if now > then else "down" if now < then else "flat"
    return (f"  {label}: {_num(now, kind)} on {last} against {_num(then, kind)} on {first}, {word} {change} over "
            f"{(last - first).days} days ({len(days)} readings).")


def lines(conn, subject_id: str, theme_ids: list[str] | None = None, today: Optional[date] = None) -> tuple[list[str], dict]:
    """The SENTIMENT section of the history card, and its facts."""
    today = today or date.today()
    s = series(conn, subject_id, today)
    up, down = tone(conn, subject_id, today)
    out = ["SENTIMENT (stored readings from earlier deep dives and the market's mood; a direction only from two or more dated readings)"]
    facts: dict[str, Any] = {"metrics": {}, "tone": [up, down]}
    for name, (label, kind) in METRICS.items():
        if name in s:
            out.append(trend_line(label, kind, s[name]))
            pts = sorted(s[name].items())
            facts["metrics"][name] = {"first": [pts[0][0].isoformat(), pts[0][1]], "last": [pts[-1][0].isoformat(), pts[-1][1]], "n": len(pts)}
    if up or down:
        out.append(f"  Tone of its social and attention claims over 30 days: {up} supporting, {down} against (n={up + down}).")
    if theme_ids:
        news = conn.execute(
            """select t.name, n.day, n.articles from theme_news_daily n join themes t on t.id = n.theme_id
               where n.theme_id = any(%s::uuid[]) and n.day >= %s order by t.name, n.day""",
            (theme_ids, today - timedelta(days=30))).fetchall()
        by: dict[str, dict[date, float]] = {}
        for r in news:
            if r.get("articles") is not None:
                by.setdefault(r["name"], {})[r["day"]] = float(r["articles"])
        for name, pts in by.items():
            out.append(trend_line(f"News articles a day on its theme {name} (GDELT)", "count", pts))
        if not by:
            out.append("  Theme news (GDELT): no stored counts yet.")
    mood = conn.execute("""select day, fear_greed, fear_greed_label from cmc_regime_daily where fear_greed is not null and day >= %s
                           order by day""", (today - timedelta(days=30),)).fetchall()
    if mood:
        pts = {r["day"]: float(r["fear_greed"]) for r in mood}
        line = trend_line("Market mood, CoinMarketCap fear and greed (0 to 100)", "count", pts)
        label = mood[-1].get("fear_greed_label")
        out.append(line[:-1] + (f", now {label}." if label else "."))
        facts["fear_greed"] = [mood[-1]["day"].isoformat(), float(mood[-1]["fear_greed"]), len(pts)]
    if len(out) == 1:
        return [], facts
    return out, facts
