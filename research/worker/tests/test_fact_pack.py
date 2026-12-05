"""The pure parts of the fact pack, the monitor, the replay and the book
review, pinned with data exported from a real portfolio and with RSI
figures computed by pandas_ta."""
import json
import math
import unittest
from datetime import datetime, timezone
from pathlib import Path

from worker.facts import book, hash as fhash, series
from worker.facts.identity import judge
from worker.facts.rss import parse_feed

FIX = Path(__file__).parent / "testinputs"


def load(name):
    return json.loads((FIX / name).read_text())


def near(a, b, tol=1e-9):
    return abs(a - b) <= tol * max(1.0, abs(a), abs(b))


class ReplayTests(unittest.TestCase):
    def test_replay_matches_legacy_for_every_position(self):
        f = load("legacy/ledger_fixture.json")
        groups = {}
        for r in sorted(f["position_log"], key=lambda r: (r["timestamp"], r["id"])):
            groups.setdefault((r["portfolio_id"], r["ticker"]), []).append(r)
        self.assertEqual(len(groups), len(f["replay_expected"]))
        for want in f["replay_expected"]:
            got = book.replay_costs(groups[(want["portfolio_id"], want["ticker"])])
            for k in ("qty", "invested", "realized"):
                self.assertTrue(near(got[k], want[k]), f"{want['ticker']} {k}: {got[k]} != {want[k]}")

    def test_trim_books_realized_against_average_cost(self):
        rows = [{"qty_total": 10, "qty_delta": 10, "price_used": 2, "value_delta": 20},
                {"qty_total": 20, "qty_delta": 10, "price_used": 4, "value_delta": 40},
                {"qty_total": 15, "qty_delta": -5, "price_used": 5, "value_delta": -25}]
        self.assertEqual(book.replay_costs(rows), {"qty": 15, "invested": 45.0, "realized": 10.0})

    def test_asset_type_mapping(self):
        self.assertEqual([book.asset_type_of(k) for k in ("coin", "token", "stock", "fx", "cash", None)],
                         ["crypto", "crypto", "stock", "fx", "cash", "crypto"])


class HashTests(unittest.TestCase):
    def setUp(self):
        self.theses = load("legacy/thesis_fixture.json")["theses"]

    def test_fact_hash_reproduces_every_stored_legacy_hash(self):
        for tid, t in self.theses.items():
            self.assertEqual(fhash.fact_hash(t["fact_pack"]), t["fact_hash"], f"thesis {tid}")

    def test_fact_hash_ignores_time_stamps(self):
        p = dict(self.theses["18"]["fact_pack"])
        p["generated_at"] = "2030-01-01T00:00:00Z"
        p["build_seconds"] = 99
        self.assertEqual(fhash.fact_hash(p), self.theses["18"]["fact_hash"])

    def test_trigger_hash_is_stable_across_same_coin_rebuilds(self):
        # PUMP v2 and v3 were built twenty minutes apart on the same coin:
        # every fact_hash differs, the trigger hash must not.
        v2, v3 = self.theses["17"]["fact_pack"], self.theses["18"]["fact_pack"]
        self.assertNotEqual(self.theses["17"]["fact_hash"], self.theses["18"]["fact_hash"])
        self.assertEqual(fhash.trigger_hash(v2), fhash.trigger_hash(v3))
        self.assertEqual(fhash.trigger_diff(v2, v3), {})

    def test_trigger_hash_moves_when_the_coin_identity_or_supply_moves(self):
        # PUMP v1 described the wrong coin (CoinGecko id pump, rank 5168);
        # v2 was rebuilt on pump-fun. That is exactly a change worth research.
        v1 = load("legacy/pump_v1_pack.json")
        v2 = self.theses["17"]["fact_pack"]
        self.assertNotEqual(fhash.trigger_hash(v1), fhash.trigger_hash(v2))
        diff = fhash.trigger_diff(v1, v2)
        self.assertIn("coin", diff)
        self.assertIn("metrics.value.market_cap", diff)

    def test_trigger_hash_differs_between_subjects(self):
        hashes = {fhash.trigger_hash(t["fact_pack"]) for t in self.theses.values()}
        self.assertEqual(len(hashes), 3)  # IREN, POL, PUMP (v2 and v3 collapse)

    def test_tape_fields_do_not_move_the_trigger(self):
        p = json.loads(json.dumps(self.theses["12"]["fact_pack"]))
        base = fhash.trigger_hash(p)
        p["metrics"]["price.spot"]["value"] = 1.0
        p["metrics"]["tech.rsi_14"]["value"] = 99.0
        p["market"].setdefault("rsi_14", {})["value"] = 1.0
        self.assertEqual(fhash.trigger_hash(p), base)
        p["metrics"]["fund.gross_margin"]["value"] = 40.0
        self.assertNotEqual(fhash.trigger_hash(p), base)

    def test_coarsening(self):
        self.assertEqual(fhash.sig2(12345.0), 12000.0)
        self.assertEqual(fhash.bucket_pct(67.9), 65.0)
        self.assertEqual(fhash.bucket_pct(-0.1), -5.0)


