"""Analogues: how setups like the asset's current one resolved, computed in
code.

The setup is four numbers read on a day: trend (the 30 day return against
the benchmark, in points), depth (the fall from the trailing 365 day high,
in percent), volume against price (the 7 day mean volume over the 30 day
mean) and breadth (the share of the asset's theme peers up against the
benchmark over 30 days, when it belongs to an adopted theme). Past days, in
the asset's own series and its peers' (the other members of its adopted
themes and the coins that share a CoinMarketCap category with it), whose
setup sits inside a band around today's are the analogues. Their forward
excess returns over 7, 30 and 90 days are the base rate, reported with n,
the median, the quartiles and the shares above +15% and below -15%.

One day a week is sampled per series (overlapping windows inflate n), the
forward window must lie inside the stored series, and every result carries
the caveat that a stored year is one market regime. The AI explains why this
case should differ from the base rate; it never computes one."""
from __future__ import annotations

import math
from dataclasses import dataclass, field
from datetime import date, datetime, timedelta, timezone
from typing import Optional

from . import calc, series as ser

HORIZONS = (7, 30, 90)
BANDS = {"trend": 10.0, "depth": 10.0, "volume": 0.35, "breadth": 20.0}
SAMPLE_EVERY_DAYS = 7
MAX_PEERS = 40
MIN_N = 5


@dataclass
class Setup:
    trend: Optional[float]      # 30 day excess return, points
    depth: Optional[float]      # percent below the trailing 365 day high (0 at the high)
    volume: Optional[float]     # log of the 7 day over 30 day mean volume
    breadth: Optional[float]    # percent of theme peers up against the benchmark over 30 days

    def words(self, bench: str) -> str:
        bits = []
        if self.trend is not None:
            bits.append(f"30 days {self.trend:+.1f} pts against {bench}")
        if self.depth is not None:
            bits.append(f"{self.depth:.0f}% below its 365 day high")
        if self.volume is not None:
            bits.append(f"volume {math.exp(self.volume):.2f}x its month")
        if self.breadth is not None:
            bits.append(f"theme breadth {self.breadth:.0f}%")
        return ", ".join(bits) or "no setup could be read"


@dataclass
class Result:
    setup: Setup
    bench: str
    own: int = 0                  # matched days in the asset's own series
    peers: int = 0                # matched days in peers' series
    peer_series: int = 0          # distinct peers that matched
    forward: dict[int, dict] = field(default_factory=dict)  # horizon -> calc.spread
    span_days: int = 0
    used: tuple[str, ...] = ()    # the setup features matched on

    @property
    def n(self) -> int:
        return self.own + self.peers


def setup_on(price: dict[date, float], volume: dict[date, float], bench: dict[date, float], day: date,
             breadth: Optional[float] = None) -> Setup:
    r = calc.change(price, day, 30, 2)
    b = calc.change(bench, day, 30, 2)
    trend = (r - b) if r is not None and b is not None else None
    window = [v for d, v in price.items() if day - timedelta(days=365) <= d <= day]
    now = price.get(day)
    depth = (1 - now / max(window)) * 100 if window and now else None
    vr, _ = calc.ratio(volume, day, 7, 30)
    vol = math.log(vr) if vr and vr > 0 else None
    return Setup(trend, depth, vol, breadth)


def _close(a: Setup, b: Setup) -> tuple[bool, tuple[str, ...]]:
    used = []
    for name, band in BANDS.items():
        x, y = getattr(a, name), getattr(b, name)
        if x is None or y is None:
            continue
        used.append(name)
        if abs(x - y) > band:
            return False, tuple(used)
    return len(used) >= 2, tuple(used)


def forward_excess(price: dict[date, float], bench: dict[date, float], day: date, h: int) -> Optional[float]:
    p0, p1 = calc.at(price, day, 1), calc.at(price, day + timedelta(days=h), 2)
    b0, b1 = calc.at(bench, day, 1), calc.at(bench, day + timedelta(days=h), 2)
    if not (p0 and p1 and b0 and b1):
        return None
    return ((p1 / p0) - (b1 / b0)) * 100


