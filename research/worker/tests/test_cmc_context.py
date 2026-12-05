"""CoinMarketCap's research context in the worker (migration 0055): the
metrics read the core's nightly tables, each with a gate when there is no
match or too little history; the fact pack's cmc block labels every field
with its source; the reddit metrics are retired; the dev metrics read
GitHub through CoinMarketCap's source_code repo. Placeholder coins only, no
AI calls, no network (GitHub answers are patched in).

The database tests need a throwaway Postgres (MANDATE_RESEARCH_TEST_DSN, never the
live one) and are skipped without it."""
from __future__ import annotations

import json
import unittest
import uuid
from datetime import date, timedelta
from unittest import mock

from tests import scripted as replay

DSN = replay.safe_dsn()


class RetiredReddit(unittest.TestCase):
    """No database: the registry alone."""

    def test_the_compiler_may_not_choose_them(self):
        from worker.facts import registry as r
        reddit = [n for n in r.METRIC_REGISTRY if n.startswith("social.reddit_")]
        self.assertEqual(len(reddit), 3)
        for name in reddit:
            self.assertNotIn(name, r.metrics_for_asset("crypto"))
            self.assertNotIn(name, r.registry_for_prompt("crypto"))
            self.assertIn("retired", r.source_unavailable(name, "crypto"))
            res = r.evaluate_metric(name, "CNA", {}, {"asset_type": "crypto", "ticker": "CNA", "coingecko_id": "coin-a"})
            self.assertFalse(res["ok"])
            self.assertTrue(res["error"].startswith("retired: "))

    def test_old_conditions_stay_displayable_and_faulty(self):
        from worker.facts.labels import METRIC_LABELS
        from worker.thesis import figures
        self.assertEqual(METRIC_LABELS["social.reddit_active_48h"], "Reddit accounts active in 48 hours")
        got = figures.faults("hard", "[Coin A] keeps 500 active Reddit accounts",
                             {"metric": "social.reddit_active_48h", "op": "lt", "threshold": 500, "value_at_freeze": 900})
        self.assertEqual(len(got), 1)
        self.assertTrue(got[0].startswith("Its metric is no longer read: CoinGecko reports no Reddit figures"))

    def test_the_build_refuses_a_retired_metric(self):
        from worker.thesis import engine
        obj = {"headline": "[h]", "body": "[b]", "stance": "long", "conviction": 3, "horizon_months": 6,
               "predicates": [{"id": "reddit", "kind": "hard", "claim": "Reddit stays busy", "severity": "watch",
                               "metric": "social.reddit_active_48h", "op": "lt", "threshold": 100,
                               "persistence": {"consecutive_checks": 2}}]}
        out = engine.validate_thesis(obj, {"asset_type": "crypto", "ticker": "CNA", "metrics": {}})
        self.assertTrue(any("is retired" in o for o in out["offences"]), out["offences"])

    def test_new_metrics_are_labelled_and_in_families(self):
        from worker.facts.labels import METRIC_LABELS, table
        from worker.thesis.review import FAMILY_LABELS
        want = {"value.mcap_dominance": "its share of total crypto market cap",
                "price.change_90d": "the price change over 90 days",
                "flow.volume_7d_vs_30d": "seven day volume against its 30 day pace",
                "supply.unlocked_pct": "the share of supply CoinMarketCap counts as unlocked",
                "regime.btc_dominance": "bitcoin's share of total crypto market cap",
                "regime.cmc_fear_greed": "CoinMarketCap's fear and greed index",
                "category.mcap_change_30d": "its category's market cap change over 30 days"}
        for name, label in want.items():
            self.assertEqual(METRIC_LABELS[name], label)
            self.assertIn(name.split(".")[0], FAMILY_LABELS)
            self.assertNotIn("retired", table()[name])
        self.assertIn("retired", table()["social.reddit_subscribers"])


