"""The typed data tools (worker/worker/data) and their guards, on recorded
responses (tests/testinputs/data, refreshed by tests/record_data_fixtures.py).
Nothing here reaches a data API or an AI service.

The JustLend sTRX deep dive of 10 Oct 2026 is replayed with scripted model
turns: the wallet researcher ("onchain") made 41 fetches for 0.43 USD and
recorded nothing (nine 400s from TRONSCAN with the wrong parameter name);
the market-story researcher ("narrative") pulled four full DefiLlama
protocol histories (4.4 MB) for 0.38 USD and recorded nothing. TRON is not a
watched chain, so the wallet role is now skipped before it starts; the
narrative role gets its comparables from compact typed calls."""
from __future__ import annotations

import asyncio
import json
import os
import re
import tempfile
import unittest
import uuid
from decimal import Decimal
from pathlib import Path
from typing import Any
from unittest import mock

from tests import scripted as replay
from tests.spend_sim import _client_for, price_usages, serial

FIX = Path(__file__).resolve().parent / "testinputs" / "data"
DSN = replay.safe_dsn()
STRX = "TU3kjFuhtEo42tsCBtfYUAZxoqQ4yuSLQ5"
RH_TOKEN = "0x500CeE0c4184faF3B3d0Cf8c0380B57B2dE44607"
UNI = "0x1f9840a85d5aF5bf1D1762F925BDADdC4201F984"
JUP = "JUPyiwrYJFskUPiHa7hkeR8VUtAeFoSYbKedZNsDvCN"
DEEP = "0xdeeb7a4662eec9f2f3def03fb937a663dddaa2e215b8078a284d026b7946c270::deep::DEEP"


def _norm(url: str) -> str:
    return re.sub(r"since=[^&]*", "since=*", url)


class FixtureTransport:
    """Serves the recorded responses by method, key-free URL and request
    body; anything else is a miss (status 599) and is listed."""

    def __init__(self) -> None:
        self.by: dict[tuple[str, str, str], dict[str, Any]] = {}
        for f in FIX.glob("*.json"):
            e = json.loads(f.read_text())
            self.by[(e["method"], _norm(e["url"]), json.dumps(e["body"], sort_keys=True))] = e
        self.calls: list[str] = []
        self.misses: list[str] = []

    async def __call__(self, method: str, url: str, headers: dict[str, str], body: bytes | None):
        from worker.policy import safe_url
        try:
            req = json.loads(body) if body else None
        except ValueError:
            req = body.decode()   # a form body (the Reddit token request)
        k = (method, _norm(safe_url(url)), json.dumps(req, sort_keys=True))
        self.calls.append(f"{method} {safe_url(url)}")
        e = self.by.get(k)
        if e is None:
            self.misses.append(f"{method} {safe_url(url)} {body[:80] if body else ''}")
            return 599, {}, b"not recorded"
        return e["status"], {"content-type": "application/json", **(e.get("headers") or {})}, e["text"].encode()


class DataTestCase(unittest.TestCase):
    def setUp(self):
        from worker import data
        self.tmp = Path(tempfile.mkdtemp(prefix="data-tools-"))
        self.transport = FixtureTransport()
        self.patches = [mock.patch.object(data, "TRANSPORT", self.transport), mock.patch.object(data, "RATE_SCALE", 0),
                        mock.patch.dict(os.environ, {"MANDATE_RESEARCH_DATA_CACHE": str(self.tmp / "cache")})]
        for name in ("HELIUS_API_KEY", "BLOCKSCOUT_API_KEY", "COINGECKO_API_KEY"):
            os.environ.pop(name, None)
            os.environ.pop(name + "_FILE", None)
        for p in self.patches:
            p.start()

    def tearDown(self):
        for p in self.patches:
            p.stop()

    def ctx(self):
        from worker.tools import ToolContext
        run_dir = self.tmp / f"run-{uuid.uuid4().hex[:6]}"
        run_dir.mkdir()
        return ToolContext("run-test", run_dir, None, ["*"], snapshots={})

    def call(self, name: str, args: dict[str, Any], ctx=None) -> tuple[str, bool, Any]:
        from worker.tools import dispatch
        ctx = ctx or self.ctx()
        out, ok = asyncio.run(dispatch(ctx, name, args))
        return out, ok, ctx

    def facts(self, out: str) -> dict[str, Any]:
        """Facts by name, each with its source_url and retrieved_at resolved
        from the result's sources table."""
        d = json.loads(out)
        src = d.get("sources") or {}
        return {f["fact"]: {**f, "source_url": src.get(f.get("src"), {}).get("url"),
                            "retrieved_at": src.get(f.get("src"), {}).get("retrieved_at")} for f in d["facts"]}


