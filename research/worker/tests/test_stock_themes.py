"""Stock themes, worker side:
the stock arithmetic on the recorded uranium run (Yahoo daily closes of SPY,
URA and eight holdings, 14 Oct 2024 to 9 Oct 2026,
core/internal/themes/testdata/uranium_2025.json) agreeing with the core's,
the theme.* metrics against SPY, the theme_draft call for a stock theme, a
stock theme's thesis and its check, the deep dive's theme block for a
stock, and the equity Scout sending a theme's stock to sign-off. Every
model reply is canned; nothing reaches an AI service. Fictional tickers
where a test needs one that is not in the fixture. The database tests need
a throwaway Postgres (MANDATE_RESEARCH_TEST_DSN, never Mandate)."""
from __future__ import annotations

import copy
import json
import tempfile
import unittest
import uuid
from datetime import date, datetime, timezone
from pathlib import Path

from tests import scripted as replay

DSN = replay.safe_dsn()
FIXTURE = Path(__file__).resolve().parents[2] / "core" / "internal" / "themes" / "testdata" / "uranium_2025.json"
HOLDINGS = ("CCJ", "OKLO", "NXE", "UEC", "LEU", "SMR", "UUUU", "DNN")


def fixture() -> dict:
    return json.loads(FIXTURE.read_text())


def stock_series() -> dict:
    """{ 'us:TICKER': {day: (close, market cap or None, dollar volume)} }, as
    the core's scan stores them."""
    f = fixture()
    out = {}
    for tk, rows in f["series"].items():
        sh = (f["shares"].get(tk) or {}).get("shares")
        out["us:" + tk] = {date.fromisoformat(r[0]): (r[1], sh * r[1] if sh else None, r[1] * r[2]) for r in rows}
    return out


STOCK_DRAFT = {
    "name": "Nuclear power re–rating",
    "merge": ["etf:URA", "etf:NOTLISTED"],
    "claim": "Uranium miners and reactor builders are re-rating against SPY on new reactor demand.",
    "drivers": ["Data center power deals", "Uranium price", "Reactor licensing"],
    "search_terms": ["uranium stocks", "small modular reactor", "nuclear power deal"],
    "expressions": [
        {"ticker": "OKLO", "role": "leader", "why": "First and furthest against SPY"},
        {"ticker": "$CCJ", "role": "catch_up", "why": "Moves with OKLO, still behind"},
        {"ticker": "HLSX", "role": "leader", "why": "not a member"},
        {"ticker": "URA", "role": "shovel", "why": "an ETF"},
        {"ticker": "BWXT", "role": "shovel", "why": "Reactor components"},
        {"ticker": "brk.b", "role": "shovel", "why": "A share class ticker"},
        {"ticker": "not a ticker", "role": "shovel", "why": "malformed"},
    ],
    "invalidation": ["The basket gives back against SPY for a week", "Only OKLO is still moving",
                     "A reactor programme is cancelled"],
}

STOCK_MEMBERS = [{"coingecko_id": "us:OKLO", "role": "leader"}, {"coingecko_id": "us:CCJ", "role": "catch_up"},
                 {"coingecko_id": "us:UEC", "role": "member"}, {"coingecko_id": "us:NXE", "role": "member"}]