class RsiTests(unittest.TestCase):
    def test_wilder_rsi_matches_pandas_ta(self):
        f = load("facts/rsi_pandas_ta.json")
        for c in f["cases"]:
            got = series.rsi(c["closes"], c["length"])
            self.assertIsNotNone(got)
            self.assertAlmostEqual(got, c["rsi"], places=6, msg=f"{c['ticker']} length {c['length']}")

    def test_too_few_closes(self):
        self.assertIsNone(series.rsi([1.0] * 15, 14))

    def test_parse_chart(self):
        payload = {"chart": {"result": [{"timestamp": [1, 2, 3], "indicators": {"quote": [{
            "close": [10.0, None, 12.0], "high": [11.0, None, 13.0], "low": [9.0, None, 11.5],
            "open": [10.0, None, 11.0], "volume": [100, None, 300]}]}}]}}
        fr = series.parse_chart(payload)
        self.assertEqual(len(fr), 2)
        self.assertEqual(fr["Close"].tolist(), [10.0, 12.0])
        self.assertEqual(fr["High"].max(), 13.0)
        self.assertEqual(fr["Close"].iloc[-1], 12.0)
        self.assertIn("Volume", fr)
        self.assertEqual(len(series.parse_chart({"chart": {"result": None}})), 0)


class MonitorTests(unittest.TestCase):
    """Replays the legacy breaches from their stored trip events: the same
    readings on the same days must trip, count and breach exactly as the
    legacy did, with the same how_met sentence."""

    def replay(self, thesis_key, pid):
        from worker.thesis import monitor

        fx = load("legacy/thesis_fixture.json")
        thesis = fx["theses"][thesis_key]
        pred = next(p for p in fx["predicates"][thesis_key] if p["predicate_id"] == pid)
        trips = [e for e in fx["events"][thesis_key] if e["predicate_id"] == pid and e["kind"] == "trip"]
        breach = next(e for e in fx["events"][thesis_key] if e["predicate_id"] == pid and e["kind"] == "breach")
        row = {"predicate_id": pid, "kind": pred["kind"], "claim": pred["claim"], "spec": pred["spec"],
               "severity": pred["severity"], "state": "holding", "trip_count": 0, "first_trip_at": None}
        history, trace = [], None
        for e in trips:
            value = e["detail"]["value"]

            def evaluator(name, ticker, params, ctx, value=value, src=e["detail"]["source"]):
                return {"value": value, "unit": pred["spec"].get("unit"), "source": src, "as_of": e["created_at"], "ok": True, "error": None}

            ctx = {"now": e["created_at"], "metric_evaluator": evaluator, "trip_history": list(history),
                   "thesis_created_at": thesis["created_at"]}
            trace = monitor.evaluate_predicate(row, thesis["ticker"], ctx)
            self.assertTrue(trace["counted"], f"trip at {e['created_at']} should count")
            self.assertEqual(trace["trip_count"], e["detail"]["trip_count"])
            history.append(trace["checked_at"])
            row.update({"state": "tripping", "trip_count": trace["trip_count"], "first_trip_at": trace.get("first_trip_at")})
        return trace, breach

    def test_iren_revenue_growth_breach(self):
        trace, breach = self.replay("12", "revenue_growth_collapse")
        self.assertTrue(trace["breached"])
        self.assertEqual(trace["state"], "breached")
        self.assertEqual(trace["how_met"], breach["detail"]["how_met"])

    def test_pol_fear_greed_breach(self):
        trace, breach = self.replay("16", "risk_appetite_returns")
        self.assertTrue(trace["breached"])
        self.assertEqual(trace["how_met"], breach["detail"]["how_met"])

    def test_absent_data_is_unevaluable_and_keeps_the_streak(self):
        from worker.thesis import monitor

        row = {"predicate_id": "x", "kind": "hard", "claim": "c", "severity": "fatal", "state": "tripping",
               "trip_count": 2, "first_trip_at": "2026-09-01T00:00:00Z",
               "spec": {"id": "x", "kind": "hard", "metric": "fund.gross_margin", "op": "lt", "threshold": 50,
                        "persistence": {"consecutive_checks": 3}, "severity": "fatal"}}
        ctx = {"now": "2026-09-03T21:30:00Z",
               "metric_evaluator": lambda *a: {"value": None, "ok": False, "error": "source down"}}
        trace = monitor.evaluate_predicate(row, "IREN", ctx)
        self.assertEqual(trace["state"], "unevaluable")
        self.assertFalse(trace["breached"])

    def test_once_per_utc_day(self):
        from worker.thesis import monitor

        spec = {"id": "x", "kind": "hard", "metric": "m", "op": "gt", "threshold": 1,
                "persistence": {"consecutive_checks": 3}, "severity": "watch"}
        row = {"predicate_id": "x", "kind": "hard", "claim": "c", "severity": "watch", "state": "tripping",
               "trip_count": 1, "first_trip_at": "2026-09-03T10:00:00Z", "last_checked_at": "2026-09-03T10:00:00Z", "spec": spec}
        ctx = {"now": "2026-09-03T21:30:00Z", "trip_history": ["2026-09-03T10:00:00Z"],
               "metric_evaluator": lambda *a: {"value": 5, "ok": True, "unit": None, "source": "s", "as_of": None}}
        trace = monitor.evaluate_predicate(row, "X", ctx)
        self.assertFalse(trace["counted"])
        self.assertEqual(trace["trip_count"], 1)

    def test_pack_evaluator_reads_the_stored_pack(self):
        from worker.thesis import monitor

        pack = load("legacy/thesis_fixture.json")["theses"]["12"]["fact_pack"]
        ev = monitor.pack_evaluator(pack)
        self.assertEqual(ev("fund.gross_margin", "IREN", {}, {})["value"], 68.397003)