class EvmHelperTests(unittest.TestCase):
    def test_keccak_and_selectors(self):
        from worker.data import evm
        self.assertEqual(evm.keccak256(b"").hex(), "c5d2460186f7233c927e7db2dcc703c0e500b653ca82273b7bfad8045d85a470")
        self.assertEqual(evm.selector("transfer(address,uint256)"), "a9059cbb")
        self.assertEqual(evm.selector("owner()"), "8da5cb5b")
        # the EIP-1967 slot is keccak of its label minus one
        want = int.from_bytes(evm.keccak256(b"eip1967.proxy.implementation"), "big") - 1
        self.assertEqual(int(evm.IMPL_SLOT, 16), want)

    def test_bytecode_scan_finds_push4_selectors_only(self):
        from worker.data import evm
        code = "0x6080" + "63" + evm.selector("mint(address,uint256)") + "14" + "63" + evm.selector("pause()")
        found = evm.scan_bytecode(code)
        self.assertEqual(found["mint"], ["mint(address,uint256)"])
        self.assertIn("pause()", found["pause"])
        self.assertNotIn("blacklist", found)
        self.assertEqual(evm.word_to_address("0x" + "0" * 64), None)
        self.assertEqual(evm.word_to_address("0x" + "0" * 24 + "ab" * 20), "0x" + "ab" * 20)


class RedactionTests(unittest.TestCase):
    def test_safe_url_and_redact_text(self):
        from worker.policy import redact_text, safe_url
        self.assertEqual(safe_url("https://mainnet.helius-rpc.com/?api-key=SECRET1&x=1"), "https://mainnet.helius-rpc.com/?x=1")
        self.assertEqual(safe_url("https://u:p@api.blockscout.com/4663/api/v2/tokens/0x1?apikey=SECRET2"),
                         "https://api.blockscout.com/4663/api/v2/tokens/0x1")
        self.assertNotIn("SECRET3", redact_text("failed GET https://x.y/z?token=SECRET3&q=1"))


class ParsingTests(DataTestCase):
    """Each tool's answer from the recorded responses of 11 Oct 2026."""

    def tearDown(self):
        self.assertEqual(self.transport.misses, [])
        super().tearDown()

    def test_protocol_overview_parent_and_child(self):
        out, ok, _ = self.call("protocol_overview", {"name": "justlend"})
        f = self.facts(out)
        self.assertEqual(f["tvl"]["value"], 7027964737)
        self.assertEqual(f["fees_30d"]["value"], 1500641)
        self.assertIn("excludeTotalDataChart=true", f["fees_30d"]["source_url"])
        self.assertEqual({r["slug"] for r in json.loads(out)["rows"]} >= {"justlend-v1", "justlend-strx"}, True)
        out, ok, _ = self.call("protocol_overview", {"name": "justlend-strx"})
        f = self.facts(out)
        self.assertEqual(f["category"]["value"], "Liquid Staking")
        self.assertTrue(any("no dailyFees data for justlend-strx" in n for n in json.loads(out)["notes"]))

    def test_protocol_fees_window(self):
        out, _, _ = self.call("protocol_fees", {"slug": "lido", "days": 30, "data_type": "revenue"})
        f = self.facts(out)
        self.assertGreater(f["revenue_last_30d"]["value"], 0)
        self.assertIn("revenue_change_30d", f)
        self.assertRegex(f["revenue_last_30d"]["as_of"], r"^\d{4}-\d\d-\d\dT")

    def test_category_and_compare(self):
        out, _, _ = self.call("category_protocols", {"category": "liquid staking", "top": 5})
        rows = json.loads(out)["rows"]
        self.assertEqual(rows[0]["slug"], "lido")
        self.assertEqual(rows, sorted(rows, key=lambda r: -r["tvl_usd"]))
        out, _, _ = self.call("compare_protocols", {"slugs": ["lido", "rocket-pool", "jito", "marinade"]})
        rows = {r["slug"]: r for r in json.loads(out)["rows"]}
        self.assertEqual(set(rows), {"lido", "rocket-pool", "jito", "marinade"})
        self.assertAlmostEqual(rows["lido"]["mcap_to_tvl"], rows["lido"]["mcap_usd"] / rows["lido"]["tvl_usd"], places=3)
        self.assertGreater(rows["jito"]["fees_30d_usd"], 0)
        self.assertLess(len(out), 5200)

    def test_token_market_and_peers(self):
        out, _, _ = self.call("token_market", {"coingecko_id": "staked-trx"})
        f = self.facts(out)
        self.assertGreater(f["market_cap"]["value"], 1e9)
        self.assertIn("fdv_to_mcap", f)
        self.assertGreaterEqual(f["venues"]["value"], 2)
        self.assertTrue(json.loads(out)["rows"][0]["venue"])
        out, _, _ = self.call("market_peers", {"ids": ["staked-trx", "staked-ether", "jito-staked-sol", "msol"]})
        self.assertGreaterEqual(len(json.loads(out)["rows"]), 3)

    def test_dex_pairs_on_robinhood(self):
        out, _, _ = self.call("dex_pairs", {"chain": "robinhood", "address": RH_TOKEN})
        f = self.facts(out)
        self.assertGreater(f["dex_liquidity"]["value"], 0)
        # DexScreener answered [] for this token on 11 Oct 2026 (recorded), so GeckoTerminal answered
        self.assertIn("/networks/robinhood/tokens/", f["dex_pairs"]["source_url"])

    def test_holders_on_ethereum(self):
        out, _, _ = self.call("token_holders", {"chain": "ethereum", "address": UNI, "top": 5})
        f = self.facts(out)
        self.assertEqual(f["holders_count"]["value"], 407427)
        self.assertIn("eth.blockscout.com", f["holders_count"]["source_url"])   # the keyless instance: no PRO credits
        rows = json.loads(out)["rows"]
        self.assertEqual(len(rows), 5)
        self.assertTrue(rows[0]["is_contract"])
        self.assertGreater(f["top10_share"]["value"], 10)

    def test_authorities_robinhood_solana_sui(self):
        out, _, _ = self.call("token_authorities", {"chain": "robinhood", "address": RH_TOKEN})
        f = self.facts(out)
        self.assertIn("mint(address,uint256)", f["can_mint"]["value"])
        self.assertIn("renounced", f["owner"]["value"])
        self.assertTrue(any("Blockscout PRO key" in n for n in json.loads(out)["notes"]))
        with mock.patch.dict(os.environ, {"HELIUS_API_KEY": "placeholder-helius"}):
            out, _, _ = self.call("token_authorities", {"chain": "solana", "address": JUP})
        f = self.facts(out)
        self.assertIn("none", f["mint_authority"]["value"])
        self.assertEqual(f["token_program"]["value"], "spl-token")
        out, _, _ = self.call("token_authorities", {"chain": "sui", "address": DEEP})
        f = self.facts(out)
        self.assertIn("mintable", f["supply_state"]["value"])
        self.assertEqual(f["regulated"]["value"], "UNREGULATED")

    def test_repo_activity(self):
        out, _, _ = self.call("repo_activity", {"repo": "https://github.com/lidofinance/core"})
        f = self.facts(out)
        self.assertEqual(f["stars"]["value"], 498)
        self.assertGreater(f["commits_last_90d"]["value"], 0)
        self.assertGreater(f["commit_authors_last_90d"]["value"], 0)


