"""What a condition compared, and faulty conditions (operator, 18 Oct 2026:
"for when thesis breaks, we don't see the data compared, for instance pump
thesis just broke, but I don't know by what figures it does").

- The worker says a reading exactly as the core does: the shared cases in
  core/internal/figures/testdata/readings.json.
- The fault check flags exactly what the core's does, and nothing on the
  sound conditions: core/internal/figures/testdata/faults.json.
- The loose check flags exactly what the core's does:
  core/internal/figures/testdata/loose.json.
- The core's table of metric labels is the registry's.
- The build refuses a condition already broken today, and a claim the
  metric does not measure; the sound ones pass.
- The nightly pass reads a faulty locked condition for its figures, keeps
  it faulty, never breaks the trade on it, and says "faulty condition, not
  counted" on its tape line.

Placeholder assets and figures only; no model is called. The database test
skips without MANDATE_RESEARCH_TEST_DSN (never Mandate database)."""
from __future__ import annotations

import json
import os
import unittest
import uuid
from datetime import datetime, timedelta, timezone
from pathlib import Path

from tests import scripted as replay

DSN = replay.safe_dsn()
ROOT = Path(__file__).resolve().parents[2]
FIG = ROOT / "core" / "internal" / "figures"
DAY1 = datetime(2026, 10, 15, 21, 30, tzinfo=timezone.utc)
DAY2 = DAY1 + timedelta(days=1)


def _shared(name: str) -> list[dict]:
    path = FIG / "testdata" / name
    if not path.exists():
        raise unittest.SkipTest(f"{path} is not in this checkout")
    return json.loads(path.read_text())["cases"]


class SharedWithTheCore(unittest.TestCase):
    def test_the_core_reads_the_registry_labels(self):
        from worker.facts import labels
        path = FIG / "metric_labels.json"
        if not path.exists():
            self.skipTest("the core is not in this checkout")
        self.assertEqual(json.loads(path.read_text()), labels.table(),
                         "regenerate: python -m worker.facts.labels > ../core/internal/figures/metric_labels.json")

    def test_every_metric_has_a_plain_label(self):
        from worker.facts import labels
        from worker.facts.registry import METRIC_REGISTRY
        self.assertEqual(set(labels.METRIC_LABELS), set(METRIC_REGISTRY))
        for name, label in labels.METRIC_LABELS.items():
            self.assertTrue(label and label != name and label == label.strip(), name)

    def test_readings_say_what_the_core_says(self):
        from worker.thesis import figures
        for c in _shared("readings.json"):
            i = c["in"]
            r = figures.reading(i["id"], i["kind"], i["spec"], state=i["state"], last_value=i["last_value"],
                                last_checked_at=i["last_checked_at"], last_reason=i.get("last_reason") or "",
                                trip_count=i["trip_count"], needed=i["needed"])
            self.assertEqual(r["words"], c["want"], c["name"])

    def test_faults_flag_what_the_core_flags(self):
        from worker.thesis import figures
        cases = _shared("faults.json")
        good = 0
        for c in cases:
            self.assertEqual(figures.faults("hard", c["claim"], c["spec"], "when locked"), c["want"], c["name"])
            good += not c["want"]
        self.assertGreaterEqual(good, 20, "keep the no false positive set broad")

    def test_loose_flags_what_the_core_flags(self):
        from worker.thesis import figures
        sound = 0
        for c in _shared("loose.json"):
            h = c.get("history")
            hist = [h["mean"] + h["sd"] if i % 2 == 0 else h["mean"] - h["sd"] for i in range(h["n"])] if h else None
            self.assertEqual(figures.loose_reason(c["spec"], hist), c["want"], c["name"])
            sound += not c["want"]
        self.assertGreaterEqual(sound, 8, "keep the no false positive set broad")