class StockMetricTests(unittest.TestCase):
    """The core's stock arithmetic, in Python, on the same data."""

    @classmethod
    def setUpClass(cls):
        cls.s = stock_series()

    def test_stock_metrics_match_the_core(self):
        # TestStockNumbersPinnedForTheWorker in core/internal/themes/stock_backtest_test.go
        from worker.themes import metrics as m
        at = date(2025, 5, 27)
        spy, ccj, oklo = self.s["us:SPY"], self.s["us:CCJ"], self.s["us:OKLO"]
        got = (m.rel_td(ccj, spy, 30, at), m.rel_td(ccj, spy, 7, at), m.vol_ratio_td(ccj, spy, at),
               m.corr_td(ccj, oklo, spy, at), m.rel_td(self.s["us:URA"], spy, 30, at))
        self.assertEqual(" ".join(f"{v:.4f}" for v in got), "28.0431 15.7326 1.5936 0.6000 25.6059")

    def test_weekend_lookback_and_no_bar(self):
        from worker.themes import metrics as m
        spy = self.s["us:SPY"]
        # as of a Saturday the numbers are Friday's; 26 May 2025 was a holiday
        self.assertEqual(m.rel_td(self.s["us:CCJ"], spy, 30, date(2025, 5, 24)), m.rel_td(self.s["us:CCJ"], spy, 30, date(2025, 5, 23)))
        self.assertEqual(m.at_or_before(spy, date(2025, 5, 26)), date(2025, 5, 23))
        self.assertIsNone(m.at_or_before(spy, date(2024, 10, 1)))

    def test_measure_picks_the_benchmark(self):
        from worker.themes import metrics as m
        self.assertEqual(m.measure_of({"market": "stocks"}).bench, "us:SPY")
        self.assertEqual(m.measure_of({"market": "crypto"}).bench, "bitcoin")
        self.assertEqual(m.measure_of(None).label, "BTC")
        mem = {k: self.s[k] for k in ("us:CCJ", "us:OKLO", "us:UEC", "us:NXE")}
        ms = m.Measure("stocks")
        at = date(2025, 5, 27)
        rels = sorted(m.rel_td(v, self.s["us:SPY"], 30, at) for v in mem.values())
        self.assertAlmostEqual(ms.basket(mem, self.s["us:SPY"], 30, at), (rels[1] + rels[2]) / 2)
        self.assertEqual(ms.breadth(mem, self.s["us:SPY"], at), 100.0 * sum(1 for r in rels if r > 5) / 4)

    def test_registry_by_market(self):
        from worker.facts import pack
        stocks = pack.metrics_for_asset("theme", "stocks")
        crypto = pack.metrics_for_asset("theme", "crypto")
        self.assertIn("theme.basket_rel_spy_30d", stocks)
        self.assertIn("theme.etf_rel_spy_30d", stocks)
        self.assertNotIn("theme.basket_rel_btc_30d", stocks)
        self.assertNotIn("theme.tvl_change_30d", stocks)
        self.assertNotIn("theme.basket_rel_spy_30d", crypto)
        self.assertEqual(len(pack.metrics_for_asset("theme")), len(set(stocks) | set(crypto)))
        prompt = pack.registry_for_prompt("theme", "stocks")
        self.assertIn("theme.leader_rel_spy_30d", prompt)
        self.assertNotIn("  theme.basket_rel_btc_30d", prompt)


class StockDraftTests(unittest.TestCase):
    def test_a_stock_draft_is_cleaned(self):
        from worker.themes.draft import validate
        out, offences = validate(STOCK_DRAFT, STOCK_MEMBERS, {"etf:URA"}, "stocks")
        self.assertEqual(offences, [])
        self.assertNotIn("–", out["name"])
        self.assertEqual(out["merge"], ["etf:URA"])
        roles = [(e["coingecko_id"], e["role"]) for e in out["expressions"]]
        self.assertIn(("us:OKLO", "leader"), roles)
        self.assertIn(("us:CCJ", "catch_up"), roles, "a $ in front of a ticker is dropped")
        self.assertNotIn(("us:HLSX", "leader"), roles, "a leader must be a member")
        self.assertIn(("us:BWXT", "shovel"), roles)
        self.assertIn(("us:BRK-B", "shovel"), roles, "a share class keeps EDGAR's hyphen")
        self.assertFalse(any(c == "us:URA" for c, _ in roles), "an ETF is never a member")
        self.assertTrue(any("an ETF" in n for n in out["notes"]))

    def test_stock_prompt_is_against_spy_and_by_ticker(self):
        from worker.themes.draft import build_prompt, SYSTEM_STOCKS
        theme = {"name": "Uranium and nuclear (URA)", "source": "category", "market": "stocks", "category_ids": ["etf:URA"],
                 "evidence": {"etf": "URA", "etf_name": "Uranium and nuclear", "rel_spy_30d": 25.6}}
        p = build_prompt(theme, [{"coingecko_id": "us:OKLO", "ticker": "OKLO", "name": "Oklo Inc", "role": "leader", "rel_30d": 61.2}],
                         [], [{"title": "Fictional headline about reactors", "published": "2025-05-20"}], [])
        self.assertIn("All returns are against SPY", p)
        self.assertIn("OKLO Oklo Inc leader 61.2", p)
        self.assertIn("the sector or thematic ETF URA", p)
        self.assertIn("no buy or sell wording", p)
        self.assertNotIn("BTC", p)
        self.assertNotIn("coingecko", p.lower())
        self.assertIn("never advice", SYSTEM_STOCKS)
        for dash in ("—", "–"):
            self.assertNotIn(dash, p)


