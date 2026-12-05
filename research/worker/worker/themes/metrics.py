"""The theme numbers, exactly as the contract defines them (the core's
detector computes the same ones in Go; a fixture test pins both).

A series is {day: (price_usd, market_cap, volume_usd)} for one CoinGecko
id, from theme_member_daily. BTC is coingecko_id 'bitcoin'. Day D is the
newest day both the coin and bitcoin have a price; a missing day D-N makes
a metric unavailable (None), never an estimate.

Stock themes (market 'stocks', 13 Oct 2026) keep their members as
'us:TICKER' and are measured against SPY ('us:SPY') in trading days, as the
core's stockmath.go does: the close N calendar days back is the last close
at or before D-N (within 5 days), the volume ratio is 5 over 21 trading
days of dollar volume, the correlation is 21 daily returns over the
benchmark's trading days (the *_td functions).

Everything here is pure except the readers at the bottom, which take a
psycopg connection with dict rows.
"""
from __future__ import annotations

import math
from datetime import date, datetime, timedelta, timezone
from typing import Any, Iterable, Optional

BTC = "bitcoin"
SPY = "us:SPY"
QQQ = "us:QQQ"
STOCK_TOL = 5
STOCK_SHORT, STOCK_LONG, STOCK_CORR = 5, 21, 21

Series = dict  # {date: (price, market_cap, volume)}


def _day(v: Any) -> date:
    if isinstance(v, datetime):
        return v.astimezone(timezone.utc).date() if v.tzinfo else v.date()
    if isinstance(v, date):
        return v
    return date.fromisoformat(str(v)[:10])


def _price(s: Series, d: date) -> Optional[float]:
    row = s.get(d)
    if not row:
        return None
    p = row[0]
    return float(p) if p is not None and p > 0 else None


def day_d(coin: Series, btc: Series, at: Optional[date] = None) -> Optional[date]:
    """The newest day both have a price, at or before `at` when given."""
    days = [d for d in coin if _price(coin, d) is not None and _price(btc, d) is not None and (at is None or d <= at)]
    return max(days) if days else None


def rel_btc(coin: Series, btc: Series, n: int, at: Optional[date] = None) -> Optional[float]:
    """((P_D / P_{D-N}) / (B_D / B_{D-N}) - 1) * 100, in percent."""
    d = day_d(coin, btc, at)
    if d is None:
        return None
    d0 = d - timedelta(days=n)
    p, p0, b, b0 = _price(coin, d), _price(coin, d0), _price(btc, d), _price(btc, d0)
    if None in (p, p0, b, b0):
        return None
    return ((p / p0) / (b / b0) - 1.0) * 100.0


def _mean_volume(coin: Series, d: date, n: int) -> Optional[float]:
    vals = []
    for k in range(n):
        row = coin.get(d - timedelta(days=k))
        if row and row[2] is not None:
            vals.append(float(row[2]))
    return sum(vals) / len(vals) if vals else None


def vol_ratio(coin: Series, btc: Series, at: Optional[date] = None) -> Optional[float]:
    """mean(volume D-6..D) / mean(volume D-29..D)."""
    d = day_d(coin, btc, at)
    if d is None:
        return None
    short, long_ = _mean_volume(coin, d, 7), _mean_volume(coin, d, 30)
    if short is None or not long_:
        return None
    return short / long_


def _returns(s: Series, btc: Series, d: date, n: int) -> Optional[list[float]]:
    """r_t = ln(P_t/P_{t-1}) - ln(B_t/B_{t-1}) for the n days ending d."""
    out = []
    for k in range(n - 1, -1, -1):
        t = d - timedelta(days=k)
        p, p1, b, b1 = _price(s, t), _price(s, t - timedelta(days=1)), _price(btc, t), _price(btc, t - timedelta(days=1))
        if None in (p, p1, b, b1):
            return None
        out.append(math.log(p / p1) - math.log(b / b1))
    return out


def pearson(x: list[float], y: list[float]) -> Optional[float]:
    n = len(x)
    if n < 3 or n != len(y):
        return None
    mx, my = sum(x) / n, sum(y) / n
    sxy = sum((a - mx) * (b - my) for a, b in zip(x, y))
    sx = math.sqrt(sum((a - mx) ** 2 for a in x))
    sy = math.sqrt(sum((b - my) ** 2 for b in y))
    if sx == 0 or sy == 0:
        return None
    return sxy / (sx * sy)