class CoverageTests(DataTestCase):
    def test_plain_unavailable_sentences(self):
        cases = [
            ({"chain": "tron", "address": STRX}, "TRON is not a watched chain"),
            ({"chain": "robinhood", "address": RH_TOKEN}, "free Blockscout PRO key"),
            ({"chain": "base", "address": "0x4ed4E862860beD51a9570b96d89aF5E1B0Efefed"}, "paid Blockscout PRO plan"),
            ({"chain": "bsc", "address": "0x0E09FaBB73Bd3Ade0a17ECC321fD13a19e81cE82"}, "paid only"),
            ({"chain": "sui", "address": DEEP}, "paid indexer"),
            ({"chain": "solana", "address": JUP}, "Helius key"),
            ({"chain": "fantom", "address": "0x1"}, "not covered"),
        ]
        for args, want in cases:
            out, ok, _ = self.call("token_holders", args)
            self.assertTrue(out.startswith("unavailable: "), out)
            self.assertIn(want, out)
        self.assertEqual(self.transport.calls, [])  # refused before any request

    def test_capability_gap_per_chain(self):
        from worker.agents import load_registry
        from worker.data import capability_gap
        needs = load_registry(overrides=False)["onchain"].data_needs
        self.assertIn("TRON is not a watched chain", capability_gap(needs, "tron"))
        for chain in ("solana", "ethereum", "base", "bsc", "sui", "robinhood", None, "unknown"):
            self.assertIsNone(capability_gap(needs, chain), chain)
        self.assertIsNone(capability_gap(load_registry(overrides=False)["narrative"].data_needs, "tron"))

    def test_keys_never_leave_the_request(self):
        """With a Helius key set, the request carries it; the snapshot, the
        recorded URL and the answer do not."""
        from worker import data
        seen: list[str] = []

        async def fake(method, url, headers, body):
            seen.append(url)
            return 200, {}, json.dumps({"jsonrpc": "2.0", "result": {"value": {"uiAmount": 1000.0}}}).encode()

        with mock.patch.object(data, "TRANSPORT", fake), mock.patch.dict(os.environ, {"HELIUS_API_KEY": "placeholder-key-1"}):
            ctx = self.ctx()
            out, ok, _ = self.call("token_holders", {"chain": "solana", "address": JUP}, ctx)
        self.assertTrue(any("placeholder-key-1" in u for u in seen))
        self.assertNotIn("placeholder-key-1", out)
        self.assertTrue(ctx.snapshots and all("placeholder-key-1" not in u for u in ctx.snapshots))
        for p in (ctx.run_dir / "snapshots").iterdir():
            self.assertNotIn("placeholder-key-1", p.read_text())

    def test_cache_per_run_and_across_runs(self):
        self.call("protocol_overview", {"name": "justlend-strx"})
        n = len(self.transport.calls)
        ctx = self.ctx()
        self.call("protocol_overview", {"name": "justlend-strx"}, ctx)   # new run: disk cache
        self.call("protocol_overview", {"name": "justlend-strx"}, ctx)   # same run: memo
        # only the failed fees call (never cached) is asked again, once per run
        self.assertEqual(len(self.transport.calls), n + 1)
        self.assertTrue(ctx.snapshots)   # the cached bodies are still snapshotted for this run


