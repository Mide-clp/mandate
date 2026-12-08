"""The typed data tools. Each takes a few named arguments, calls the right
endpoints with the right parameters, and returns compact JSON: facts with
value, unit, as_of, source_url and retrieved_at, sometimes a short table of
rows, and notes. Failures are DataUnavailable sentences."""
from __future__ import annotations

import json
from typing import Any

from . import (DataUnavailable, Got, capability, cg_headers, chain_info, fact, get_json, helius_url, key, norm_chain, result, rnd)
from . import evm, sources as S
from ..tools import REGISTRY, ToolContext, ToolSpec

LLAMA_TTL = 900
LIST_TTL = 3600


def _str(args: dict[str, Any], name: str, required: bool = True) -> str:
    v = str(args.get(name) or "").strip()
    if required and not v:
        raise DataUnavailable(f"{name} is required")
    return v


def _int(args: dict[str, Any], name: str, default: int, lo: int, hi: int) -> int:
    try:
        v = int(args.get(name) or default)
    except (TypeError, ValueError):
        v = default
    return max(lo, min(hi, v))


def _cg_headers() -> dict[str, str]:
    return cg_headers()


# --- DefiLlama ----------------------------------------------------------------

async def _protocols(ctx: ToolContext) -> Got:
    return await get_json(ctx, S.PROTOCOLS_URL, source="DefiLlama", ttl=LIST_TTL)


async def _fees(ctx: ToolContext, slug: str, data_type: str = "dailyFees", chart: bool = False) -> Got:
    return await get_json(ctx, S.fees_url(slug, data_type, chart), source="DefiLlama", ttl=LLAMA_TTL,
                          errors={400: f"DefiLlama has no {data_type} data for {slug} (no fees adapter for this slug)",
                                  404: f"DefiLlama has no {data_type} data for {slug}"})


async def protocol_overview(ctx: ToolContext, args: dict[str, Any]) -> str:
    q = _str(args, "name")
    got = await _protocols(ctx)
    p, children, cands = S.find_protocol(got.data, q)
    notes: list[str] = []
    rows: list[dict[str, Any]] | None = None
    if p is not None:
        facts = S.protocol_facts(p, got)
        slug = p["slug"]
        if p.get("parentProtocol"):
            parent = p["parentProtocol"].split("#", 1)[-1]
            notes.append(f"part of the parent protocol {parent}; protocol_overview('{parent}') shows its siblings")
    elif children:
        slug = q.lower()
        tg = await get_json(ctx, S.tvl_url(slug), source="DefiLlama", ttl=LLAMA_TTL)
        facts = [fact("tvl", tg.data if isinstance(tg.data, (int, float)) else None, "USD", None, tg,
                      f"{slug}: parent protocol, total over its {len(children)} child protocols")]
        rows = [S.protocol_row(c) for c in children[:8]]
        notes.append("rows are the child protocols; use their slugs with protocol_fees or compare_protocols")
    elif cands:
        return result("protocol_overview", q, [], [S.protocol_row(c) for c in cands],
                      ["no exact match: call again with one of these slugs"])
    else:
        raise DataUnavailable(f"DefiLlama lists no protocol matching {q!r}; try category_protocols to browse a category")
    try:
        fg = await _fees(ctx, slug)
        ff, fnotes = S.fees_facts(fg.data, fg)
        facts += [f for f in ff if f["fact"] in ("fees_24h", "fees_30d", "fees_1y", "fees_annualised_from_30d")]
        notes += fnotes[:2]
    except DataUnavailable as exc:
        notes.append(str(exc))
    return result("protocol_overview", slug, facts, rows, notes)


async def protocol_fees(ctx: ToolContext, args: dict[str, Any]) -> str:
    slug = _str(args, "slug").lower()
    days = _int(args, "days", 30, 1, 365)
    kind = _str(args, "data_type", required=False) or "fees"
    if kind not in S.FEE_TYPES:
        raise DataUnavailable(f"data_type must be one of {', '.join(S.FEE_TYPES)}")
    g = await _fees(ctx, slug, S.FEE_TYPES[kind], chart=True)
    total, prev, last_day = S.fees_window(g.data, days)
    facts = [fact(f"{kind}_last_{days}d", total, "USD", last_day, g, f"sum of the last {days} daily values"),
             fact(f"{kind}_previous_{days}d", prev, "USD", last_day, g)]
    if total is not None and prev:
        facts.append(fact(f"{kind}_change_{days}d", (total - prev) / prev * 100, "percent", last_day, g, "computed"))
    if total is not None:
        facts.append(fact(f"{kind}_annualised_from_{days}d", total * 365 / days, "USD", last_day, g, f"computed: x 365/{days}"))
    ff, notes = S.fees_facts(g.data, g, kind)
    facts += [f for f in ff if f["fact"] in (f"{kind}_24h", f"{kind}_1y", f"{kind}_all_time")]
    return result("protocol_fees", slug, facts, None, notes[:3])