class Figures(unittest.TestCase):
    def test_the_reading_carries_numbers(self):
        from worker.thesis import figures
        r = figures.reading("revenue_floor", "hard", {"metric": "chain.tvl", "op": "lt", "threshold": 400000000, "unit": "usd",
                                                       "value_at_freeze": 349670375.09}, state="broken", last_value="347538328.2",
                            last_checked_at="2026-10-16T22:11:24Z", trip_count=2, needed=2)
        self.assertEqual((r["metric_label"], r["op_words"], r["threshold"], r["unit"], r["last_value"], r["value_at_lock"], r["streak"], r["needed"]),
                         ("total value locked", "breaks below", 400000000.0, "usd", 347538328.2, 349670375.09, 2, 2))
        self.assertAlmostEqual(r["gap_pct"], -13.115, places=2)

    def test_values_by_unit(self):
        from worker.thesis import figures
        for v, unit, want in [(347538328.19, "usd", "$347.5M"), (1.2e9, "usd", "$1.20B"), (23700, "usd", "$23,700"), (0.00441253, "usd", "$0.004413"),
                              (-7.08, "percent", "-7.1%"), (20, "percent", "20%"), (16.598, "ratio", "16.6x"), (0.97215, "multiple", "0.97x"),
                              (47.13, "index", "47.1"), (-0.2051, "score", "-0.21"), (12345, "count", "12,345"), (1, "boolean", "yes")]:
            self.assertEqual(figures.value(v, unit), want, (v, unit))


def _pack():
    from worker.facts import pack as facts
    metrics = {name: {"ok": True, "value": 1.0, "unit": "usd"} for name in facts.metrics_for_asset("crypto")}
    return {"ticker": "FICTC", "asset_type": "crypto", "metrics": metrics, "market": {}, "position": {}}


def _thesis(*preds):
    body = " ".join(["[Coin A] grows its fictional fees while its supply holds."] * 30)
    base = {"persistence": {"consecutive_checks": 3}, "breach_means": "the premise fails", "kind": "hard"}
    return {"headline": "[Coin A] holds its floor.", "body": body, "stance": "hold", "confidence": "medium", "conviction": 3,
            "horizon_months": 12, "entry_context": "", "predicates": [dict(base, **p) for p in preds]}


SOUND = [
    {"id": "price_floor", "claim": "Price stays above $0.15", "metric": "price.spot", "op": "lt", "threshold": 0.15, "severity": "fatal"},
    {"id": "fees_floor", "claim": "30-day protocol fees stay above $3M", "metric": "revenue.fees_30d", "op": "lt", "threshold": 3000000, "severity": "structural"},
    {"id": "rsi", "claim": "RSI does not stay below 30", "metric": "tech.rsi_14", "op": "lt", "threshold": 30, "severity": "watch"},
]


