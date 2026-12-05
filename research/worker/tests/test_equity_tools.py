"""The stock researchers' typed tools (worker/worker/data/equity.py) on
recorded responses for a fictional company, Harbor Lantern Systems (HLSX),
written by tests/record_equity_fixtures.py in the shapes SEC EDGAR, FMP and
Yahoo answer. Nothing here reaches a data API or an AI service."""
from __future__ import annotations

import asyncio
import json
import os
import tempfile
import unittest
from pathlib import Path
from typing import Any
from unittest import mock

FIX = Path(__file__).resolve().parent / "testinputs" / "equity"
UA = "MandateTest test@example.com"


class Transport:
    """Serves the recorded bodies by key-free URL; full text search by its
    path (its dates move with the day). Records every call and the headers
    sent to sec.gov."""

    def __init__(self) -> None:
        self.by = {}
        for f in FIX.glob("*.json"):
            e = json.loads(f.read_text())
            self.by[e["url"]] = (e["status"], e["text"])
        from tests.record_equity_fixtures import efts
        self.efts = json.dumps(efts())
        self.calls: list[str] = []
        self.sec_agents: set[str] = set()
        self.misses: list[str] = []

    async def __call__(self, method: str, url: str, headers: dict[str, str], body: bytes | None):
        from worker.policy import safe_url
        u = safe_url(url)
        self.calls.append(u)
        if "sec.gov" in u:
            self.sec_agents.add(headers.get("User-Agent", ""))
        if u.startswith("https://efts.sec.gov/LATEST/search-index?"):
            return 200, {"content-type": "application/json"}, self.efts.encode()
        hit = self.by.get(u)
        if hit is None:
            self.misses.append(u)
            return 404, {}, b"not recorded"
        return hit[0], {"content-type": "application/json"}, hit[1].encode()


