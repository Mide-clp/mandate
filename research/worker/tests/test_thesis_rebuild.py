"""Theses rebuilt after research (ONDS, 13 Oct 2026: the standing thesis was
the Stock book's from 10 Aug, for a book that no longer held the stock, and
the deep dive that called it overvalued only ever rebuilt the watchlist's;
that build failed on metrics the fact pack could not read, and nothing said
what the new research changed).

- The research trigger also queues a proposed successor for every other
  scope whose active thesis is older than 30 days, one build at a time
  (subject.then), unless a proposed version already waits there.
- After a build: one automatic retry when every offence was the metric
  availability kind, never a second; any other failure stands.
- The build reads the newest report as its primary evidence, in both
  passes, and records what changed against the previous version in code.

Fictional assets and figures only; no model is called. The database tests
skip without MANDATE_RESEARCH_TEST_DSN (never Mandate database)."""
from __future__ import annotations

import json
import unittest
import uuid

from tests import scripted as replay

DSN = replay.safe_dsn()

AVAIL = ["predicate margin: metric 'fund.gross_margin' was marked UNAVAILABLE TODAY in the fact pack, so the monitor could never evaluate it.",
         "predicate margin: metric fund.gross_margin could not be evaluated today (yfinance is off), so the monitor could never check it"]


class AvailabilityRule(unittest.TestCase):
    def test_only_the_metric_availability_kind_retries(self):
        from worker.thesis import availability_failure
        freeze = {"ok": False, "stage": "freeze", "offences": AVAIL}
        self.assertTrue(availability_failure(freeze))
        self.assertFalse(availability_failure({**freeze, "offences": AVAIL + ["headline is empty, it must be one falsifiable sentence"]}))
        self.assertFalse(availability_failure({**freeze, "offences": []}))
        self.assertFalse(availability_failure({"ok": False, "stage": "facts", "offences": AVAIL}))
        self.assertFalse(availability_failure({"ok": True, "stage": "done"}))
        self.assertFalse(availability_failure(None))


DIVE = {
    "id": "r-fict", "created_at": "2026-10-13T02:03:54+00:00", "direction": "overvalued", "benchmark": "SPY", "horizon_days": 180,
    "confidence": 0.55, "value_word": "overvalued", "value_gap_pct": -33.3, "value_low_pct": -75.0, "value_high_pct": 8.4, "value_anchor_usd": 6.67,
    "summary": "Fictco is an equity funded roll-up rather than an organic grower.", "thesis": "Growth was bought.",
    "counter_thesis": "Orders may convert.", "invalidation": "A 10-Q showing same unit growth above 30%.",
    "valuation": {"value_measured_in": "revenue multiples", "fair_value_basis": "peer median 8x P/S", "market_implied": "21.8x TTM sales",
                  "gap": "price above value", "horizon_adjusted_supply": "shares 69.9M to 570.6M"},
    "scenarios": [{"name": "bear", "probability": 0.4, "assumption": "no organic growth", "implied_change_pct": -45, "implied_value": "about 3 a share"},
                  {"name": "base", "probability": 0.4, "assumption": "slow compression", "implied_change_pct": None}],
    "claims": [{"claim_id": "fundamentals-12", "component": "fundamentals", "claim": "Q2 gross margin 43.1% from 53.1%.",
                "source_url": "https://filings.example.gov/fictco-10q.htm", "published_at": "2026-08-13", "supports": True, "reliability": "primary"},
               {"claim_id": "news-7", "component": "narrative", "claim": "GAAP profit came from a 404.8M non-cash warrant gain.",
                "source_url": "https://filings.example.gov/fictco-10q.htm", "published_at": "2026-08-13", "supports": False, "reliability": "primary"}],
    "claim_count": 2,
}