class DevFromGitHub(unittest.TestCase):
    """The dev metrics read GitHub through the source_code repo: patched
    answers, no network."""

    def _ctx(self):
        return {"asset_type": "crypto", "ticker": "CNA", "coingecko_id": "coin-a", "subject_id": None}

    def test_commits_prs_and_issues(self):
        from worker.facts import registry as r
        pages = {1: [{}] * 100, 2: [{}] * 37}

        def gh(path, key):
            if "/commits?" in path:
                page = int(path.rsplit("page=", 1)[1])
                return pages.get(page, []), "2026-10-21T00:00:00Z", None
            if "is%3Amerged" in path:
                return {"total_count": 41}, "2026-10-21T00:00:00Z", None
            if "state%3Aclosed" in path:
                return {"total_count": 300}, "2026-10-21T00:00:00Z", None
            if "state%3Aopen" in path:
                return {"total_count": 100}, "2026-10-21T00:00:00Z", None
            raise AssertionError(path)

        with mock.patch.object(r, "_github_of", return_value=("coin-a-example/protocol", "")), \
                mock.patch("worker.facts.sources._gh", side_effect=gh):
            v, src = r.m_dev_commits_4w("CNA", {}, self._ctx())
            self.assertEqual(v, 137.0)
            self.assertIn("https://github.com/coin-a-example/protocol", src)
            v, src = r.m_dev_prs_merged_30d("CNA", {}, self._ctx())
            self.assertEqual(v, 41.0)
            v, src = r.m_dev_issue_close_ratio("CNA", {}, self._ctx())
            self.assertAlmostEqual(v, 0.75)
            self.assertIn("300 closed of 400", src)

    def test_an_org_link_picks_its_main_repo(self):
        from worker.facts import registry as r
        repos = [{"full_name": "coin-a-example/fork", "fork": True, "stargazers_count": 900},
                 {"full_name": "coin-a-example/core", "fork": False, "stargazers_count": 120},
                 {"full_name": "coin-a-example/docs", "fork": False, "stargazers_count": 4}]
        with mock.patch("worker.facts.sources._gh", return_value=(repos, "x", None)):
            self.assertEqual(r.github_main_repo("coin-a-example"), ("coin-a-example/core", None))

    def test_no_repo_falls_back_with_the_reason(self):
        from worker.facts import registry as r
        with mock.patch.object(r, "_github_of", return_value=(None, "CoinMarketCap lists no GitHub source_code link")), \
                mock.patch.object(r, "coingecko_coin", return_value=(None, None, "placeholder outage")):
            v, why = r.m_dev_commits_4w("CNA", {}, self._ctx())
            self.assertIsNone(v)
            self.assertIn("no GitHub source_code link", why)

    def test_source_code_repo_parsing(self):
        from worker.facts import cmc
        self.assertEqual(cmc.github_repo({"source_code": ["https://gitlab.example.com/x", "https://github.com/coin-a-example/protocol.git"]}),
                         "coin-a-example/protocol")
        self.assertEqual(cmc.github_repo({"source_code": ["https://github.com/coin-a-example"]}), "coin-a-example")
        self.assertIsNone(cmc.github_repo({}))


