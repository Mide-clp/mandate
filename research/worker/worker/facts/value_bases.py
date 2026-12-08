"""The bases a Solana coin's fair value can rest on, computed in code.

The final review used to set its scenarios' moves with nothing to anchor
them, and a fair value with no grounded move was the price itself (an echo,
7 Dec 2026). This block gives it numbers instead, read from the sources and
worked out here, never by a model:

- market value and the value with every coin out (CoinGecko),
- fees paid by its users over 30 days (DefiLlama: the protocol behind the
  coin by its CoinGecko id, summed over its parts, e.g. Jito's MEV tips,
  liquid staking and DAO),
- trading over 24 hours (CoinGecko),
- its peers: the 10 largest coins by market value in the same CoinGecko
  category, each with the same multiples.

Each basis is a multiple of the coin, the median of its peers, and the
price the coin would have at the peers' median multiple. A scenario's price
target has to name one of these bases (review_check); the fair value is the
probability-weighted target (core scoring). When there is no basis the
block says why, and Mandate says it cannot put a fair value on the coin.
"""
from __future__ import annotations

import re
import statistics
import urllib.parse
from typing import Any, Optional

from .cache import TTL_COINGECKO, TTL_DEFILLAMA, TTL_DEFILLAMA_SLUGS, cached_json
from .sources import _cg_request_headers, _cg_take, coingecko_coin

PEERS = 10
MIN_PEERS = 3  # a median of fewer peers is no basis

# CoinGecko categories that say where or by whom, not what the coin does:
# no peer set is drawn from them.
GENERIC = ("ecosystem", "portfolio", "launchpad", "made in", "binance", "coinbase", "alleged", "world liberty",
           "index", "gmci", "tokenized", "proof of", "fan token", "airdrop", "launchpool", "megadrop", "holdings",
           "top 100", "listing", "fdv", "dwf", "a16z", "jump", "multicoin", "pantera", "delphi", "galaxy")


def _num(x: Any) -> Optional[float]:
    try:
        v = float(x)
    except (TypeError, ValueError):
        return None
    return v if v == v and v not in (float("inf"), float("-inf")) else None


def _annual(fees_30d: Optional[float]) -> Optional[float]:
    return fees_30d * 365 / 30 if fees_30d else None


def _ratio(a: Optional[float], b: Optional[float]) -> Optional[float]:
    return a / b if a and b and b > 0 else None


# --- DefiLlama: fees by CoinGecko id -----------------------------------------

def _llama_fees_table() -> tuple[Optional[list], Optional[str]]:
    def ok(p: Any) -> Optional[str]:
        return None if isinstance(p, dict) and isinstance(p.get("protocols"), list) else "DefiLlama gave no fees table"
    p, _, err = cached_json("llama_fees_all", "overview", "https://api.llama.fi/overview/fees?excludeTotalDataChart=true"
                            "&excludeTotalDataChartBreakdown=true", TTL_DEFILLAMA, timeout=40, validator=ok)
    return (p or {}).get("protocols") if p else None, err


def _llama_ids() -> tuple[dict[str, str], dict[str, str]]:
    """CoinGecko id to DefiLlama parent id, and to standalone protocol name."""
    def ok(p: Any) -> Optional[str]:
        return None if isinstance(p, dict) and "protocols" in p else "DefiLlama gave no protocol list"
    p, _, _ = cached_json("llama_protocols2", "lite", "https://api.llama.fi/lite/protocols2", TTL_DEFILLAMA_SLUGS,
                          timeout=40, validator=ok)
    parents, alone = {}, {}
    for x in (p or {}).get("parentProtocols") or []:
        if x.get("gecko_id"):
            parents[x["gecko_id"]] = x.get("id") or ""
    for x in (p or {}).get("protocols") or []:
        g = x.get("geckoId") or x.get("gecko_id")
        if g and not x.get("parentProtocol") and g not in parents:
            alone[g] = x.get("name") or ""
    return parents, alone