class DeepDiveEvidence(unittest.TestCase):
    def _pack(self):
        from worker.facts import pack as facts
        metrics = {name: {"ok": True, "value": 1.0, "unit": "percent"} for name in facts.metrics_for_asset("stock")}
        return {"ticker": "FICTCO", "asset_type": "stock", "metrics": metrics, "market": {}, "position": {}}

    def test_both_passes_read_the_report_as_primary_evidence(self):
        from worker.thesis import engine
        compile_prompt = engine.build_compile_prompt(self._pack(), {"brief": "A fictional brief.", "research_mode": "fixture"}, {}, 12, deep_dive=DIVE)
        self.assertIn("=== THE NEWEST DEEP DIVE, THE PRIMARY EVIDENCE ===", compile_prompt)
        block = compile_prompt.split("=== THE NEWEST DEEP DIVE, THE PRIMARY EVIDENCE ===")[1].split("=== RESEARCH BRIEF")[0]
        for want in ("written 13 Oct 2026 from 2 sourced claims", "Call: overvalued against SPY within 180 days", "value range 1.67 to 7.23",
                     "Q2 gross margin 43.1% from 53.1%.", "published 2026-08-13", "(against)", "Scenario bear 40%, move -45% against SPY, value about 3 a share",
                     "Where your stance differs from its call, say so in the body"):
            self.assertIn(want, block)
        # the block sits before the brief, so the compile reads it first
        self.assertLess(compile_prompt.index("THE NEWEST DEEP DIVE"), compile_prompt.index("=== RESEARCH BRIEF"))
        research_prompt = engine.build_research_prompt(self._pack(), {}, deep_dive=DIVE)
        self.assertIn("=== THE NEWEST DEEP DIVE ===", research_prompt)
        self.assertIn("Read the corpus against it", research_prompt)
        for p in (compile_prompt, research_prompt):
            self.assertNotIn("\u2014", p.split("THE NEWEST DEEP DIVE")[1][:4000])

    def test_without_a_report_it_says_so(self):
        from worker.thesis import engine
        prompt = engine.build_compile_prompt(self._pack(), {"brief": "A fictional brief.", "research_mode": "fixture"}, {}, 12)
        self.assertIn("THE NEWEST DEEP DIVE: none on file", prompt)
        self.assertNotIn("=== THE NEWEST DEEP DIVE ===\n", engine.build_research_prompt(self._pack(), {}))


class WhatChanged(unittest.TestCase):
    PRIOR = {"version": 2, "stance": "hold", "conviction": 3, "confidence": "medium", "headline": "A fictional hold claim.",
             "valuation": {"target_low": 7.52, "target_mid": 9.77, "target_high": 11.38}, "report_id": None, "report_at": None,
             "created_at": "2026-08-10T23:38:04+00:00",
             "predicates": [{"predicate_id": "revenue_floor", "claim": "Revenue holds above 800M.", "spec": {"metric": "est.revenue_ny", "op": "lt"}},
                            {"predicate_id": "no_offering", "claim": "No new offering.", "spec": {"kind": "soft"}}]}
    NEW = {"stance": "avoid", "conviction": 2, "confidence": "low", "valuation": {"target_low": 2.1, "target_mid": 4.1, "target_high": 6.0},
           "predicates": [{"id": "revenue_floor", "kind": "hard", "metric": "est.revenue_ny", "op": "lt", "claim": "Revenue holds above 900M."},
                          {"id": "near_low", "kind": "hard", "metric": "price.pct_from_52w_low", "op": "lt", "claim": "The price stays clear of its low."}]}

    def test_what_changed_since_the_previous_version(self):
        from worker.thesis.deepdive import what_changed
        out = what_changed(self.PRIOR, self.NEW, DIVE)
        self.assertEqual(out["since_version"], 2)
        self.assertEqual(out["since_date"], "2026-08-10")
        lines = out["lines"]
        self.assertEqual(lines[0], "Research: built on the 13 Oct 2026 deep dive (overvalued against SPY, value gap -33%); version 2 rested on no deep dive.")
        self.assertIn("Stance: hold to avoid.", lines)
        self.assertIn("Conviction: 3 to 2 of 5.", lines)
        self.assertIn("Confidence in the evidence: medium to low.", lines)
        self.assertIn("Mid target: 9.77 to 4.10 a share (range 7.52 to 11.38 before, 2.10 to 6.00 now).", lines)
        self.assertIn("Conditions: kept 1, dropped 1, added 1; new: The price stays clear of its low; gone: No new offering.", lines)
        for line in lines:
            self.assertNotRegex(line, "[\u2013\u2014]")

    def test_first_version_has_nothing_to_compare(self):
        from worker.thesis.deepdive import what_changed
        self.assertIsNone(what_changed(None, self.NEW, DIVE))

    def test_unchanged_stance_and_a_lost_target(self):
        from worker.thesis.deepdive import what_changed
        out = what_changed(self.PRIOR, {**self.NEW, "stance": "hold", "valuation": {"target_mid": None}}, None)
        self.assertIn("Stance: still hold.", out["lines"])
        self.assertTrue(any(ln.startswith("Mid target: 9.77 to none a share") and "could not ground a target" in ln for ln in out["lines"]))
        self.assertFalse(any(ln.startswith("Research:") for ln in out["lines"]))