class _Seeded(unittest.TestCase):
    """A placeholder coin matched to CoinMarketCap, with a profile, a nightly
    quote and the day's regime."""

    @classmethod
    def setUpClass(cls):
        cls.conn = replay.connect(DSN)
        replay.migrate(cls.conn)

    def setUp(self):
        from worker.facts import book as _book
        self.tag = uuid.uuid4().hex[:8]
        self.cid = 900000 + int(self.tag[:4], 16)
        self.btok = _book.bind(_book.Book(self.conn))
        c = self.conn
        self.sid = c.execute("""insert into subjects (kind, identifier, name, symbol, status) values ('coin', %s, %s, %s, 'watchlist')
                                returning id::text""", (f"coin-a-{self.tag}", f"[Coin A {self.tag}]", f"CA{self.tag[:4]}".upper())).fetchone()["id"]
        c.execute("""insert into subject_tokens (subject_id, source, coingecko_id, cmc_id, cmc_slug, cmc_source)
                     values (%s, 'coingecko', %s, %s, 'coin-a', 'map')""", (self.sid, f"coin-a-{self.tag}", self.cid))
        c.execute("""insert into cmc_asset_info (cmc_id, slug, name, symbol, description, tags, category, urls, contracts, date_added, date_launched, notice,
                         self_reported_market_cap) values (%s, 'coin-a', '[Coin A]', 'CNA', '[Coin A] says it is a placeholder.', %s, 'token', %s, %s,
                         '2021-03-01', '2021-02-15', '[Coin A] migrated its contract.', 61000)""",
                  (self.cid, json.dumps([{"slug": "defi", "name": "DeFi", "group": "CATEGORY"},
                                         {"slug": "layer-2", "name": "Layer 2", "group": "CATEGORY"},
                                         {"slug": "x-portfolio", "name": "[Fund] Portfolio", "group": "OTHERS"}]),
                   json.dumps({"website": ["https://coin-a.example.com/"], "technical_doc": ["https://docs.coin-a.example.com/"],
                               "source_code": ["https://github.com/coin-a-example/protocol"],
                               "explorer": ["https://explorer.example.com/token/0x1111"], "twitter": ["https://x.com/coin_a_example"]}),
                   json.dumps([{"chain": "ethereum", "address": "0x1111111111111111111111111111111111111111"},
                               {"chain": "solana", "address": "FakeMint1111111111111111111111111111111111"}])))
        c.execute("""insert into cmc_quote_daily (cmc_id, day, price, market_cap, circulating_supply, total_supply, max_supply,
                         unlocked_circulating_supply, fully_diluted_market_cap, market_cap_dominance, percent_change_7d, percent_change_30d,
                         percent_change_90d, volume_24h, volume_7d, volume_30d, cex_volume_24h, dex_volume_24h, num_market_pairs, cmc_rank)
                     values (%s, current_date, 0.0042, 2520000, 600000000, 1000000000, 1000000000, 550000000, 4200000, 0.0001,
                             4.4, -12, -31.25, 125000, 910000, 3600000, 100000, 25000, 212, 88)""", (self.cid,))
        c.execute("delete from cmc_regime_daily where day = current_date")
        c.execute("""insert into cmc_regime_daily (day, fear_greed, fear_greed_label, btc_dominance, eth_dominance, stablecoin_market_cap, defi_market_cap)
                     values (current_date, 38, 'Fear', 58.21, 12.4, 251000000000, 101500000000)""")
        self.ctx = {"asset_type": "crypto", "ticker": "CNA", "coingecko_id": f"coin-a-{self.tag}", "subject_id": self.sid}

    def tearDown(self):
        from worker.facts import book as _book
        _book._CURRENT.reset(self.btok)
        c = self.conn
        c.execute("delete from cmc_quote_daily where cmc_id = %s", (self.cid,))
        c.execute("delete from cmc_asset_info where cmc_id = %s", (self.cid,))
        c.execute("delete from cmc_category_daily where name like %s", (f"%{self.tag}%",))
        c.execute("delete from cmc_regime_daily where day = current_date")
        c.execute("delete from subject_tokens where subject_id = %s", (self.sid,))
        c.execute("delete from subjects where id = %s", (self.sid,))