class EquityToolTests(unittest.TestCase):
    def setUp(self):
        from worker import data
        self.tmp = Path(tempfile.mkdtemp(prefix="equity-tools-"))
        self.transport = Transport()
        self.patches = [mock.patch.object(data, "TRANSPORT", self.transport), mock.patch.object(data, "RATE_SCALE", 0),
                        mock.patch.dict(os.environ, {"MANDATE_RESEARCH_DATA_CACHE": str(self.tmp / "cache"), "SEC_USER_AGENT": UA,
                                                     "FMP_API_KEY": "fixture-key"})]
        for name in ("SEC_USER_AGENT_FILE", "FMP_API_KEY_FILE", "DATABASE_URL"):
            os.environ.pop(name, None)
        for p in self.patches:
            p.start()

    def tearDown(self):
        for p in reversed(self.patches):
            p.stop()

    def ctx(self):
        from worker.tools import ToolContext
        run = self.tmp / "run"
        run.mkdir(exist_ok=True)
        return ToolContext("run-test", run, None, [], snapshots={})

    def call(self, name: str, args: dict[str, Any]) -> dict[str, Any] | str:
        from worker.tools import dispatch
        out, ok = asyncio.run(dispatch(self.ctx(), name, args))
        self.assertTrue(ok, out)
        try:
            return json.loads(out)
        except ValueError:
            return out

    @staticmethod
    def facts(res: dict[str, Any]) -> dict[str, Any]:
        return {f["fact"]: f["value"] for f in res.get("facts", [])}

    def test_profile_from_edgar_and_fmp_with_the_declared_agent(self):
        res = self.call("company_profile", {"ticker": "hlsx"})
        f = self.facts(res)
        self.assertEqual(str(f["cik"]), "1990001")
        self.assertEqual(str(f["sic"]), "3572")
        self.assertEqual(f["sector"], "Technology")
        self.assertEqual(f["fiscal_year_end"], "06-30")
        self.assertIn("Lantern Storage Corp", f["former_names"])
        self.assertEqual(self.transport.sec_agents, {UA})
        # no key in anything shown or stored
        self.assertNotIn("fixture-key", json.dumps(res))
        self.assertFalse([c for c in self.transport.calls if "apikey" in c])

    def test_no_user_agent_no_sec_call(self):
        os.environ["SEC_USER_AGENT"] = ""
        from worker.tools import dispatch
        out, ok = asyncio.run(dispatch(self.ctx(), "sec_filings", {"ticker": "HLSX"}))
        self.assertIn("User-Agent", out)
        self.assertFalse([c for c in self.transport.calls if "sec.gov" in c])

    def test_unknown_ticker_says_so(self):
        from worker.tools import dispatch
        out, _ = asyncio.run(dispatch(self.ctx(), "company_financials", {"ticker": "ZZZZ"}))
        self.assertIn("lists no company with ticker ZZZZ", out)

    def test_fmp_profile_stops_at_the_shared_daily_ceiling(self):
        from worker import quota
        for _ in range(quota.FMP_CEILING):
            quota.take(quota.FMP, quota.FMP_CEILING)
        res = self.call("company_profile", {"ticker": "HLSX"})
        self.assertNotIn("sector", self.facts(res))
        self.assertTrue(any("allowance is used" in n for n in res["notes"]), res["notes"])
        self.assertFalse([c for c in self.transport.calls if "financialmodelingprep" in c])
        self.assertLess(quota.FMP_PRICE_CEILING, quota.FMP_CEILING)
        self.assertLess(quota.FMP_CEILING, quota.FMP_DAILY_LIMIT)

    def test_fmp_profile_counted_once_then_cached(self):
        from worker import quota
        self.call("company_profile", {"ticker": "HLSX"})
        self.call("company_profile", {"ticker": "HLSX"})
        fmp = [c for c in self.transport.calls if "financialmodelingprep" in c]
        self.assertEqual(len(fmp), 1)
        ok, n = quota.take(quota.FMP, quota.FMP_CEILING)
        self.assertTrue(ok)
        self.assertEqual(n, 2)   # one profile call, then this one

    def test_filings_with_items_in_words_and_risk_flags(self):
        res = self.call("sec_filings", {"ticker": "HLSX", "forms": ["10-K", "10-Q", "8-K"], "days": 3650})
        forms = [r["form"] for r in res["rows"]]
        self.assertEqual(forms[:3], ["8-K", "10-K", "8-K"])
        self.assertIn("2.02 results of operations", res["rows"][0]["items"])
        self.assertTrue(res["rows"][1]["url"].endswith("/Archives/edgar/data/1990001/000199000126000030/hlsx-20260630.htm"))

    def test_section_reads_the_item_not_the_table_of_contents(self):
        url = "https://www.sec.gov/Archives/edgar/data/1990001/000199000126000030/hlsx-20260630.htm"
        out = self.call("sec_filing_section", {"url": url, "item": "1A"})
        self.assertIsInstance(out, str)
        self.assertIn("contract manufacturer", out)
        self.assertNotIn("TABLE OF CONTENTS", out)
        self.assertNotIn("xbrl context noise", out)
        self.assertIn("page 1 of", out)
        mdna = self.call("sec_filing_section", {"url": url, "item": "7"})
        self.assertIn("gross margin rose to 58 percent", mdna)
        self.assertNotIn("Interest rate exposure", mdna)   # 7A is its own item
        # read once: the second section came from the extracted text, not the network
        self.assertEqual(len([c for c in self.transport.calls if c.endswith("hlsx-20260630.htm")]), 1)
        from worker.tools import dispatch
        bad, _ = asyncio.run(dispatch(self.ctx(), "sec_filing_section", {"url": "https://example.org/10k.htm"}))
        self.assertIn("www.sec.gov/Archives", bad)

    def test_financials_from_xbrl(self):
        res = self.call("company_financials", {"ticker": "HLSX"})
        f = self.facts(res)
        self.assertEqual(f["revenue_ttm"], 2_300_000_000)
        self.assertAlmostEqual(f["gross_profit_margin_ttm"], 58.0, places=3)
        self.assertEqual(f["shares_outstanding"], 215_000_000)
        self.assertAlmostEqual(f["revenue_cagr_3y"], ((2.30 / 1.55) ** (1 / 3) - 1) * 100, places=3)
        self.assertEqual(res["rows"][0]["fiscal_year_end"], "2026-06-30")
        self.assertAlmostEqual(res["rows"][0]["revenue_growth_pct"], (2.30 / 1.96 - 1) * 100, places=2)

    def test_valuation_computed_from_sec_and_the_price(self):
        res = self.call("valuation", {"ticker": "HLSX"})
        f = self.facts(res)
        price = f["price"]
        self.assertGreater(price, 0)
        self.assertAlmostEqual(f["market_cap"], round(price * 215_000_000), delta=2)
        self.assertAlmostEqual(f["net_cash"], 220_000_000, delta=1)
        self.assertAlmostEqual(f["price_to_sales"], f["market_cap"] / 2.3e9, places=3)
        self.assertIn("fiscal year ends", f["price_to_sales_vs_own_history"])

    def test_insider_activity_by_role_without_names(self):
        res = self.call("insider_activity", {"ticker": "HLSX", "days": 3650})
        f = self.facts(res)
        self.assertEqual(f["open_market_buys"], 475_000)
        self.assertEqual(f["open_market_sales"], 348_000)
        self.assertEqual(f["sales_under_10b5_1_plans"], 250_000)
        self.assertEqual(f["distinct_buying_roles"], 1)
        roles = {r["role"] for r in res["rows"]}
        self.assertIn("Chief Financial Officer", roles)
        self.assertNotIn("Example Person", json.dumps(res))

    def test_ownership_news_and_fulltext(self):
        own = self.facts(self.call("ownership_filings", {"ticker": "HLSX", "days": 3650}))
        self.assertEqual(own["ownership_filings"], 2)
        self.assertEqual(own["activist_13d_filings"], 1)
        news = self.call("company_news", {"ticker": "HLSX", "days": 3650})
        self.assertEqual(self.facts(news)["current_reports"], 2)
        self.assertIn("5.02 director or officer change", json.dumps(news))
        ft = self.call("sec_fulltext", {"query": "going concern", "ticker": "HLSX"})
        self.assertEqual(self.facts(ft)["matching_filings"], 1)
        self.assertTrue(ft["rows"][0]["url"].endswith("hlsx-20260630.htm"))

    def test_raw_fetch_of_sec_and_fmp_is_refused(self):
        from worker.policy import typed_tool_for
        for u in ("https://data.sec.gov/submissions/CIK0001990001.json", "https://www.sec.gov/Archives/edgar/data/1/2/x.htm",
                  "https://financialmodelingprep.com/stable/profile?symbol=HLSX", "https://query1.finance.yahoo.com/v8/finance/chart/HLSX"):
            self.assertIsNotNone(typed_tool_for(u), u)

    def test_sec_rate_stays_well_under_ten_a_second(self):
        from worker.data import HOST_INTERVAL
        for h in ("www.sec.gov", "data.sec.gov", "efts.sec.gov"):
            self.assertGreaterEqual(HOST_INTERVAL[h], 0.25, h)   # 4 a second at most per host

    def test_technicals_in_code(self):
        from worker.data import equity
        tech, why = asyncio.run(equity.price_technicals(self.ctx(), "HLSX"))
        self.assertIsNone(why)
        for k in ("sma_50", "sma_200", "high_52w", "vs_benchmark_12m_pct", "atr_14_pct", "dollar_volume_20d"):
            self.assertIn(k, tech)
        claims = equity.technical_claims("HLSX", tech)
        self.assertEqual({c["component"] for c in claims}, {"technicals", "liquidity"})
        self.assertTrue(all(c["source_url"].startswith("https://query1.finance.yahoo.com/") for c in claims))
        self.assertTrue(all(c["reliability"] == "secondary" for c in claims))


