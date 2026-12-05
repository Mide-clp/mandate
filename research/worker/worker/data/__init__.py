"""Typed data tools for the researchers: public market and chain APIs called
with the right parameters, rate limited, cached, and summarised into small
sourced facts (value, unit, as-of time, key-free source URL) instead of raw
megabytes. Watched chains: Solana, Ethereum, Base, BNB Chain, Sui and
Robinhood Chain; TRON is deliberately out of scope.

Layers:
- this module: chain names and coverage, the HTTP call (egress checks, per
  host rate limits shared by every role in the process, one retry on 429
  and 5xx, a daily count of metered calls and Blockscout credits), the per
  run memo and the short cross-run disk cache, snapshots of every body a
  fact came from, and the fact and result shapes;
- sources.py: one parser per endpoint (pure, tested on recorded bodies);
- tools.py: the tool handlers the registry exposes.

A source that cannot answer raises DataUnavailable with a plain sentence the
model can act on ("base holder data needs a free Blockscout PRO key; not
configured", "TRON is not a watched chain"),
never a raw 400."""
from __future__ import annotations

import asyncio
import hashlib
import json
import os
import threading
import time
from collections.abc import Awaitable, Callable
from pathlib import Path
from typing import Any
from urllib.parse import quote, urlparse

from ..config import SETTINGS
from ..policy import redact_text, safe_url
from ..tools import ToolContext, ToolFailed


class DataUnavailable(ToolFailed):
    """The data cannot be had from this source for this subject; the message
    says what is missing and, where one exists, what would unlock it."""


# --- Chains -------------------------------------------------------------

# The chains the operator watches (11 Oct 2026). TRON is deliberately not
# one: its chain-specific tools say so and the wallet role is skipped.
WATCHED = ("solana", "ethereum", "base", "bsc", "sui", "robinhood")
UNWATCHED = {"tron": "TRON is not a watched chain"}

# Per chain: its family and its id at each source. CoinGecko asset platform
# ids, DexScreener chain ids and GeckoTerminal network ids were read from
# their live listings on 11 Oct 2026. "rpc" is a keyless public JSON-RPC;
# "blockscout" a Blockscout instance answering without a key; "chain_id" the
# EVM chain id the Blockscout PRO API (one free key, every chain) takes.
CHAINS: dict[str, dict[str, str]] = {
    "solana": {"family": "solana", "cg": "solana", "dex": "solana", "gt": "solana"},
    "ethereum": {"family": "evm", "cg": "ethereum", "dex": "ethereum", "gt": "eth", "chain_id": "1",
                 "blockscout": "eth.blockscout.com", "rpc": "https://ethereum-rpc.publicnode.com"},
    # Base is a "featured chain" on the Blockscout PRO API: the free key answers
    # HTTP 402 "requires one of the following plans: Builder, Business, Pro"
    # (verified 11 Oct 2026 with the operator's key), so no holder source.
    "base": {"family": "evm", "cg": "base", "dex": "base", "gt": "base", "chain_id": "8453", "rpc": "https://mainnet.base.org",
             "pro_paid": "1"},
    "bsc": {"family": "evm", "cg": "binance-smart-chain", "dex": "bsc", "gt": "bsc", "chain_id": "56",
            "rpc": "https://bsc-dataseed.bnbchain.org", "no_pro": "1"},
    "robinhood": {"family": "evm", "cg": "robinhood", "dex": "robinhood", "gt": "robinhood", "chain_id": "4663",
                  "rpc": "https://rpc.mainnet.chain.robinhood.com"},
    "sui": {"family": "sui", "cg": "sui", "dex": "sui", "gt": "sui-network"},
    # market and pair data only (not watched, no holder or contract source chosen)
    "arbitrum": {"family": "evm", "cg": "arbitrum-one", "dex": "arbitrum", "gt": "arbitrum"},
    "polygon": {"family": "evm", "cg": "polygon-pos", "dex": "polygon", "gt": "polygon_pos"},
    "optimism": {"family": "evm", "cg": "optimistic-ethereum", "dex": "optimism", "gt": "optimism"},
    "avalanche": {"family": "evm", "cg": "avalanche", "dex": "avalanche", "gt": "avax"},
}
ALIASES = {"eth": "ethereum", "mainnet": "ethereum", "sol": "solana", "trx": "tron", "bnb": "bsc", "binance-smart-chain": "bsc",
           "bnb chain": "bsc", "binance": "bsc", "arbitrum-one": "arbitrum", "arb": "arbitrum", "matic": "polygon",
           "polygon-pos": "polygon", "polygon_pos": "polygon", "avax": "avalanche", "op": "optimism",
           "optimistic-ethereum": "optimism", "robinhood-chain": "robinhood", "robinhood chain": "robinhood",
           "sui-network": "sui"}


def norm_chain(chain: str | None) -> str | None:
    c = (chain or "").strip().lower()
    if not c or c in ("unknown", "none", "n/a"):
        return None
    return ALIASES.get(c, c)