class TheBuildRefusesFaultyConditions(unittest.TestCase):
    def _validate(self, obj, readings):
        from unittest import mock
        from worker.thesis import engine

        def evaluate(name, ticker, params, ctx):
            v = readings.get(name)
            return {"metric": name, "value": v, "unit": "usd", "ok": v is not None, "error": None if v is not None else "no reading"}
        with mock.patch.object(engine.facts, "evaluate_metric", side_effect=evaluate):
            return engine.validate_thesis(obj, _pack(), ctx={"ticker": "FICTC", "asset_type": "crypto"}, evaluate=True)

    def test_sound_conditions_pass(self):
        out = self._validate(_thesis(*SOUND), {"price.spot": 0.18, "revenue.fees_30d": 17900000, "tech.rsi_14": 45})
        self.assertEqual([o for o in out["offences"] if "predicate" in o], [])

    def test_a_condition_already_broken_today_is_an_offence(self):
        bad = {"id": "mcap_floor", "claim": "Market cap to trailing year fees multiple stays above 100x", "metric": "value.mcap_to_fees",
               "op": "lt", "threshold": 100, "severity": "structural"}
        out = self._validate(_thesis(*SOUND, bad), {"price.spot": 0.18, "revenue.fees_30d": 17900000, "tech.rsi_14": 45, "value.mcap_to_fees": 16.6})
        hits = [o for o in out["offences"] if "mcap_floor" in o]
        self.assertEqual(len(hits), 1, out["offences"])
        self.assertIn("already breaks its own rule today: market cap to a year's fees (value.mcap_to_fees) reads 16.6x", hits[0])
        self.assertFalse(out["ok"])

    def test_a_claim_the_metric_does_not_measure_is_an_offence(self):
        revenue = {"id": "revenue_floor", "claim": "30-day protocol revenue annualized stays above $400M", "metric": "chain.tvl",
                   "op": "lt", "threshold": 400000000, "severity": "fatal"}
        oi = {"id": "oi_floor", "claim": "[Coin A] futures open interest stays above $1B", "metric": "flow.volume_vs_20d",
              "op": "lt", "threshold": 1, "severity": "watch"}
        out = self._validate(_thesis(*SOUND, revenue, oi), {"price.spot": 0.18, "revenue.fees_30d": 17900000, "tech.rsi_14": 45,
                                                             "chain.tvl": 900000000, "flow.volume_vs_20d": 1.4})
        off = " | ".join(out["offences"])
        self.assertIn("predicate revenue_floor: The claim says revenue; it measures total value locked.", off)
        self.assertIn("predicate oi_floor: The claim says open interest; it measures trading volume against its 20 day average.", off)

    def test_a_change_rule_at_its_own_rounded_baseline_is_no_breach(self):
        change = {"id": "rel_change", "claim": "[Coin A] 30-day price change stays positive", "metric": "price.pct_from_52w_low",
                  "op": "pct_change_lt", "threshold": 0, "baseline": 402.9314, "severity": "watch"}
        out = self._validate(_thesis(*SOUND, change), {"price.spot": 0.18, "revenue.fees_30d": 17900000, "tech.rsi_14": 45,
                                                        "price.pct_from_52w_low": 402.9313893536643})
        self.assertEqual([o for o in out["offences"] if "rel_change" in o], [])

    def test_no_false_offences_on_the_shared_sound_conditions(self):
        from worker.thesis import figures
        for c in _shared("faults.json"):
            if c["want"]:
                continue
            self.assertEqual(figures.claim_mismatch(c["claim"], c["spec"]), "", c["name"])


def _faulty_row(**state):
    spec = {"id": "revenue_floor", "metric": "chain.tvl", "op": "lt", "threshold": 400000000, "unit": "usd",
            "value_at_freeze": 349670375.09, "persistence": {"consecutive_checks": 3}, "severity": "fatal"}
    row = {"predicate_id": "revenue_floor", "kind": "hard", "severity": "fatal", "claim": "30-day protocol revenue annualized stays above $400M",
           "spec": spec, "state": "faulty", "trip_count": 0, "first_trip_at": None, "last_checked_at": None, "trip_at": [],
           "faulty_reason": "The claim says revenue; it measures total value locked. Already below its floor when locked"}
    row.update(state)
    return row


def _reading(value):
    def evaluate(name, ticker, params, ctx):
        return {"value": value, "unit": "usd", "source": "a fictional feed", "as_of": "2026-10-15", "ok": True}
    return evaluate


class TheMonitorReadsAFaultyCondition(unittest.TestCase):
    def test_its_tape_line_says_not_counted_with_the_figures(self):
        from worker.thesis import monitor
        row = _faulty_row()
        t = monitor.evaluate_lock_predicate(row, "FICTC", {"metric_evaluator": _reading(347538328.2), "now": DAY1})
        self.assertEqual(t["state"], "tripping")
        line = monitor.lock_line(row, t)
        self.assertEqual(line, "Revenue floor: faulty condition, not counted (The claim says revenue; it measures total value locked. "
                               "Already below its floor when locked); total value locked read $347.5M on 15 Oct, below the $400.0M floor "
                               "(1 check). At lock it read $349.7M.")