class KeyedPathTests(DataTestCase):
    """The keyed paths, on responses recorded with the operator's keys on
    11 Oct 2026 (Blockscout PRO on Robinhood Chain, Helius on Solana); the
    tests use placeholder keys, which never reach a result or a snapshot."""

    def tearDown(self):
        self.assertEqual(self.transport.misses, [])
        super().tearDown()

    def test_robinhood_holders_and_verification_through_blockscout_pro(self):
        seen: list[str] = []
        inner = self.transport

        async def spy(method, url, headers, body):
            seen.append(url)
            return await inner(method, url, headers, body)

        from worker import data
        with mock.patch.object(data, "TRANSPORT", spy), mock.patch.dict(os.environ, {"BLOCKSCOUT_API_KEY": "not-a-real-key"}):
            ctx = self.ctx()
            out, ok, _ = self.call("token_holders", {"chain": "robinhood", "address": RH_TOKEN, "top": 5}, ctx)
            aout, aok, _ = self.call("token_authorities", {"chain": "robinhood", "address": RH_TOKEN}, ctx)
        self.assertTrue(ok and aok, out + aout)
        f = self.facts(out)
        self.assertEqual(f["holders_count"]["value"], 13)
        self.assertTrue(f["holders_count"]["source_url"].startswith("https://api.blockscout.com/4663/api/v2/tokens/"))
        self.assertEqual(json.loads(out)["rows"][0]["tag"], "UniswapV3Pool")
        a = self.facts(aout)
        self.assertIs(a["source_verified"]["value"], True)
        self.assertEqual(a["proxy_type"]["value"], "none")
        self.assertTrue(any("apikey=not-a-real-key" in u for u in seen if "api.blockscout.com" in u))
        for text in (out, aout, *[p.read_text() for p in (ctx.run_dir / "snapshots").iterdir()]):
            self.assertNotIn("not-a-real-key", text)

    def test_solana_holder_count_is_capped_and_says_so(self):
        from worker.data import sources as S
        with mock.patch.object(S, "SOL_HOLDER_PAGES", 2), mock.patch.dict(os.environ, {"HELIUS_API_KEY": "placeholder-helius"}):
            out, ok, _ = self.call("token_holders", {"chain": "solana", "address": JUP, "top": 5})
        f = self.facts(out)
        self.assertTrue(str(f["holders_count"]["value"]).endswith("+"), f["holders_count"])
        self.assertIn("at least", f["holders_count"]["note"])
        pages = [c for c in self.transport.calls if "helius" in c]
        self.assertLessEqual(sum(1 for _ in pages), 5)   # supply, largest, owners, two pages
        self.assertNotIn("placeholder-helius", out)

    def test_solana_holder_count_small_token_and_page_cap(self):
        """A token under one page is counted exactly; a token that never ends
        stops at the cap, never an unbounded scan."""
        from worker import data
        from worker.data import sources as S
        das_calls = []

        def fake_for(endless: bool):
            async def fake(method, url, headers, body):
                req = json.loads(body)
                m = req["method"]
                if m == "getTokenSupply":
                    res = {"value": {"uiAmount": 1000.0}}
                elif m == "getTokenLargestAccounts":
                    res = {"value": [{"address": "acct1", "uiAmount": 600.0}, {"address": "acct2", "uiAmount": 400.0}]}
                elif m == "getMultipleAccounts":
                    res = {"value": [{"data": {"parsed": {"info": {"owner": "own1"}}}}, {"data": {"parsed": {"info": {"owner": "own2"}}}}]}
                else:
                    das_calls.append(req["params"].get("cursor"))
                    n = S.SOL_HOLDER_PAGE if endless else 3
                    page = len(das_calls)
                    res = {"token_accounts": [{"owner": f"o{page}-{i % (n - 1 or 1)}", "amount": 1} for i in range(n)],
                           "cursor": f"c{page}" if endless else None}
                return 200, {}, json.dumps({"jsonrpc": "2.0", "id": 1, "result": res}).encode()
            return fake

        with mock.patch.dict(os.environ, {"HELIUS_API_KEY": "placeholder-helius"}):
            with mock.patch.object(data, "TRANSPORT", fake_for(False)):
                out, _, _ = self.call("token_holders", {"chain": "solana", "address": "SmallMint111"})
            self.assertEqual(self.facts(out)["holders_count"]["value"], 2)
            das_calls.clear()
            with mock.patch.object(data, "TRANSPORT", fake_for(True)):
                out, _, _ = self.call("token_holders", {"chain": "solana", "address": "EndlessMint111"})
        self.assertEqual(len(das_calls), S.SOL_HOLDER_PAGES)
        self.assertEqual(das_calls[0], None)
        self.assertEqual(das_calls[1], "c1")
        self.assertTrue(str(self.facts(out)["holders_count"]["value"]).endswith("+"))