class BuildWiring(unittest.TestCase):
    """build_thesis_blocking hands the report to both passes and records
    what changed on the version's created event; every outside call is
    stubbed (no model, no database)."""

    def test_the_report_reaches_both_passes_and_what_changed_is_recorded(self):
        from unittest import mock
        from worker.thesis import engine, deepdive, store
        seen, events = {}, []
        pack = {"ticker": "FICTCO", "asset_type": "stock", "subject_id": "s-fict", "metrics": {}, "coverage": {}, "fact_hash": "h", "trigger_hash": "t"}

        def research(pack, corpus, user_reason, horizon, grounding, on_stage, deep_dive=None):
            seen["research"] = deep_dive
            return {"brief": "A fictional brief.", "research_mode": "fixture"}

        def compile_(pack, research, corpus, horizon, user_reason, offences, temperature, deep_dive=None):
            seen["compile"] = deep_dive
            return {"headline": "x"}, None, None

        validated = {"ok": True, "offences": [], "warnings": [], "checks": [], "predicates": WhatChanged.NEW["predicates"],
                     "thesis": {"headline": "Fictco avoid.", "body": "Body.", "entry_context": "Not held.", "stance": "avoid", "conviction": 2,
                                "horizon_months": 12, "confidence": "low", "valuation": WhatChanged.NEW["valuation"]}}
        with mock.patch.object(engine.facts, "build_fact_pack", return_value=pack), \
                mock.patch.object(engine, "_build_corpus", return_value={"article_count": 0}), \
                mock.patch.object(engine.facts, "build_ctx", return_value={}), \
                mock.patch.object(engine, "run_research", side_effect=research), \
                mock.patch.object(engine, "compile_thesis", side_effect=compile_), \
                mock.patch.object(engine, "validate_thesis", return_value=validated), \
                mock.patch.object(engine, "_cooldown_block", return_value=None), \
                mock.patch.object(deepdive, "load_deep_dive", return_value=DIVE) as load, \
                mock.patch.object(deepdive, "prior_version", return_value=WhatChanged.PRIOR) as prior, \
                mock.patch.object(store, "create_thesis", return_value={"id": "t-new"}), \
                mock.patch.object(store, "add_event", side_effect=lambda tid, kind, detail: events.append((tid, kind, detail))), \
                mock.patch.object(store, "thesis_with_predicates", return_value={"id": "t-new", "version": 3}):
            out = engine.build_thesis_blocking("book-1", "FICTCO", 12, status="proposed", report_id="r-fict")
        load.assert_called_once_with("r-fict")
        prior.assert_called_once_with("s-fict", "book-1")
        self.assertIs(seen["research"], DIVE)
        self.assertIs(seen["compile"], DIVE)
        self.assertTrue(out["ok"])
        self.assertEqual(out["deep_dive_report_id"], "r-fict")
        self.assertEqual(out["what_changed"]["since_version"], 2)
        created = [d for _, k, d in events if k == "created"][0]
        self.assertIn("Stance: hold to avoid.", created["what_changed"]["lines"])
        self.assertEqual(created["deep_dive"]["report_id"], "r-fict")


