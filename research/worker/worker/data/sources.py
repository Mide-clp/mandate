"""One parser per endpoint: a decoded body (a Got) in, small facts and rows
out. Pure, so the tests run them on recorded responses. URLs and parameter
names are the ones verified live on 11 Oct 2026."""
from __future__ import annotations

import time
from typing import Any
from urllib.parse import quote

from . import Got, cg_api, fact, iso_from_unix, rnd

# --- DefiLlama ---------------------------------------------------------------
LLAMA = "https://api.llama.fi"
PROTOCOLS_URL = f"{LLAMA}/protocols"           # 2.4 MB list; read in code, cached an hour, never shown
# Fees and revenue: the summary with both charts excluded is about 3 KB;
# without the exclusions it is 70 to 160 KB per protocol.
FEE_TYPES = {"fees": "dailyFees", "revenue": "dailyRevenue", "holders_revenue": "dailyHoldersRevenue",
             "supply_side_revenue": "dailySupplySideRevenue"}


def fees_url(slug: str, data_type: str = "dailyFees", chart: bool = False) -> str:
    u = f"{LLAMA}/summary/fees/{quote(slug)}?dataType={data_type}"
    u += "&excludeTotalDataChartBreakdown=true"
    if not chart:
        u += "&excludeTotalDataChart=true"
    return u


def tvl_url(slug: str) -> str:
    return f"{LLAMA}/tvl/{quote(slug)}"     # one number, for a parent too


def find_protocol(protocols: list[dict[str, Any]], query: str) -> tuple[dict[str, Any] | None, list[dict[str, Any]], list[dict[str, Any]]]:
    """(match, children, candidates). A parent slug ("justlend") is not an
    entry of /protocols; its children carry parentProtocol "parent#<slug>"."""
    q = (query or "").strip().lower()
    if not q:
        return None, [], []
    children = [p for p in protocols if (p.get("parentProtocol") or "").lower() == f"parent#{q}"]
    for p in protocols:
        if (p.get("slug") or "").lower() == q:
            return p, [], []
    if children:
        return None, sorted(children, key=lambda p: -(p.get("tvl") or 0)), []
    exact = [p for p in protocols if (p.get("name") or "").lower() == q]
    if exact:
        return exact[0], [], []
    q2 = q.replace("-", " ")
    cands = [p for p in protocols if q2 in (p.get("name") or "").lower() or q in (p.get("slug") or "").lower()
             or q2 == (p.get("symbol") or "").lower()]
    cands.sort(key=lambda p: -(p.get("tvl") or 0))
    if len(cands) == 1:
        return cands[0], [], []
    return None, [], cands[:6]


def protocol_row(p: dict[str, Any]) -> dict[str, Any]:
    return {"name": p.get("name"), "slug": p.get("slug"), "category": p.get("category"), "chains": (p.get("chains") or [])[:4],
            "tvl_usd": rnd(p.get("tvl")), "change_7d_pct": rnd(p.get("change_7d"), 3), "mcap_usd": rnd(p.get("mcap")),
            "gecko_id": p.get("gecko_id")}


def protocol_facts(p: dict[str, Any], got: Got) -> list[dict[str, Any]]:
    out = [fact("tvl", p.get("tvl"), "USD", None, got, f"{p.get('name')} ({p.get('slug')}), DefiLlama current TVL"),
           fact("tvl_change_1d", p.get("change_1d"), "percent", None, got),
           fact("tvl_change_7d", p.get("change_7d"), "percent", None, got),
           fact("category", p.get("category"), "label", None, got),
           fact("chains", ", ".join((p.get("chains") or [])[:6]) or None, "list", None, got)]
    if p.get("mcap"):
        out.append(fact("token_mcap", p.get("mcap"), "USD", None, got, "DefiLlama's market cap for the protocol token"))
    if p.get("listedAt"):
        out.append(fact("listed_on_defillama", iso_from_unix(p.get("listedAt")), "date", None, got))
    return out