class YieldsAndStablecoinsTests(DataTestCase):
    def tearDown(self):
        self.assertEqual(self.transport.misses, [])
        super().tearDown()

    def test_protocol_yields(self):
        out, ok, _ = self.call("protocol_yields", {"project": "lido"})
        self.assertTrue(ok, out)
        f = self.facts(out)
        self.assertGreater(f["pools_tvl"]["value"], 1e10)
        self.assertAlmostEqual(f["tvl_weighted_apy"]["value"], 2.203, places=3)
        self.assertEqual(json.loads(out)["rows"][0]["symbol"], "STETH")
        self.assertLess(len(out), 5000)
        out, ok, _ = self.call("protocol_yields", {"project": "no-such-project"})
        self.assertTrue(out.startswith("unavailable: "))

    def test_stablecoin_supply(self):
        out, ok, _ = self.call("stablecoin_supply", {"stablecoin": "usdc"})
        f = self.facts(out)
        self.assertGreater(f["circulating"]["value"], 1e10)
        self.assertGreater(f["share_of_all_stablecoins"]["value"], 0)
        self.assertIn("supply_change_30d", f)
        self.assertAlmostEqual(f["price"]["value"], 1.0, places=1)
        out, ok, _ = self.call("stablecoin_supply", {})
        d = json.loads(out)
        self.assertEqual(d["rows"][0]["symbol"], "USDT")
        self.assertLess(len(out), 5000)

    def test_narrative_role_declares_and_is_told_about_them(self):
        from worker.agents import load_registry
        from worker.data import capability
        spec = load_registry(overrides=False)["narrative"]
        for tool in ("protocol_yields", "stablecoin_supply"):
            self.assertIn(tool, spec.tools)
            self.assertIn(tool, spec.system_prompt)
        self.assertIn("yields", spec.data_needs)
        self.assertIn("stablecoins", spec.data_needs)
        self.assertEqual(capability("yields", "tron"), (True, "public API, no key needed"))
        r = asyncio.run(__import__("worker.policy", fromlist=["make_guard"]).make_guard(self.tmp)(
            "WebFetch", {"url": "https://yields.llama.fi/pools"}, None))
        self.assertIn("protocol_yields", r.message)


class LimitsAndUsageTests(DataTestCase):
    def test_one_limiter_per_host_shared_across_concurrent_roles(self):
        """Three roles calling one host at once get consecutive slots from the
        same table, and a thread claiming meanwhile gets its own slot."""
        import threading
        from worker import data
        lim = data.HostLimiter()
        with mock.patch.object(data, "RATE_SCALE", 1.0), mock.patch.dict(data.HOST_INTERVAL, {"api.dexscreener.com": 0.5}):
            delays = [lim.claim("api.dexscreener.com") for _ in range(3)]
            other: list[float] = []
            t = threading.Thread(target=lambda: other.append(lim.claim("api.dexscreener.com")))
            t.start()
            t.join()
            self.assertEqual(lim.claim("api.geckoterminal.com"), 0.0)   # another host is not held up
        self.assertAlmostEqual(delays[0], 0.0, places=2)
        self.assertAlmostEqual(delays[1], 0.5, places=1)
        self.assertAlmostEqual(delays[2], 1.0, places=1)
        self.assertAlmostEqual(other[0], 1.5, places=1)

    def test_coingecko_interval_with_and_without_the_demo_key(self):
        from worker import data
        with mock.patch.object(data, "RATE_SCALE", 1.0):
            self.assertEqual(data.LIMITER.interval("api.coingecko.com"), 3.0)
            with mock.patch.dict(os.environ, {"COINGECKO_API_KEY": "placeholder-cg"}):
                self.assertEqual(data.LIMITER.interval("api.coingecko.com"), 2.0)
            self.assertEqual(data.LIMITER.interval("api.blockscout.com"), 0.25)
            self.assertEqual(data.LIMITER.interval("api.geckoterminal.com"), 2.1)

    def test_blockscout_credit_counter_and_daily_line(self):
        from worker import data
        u = data.Usage()
        with mock.patch.object(data, "_today", lambda: "2026-10-11"):
            for left in ("99980", "99960", "99940"):
                u.record("api.blockscout.com", 200, {"x-credits-remaining": left})
            u.record("api.coingecko.com", 200, {})
            u.record("api.llama.fi", 200, {})   # not metered
            day = u.day()
        self.assertEqual(day["api.blockscout.com"], {"calls": 3, "credits_estimated": 60, "credits_remaining": 99940})
        self.assertNotIn("api.llama.fi", day)
        with mock.patch.object(data, "_today", lambda: "2026-10-11"):
            self.assertEqual(data.Usage().day()["api.blockscout.com"]["calls"], 3)   # persisted: a restart keeps the day
        logged: list[str] = []
        with mock.patch.object(data, "_today", lambda: "2026-10-11"):
            u.maybe_log(logged.append)
            u.maybe_log(logged.append)   # once a day
        self.assertEqual(len(logged), 1)
        self.assertIn("Blockscout PRO 3 calls, about 60 credits", logged[0])
        self.assertIn("99,940 left", logged[0])
        self.assertIn("CoinGecko 1 calls", logged[0])

    def test_blockscout_calls_stop_near_the_daily_credit_floor(self):
        from worker import data
        u = data.Usage()
        with mock.patch.object(data, "USAGE", u), mock.patch.dict(os.environ, {"BLOCKSCOUT_API_KEY": "not-a-real-key"}):
            u.record("api.blockscout.com", 200, {"x-credits-remaining": "1500"})
            out, ok, _ = self.call("token_holders", {"chain": "robinhood", "address": RH_TOKEN})
        self.assertTrue(out.startswith("unavailable: "), out)
        self.assertIn("credits are left", out)
        self.assertEqual([c for c in self.transport.calls if "blockscout" in c], [])

    def test_connection_status_marks_success_and_error_never_the_key(self):
        from worker import data

        class Conn:
            def __init__(self):
                self.rows = []

            def execute(self, sql, args):
                self.rows.append((sql, args))

        conn = Conn()
        data._conn_marks.clear()
        with mock.patch.dict(os.environ, {"BLOCKSCOUT_API_KEY": "not-a-real-key"}):
            data.mark_connection(conn, "api.blockscout.com", True)
            data.mark_connection(conn, "api.blockscout.com", True)    # throttled
            data.mark_connection(conn, "api.blockscout.com", False,
                                 "HTTP 402: refused https://api.blockscout.com/8453/api/v2/x?apikey=not-a-real-key")
            data.mark_connection(conn, "api.llama.fi", False, "x")    # not a keyed service
            data.report_data_keys(conn)
        self.assertEqual(len(conn.rows), 2 + len(data.DATA_KEYS))
        self.assertIn("last_success", conn.rows[0][0])
        self.assertEqual(conn.rows[0][1], ("blockscout", True))
        self.assertIn("last_error", conn.rows[1][0])
        self.assertNotIn("not-a-real-key", json.dumps([r[1] for r in conn.rows]))
        reported = {r[1][0]: r[1][1] for r in conn.rows[2:]}
        self.assertEqual(reported, {"coingecko": False, "blockscout": True, "solana_rpc": False})

    def test_no_key_in_any_fixture(self):
        pat = re.compile(r"apikey=|api-key=|api_key=|x_cg_demo_api_key|x-cg-demo-api-key|proapi_[A-Za-z0-9]|CG-[A-Za-z0-9]{12}", re.I)
        files = list(FIX.glob("*.json"))
        self.assertGreater(len(files), 30)
        for f in files:
            self.assertIsNone(pat.search(f.read_text()), f.name)