class ReviewTests(unittest.TestCase):
    def test_weigh_book_on_the_legacy_holdings(self):
        from worker.thesis.review import weigh_book

        hs = load("legacy/holdings_fixture.json")["4"]["holdings"]
        w = weigh_book(hs)
        total = sum(h["value"] for h in hs)
        self.assertTrue(near(w["total_value"], total))
        self.assertEqual(w["top2"], ["SOL", "ASTER"])
        self.assertTrue(near(w["concentration_top2_pct"], (hs[0]["value"] + hs[1]["value"]) / total * 100))
        self.assertTrue(near(w["cash_value"], hs[2]["value"]))  # NGN is fx, counted as cash
        self.assertTrue(near(sum(v["weight_pct"] for v in w["weights"].values()), 100.0))
        self.assertTrue(near(w["weights"]["SOL"]["weight_in_class_pct"],
                             hs[0]["value"] / (hs[0]["value"] + hs[1]["value"] + hs[3]["value"]) * 100))

    def test_weigh_book_empty(self):
        from worker.thesis.review import weigh_book

        self.assertIsNone(weigh_book([])["concentration_top2_pct"])


class SmallPartsTests(unittest.TestCase):
    def test_identity_flags_the_pump_mismatch(self):
        pool = [{"id": "pump-fun", "name": "Pump.fun", "market_cap_rank": 70},
                {"id": "pump", "name": "Pump", "market_cap_rank": 5168}]
        out = judge("pump", pool)
        self.assertFalse(out["ok"])
        self.assertEqual(out["better"]["id"], "pump-fun")
        self.assertTrue(judge("pump-fun", pool)["ok"])

    def test_rss_parse(self):
        body = """<rss><channel><item><title>NVDA beats - Reuters</title><link>https://x/1</link>
        <pubDate>Tue, 06 Oct 2026 14:00:00 GMT</pubDate><source url="https://reuters.com">Reuters</source>
        <description>&lt;b&gt;Revenue&lt;/b&gt; up</description></item></channel></rss>"""
        entries = parse_feed(body)
        self.assertEqual(len(entries), 1)
        e = entries[0]
        self.assertEqual(e.title, "NVDA beats - Reuters")
        self.assertEqual(e.link, "https://x/1")
        self.assertEqual(e.source["title"], "Reuters")
        self.assertEqual(datetime(*e.published_parsed[:6], tzinfo=timezone.utc).day, 6)
        self.assertEqual(parse_feed("not xml"), [])

    def test_fake_caller_through_the_door(self):
        from worker.facts import llm
        from worker.thesis.llm import FakeCaller

        fc = FakeCaller({"extract": {"peers": [{"ticker": "AMD"}]}})
        tok = llm.bind(fc)
        try:
            self.assertEqual(llm.complete_json("extract", "s", "u")["peers"][0]["ticker"], "AMD")
        finally:
            llm.unbind(tok)
        with self.assertRaises(llm.NoCaller):
            llm.complete_json("extract", "s", "u")

    def test_registry_lists_and_gates(self):
        from worker.facts import registry

        self.assertIn("tech.rsi_14", registry.metrics_for_asset("crypto"))
        self.assertNotIn("fund.gross_margin", registry.metrics_for_asset("crypto"))
        self.assertTrue(registry._yf_fundamental(registry.METRIC_REGISTRY["fund.gross_margin"]))
        self.assertFalse(registry._yf_fundamental(registry.METRIC_REGISTRY["tech.rsi_14"]))
        self.assertFalse(registry._yf_fundamental(registry.METRIC_REGISTRY["price.spot"]))
        res = registry.evaluate_metric("fund.gross_margin", "NVDA", {}, {"ticker": "NVDA", "asset_type": "stock"})
        self.assertFalse(res["ok"])
        self.assertIn("MANDATE_RESEARCH_FACTS_YFINANCE", res["error"])
        self.assertFalse(registry.evaluate_metric("nope", "X", {}, {"ticker": "X"})["ok"])


if __name__ == "__main__":
    unittest.main()
