"""The stock deep dive fixes of 13 Oct 2026 (a live deep dive on a stock
showed the fundamentals role with 36 actions and 0 claims, and no
technicals because Yahoo rate limited):

- a stock role's evidence_append, its final answer's compact context and
  its partial report read equity claims (the crypto claim shape refused
  every equity component, so the role's evidence was lost);
- Yahoo's chart is asked with a User-Agent it accepts, retried politely,
  left alone for a while after a 429, asked once for many roles, and FMP's
  end of day history stands in when it has no prices;
- a stock report is measured against SPY.

On the recorded responses of the fictional Harbor Lantern Systems (HLSX);
nothing here reaches a data API or an AI service."""
from __future__ import annotations

import asyncio
import json
import os
import re
import tempfile
import unittest
from pathlib import Path
from unittest import mock

from tests.test_equity_tools import UA, Transport as Recorded

FUND_CLAIM = {"claim_id": "fundamentals-1", "claim": "HLSX TTM revenue was 1.9B USD with a 41% gross margin.",
              "component": "fundamentals", "source_url": "https://data.sec.gov/api/xbrl/companyfacts/CIK0001990001.json",
              "retrieved_at": "2026-10-13T00:00:16Z", "as_of": "2026-06-30", "source_opened": True,
              "excerpt": "revenue_ttm 1900000000 USD", "supports": True, "reliability": "primary"}


class Transport(Recorded):
    """The recorded bodies; FMP history matched without its moving from=
    date; Yahoo answering yahoo_status when set; every Yahoo User-Agent
    kept; an optional delay so concurrent calls overlap."""

    def __init__(self, yahoo_status: int | None = None, delay: float = 0.0) -> None:
        super().__init__()
        self.yahoo_status = yahoo_status
        self.delay = delay
        self.yahoo_agents: list[str] = []

    async def __call__(self, method, url, headers, body):
        if "finance.yahoo.com" in url:
            self.yahoo_agents.append(headers.get("User-Agent", ""))
            if self.yahoo_status:
                from worker.policy import safe_url
                self.calls.append(safe_url(url))
                return self.yahoo_status, {}, b"Too Many Requests"
        if self.delay:
            await asyncio.sleep(self.delay)
        return await super().__call__(method, re.sub(r"&from=\d{4}-\d{2}-\d{2}", "", url), headers, body)


class Base(unittest.TestCase):
    def setUp(self):
        from worker import data
        self.tmp = Path(tempfile.mkdtemp(prefix="stock-dive-"))
        self.patches = [mock.patch.object(data, "RATE_SCALE", 0),
                        mock.patch.dict(os.environ, {"MANDATE_RESEARCH_DATA_CACHE": str(self.tmp / "cache"), "SEC_USER_AGENT": UA,
                                                     "FMP_API_KEY": "fixture-key"})]
        for name in ("SEC_USER_AGENT_FILE", "FMP_API_KEY_FILE", "DATABASE_URL", "MANDATE_RESEARCH_DATABASE_URL"):
            os.environ.pop(name, None)
        for p in self.patches:
            p.start()
        data._cooling.clear()

    def tearDown(self):
        from worker import data
        for p in reversed(self.patches):
            p.stop()
        data._cooling.clear()

    def use(self, transport: Transport) -> Transport:
        from worker import data
        p = mock.patch.object(data, "TRANSPORT", transport)
        p.start()
        self.addCleanup(p.stop)
        return transport

    def ctx(self, market: str = "crypto", name: str = "run"):
        from worker.tools import ToolContext
        run = self.tmp / name
        run.mkdir(exist_ok=True)
        return ToolContext("run-test", run, None, [], snapshots={}, market=market)


