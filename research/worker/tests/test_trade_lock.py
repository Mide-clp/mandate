"""One locked thesis per trade, broken means exit (operator, 15 Oct 2026:
"the whole premises is to have a consistency thesis, that when invalidated
we close shop on the trade"; "prompt me to close, don't close yourself").

- A locked fatal condition breaks the trade only when it fails on two
  consecutive daily checks; a structural one keeps its own persistence.
- The lock reuses a soft verdict its thesis already paid for in the pass.
- While a book holds a locked trade, a new book version is written as
  proposed, never active, and a fatal breach of a thesis row does not stamp
  the held position.
- The nightly pass checks the locked conditions and records a break.
- The build refuses a hard condition whose metric has no data source for
  the asset kind here.

Fictional assets and figures only; no model is called. The database tests
skip without MANDATE_RESEARCH_TEST_DSN (never Mandate database)."""
from __future__ import annotations

import json
import os
import unittest
import uuid
from datetime import datetime, timedelta, timezone
from unittest import mock

from tests import scripted as replay

DSN = replay.safe_dsn()

DAY1 = datetime(2026, 10, 14, 21, 30, tzinfo=timezone.utc)
DAY2 = DAY1 + timedelta(days=1)


def _reading(value):
    def evaluate(name, ticker, params, ctx):
        return {"value": value, "unit": "usd", "source": "a fictional feed", "as_of": "2026-10-14", "ok": True}
    return evaluate


def _row(severity="fatal", checks=3, **state):
    spec = {"id": "floor", "metric": "price.spot", "op": "lt", "threshold": 2.0, "unit": "usd",
            "persistence": {"consecutive_checks": checks}, "severity": severity}
    row = {"predicate_id": "floor", "kind": "hard", "severity": severity, "claim": "[Coin A] stays above the fictional floor",
           "spec": spec, "state": "holding", "trip_count": 0, "first_trip_at": None, "last_checked_at": None, "trip_at": []}
    row.update(state)
    return row


class LockedConditions(unittest.TestCase):
    def test_a_fatal_condition_breaks_on_the_second_failed_check(self):
        from worker.thesis import monitor
        row = _row(checks=5)
        one = monitor.evaluate_lock_predicate(row, "FICTA", {"metric_evaluator": _reading(1.8), "now": DAY1})
        self.assertEqual((one["state"], one["trip_count"]), ("tripping", 1))
        # the same day again does not count twice
        again = monitor.evaluate_lock_predicate(dict(row, state="tripping", trip_count=1, first_trip_at=one["first_trip_at"],
                                                     last_checked_at=one["checked_at"], trip_at=[one["checked_at"]]),
                                                "FICTA", {"metric_evaluator": _reading(1.7), "now": DAY1 + timedelta(hours=1)})
        self.assertEqual((again["state"], again["trip_count"]), ("tripping", 1))
        two = monitor.evaluate_lock_predicate(dict(row, state="tripping", trip_count=1, first_trip_at=one["first_trip_at"],
                                                   last_checked_at=one["checked_at"], trip_at=[one["checked_at"]]),
                                              "FICTA", {"metric_evaluator": _reading(1.75), "now": DAY2})
        self.assertEqual((two["state"], two["trip_count"]), ("broken", 2))
        self.assertIn("on 2 consecutive daily checks", two["how_met"])

    def test_one_good_reading_resets_the_streak(self):
        from worker.thesis import monitor
        tripped = _row(state="tripping", trip_count=1, first_trip_at="2026-10-14T21:30:00.000Z",
                       last_checked_at="2026-10-14T21:30:00.000Z", trip_at=["2026-10-14T21:30:00.000Z"])
        t = monitor.evaluate_lock_predicate(tripped, "FICTA", {"metric_evaluator": _reading(2.5), "now": DAY2})
        self.assertEqual((t["state"], t["trip_count"]), ("holding", 0))

    def test_no_reading_never_breaks(self):
        from worker.thesis import monitor
        tripped = _row(state="tripping", trip_count=1, first_trip_at="2026-10-14T21:30:00.000Z", last_checked_at="2026-10-14T21:30:00.000Z")
        t = monitor.evaluate_lock_predicate(tripped, "FICTA", {"metric_evaluator": lambda *a: {"value": None, "ok": False, "error": "feed down"},
                                                               "now": DAY2})
        self.assertEqual(t["state"], "unevaluable")

    def test_a_structural_condition_keeps_its_own_persistence(self):
        from worker.thesis import monitor
        row = _row(severity="structural", checks=3, state="tripping", trip_count=1, first_trip_at="2026-10-14T21:30:00.000Z",
                   last_checked_at="2026-10-14T21:30:00.000Z")
        t = monitor.evaluate_lock_predicate(row, "FICTA", {"metric_evaluator": _reading(1.8), "now": DAY2})
        self.assertEqual((t["state"], t["trip_count"]), ("tripping", 2))

    def test_a_soft_verdict_is_reused_within_the_pass(self):
        from worker.thesis import monitor
        calls = {"evidence": 0, "judge": 0}

        def evidence(ticker, spec, ctx):
            calls["evidence"] += 1
            return {"ok": True, "text": "Fictional evidence, nothing reported.", "sources": []}

        def judge(prompt, spec, ctx):
            calls["judge"] += 1
            return {"occurred": False, "confidence": "high", "sources_confirming": 0, "evidence": "none", "reasoning": "nothing"}

        soft = {"predicate_id": "no_offering", "kind": "soft", "severity": "fatal", "claim": "[Coin A] raises no new equity",
                "spec": {"id": "no_offering", "judge_rubric": "A priced offering counts.", "search_queries": ["fictco offering"]}}
        cache: dict = {}
        ctx = {"soft_evidence": evidence, "soft_judge": judge, "soft_cache": cache}
        first = monitor.judge_soft_predicate(soft, "FICTA", ctx)
        second = monitor.judge_soft_predicate(dict(soft, predicate_id="copied"), "FICTA", ctx)
        self.assertTrue(first["ok"] and second["ok"] and second.get("reused"))
        self.assertEqual(calls, {"evidence": 1, "judge": 1})
        # another asset is another question
        monitor.judge_soft_predicate(soft, "FICTB", ctx)
        self.assertEqual(calls["judge"], 2)