def corr_30(a: Series, b: Series, btc: Series, at: Optional[date] = None, n: int = 30) -> Optional[float]:
    """Pearson correlation of the 30 BTC relative daily log returns ending D,
    D the newest day a, b and bitcoin all have a price."""
    days = [d for d in a if _price(a, d) is not None and _price(b, d) is not None and _price(btc, d) is not None
            and (at is None or d <= at)]
    if not days:
        return None
    d = max(days)
    ra, rb = _returns(a, btc, d, n), _returns(b, btc, d, n)
    if ra is None or rb is None:
        return None
    return pearson(ra, rb)


def median(xs: Iterable[float]) -> Optional[float]:
    v = sorted(x for x in xs if x is not None)
    if not v:
        return None
    m = len(v) // 2
    return v[m] if len(v) % 2 else (v[m - 1] + v[m]) / 2.0


def basket_rel_btc(members: dict[str, Series], btc: Series, n: int, at: Optional[date] = None) -> Optional[float]:
    """Equal weighted median of rel_btc_N over the members that have it."""
    return median(rel_btc(s, btc, n, at) for s in members.values())


def breadth_30d(members: dict[str, Series], btc: Series, at: Optional[date] = None) -> Optional[float]:
    """Percent of members (that have the number) up more than 10 percent
    against BTC over 30 days."""
    vals = [v for v in (rel_btc(s, btc, 30, at) for s in members.values()) if v is not None]
    if not vals:
        return None
    return 100.0 * sum(1 for v in vals if v > 10) / len(vals)


def theme_volume_ratio(members: dict[str, Series], btc: Series, at: Optional[date] = None) -> Optional[float]:
    """Sum over members of mean volume 7d over the sum of mean volume 30d."""
    short = long_ = 0.0
    seen = False
    for s in members.values():
        d = day_d(s, btc, at)
        if d is None:
            continue
        a, b = _mean_volume(s, d, 7), _mean_volume(s, d, 30)
        if a is None or b is None:
            continue
        short, long_, seen = short + a, long_ + b, True
    if not seen or long_ <= 0:
        return None
    return short / long_


def share_change_30d(category_mcap: dict[date, float], total_mcap: dict[date, float]) -> Optional[float]:
    """((S_D / S_{D-30}) - 1) * 100, S = category market cap over the total,
    D the newest day both have."""
    days = [d for d in category_mcap if category_mcap.get(d) and total_mcap.get(d)]
    if not days:
        return None
    d = max(days)
    d0 = d - timedelta(days=30)
    if not category_mcap.get(d0) or not total_mcap.get(d0):
        return None
    s, s0 = category_mcap[d] / total_mcap[d], category_mcap[d0] / total_mcap[d0]
    if s0 <= 0:
        return None
    return (s / s0 - 1.0) * 100.0


def drawdown_pct(coin: Series, btc: Series, start: date, at: Optional[date] = None) -> Optional[float]:
    """(1 - P_D / max(P since start)) * 100."""
    d = day_d(coin, btc, at)
    if d is None:
        return None
    window = [_price(coin, x) for x in coin if start <= x <= d]
    window = [p for p in window if p is not None]
    if not window:
        return None
    return (1.0 - _price(coin, d) / max(window)) * 100.0


def change_30d(by_day: dict[date, float]) -> Optional[float]:
    """(value D / value D-30 - 1) * 100, D the newest day with a value."""
    days = [d for d, v in by_day.items() if v]
    if not days:
        return None
    d = max(days)
    v0 = by_day.get(d - timedelta(days=30))
    if not v0:
        return None
    return (by_day[d] / v0 - 1.0) * 100.0


def news_velocity(articles: dict[date, int]) -> Optional[float]:
    """mean(articles D-6..D) / mean(D-27..D), D the newest day with a row;
    a day with no row counts as zero."""
    if not articles:
        return None
    d = max(articles)
    short = sum(articles.get(d - timedelta(days=k), 0) for k in range(7)) / 7.0
    long_ = sum(articles.get(d - timedelta(days=k), 0) for k in range(28)) / 28.0
    if long_ <= 0:
        return None
    return short / long_