def fees_facts(d: dict[str, Any], got: Got, label: str = "fees") -> tuple[list[dict[str, Any]], list[str]]:
    """The summary's windowed totals. total30d and total1y are the source's
    own sums; annualised = 30d x 365/30 is ours and says so."""
    out = [fact(f"{label}_24h", d.get("total24h"), "USD", None, got),
           fact(f"{label}_7d", d.get("total7d"), "USD", None, got),
           fact(f"{label}_30d", d.get("total30d"), "USD", None, got),
           fact(f"{label}_1y", d.get("total1y"), "USD", None, got),
           fact(f"{label}_all_time", d.get("totalAllTime"), "USD", None, got)]
    if d.get("total30d"):
        out.append(fact(f"{label}_annualised_from_30d", float(d["total30d"]) * 365 / 30, "USD", None, got,
                        "computed: 30 day total x 365/30"))
    notes = []
    for child in (d.get("childProtocols") or [])[:4]:
        m = child.get("methodology") or {}
        if m:
            notes.append(f"{child.get('name')}: " + "; ".join(f"{k}: {v}" for k, v in list(m.items())[:4])[:400])
    if not d.get("childProtocols") and isinstance(d.get("methodology"), dict):
        notes.append("; ".join(f"{k}: {v}" for k, v in list(d["methodology"].items())[:4])[:400])
    return out, notes


def fees_window(d: dict[str, Any], days: int) -> tuple[float | None, float | None, str | None]:
    """Sum of the last `days` daily values in totalDataChart, the same for
    the window before it, and the last day's date."""
    chart = d.get("totalDataChart") or []
    pts = [(int(t), float(v)) for t, v in chart if v is not None]
    if not pts:
        return None, None, None
    pts.sort()
    last = pts[-days:]
    prev = pts[-2 * days:-days] if len(pts) >= 2 * days else []
    return sum(v for _, v in last), (sum(v for _, v in prev) if prev else None), iso_from_unix(pts[-1][0])


# --- CoinGecko ---------------------------------------------------------------
COIN_PARAMS = "localization=false&tickers=false&community_data=false&developer_data=false&sparkline=false"


def coin_url(coin_id: str) -> str:
    return f"{cg_api()}/coins/{quote(coin_id)}?{COIN_PARAMS}"


def contract_url(platform: str, address: str) -> str:
    return f"{cg_api()}/coins/{quote(platform)}/contract/{quote(address)}"


def tickers_url(coin_id: str) -> str:
    return f"{cg_api()}/coins/{quote(coin_id)}/tickers?depth=true&order=volume_desc"


def coin_facts(d: dict[str, Any], got: Got) -> list[dict[str, Any]]:
    md = d.get("market_data") or {}
    usd = lambda k: (md.get(k) or {}).get("usd") if isinstance(md.get(k), dict) else md.get(k)  # noqa: E731
    as_of = md.get("last_updated") or d.get("last_updated")
    mcap, fdv = usd("market_cap"), usd("fully_diluted_valuation")
    out = [fact("price", usd("current_price"), "USD", as_of, got, f"{d.get('name')} ({d.get('id')})"),
           fact("market_cap", mcap, "USD", as_of, got),
           fact("fully_diluted_valuation", fdv, "USD", as_of, got),
           fact("volume_24h", usd("total_volume"), "USD", as_of, got),
           fact("circulating_supply", md.get("circulating_supply"), "tokens", as_of, got),
           fact("total_supply", md.get("total_supply"), "tokens", as_of, got),
           fact("max_supply", md.get("max_supply"), "tokens", as_of, got),
           fact("price_change_7d", md.get("price_change_percentage_7d"), "percent", as_of, got),
           fact("price_change_30d", md.get("price_change_percentage_30d"), "percent", as_of, got),
           fact("price_change_1y", md.get("price_change_percentage_1y"), "percent", as_of, got),
           fact("all_time_high", usd("ath"), "USD", (md.get("ath_date") or {}).get("usd") if isinstance(md.get("ath_date"), dict) else None, got)]
    if mcap and fdv:
        out.append(fact("fdv_to_mcap", float(fdv) / float(mcap), "ratio", as_of, got, "computed: FDV / market cap"))
    if mcap and usd("total_volume"):
        out.append(fact("volume_to_mcap", float(usd("total_volume")) / float(mcap), "ratio", as_of, got, "computed"))
    if d.get("categories"):
        out.append(fact("categories", ", ".join(c for c in d["categories"][:6] if c), "list", as_of, got))
    plats = d.get("platforms") or {}
    if plats:
        out.append(fact("contracts", ", ".join(f"{k}:{v}" for k, v in list(plats.items())[:4] if k and v) or None, "list", as_of, got))
    return out