class EvaluableConditionsOnly(unittest.TestCase):
    def _pack(self):
        from worker.facts import pack as facts
        metrics = {name: {"ok": True, "value": 1.0, "unit": "percent"} for name in facts.metrics_for_asset("stock")}
        return {"ticker": "FICTCO", "asset_type": "stock", "metrics": metrics, "market": {}, "position": {}}

    def _obj(self, metric):
        body = " ".join(["Fictco grows its fictional orders while its margins hold."] * 30)
        preds = [{"id": "floor", "kind": "hard", "claim": "Price holds the floor", "metric": "price.spot", "op": "lt", "threshold": 2,
                  "persistence": {"consecutive_checks": 3}, "severity": "fatal", "breach_means": "the premise fails"},
                 {"id": "cushion", "kind": "hard", "claim": "Cushion holds", "metric": "price.pct_from_52w_low", "op": "lt", "threshold": 10,
                  "persistence": {"consecutive_checks": 3}, "severity": "structural", "breach_means": "the premise fails"},
                 {"id": "gated", "kind": "hard", "claim": "Margins hold", "metric": metric, "op": "lt", "threshold": 40,
                  "persistence": {"consecutive_checks": 3}, "severity": "watch", "breach_means": "the premise fails"}]
        return {"headline": "Fictco holds its floor.", "body": body, "stance": "hold", "confidence": "medium", "conviction": 3,
                "horizon_months": 12, "entry_context": "", "predicates": preds}

    def test_a_metric_with_no_source_here_is_an_offence(self):
        from worker.thesis import engine
        with mock.patch.dict(os.environ, {"MANDATE_RESEARCH_FACTS_YFINANCE": "false"}):
            out = engine.validate_thesis(self._obj("fund.gross_margin"), self._pack(), ctx={"ticker": "FICTCO", "asset_type": "stock"}, evaluate=False)
        gated = [o for o in out["offences"] if "predicate gated" in o]
        self.assertEqual(len(gated), 1, out["offences"])
        self.assertIn("has no data source for a stock asset here", gated[0])
        # the retry rule reads it as the availability kind
        from worker.thesis import availability_failure
        self.assertTrue(availability_failure({"ok": False, "stage": "freeze", "offences": gated}))

    def test_a_metric_with_a_live_source_passes(self):
        from worker.thesis import engine
        out = engine.validate_thesis(self._obj("price.pct_from_ath"), self._pack(), ctx={"ticker": "FICTCO", "asset_type": "stock"}, evaluate=False)
        self.assertFalse([o for o in out["offences"] if "no data source" in o], out["offences"])

    def test_the_registry_says_why(self):
        from worker.facts import pack as facts
        with mock.patch.dict(os.environ, {"MANDATE_RESEARCH_FACTS_YFINANCE": "false"}):
            self.assertIn("MANDATE_RESEARCH_FACTS_YFINANCE", facts.source_unavailable("fund.gross_margin", "stock"))
        self.assertIn("not a crypto", facts.source_unavailable("fund.gross_margin", "crypto"))
        self.assertIsNone(facts.source_unavailable("price.spot", "crypto"))
        self.assertIn("not in the metric registry", facts.source_unavailable("vibes.community", "crypto"))