async def category_protocols(ctx: ToolContext, args: dict[str, Any]) -> str:
    cat = _str(args, "category").lower()
    chain = _str(args, "chain", required=False).lower()
    top = _int(args, "top", 10, 1, 20)
    got = await _protocols(ctx)
    members = [p for p in got.data if (p.get("category") or "").lower() == cat]
    if not members:
        cats = sorted({p.get("category") for p in got.data if p.get("category")})
        near = [c for c in cats if cat in c.lower()] or cats[:40]
        raise DataUnavailable(f"no DefiLlama category {cat!r}; categories include: {', '.join(near[:40])}")
    if chain:
        members = [p for p in members if any(chain == (c or "").lower() for c in p.get("chains") or [])]
    members.sort(key=lambda p: -(p.get("tvl") or 0))
    total = sum(p.get("tvl") or 0 for p in members)
    facts = [fact("category_tvl", total, "USD", None, got, f"{cat}{' on ' + chain if chain else ''}, {len(members)} protocols"),
             fact("protocols_in_category", len(members), "protocols", None, got)]
    return result("category_protocols", cat, facts, [S.protocol_row(p) for p in members[:top]],
                  ["rows are the largest by TVL; pass slugs to compare_protocols for fees and multiples"])


async def compare_protocols(ctx: ToolContext, args: dict[str, Any]) -> str:
    slugs = args.get("slugs") or []
    if isinstance(slugs, str):
        slugs = [s.strip() for s in slugs.split(",")]
    slugs = [str(s).strip().lower() for s in slugs if str(s).strip()][:6]
    if not slugs:
        raise DataUnavailable("slugs is required: two to six DefiLlama slugs")
    got = await _protocols(ctx)
    by_slug = {(p.get("slug") or "").lower(): p for p in got.data}
    rows, notes = [], []
    for slug in slugs:
        row: dict[str, Any] = {"slug": slug, "source_urls": []}
        p = by_slug.get(slug)
        if p is not None:
            row.update({"name": p.get("name"), "category": p.get("category"), "tvl_usd": rnd(p.get("tvl")), "mcap_usd": rnd(p.get("mcap"))})
            row["source_urls"].append(got.url)
        else:
            try:
                tg = await get_json(ctx, S.tvl_url(slug), source="DefiLlama", ttl=LLAMA_TTL)
                row["tvl_usd"] = rnd(tg.data) if isinstance(tg.data, (int, float)) else None
                row["source_urls"].append(tg.url)
            except DataUnavailable as exc:
                notes.append(f"{slug}: {exc}")
                continue
        for kind, dt in (("fees", "dailyFees"), ("revenue", "dailyRevenue")):
            try:
                fg = await _fees(ctx, slug, dt)
                row[f"{kind}_30d_usd"] = rnd(fg.data.get("total30d"))
                row["source_urls"].append(fg.url)
            except DataUnavailable:
                row[f"{kind}_30d_usd"] = None
        mcap, tvl = row.get("mcap_usd"), row.get("tvl_usd")
        if mcap and tvl:
            row["mcap_to_tvl"] = rnd(mcap / tvl, 4)
        for kind in ("fees", "revenue"):
            v = row.get(f"{kind}_30d_usd")
            if mcap and v:
                row[f"mcap_to_annual_{kind}"] = rnd(mcap / (v * 365 / 30), 4)
        row["retrieved_at"] = got.fetched_at
        rows.append(row)
    if any(r.get("mcap_usd") is None for r in rows):
        notes.append("mcap is null where DefiLlama has no token for the protocol (or it is a child); token_market gives a "
                     "token's market cap, for example a liquid staking token's")
    notes.append("annual = 30 day total x 365/30, computed; as_of is retrieved_at (DefiLlama current values)")
    return result("compare_protocols", ", ".join(slugs), [], rows, notes)


async def protocol_yields(ctx: ToolContext, args: dict[str, Any]) -> str:
    project = _str(args, "project", required=False)
    symbol = _str(args, "symbol", required=False)
    chain = _str(args, "chain", required=False)
    top = _int(args, "top", 8, 1, 15)
    if not (project or symbol):
        raise DataUnavailable("give a DefiLlama project slug (for example lido, aave-v3) or a token symbol")
    got = await get_json(ctx, S.YIELDS_URL, source="DefiLlama yields", ttl=LIST_TTL)
    pools = S.match_pools((got.data or {}).get("data") or [], project, symbol, chain, min_tvl=10_000)
    label = ", ".join(x for x in (f"project {project}" if project else "", f"symbol {symbol}" if symbol else "",
                                  f"on {chain}" if chain else "") if x)
    if not pools:
        projects = sorted({p.get("project") for p in (got.data or {}).get("data") or []
                           if project and project.lower() in (p.get("project") or "")})
        hint = f"; close project slugs: {', '.join(projects[:8])}" if projects else ""
        raise DataUnavailable(f"DefiLlama yields has no pool over 10,000 USD TVL for {label}{hint}")
    rows = [S.pool_row(p) for p in pools[:top]]
    return result("protocol_yields", label, S.pools_facts(pools, got, label), rows,
                  ["apy is the current rate in percent (base plus reward); apy_mean_30d is DefiLlama's 30 day mean; "
                   "reward APY is paid in tokens and falls with their price", "pools under 10,000 USD TVL and outliers are left out"])