def ticker_rows(d: dict[str, Any], top: int = 5) -> tuple[list[dict[str, Any]], dict[str, Any]]:
    ts = [t for t in d.get("tickers") or [] if not t.get("is_stale") and not t.get("is_anomaly")]
    ts.sort(key=lambda t: -((t.get("converted_volume") or {}).get("usd") or 0))
    rows = [{"venue": (t.get("market") or {}).get("name"), "pair": f"{t.get('base', '')[:10]}/{t.get('target', '')[:10]}",
             "volume_24h_usd": rnd((t.get("converted_volume") or {}).get("usd")),
             "spread_pct": rnd(t.get("bid_ask_spread_percentage"), 3),
             "depth_plus2pct_usd": rnd(t.get("cost_to_move_up_usd")), "depth_minus2pct_usd": rnd(t.get("cost_to_move_down_usd")),
             "trust": t.get("trust_score"), "as_of": t.get("last_traded_at") or t.get("timestamp")} for t in ts[:top]]
    venues = {(t.get("market") or {}).get("identifier") for t in ts}
    summary = {"venues": len(venues), "tickers": len(ts),
               "volume_24h_usd": rnd(sum((t.get("converted_volume") or {}).get("usd") or 0 for t in ts))}
    return rows, summary


def markets_url(ids: list[str] | None = None, category: str | None = None, per_page: int = 10) -> str:
    u = f"{cg_api()}/coins/markets?vs_currency=usd&price_change_percentage=7d,30d&per_page={per_page}&page=1&order=market_cap_desc"
    if ids:
        u += "&ids=" + ",".join(quote(i) for i in ids)
    if category:
        u += "&category=" + quote(category)
    return u


def market_rows(d: list[dict[str, Any]]) -> list[dict[str, Any]]:
    out = []
    for c in d or []:
        mcap, fdv = c.get("market_cap"), c.get("fully_diluted_valuation")
        out.append({"id": c.get("id"), "symbol": (c.get("symbol") or "").upper(), "price_usd": rnd(c.get("current_price")),
                    "mcap_usd": rnd(mcap), "fdv_usd": rnd(fdv), "fdv_to_mcap": rnd(fdv / mcap, 3) if mcap and fdv else None,
                    "volume_24h_usd": rnd(c.get("total_volume")),
                    "change_7d_pct": rnd(c.get("price_change_percentage_7d_in_currency"), 3),
                    "change_30d_pct": rnd(c.get("price_change_percentage_30d_in_currency"), 3),
                    "as_of": c.get("last_updated")})
    return out


def categories_url() -> str:
    return f"{cg_api()}/coins/categories/list"


def match_category(cats: list[dict[str, Any]], q: str) -> tuple[str | None, list[str]]:
    ql = (q or "").strip().lower()
    for c in cats:
        if c.get("category_id", "").lower() == ql or (c.get("name") or "").lower() == ql:
            return c["category_id"], []
    near = [c["category_id"] for c in cats if ql and (ql in c.get("category_id", "") or ql in (c.get("name") or "").lower())]
    return None, near[:8]