def _llama_chains() -> dict[str, str]:
    """CoinGecko id to DefiLlama chain name (solana: Solana, binancecoin:
    BSC): a chain's fees are the fees table's row of category Chain."""
    def ok(p: Any) -> Optional[str]:
        return None if isinstance(p, list) and p else "DefiLlama gave no chain list"
    p, _, _ = cached_json("llama_chains", "v2", "https://api.llama.fi/v2/chains", TTL_DEFILLAMA_SLUGS, timeout=40, validator=ok)
    return {str(x["gecko_id"]): str(x.get("name") or "") for x in (p or []) if x.get("gecko_id")}


class Fees:
    """30-day fees by CoinGecko id, from two cached DefiLlama tables."""

    def __init__(self) -> None:
        self.table, self.error = _llama_fees_table()
        self.parents, self.alone = _llama_ids() if self.table else ({}, {})
        self.chains = _llama_chains() if self.table else {}

    def of(self, coin_id: str) -> tuple[Optional[float], str]:
        """The coin's protocol fees over 30 days and where they came from."""
        if not self.table:
            return None, "Mandate could not read its fees on DefiLlama"
        if coin_id in self.parents:
            pid = self.parents[coin_id]
            parts = [x for x in self.table if x.get("parentProtocol") == pid and _num(x.get("total30d")) is not None]
            if parts:
                return sum(_num(x["total30d"]) or 0 for x in parts), f"DefiLlama, {len(parts)} parts of {pid.split('#')[-1].title()}"
        if coin_id in self.alone:
            name = self.alone[coin_id]
            for x in self.table:
                if x.get("name") == name and _num(x.get("total30d")) is not None:
                    return _num(x["total30d"]), f"DefiLlama, {name}"
        if coin_id in self.chains:
            name = self.chains[coin_id]
            for x in self.table:
                if (x.get("category") or "") == "Chain" and x.get("name") == name and _num(x.get("total30d")) is not None:
                    return _num(x["total30d"]), f"DefiLlama, fees paid on {name}"
        return None, "DefiLlama has no fees for it"


# --- CoinGecko: the category and its largest coins ----------------------------

def _categories() -> dict[str, str]:
    """CoinGecko category name to id."""
    from ..data import cg_api

    def ok(p: Any) -> Optional[str]:
        return None if isinstance(p, list) and p else "CoinGecko gave no category list"
    p, _, _ = cached_json("coingecko_categories", "list", cg_api() + "/coins/categories/list", 24 * 3600,
                          headers=_cg_request_headers(), validator=ok, before_fetch=_cg_take)
    return {str(x.get("name") or ""): str(x.get("category_id") or "") for x in (p or [])}


def _largest(category_id: str) -> Optional[list]:
    from ..data import cg_api
    url = (cg_api() + "/coins/markets?vs_currency=usd&order=market_cap_desc&per_page=" + str(2 * PEERS) +
           "&page=1&sparkline=false&category=" + urllib.parse.quote(category_id))

    def ok(p: Any) -> Optional[str]:
        return None if isinstance(p, list) else "CoinGecko gave no coins for the category"
    p, _, _ = cached_json("coingecko_category_top", category_id, url, TTL_COINGECKO, headers=_cg_request_headers(),
                          validator=ok, before_fetch=_cg_take)
    return p


GENERIC_EXACT = {"governance", "dao", "infrastructure"}

# Categories so wide their largest coins are not this coin's peers: tried
# only after every narrower one.
BROAD = ("decentralized finance (defi)", "smart contract platform", "layer 1 (l1)", "exchange-based tokens", "meme")

# The categories a chain's own coin (SOL, ETH, BNB) is compared within.
CHAIN_CATEGORIES = ("layer 1 (l1)", "smart contract platform")