def chain_info(chain: str | None) -> dict[str, str]:
    """The chain's ids, or DataUnavailable saying why it is not covered."""
    c = norm_chain(chain)
    if c in UNWATCHED:
        raise DataUnavailable(f"{UNWATCHED[c]}; no {c} chain data is collected")
    if not c or c not in CHAINS:
        raise DataUnavailable(f"chain {chain!r} is not covered by the data tools (covered: {', '.join(CHAINS)})")
    return {"name": c, **CHAINS[c]}


# --- Keys (presence only; the values never leave the request) ------------

def key(name: str) -> str:
    """A data API key from its secret file (<NAME>_FILE) or environment, or
    "" when not configured."""
    path = os.environ.get(f"{name}_FILE")
    if path and Path(path).exists():
        try:
            return Path(path).read_text().strip()
        except OSError:
            return ""
    return (os.environ.get(name) or "").strip()


def helius_url() -> str | None:
    """The keyed Helius RPC URL: from helius_api_key, else the Solana RPC URL
    (SOLANA_RPC_URL_FILE, the keys folder's solana_rpc_url) when it is a
    Helius one. It carries a key: never logged, stored or shown."""
    k = key("HELIUS_API_KEY")
    if k:
        return f"https://mainnet.helius-rpc.com/?api-key={quote(k)}"
    rpc = key("SOLANA_RPC_URL")
    if rpc and (urlparse(rpc).hostname or "").lower() == "mainnet.helius-rpc.com":
        return rpc
    return None


# --- CoinGecko plan ---------------------------------------------------------

# MANDATE_RESEARCH_COINGECKO_PLAN is pro (the default) or demo. A Pro key goes
# to pro-api.coingecko.com in x-cg-pro-api-key, a Demo key to
# api.coingecko.com in x-cg-demo-api-key; without a key every call is keyless
# on api.coingecko.com.
CG_DEMO_HOST = "api.coingecko.com"
CG_PRO_HOST = "pro-api.coingecko.com"
CG_HOSTS = (CG_DEMO_HOST, CG_PRO_HOST)


def cg_pro() -> bool:
    return (os.environ.get("MANDATE_RESEARCH_COINGECKO_PLAN") or "").strip().lower() != "demo"


def cg_api() -> str:
    """The CoinGecko API root for the configured plan and key."""
    host = CG_PRO_HOST if cg_pro() and key("COINGECKO_API_KEY") else CG_DEMO_HOST
    return f"https://{host}/api/v3"


def cg_headers() -> dict[str, str]:
    """The key in the header its plan expects; empty without a key."""
    k = key("COINGECKO_API_KEY")
    if not k:
        return {}
    return {"x-cg-pro-api-key": k} if cg_pro() else {"x-cg-demo-api-key": k}


# --- Capabilities ---------------------------------------------------------

# What each kind of data needs, per chain. A role declares the kinds it
# needs (data_needs in its agent file); the pipeline skips a role none of
# whose kinds is available for the subject's chain.
CAPABILITIES = ("market", "pairs", "holders", "authorities", "protocols", "repo", "yields", "stablecoins", "community")
BLOCKSCOUT_KEY_HINT = "a free Blockscout PRO key (blockscout_api_key in the keys folder, from dev.blockscout.com)"


def capability(kind: str, chain: str | None) -> tuple[bool, str]:
    """(available, why) for one kind of data on one chain. An unknown or
    missing chain counts as available for chain-free kinds: the subject may
    be a protocol or a project, and the role finds out what it can."""
    c = norm_chain(chain)
    if kind in ("market", "protocols", "repo", "yields", "stablecoins"):
        return True, "public API, no key needed"
    if kind == "community":
        return True, "Telegram previews, Discord invites and CoinGecko links, no key"
    if c is None:
        return True, "chain not given"
    if c in UNWATCHED:
        return False, UNWATCHED[c]
    info = CHAINS.get(c)
    if info is None:
        return False, f"chain {c} is not covered by the data tools"
    if kind == "pairs":
        return True, "DexScreener and GeckoTerminal, no key"
    if kind == "holders":
        if c == "solana":
            return (True, "Helius RPC") if helius_url() else (
                False, "Solana top holders need a Helius key (helius_api_key, or a Helius solana_rpc_url, in the keys folder); not configured")
        if c == "sui":
            return False, "Sui holder lists need a paid indexer; no free source"
        if info.get("family") == "evm":
            if info.get("blockscout"):
                return True, "Blockscout, no key"
            if info.get("pro_paid"):
                return False, (f"{c} holder lists need a paid Blockscout PRO plan (Builder or above; {c} is a featured chain "
                               "the free key does not cover) and Etherscan's free tier excludes it; not covered")
            if key("BLOCKSCOUT_API_KEY") and info.get("chain_id") and not info.get("no_pro"):
                return True, "Blockscout PRO API"
            if info.get("no_pro"):
                return False, f"{c} holder lists are paid only (Etherscan's free tier excludes {c}; Blockscout does not index it)"
            if info.get("chain_id"):
                return False, f"{c} holder data needs {BLOCKSCOUT_KEY_HINT}; not configured"
        return False, f"holder data for {c} is not covered"
    if kind == "authorities":
        if c in ("solana", "sui") or info.get("rpc"):
            return True, "chain RPC, no key"
        return False, f"contract and authority checks are not covered for {c}"
    return False, f"unknown data kind {kind}"


