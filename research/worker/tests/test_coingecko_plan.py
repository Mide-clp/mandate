"""CoinGecko's plan (MANDATE_RESEARCH_COINGECKO_PLAN: pro by default, or
demo), the daily CoinGecko ceiling the worker shares with the core
(MANDATE_RESEARCH_CG_PER_DAY, counted in api_calls under host coingecko) and
the Solana RPC URL read from its key file. Every key here is made up."""
from __future__ import annotations

import asyncio
import os
import tempfile
import unittest
import uuid
from pathlib import Path
from unittest import mock

from tests import scripted as replay

DSN = replay.safe_dsn()
FAKE_KEY = "made-up-cg-key"


def _no_db_env() -> dict[str, str]:
    return {k: v for k, v in os.environ.items() if k not in ("DATABASE_URL", "MANDATE_RESEARCH_DATABASE_URL")}


class PlanTests(unittest.TestCase):
    def test_pro_is_the_default_and_demo_keeps_the_old_host(self):
        from worker import data
        env = {**_no_db_env(), "COINGECKO_API_KEY": FAKE_KEY}
        env.pop("COINGECKO_API_KEY_FILE", None)
        env.pop("MANDATE_RESEARCH_COINGECKO_PLAN", None)
        with mock.patch.dict(os.environ, env, clear=True):
            self.assertEqual(data.cg_api(), "https://pro-api.coingecko.com/api/v3")
            self.assertEqual(data.cg_headers(), {"x-cg-pro-api-key": FAKE_KEY})
            from worker.data import sources as S
            self.assertTrue(S.coin_url("bitcoin").startswith("https://pro-api.coingecko.com/api/v3/coins/bitcoin?"))
            os.environ["MANDATE_RESEARCH_COINGECKO_PLAN"] = "demo"
            self.assertEqual(data.cg_api(), "https://api.coingecko.com/api/v3")
            self.assertEqual(data.cg_headers(), {"x-cg-demo-api-key": FAKE_KEY})
            os.environ["MANDATE_RESEARCH_COINGECKO_PLAN"] = "pro"
            os.environ.pop("COINGECKO_API_KEY")
            self.assertEqual(data.cg_api(), "https://api.coingecko.com/api/v3")   # keyless: the public host
            self.assertEqual(data.cg_headers(), {})

    def test_the_pro_host_is_limited_metered_and_named(self):
        from worker import data
        self.assertIn("pro-api.coingecko.com", data.METERED)
        self.assertEqual(data.CONNECTION_NAMES["pro-api.coingecko.com"], "coingecko")
        with mock.patch.object(data, "RATE_SCALE", 1.0), mock.patch.dict(os.environ, {"COINGECKO_API_KEY": FAKE_KEY}):
            self.assertEqual(data.LIMITER.interval("pro-api.coingecko.com"), 0.25)
        u = data.Usage()
        with tempfile.TemporaryDirectory() as tmp, mock.patch.dict(os.environ, {"MANDATE_RESEARCH_DATA_CACHE": tmp}), \
                mock.patch.object(data, "_today", lambda: "2026-12-05"):
            u.record("pro-api.coingecko.com", 200, {})
            u.record("api.coingecko.com", 200, {})
            self.assertIn("CoinGecko 2 calls", data.Usage.line("2026-12-05", u.day()))


class _Transport:
    def __init__(self) -> None:
        self.calls: list[tuple[str, dict[str, str]]] = []

    async def __call__(self, method, url, headers, body):
        self.calls.append((url, dict(headers)))
        return 200, {"content-type": "application/json"}, b'{"id": "x"}'