class GuardTests(DataTestCase):
    def test_fetch_refuses_api_hosts_and_names_the_tool(self):
        out, ok, _ = self.call("fetch", {"url": "https://api.llama.fi/protocol/lido"})
        self.assertFalse(ok)
        self.assertIn("compare_protocols", out)
        out, ok, _ = self.call("fetch", {"url": f"https://apilist.tronscanapi.com/api/token_trc20/holders?contract={STRX}"})
        self.assertFalse(ok)
        self.assertIn("TRON is not a watched chain", out)

    def test_failure_memory_refuses_the_third_identical_call(self):
        from worker import tools
        hits = []

        async def get(url, ua):
            hits.append(url)
            return url, 400, "application/json", b'{"message":"some parameters are missing"}', False

        with mock.patch.object(tools, "_get", get):
            ctx = self.ctx()
            url = "https://example.org/api/holders?contract=X"
            outs = [self.call("fetch", {"url": url}, ctx)[0] for _ in range(4)]
        self.assertEqual(len(hits), 2)
        self.assertIn("HTTP 400", outs[0])
        self.assertIn("some parameters are missing", outs[0])
        self.assertTrue(outs[2].startswith("refused without running"))
        self.assertIn("some parameters are missing", outs[2])  # the original error, at no cost
        self.assertTrue(outs[3].startswith("refused without running"))

    def test_json_from_other_hosts_is_an_outline(self):
        from worker import tools
        big = json.dumps({"data": [{"t": i, "v": "x" * 50, "nested": {"a": list(range(100))}} for i in range(5000)]}).encode()

        async def get(url, ua):
            return url, 200, "application/json", big, False

        with mock.patch.object(tools, "_get", get):
            out, ok, _ = self.call("fetch", {"url": "https://example.org/history.json"})
        self.assertTrue(ok)
        self.assertLess(len(out), 3300)
        self.assertIn("outline", out)
        self.assertIn("4997 more", out)


class SdkPathTests(DataTestCase):
    """The Claude SDK path gets the same tools as an in-process MCP server;
    nothing here starts a session."""

    def test_data_server_names_are_allowed_and_route_through_dispatch(self):
        from worker.loops.claude_sdk import data_server
        from worker.policy import ALLOWED_MCP_TOOLS
        from worker.data.tools import NAMES
        self.assertEqual({f"mcp__data__{n}" for n in NAMES}, set(ALLOWED_MCP_TOOLS))
        ctx = self.ctx()
        server, names = data_server(ctx, ("fetch", "token_holders", "protocol_overview", "evidence_append"))
        self.assertIsNotNone(server)
        self.assertEqual(names, ["mcp__data__token_holders", "mcp__data__protocol_overview"])
        self.assertEqual(data_server(ctx, ("fetch", "search")), (None, []))

    def test_webfetch_guard_refuses_api_hosts(self):
        from worker.policy import make_guard
        guard = make_guard(self.tmp)
        r = asyncio.run(guard("WebFetch", {"url": "https://api.coingecko.com/api/v3/coins/staked-trx"}, None))
        self.assertIn("token_market", r.message)
        r = asyncio.run(guard("WebFetch", {"url": "https://apilist.tronscanapi.com/api/token_trc20"}, None))
        self.assertIn("TRON is not a watched chain", r.message)
        r = asyncio.run(guard("mcp__data__token_holders", {}, None))
        self.assertEqual(type(r).__name__, "PermissionResultAllow")


# --- the JustLend replay ---------------------------------------------------------