def capability_gap(needs: tuple[str, ...] | list[str], chain: str | None) -> str | None:
    """Why a role that needs any one of `needs` cannot get it on this chain,
    or None when at least one is available (or nothing is needed)."""
    if not needs:
        return None
    whys = []
    for kind in needs:
        ok, why = capability(kind, chain)
        if ok:
            return None
        if why not in whys:
            whys.append(why)
    return "; ".join(whys)


def coverage_note(chain: str | None) -> str:
    """One line for the task text: which typed data works for this chain."""
    c = norm_chain(chain)
    if c is None:
        return ("Typed data tools: market, protocol and repo data work for any subject; pairs, holders and "
                "contract checks need a chain and an address.")
    parts = []
    for kind in ("pairs", "holders", "authorities"):
        ok, why = capability(kind, c)
        parts.append(f"{kind}: {'yes' if ok else 'no'} ({why})")
    return f"Typed data tools on {c}: market, protocols and repo: yes; " + "; ".join(parts) + "."


# --- HTTP ---------------------------------------------------------------------

# Seconds between calls per host, against each provider's documented limit
# (and the core's figures, core/internal/clients/httpx.go, where the two
# share a key). One limiter per host for the whole worker process: every
# research role running at once (pipeline.py gathers them on one event loop,
# the Claude SDK path calls the same dispatch) takes its turn from the same
# slot table, so concurrent roles never multiply a host's rate. Set
# RATE_SCALE to 0 in tests.
#
# Documented limits (checked 11 Oct 2026):
#   CoinGecko Demo: 100 calls a minute and 10,000 calls a month per key
#     (coingecko.com/en/api/pricing). The core spends the same key at one
#     call every 3 s; the worker takes one every 2 s, so both together stay
#     near 50 a minute. The month is the binding limit, not the minute.
#     Keyless: IP-shared and unpublished; 3 s.
#   CoinGecko Pro (pro-api.coingecko.com): far more a minute; one call every
#     0.25 s. The daily ceiling shared with the core (quota.CG, api_calls)
#     bounds the spend.
#   Blockscout PRO free: 5 requests a second, 100,000 credits a day, 20
#     credits a call by default (docs.blockscout.com/devs/pro-api).
#   DexScreener: 300 a minute on pair and token endpoints.
#   GeckoTerminal public: 30 a minute.
HOST_INTERVAL: dict[str, float] = {
    "api.dexscreener.com": 0.3,        # 200 a minute, under the documented 300
    "api.coingecko.com": 2.0,          # Demo key: 30 a minute, see above (3 s keyless, interval())
    "pro-api.coingecko.com": 0.25,     # Pro key, see above
    "api.llama.fi": 1.0,
    "yields.llama.fi": 1.0,
    "stablecoins.llama.fi": 1.0,
    "api.geckoterminal.com": 2.1,      # 30 a minute documented
    "eth.blockscout.com": 0.5,         # 180 per window per its x-ratelimit-limit header
    "api.blockscout.com": 0.25,        # PRO: 5 a second documented (x-ratelimit-limit: 5, verified)
    "ethereum-rpc.publicnode.com": 0.5,
    "mainnet.base.org": 0.5,
    "bsc-dataseed.bnbchain.org": 0.5,
    "rpc.mainnet.chain.robinhood.com": 0.5,
    "graphql.mainnet.sui.io": 0.5,
    "api.github.com": 1.0,
    "api.mainnet-beta.solana.com": 0.4,
    "mainnet.helius-rpc.com": 0.15,
    # social sources
    "t.me": 1.0,                       # public web preview; no published limit, one a second
    "discord.com": 1.0,                # invite lookup without auth; no published limit, back off on 429
    "www.reddit.com": 2.0,             # the OAuth token endpoint only
    "oauth.reddit.com": 1.0,           # 60 a minute, the documented OAuth limit (100 is quoted, not confirmed)
    "www.googleapis.com": 0.5,         # YouTube Data API v3
    # stocks. SEC asks for at most 10 requests a second
    # per client across sec.gov (sec.gov/os/accessing-edgar-data); the worker
    # keeps to 4 a second per host and the core to its own 4, under the
    # ceiling together. Full text search is slower on SEC's side; 2 a second.
    "www.sec.gov": 0.25,
    "data.sec.gov": 0.25,
    "efts.sec.gov": 0.5,
    # FMP's free key is counted per day in api_calls (worker/worker/quota.py);
    # one a second keeps a burst under its minute limit.
    "financialmodelingprep.com": 1.0,
    # Yahoo's chart JSON is unofficial: quotes and history only, cached, one
    # call every 2 seconds.
    "query1.finance.yahoo.com": 2.0,
    "query2.finance.yahoo.com": 2.0,
}
KEYLESS_INTERVAL = {"api.coingecko.com": 3.0, "pro-api.coingecko.com": 3.0}
RATE_SCALE = 1.0
# DefiLlama's /protocols is 8.4 MB uncompressed and yields' /pools 11.6 MB
# (11 Oct 2026); both are read in code and never shown.
MAX_BODY = 24 * 1024 * 1024
# A snapshot keeps at most this much of a body; a list endpoint read in code
# is cut with a note rather than written whole into every run.
SNAPSHOT_MAX = 1024 * 1024
RETRY_WAIT_CAP = 10.0
# Retries after a 429 or a 5xx, per host (one by default). Yahoo's chart is
# unofficial and rate limits in bursts: two polite retries with a growing
# wait (its retry-after when it sends one), then the caller's fallback.
RETRIES: dict[str, int] = {"query1.finance.yahoo.com": 2, "query2.finance.yahoo.com": 2}
BACKOFF_BASE = 2.0
# After a 429 that survived the retries, the host is left alone for this
# long across the whole process (every role and job): calls fail at once
# with the 429 sentence, so the fallback runs and Yahoo is not asked again.
COOLDOWN_429: dict[str, float] = {"query1.finance.yahoo.com": 600.0, "query2.finance.yahoo.com": 600.0}
_cooling: dict[str, float] = {}
# One request per cache key at a time in this process: five roles asking for
# the same SPY chart at once make one call, the others read its cache.
_inflight: dict[tuple[int, str], asyncio.Lock] = {}