class StockThesisPromptTests(unittest.TestCase):
    def pack(self) -> dict:
        return {"asset_type": "theme", "ticker": "URANIUM", "theme_market": "stocks",
                "market": {"theme_name": {"value": "Uranium and nuclear (URA)", "source": "t"},
                           "theme_market": {"value": "stocks", "source": "t"}},
                "metrics": {}}

    def test_compile_prompt_for_a_stock_theme(self):
        from worker.thesis import engine
        p = engine.build_theme_compile_prompt(self.pack(), {"brief": "a brief", "research_mode": "corpus_only"}, {}, 3)
        self.assertIn('US stock market theme "Uranium and nuclear (URA)"', p)
        self.assertIn("benchmark SPY", p)
        self.assertIn("theme.basket_rel_spy_30d", p)
        self.assertIn("theme.etf_rel_spy_30d", p)
        self.assertNotIn("  theme.basket_rel_btc_30d", p)
        self.assertIn("no buy or sell wording", p)
        for dash in ("—", "–"):
            self.assertNotIn(dash, p)

    def test_research_prompt_for_a_stock_theme(self):
        from worker.thesis import engine
        p = engine.build_theme_research_prompt(self.pack(), {"articles": [], "article_count": 0}, "", None, 3)
        self.assertIn("US stock market theme", p)
        self.assertIn("against SPY", p)
        self.assertNotIn("against BTC", p)
        self.assertEqual(engine._theme_queries(self.pack())[0], "Uranium and nuclear (URA) stocks")

    def test_a_crypto_metric_is_refused_on_a_stock_theme(self):
        from worker.thesis import engine
        body = " ".join(["word"] * 320)
        obj = {"headline": "Nuclear names re-rate against SPY.", "body": body, "entry_context": "OKLO leads.",
               "stance": "hold", "conviction": 3, "horizon_months": 3, "confidence": "medium",
               "predicates": [
                   {"id": "basket", "kind": "hard", "claim": "Basket holds", "metric": "theme.basket_rel_btc_30d",
                    "op": "lt", "threshold": -8, "persistence": {"consecutive_checks": 5}, "severity": "structural",
                    "breach_means": "The re-rating reversed."},
                   {"id": "basket_spy", "kind": "hard", "claim": "Basket holds", "metric": "theme.basket_rel_spy_30d",
                    "op": "lt", "threshold": -8, "persistence": {"consecutive_checks": 5}, "severity": "structural",
                    "breach_means": "The re-rating reversed."}]}
        out = engine.validate_thesis(obj, self.pack(), ctx={}, evaluate=False)
        text = "; ".join(out["offences"])
        self.assertIn("theme.basket_rel_btc_30d", text)
        self.assertNotIn("theme.basket_rel_spy_30d' does not apply", text)