@unittest.skipUnless(DSN, "MANDATE_RESEARCH_TEST_DSN not set")
class RebuildAfterResearch(unittest.TestCase):

    def setUp(self):
        self.conn = replay.connect(DSN)
        replay.migrate(self.conn)
        tag = uuid.uuid4().hex[:8]
        self.sid = self.conn.execute("""insert into subjects (kind, identifier, name, symbol, status) values ('stock', %s, 'Fictco', %s, 'watchlist')
                                        returning id::text""", (f"FICT{tag}", f"FICT{tag}")).fetchone()["id"]
        self.book = self.conn.execute("insert into portfolios (name) values (%s) returning id::text", (f"Fictional book {tag}",)).fetchone()["id"]
        self.addCleanup(self._clean)

    def _clean(self):
        c = self.conn
        c.execute("delete from thesis_event where thesis_id in (select id from thesis where subject_id = %s)", (self.sid,))
        c.execute("delete from thesis_predicate where thesis_id in (select id from thesis where subject_id = %s)", (self.sid,))
        c.execute("delete from thesis where subject_id = %s", (self.sid,))
        c.execute("delete from evidence where subject_id = %s", (self.sid,))
        c.execute("delete from reports where subject_id = %s", (self.sid,))
        c.execute("delete from runs where subject_id = %s or job_id in (select id from jobs where subject_id = %s)", (self.sid, self.sid))
        c.execute("delete from run_bundles where subject_id = %s", (self.sid,))
        c.execute("delete from events where entity_id = %s", (self.sid,))
        c.execute("delete from jobs where subject_id = %s", (self.sid,))
        c.execute("delete from portfolio_positions where subject_id = %s", (self.sid,))
        c.execute("delete from portfolios where id = %s", (self.book,))
        c.execute("delete from subjects where id = %s", (self.sid,))
        c.close()

    def _thesis(self, pid, status="active", age_days=64, version=2):
        return self.conn.execute(
            """insert into thesis (subject_id, portfolio_id, version, status, stance, horizon_months, headline, body, created_at)
               values (%s, %s, %s, %s, 'hold', 12, 'A fictional claim', 'Body.', now() - make_interval(days => %s)) returning id::text""",
            (self.sid, pid, version, status, age_days)).fetchone()["id"]

    def _queued(self):
        return self.conn.execute("""select id::text, subject, priority, queued_by from jobs where kind = 'thesis_build' and subject_id = %s
                                    order by created_at""", (self.sid,)).fetchall()

    def test_a_stale_book_thesis_gets_a_proposed_successor_after_the_watchlist(self):
        from worker.pipeline import queue_thesis_after_research
        self._thesis(self.book)  # the book's version 2, 64 days old, the book no longer holds it
        jid = queue_thesis_after_research(self.conn, self.sid, None)
        jobs = self._queued()
        self.assertEqual(len(jobs), 1)
        s = jobs[0]["subject"]
        self.assertEqual((jobs[0]["id"], s["portfolio_id"], s["status"], s["reason"]), (jid, None, "active", "research"))
        self.assertEqual(s["then"], [{"portfolio_id": self.book, "status": "proposed", "prior_version": 2}])
        # no second queue while one waits
        self.assertIsNone(queue_thesis_after_research(self.conn, self.sid, None))

    def test_a_young_book_thesis_is_left_alone(self):
        from worker.pipeline import queue_thesis_after_research
        self._thesis(self.book, age_days=10)
        queue_thesis_after_research(self.conn, self.sid, None)
        self.assertNotIn("then", self._queued()[0]["subject"])

    def test_a_waiting_proposal_is_not_built_over(self):
        from worker.pipeline import queue_thesis_after_research
        self._thesis(self.book)
        self._thesis(self.book, status="proposed", age_days=1, version=3)
        queue_thesis_after_research(self.conn, self.sid, None)
        self.assertNotIn("then", self._queued()[0]["subject"])

    def test_held_in_the_book_the_book_scope_goes_first(self):
        from worker.pipeline import queue_thesis_after_research
        self.conn.execute("insert into portfolio_positions (portfolio_id, subject_id, qty, invested, status) values (%s, %s, 5, 50, 'open')", (self.book, self.sid))
        self._thesis(self.book)
        self._thesis(None, age_days=40, version=1)  # an old watchlist one too
        queue_thesis_after_research(self.conn, self.sid, None)
        s = self._queued()[0]["subject"]
        self.assertEqual((s["portfolio_id"], s["status"], s["prior_version"]), (self.book, "proposed", 2))
        self.assertEqual(s["then"], [{"portfolio_id": None, "status": "proposed", "prior_version": 1}])

    def _finish(self, job, status="done"):
        self.conn.execute("update jobs set status = %s, finished_at = now() where id = %s", (status, job["id"]))
        return dict(job, subject=job["subject"], kind="thesis_build")

    def test_follow_up_retries_once_then_moves_on(self):
        from worker.pipeline import queue_thesis_after_research
        from worker.thesis import follow_up
        self._thesis(self.book)
        queue_thesis_after_research(self.conn, self.sid, None)
        first = self._finish(self._queued()[0], "failed")
        freeze = {"ok": False, "stage": "freeze", "offences": AVAIL}
        # 1. failed on unreadable metrics: one retry, same scope, the chain kept
        retry_id = follow_up(self.conn, first, freeze, False)
        retry = [j for j in self._queued() if j["id"] == retry_id][0]
        self.assertEqual(retry["subject"]["retry_of"], first["id"])
        self.assertEqual((retry["subject"]["portfolio_id"], retry["subject"]["status"]), (None, "active"))
        self.assertEqual(retry["subject"]["then"][0]["portfolio_id"], self.book)
        self.assertEqual(retry["priority"], first["priority"])
        # 2. the retry fails the same way: no second retry, the next scope instead
        retry = self._finish(retry, "failed")
        nxt_id = follow_up(self.conn, retry, freeze, False)
        nxt = [j for j in self._queued() if j["id"] == nxt_id][0]["subject"]
        self.assertNotIn("retry_of", nxt)
        self.assertNotIn("then", nxt)
        self.assertEqual((nxt["portfolio_id"], nxt["status"], nxt["prior_version"], nxt["reason"]), (self.book, "proposed", 2, "research"))
        # 3. the last scope done: nothing follows
        self.assertIsNone(follow_up(self.conn, self._finish(self._queued()[-1]), {"ok": True}, True))

    def test_any_other_failure_stands(self):
        from worker.thesis import follow_up
        jid = self.conn.execute("""insert into jobs (kind, subject, priority, subject_id, queued_by, status) values ('thesis_build', %s, 3, %s, 'you', 'failed')
                                   returning id::text""", (json.dumps({"subject_id": self.sid, "portfolio_id": None}), self.sid)).fetchone()["id"]
        job = {"id": jid, "kind": "thesis_build", "priority": 3, "queued_by": "you", "subject": {"subject_id": self.sid, "portfolio_id": None}}
        self.assertIsNone(follow_up(self.conn, job, {"ok": False, "stage": "freeze", "offences": ["headline is empty"]}, False))
        self.assertIsNone(follow_up(self.conn, job, None, False))
        self.assertEqual(len(self._queued()), 1)

    def test_no_follow_up_beside_another_build(self):
        from worker.thesis import follow_up
        self.conn.execute("insert into jobs (kind, subject, priority, subject_id) values ('thesis_build', '{}', 3, %s)", (self.sid,))
        jid = self.conn.execute("""insert into jobs (kind, subject, priority, subject_id, status) values ('thesis_build', '{}', 2, %s, 'failed')
                                   returning id::text""", (self.sid,)).fetchone()["id"]
        job = {"id": jid, "priority": 2, "subject": {"subject_id": self.sid, "then": [{"portfolio_id": self.book, "status": "proposed"}]}}
        self.assertIsNone(follow_up(self.conn, job, {"ok": False, "stage": "freeze", "offences": AVAIL}, False))

    def test_the_report_is_read_from_its_whole_deep_dive(self):
        from worker.facts import book as _book
        from worker.thesis import deepdive
        c = self.conn
        job = c.execute("insert into jobs (kind, subject, subject_id, status) values ('research', '{}', %s, 'done') returning id::text", (self.sid,)).fetchone()["id"]
        bundle = c.execute("insert into run_bundles (subject_id, job_id, status) values (%s, %s, 'done') returning id::text", (self.sid, job)).fetchone()["id"]
        role = c.execute("""insert into runs (id, job_id, status, model, prompt_version, subject_id, bundle_id, role)
                            values (gen_random_uuid(), %s, 'done', 'recorded', 't', %s, %s, 'fundamentals') returning id::text""", (job, self.sid, bundle)).fetchone()["id"]
        for i, rel in enumerate(("primary", "secondary", "primary")):
            c.execute("""insert into evidence (run_id, subject, subject_id, source_type, source_url, claim, claim_id, reliability, component)
                         values (%s, '{}', %s, 'web', 'https://filings.example.gov/x', %s, %s, %s, 'fundamentals')""",
                      (role, self.sid, f"fictional claim {i}", f"fundamentals-{i}", rel))
        synth = c.execute("""insert into runs (id, job_id, status, model, prompt_version, subject_id, bundle_id, role, report)
                             values (gen_random_uuid(), %s, 'done', 'recorded', 't', %s, %s, 'synthesis', %s) returning id::text""",
                          (job, self.sid, bundle, json.dumps({"benchmark": "SPY", "scenarios": DIVE["scenarios"], "valuation": DIVE["valuation"]}))).fetchone()["id"]
        rid = c.execute("""insert into reports (subject_id, run_id, bundle_id, direction, summary, value_word, value_gap_pct, confidence)
                           values (%s, %s, %s, 'overvalued', 'A fictional summary.', 'overvalued', -33.3, 0.55) returning id::text""",
                        (self.sid, synth, bundle)).fetchone()["id"]
        tok = _book.bind(_book.Book(c))
        try:
            dd = deepdive.load_deep_dive(rid)
            prior = deepdive.prior_version(self.sid, None)
        finally:
            _book._CURRENT.reset(tok)
        self.assertEqual(dd["claim_count"], 3)
        self.assertEqual([x["reliability"] for x in dd["claims"]], ["primary", "primary", "secondary"])
        self.assertEqual((dd["benchmark"], dd["direction"], dd["value_gap_pct"], dd["confidence"]), ("SPY", "overvalued", -33.3, 0.55))
        self.assertEqual(dd["scenarios"][0]["implied_change_pct"], -45)
        self.assertIsNone(prior)


if __name__ == "__main__":
    unittest.main()