# --- DexScreener and GeckoTerminal ------------------------------------------
DEXS = "https://api.dexscreener.com"
GT = "https://api.geckoterminal.com/api/v2"


def dex_pairs_url(chain_id: str, address: str) -> str:
    return f"{DEXS}/token-pairs/v1/{quote(chain_id)}/{quote(address)}"


def gt_pools_url(network: str, address: str) -> str:
    return f"{GT}/networks/{quote(network)}/tokens/{quote(address)}/pools?page=1"


def dex_rows(pairs: list[dict[str, Any]], top: int = 5) -> tuple[list[dict[str, Any]], dict[str, Any]]:
    pairs = sorted(pairs or [], key=lambda p: -((p.get("liquidity") or {}).get("usd") or 0))
    rows = []
    for p in pairs[:top]:
        tx = (p.get("txns") or {}).get("h24") or {}
        rows.append({"dex": p.get("dexId"), "pair": p.get("pairAddress"),
                     "quote": (p.get("quoteToken") or {}).get("symbol"),
                     "liquidity_usd": rnd((p.get("liquidity") or {}).get("usd")),
                     "volume_24h_usd": rnd((p.get("volume") or {}).get("h24")),
                     "txns_24h": (tx.get("buys") or 0) + (tx.get("sells") or 0),
                     "price_usd": rnd(p.get("priceUsd")), "created": iso_from_unix(p.get("pairCreatedAt"))})
    liq = sum((p.get("liquidity") or {}).get("usd") or 0 for p in pairs)
    vol = sum((p.get("volume") or {}).get("h24") or 0 for p in pairs)
    mcap = next((p.get("marketCap") or p.get("fdv") for p in pairs if p.get("marketCap") or p.get("fdv")), None)
    return rows, {"pairs": len(pairs), "liquidity_usd": liq, "volume_24h_usd": vol, "mcap_usd": mcap}


def gt_rows(d: dict[str, Any], top: int = 5) -> tuple[list[dict[str, Any]], dict[str, Any]]:
    pools = []
    for p in d.get("data") or []:
        a = p.get("attributes") or {}
        dex = (((p.get("relationships") or {}).get("dex") or {}).get("data") or {}).get("id")
        pools.append({"dex": dex, "pair": a.get("address"), "name": a.get("name"),
                      "liquidity_usd": rnd(a.get("reserve_in_usd")), "volume_24h_usd": rnd((a.get("volume_usd") or {}).get("h24")),
                      "txns_24h": sum(((a.get("transactions") or {}).get("h24") or {}).get(k) or 0 for k in ("buys", "sells")),
                      "created": a.get("pool_created_at")})
    pools.sort(key=lambda r: -(float(r["liquidity_usd"] or 0)))
    liq = sum(float(r["liquidity_usd"] or 0) for r in pools)
    vol = sum(float(r["volume_24h_usd"] or 0) for r in pools)
    return pools[:top], {"pairs": len(pools), "liquidity_usd": liq, "volume_24h_usd": vol, "mcap_usd": None}


def _scaled(raw: Any, decimals: int) -> float | None:
    """An integer amount in base units as tokens."""
    try:
        return int(str(raw).split(".")[0]) / (10 ** decimals)
    except (TypeError, ValueError):
        return None


# --- Blockscout ------------------------------------------------------------------
# A keyless instance (eth.blockscout.com answers; base and robinhoodchain
# .blockscout.com sit behind a Cloudflare browser check) or the PRO API,
# https://api.blockscout.com/<chain id>/api/v2/..., with ?apikey=. Verified
# with the operator's free key on 11 Oct 2026: /tokens/<a>, /tokens/<a>/holders,
# /addresses/<a> and /smart-contracts/<a> answer on Ethereum (1) and Robinhood
# Chain (4663) exactly as the instance API documents them; Base (8453) is a
# "featured chain" that answers 402 on the free plan. The keyless instance is
# preferred where one answers: it costs no credits.