# Chains that move a coin and sell little else: their fees are a sliver of
# their value, so beside them a chain that apps run on (SOL, ETH, BNB) would
# read hundreds of times cheap. Not a chain coin's peers.
PAYMENT_CHAINS = {"BTC", "XRP", "DOGE", "XMR", "ZEC", "LTC", "BCH", "XLM", "BSV", "ETC", "DASH", "KAS", "HBAR"}

# Coins that are another coin in a wrapper, or a dollar: never a peer.
NOT_A_PEER = re.compile(r"(?i)\b(wrapped|staked|restaked|bridged|stablecoin|usd|eur|dollar|euro)\b")
STABLE_SYMBOLS = {"DAI", "USDC", "USDT", "USDS", "USDE", "FDUSD", "PYUSD", "USD1", "EURC"}


# Addresses that stand for a chain's own coin, not a token on it: SOL's
# address is the wrapped-SOL mint, which CoinGecko files as "wrapped-solana"
# among crypto-backed tokens.
NATIVE = {"So11111111111111111111111111111111111111112": "solana"}


def resolve_id(mint: str) -> str:
    """A Solana coin's CoinGecko id from its mint: DefiLlama's protocol list
    first (it carries the address, no CoinGecko call), else CoinGecko's
    contract lookup (one call, cached). '' when neither knows it."""
    if not mint:
        return ""
    if mint in NATIVE:
        return NATIVE[mint]
    p, _, _ = cached_json("llama_protocols2", "lite", "https://api.llama.fi/lite/protocols2", TTL_DEFILLAMA_SLUGS, timeout=40,
                          validator=lambda x: None if isinstance(x, dict) else "DefiLlama gave no protocol list")
    for x in ((p or {}).get("parentProtocols") or []) + ((p or {}).get("protocols") or []):
        if str(x.get("address") or "").split(":")[-1] == mint and (x.get("gecko_id") or x.get("geckoId")):
            return x.get("gecko_id") or x.get("geckoId")
    from ..data import cg_api
    c, _, _ = cached_json("coingecko_contract", mint, cg_api() + "/coins/solana/contract/" + urllib.parse.quote(mint),
                          TTL_DEFILLAMA_SLUGS, headers=_cg_request_headers(), before_fetch=_cg_take,
                          validator=lambda x: None if isinstance(x, dict) and x.get("id") else "CoinGecko does not know the mint")
    return (c or {}).get("id") or ""


def pick_category(names: list[str]) -> list[str]:
    """The coin's categories that say what it does, narrow ones first, each
    group in CoinGecko's order."""
    useful = [n for n in names if n and n.lower() not in GENERIC_EXACT and not any(g in n.lower() for g in GENERIC)]
    return [n for n in useful if n.lower() not in BROAD] + [n for n in useful if n.lower() in BROAD]


def is_peer(row: dict) -> bool:
    """A coin of its own: not a stablecoin, a wrapper or a staked copy."""
    name, sym = str(row.get("name") or ""), str(row.get("symbol") or "").upper()
    return not NOT_A_PEER.search(name) and sym not in STABLE_SYMBOLS


# --- the block ----------------------------------------------------------------

BASES = (
    # key, label, coin field, the multiple's name in words
    ("fees", "Market value against a year of fees", "mcap_to_fees", "times a year of fees"),
    ("fdv_fees", "Value with every coin out against a year of fees", "fdv_to_fees", "times a year of fees"),
    ("volume", "Market value against a day of trading", "mcap_to_volume", "times a day of trading"),
)


def multiples(mcap: Optional[float], fdv: Optional[float], fees_30d: Optional[float], volume: Optional[float]) -> dict:
    return {"mcap_to_fees": _ratio(mcap, _annual(fees_30d)), "fdv_to_fees": _ratio(fdv, _annual(fees_30d)),
            "mcap_to_volume": _ratio(mcap, volume)}