async def stablecoin_supply(ctx: ToolContext, args: dict[str, Any]) -> str:
    q = _str(args, "stablecoin", required=False)
    top = _int(args, "top", 8, 1, 15)
    got = await get_json(ctx, S.STABLECOINS_URL, source="DefiLlama stablecoins", ttl=LIST_TTL)
    assets = (got.data or {}).get("peggedAssets") or []
    total = S.stablecoins_total(assets)
    if q:
        a, near = S.find_stablecoin(assets, q)
        if a is None:
            if near:
                return result("stablecoin_supply", q, [], [S.stablecoin_row(x, total) for x in near],
                              ["no exact match: call again with one of these symbols"])
            raise DataUnavailable(f"DefiLlama tracks no stablecoin matching {q!r}")
        peg_total = S.stablecoins_total(assets, a.get("pegType") or "peggedUSD")
        facts = S.stablecoin_facts(a, peg_total, got)
        return result("stablecoin_supply", a.get("symbol") or q, facts, None,
                      [f"share is of all {a.get('pegType')} stablecoins DefiLlama tracks"])
    usd = [a for a in assets if a.get("pegType") == "peggedUSD"]
    usd.sort(key=lambda a: -(S._usd(a.get("circulating")) or 0))
    prev = sum(S._usd(a.get("circulatingPrevMonth")) or 0 for a in usd)
    facts = [fact("usd_stablecoins_circulating", total, "USD", None, got, f"{len(usd)} USD-pegged assets"),
             fact("usd_stablecoins_change_30d", (total - prev) / prev * 100 if prev else None, "percent", None, got,
                  "computed from circulatingPrevMonth")]
    return result("stablecoin_supply", "all USD stablecoins", facts, [S.stablecoin_row(a, total) for a in usd[:top]])


# --- CoinGecko ------------------------------------------------------------------

# (CoinGecko platform, address) of a chain's own coin to its CoinGecko id.
NATIVE_COINS = {("solana", "So11111111111111111111111111111111111111112"): "solana"}


async def token_market(ctx: ToolContext, args: dict[str, Any]) -> str:
    cid = _str(args, "coingecko_id", required=False)
    address = _str(args, "address", required=False)
    chain = _str(args, "chain", required=False)
    with_tickers = args.get("tickers", True) is not False
    h = _cg_headers()
    if cid:
        g = await get_json(ctx, S.coin_url(cid), source="CoinGecko", headers=h, ttl=300,
                           errors={404: f"CoinGecko has no coin with id {cid!r}"})
    elif address and chain and NATIVE_COINS.get((chain_info(chain)["cg"], address)):
        # a chain's own coin under its token address (SOL's is the
        # wrapped-SOL mint): CoinGecko's contract lookup answers with the
        # wrapper, a $0.8B token, not the $35B coin
        nid = NATIVE_COINS[(chain_info(chain)["cg"], address)]
        g = await get_json(ctx, S.coin_url(nid), source="CoinGecko", headers=h, ttl=300,
                           errors={404: f"CoinGecko has no coin with id {nid!r}"})
    elif address and chain:
        info = chain_info(chain)
        g = await get_json(ctx, S.contract_url(info["cg"], address), source="CoinGecko", headers=h, ttl=300,
                           errors={404: f"CoinGecko does not list {address} on {info['name']}; try dex_pairs"})
    else:
        raise DataUnavailable("give coingecko_id, or chain and address")
    facts = S.coin_facts(g.data, g)
    rows = None
    notes = []
    if with_tickers and g.data.get("id"):
        try:
            tg = await get_json(ctx, S.tickers_url(g.data["id"]), source="CoinGecko", headers=h, ttl=300)
            rows, summ = S.ticker_rows(tg.data)
            facts += [fact("venues", summ["venues"], "venues", None, tg, "markets with a fresh ticker"),
                      fact("ticker_volume_24h", summ["volume_24h_usd"], "USD", None, tg)]
            notes.append("rows: top venues by 24h volume with spread and the USD needed to move price 2 percent each way")
        except DataUnavailable as exc:
            notes.append(f"tickers: {exc}")
    return result("token_market", g.data.get("id") or cid or address, facts, rows, notes)


async def market_peers(ctx: ToolContext, args: dict[str, Any]) -> str:
    ids = args.get("ids") or []
    if isinstance(ids, str):
        ids = [i.strip() for i in ids.split(",")]
    ids = [str(i).strip() for i in ids if str(i).strip()][:20]
    category = _str(args, "category", required=False)
    top = _int(args, "top", 10, 1, 25)
    h = _cg_headers()
    notes = []
    if category:
        cg = await get_json(ctx, S.categories_url(), source="CoinGecko", headers=h, ttl=86400)
        cat_id, near = S.match_category(cg.data, category)
        if cat_id is None:
            raise DataUnavailable(f"no CoinGecko category {category!r}; close ids: {', '.join(near) or 'none'}")
        g = await get_json(ctx, S.markets_url(category=cat_id, per_page=top), source="CoinGecko", headers=h, ttl=300)
        notes.append(f"category {cat_id}, largest {top} by market cap")
    elif ids:
        g = await get_json(ctx, S.markets_url(ids=ids, per_page=len(ids)), source="CoinGecko", headers=h, ttl=300)
        missing = set(ids) - {r.get("id") for r in g.data or []}
        if missing:
            notes.append("not found on CoinGecko: " + ", ".join(sorted(missing)))
    else:
        raise DataUnavailable("give ids (CoinGecko ids) or a category")
    rows = S.market_rows(g.data)
    for r in rows:
        r["source_url"] = g.url
        r["retrieved_at"] = g.fetched_at
    return result("market_peers", category or ", ".join(ids), [], rows, notes)


