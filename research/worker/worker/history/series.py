"""Daily series for one asset, from what Mandate already stores: the
theme member archive (theme_member_daily, a year for many coins and every
stock theme member), CoinMarketCap's daily quotes (cmc_quote_daily, a year
for the backfilled held and watched coins), price_history and the retro's
market_snapshots. No network.

The source with the most days in the window is the primary one; the others
only fill its missing days, so a day-on-day move never compares one
service's price with another's when the primary has both days."""
from __future__ import annotations

from dataclasses import dataclass, field
from datetime import date, timedelta
from typing import Any, Optional

SOURCE_WORDS = {"theme": "the theme member archive", "cmc": "CoinMarketCap's daily quotes",
                "history": "Mandate's price history", "snapshots": "the retro's daily snapshots"}


@dataclass
class Keys:
    subject_id: str
    kind: str
    identifier: str
    name: str
    symbol: str
    coingecko_id: Optional[str]
    cmc_id: Optional[int]

    @property
    def stock(self) -> bool:
        return self.kind == "stock"

    @property
    def archive_key(self) -> Optional[str]:
        """The key the theme member archive uses for this asset."""
        if self.stock:
            return f"us:{self.identifier.upper()}" if self.identifier else None
        return self.coingecko_id or (self.identifier if self.kind == "coin" else None)

    @property
    def label(self) -> str:
        return self.symbol.upper() if self.symbol else (self.name or self.identifier)


@dataclass
class Daily:
    """price, volume and market cap by day; source names the primary."""
    price: dict[date, float] = field(default_factory=dict)
    volume: dict[date, float] = field(default_factory=dict)
    mcap: dict[date, float] = field(default_factory=dict)
    source: str = ""
    filled: int = 0  # days the primary lacked, filled from another source

    @property
    def n(self) -> int:
        return len(self.price)

    def points(self) -> list[tuple[date, float]]:
        return sorted(self.price.items())

    @property
    def first(self) -> Optional[date]:
        return min(self.price) if self.price else None

    @property
    def last(self) -> Optional[date]:
        return max(self.price) if self.price else None


def keys_of(conn, subject_id: str) -> Optional[Keys]:
    row = conn.execute(
        """select s.id::text as id, s.kind, coalesce(s.identifier, '') as identifier, coalesce(s.name, '') as name,
                  coalesce(s.symbol, t.symbol, '') as symbol, t.coingecko_id, t.cmc_id
           from subjects s left join subject_tokens t on t.subject_id = s.id where s.id = %s""", (subject_id,)).fetchone()
    if not row:
        return None
    return Keys(row["id"], row["kind"] or "", row["identifier"], row["name"], row["symbol"], row.get("coingecko_id"), row.get("cmc_id"))


def _num(v: Any) -> Optional[float]:
    try:
        f = float(v)
    except (TypeError, ValueError):
        return None
    return f if f > 0 else None


def _rows(conn, sql: str, args: tuple) -> dict[date, tuple]:
    out = {}
    for r in conn.execute(sql, args).fetchall():
        p = _num(r["price"])
        if p:
            out[r["day"]] = (p, _num(r.get("volume")), _num(r.get("mcap")))
    return out


def load(conn, k: Keys, days: int = 400, today: Optional[date] = None) -> Daily:
    today = today or date.today()
    since = today - timedelta(days=days)
    sources: dict[str, dict[date, tuple]] = {}
    if k.archive_key:
        sources["theme"] = _rows(conn, """select day, price_usd as price, volume_usd as volume, market_cap as mcap
                                         from theme_member_daily where coingecko_id = %s and day >= %s""", (k.archive_key, since))
    if k.cmc_id:
        sources["cmc"] = _rows(conn, """select day, price, volume_24h as volume, market_cap as mcap
                                       from cmc_quote_daily where cmc_id = %s and day >= %s""", (k.cmc_id, since))
    if k.subject_id:  # a peer read by its archive key alone has no subject rows
        sources["history"] = _rows(conn, """select (ts at time zone 'utc')::date as day, (array_agg(price_usd order by ts desc))[1] as price
                                           from price_history where subject_id = %s and ts >= %s group by 1""", (k.subject_id, since))
        sources["snapshots"] = _rows(conn, """select day, price_usd as price, volume_24h_usd as volume, fdv_usd as mcap
                                             from market_snapshots where subject_id = %s and day >= %s""", (k.subject_id, since))
    return merge(sources)


def merge(sources: dict[str, dict[date, tuple]]) -> Daily:
    """The primary source and the others filling its gaps (price only)."""
    sources = {name: rows for name, rows in sources.items() if rows}
    if not sources:
        return Daily()
    order = ["theme", "cmc", "history", "snapshots"]
    primary = max(sources, key=lambda n: (len(sources[n]), -order.index(n) if n in order else 0))
    out = Daily(source=primary)
    for day, (p, v, m) in sources[primary].items():
        out.price[day] = p
        if v:
            out.volume[day] = v
        if m:
            out.mcap[day] = m
    for name in order:
        if name == primary or name not in sources:
            continue
        for day, (p, _v, _m) in sources[name].items():
            if day not in out.price:
                out.price[day] = p
                out.filled += 1
    return out


def benchmark(conn, stock: bool, days: int = 400, today: Optional[date] = None) -> tuple[str, Daily]:
    """BTC for a coin, SPY for a stock, from the theme archive (a year of
    each), else CoinMarketCap's BTC quotes."""
    today = today or date.today()
    since = today - timedelta(days=days)
    sym, key = ("SPY", "us:SPY") if stock else ("BTC", "bitcoin")
    sources = {"theme": _rows(conn, """select day, price_usd as price, volume_usd as volume, market_cap as mcap
                                      from theme_member_daily where coingecko_id = %s and day >= %s""", (key, since))}
    if not stock:
        sources["cmc"] = _rows(conn, """select q.day, q.price, q.volume_24h as volume, q.market_cap as mcap from cmc_quote_daily q
                                       where q.cmc_id = 1 and q.day >= %s""", (since,))
    return sym, merge(sources)