class FactPackFmpTests(unittest.TestCase):
    """The fact pack's FMP calls (facts/registry._fmp) count in the same
    shared day and stop at the same ceiling."""

    def test_fact_pack_fmp_refused_at_the_ceiling(self):
        tmp = tempfile.mkdtemp(prefix="fmp-cap-")
        with mock.patch.dict(os.environ, {"MANDATE_RESEARCH_DATA_CACHE": tmp, "FMP_API_KEY": "fixture-key"}):
            os.environ.pop("DATABASE_URL", None)
            from worker import quota
            from worker.facts import cache
            for _ in range(quota.FMP_CEILING):
                quota.take(quota.FMP, quota.FMP_CEILING)
            called = []
            with mock.patch.object(cache, "_http", lambda *a, **k: called.append(a) or ('[{"x": 1}]', None)), \
                    mock.patch.object(cache, "cache_read", lambda *a, **k: (None, None)), \
                    mock.patch.object(cache, "cache_read_stale", lambda *a, **k: (None, None)):
                payload, _, err = cache.cached_json("fmp_test", "HLSX", "https://financialmodelingprep.com/stable/x", 60,
                                                    before_fetch=cache.fmp_refusal)
            self.assertIsNone(payload)
            self.assertIn("allowance is used", err)
            self.assertEqual(called, [])