def cooling_until(host: str) -> float:
    """When the host's 429 cooldown ends (epoch seconds), 0 when it is not cooling."""
    until = _cooling.get(host, 0.0)
    return until if until > time.time() else 0.0


def _key_lock(k: str) -> asyncio.Lock:
    loop_id = id(asyncio.get_running_loop())
    lock = _inflight.get((loop_id, k))
    if lock is None:
        lock = _inflight[(loop_id, k)] = asyncio.Lock()
    return lock

# (method, url, headers, body) -> (status, response headers, body bytes).
Transport = Callable[[str, str, dict[str, str], bytes | None], Awaitable[tuple[int, dict[str, str], bytes]]]


class HostLimiter:
    """Spaces calls to each host across the whole process. A caller claims
    the next free slot under a lock (cheap, never held across an await) and
    then sleeps until it; every role, task and thread shares the table."""

    def __init__(self) -> None:
        self._lock = threading.Lock()
        self._next: dict[str, float] = {}

    def interval(self, host: str) -> float:
        gap = HOST_INTERVAL.get(host, 1.0)
        if host in KEYLESS_INTERVAL and not key("COINGECKO_API_KEY"):
            gap = KEYLESS_INTERVAL[host]
        return gap * RATE_SCALE

    def claim(self, host: str) -> float:
        """Seconds to wait before calling host."""
        gap = self.interval(host)
        if gap <= 0:
            return 0.0
        with self._lock:
            now = time.monotonic()
            slot = max(now, self._next.get(host, 0.0))
            self._next[host] = slot + gap
        return slot - now

    def reset(self) -> None:
        with self._lock:
            self._next.clear()


LIMITER = HostLimiter()


async def _wait_turn(host: str) -> None:
    delay = LIMITER.claim(host)
    if delay > 0:
        await asyncio.sleep(delay)


# --- Usage: calls per host per UTC day, Blockscout credits ---------------------

# Blockscout PRO charges 20 credits for every endpoint the tools call (its
# api/json/config pricing lists only dearer ones: token transfers 30, logs
# 30, coin balance history 50). x-credits-remaining is the authoritative
# figure when the answer carries it.
BLOCKSCOUT_CREDITS_PER_CALL = 20
BLOCKSCOUT_DAILY_CREDITS = 100_000
# Refuse Blockscout calls once the day's remaining credits fall this low, so
# a runaway session cannot spend the last of the day.
BLOCKSCOUT_CREDIT_FLOOR = 2_000
METERED = ("api.blockscout.com", "api.coingecko.com", "pro-api.coingecko.com", "mainnet.helius-rpc.com", "www.googleapis.com", "oauth.reddit.com",
           "financialmodelingprep.com", "www.sec.gov", "data.sec.gov", "efts.sec.gov")


def _today() -> str:
    return time.strftime("%Y-%m-%d", time.gmtime())