def _stock_compile_answer(user: str) -> dict:
    if "Compile one thesis" not in user:
        return {"text": "THE CLAIM. Nuclear names re-rate against SPY. DRIVERS. Dated items. FALSIFIERS. The basket gives back."}
    assert "US stock market theme" in user and "benchmark SPY" in user, "the stock compile prompt"
    body = ("The claim is that uranium and reactor companies re-rate against SPY together. " * 30).strip()
    return {
        "headline": "Uranium and reactor companies re-rate against SPY while the basket and breadth hold.",
        "body": body, "entry_context": "OKLO leads; CCJ lags and needs a deep dive before anyone acts.",
        "stance": "hold", "conviction": 3, "horizon_months": 3, "confidence": "medium",
        "predicates": [
            {"id": "basket_gives_back", "kind": "hard", "claim": "The basket keeps pace with SPY",
             "metric": "theme.basket_rel_spy_30d", "params": {}, "op": "lt", "threshold": -25,
             "persistence": {"consecutive_checks": 5}, "severity": "structural",
             "breach_means": "The re-rating has reversed. It is not one weak day."},
            {"id": "etf_lags", "kind": "hard", "claim": "URA stays ahead of SPY",
             "metric": "theme.etf_rel_spy_30d", "params": {}, "op": "lt", "threshold": -25,
             "persistence": {"consecutive_checks": 5}, "severity": "structural",
             "breach_means": "The yardstick lags the market. The theme is fading."},
            {"id": "leader_breaks", "kind": "hard", "claim": "OKLO holds within 95 percent of its high",
             "metric": "theme.leader_drawdown_pct", "params": {"ticker": "OKLO"}, "op": "gt", "threshold": 95,
             "persistence": {"consecutive_checks": 3}, "severity": "watch",
             "breach_means": "The leader has broken. The theme lost its anchor."},
            {"id": "no_programme_cancelled", "kind": "soft", "claim": "No reactor programme is cancelled",
             "search_queries": ["reactor programme cancelled"], "judge_rubric": "A dated cancellation confirmed by 2 outlets.",
             "confirm_sources": 2, "severity": "fatal", "breach_means": "The demand is gone. The theme cannot hold."},
        ],
    }