class QuotaTwinTests(unittest.TestCase):
    def test_the_worker_and_the_core_share_the_same_numbers(self):
        import re
        from worker import quota
        go = (Path(__file__).resolve().parents[2] / "core" / "internal" / "quota" / "quota.go").read_text()
        for name, val in (("FMPDailyLimit", quota.FMP_DAILY_LIMIT), ("FMPCeiling", quota.FMP_CEILING), ("FMPPriceCeiling", quota.FMP_PRICE_CEILING)):
            self.assertEqual(int(re.search(rf"{name}\s*=\s*(\d+)", go).group(1)), val, name)
        self.assertIn(f'"{quota.FMP}"', go)


class PureTests(unittest.TestCase):
    def test_ttm_adds_this_years_ytd_and_drops_last_years(self):
        from worker.data.equity import ttm
        rows = [{"start": "2025-01-01", "end": "2025-12-31", "val": 100, "form": "10-K", "filed": "2026-02-20"},
                {"start": "2026-01-01", "end": "2026-06-30", "val": 60, "form": "10-Q", "filed": "2026-08-01"},
                {"start": "2025-01-01", "end": "2025-06-30", "val": 45, "form": "10-Q", "filed": "2025-08-01"}]
        v, end, filed = ttm(rows)
        self.assertEqual((v, end, filed), (115.0, "2026-06-30", "2026-08-01"))

    def test_annual_keeps_the_latest_filed_restatement(self):
        from worker.data.equity import annual
        rows = [{"start": "2025-01-01", "end": "2025-12-31", "val": 100, "form": "10-K", "filed": "2026-02-20"},
                {"start": "2025-01-01", "end": "2025-12-31", "val": 96, "form": "10-K/A", "filed": "2026-05-01"}]
        self.assertEqual(annual(rows)[0]["val"], 96)

    def test_form4_codes(self):
        from tests.record_equity_fixtures import form4
        from worker.data.equity import form4_parse
        p = form4_parse(form4("director", "S", 100, 10, True))
        self.assertEqual(p["role"], "director")
        self.assertTrue(p["plan_10b5_1"])
        self.assertEqual(p["sales"][0]["value"], 1000)
        self.assertEqual(p["other_codes"], {"F": 1})

    def test_eight_k_item_section(self):
        from worker.data.equity import html_text, section
        text = html_text("<p>Item 2.02 Results of Operations and Financial Condition</p><p>" + "Revenue rose. " * 20 +
                         "</p><p>Item 9.01 Financial Statements and Exhibits</p><p>99.1 Press release</p>")
        s = section(text, "2.02")
        self.assertIn("Revenue rose", s)
        self.assertNotIn("Press release", s)


if __name__ == "__main__":
    unittest.main()