class Usage:
    """Counts metered calls per host for the UTC day, persisted beside the
    disk cache so a restart keeps the day's count; one log line a day."""

    def __init__(self) -> None:
        self._lock = threading.Lock()
        self._day = ""
        self._counts: dict[str, Any] = {}
        self._logged_day = ""

    def _path(self, day: str) -> Path:
        return cache_dir() / "usage" / f"{day}.json"

    def _load(self, day: str) -> dict[str, Any]:
        try:
            return json.loads(self._path(day).read_text())
        except (OSError, ValueError):
            return {}

    def _roll(self) -> None:
        day = _today()
        if day != self._day:
            self._day, self._counts = day, self._load(day)

    def record(self, host: str, status: int, headers: dict[str, str]) -> None:
        if host not in METERED:
            return
        with self._lock:
            self._roll()
            h = self._counts.setdefault(host, {"calls": 0})
            h["calls"] = int(h.get("calls", 0)) + 1
            if host == "api.blockscout.com":
                if status < 400:
                    h["credits_estimated"] = int(h.get("credits_estimated", 0)) + BLOCKSCOUT_CREDITS_PER_CALL
                left = headers.get("x-credits-remaining")
                if left is not None and str(left).lstrip("-").isdigit() and int(left) >= 0:
                    h["credits_remaining"] = int(left)
            counts = json.loads(json.dumps(self._counts))
            path = self._path(self._day)
        try:
            path.parent.mkdir(parents=True, exist_ok=True)
            tmp = path.with_name(f".{path.name}.{os.getpid()}.{threading.get_ident()}.tmp")
            tmp.write_text(json.dumps(counts))
            tmp.replace(path)
        except OSError:
            pass

    def day(self, day: str | None = None) -> dict[str, Any]:
        with self._lock:
            self._roll()
            if day is None or day == self._day:
                return json.loads(json.dumps(self._counts))
        return self._load(day)

    def blockscout_left(self) -> int | None:
        return (self.day().get("api.blockscout.com") or {}).get("credits_remaining")

    @staticmethod
    def line(day: str, counts: dict[str, Any]) -> str:
        parts = []
        bs = counts.get("api.blockscout.com") or {}
        if bs:
            left = bs.get("credits_remaining")
            parts.append(f"Blockscout PRO {bs.get('calls', 0)} calls, about {bs.get('credits_estimated', 0):,} credits "
                         f"({BLOCKSCOUT_CREDITS_PER_CALL} each) of {BLOCKSCOUT_DAILY_CREDITS:,} a day"
                         + (f", {left:,} left per x-credits-remaining" if left is not None else ""))
        else:
            parts.append("Blockscout PRO 0 calls")
        cg = sum((counts.get(h) or {}).get("calls", 0) for h in CG_HOSTS)
        parts.append(f"CoinGecko {cg} calls")
        for host, name in (("mainnet.helius-rpc.com", "Helius"), ("oauth.reddit.com", "Reddit"),
                           ("www.googleapis.com", "YouTube"), ("financialmodelingprep.com", "FMP"), ("data.sec.gov", "SEC data"),
                           ("www.sec.gov", "SEC www")):
            parts.append(f"{name} {(counts.get(host) or {}).get('calls', 0)} calls")
        return f"data usage {day} (UTC): " + "; ".join(parts)

    def maybe_log(self, out: Callable[[str], None] | None = None) -> str | None:
        """Called from the worker's polling loop: once per UTC day, the line
        for the day before (and on the first call after a start, the day so
        far). Never names a key."""
        today = _today()
        if self._logged_day == today:
            return None
        first = not self._logged_day
        self._logged_day = today
        if first:
            msg = self.line(today + " so far", self.day())
        else:
            y = time.strftime("%Y-%m-%d", time.gmtime(time.time() - 86400))
            msg = self.line(y, self.day(y))
        (out or (lambda m: print(m, flush=True)))(msg)
        return msg


USAGE = Usage()


# --- Connection status (Settings > Connections) ----------------------------------

# Hosts whose health Settings shows, by connection_status name. A 4xx about
# the subject (400, 404) is the service answering, so it counts as a
# success; refusals (401, 402, 403), 429, 5xx and no answer are errors.
CONNECTION_NAMES = {"api.coingecko.com": "coingecko", "pro-api.coingecko.com": "coingecko", "api.blockscout.com": "blockscout"}
CONNECTION_ERRORS = (401, 402, 403, 429)
_conn_marks: dict[str, tuple[bool, float]] = {}
CONNECTION_MARK_EVERY = 60.0


def mark_connection(conn: Any, host: str, ok: bool, error: str | None = None) -> None:
    """Record last success or last error for a keyed data service, at most
    once a minute per state. The error is the key-free sentence the model
    sees; the key never reaches it."""
    name = CONNECTION_NAMES.get(host)
    if conn is None or name is None:
        return
    prev = _conn_marks.get(name)
    now = time.monotonic()
    if prev and prev[0] == ok and now - prev[1] < CONNECTION_MARK_EVERY:
        return
    _conn_marks[name] = (ok, now)
    try:
        if ok:
            conn.execute("""insert into connection_status (name, present, reported_by, last_success, updated_at)
                            values (%s, %s, 'worker', now(), now())
                            on conflict (name) do update set last_success = now(), updated_at = now()""",
                         (name, bool(key(DATA_KEYS[name]))))
        else:
            conn.execute("""insert into connection_status (name, present, reported_by, last_error, last_error_at, updated_at)
                            values (%s, %s, 'worker', %s, now(), now())
                            on conflict (name) do update set last_error = excluded.last_error, last_error_at = now(),
                                updated_at = now()""",
                         (name, bool(key(DATA_KEYS[name])), redact_text(error or "failed")[:300]))
    except Exception:
        pass


# The data keys the worker reads, by connection name (presence only).
DATA_KEYS = {"coingecko": "COINGECKO_API_KEY", "blockscout": "BLOCKSCOUT_API_KEY", "solana_rpc": "HELIUS_API_KEY"}


def report_data_keys(conn: Any) -> None:
    """At the start of every job: which data keys the worker can read, never
    their values (Settings shows present or missing)."""
    for name, env in DATA_KEYS.items():
        try:
            conn.execute("""insert into connection_status (name, present, reported_by, updated_at) values (%s, %s, 'worker', now())
                            on conflict (name) do update set present = excluded.present, reported_by = 'worker', updated_at = now()""",
                         (name, bool(key(env))))
        except Exception:
            pass