def bs_base(info: dict[str, str], apikey: str) -> str | None:
    if info.get("blockscout"):
        return f"https://{info['blockscout']}/api/v2"
    if apikey and info.get("chain_id") and not info.get("no_pro") and not info.get("pro_paid"):
        return f"https://api.blockscout.com/{info['chain_id']}/api/v2"
    return None


def with_key(url: str, apikey: str) -> str:
    if not apikey or "api.blockscout.com" not in url:
        return url
    return url + ("&" if "?" in url else "?") + "apikey=" + quote(apikey)


def bs_token_url(base: str, address: str) -> str:
    return f"{base}/tokens/{quote(address)}"


def bs_holders_url(base: str, address: str) -> str:
    return f"{base}/tokens/{quote(address)}/holders"


def bs_address_url(base: str, address: str) -> str:
    return f"{base}/addresses/{quote(address)}"


def bs_contract_facts(d: dict[str, Any], got: Got) -> list[dict[str, Any]]:
    """Verification, proxy and creator from /addresses/<a> (1 KB)."""
    impls = ", ".join(f"{i.get('name') or '?'} {i.get('address_hash')}" for i in (d.get("implementations") or [])[:3])
    return [fact("is_contract", d.get("is_contract"), "flag", None, got),
            fact("source_verified", d.get("is_verified"), "flag", None, got),
            fact("proxy_type", d.get("proxy_type") or "none", "label", None, got),
            fact("implementation", impls or None, "address", None, got),
            fact("creator", d.get("creator_address_hash"), "address", None, got),
            fact("creation_tx", d.get("creation_transaction_hash"), "tx", None, got)]


def bs_token_facts(d: dict[str, Any], got: Got) -> tuple[list[dict[str, Any]], int, float | None]:
    dec = int(d.get("decimals") or 0)
    supply = _scaled(d.get("total_supply"), dec)
    return ([fact("holders_count", int(d["holders_count"]) if d.get("holders_count") else None, "holders", None, got,
                  f"{d.get('name')} ({d.get('symbol')})"),
             fact("total_supply", supply, "tokens", None, got),
             fact("token_type", d.get("type"), "label", None, got)], dec, supply)


def bs_holder_rows(d: dict[str, Any], decimals: int, supply: float | None, top: int) -> list[dict[str, Any]]:
    rows = []
    for it in (d.get("items") or [])[:top]:
        a = it.get("address") or {}
        bal = _scaled(it.get("value"), decimals)
        tags = [t.get("name") for t in ((a.get("metadata") or {}).get("tags") or []) if t.get("name")]
        rows.append({"address": a.get("hash"), "balance": rnd(bal), "share_pct": rnd(bal / supply * 100, 4) if bal and supply else None,
                     "is_contract": bool(a.get("is_contract")), "tag": a.get("name") or (tags[0] if tags else None)})
    return rows


# --- DefiLlama yields and stablecoins ---------------------------------------------
YIELDS_URL = "https://yields.llama.fi/pools"                                    # 11.6 MB; read in code, cached an hour
STABLECOINS_URL = "https://stablecoins.llama.fi/stablecoins?includePrices=true"  # 0.56 MB; read in code, cached an hour


def match_pools(pools: list[dict[str, Any]], project: str = "", symbol: str = "", chain: str = "",
                min_tvl: float = 0) -> list[dict[str, Any]]:
    pr, sy, ch = project.strip().lower(), symbol.strip().lower(), chain.strip().lower()
    out = []
    for p in pools or []:
        if pr and (p.get("project") or "").lower() != pr:
            continue
        if sy and sy not in (p.get("symbol") or "").lower().split("-") and sy != (p.get("symbol") or "").lower():
            continue
        if ch and (p.get("chain") or "").lower() != ch:
            continue
        if (p.get("tvlUsd") or 0) < min_tvl or p.get("outlier"):
            continue
        out.append(p)
    out.sort(key=lambda p: -(p.get("tvlUsd") or 0))
    return out