class EquityEvidenceTests(Base):
    def test_equity_role_records_a_fundamentals_claim_and_crypto_still_refuses_it(self):
        from worker.tools import dispatch
        eq = self.ctx("equity", "eq")
        out, ok = asyncio.run(dispatch(eq, "evidence_append", {"claim": FUND_CLAIM}))
        self.assertTrue(ok)
        self.assertEqual(out, "recorded fundamentals-1")
        self.assertIn("fundamentals-1", (eq.run_dir / "evidence.jsonl").read_text())
        cr = self.ctx("crypto", "cr")
        out, _ = asyncio.run(dispatch(cr, "evidence_append", {"claim": FUND_CLAIM}))
        self.assertIn("claim not recorded", out)
        self.assertIn("project_quality", out)   # the allowed components are named, so the model can correct itself
        self.assertFalse((cr.run_dir / "evidence.jsonl").exists())

    def test_a_crypto_component_is_refused_for_a_stock_role(self):
        from worker.tools import dispatch
        out, _ = asyncio.run(dispatch(self.ctx("equity"), "evidence_append", {"claim": {**FUND_CLAIM, "component": "team"}}))
        self.assertIn("'team' is not one of this role's components", out)
        self.assertIn("balance_sheet", out)

    def _write(self, ctx) -> None:
        from worker.tools import dispatch
        for i in (1, 2):
            asyncio.run(dispatch(ctx, "evidence_append", {"claim": {**FUND_CLAIM, "claim_id": f"fundamentals-{i}"}}))

    def test_the_compact_final_answer_carries_the_equity_evidence(self):
        """Whatever ended the research (turn cap, fetch cap, budget reserve),
        the final answer is written from this context: it must hold the
        claims the role recorded."""
        from worker.loops.finalize import compact_messages, evidence_count
        ctx = self.ctx("equity")
        self._write(ctx)
        for reason in ("answer cut off for length", "turn cap of 14 reached", "fetch cap of 15 reached", "budget of 0.06 USD reached"):
            msgs = compact_messages("system", "task", "{}", ctx.run_dir, reason=reason, market="equity")
            self.assertIn("(2 of 2 claims)", msgs[-1]["content"])
            self.assertIn("fundamentals-2", msgs[-1]["content"])
        self.assertEqual(evidence_count(ctx.run_dir, "equity"), 2)
        self.assertEqual(evidence_count(ctx.run_dir), 0)   # read as crypto claims they would all be lost

    def test_partial_report_for_a_stock_researcher(self):
        from worker.loops.finalize import partial_report
        from worker.schemas import EquityRoleReport
        ctx = self.ctx("equity")
        self._write(ctx)
        rep = partial_report("EquityRoleReport", "fundamentals", ctx.run_dir, "budget of 0.06 USD reached")
        self.assertIsNotNone(rep)
        EquityRoleReport.model_validate(rep)
        self.assertEqual(rep["role"], "fundamentals")
        self.assertEqual([c["claim_id"] for c in rep["claims"]], ["fundamentals-1", "fundamentals-2"])
        self.assertTrue(rep["partial"])

    def test_no_data_report_and_exit_cover_stock_researchers(self):
        from worker.loops.finalize import is_researcher, no_data_report
        from worker.schemas import EquityRoleReport
        self.assertTrue(is_researcher("EquityRoleReport", "fundamentals"))
        self.assertTrue(is_researcher("RoleReport", "onchain"))
        self.assertFalse(is_researcher("EquityContrarianReport", "contrarian_equity"))
        EquityRoleReport.model_validate(no_data_report("news", 4, ["company_news(ticker=HLSX): ok"], "equity"))

    def test_every_tool_a_stock_role_names_is_registered(self):
        from worker.agents import load_registry
        from worker.tools import REGISTRY, _with_data_tools
        _with_data_tools()
        reg = load_registry(overrides=False)
        for name in ("business", "fundamentals", "ownership", "news", "contrarian_equity"):
            missing = [t for t in reg[name].tools if t not in REGISTRY]
            self.assertEqual(missing, [], name)
            self.assertEqual(reg[name].market, "equity")

    def test_pipeline_hands_the_role_market_to_its_tools(self):
        src = (Path(__file__).resolve().parents[1] / "worker" / "pipeline.py").read_text()
        body = src[src.index("async def _run_role"):src.index("def role_budget")]
        self.assertEqual(body.count("market=spec.market"), 2)