# ---------------------------------------------------------------------------
# Stocks: trading-day arithmetic against SPY (the core's stockmath.go)
# ---------------------------------------------------------------------------

def _priced_days(s: Series, upto: Optional[date] = None) -> list[date]:
    return sorted(d for d in s if _price(s, d) is not None and (upto is None or d <= upto))


def at_or_before(s: Series, d: date, tol: int = STOCK_TOL) -> Optional[date]:
    """The newest day with a price at or before d, at most tol days earlier."""
    days = [x for x in s if x <= d and _price(s, x) is not None]
    if not days:
        return None
    x = max(days)
    return x if (d - x).days <= tol else None


def rel_td(coin: Series, bench: Series, n: int, at: Optional[date] = None) -> Optional[float]:
    """((P_D / P_{D-N}) / (B_D / B_{D-N}) - 1) * 100, D the newest day both
    traded, D-N read as the last close at or before it (within 5 days)."""
    d = day_d(coin, bench, at)
    if d is None:
        return None
    d0c, d0b = at_or_before(coin, d - timedelta(days=n)), at_or_before(bench, d - timedelta(days=n))
    if d0c is None or d0b is None:
        return None
    p, p0, b, b0 = _price(coin, d), _price(coin, d0c), _price(bench, d), _price(bench, d0b)
    if None in (p, p0, b, b0):
        return None
    return ((p / p0) / (b / b0) - 1.0) * 100.0


def vol_ratio_td(coin: Series, bench: Series, at: Optional[date] = None) -> Optional[float]:
    """Mean dollar volume of the last 5 trading days over the last 21, ending D."""
    d = day_d(coin, bench, at)
    if d is None:
        return None
    days = _priced_days(coin, d)
    if len(days) < STOCK_LONG:
        return None
    vols = [float((coin[x][2] or 0)) for x in days]
    short, long_ = sum(vols[-STOCK_SHORT:]) / STOCK_SHORT, sum(vols[-STOCK_LONG:]) / STOCK_LONG
    return short / long_ if long_ > 0 else None


def _returns_td(s: Series, bench: Series, d: date, n: int) -> Optional[list[float]]:
    bdays = _priced_days(bench, d)
    if not bdays or bdays[-1] != d or len(bdays) < n + 1:
        return None
    out = []
    for k in range(len(bdays) - n, len(bdays)):
        t, t0 = bdays[k], bdays[k - 1]
        p, p0 = _price(s, t), _price(s, t0)
        if p is None or p0 is None:
            return None
        out.append(math.log(p / p0) - math.log(_price(bench, t) / _price(bench, t0)))
    return out


def corr_td(a: Series, b: Series, bench: Series, at: Optional[date] = None, n: int = STOCK_CORR) -> Optional[float]:
    """Pearson correlation of 21 daily log returns against the benchmark over
    the benchmark's trading days ending D, D the newest day all three traded."""
    days = [d for d in a if _price(a, d) is not None and _price(b, d) is not None and _price(bench, d) is not None
            and (at is None or d <= at)]
    if not days:
        return None
    d = max(days)
    ra, rb = _returns_td(a, bench, d, n), _returns_td(b, bench, d, n)
    if ra is None or rb is None:
        return None
    return pearson(ra, rb)


def theme_volume_ratio_td(members: dict[str, Series], bench: Series, at: Optional[date] = None) -> Optional[float]:
    """Sum of the members' 5 day mean dollar volume over the sum of their 21 day mean."""
    short = long_ = 0.0
    seen = False
    for s in members.values():
        d = day_d(s, bench, at)
        if d is None:
            continue
        days = _priced_days(s, d)
        if len(days) < STOCK_LONG:
            continue
        vols = [float(s[x][2] or 0) for x in days]
        short, long_, seen = short + sum(vols[-STOCK_SHORT:]) / STOCK_SHORT, long_ + sum(vols[-STOCK_LONG:]) / STOCK_LONG, True
    if not seen or long_ <= 0:
        return None
    return short / long_