# --- DEX pairs --------------------------------------------------------------------

async def dex_pairs(ctx: ToolContext, args: dict[str, Any]) -> str:
    info = chain_info(_str(args, "chain"))
    address = _str(args, "address")
    top = _int(args, "top", 5, 1, 10)
    g = await get_json(ctx, S.dex_pairs_url(info["dex"], address), source="DexScreener", ttl=120)
    rows, summ = S.dex_rows(g.data if isinstance(g.data, list) else [], top)
    src = g
    if not rows:
        g2 = await get_json(ctx, S.gt_pools_url(info["gt"], address), source="GeckoTerminal", ttl=120,
                            errors={404: f"no DEX pools for {address} on {info['name']} (DexScreener and GeckoTerminal)"})
        rows, summ = S.gt_rows(g2.data, top)
        src = g2
        if not rows:
            raise DataUnavailable(f"no DEX pools for {address} on {info['name']} (DexScreener and GeckoTerminal)")
    facts = [fact("dex_pairs", summ["pairs"], "pairs", None, src),
             fact("dex_liquidity", summ["liquidity_usd"], "USD", None, src, "sum over all pairs"),
             fact("dex_volume_24h", summ["volume_24h_usd"], "USD", None, src)]
    if summ.get("mcap_usd") and summ["liquidity_usd"]:
        facts.append(fact("liquidity_to_mcap", summ["liquidity_usd"] / float(summ["mcap_usd"]), "ratio", None, src,
                          "computed; below 0.02 means size cannot be traded"))
    return result("dex_pairs", f"{info['name']}:{address}", facts, rows)


# --- Holders --------------------------------------------------------------------

def _helius() -> tuple[str, str] | None:
    u = helius_url()
    return (u, "https://mainnet.helius-rpc.com/") if u else None


HOLDER_COUNT_TTL = 86400


async def _sol_holder_count(ctx: ToolContext, url: str, base: str, mint: str) -> dict[str, Any]:
    """Distinct owners with a balance, from Helius DAS getTokenAccounts in
    pages of 1,000, never more than SOL_HOLDER_PAGES pages: a big token's
    count is reported as "at least" rather than scanned whole. Pages are
    cached a day, so a repeat costs nothing."""
    owners: set[str] = set()
    accounts = 0
    cursor: str | None = None
    first: Got | None = None
    capped = False
    for page in range(S.SOL_HOLDER_PAGES):
        g = await get_json(ctx, url, source="Helius", method="POST", body=S.das_token_accounts(mint, cursor),
                           label=f"{base}#getTokenAccounts/{mint}/page{page + 1}", ttl=HOLDER_COUNT_TTL)
        res = S.rpc_result(g.data, "getTokenAccounts") or {}
        first = first or g
        batch = res.get("token_accounts") or []
        accounts += len(batch)
        owners |= {a.get("owner") for a in batch if a.get("owner")}
        cursor = res.get("cursor")
        if len(batch) < S.SOL_HOLDER_PAGE or not cursor:
            break
    else:
        capped = True
    assert first is not None
    cap = S.SOL_HOLDER_PAGE * S.SOL_HOLDER_PAGES
    if capped:
        return fact("holders_count", f"{len(owners)}+", "holders", None, first,
                    f"at least: the scan stops at {cap:,} token accounts ({S.SOL_HOLDER_PAGES} pages); distinct owners with a balance")
    return fact("holders_count", len(owners), "holders", None, first,
                f"distinct owners with a non-zero balance over {accounts:,} token accounts (Helius DAS)")


async def _rpc(ctx: ToolContext, url: str, label: str, method: str, params: list[Any], source: str, ttl: float = 300) -> tuple[Any, Got]:
    g = await get_json(ctx, url, source=source, method="POST", body=S.rpc(method, params), label=label, ttl=ttl)
    return S.rpc_result(g.data, method), g