def pool_row(p: dict[str, Any]) -> dict[str, Any]:
    return {"project": p.get("project"), "chain": p.get("chain"), "symbol": (p.get("symbol") or "")[:24],
            "tvl_usd": rnd(p.get("tvlUsd")), "apy_pct": rnd(p.get("apy"), 4), "apy_base_pct": rnd(p.get("apyBase"), 4),
            "apy_reward_pct": rnd(p.get("apyReward"), 4), "apy_mean_30d_pct": rnd(p.get("apyMean30d"), 4),
            "apy_change_30d_pts": rnd(p.get("apyPct30D"), 3), "stablecoin": p.get("stablecoin"), "il_risk": p.get("ilRisk"),
            "meta": (p.get("poolMeta") or None)}


def pools_facts(pools: list[dict[str, Any]], got: Got, label: str) -> list[dict[str, Any]]:
    tvl = sum(p.get("tvlUsd") or 0 for p in pools)
    out = [fact("pools", len(pools), "pools", None, got, label),
           fact("pools_tvl", tvl, "USD", None, got)]
    if tvl:
        w = sum((p.get("tvlUsd") or 0) * (p.get("apy") or 0) for p in pools) / tvl
        out.append(fact("tvl_weighted_apy", w, "percent", None, got, "computed: APY weighted by pool TVL"))
        base = [p for p in pools if p.get("apyBase") is not None]
        btvl = sum(p.get("tvlUsd") or 0 for p in base)
        if btvl:
            out.append(fact("tvl_weighted_base_apy", sum((p.get("tvlUsd") or 0) * p["apyBase"] for p in base) / btvl, "percent",
                            None, got, "computed: fee or interest APY without token rewards"))
    return out


def _usd(d: Any) -> float | None:
    if isinstance(d, dict):
        v = d.get("peggedUSD")
        if v is None and d:
            v = next(iter(d.values()))
        return float(v) if isinstance(v, (int, float)) else None
    return None


def find_stablecoin(assets: list[dict[str, Any]], q: str) -> tuple[dict[str, Any] | None, list[dict[str, Any]]]:
    ql = (q or "").strip().lower()
    for a in assets:
        if ql in ((a.get("symbol") or "").lower(), (a.get("name") or "").lower(), (a.get("gecko_id") or "").lower(), str(a.get("id"))):
            return a, []
    near = [a for a in assets if ql and (ql in (a.get("name") or "").lower() or ql in (a.get("symbol") or "").lower())]
    near.sort(key=lambda a: -(_usd(a.get("circulating")) or 0))
    return (near[0], []) if len(near) == 1 else (None, near[:6])


def stablecoin_row(a: dict[str, Any], total: float) -> dict[str, Any]:
    now = _usd(a.get("circulating"))
    week, month = _usd(a.get("circulatingPrevWeek")), _usd(a.get("circulatingPrevMonth"))
    return {"symbol": a.get("symbol"), "name": a.get("name"), "peg": a.get("pegType"), "mechanism": a.get("pegMechanism"),
            "circulating_usd": rnd(now), "share_pct": rnd(now / total * 100, 4) if now and total else None,
            "change_7d_pct": rnd((now - week) / week * 100, 4) if now and week else None,
            "change_30d_pct": rnd((now - month) / month * 100, 4) if now and month else None,
            "price": rnd(a.get("price"), 6), "chains": len(a.get("chains") or [])}


def stablecoin_facts(a: dict[str, Any], total: float, got: Got) -> list[dict[str, Any]]:
    r = stablecoin_row(a, total)
    top_chains = ", ".join((a.get("chains") or [])[:6]) or None
    return [fact("circulating", r["circulating_usd"], "USD", None, got, f"{a.get('name')} ({a.get('symbol')}), {a.get('pegType')}"),
            fact("share_of_all_stablecoins", r["share_pct"], "percent", None, got, "computed: of every stablecoin with the same peg DefiLlama tracks"),
            fact("supply_change_7d", r["change_7d_pct"], "percent", None, got, "computed from circulatingPrevWeek"),
            fact("supply_change_30d", r["change_30d_pct"], "percent", None, got, "computed from circulatingPrevMonth"),
            fact("price", a.get("price"), "USD", None, got, "a peg below 0.99 or above 1.01 is a depeg"),
            fact("peg_mechanism", a.get("pegMechanism"), "label", None, got),
            fact("chains", top_chains, "list", None, got, f"{len(a.get('chains') or [])} chains")]