@unittest.skipUnless(DSN, "MANDATE_RESEARCH_TEST_DSN not set")
class StockDatabaseTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.workspace = Path(tempfile.mkdtemp(prefix="stock-themes-worker-"))
        replay.prepare_process(cls.workspace)
        from worker.config import SETTINGS
        SETTINGS.workspace = cls.workspace
        cls.conn = replay.connect(DSN)
        replay.migrate(cls.conn)
        s = stock_series()
        with cls.conn.transaction():
            for key, rows in s.items():
                for d, (p, mc, v) in rows.items():
                    cls.conn.execute("""insert into theme_member_daily (coingecko_id, day, price_usd, market_cap, volume_usd)
                                        values (%s, %s, %s, %s, %s) on conflict do nothing""", (key, d, p, mc, v))

    def setUp(self):
        from worker.facts import book as _book
        self.saved = replay.save_state(self.conn)
        replay.seed_replay(self.conn)
        self.conn.execute("update jobs set status = 'cancelled' where status in ('queued', 'running')")
        self.conn.execute("delete from settings where key in ('themes_daily_ai_cap', 'themes_enabled', 'deep_dive_signoff')")
        self.tag = uuid.uuid4().hex[:8]
        self.btok = _book.bind(_book.Book(self.conn))

    def tearDown(self):
        from worker.facts import book as _book
        _book._CURRENT.reset(self.btok)
        self.conn.execute("update jobs set status = 'cancelled' where status in ('queued', 'running')")
        self.conn.execute("delete from settings where key in ('themes_daily_ai_cap', 'themes_enabled', 'deep_dive_signoff')")
        self.conn.execute("update runs set report = report - 'called' where prompt_version = 'theme-draft-v1'")
        replay.restore_state(self.conn, self.saved)

    def _theme(self, status: str = "candidate", name: str = "uranium") -> dict:
        slug = f"{name}-{self.tag}-{uuid.uuid4().hex[:4]}"
        sid = self.conn.execute("""insert into subjects (kind, identifier, name, status) values ('theme', %s, %s, 'theme')
                                   returning id::text""", (slug, name)).fetchone()["id"]
        tid = self.conn.execute(
            """insert into themes (subject_id, slug, name, source, category_ids, status, evidence, market, benchmark, adopted_at)
               values (%s, %s, %s, 'category', %s, %s, %s, 'stocks', 'SPY', '2025-05-01') returning id::text""",
            (sid, slug, name, ["etf:URA"], status, json.dumps({"etf": "URA", "etf_name": "Uranium and nuclear", "rel_spy_30d": 25.6}))).fetchone()["id"]
        for i, (tk, role) in enumerate([("OKLO", "leader"), ("CCJ", "catch_up"), ("UEC", "member"), ("NXE", "member")]):
            self.conn.execute("""insert into theme_members (theme_id, coingecko_id, symbol, role, rank, numbers)
                                 values (%s, %s, %s, %s, %s, %s)""",
                              (tid, "us:" + tk, tk, role, i + 1, json.dumps({"rel_spy_30d": 10.0 * (4 - i), "bench": "SPY", "mic": "XNYS"})))
        return {"id": tid, "subject_id": sid, "slug": slug}

    def test_stock_theme_metrics_from_the_tables(self):
        from worker.facts import pack
        from worker.themes import metrics as m
        t = self._theme("active")
        ctx = pack.build_ctx(None, t["subject_id"], "theme")
        s = stock_series()
        got = pack.evaluate_metric("theme.basket_rel_spy_30d", ctx["ticker"], {}, ctx)
        want = m.Measure("stocks").basket({k: s[k] for k in ("us:OKLO", "us:CCJ", "us:UEC", "us:NXE")}, s["us:SPY"], 30)
        self.assertTrue(got["ok"], got)
        self.assertAlmostEqual(got["value"], want)
        self.assertIn("against SPY", got["source"])
        btc = pack.evaluate_metric("theme.basket_rel_btc_30d", ctx["ticker"], {}, ctx)
        self.assertFalse(btc["ok"])
        self.assertIn("theme.basket_rel_spy_30d", btc["error"])
        etf = pack.evaluate_metric("theme.etf_rel_spy_30d", ctx["ticker"], {}, ctx)
        self.assertAlmostEqual(etf["value"], m.rel_td(s["us:URA"], s["us:SPY"], 30))
        lead = pack.evaluate_metric("theme.leader_rel_spy_30d", ctx["ticker"], {"ticker": "ccj"}, ctx)
        self.assertAlmostEqual(lead["value"], m.rel_td(s["us:CCJ"], s["us:SPY"], 30), msg="a bare ticker is taken")
        corr = pack.evaluate_metric("theme.corr_30d", ctx["ticker"], {}, ctx)
        self.assertAlmostEqual(corr["value"], m.corr_td(s["us:OKLO"], s["us:CCJ"], s["us:SPY"]), msg="leader and catch-up by default")
        tvl = pack.evaluate_metric("theme.tvl_change_30d", ctx["ticker"], {"category": "Dexs"}, ctx)
        self.assertFalse(tvl["ok"])
        fp = pack.build_fact_pack(None, t["subject_id"])
        self.assertEqual(fp["theme_market"], "stocks")
        self.assertIn("basket_rel_spy_30d", fp["market"])
        self.assertEqual(fp["market"]["benchmark"]["value"], "SPY")
        self.assertNotIn("theme.basket_rel_btc_30d", fp["metrics"])

    def test_stock_draft_proposes_with_ticker_shovels(self):
        from worker.thesis.llm import FakeCaller
        from worker.themes.draft import run_theme_draft
        t = self._theme()
        job = self.conn.execute("""insert into jobs (kind, subject, priority, subject_id, status, started_at)
                                   values ('theme_draft', %s, 1, %s, 'running', now()) returning *""",
                                (json.dumps({"theme_id": t["id"], "subject_id": t["subject_id"], "reason": "detected", "market": "stocks"}),
                                 t["subject_id"])).fetchone()
        caller = FakeCaller({"classify": STOCK_DRAFT})
        out = run_theme_draft(self.conn, job, caller=caller, headlines=lambda th, mem: [])
        self.assertTrue(out["ok"], out)
        self.assertEqual(len(caller.calls), 1)
        row = self.conn.execute("select status, name, market from themes where id = %s", (t["id"],)).fetchone()
        self.assertEqual((row["status"], row["market"]), ("proposed", "stocks"))
        shovels = self.conn.execute("select coingecko_id, symbol, numbers from theme_members where theme_id = %s and role = 'shovel' order by 1",
                                    (t["id"],)).fetchall()
        self.assertEqual([s["coingecko_id"] for s in shovels], ["us:BRK-B", "us:BWXT"])
        self.assertTrue(all(s["numbers"]["unverified"] for s in shovels))

    def test_stock_theme_thesis_and_its_check(self):
        from worker.facts import llm as _llm
        from worker.thesis import engine, monitor
        from worker.thesis.llm import FakeCaller
        t = self._theme("active")
        tok = _llm.bind(FakeCaller({"compile": _stock_compile_answer}))
        orig = engine._theme_corpus
        engine._theme_corpus = lambda pack: {"articles": [], "article_count": 0, "sentiment": {"available": False}}
        try:
            out = engine.build_thesis_blocking(None, t["subject_id"], 12, force=True, use_grounding=False, persist=True)
        finally:
            engine._theme_corpus = orig
            _llm.unbind(tok)
        self.assertTrue(out["ok"], out.get("offences") or out.get("error"))
        th = out["thesis"]
        preds = self.conn.execute("select predicate_id, kind, spec from thesis_predicate where thesis_id = %s", (th["id"],)).fetchall()
        metrics = {p["spec"].get("metric") for p in preds if p["kind"] == "hard"}
        self.assertEqual(metrics, {"theme.basket_rel_spy_30d", "theme.etf_rel_spy_30d", "theme.leader_drawdown_pct"})
        res = monitor.check_thesis_now(th["id"], {"now": datetime(2026, 10, 13, 21, 30, tzinfo=timezone.utc)})
        by = {tr["predicate_id"]: tr for tr in res["traces"]}
        self.assertEqual(by["basket_gives_back"]["state"], "holding", by["basket_gives_back"])
        self.assertEqual(by["etf_lags"]["state"], "holding", by["etf_lags"])
        self.assertEqual(by["leader_breaks"]["state"], "holding", by["leader_breaks"])

    def test_research_block_for_a_theme_stock(self):
        from worker.themes.research import block
        t = self._theme("proposed")
        self.conn.execute("update themes set status = 'dismissed' where id <> %s and status in ('proposed', 'active', 'weakening')", (t["id"],))
        self.conn.execute("update themes set draft = %s where id = %s",
                          (json.dumps({"claim": "Nuclear names re-rate.", "invalidation": ["The basket gives back"]}), t["id"]))
        text = block(self.conn, {"kind": "stock", "identifier": "ccj"}, None)
        self.assertIn("this stock came to you as a company catching up", text)
        self.assertIn("measured against SPY", text)
        self.assertIn("not adopted yet", text)
        self.assertIn("Argue this stock", text)
        self.assertEqual(block(self.conn, {"kind": "stock", "identifier": "HLSX"}, None), "")

    def test_a_theme_stock_rated_one_waits_for_signoff_via_the_equity_scout(self):
        from worker import db, live, prices
        from worker.config import SETTINGS
        from worker.scout import run_scout, _spec
        self.assertEqual(_spec("stock").name, "scout_equity")
        self.assertEqual(_spec("coin").name, "scout")
        replies = json.loads((replay.FIXTURES / "replies.json").read_text())
        scout = copy.deepcopy(replies["scout"])
        content = json.loads(scout["choices"][0]["message"]["content"])
        content.update(priority=1, category="infra", labels=["Stock"], thesis="URA up on SPY; this holding lagged.")
        scout["choices"][0]["message"]["content"] = json.dumps(content)
        replies["scout_equity"] = scout
        tk = f"HL{self.tag[:3].upper()}"
        cid = self.conn.execute(
            """insert into candidates (chain, identifier, name, feed, feeds, kind, status, gate_passed, symbol)
               values ('xnys', %s, 'Harbor Lantern', 'theme', array['theme'], 'stock', 'gated', true, %s) returning id::text""",
            (tk, tk)).fetchone()["id"]
        self.conn.execute("insert into jobs (kind, subject, priority) values ('scout', %s, 1)",
                          (json.dumps({"candidate_id": cid, "kind": "stock", "identifier": tk, "name": "Harbor Lantern"}),))
        live.load(self.conn)
        prices.set_table(prices.embedded())
        orig = SETTINGS.__class__.has_key
        SETTINGS.__class__.has_key = lambda self, p: p == "deepseek"
        try:
            with replay.recorded(replies) as rec:
                run_scout(self.conn, db.claim_job(self.conn, "test"))
        finally:
            SETTINGS.__class__.has_key = orig
        self.assertEqual(rec.calls, ["scout_equity"])
        c = self.conn.execute("select status, priority, labels from candidates where id = %s", (cid,)).fetchone()
        self.assertEqual((c["status"], c["priority"]), ("awaiting_signoff", 1))
        self.assertIn("Stock", c["labels"])


if __name__ == "__main__":
    unittest.main()