async def token_holders(ctx: ToolContext, args: dict[str, Any]) -> str:
    info = chain_info(_str(args, "chain"))
    address = _str(args, "address")
    top = _int(args, "top", 10, 1, 20)
    ok, why = capability("holders", info["name"])
    if not ok:
        raise DataUnavailable(why)
    if info["family"] == "solana":
        url, base = _helius()  # capability() checked the key
        sup, g1 = await _rpc(ctx, url, f"{base}#getTokenSupply/{address}", "getTokenSupply", [address], "Helius")
        big, g2 = await _rpc(ctx, url, f"{base}#getTokenLargestAccounts/{address}", "getTokenLargestAccounts", [address], "Helius")
        supply = float(((sup or {}).get("value") or {}).get("uiAmount") or 0) or None
        accts = ((big or {}).get("value") or [])[:top]
        owners: dict[str, str] = {}
        if accts:
            try:
                multi, _ = await _rpc(ctx, url, f"{base}#getMultipleAccounts/{address}", "getMultipleAccounts",
                                      [[a["address"] for a in accts], {"encoding": "jsonParsed"}], "Helius")
                for a, v in zip(accts, (multi or {}).get("value") or []):
                    owners[a["address"]] = ((((v or {}).get("data") or {}).get("parsed") or {}).get("info") or {}).get("owner")
            except DataUnavailable:
                pass
        rows = [{"token_account": a.get("address"), "owner": owners.get(a.get("address")), "balance": rnd(a.get("uiAmount")),
                 "share_pct": rnd(float(a.get("uiAmount") or 0) / supply * 100, 4) if supply else None} for a in accts]
        top10 = sum(float(a.get("uiAmount") or 0) for a in accts[:10])
        facts = [fact("supply", supply, "tokens", None, g1),
                 fact("top10_accounts_share", top10 / supply * 100 if supply else None, "percent", None, g2,
                      "largest token accounts; pools and lockers are accounts too, classify owners before calling it concentration")]
        notes = []
        try:
            facts.append(await _sol_holder_count(ctx, url, base, address))
        except DataUnavailable as exc:
            notes.append(f"holder count: {exc}")
        return result("token_holders", f"solana:{address}", facts, rows, notes)
    if info["family"] == "evm":
        k = key("BLOCKSCOUT_API_KEY")
        base = S.bs_base(info, k)
        if base is None:
            raise DataUnavailable(why)
        tg = await get_json(ctx, S.with_key(S.bs_token_url(base, address), k), source="Blockscout", ttl=600,
                            errors={404: f"Blockscout has no token {address} on {info['name']}",
                                    402: f"Blockscout PRO refused the key for {info['name']}"})
        facts, dec, supply = S.bs_token_facts(tg.data, tg)
        hg = await get_json(ctx, S.with_key(S.bs_holders_url(base, address), k), source="Blockscout", ttl=600)
        rows = S.bs_holder_rows(hg.data, dec, supply, top)
        share = sum(r["share_pct"] or 0 for r in rows[:10])
        contracts = sum(r["share_pct"] or 0 for r in rows[:10] if r["is_contract"])
        facts += [fact("top10_share", share, "percent", None, hg, "of total supply"),
                  fact("top10_share_held_by_contracts", contracts, "percent", None, hg,
                       "pools, lockers, bridges, vesting or the token itself; read the tags")]
        return result("token_holders", f"{info['name']}:{address}", facts, rows)
    raise DataUnavailable(why)


# --- Authorities and contract checks ------------------------------------------------