async def _httpx_transport(method: str, url: str, headers: dict[str, str], body: bytes | None) -> tuple[int, dict[str, str], bytes]:
    """The live transport: the same egress checks as the fetch tool (the
    allowlist, private addresses refused), no redirects followed, the body
    capped."""
    import httpx

    from ..tools import _check_hop, _peer_allowed
    await _check_hop(url)
    ua = os.environ.get("MANDATE_RESEARCH_USER_AGENT", "python:mandate:0.2 (by /u/mandate)")
    h = {"User-Agent": ua, "Accept": "application/json", **headers}
    async with httpx.AsyncClient(timeout=25, follow_redirects=False, trust_env=False) as client:
        async with client.stream(method, url, headers=h, content=body) as r:
            if not _peer_allowed(r):
                raise DataUnavailable(f"{urlparse(url).hostname} connected to a private address; refused")
            buf = bytearray()
            async for chunk in r.aiter_bytes():
                buf.extend(chunk)
                if len(buf) > MAX_BODY:
                    break
            return r.status_code, {k.lower(): v for k, v in r.headers.items()}, bytes(buf)


TRANSPORT: Transport = _httpx_transport


def cache_dir() -> Path:
    raw = os.environ.get("MANDATE_RESEARCH_DATA_CACHE")
    return Path(raw) if raw else SETTINGS.workspace / "cache" / "data"


def _cache_key(method: str, url: str, body: bytes | None) -> str:
    return hashlib.sha256(f"{method} {safe_url(url)} ".encode() + (body or b"")).hexdigest()


def _disk_read(k: str, ttl: float) -> dict[str, Any] | None:
    p = cache_dir() / f"{k}.json"
    try:
        if time.time() - p.stat().st_mtime > ttl:
            return None
        return json.loads(p.read_text())
    except (OSError, ValueError):
        return None


def _disk_write(k: str, entry: dict[str, Any]) -> None:
    try:
        d = cache_dir()
        d.mkdir(parents=True, exist_ok=True)
        tmp = d / f".{k}.{os.getpid()}.tmp"
        tmp.write_text(json.dumps(entry))
        tmp.replace(d / f"{k}.json")
    except OSError:
        pass  # a cache that cannot be written is only slower


def now_iso() -> str:
    return time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime())


def _snapshot(ctx: ToolContext, url: str, text: str, fetched_at: str, status: int) -> str:
    """Keep the body a fact came from under its hash, recorded against the
    run, so a cited source URL resolves to what was read."""
    digest = hashlib.sha256(text.encode("utf-8", "replace")).hexdigest()
    if ctx.snapshots is not None and ctx.snapshots.get(url) == digest:
        return digest
    snap_dir = ctx.run_dir / "snapshots"
    try:
        snap_dir.mkdir(parents=True, exist_ok=True)
        path = snap_dir / f"{digest}.txt"
        if not path.exists():
            cut = f"# truncated_at_bytes: {SNAPSHOT_MAX} of {len(text)}\n" if len(text) > SNAPSHOT_MAX else ""
            path.write_text(f"# url: {url}\n# fetched_at: {fetched_at}\n# status: {status}\n{cut}\n{text[:SNAPSHOT_MAX]}")
    except OSError:
        return digest
    if ctx.snapshots is not None:
        ctx.snapshots[url] = digest
    if ctx.conn is not None:
        try:
            from .. import db
            db.record_snapshot(ctx.conn, ctx.run_id, url, digest, len(text), str(path))
        except Exception:
            pass
    return digest


class Got:
    """A decoded answer: its key-free URL, status and fetch time; `data` is
    the decoded JSON (None for a text answer), `text` the body, `location`
    a redirect's target when the call was not followed."""

    def __init__(self, url: str, status: int, data: Any, fetched_at: str, text: str = "", location: str = ""):
        self.url = url
        self.status = status
        self.data = data
        self.fetched_at = fetched_at
        self.text = text
        self.location = location


def _replay(ctx: ToolContext, url: str, as_json: bool = True) -> Got:
    row = None
    if ctx.conn is not None:
        row = ctx.conn.execute("select path from snapshots where url = %s order by fetched_at desc limit 1", (url,)).fetchone()
    if not row or not row["path"] or not Path(row["path"]).exists():
        raise DataUnavailable(f"replay mode: no recorded response for {url}")
    raw = Path(row["path"]).read_text(errors="replace")
    head, _, body = raw.partition("\n\n")
    fetched = next((ln.split(": ", 1)[1] for ln in head.splitlines() if ln.startswith("# fetched_at: ")), now_iso())
    if not as_json:
        return Got(url, 200, None, fetched, body)
    try:
        return Got(url, 200, json.loads(body), fetched, body)
    except ValueError:
        raise DataUnavailable(f"replay mode: the recorded response for {url} is not whole JSON (cut when recorded)")


async def get_json(ctx: ToolContext, url: str, *, source: str, ttl: float = 600, headers: dict[str, str] | None = None,
                   method: str = "GET", body: Any = None, label: str | None = None,
                   errors: dict[int, str] | None = None) -> Got:
    """One JSON call. `url` may carry a key (Helius); everything stored or
    shown uses the key-free form (or `label`, for an RPC whose URL says
    nothing). `errors` maps a status to the sentence the model sees."""
    raw_body = json.dumps(body).encode() if body is not None else None
    headers = dict(headers or {})
    if raw_body is not None:
        headers.setdefault("content-type", "application/json")
    return await _call(ctx, url, source=source, ttl=ttl, headers=headers, method=method, raw_body=raw_body, label=label,
                       errors=errors, as_json=True)