class CeilingTests(unittest.TestCase):
    """Without a database the count falls back to a file beside the cache;
    the same code path counts in api_calls when one is there."""

    def setUp(self):
        from worker import data
        self.tmp = Path(tempfile.mkdtemp(prefix="cg-ceiling-"))
        self.transport = _Transport()
        env = {**_no_db_env(), "MANDATE_RESEARCH_DATA_CACHE": str(self.tmp / "cache"), "COINGECKO_API_KEY": FAKE_KEY,
               "MANDATE_RESEARCH_CG_PER_DAY": "2"}
        env.pop("COINGECKO_API_KEY_FILE", None)
        env.pop("MANDATE_RESEARCH_COINGECKO_PLAN", None)
        self.patches = [mock.patch.object(data, "TRANSPORT", self.transport), mock.patch.object(data, "RATE_SCALE", 0),
                        mock.patch.dict(os.environ, env, clear=True)]
        for p in self.patches:
            p.start()

    def tearDown(self):
        for p in self.patches:
            p.stop()

    def ctx(self, conn=None):
        from worker.tools import ToolContext
        run_dir = self.tmp / f"run-{uuid.uuid4().hex[:6]}"
        run_dir.mkdir()
        return ToolContext("run-test", run_dir, conn, ["*"], snapshots={})

    def get(self, ctx, coin: str):
        from worker import data
        from worker.data import sources as S
        return asyncio.run(data.get_json(ctx, S.coin_url(coin), source="CoinGecko", headers=data.cg_headers()))

    def test_calls_stop_at_the_ceiling_with_a_plain_sentence_and_no_retry(self):
        from worker import data
        ctx = self.ctx()
        self.get(ctx, "a")
        self.get(ctx, "b")
        with self.assertRaises(data.DataUnavailable) as e:
            self.get(ctx, "c")
        self.assertIn("2 calls for today are used", str(e.exception))
        self.assertIn("00:00 UTC", str(e.exception))
        self.assertEqual(len(self.transport.calls), 2)
        with self.assertRaises(data.DataUnavailable):
            self.get(ctx, "c")   # refused again from the run's memo, nothing counted or sent
        self.assertEqual(len(self.transport.calls), 2)
        url, headers = self.transport.calls[0]
        self.assertTrue(url.startswith("https://pro-api.coingecko.com/"))
        self.assertEqual(headers.get("x-cg-pro-api-key"), FAKE_KEY)
        self.assertNotIn(FAKE_KEY, url)

    def test_a_cached_answer_is_not_counted(self):
        ctx = self.ctx()
        self.get(ctx, "a")
        self.get(self.ctx(), "a")   # a new run reads the disk cache
        self.get(self.ctx(), "b")
        self.assertEqual(len(self.transport.calls), 2)

    def test_zero_sends_no_coingecko_call(self):
        from worker import data
        os.environ["MANDATE_RESEARCH_CG_PER_DAY"] = "0"
        with self.assertRaises(data.DataUnavailable):
            self.get(self.ctx(), "a")
        self.assertEqual(self.transport.calls, [])

    def test_the_fact_pack_and_the_identity_check_take_from_the_same_day(self):
        from worker import quota
        from worker.facts import cache, identity, sources as fs
        for _ in range(2):
            quota.take(quota.CG, 2)
        with mock.patch.object(cache, "CACHE_DIR", self.tmp / "facts"), \
                mock.patch.object(cache, "_http", side_effect=AssertionError("no CoinGecko call past the ceiling")), \
                mock.patch("urllib.request.urlopen", side_effect=AssertionError("no CoinGecko call past the ceiling")):
            payload, _, err = fs.coingecko_coin("bitcoin")
            self.assertIsNone(payload)
            self.assertIn("calls for today are used", err)
            self.assertEqual(identity.candidates("BTC"), [])

    @unittest.skipUnless(DSN, "MANDATE_RESEARCH_TEST_DSN not set")
    def test_one_count_in_api_calls_shared_with_the_core(self):
        from worker import data
        conn = replay.connect(DSN)
        try:
            replay.migrate(conn)
            conn.execute("delete from api_calls where host = 'coingecko'")
            # the core's calls today (core/cmd/core/cg_ceiling.go counts under the same host)
            conn.execute("insert into api_calls (day, host, calls) values ((now() at time zone 'utc')::date, 'coingecko', 1)")
            ctx = self.ctx(conn)
            self.get(ctx, "a")
            n = conn.execute("""select calls from api_calls where host = 'coingecko'
                                and day = (now() at time zone 'utc')::date""").fetchone()["calls"]
            self.assertEqual(n, 2)
            with self.assertRaises(data.DataUnavailable):
                self.get(ctx, "b")
            self.assertEqual(len(self.transport.calls), 1)
        finally:
            conn.execute("delete from api_calls where host = 'coingecko'")
            conn.close()


class SolanaRPCTests(unittest.TestCase):
    def test_a_helius_rpc_url_from_its_key_file_unlocks_solana_holders(self):
        from worker import data
        with tempfile.TemporaryDirectory() as tmp:
            f = Path(tmp) / "solana_rpc_url"
            f.write_text("https://mainnet.helius-rpc.com/?api-key=made-up-rpc-key\n")
            env = {k: v for k, v in os.environ.items() if not k.startswith(("HELIUS_API_KEY", "SOLANA_RPC_URL"))}
            env["SOLANA_RPC_URL_FILE"] = str(f)
            with mock.patch.dict(os.environ, env, clear=True):
                self.assertEqual(data.helius_url(), "https://mainnet.helius-rpc.com/?api-key=made-up-rpc-key")
                ok, why = data.capability("holders", "solana")
                self.assertTrue(ok)
                self.assertNotIn("made-up-rpc-key", why)
                f.write_text("https://rpc.example.invalid/made-up-path-key\n")
                self.assertIsNone(data.helius_url())   # DAS needs Helius; another RPC is not used for holders
                self.assertNotIn("made-up-path-key", data.capability("holders", "solana")[1])


if __name__ == "__main__":
    unittest.main()