@unittest.skipUnless(DSN, "MANDATE_RESEARCH_TEST_DSN not set")
class TablesTests(_Seeded):
    def test_metric_reads(self):
        from worker.facts import registry as r
        got = {n: r.evaluate_metric(n, "CNA", {}, dict(self.ctx)) for n in
               ("value.mcap_dominance", "flow.volume_7d_vs_30d", "supply.unlocked_pct", "regime.btc_dominance", "regime.cmc_fear_greed")}
        self.assertAlmostEqual(got["value.mcap_dominance"]["value"], 0.0001)
        self.assertAlmostEqual(got["flow.volume_7d_vs_30d"]["value"], (910000 / 7) / (3600000 / 30))
        self.assertAlmostEqual(got["supply.unlocked_pct"]["value"], 55.0)
        self.assertIn("CMC estimate", got["supply.unlocked_pct"]["source"])
        self.assertEqual(got["regime.btc_dominance"]["value"], 58.21)
        self.assertEqual(got["regime.cmc_fear_greed"]["value"], 38)
        self.assertIn("different index from alternative.me", got["regime.cmc_fear_greed"]["source"])
        for res in got.values():
            self.assertTrue(res["ok"], res)
        self.assertIn("coinmarketcap.com/currencies/coin-a", got["value.mcap_dominance"]["source"])

    def test_gates_without_a_match_or_history(self):
        from worker.facts import registry as r
        bare = {"asset_type": "crypto", "ticker": "CNZ", "coingecko_id": f"none-{self.tag}", "subject_id": None}
        for n in ("value.mcap_dominance", "supply.unlocked_pct", "flow.volume_7d_vs_30d", "category.mcap_change_30d"):
            res = r.evaluate_metric(n, "CNZ", {}, dict(bare))
            self.assertFalse(res["ok"])
            self.assertIn("no CoinMarketCap match", res["error"])
        # a category with fewer than 30 snapshots is gated, then reads
        res = r.evaluate_metric("category.mcap_change_30d", "CNA", {"category": f"Layer 2 {self.tag}"}, dict(self.ctx))
        self.assertFalse(res["ok"])
        self.assertIn("needs 30", res["error"])
        for i in range(31):
            self.conn.execute("""insert into cmc_category_daily (day, category_id, name, market_cap) values (current_date - %s, %s, %s, %s)""",
                              (30 - i, f"cat-{self.tag}", f"Layer 2 {self.tag}", 100.0 + i))
        res = r.evaluate_metric("category.mcap_change_30d", "CNA", {"category": f"Layer 2 {self.tag}"}, dict(self.ctx))
        self.assertTrue(res["ok"], res)
        self.assertAlmostEqual(res["value"], 30.0)

    def test_supply_fallback_behind_coingecko(self):
        from worker.facts import registry as r
        with mock.patch.object(r, "coingecko_coin", return_value=(None, None, "placeholder outage")):
            v, src = r.m_supply_circulating_pct("CNA", {}, dict(self.ctx))
            self.assertAlmostEqual(v, 60.0)
            self.assertIn("coinmarketcap.com/currencies/coin-a", src)
            v, src = r.m_supply_unlock_overhang_pct("CNA", {}, dict(self.ctx))
            self.assertAlmostEqual(v, 40.0)
        with mock.patch.object(r, "coingecko_chart", return_value=(None, None, "placeholder outage")):
            v, src = r.m_price_change_90d("CNA", {}, dict(self.ctx))
            self.assertEqual(v, -31.25)
            self.assertIn("percent_change_90d", src)

    def test_history_fallback_when_the_chart_fails(self):
        from worker.facts import registry as r
        for i in range(1, 30):
            self.conn.execute("insert into cmc_quote_daily (cmc_id, day, source, price, volume_24h) values (%s, current_date - %s, 'historical', %s, %s)",
                              (self.cid, i, 0.004, 100000.0))
        ctx = dict(self.ctx)
        with mock.patch.object(r, "coingecko_chart", return_value=(None, None, "placeholder outage")):
            v, src = r.m_flow_volume_vs_20d("CNA", {}, ctx)
        self.assertAlmostEqual(v, 1.25)
        self.assertIn("coinmarketcap.com/currencies/coin-a daily history", src)
        self.assertIn("CoinGecko chart failed", src)

    def test_pack_block_labels(self):
        from worker.facts import pack
        fails: list = []
        block = pack._cmc_block(dict(self.ctx), fails)
        self.assertEqual(fails, [])
        self.assertIn("self reported, not verified", block["tags"]["source"])
        self.assertIn("self reported, not verified", block["description"]["source"])
        self.assertIn("self reported, not verified", block["self_reported_market_cap"]["source"])
        self.assertEqual(block["tags"]["value"], "DeFi, Layer 2")
        self.assertIn("CMC estimate", block["unlocked_pct"]["source"])
        self.assertIn("CoinMarketCap fear and greed", block["fear_greed"]["source"])
        self.assertIn("different index from alternative.me", block["fear_greed"]["source"])
        self.assertTrue(block["market_cap"]["source"].startswith("coinmarketcap.com/currencies/coin-a"))
        for key, node in block.items():
            self.assertIsNotNone(node["value"], key)
            self.assertTrue(node["source"], key)
        facts = {"circulating_pct": {"value": None, "source": "CoinGecko", "reason": "x"},
                 "unlock_overhang_pct": {"value": None, "source": "CoinGecko", "reason": "x"},
                 "volume_24h": {"value": 5.0, "source": "CoinGecko"}}
        pack._cmc_fallbacks(facts, block)
        self.assertAlmostEqual(facts["circulating_pct"]["value"], 60.0)
        self.assertIn("CoinGecko had none", facts["circulating_pct"]["source"])
        self.assertAlmostEqual(facts["unlock_overhang_pct"]["value"], 40.0)
        self.assertEqual(facts["volume_24h"]["value"], 5.0)

    def test_render_and_size(self):
        from worker.facts import pack
        from worker.thesis import engine
        block = pack._cmc_block(dict(self.ctx), [])
        text = engine.render_market({"ticker": "CNA", "asset_type": "crypto", "market": {"cmc": block}})
        self.assertIn("COINMARKETCAP CONTEXT", text)
        self.assertIn("cmc.tags = DeFi, Layer 2", text)
        self.assertNotIn("NOT AVAILABLE", text)
        # compact: a realistic block stays under about 1,200 tokens (4 characters a token)
        self.assertLess(len(text) / 4, 1200, len(text))