def stablecoins_total(assets: list[dict[str, Any]], peg: str = "peggedUSD") -> float:
    return sum(_usd(a.get("circulating")) or 0 for a in assets if a.get("pegType") == peg)


# --- Solana JSON-RPC ---------------------------------------------------------

def rpc(method: str, params: list[Any]) -> dict[str, Any]:
    return {"jsonrpc": "2.0", "id": 1, "method": method, "params": params}


def rpc_result(d: dict[str, Any], what: str) -> Any:
    from . import DataUnavailable
    if d.get("error"):
        e = d["error"]
        raise DataUnavailable(f"Solana RPC {what}: {e.get('code')} {str(e.get('message'))[:160]}")
    return d.get("result")


# Helius DAS getTokenAccounts: every token account of a mint, 1,000 a page,
# cursor paged, zero balances left out (verified 11 Oct 2026: a portfolio
# memecoin 856 accounts in one page, JUP 1,000 a page with a cursor). Each
# page is one DAS call (10 Helius credits). The count is capped.
SOL_HOLDER_PAGE = 1000
SOL_HOLDER_PAGES = 5


def das_token_accounts(mint: str, cursor: str | None) -> dict[str, Any]:
    params: dict[str, Any] = {"mint": mint, "limit": SOL_HOLDER_PAGE, "options": {"showZeroBalance": False}}
    if cursor:
        params["cursor"] = cursor
    return {"jsonrpc": "2.0", "id": 1, "method": "getTokenAccounts", "params": params}


def sol_mint_facts(res: dict[str, Any], got: Got) -> list[dict[str, Any]]:
    from . import DataUnavailable
    v = (res or {}).get("value")
    if not v:
        raise DataUnavailable("Solana: no account at this address; it is not a mint")
    data = v.get("data") or {}
    parsed = data.get("parsed") if isinstance(data, dict) else None
    if not parsed or parsed.get("type") != "mint":
        raise DataUnavailable("Solana: this address is not a token mint")
    info = parsed.get("info") or {}
    dec = int(info.get("decimals") or 0)
    program = {"TokenkegQfeZyiNwAJbNbGKPFXCWuBvf9Ss623VQ5DA": "spl-token",
               "TokenzQdBNbLqP5VEhdkAS6EPFLC1PHnBqCXEpPxuEb": "token-2022"}.get(v.get("owner"), v.get("owner"))
    exts = [e.get("extension") for e in info.get("extensions") or [] if isinstance(e, dict)]
    slot = ((res or {}).get("context") or {}).get("slot")
    out = [fact("mint_authority", info.get("mintAuthority") or "none (supply is fixed)", "address", None, got),
           fact("freeze_authority", info.get("freezeAuthority") or "none (accounts cannot be frozen)", "address", None, got),
           fact("supply", _scaled(info.get("supply"), dec), "tokens", None, got),
           fact("decimals", dec, "digits", None, got),
           fact("token_program", program, "program", None, got, f"read at slot {slot}" if slot else None)]
    if exts:
        out.append(fact("token_2022_extensions", ", ".join(str(e) for e in exts), "list", None, got,
                        "transfer fees, permanent delegates or transfer hooks change what holders can do"))
    return out


# --- EVM JSON-RPC ------------------------------------------------------------