async def token_authorities(ctx: ToolContext, args: dict[str, Any]) -> str:
    info = chain_info(_str(args, "chain"))
    address = _str(args, "address")
    ok, why = capability("authorities", info["name"])
    if not ok:
        raise DataUnavailable(why)
    fam = info["family"]
    if fam == "solana":
        hel = _helius()
        url, label = hel if hel else ("https://api.mainnet-beta.solana.com", "https://api.mainnet-beta.solana.com/")
        res, g = await _rpc(ctx, url, f"{label}#getAccountInfo/{address}", "getAccountInfo",
                            [address, {"encoding": "jsonParsed"}], "Solana RPC")
        return result("token_authorities", f"solana:{address}", S.sol_mint_facts(res, g))
    if fam == "sui":
        g = await get_json(ctx, S.SUI_GQL, source="Sui GraphQL", method="POST",
                           body={"query": S.SUI_META_QUERY, "variables": {"t": address}}, label=f"{S.SUI_GQL}#coinMetadata/{address}")
        return result("token_authorities", f"sui:{address}", S.sui_facts(g.data, g))
    rpc_url = info["rpc"]
    src = f"{info['name']} public RPC"
    code, gcode = await _rpc(ctx, rpc_url, f"{rpc_url}#eth_getCode/{address}", "eth_getCode", [address, "latest"], src)
    if not code or code == "0x":
        raise DataUnavailable(f"{address} has no contract code on {info['name']}; it is not a token contract")
    owner = owner_fn = None
    for sig, sel in evm.OWNER_CALLS.items():
        try:
            word, _ = await _rpc(ctx, rpc_url, f"{rpc_url}#eth_call/{sig}/{address}", "eth_call",
                                 [{"to": address, "data": "0x" + sel}, "latest"], src)
        except DataUnavailable:
            continue  # reverted: the function does not exist
        owner = evm.word_to_address(word)
        if word and word != "0x":
            owner_fn = sig
            break
    impl_word, _ = await _rpc(ctx, rpc_url, f"{rpc_url}#eth_getStorageAt/impl/{address}", "eth_getStorageAt",
                              [address, evm.IMPL_SLOT, "latest"], src)
    admin_word, _ = await _rpc(ctx, rpc_url, f"{rpc_url}#eth_getStorageAt/admin/{address}", "eth_getStorageAt",
                               [address, evm.ADMIN_SLOT, "latest"], src)
    impl, admin = evm.word_to_address(impl_word), evm.word_to_address(admin_word)
    found = evm.scan_bytecode(code)
    if impl:
        icode, _ = await _rpc(ctx, rpc_url, f"{rpc_url}#eth_getCode/{impl}", "eth_getCode", [impl, "latest"], src)
        for name, sigs in evm.scan_bytecode(icode or "").items():
            found.setdefault(name, [])
            found[name] = sorted(set(found[name]) | set(sigs))
    facts, notes = S.evm_contract_facts(rpc_url, owner, owner_fn, impl, admin, found, (len(code) - 2) // 2, gcode)
    k = key("BLOCKSCOUT_API_KEY")
    base = S.bs_base(info, k)
    if base:
        try:
            ag = await get_json(ctx, S.with_key(S.bs_address_url(base, address), k), source="Blockscout", ttl=3600)
            facts += S.bs_contract_facts(ag.data, ag)
        except DataUnavailable as exc:
            notes.append(f"verification and creator: {exc}")
    elif info.get("pro_paid"):
        notes.append(f"source verification and creator not checked: {info['name']} needs a paid Blockscout PRO plan (the free key "
                     "does not cover it)")
    else:
        notes.append(f"source verification and creator not checked: {info['name']} needs a Blockscout PRO key or has no free explorer API")
    return result("token_authorities", f"{info['name']}:{address}", facts, None, notes)


# --- GitHub --------------------------------------------------------------------------

def _run_subject(ctx: ToolContext) -> str | None:
    """The subject the session researches (runs.subject_id), or None."""
    if ctx.conn is None:
        return None
    try:
        row = ctx.conn.execute("select subject_id::text as s from runs where id::text = %s", (str(ctx.run_id),)).fetchone()
    except Exception:
        return None
    return row["s"] if row else None


def _cmc_match(ctx: ToolContext, args: dict[str, Any]) -> dict:
    """The CoinMarketCap match named by cmc_id or symbol, else the session's
    own subject. Read from the core's tables: the worker never calls
    CoinMarketCap itself."""
    from ..facts import cmc
    if ctx.conn is None:
        raise DataUnavailable("no database: CoinMarketCap's profile is read from the core's tables")
    raw_id = args.get("cmc_id")
    try:
        cid = int(raw_id) if raw_id not in (None, "") else None
    except (TypeError, ValueError):
        raise DataUnavailable("cmc_id must be a CoinMarketCap id, a whole number")
    symbol = _str(args, "symbol", required=False)
    match = cmc.match_of(ctx.conn, cmc_id=cid, symbol=symbol or None,
                         subject_id=None if (cid or symbol) else _run_subject(ctx))
    if match is None:
        named = f"id {cid}" if cid else (symbol or "this subject")
        raise DataUnavailable(f"CoinMarketCap has no match stored for {named}; the core matches coins daily, so record the gap")
    return match


async def asset_profile(ctx: ToolContext, args: dict[str, Any]) -> str:
    from ..facts import cmc
    match = _cmc_match(ctx, args)
    view = cmc.asset_view(ctx.conn, match)
    prof, q, reg = view.get("profile") or {}, view.get("quote") or {}, view.get("regime") or {}
    if not prof and not q:
        raise DataUnavailable(f"nothing stored yet for {view['source']}: the core reads profiles weekly and quotes nightly")
    url = view.get("url") or f"https://{view['source']}/"
    at = q.get("fetched_at") or prof.get("fetched_at") or ""
    got = Got(url, 200, view, at, json.dumps(view, default=str))
    from . import _snapshot
    _snapshot(ctx, url, got.text, at, 200)
    sr = cmc.SELF_REPORTED
    facts = [fact("name", prof.get("name"), "label", None, got, prof.get("symbol")),
             fact("cmc_id", view["cmc_id"], "id", None, got),
             fact("tags", ", ".join(t.get("name") or t.get("slug") for t in prof.get("tags") or []
                                    if (t.get("group") or "").upper() != "OTHERS")[:400] or None, "list", None, got, sr),
             fact("category", prof.get("category"), "label", None, got),
             fact("description", prof.get("description"), "text", None, got, sr),
             fact("date_added", prof.get("date_added"), "date", None, got),
             fact("date_launched", prof.get("date_launched"), "date", None, got, sr),
             fact("notice", prof.get("notice"), "text", None, got),
             fact("self_reported_circulating_supply", prof.get("self_reported_circulating_supply"), "tokens", None, got, sr),
             fact("self_reported_market_cap", prof.get("self_reported_market_cap"), "USD", None, got, sr)]
    for ln in prof.get("links") or []:
        facts.append(fact(f"link_{ln['kind']}", ln["url"], "url", None, got))
    day = q.get("day")
    for name, unit, note in (("cmc_rank", "rank", None), ("price", "USD", None), ("market_cap", "USD", None),
                             ("fully_diluted_market_cap", "USD", None), ("market_cap_dominance", "percent", None),
                             ("circulating_supply", "tokens", q.get("supply_note")), ("total_supply", "tokens", None),
                             ("max_supply", "tokens", None), ("unlocked_circulating_supply", "tokens", cmc.CMC_ESTIMATE),
                             ("percent_change_7d", "percent", None), ("percent_change_30d", "percent", None),
                             ("percent_change_90d", "percent", None), ("volume_24h", "USD", "adjusted"),
                             ("volume_7d", "USD", "adjusted"), ("volume_30d", "USD", "adjusted"), ("cex_volume_24h", "USD", None),
                             ("dex_volume_24h", "USD", None), ("tvl_ratio", "ratio", None), ("num_market_pairs", "pairs", None)):
        facts.append(fact(name, q.get(name), unit, day, got, note))
    facts.append(fact("history_days", view.get("history_days"), "days", None, got, "daily quotes held"))
    if reg:
        facts.append(fact("cmc_fear_greed", reg.get("fear_greed"), "index", reg.get("day"), got,
                          f"{cmc.CMC_FNG}" + (f", {reg['fear_greed_label']}" if reg.get("fear_greed_label") else "")))
        facts.append(fact("btc_dominance", reg.get("btc_dominance"), "percent", reg.get("day"), got))
    rows = [{"chain": c.get("chain"), "address": c.get("address")} for c in prof.get("contracts") or []]
    notes = [prof["claims"]] if prof.get("claims") else []
    if q.get("supply_note"):
        notes.append(q["supply_note"])
    return result("asset_profile", view["source"], facts, rows=rows, notes=notes)


async def repo_activity(ctx: ToolContext, args: dict[str, Any]) -> str:
    repo = _str(args, "repo", required=False)
    if not repo:
        # no repo named: the one CoinMarketCap lists as source_code
        from ..facts import cmc
        match = _cmc_match(ctx, args)
        prof = cmc.profile(ctx.conn, match["cmc_id"]) or {}
        found = cmc.github_repo(prof.get("urls") or {})
        if not found:
            raise DataUnavailable(f"no repo given, and CoinMarketCap lists no GitHub source_code link for {cmc.source_of(match.get('slug'))}")
        if "/" not in found:
            raise DataUnavailable(f"CoinMarketCap's source_code link is the GitHub account {found}, not one repository; "
                                  "name the repository as owner/name")
        repo = found
    repo = repo.split("github.com/", 1)[-1].strip("/").removesuffix(".git")
    if repo.count("/") < 1:
        raise DataUnavailable("repo must be owner/name or a github.com URL")
    repo = "/".join(repo.split("/")[:2])
    days = _int(args, "days", 90, 7, 365)
    g = await get_json(ctx, f"{S.GH}/repos/{repo}", source="GitHub", ttl=3600,
                       errors={404: f"GitHub has no public repository {repo}",
                               403: "GitHub's anonymous limit (60 an hour) is used up; repository data unavailable for now"})
    facts = S.repo_facts(g.data, g)
    cg = await get_json(ctx, f"{S.GH}/repos/{repo}/commits?since={S.since(days)}&per_page=100", source="GitHub", ttl=3600,
                        errors={409: f"{repo} is empty"})
    facts += S.commit_facts(cg.data if isinstance(cg.data, list) else [], cg, days)
    return result("repo_activity", repo, facts)


# --- Registry -------------------------------------------------------------------------
_CHAIN = {"type": "string", "description": "solana, ethereum, base, bsc, sui or robinhood"}
_ADDR = {"type": "string", "description": "token address (Sui: the full coin type 0x...::module::NAME)"}

SPECS = [
    ToolSpec("protocol_overview", "DefiLlama facts for a protocol by name or slug: TVL and its 1d/7d change, category, chains, token "
             "market cap, and fees 24h/30d/1y when tracked. A parent slug lists its child protocols. Small answer.",
             {"type": "object", "properties": {"name": {"type": "string"}}, "required": ["name"]}, protocol_overview),
    ToolSpec("protocol_fees", "DefiLlama fees or revenue for one slug over the last N days, the N days before, the change and "
             "an annualised figure. data_type: fees, revenue, holders_revenue or supply_side_revenue.",
             {"type": "object", "properties": {"slug": {"type": "string"}, "days": {"type": "integer"},
                                               "data_type": {"type": "string"}}, "required": ["slug"]}, protocol_fees),
    ToolSpec("category_protocols", "The largest protocols in a DefiLlama category (for example 'Liquid Staking', 'Lending', 'Dexs') "
             "by TVL, optionally on one chain: the comparable set's candidates.",
             {"type": "object", "properties": {"category": {"type": "string"}, "chain": {"type": "string"},
                                               "top": {"type": "integer"}}, "required": ["category"]}, category_protocols),
    ToolSpec("compare_protocols", "Two to six DefiLlama slugs side by side: TVL, fees and revenue over 30 days, market cap, and "
             "the multiples mcap/TVL, mcap/annual fees, mcap/annual revenue. Use instead of fetching /protocol histories.",
             {"type": "object", "properties": {"slugs": {"type": "array", "items": {"type": "string"}}}, "required": ["slugs"]},
             compare_protocols),
    ToolSpec("protocol_yields", "DefiLlama yield pools for a project slug or a token symbol, optionally on one chain: pool count, "
             "TVL, TVL-weighted APY (total and base without rewards), and the largest pools with APY, 30 day mean APY, reward share "
             "and IL risk. For what a protocol pays depositors against its peers.",
             {"type": "object", "properties": {"project": {"type": "string"}, "symbol": {"type": "string"}, "chain": {"type": "string"},
                                               "top": {"type": "integer"}}}, protocol_yields),
    ToolSpec("stablecoin_supply", "DefiLlama stablecoin supply: for one stablecoin (symbol or name) its circulating supply, share of "
             "all stablecoins of its peg, 7 and 30 day supply change, price (peg) and mechanism; with no stablecoin, the total USD "
             "stablecoin supply and the largest issuers.",
             {"type": "object", "properties": {"stablecoin": {"type": "string"}, "top": {"type": "integer"}}}, stablecoin_supply),
    ToolSpec("token_market", "CoinGecko market facts for a token by coingecko_id, or by chain and address: price, market cap, "
             "FDV and FDV/mcap, volume, supplies, 7d/30d/1y change, categories, and its top venues with spread and 2 percent depth.",
             {"type": "object", "properties": {"coingecko_id": {"type": "string"}, "chain": _CHAIN, "address": _ADDR,
                                               "tickers": {"type": "boolean"}}}, token_market),
    ToolSpec("market_peers", "CoinGecko market rows for up to 20 coin ids, or the largest coins in a CoinGecko category: price, "
             "mcap, FDV, volume, 7d and 30d change. For comparables.",
             {"type": "object", "properties": {"ids": {"type": "array", "items": {"type": "string"}}, "category": {"type": "string"},
                                               "top": {"type": "integer"}}}, market_peers),
    ToolSpec("dex_pairs", "DEX pools for a token (DexScreener, GeckoTerminal as fallback): pair count, total liquidity, 24h "
             "volume, liquidity/mcap, and the top pools.",
             {"type": "object", "properties": {"chain": _CHAIN, "address": _ADDR, "top": {"type": "integer"}},
              "required": ["chain", "address"]}, dex_pairs),
    ToolSpec("token_holders", "Top holders of a token with their share of supply and whether each is a contract, plus the holder "
             "count where the source has it. Ethereum (no key), Robinhood Chain (Blockscout key), Solana (Helius key; holder count "
             "capped at 5,000 token accounts). Base, BNB Chain and Sui are not covered. "
             "Says plainly when a chain is not covered.",
             {"type": "object", "properties": {"chain": _CHAIN, "address": _ADDR, "top": {"type": "integer"}},
              "required": ["chain", "address"]}, token_holders),
    ToolSpec("token_authorities", "Who controls a token. Solana: mint and freeze authority, program and Token-2022 extensions. "
             "EVM (ethereum, base, bsc, robinhood): owner, EIP-1967 proxy implementation and admin, privileged functions in the "
             "bytecode (mint, pause, blacklist, fee change, limits, upgrade), and source verification where an explorer answers. "
             "Sui: supply state, regulated (deny list), global pause.",
             {"type": "object", "properties": {"chain": _CHAIN, "address": _ADDR}, "required": ["chain", "address"]},
             token_authorities),
    ToolSpec("repo_activity", "GitHub repository facts: stars, forks, open issues, last push, archived, and commits and authors "
             "over the last N days (default 90). With no repo, the one CoinMarketCap lists as source code for cmc_id, symbol "
             "or this session's subject.",
             {"type": "object", "properties": {"repo": {"type": "string"}, "days": {"type": "integer"}, "cmc_id": {"type": "integer"},
                                               "symbol": {"type": "string"}}},
             repo_activity),
    ToolSpec("asset_profile", "CoinMarketCap's stored profile of a coin by cmc_id or symbol (default this session's subject): tags, "
             "links one per kind, contracts by chain, dates, the notice, the nightly quote (rank, caps, dominance, supplies with "
             "CoinMarketCap's unlocked estimate, 7/30/90 day change, adjusted volumes with the CEX and DEX split) and the market "
             "regime. Read from the core's tables; small answer.",
             {"type": "object", "properties": {"cmc_id": {"type": "integer"}, "symbol": {"type": "string"}}}, asset_profile),
]
from .social import SPECS as SOCIAL_SPECS  # noqa: E402
from .equity import SPECS as EQUITY_SPECS  # noqa: E402

from ..history.tool import SECTIONS as _HISTORY_SECTIONS, asset_history  # noqa: E402

SPECS.append(ToolSpec(
    "asset_history", "This session's asset's own history, computed in code from Mandate's stored data (validated assets only): "
    "its 365 day range and drawdown, returns against BTC or SPY, its cycles and drawdowns with recovery times, earlier reports and "
    "how their calls turned out, past thesis breaks and what followed, its adopted themes' stage and its rank there, its "
    "categories, its stored community readings over time (sentiment), and how setups like its current one resolved (analogues). "
    "Every figure carries its sample size. section picks one part; default all.",
    {"type": "object", "properties": {"section": {"type": "string", "enum": list(_HISTORY_SECTIONS)}}}, asset_history))
SPECS += SOCIAL_SPECS
SPECS += EQUITY_SPECS
NAMES = tuple(s.name for s in SPECS)
for _s in SPECS:
    REGISTRY[_s.name] = _s