def breadth_series(peers: dict[str, ser.Daily], bench: dict[date, float]) -> dict[date, float]:
    """The share of peers up against the benchmark over 30 days, by day."""
    days = sorted({d for p in peers.values() for d in p.price})
    out = {}
    for d in days[::SAMPLE_EVERY_DAYS] + days[-1:]:
        b = calc.change(bench, d, 30, 2)
        if b is None:
            continue
        ups = n = 0
        for p in peers.values():
            r = calc.change(p.price, d, 30, 2)
            if r is None:
                continue
            n += 1
            ups += r > b
        if n >= 3:
            out[d] = ups / n * 100
    return out


def scan(target: Setup, series_by_key: dict[str, ser.Daily], own_key: str, bench: dict[date, float],
         breadth: dict[date, float], today: date) -> Result:
    res = Result(target, "")
    samples: dict[int, list[float]] = {h: [] for h in HORIZONS}
    peers_hit: set[str] = set()
    used_all: set[str] = set()
    first = None
    for key, d in series_by_key.items():
        days = sorted(d.price)
        if len(days) < 60:
            continue
        first = min(first, days[0]) if first else days[0]
        # one day a week per series: nearby days share most of their window
        for day in days[30::SAMPLE_EVERY_DAYS]:
            if day >= today - timedelta(days=min(HORIZONS)):
                break
            br = calc.at(breadth, day, 3) if breadth and target.breadth is not None else None
            s = setup_on(d.price, d.volume, bench, day, br)
            ok, used = _close(target, s)
            if not ok:
                continue
            used_all.update(used)
            hit = False
            for h in HORIZONS:
                fx = forward_excess(d.price, bench, day, h)
                if fx is not None:
                    samples[h].append(fx)
                    hit = True
            if hit:
                if key == own_key:
                    res.own += 1
                else:
                    res.peers += 1
                    peers_hit.add(key)
    res.peer_series = len(peers_hit)
    res.forward = {h: calc.spread(v) for h, v in samples.items()}
    res.span_days = (today - first).days if first else 0
    res.used = tuple(n for n in BANDS if n in used_all)
    return res


def peer_keys(conn, k: ser.Keys) -> list[ser.Keys]:
    """Other members of the asset's adopted themes, and coins sharing a
    CoinMarketCap category tag with it, as series keys (at most MAX_PEERS)."""
    rows = conn.execute(
        """select distinct m2.coingecko_id from theme_members m1
           join themes t on t.id = m1.theme_id and t.adopted_at is not null and t.status in ('active', 'weakening')
           join theme_members m2 on m2.theme_id = m1.theme_id and m2.removed_at is null and m2.role <> 'excluded'
           where m1.removed_at is null and (m1.subject_id::text = %s or m1.coingecko_id = %s) and m2.coingecko_id <> %s
           limit %s""", (k.subject_id, k.archive_key or "", k.archive_key or "", MAX_PEERS)).fetchall()
    keys = [r["coingecko_id"] for r in rows]
    out = [ser.Keys("", "stock" if c.startswith("us:") else "coin", c[3:] if c.startswith("us:") else c, c, "", c, None) for c in keys]
    if k.cmc_id and len(out) < MAX_PEERS:
        cats = conn.execute(
            """select b.cmc_id, coalesce(max(t.coingecko_id), '') as cg from cmc_asset_info a
               join cmc_asset_info b on b.cmc_id <> a.cmc_id and exists (
                    select 1 from jsonb_array_elements(a.tags) x, jsonb_array_elements(b.tags) y
                    where x->>'name' = y->>'name' and upper(coalesce(x->>'group', '')) <> 'OTHERS')
               left join subject_tokens t on t.cmc_id = b.cmc_id
               where a.cmc_id = %s group by b.cmc_id limit %s""", (k.cmc_id, MAX_PEERS - len(out))).fetchall()
        for r in cats:
            if r["cg"] and r["cg"] in keys:
                continue
            out.append(ser.Keys("", "coin", r["cg"] or str(r["cmc_id"]), "", "", r["cg"] or None, r["cmc_id"]))
    return out


def for_subject(conn, subject_id: str, today: Optional[date] = None) -> Optional[Result]:
    k = ser.keys_of(conn, subject_id)
    if k is None:
        return None
    return for_keys(conn, k, today)