class WorkerNeverCallsCoinMarketCap(unittest.TestCase):
    def test_the_pro_api_host_is_refused_whatever_the_allowlist(self):
        from worker import policy
        from worker.config import SETTINGS
        for allowed in (["*"], ["coinmarketcap.com"], []):
            with mock.patch.object(SETTINGS, "allowed_domains", allowed):
                self.assertFalse(policy._domain_allowed("https://pro-api.coinmarketcap.com/v1/key/info"))
                self.assertFalse(policy._domain_allowed("https://PRO-API.coinmarketcap.com./v3/fear-and-greed/latest"))
        self.assertIn("asset_profile", policy.typed_tool_refusal("https://pro-api.coinmarketcap.com/v2/cryptocurrency/info"))
        self.assertNotIn("pro-api.coinmarketcap.com", SETTINGS.allowed_domains)
        with mock.patch.object(SETTINGS, "allowed_domains", ["coinmarketcap.com"]):
            self.assertTrue(policy._domain_allowed("https://coinmarketcap.com/currencies/coin-a/"))


@unittest.skipUnless(DSN, "MANDATE_RESEARCH_TEST_DSN not set")
class AnalystTests(_Seeded):
    """The asset card, the asset_profile tool and repo_activity's fallback."""

    def setUp(self):
        super().setUp()
        c = self.conn
        c.execute("update cmc_quote_daily set day = '2026-10-20' where cmc_id = %s", (self.cid,))
        c.execute("update cmc_regime_daily set day = '2026-10-20' where day = current_date")
        c.execute("update cmc_asset_info set date_added = '2021-03-01T00:00:00Z', date_launched = '2021-02-15T00:00:00Z' where cmc_id = %s", (self.cid,))

    def tearDown(self):
        self.conn.execute("delete from cmc_regime_daily where day = '2026-10-20'")
        super().tearDown()

    def test_asset_card_snapshot(self):
        from worker.facts import cmc
        card = cmc.asset_card(self.conn, subject_id=self.sid)
        want = "\n".join([
            "CoinMarketCap card for [Coin A] (CNA), from coinmarketcap.com/currencies/coin-a (read by the core, not verified by you):",
            "Tags (self reported, not verified): DeFi, Layer 2.",
            "Links: website https://coin-a.example.com/; docs https://docs.coin-a.example.com/; "
            "GitHub https://github.com/coin-a-example/protocol; explorer https://explorer.example.com/token/0x1111.",
            "Contracts by chain: ethereum 0x1111111111111111111111111111111111111111; solana FakeMint1111111111111111111111111111111111.",
            "Dates: added to CoinMarketCap 2021-03-01; launched 2021-02-15 (self reported, not verified).",
            "Notice: [Coin A] migrated its contract.",
            "Supply and dominance (2026-10-20): 600M circulating of 1B (60%), 550M unlocked (CMC estimate), market cap $2.52M, "
            "FDV $4.2M, dominance 0.0001%, rank 88.",
            "Regime (2026-10-20): CoinMarketCap fear and greed 38 (Fear), BTC dominance 58.2%, ETH 12.4%.",
        ])
        self.assertEqual(card, want)
        self.assertLess(len(card) / 4, 300)  # about 300 tokens at most (4 characters a token)
        self.assertEqual(cmc.asset_card(self.conn, subject_id=str(uuid.uuid4())), "")

    def test_the_card_reaches_a_crypto_analyst_only(self):
        from worker import stages
        from worker.agents import load_registry
        reg = load_registry()
        payload = {"subject": {"kind": "coin", "name": "[Coin A]"}, "input": {"workflow": "deep_dive", "stage": "project"}}
        text = stages._task_text(reg["project"], payload, "/tmp/x", card=stages._asset_card(self.conn, reg["project"], payload, self.sid))
        self.assertIn("CoinMarketCap card for [Coin A]", text)
        stock = {"subject": {"kind": "stock", "name": "[Company A]"}, "input": {}}
        self.assertEqual(stages._asset_card(self.conn, reg["fundamentals"], stock, self.sid), "")

    def test_both_deep_dive_paths_get_the_card_and_the_typed_tools(self):
        """The bundle path (pipeline.run_bundle) and the workflow stages
        share one card, and a stage with no allowlist (research.yaml since
        22 Oct 2026) keeps the agent's typed data tools."""
        from worker import stages
        from worker.agents import load_registry
        from worker.facts import cmc
        reg = load_registry()
        self.assertEqual(stages.crypto_card(self.conn, "crypto", {"kind": "coin"}, self.sid), cmc.asset_card(self.conn, subject_id=self.sid))
        self.assertEqual(stages.crypto_card(self.conn, "equity", {"kind": "stock"}, self.sid), "")
        for role in ("project", "social", "narrative", "onchain", "contrarian"):
            tools = stages._allowed_tools(reg[role], {"input": {"tools": None}})
            self.assertEqual(tools, reg[role].tools)
            self.assertIn("asset_profile", tools)
        self.assertEqual(stages._allowed_tools(reg["synthesis"], {"input": {"tools": []}}), ())

    def test_asset_profile_tool_shape(self):
        import asyncio
        import tempfile
        from pathlib import Path
        from worker.data.tools import asset_profile
        from worker.tools import ToolContext
        ctx = ToolContext("00000000-0000-0000-0000-000000000000", Path(tempfile.mkdtemp()), self.conn, [])
        out = json.loads(asyncio.run(asset_profile(ctx, {"cmc_id": self.cid})))
        self.assertEqual(out["tool"], "asset_profile")
        self.assertEqual(out["subject"], "coinmarketcap.com/currencies/coin-a")
        facts = {f["fact"]: f for f in out["facts"]}
        for name in ("tags", "link_website", "link_source_code", "market_cap", "unlocked_circulating_supply", "cmc_fear_greed", "history_days"):
            self.assertIn(name, facts)
        self.assertEqual(facts["tags"]["note"], "self reported, not verified")
        self.assertEqual(facts["unlocked_circulating_supply"]["note"], "CMC estimate")
        self.assertIn("different index from alternative.me", facts["cmc_fear_greed"]["note"])
        self.assertEqual(out["rows"][0]["chain"], "ethereum")
        self.assertTrue(out["sources"])
        self.assertIn("coinmarketcap.com/currencies/coin-a", json.dumps(out["sources"]))
        self.assertLess(len(json.dumps(out)), 5000)
        # by symbol, and a coin with no match says so
        sym = self.conn.execute("select symbol from subjects where id = %s", (self.sid,)).fetchone()["symbol"]
        self.assertEqual(json.loads(asyncio.run(asset_profile(ctx, {"symbol": sym})))["subject"], out["subject"])
        from worker.data import DataUnavailable
        with self.assertRaises(DataUnavailable):
            asyncio.run(asset_profile(ctx, {"symbol": "NOPE" + self.tag}))

    def test_repo_activity_takes_the_source_code_repo(self):
        import asyncio
        import tempfile
        from pathlib import Path
        from worker.data import tools as T
        from worker.tools import ToolContext
        ctx = ToolContext("00000000-0000-0000-0000-000000000000", Path(tempfile.mkdtemp()), self.conn, [])
        seen = []

        async def fake_get(ctx_, url, **kw):
            seen.append(url)
            from worker.data import Got
            return Got(url, 200, {} if "/commits" not in url else [], "2026-10-21T00:00:00Z")

        with mock.patch.object(T, "get_json", side_effect=fake_get):
            out = json.loads(asyncio.run(T.repo_activity(ctx, {"cmc_id": self.cid})))
        self.assertEqual(out["subject"], "coin-a-example/protocol")
        self.assertTrue(seen[0].endswith("/repos/coin-a-example/protocol"))