class Measure:
    """A market's arithmetic: crypto against BTC in calendar days, stocks
    against SPY in trading days."""

    def __init__(self, market: str):
        self.market = "stocks" if market == "stocks" else "crypto"
        self.stocks = self.market == "stocks"
        self.bench = SPY if self.stocks else BTC
        self.label = "SPY" if self.stocks else "BTC"
        self.up_bar = 5.0 if self.stocks else 10.0

    def rel(self, coin: Series, bench: Series, n: int, at: Optional[date] = None) -> Optional[float]:
        return rel_td(coin, bench, n, at) if self.stocks else rel_btc(coin, bench, n, at)

    def vol_ratio(self, coin: Series, bench: Series, at: Optional[date] = None) -> Optional[float]:
        return vol_ratio_td(coin, bench, at) if self.stocks else vol_ratio(coin, bench, at)

    def corr(self, a: Series, b: Series, bench: Series, at: Optional[date] = None) -> Optional[float]:
        return corr_td(a, b, bench, at) if self.stocks else corr_30(a, b, bench, at)

    def basket(self, members: dict[str, Series], bench: Series, n: int, at: Optional[date] = None) -> Optional[float]:
        return median(self.rel(s, bench, n, at) for s in members.values())

    def breadth(self, members: dict[str, Series], bench: Series, at: Optional[date] = None) -> Optional[float]:
        vals = [v for v in (self.rel(s, bench, 30, at) for s in members.values()) if v is not None]
        if not vals:
            return None
        return 100.0 * sum(1 for v in vals if v > self.up_bar) / len(vals)

    def volume(self, members: dict[str, Series], bench: Series, at: Optional[date] = None) -> Optional[float]:
        return theme_volume_ratio_td(members, bench, at) if self.stocks else theme_volume_ratio(members, bench, at)


def measure_of(theme: Optional[dict]) -> Measure:
    return Measure((theme or {}).get("market") or "crypto")


# ---------------------------------------------------------------------------
# Readers
# ---------------------------------------------------------------------------

def load_series(conn, ids: Iterable[str]) -> dict[str, Series]:
    ids = sorted(set(i for i in ids if i))
    out: dict[str, Series] = {i: {} for i in ids}
    if not ids:
        return out
    for r in conn.execute("""select coingecko_id, day, price_usd, market_cap, volume_usd from theme_member_daily
                             where coingecko_id = any(%s)""", (ids,)).fetchall():
        out[r["coingecko_id"]][_day(r["day"])] = (r["price_usd"], r["market_cap"], r["volume_usd"])
    return out


THEME_COLS = """id::text as id, subject_id::text as subject_id, slug, name, status, source, category_ids, search_terms,
    benchmark, market, evidence, draft, created_by, first_detected_at, adopted_at, status_at"""


def theme_by_subject(conn, subject_id: str) -> Optional[dict]:
    return conn.execute(f"select {THEME_COLS} from themes where subject_id = %s", (subject_id,)).fetchone()


def theme_by_id(conn, theme_id: str) -> Optional[dict]:
    return conn.execute(f"select {THEME_COLS} from themes where id = %s", (theme_id,)).fetchone()


def members(conn, theme_id: str, include_excluded: bool = False) -> list[dict]:
    """The theme's live members, leaders first, then by rank."""
    where = "" if include_excluded else " and role <> 'excluded'"
    return conn.execute(f"""select coingecko_id, symbol, name, role, rank, numbers, reason, set_by, subject_id::text as subject_id
                            from theme_members where theme_id = %s and removed_at is null{where}
                            order by case role when 'leader' then 0 when 'catch_up' then 1 when 'member' then 2
                                               when 'shovel' then 3 else 4 end, rank nulls last, coingecko_id""",
                        (theme_id,)).fetchall()


def leader_of(mem: list[dict]) -> Optional[str]:
    leaders = [m for m in mem if m["role"] == "leader"]
    return leaders[0]["coingecko_id"] if leaders else None


def first_catch_up(mem: list[dict]) -> Optional[str]:
    c = [m for m in mem if m["role"] == "catch_up"]
    return c[0]["coingecko_id"] if c else None