async def get_text(ctx: ToolContext, url: str, *, source: str, ttl: float = 600, headers: dict[str, str] | None = None,
                   errors: dict[int, str] | None = None, text_cap: int | None = None) -> Got:
    """One GET whose body is read as text (an HTML page). A redirect is not
    followed: it comes back with its status and `location`, for the caller
    to judge (t.me/s/<name> redirects when there is no public preview).
    text_cap keeps more than SNAPSHOT_MAX of the body for the caller (a
    10-K whose risk factors sit past the first megabyte); such a body is
    not written to the disk cache, so the caller caches what it extracts."""
    return await _call(ctx, url, source=source, ttl=ttl, headers=dict(headers or {}), method="GET", raw_body=None,
                       label=None, errors=errors, as_json=False, text_cap=text_cap)


async def _call(ctx: ToolContext, url: str, *, source: str, ttl: float, headers: dict[str, str], method: str,
                raw_body: bytes | None, label: str | None, errors: dict[int, str] | None, as_json: bool,
                text_cap: int | None = None) -> Got:
    shown = safe_url(label or url)
    k = _cache_key(method, label or url, raw_body)
    memo = ctx.memo
    if k in memo:
        if isinstance(memo[k], DataUnavailable):
            raise memo[k]   # failed once this run: not asked again
        return memo[k]
    if ctx.replay:
        got = _replay(ctx, shown, as_json)
        memo[k] = got
        return got
    lock = _key_lock(k)
    try:
        async with lock:
            return await _call_once(ctx, url, shown, k, source=source, ttl=ttl, headers=headers, method=method,
                                    raw_body=raw_body, errors=errors, as_json=as_json, text_cap=text_cap)
    finally:
        if not lock.locked() and not getattr(lock, "_waiters", None):
            key_ = (id(asyncio.get_running_loop()), k)
            if _inflight.get(key_) is lock:
                _inflight.pop(key_, None)


async def _call_once(ctx: ToolContext, url: str, shown: str, k: str, *, source: str, ttl: float, headers: dict[str, str],
                     method: str, raw_body: bytes | None, errors: dict[int, str] | None, as_json: bool,
                     text_cap: int | None) -> Got:
    memo = ctx.memo
    hit = _disk_read(k, ttl)
    if hit is not None:
        got = Got(shown, hit["status"], hit["data"], hit["fetched_at"], hit.get("text", ""), hit.get("location", ""))
        _snapshot(ctx, shown, got.text or json.dumps(got.data), got.fetched_at, got.status)
        memo[k] = got
        return got
    host = (urlparse(url).hostname or "").lower()
    if host == "api.blockscout.com":
        left = USAGE.blockscout_left()
        if left is not None and left < BLOCKSCOUT_CREDIT_FLOOR:
            raise DataUnavailable(f"Blockscout PRO: only {left:,} of today's {BLOCKSCOUT_DAILY_CREDITS:,} credits are left; "
                                  "held back for tomorrow (UTC), do not retry this session")
    if cooling_until(host):
        msg = (errors or {}).get(429) or f"{source} is rate limiting this worker (HTTP 429); the data is unavailable for now, do not retry this session"
        memo[k] = DataUnavailable(msg)
        raise memo[k]
    retries = RETRIES.get(host, 1)
    status, rh, raw = 0, {}, b""
    for attempt in range(retries + 1):
        if host in CG_HOSTS:
            refused = cg_refusal(ctx.conn)
            if refused:
                memo[k] = DataUnavailable(refused)
                raise memo[k]
        await _wait_turn(host)
        try:
            status, rh, raw = await TRANSPORT(method, url, headers, raw_body)
        except ToolFailed:
            raise
        except Exception as exc:
            if attempt < retries:
                continue
            msg = f"{source}: {host} did not answer ({type(exc).__name__}: {redact_text(str(exc))[:160]})"
            mark_connection(ctx.conn, host, False, msg)
            raise DataUnavailable(msg)
        USAGE.record(host, status, rh)
        if status == 429 or status >= 500:
            if attempt < retries:
                # the host's retry-after when it gives one, else 2 s, 4 s, ...; capped
                try:
                    wait = min(float(rh.get("retry-after") or BACKOFF_BASE * 2 ** attempt), RETRY_WAIT_CAP)
                except ValueError:
                    wait = BACKOFF_BASE * 2 ** attempt
                await asyncio.sleep(wait * RATE_SCALE)
                continue
            if status == 429 and host in COOLDOWN_429:
                _cooling[host] = time.time() + COOLDOWN_429[host]
        break
    fetched_at = now_iso()
    text = raw.decode("utf-8", errors="replace")
    _snapshot(ctx, shown, text, fetched_at, status)
    if status >= 400:
        msg = (errors or {}).get(status)
        if msg is None:
            if status == 429:
                msg = f"{source} is rate limiting this worker (HTTP 429); the data is unavailable for now, do not retry this session"
            elif status == 402:
                msg = f"{source}: this endpoint is on the paid plan; unavailable"
            elif status == 404:
                msg = f"{source}: not found ({shown})"
            elif status in (401, 403):
                msg = f"{source}: access refused (HTTP {status}); a key may be needed"
            else:
                msg = f"{source}: HTTP {status}: {redact_text(text[:200])}"
        mark_connection(ctx.conn, host, status not in CONNECTION_ERRORS and status < 500, f"HTTP {status}: {msg}")
        memo[k] = DataUnavailable(msg)
        raise memo[k]
    location = safe_url(rh.get("location", "")) if 300 <= status < 400 else ""
    if as_json:
        try:
            data = json.loads(text)
        except ValueError:
            raise DataUnavailable(f"{source}: the answer was not JSON ({len(text)} bytes)")
    else:
        data = None
        cap = max(SNAPSHOT_MAX, text_cap or 0)
        if len(text) > cap:
            text = text[:cap]
    got = Got(shown, status, data, fetched_at, text, location)
    mark_connection(ctx.conn, host, True)
    memo[k] = got
    if as_json or len(text) <= SNAPSHOT_MAX:
        _disk_write(k, {"status": status, "data": data, "fetched_at": fetched_at, "location": location,
                        "text": text if len(text) <= SNAPSHOT_MAX else ""})
    return got