def for_keys(conn, k: ser.Keys, today: Optional[date] = None, cache: Optional[dict] = None) -> Result:
    """The analogues for an asset named by its series keys (a theme member
    with no subject yet has only its archive key). cache, when given, keeps
    loaded series by key across calls (the theme upside pass reads every
    member's peers, which are the other members)."""
    today = today or datetime.now(timezone.utc).date()
    cache = cache if cache is not None else {}

    def load(key_: ser.Keys) -> ser.Daily:
        ck = key_.archive_key or key_.subject_id or str(key_.cmc_id)
        if ck not in cache:
            cache[ck] = ser.load(conn, key_, 800, today)
        return cache[ck]
    own = load(k)
    bkey = "__bench_spy__" if k.stock else "__bench_btc__"
    if bkey not in cache:
        cache[bkey] = ser.benchmark(conn, k.stock, 800, today)
    bench_sym, bench = cache[bkey]
    if own.n < 60 or bench.n < 60:
        return Result(Setup(None, None, None, None), bench_sym)
    peers = {}
    for pk in peer_keys(conn, k):
        d = load(pk)
        if d.n >= 60:
            peers[pk.archive_key or str(pk.cmc_id)] = d
    breadth = breadth_series(peers, bench.price) if len(peers) >= 3 else {}
    end = own.last
    target = setup_on(own.price, own.volume, bench.price, end, breadth.get(max(breadth)) if breadth else None)
    res = scan(target, {"__own__": own, **peers}, "__own__", bench.price, breadth, today)
    res.bench = bench_sym
    return res


def _band_words(name: str) -> str:
    return {"trend": f"{BANDS['trend']:g} pts of its trend", "depth": f"{BANDS['depth']:g} pts of its depth",
            "volume": f"a factor of {math.exp(BANDS['volume']):.2f} of its volume ratio",
            "breadth": f"{BANDS['breadth']:g} pts of its theme breadth"}[name]


def render(res: Optional[Result]) -> str:
    """The analogues block for the final review and the thesis build."""
    if res is None:
        return ""
    head = "ANALOGUES (base rates computed in code from stored daily series)"
    if res.n < MIN_N:
        why = "the stored series are too short" if not res.used else f"only {res.n} past days matched"
        return f"{head}: no usable base rate ({why}). Current setup: {res.setup.words(res.bench)}."
    lines = [head,
             f"  Current setup: {res.setup.words(res.bench)}. Matched within " + ", ".join(_band_words(n) for n in res.used) + ".",
             f"  Past days in that band: {res.own} in this asset's own series, {res.peers} across {res.peer_series} peers "
             f"(one day a week per series, over {res.span_days} days)."]
    for h in HORIZONS:
        sp = res.forward.get(h) or {"n": 0}
        if sp["n"] < MIN_N:
            lines.append(f"  {h} days later: n={sp['n']}, too few to read.")
            continue
        lines.append(f"  {h} days later, excess return against {res.bench}: median {sp['median']:+.1f}% "
                     f"(quartiles {sp['p25']:+.1f}% to {sp['p75']:+.1f}%), above +15% in {sp['above_15'] * 100:.0f}%, "
                     f"below -15% in {sp['below_minus_15'] * 100:.0f}% (n={sp['n']}).")
    lines.append("  One stored year is one market regime and nearby weeks overlap: a weak base rate. Say why this case should "
                 "differ from it, from the claims.")
    return "\n".join(lines)


def scenario_rates(res: Optional[Result], horizon: int = 30, band: float = 15.0) -> Optional[dict]:
    """The base rate as bear, base and bull shares at the horizon nearest the
    report's, for the final review to start its probabilities from."""
    if res is None or res.n < MIN_N:
        return None
    h = min(HORIZONS, key=lambda x: abs(x - horizon))
    sp = res.forward.get(h) or {"n": 0}
    if sp["n"] < MIN_N:
        return None
    bull = sp["above_15"]
    bear = sp["below_minus_15"]
    return {"horizon_days": h, "n": sp["n"], "bull": round(bull, 2), "bear": round(bear, 2), "base": round(1 - bull - bear, 2),
            "median": round(sp["median"], 1)}