class Turns:
    """A scripted model: each research turn is a list of (tool, args); the
    turn after the last answers with `final`. Usage is counted the way the
    provider bills (spend_sim): 4 characters a token, the longest cached
    prefix of messages a cache hit."""

    def __init__(self, turns: list[list[tuple[str, dict[str, Any]]]], final: str | None):
        self.turns, self.final = turns, final
        self.requests: list[list[str]] = []
        self.usages: list[dict[str, Any]] = []
        self.bodies: list[dict[str, Any]] = []
        self.n = 0

    def answer(self, body: dict[str, Any]):
        ser = serial(body["messages"])
        hit = 0
        for prev in self.requests:
            same = 0
            for a, b in zip(ser, prev):
                if a != b:
                    break
                same += 1
            hit = max(hit, sum(len(s) for s in ser[:same]))
        tools_chars = len(json.dumps(body.get("tools"))) if body.get("tools") else 0
        if hit and tools_chars:
            hit += tools_chars
        self.requests.append(ser)
        self.bodies.append(body)
        prompt = (sum(len(s) for s in ser) + tools_chars) // 4
        if self.n < len(self.turns):
            calls = [{"id": f"c{self.n}-{i}", "type": "function", "function": {"name": t, "arguments": json.dumps(a)}}
                     for i, (t, a) in enumerate(self.turns[self.n])]
            msg, out, finish = {"role": "assistant", "content": "", "reasoning_content": "r" * 800, "tool_calls": calls}, 500, "tool_calls"
        else:
            msg, out, finish = {"role": "assistant", "content": self.final or "done"}, 1500, "stop"
        self.n += 1
        usage = {"prompt_tokens": prompt, "prompt_cache_hit_tokens": hit // 4, "prompt_cache_miss_tokens": prompt - hit // 4,
                 "completion_tokens": out}
        self.usages.append(usage)
        return 200, {"id": f"t-{self.n}", "choices": [{"index": 0, "message": msg, "finish_reason": finish}], "usage": usage}


def fact_claim(n: int, role: str, component: str, out: str, name: str) -> dict[str, Any]:
    d = json.loads(out)
    f = next(x for x in d["facts"] if x["fact"] == name)
    f = {**f, **{"source_url": d["sources"][f["src"]]["url"], "retrieved_at": d["sources"][f["src"]]["retrieved_at"]}}
    return {"claim": {"claim_id": f"{role}-{n}", "claim": f"{name} is {f.get('value')}", "component": component,
                      "source_url": f.get("source_url", "https://api.llama.fi/protocols"), "retrieved_at": f.get("retrieved_at", "2026-10-11T00:00:00Z"),
                      "as_of": f.get("as_of"), "source_opened": True, "excerpt": json.dumps(f)[:200], "supports": True, "reliability": "primary"}}


class JustLendReplayTests(DataTestCase):
    TASK = ("Research subject: JustLend sTRX (kind: protocol).\nChain: tron. Identifier: justlend-strx.\nStarting URL: "
            "https://app.justlend.org/strx.\n")

    def run_role(self, role: str, script: Turns, no_data_turns: int = 4):
        from worker import prices
        from worker.agents import load_registry
        from worker.loops import native
        from worker.loops.native import Limits
        from worker.models import Choice
        prices.set_table(prices.embedded())
        spec = load_registry(overrides=False)[role]
        ctx = self.ctx()
        from worker.data import coverage_note
        task = self.TASK + f"Your role: {spec.role}.\n{coverage_note('tron')}\nYour workspace is {ctx.run_dir}."
        with mock.patch.object(native.httpx, "AsyncClient", _client_for(script)), \
                mock.patch.object(native.db, "kill_switch_on", lambda conn: False), mock.patch("worker.live.guard", lambda p: None):
            res = asyncio.run(native.run(Choice("deepseek", "deepseek-flash", "cheap"), spec.system_prompt, task, spec.tools,
                                         "RoleReport", ctx, max_turns=spec.max_turns, wall_seconds=600, budget_usd=0.5,
                                         audit=mock.MagicMock(), role=role, limits=Limits(15, 3, 6000, no_data_turns)))
        return res, ctx, price_usages(script.usages, "deepseek", "deepseek-flash")

    def test_wallet_role_is_skipped_before_it_starts(self):
        """The capability check skips onchain on TRON: no model call, no cost."""
        from worker.agents import load_registry
        from worker.data import capability_gap
        gap = capability_gap(load_registry(overrides=False)["onchain"].data_needs, "tron")
        self.assertIsNotNone(gap)
        self.assertIn("TRON is not a watched chain", gap)

    def test_wallet_role_old_behaviour_now_stops_cheaply(self):
        """If the wallet role did run (an operator override), the 10 Oct
        pattern ends in four turns: the TRONSCAN fetches are refused, the
        identical retry is refused without running, the typed tool says the
        chain is not watched, and the role reports no usable data with what
        it tried, without a final model call."""
        holders = f"https://apilist.tronscanapi.com/api/token_trc20/holders?start=0&limit=20&contract={STRX}"
        turns = [[("workspace_write", {"path": "questions.md", "content": "# Questions\n"}), ("fetch", {"url": holders})],
                 [("fetch", {"url": holders}), ("token_holders", {"chain": "tron", "address": STRX})],
                 [("fetch", {"url": holders + "&orderBy=-balance"}), ("token_holders", {"chain": "tron", "address": STRX})],
                 [("token_holders", {"chain": "tron", "address": STRX}), ("dex_pairs", {"chain": "tron", "address": STRX})],
                 [("fetch", {"url": "https://docs.justlend.org/"})]] * 3
        script = Turns(turns, None)
        res, ctx, cost = self.run_role("onchain", script)
        self.assertEqual(res.turns, 4)
        self.assertEqual(len(script.requests), 4)            # no final call
        self.assertTrue(res.ok and res.partial)
        self.assertIn("no usable data", res.output["stopped_because"])
        self.assertEqual(res.output["claims"], [])
        # the report is for a reader: what was tried stays in the audit file
        self.assertEqual(res.output["unknowns"], [])
        self.assertNotIn("session", res.output["summary"])
        self.assertTrue(any("TRON is not a watched chain" in t for t in ctx.tried))
        self.assertTrue(any("refused, failed 2 times before" in t for t in ctx.tried))
        self.assertEqual(self.transport.calls, [])            # nothing left the worker
        self.assertLess(cost, Decimal("0.05"), cost)

    def test_narrative_role_uses_compact_comparisons(self):
        """The narrative session on typed tools: four compact calls instead of
        4.4 MB of protocol histories, evidence recorded as it goes, a final
        answer, under 0.05 USD on deepseek-flash at the peak tier."""
        turns = [[("workspace_write", {"path": "questions.md", "content": "# Questions\n"}),
                  ("protocol_overview", {"name": "justlend-strx"})],
                 [("category_protocols", {"category": "Liquid Staking", "top": 5})],
                 [("compare_protocols", {"slugs": ["lido", "rocket-pool", "jito", "marinade"]})],
                 [("market_peers", {"ids": ["staked-trx", "staked-ether", "jito-staked-sol", "msol"]})]]
        overview, _, _ = self.call("protocol_overview", {"name": "justlend-strx"})
        claim = fact_claim(1, "narrative", "narrative", overview, "tvl")
        turns[1].append(("evidence_append", claim))
        claim2 = dict(claim["claim"], claim_id="narrative-2", component="mispricing", claim="Lido mcap/TVL is the set's low end")
        turns[2].append(("evidence_append", {"claim": claim2}))
        final = json.dumps({"role": "narrative", "summary": "sTRX is the largest TRON liquid staking token; comparables by TVL.",
                            "claims": [claim["claim"], claim2], "unknowns": ["no DefiLlama fees adapter for justlend-strx"],
                            "blocked_fetches": [], "questions_answered": []})
        script = Turns(turns, final)
        res, ctx, cost = self.run_role("narrative", script)
        self.assertTrue(res.ok)
        self.assertFalse(res.partial)
        self.assertEqual(len(res.output["claims"]), 2)
        self.assertNotIn("api.llama.fi/protocol/lido", " ".join(self.transport.calls))
        self.assertTrue(all("/protocol/" not in c for c in self.transport.calls))
        tool_msgs = [m for b in script.bodies for m in b["messages"] if m.get("role") == "tool"]
        self.assertTrue(tool_msgs and max(len(m["content"]) for m in tool_msgs) <= 6000)
        self.assertEqual(self.transport.misses, [])
        self.assertLess(cost, Decimal("0.05"), cost)
        print(f"\nJustLend narrative replay: {len(script.requests)} model calls, {cost:.4f} USD on deepseek-flash (peak)")