def category_mcap(conn, category_ids: list[str]) -> dict[date, float]:
    out: dict[date, float] = {}
    if not category_ids:
        return out
    for r in conn.execute("""select day, sum(market_cap)::float8 as m from category_snapshots
                             where category_id = any(%s) and market_cap is not null group by day""",
                          (list(category_ids),)).fetchall():
        out[_day(r["day"])] = r["m"]
    return out


def total_mcap(conn) -> dict[date, float]:
    return {_day(r["day"]): r["total_market_cap"] for r in
            conn.execute("select day, total_market_cap from market_daily where total_market_cap is not null").fetchall()}


def tvl_by_day(conn, category: str) -> dict[date, float]:
    return {_day(r["day"]): r["tvl"] for r in
            conn.execute("select day, tvl from tvl_category_daily where category = %s", (category,)).fetchall()}


def news_by_day(conn, theme_id: str) -> dict[date, int]:
    return {_day(r["day"]): int(r["articles"]) for r in
            conn.execute("select day, articles from theme_news_daily where theme_id = %s", (theme_id,)).fetchall()}


def theme_start(theme: dict) -> date:
    return _day(theme.get("adopted_at") or theme.get("first_detected_at") or datetime.now(timezone.utc))


def summary(conn, theme: dict) -> dict:
    """Every theme number for a fact pack's market block and the draft's
    prompt: the basket, breadth, volume, the leader and each member's own,
    against the theme's benchmark (BTC for coins, SPY for stocks)."""
    m_ = measure_of(theme)
    mem = members(conn, theme["id"])
    ids = [m["coingecko_id"] for m in mem]
    series = load_series(conn, ids + [m_.bench])
    bench = series.get(m_.bench, {})
    ms = {i: series.get(i, {}) for i in ids if i != m_.bench}
    leader = leader_of(mem)
    k = "spy" if m_.stocks else "btc"
    rows = []
    for m in mem:
        s = ms.get(m["coingecko_id"], {})
        d = day_d(s, bench)
        last = s.get(d) if d else None
        row = {
            "coingecko_id": m["coingecko_id"], "symbol": m["symbol"], "name": m["name"], "role": m["role"], "rank": m["rank"],
            f"rel_{k}_30d": _r(m_.rel(s, bench, 30)), f"rel_{k}_7d": _r(m_.rel(s, bench, 7)),
            "vol_ratio_7v30" if not m_.stocks else "vol_ratio_5v21": _r(m_.vol_ratio(s, bench), 2),
            "corr_leader": _r(m_.corr(s, ms.get(leader, {}), bench), 2) if leader and m["coingecko_id"] != leader else None,
            "market_cap": last[1] if last else None,
            "volume_usd" if not m_.stocks else "dollar_volume": last[2] if last else None,
            "as_of": d.isoformat() if d else None, "reason": m["reason"],
            "unverified": bool((m.get("numbers") or {}).get("unverified")),
        }
        if m_.stocks:
            row["ticker"] = m["coingecko_id"][3:] if m["coingecko_id"].startswith("us:") else m["coingecko_id"]
        rows.append(row)
    out = {
        "benchmark": m_.label, "market": m_.market,
        f"basket_rel_{k}_30d": _r(m_.basket(ms, bench, 30)), f"basket_rel_{k}_7d": _r(m_.basket(ms, bench, 7)),
        "breadth_30d": _r(m_.breadth(ms, bench)), "volume_ratio_7v30": _r(m_.volume(ms, bench), 2),
        "leader": leader, "catch_up": first_catch_up(mem), "members": rows,
    }
    if m_.stocks:
        etf = etf_of(theme)
        if etf:
            es = load_series(conn, ["us:" + etf]).get("us:" + etf, {})
            out["etf"] = etf
            out["etf_rel_spy_30d"] = _r(rel_td(es, bench, 30))
    return out


def etf_of(theme: dict) -> Optional[str]:
    """A stock theme's yardstick ETF ('etf:URA' in its categories)."""
    for c in theme.get("category_ids") or []:
        if str(c).startswith("etf:"):
            return str(c)[4:]
    return None


def _r(v: Optional[float], places: int = 1) -> Optional[float]:
    return None if v is None else round(v, places)