@unittest.skipUnless(DSN, "MANDATE_RESEARCH_TEST_DSN not set")
class LockedTradeInTheDatabase(unittest.TestCase):

    def setUp(self):
        from worker.facts import book as _book
        self.conn = replay.connect(DSN)
        replay.migrate(self.conn)
        tag = uuid.uuid4().hex[:8]
        self.ticker = f"FICT{tag}".upper()
        self.sid = self.conn.execute("""insert into subjects (kind, identifier, name, symbol, status) values ('stock', %s, 'Fictco', %s, 'position')
                                        returning id::text""", (self.ticker, self.ticker)).fetchone()["id"]
        self.book = self.conn.execute("insert into portfolios (name) values (%s) returning id::text", (f"Fictional book {tag}",)).fetchone()["id"]
        self.conn.execute("insert into portfolio_positions (portfolio_id, subject_id, qty, invested, status) values (%s, %s, 5, 50, 'open')",
                          (self.book, self.sid))
        self.thesis = self.conn.execute(
            """insert into thesis (subject_id, portfolio_id, version, status, stance, horizon_months, headline, body)
               values (%s, %s, 1, 'active', 'hold', 12, 'A fictional claim', 'Body.') returning id::text""", (self.sid, self.book)).fetchone()["id"]
        spec = _row()["spec"]
        self.conn.execute("""insert into thesis_predicate (thesis_id, predicate_id, kind, claim, spec, severity, state)
                             values (%s, 'floor', 'hard', '[Coin A] stays above the fictional floor', %s, 'fatal', 'holding')""",
                          (self.thesis, json.dumps(spec)))
        self.lock = self.conn.execute("""insert into trade_theses (portfolio_id, subject_id, thesis_id, thesis_version, thesis_scope, stance, headline)
                                         values (%s, %s, %s, 1, 'book', 'hold', 'A fictional claim') returning id::text""",
                                      (self.book, self.sid, self.thesis)).fetchone()["id"]
        self.conn.execute("""insert into trade_thesis_predicates (lock_id, predicate_id, source_thesis_id, kind, claim, spec, severity)
                             select %s, predicate_id, thesis_id, kind, claim, spec, severity from thesis_predicate where thesis_id = %s""",
                          (self.lock, self.thesis))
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

    def test_a_new_book_version_for_a_locked_trade_is_only_proposed(self):
        from worker.thesis import store
        t = store.create_thesis(self.book, self.ticker, "A newer fictional claim", "Body.", 12, subject_id=self.sid, status="active",
                                predicates=[{"id": "other", "kind": "hard", "metric": "price.spot", "op": "lt", "threshold": 1, "severity": "fatal"}])
        self.assertEqual(t["status"], "proposed")
        st = self.conn.execute("select status from thesis where id = %s", (self.thesis,)).fetchone()["status"]
        self.assertEqual(st, "active")
        ev = self.conn.execute("select detail from thesis_event where thesis_id = %s and kind = 'proposed'", (t["id"],)).fetchone()["detail"]
        self.assertTrue(ev.get("locked_trade"))
        # the research scope is not the trade's: it still writes active
        r = store.create_thesis(None, self.ticker, "A research claim", "Body.", 12, subject_id=self.sid, status="active")
        self.assertEqual(r["status"], "active")

    def test_a_breach_of_a_thesis_row_does_not_stamp_the_held_position(self):
        from worker.thesis import store
        store.record_breach(self.thesis, "floor", {"severity": "fatal", "how_met": "fictional"})
        inv = self.conn.execute("select invalidated from subjects where id = %s", (self.sid,)).fetchone()["invalidated"]
        self.assertFalse(inv)

    def test_the_nightly_pass_breaks_the_trade_after_two_failed_checks(self):
        from worker.thesis import monitor

        def ctx_for(day):
            return lambda _x: {"ticker": self.ticker, "asset_type": "stock", "metric_evaluator": _reading(1.8), "now": day}

        out1 = monitor.run_lock_pass(self.sid, ctx_for(DAY1))
        p = self.conn.execute("select state, trip_count, trip_at from trade_thesis_predicates where lock_id = %s", (self.lock,)).fetchone()
        self.assertEqual((out1["checked"], p["state"], p["trip_count"], len(p["trip_at"])), (1, "tripping", 1, 1))
        out2 = monitor.run_lock_pass(self.sid, ctx_for(DAY2))
        p = self.conn.execute("select state, trip_count, broken_at, last_value from trade_thesis_predicates where lock_id = %s", (self.lock,)).fetchone()
        self.assertEqual((p["state"], p["trip_count"]), ("broken", 2))
        self.assertIsNotNone(p["broken_at"])
        self.assertEqual(out2["broken"], [{"lock_id": self.lock, "ticker": self.ticker, "conditions": ["floor"]}])
        ev = self.conn.execute("select detail from thesis_event where thesis_id = %s and kind = 'trade_broken'", (self.thesis,)).fetchone()
        self.assertEqual(ev["detail"]["lock_id"], self.lock)
        # the thesis row itself was not touched by the lock pass
        t = self.conn.execute("select state from thesis_predicate where thesis_id = %s", (self.thesis,)).fetchone()
        self.assertEqual(t["state"], "holding")
        # broken stays broken: a good reading the next day changes nothing
        monitor.run_lock_pass(self.sid, lambda _x: {"ticker": self.ticker, "asset_type": "stock", "metric_evaluator": _reading(5.0),
                                                    "now": DAY2 + timedelta(days=1)})
        p = self.conn.execute("select state from trade_thesis_predicates where lock_id = %s", (self.lock,)).fetchone()
        self.assertEqual(p["state"], "broken")


if __name__ == "__main__":
    unittest.main()