@unittest.skipUnless(DSN, "MANDATE_RESEARCH_TEST_DSN not set")
class JustLendBundleTests(unittest.TestCase):
    """The bundle on a TRON subject: the wallet role is recorded as skipped,
    with its reason and no cost, and never calls the model."""

    @classmethod
    def setUpClass(cls):
        cls.workspace = Path(tempfile.mkdtemp(prefix="data-bundle-"))
        replay.prepare_process(cls.workspace)
        from worker.config import SETTINGS
        SETTINGS.workspace = cls.workspace
        cls.conn = replay.connect(DSN)
        replay.migrate(cls.conn)

    def setUp(self):
        self.saved = replay.save_state(self.conn)
        replay.seed_replay(self.conn)
        self.conn.execute("update jobs set status = 'cancelled' where status in ('queued', 'running')")

    def tearDown(self):
        replay.restore_state(self.conn, self.saved)

    def test_tron_subject_skips_the_wallet_role(self):
        tag = uuid.uuid4().hex[:8]
        subject = {"kind": "protocol", "chain": "tron", "identifier": f"justlend-strx-{tag}", "name": "JustLend sTRX"}
        sid = self.conn.execute("""insert into subjects (kind, chain, identifier, name, status) values ('protocol', 'tron', %s, %s, 'candidate')
                                   returning id::text""", (subject["identifier"], subject["name"])).fetchone()["id"]
        jid = self.conn.execute("insert into jobs (kind, subject, priority, subject_id) values ('research', %s, 2, %s) returning id::text",
                                (json.dumps(subject), sid)).fetchone()["id"]
        with replay.recorded() as rec:
            replay.run_queue(self.conn)
        self.assertNotIn("onchain", rec.calls)
        run = self.conn.execute("""select status, model, cost_usd, error, turns from runs where job_id = %s and role = 'onchain'""",
                                (jid,)).fetchone()
        self.assertEqual(run["status"], "skipped")
        self.assertEqual(run["cost_usd"], 0)
        self.assertIn("TRON is not a watched chain", run["error"])
        ledger = self.conn.execute("""select count(*) as n from cost_ledger l join runs r on r.id = l.run_id
                                      where r.job_id = %s and r.role = 'onchain'""", (jid,)).fetchone()["n"]
        self.assertEqual(ledger, 0)
        for role in ("project", "social", "narrative"):
            self.assertIn(role, rec.calls)


if __name__ == "__main__":
    unittest.main()