class PriceHistoryTests(Base):
    def test_yahoo_is_asked_without_python_in_the_user_agent(self):
        from worker.data import equity
        t = self.use(Transport())
        tech, why = asyncio.run(equity.price_technicals(self.ctx(), "HLSX"))
        self.assertIsNone(why)
        self.assertTrue(t.yahoo_agents)
        self.assertTrue(all("python" not in a.lower() for a in t.yahoo_agents), t.yahoo_agents)
        self.assertEqual(tech["source"], equity.YAHOO_SOURCE)

    def test_a_yahoo_429_is_retried_twice_then_fmp_history_stands_in(self):
        from worker import data
        from worker.data import equity
        t = self.use(Transport(yahoo_status=429))
        tech, why = asyncio.run(equity.price_technicals(self.ctx(), "HLSX"))
        self.assertIsNone(why)
        yahoo = [c for c in t.calls if "yahoo" in c]
        self.assertEqual(len(yahoo), 3, yahoo)          # one call and two polite retries, then the cooldown: SPY never asked
        self.assertTrue(all("HLSX" in c for c in yahoo))
        self.assertTrue(data.cooling_until("query1.finance.yahoo.com"))
        self.assertEqual(tech["source"], equity.FMP_HISTORY_SOURCE)
        for k in ("sma_50", "sma_200", "vs_benchmark_12m_pct", "atr_14_pct", "dollar_volume_20d"):
            self.assertIn(k, tech)
        claims = equity.technical_claims("HLSX", tech)
        self.assertTrue(claims)
        self.assertTrue(all(c["source_url"].startswith("https://financialmodelingprep.com/stable/historical-price-eod/full") for c in claims))
        self.assertTrue(all("FMP" in c["excerpt"] for c in claims))
        self.assertNotIn("fixture-key", json.dumps(claims))

    def test_the_cooldown_keeps_later_roles_off_yahoo(self):
        from worker.data import equity
        t = self.use(Transport(yahoo_status=429))
        asyncio.run(equity.price_technicals(self.ctx(name="a"), "HLSX"))
        before = len([c for c in t.calls if "yahoo" in c])
        res = asyncio.run(equity.valuation(self.ctx(name="b"), {"ticker": "HLSX"}))
        self.assertEqual(len([c for c in t.calls if "yahoo" in c]), before)
        price = next(f for f in json.loads(res)["facts"] if f["fact"] == "price")
        self.assertIn("FMP", json.dumps(price))

    def test_concurrent_identical_calls_make_one_request(self):
        from worker.data import equity
        t = self.use(Transport(delay=0.05))

        async def five():
            return await asyncio.gather(*[equity.yahoo_chart(self.ctx(name=f"r{i}"), "SPY", "1y", "1d") for i in range(5)])
        got = asyncio.run(five())
        self.assertEqual(len(got), 5)
        self.assertEqual(len([c for c in t.calls if "chart/SPY" in c]), 1)

    def test_no_prices_anywhere_says_so_plainly(self):
        from worker import quota
        from worker.data import equity
        self.use(Transport(yahoo_status=429))
        for _ in range(quota.FMP_CEILING):
            quota.take(quota.FMP, quota.FMP_CEILING)
        tech, why = asyncio.run(equity.price_technicals(self.ctx(), "HLSX"))
        self.assertEqual(tech, {})
        self.assertTrue(why.startswith("No price history for now: Yahoo is rate limiting"), why)
        self.assertIn("Yahoo is rate limiting, and FMP had none either", why)
        self.assertIn("allowance is used", why)


class BenchmarkTests(unittest.TestCase):
    def test_a_stock_report_is_measured_against_spy_and_crypto_against_btc(self):
        from worker.schema import EquityReport, Report
        base = {"subject": "Harbor Lantern Systems", "summary": "s", "thesis": "t", "counter_thesis": "c",
                "valuation": {"value_measured_in": "revenue", "fair_value_basis": "b", "market_implied": "m", "gap": "none",
                              "mechanism": "none", "margin_of_safety": "m"},
                "direction": "neutral", "horizon_days": 180, "confidence": 0.2, "claims": []}
        self.assertEqual(EquityReport.model_validate(base).benchmark, "SPY")
        self.assertEqual(Report.model_validate(base).benchmark, "BTC")

    def test_the_equity_synthesis_names_spy(self):
        from worker.agents import load_registry
        spec = load_registry(overrides=False)["synthesis_equity"]
        self.assertEqual(spec.market, "equity")
        self.assertIn("`benchmark` is SPY", spec.system_prompt)
        self.assertNotIn("BTC", spec.system_prompt)


if __name__ == "__main__":
    unittest.main()