@unittest.skipUnless(DSN, "MANDATE_RESEARCH_TEST_DSN not set")
class FaultyInTheDatabase(unittest.TestCase):
    def setUp(self):
        from worker.facts import book as _book
        self.conn = replay.connect(DSN)
        replay.migrate(self.conn)
        tag = uuid.uuid4().hex[:8]
        self.ticker = f"FICT{tag}".upper()
        self.sid = self.conn.execute("""insert into subjects (kind, identifier, name, symbol, status) values ('coin', %s, '[Coin A]', %s, 'position')
                                        returning id::text""", (self.ticker.lower(), self.ticker)).fetchone()["id"]
        self.book = self.conn.execute("insert into portfolios (name) values (%s) returning id::text", (f"[Book {tag}]",)).fetchone()["id"]
        self.conn.execute("insert into portfolio_positions (portfolio_id, subject_id, qty, invested, status) values (%s, %s, 5, 50, 'open')",
                          (self.book, self.sid))
        self.thesis = self.conn.execute(
            """insert into thesis (subject_id, portfolio_id, version, status, stance, horizon_months, headline, body)
               values (%s, %s, 1, 'active', 'hold', 12, '[Coin A] claim', 'Body.') returning id::text""", (self.sid, self.book)).fetchone()["id"]
        self.lock = self.conn.execute("""insert into trade_theses (portfolio_id, subject_id, thesis_id, thesis_version, thesis_scope, stance, headline)
                                         values (%s, %s, %s, 1, 'book', 'hold', '[Coin A] claim') returning id::text""",
                                      (self.book, self.sid, self.thesis)).fetchone()["id"]
        r = _faulty_row()
        self.conn.execute("""insert into trade_thesis_predicates (lock_id, predicate_id, source_thesis_id, kind, claim, spec, severity, state,
                                 faulty_reason, faulty_at, fault_checked_at)
                             values (%s, %s, %s, 'hard', %s, %s, 'fatal', 'faulty', %s, now(), now())""",
                          (self.lock, r["predicate_id"], self.thesis, r["claim"], json.dumps(r["spec"]), r["faulty_reason"]))
        self.btok = _book.bind(_book.Book(self.conn))
        self.addCleanup(self._clean)

    def _clean(self):
        from worker.facts import book as _book
        _book._CURRENT.reset(self.btok)
        c = self.conn
        c.execute("delete from trade_theses where subject_id = %s", (self.sid,))
        c.execute("delete from thesis where subject_id = %s", (self.sid,))
        c.execute("delete from portfolio_positions where subject_id = %s", (self.sid,))
        c.execute("delete from portfolios where id = %s", (self.book,))
        c.execute("delete from subjects where id = %s", (self.sid,))
        c.close()

    def test_two_failed_checks_never_break_the_trade(self):
        from worker.thesis import monitor

        def ctx_for(day):
            return lambda _x: {"ticker": self.ticker, "asset_type": "crypto", "metric_evaluator": _reading(347538328.2), "now": day}

        monitor.run_lock_pass(self.sid, ctx_for(DAY1))
        out = monitor.run_lock_pass(self.sid, ctx_for(DAY2))
        p = self.conn.execute("""select state, trip_count, broken_at, last_value, last_reason, faulty_reason from trade_thesis_predicates
                                 where lock_id = %s""", (self.lock,)).fetchone()
        self.assertEqual((p["state"], p["trip_count"], p["broken_at"]), ("faulty", 2, None))
        self.assertEqual(float(p["last_value"]), 347538328.2)
        self.assertIn("faulty condition, not counted", p["last_reason"])
        self.assertIn("below the $400.0M floor (2 checks in a row)", p["last_reason"])
        self.assertEqual(out["broken"], [])
        self.assertEqual(out["faulty"], [{"lock_id": self.lock, "ticker": self.ticker, "conditions": ["revenue_floor"]}])
        self.assertTrue(any("faulty condition, not counted" in line for line in out["lines"]), out["lines"])
        ev = self.conn.execute("select count(*) as n from thesis_event where thesis_id = %s and kind like 'trade_%%'", (self.thesis,)).fetchone()
        self.assertEqual(ev["n"], 0)

    def test_the_store_never_writes_a_faulty_condition_back(self):
        from worker.thesis import store
        store.update_lock_predicate(self.lock, "revenue_floor", "broken", trip_count=2, broken_at="2026-10-16T22:11:24Z")
        p = self.conn.execute("select state, broken_at from trade_thesis_predicates where lock_id = %s", (self.lock,)).fetchone()
        self.assertEqual((p["state"], p["broken_at"]), ("faulty", None))


if __name__ == "__main__":
    unittest.main()