def evm_contract_facts(rpc_url_label: str, owner: str | None, owner_fn: str | None, impl: str | None, admin: str | None,
                       found: dict[str, list[str]], code_len: int, got: Got) -> tuple[list[dict[str, Any]], list[str]]:
    if owner:
        owner_v = owner
    elif owner_fn:
        owner_v = f"renounced ({owner_fn} returns the zero address)"
    else:
        owner_v = "none (no owner() or getOwner() function)"
    out = [fact("owner", owner_v, "address", None, got, f"read with {owner_fn}" if owner and owner_fn else None),
           fact("eip1967_implementation", impl or "none (not an EIP-1967 proxy)", "address", None, got),
           fact("eip1967_admin", admin, "address", None, got),
           fact("bytecode_bytes", code_len, "bytes", None, got)]
    for name, sigs in found.items():
        out.append(fact(f"can_{name}", ", ".join(sigs), "functions", None, got,
                        "selector present in the deployed bytecode; who may call it is the owner or role holder"))
    notes = []
    if not found:
        notes.append("no privileged mint, pause, blacklist, fee, limit or upgrade selector found in the bytecode "
                     "(a proxy's logic lives in its implementation, scanned when one is set)")
    return out, notes


# --- Sui GraphQL -----------------------------------------------------------------
SUI_GQL = "https://graphql.mainnet.sui.io/graphql"
SUI_META_QUERY = ("query($t: String!) { coinMetadata(coinType: $t) { name symbol decimals supply supplyState "
                  "regulatedState allowGlobalPause } }")


def sui_facts(d: dict[str, Any], got: Got) -> list[dict[str, Any]]:
    from . import DataUnavailable
    if d.get("errors"):
        raise DataUnavailable(f"Sui GraphQL: {str(d['errors'][0].get('message'))[:200]}")
    m = ((d.get("data") or {}).get("coinMetadata"))
    if not m:
        raise DataUnavailable("Sui: no coin metadata for this coin type (give the full type, 0x...::module::NAME)")
    dec = int(m.get("decimals") or 0)
    state = m.get("supplyState")
    return [fact("supply", _scaled(m.get("supply"), dec), "tokens", None, got, f"{m.get('name')} ({m.get('symbol')})"),
            fact("supply_state", state or "mintable (the TreasuryCap holder can mint)", "label", None, got,
                 "FIXED: no more can be minted; BURN_ONLY: supply can only fall"),
            fact("regulated", m.get("regulatedState"), "label", None, got, "REGULATED coins carry a deny list (addresses can be frozen)"),
            fact("global_pause_allowed", m.get("allowGlobalPause"), "flag", None, got),
            fact("decimals", dec, "digits", None, got)]


# --- GitHub ------------------------------------------------------------------
GH = "https://api.github.com"


def repo_facts(d: dict[str, Any], got: Got) -> list[dict[str, Any]]:
    return [fact("stars", d.get("stargazers_count"), "stars", None, got, d.get("full_name")),
            fact("forks", d.get("forks_count"), "forks", None, got),
            fact("open_issues", d.get("open_issues_count"), "issues and PRs", None, got),
            fact("last_push", d.get("pushed_at"), "date", None, got),
            fact("created", d.get("created_at"), "date", None, got),
            fact("archived", d.get("archived"), "flag", None, got),
            fact("fork_of_another_repo", d.get("fork"), "flag", None, got)]


def commit_facts(commits: list[dict[str, Any]], got: Got, days: int) -> list[dict[str, Any]]:
    n = len(commits or [])
    authors = {((c.get("author") or {}).get("login") or ((c.get("commit") or {}).get("author") or {}).get("email")) for c in commits or []}
    last = ((commits or [{}])[0].get("commit") or {}).get("committer", {}).get("date") if commits else None
    return [fact(f"commits_last_{days}d", f"{n}+" if n >= 100 else n, "commits", None, got, "default branch"),
            fact(f"commit_authors_last_{days}d", len(authors - {None}), "authors", None, got),
            fact("last_commit", last, "date", None, got)]


def since(days: int) -> str:
    return time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(time.time() - days * 86400))