def cg_refusal(conn: Any = None) -> str | None:
    """Count one CoinGecko call in the day shared with the core (api_calls,
    host coingecko, ceiling MANDATE_RESEARCH_CG_PER_DAY); the sentence that
    refuses it once the day's calls are used, else None."""
    from .. import quota
    n = quota.cg_ceiling()
    ok, _ = quota.take(quota.CG, n, conn)
    if ok:
        return None
    return (f"CoinGecko: research's {n} calls for today are used; it resumes at 00:00 UTC, "
            "do not retry this session")


# --- Facts and results -----------------------------------------------------

def rnd(v: Any, digits: int = 6) -> Any:
    """Numbers to a readable precision; everything else as is."""
    if isinstance(v, bool) or v is None:
        return v
    if isinstance(v, str):
        try:
            v = float(v)
        except ValueError:
            return v
    if isinstance(v, int):
        return v
    if isinstance(v, float):
        if v != v:  # NaN
            return None
        if abs(v) >= 1000:
            return round(v)
        return float(f"{v:.{digits}g}")
    return v


def fact(name: str, value: Any, unit: str, as_of: str | None, got: Got, note: str | None = None) -> dict[str, Any]:
    f = {"fact": name, "value": rnd(value), "unit": unit, "as_of": as_of or got.fetched_at,
         "source_url": got.url, "retrieved_at": got.fetched_at}
    if note:
        f["note"] = note
    return f


CITE = ("Facts are evidence-ready: cite sources[src].url as source_url and its retrieved_at, reliability primary, "
        "as_of from the fact, excerpt the fact as shown. Record what matters now.")
RESULT_CHARS = 5000


def _compact_sources(out: dict[str, Any]) -> None:
    """Each distinct (url, retrieved_at) once, in a sources table; facts and
    rows point at it with src. The same URL repeated on every fact was most
    of a result's size."""
    table: dict[tuple[str, str], str] = {}

    def ref(url: str, at: str | None) -> str:
        k = (url, at or "")
        if k not in table:
            table[k] = f"s{len(table) + 1}"
        return table[k]

    for f in out.get("facts", []):
        if "source_url" in f:
            f["src"] = ref(f.pop("source_url"), f.pop("retrieved_at", None))
    for r in out.get("rows") or []:
        if "source_url" in r:
            r["src"] = ref(r.pop("source_url"), r.pop("retrieved_at", None))
        elif "source_urls" in r:
            at = r.pop("retrieved_at", None)
            r["src"] = [ref(u, at) for u in r.pop("source_urls")]
    if table:
        out["sources"] = {v: {"url": k[0], "retrieved_at": k[1]} for k, v in table.items()}


def result(tool: str, subject: str, facts: list[dict[str, Any]], rows: list[dict[str, Any]] | None = None,
           notes: list[str] | None = None) -> str:
    """The compact JSON a tool returns. Rows are cut first to keep it small."""
    out: dict[str, Any] = {"tool": tool, "subject": subject, "facts": [dict(f) for f in facts if f.get("value") is not None]}
    if rows:
        out["rows"] = [dict(r) for r in rows]
    if notes:
        out["notes"] = notes
    _compact_sources(out)
    out["cite"] = CITE
    text = json.dumps(out, separators=(",", ":"), default=str)
    cut = 0
    while len(text) > RESULT_CHARS and out.get("rows"):
        out["rows"] = out["rows"][:-1]
        cut += 1
        text = json.dumps(out, separators=(",", ":"), default=str)
    if cut:
        out.setdefault("notes", []).append(f"{cut} row(s) cut to keep the result small")
        text = json.dumps(out, separators=(",", ":"), default=str)
    return text


def iso_from_unix(ts: Any) -> str | None:
    try:
        t = float(ts)
    except (TypeError, ValueError):
        return None
    if t > 1e12:
        t /= 1000
    return time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(t))