def bases_from(price: Optional[float], coin: dict, peers: list[dict]) -> list[dict]:
    """Each basis with a coin multiple and at least MIN_PEERS peer multiples:
    the peers' median and the price the coin would have at it."""
    out = []
    for key, label, field, words in BASES:
        mine = coin.get(field)
        theirs = [p[field] for p in peers if p.get(field)]
        if not mine or not price or len(theirs) < MIN_PEERS:
            continue
        med = statistics.median(theirs)
        implied = price * med / mine
        out.append({"key": key, "label": label, "coin_multiple": round(mine, 2), "peer_median": round(med, 2),
                    "peers_used": len(theirs), "implied_price_usd": implied,
                    "formula": f"price {price:.6g} x peer median {med:.3g} / its own {mine:.3g} ({words})"})
    return out


def build(coin_id: str, symbol: str = "", record: Optional[dict] = None) -> dict:
    """The value bases of one coin. Never raises: what could not be read is
    named in `missing`."""
    out: dict[str, Any] = {"coingecko_id": coin_id, "bases": [], "peers": [], "missing": []}
    if not coin_id:
        out["missing"].append("CoinGecko does not list it")
        return out
    if record is None:
        record, _, err = coingecko_coin(coin_id)
        if record is None:
            out["missing"].append("Mandate could not read its market value on CoinGecko")
            return out
    md = record.get("market_data") or {}
    usd = lambda k: _num((md.get(k) or {}).get("usd"))  # noqa: E731
    price, mcap, fdv, vol = usd("current_price"), usd("market_cap"), usd("fully_diluted_valuation"), usd("total_volume")
    fees = Fees()
    fees_30d, fees_from = fees.of(coin_id)
    out.update({"symbol": symbol or (record.get("symbol") or "").upper(), "price_usd": price, "market_cap_usd": mcap,
                "fdv_usd": fdv, "volume_24h_usd": vol, "fees_30d_usd": fees_30d, "fees_source": fees_from})
    if fees_30d is None:
        out["missing"].append(fees_from)
    coin_m = multiples(mcap, fdv, fees_30d, vol)
    out["multiples"] = {k: (round(v, 2) if v else None) for k, v in coin_m.items()}

    names = _categories()
    tried = 0
    cats = pick_category(list(record.get("categories") or []))
    if coin_id in fees.chains:
        # a chain's own coin is valued against other chains' coins
        cats = [c for c in cats if c.lower() in CHAIN_CATEGORIES] + [c for c in cats if c.lower() not in CHAIN_CATEGORIES]
    for cat in cats:
        cid = names.get(cat)
        if not cid:
            continue
        tried += 1
        rows = _largest(cid) or []
        peers = []
        for r in rows:
            if r.get("id") == coin_id or len(peers) >= PEERS or not is_peer(r) or \
                    (coin_id in fees.chains and str(r.get("symbol") or "").upper() in PAYMENT_CHAINS):
                continue
            pf, _ = fees.of(r.get("id") or "")
            pm = multiples(_num(r.get("market_cap")), _num(r.get("fully_diluted_valuation")), pf, _num(r.get("total_volume")))
            peers.append({"coingecko_id": r.get("id"), "symbol": (r.get("symbol") or "").upper(), "name": r.get("name"),
                          "market_cap_usd": _num(r.get("market_cap")), "volume_24h_usd": _num(r.get("total_volume")),
                          "fees_30d_usd": pf, **{k: (round(v, 2) if v else None) for k, v in pm.items()}})
        if len([p for p in peers if p.get("market_cap_usd")]) >= MIN_PEERS:
            out["category"] = {"id": cid, "name": cat}
            out["peers"] = peers
            break
        if tried >= 2:
            break
    if not out["peers"]:
        out["missing"].append("CoinGecko lists too few coins like it to compare with")
    out["bases"] = bases_from(price, coin_m, out["peers"])
    if not out["bases"]:
        out["missing"].append("too few coins like it have the same figures to compare with")
    return out
