"""Why a deep dive runs now (worker.research_context): the trigger, its
detail and the last call's outcome, from stored rows. Synthetic rows only;
skipped without MANDATE_RESEARCH_TEST_DSN."""
from __future__ import annotations

import json
import unittest
import uuid

from tests import scripted as replay

DSN = replay.safe_dsn()


class WordsTests(unittest.TestCase):
    def test_no_trigger_says_nothing(self):
        from worker.research_context import why_line
        self.assertEqual(why_line(None, {"id": "x", "subject": {"name": "[Coin A]"}}), "")

    def test_a_reason_without_a_row_still_reaches_the_line(self):
        from worker.research_context import why_line

        class NoRows:
            def execute(self, *a, **k):
                class R:
                    def fetchone(self):
                        return None
                return R()
        line = why_line(NoRows(), {"id": "x", "subject": json.dumps({"trigger": "portfolio_review", "reason": "large_move"})})
        self.assertIn("daily portfolio review escalated it", line)
        self.assertIn("large move", line)


@unittest.skipUnless(DSN, "MANDATE_RESEARCH_TEST_DSN not set")
class DatabaseTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.conn = replay.connect(DSN)
        replay.migrate(cls.conn)

    def setUp(self):
        c = self.conn
        tag = uuid.uuid4().hex[:8]
        self.sid = c.execute("""insert into subjects (kind, identifier, name, status) values ('coin', %s, '[Coin A]', 'watchlist')
                                returning id::text""", (f"coin-a-{tag}",)).fetchone()["id"]
        old_job = c.execute("""insert into jobs (kind, subject, status, subject_id, created_at) values ('research', '{}', 'done', %s, now() - interval '20 days')
                               returning id::text""", (self.sid,)).fetchone()["id"]
        run = c.execute("""insert into runs (id, job_id, status, model, prompt_version, subject_id) values (gen_random_uuid(), %s, 'done', 'm', 'p', %s)
                           returning id::text""", (old_job, self.sid)).fetchone()["id"]
        self.rid = c.execute("""insert into reports (subject_id, run_id, direction, confidence, value_word, created_at)
                                values (%s, %s, 'neutral', 0.25, 'neutral', now() - interval '20 days') returning id::text""",
                             (self.sid, run)).fetchone()["id"]
        c.execute("""insert into retro_outcomes (report_id, horizon_days, benchmark, excess_return_pct, direction_correct, graded_at)
                     values (%s, 7, 'BTC', -9.4, true, now())""", (self.rid,))
        self.tid = c.execute("""insert into thesis (subject_id, version, status, stance, horizon_months, headline, body)
                                values (%s, 1, 'active', 'hold', 12, 'h', 'b') returning id::text""", (self.sid,)).fetchone()["id"]
        c.execute("""insert into thesis_predicate (thesis_id, predicate_id, kind, claim, spec, severity, state, last_value)
                     values (%s, 'fees_floor', 'hard', '30 day fees stay above the floor', '{}', 'fatal', 'breached', '1.2M')""", (self.tid,))

    def _job(self, subject: dict) -> dict:
        return dict(self.conn.execute("""insert into jobs (kind, subject, subject_id) values ('research', %s, %s) returning *""",
                                      (json.dumps(subject), self.sid)).fetchone())

    def test_a_rerearch_names_the_breached_condition_and_the_last_call(self):
        from worker.research_context import block
        job = self._job({"name": "[Coin A]", "trigger": "rerearch", "reason": "thesis_breach"})
        self.conn.execute("""insert into rerearch_log (subject_id, job_id, reason, detail) values (%s, %s, 'thesis_breach', %s)""",
                          (self.sid, job["id"], json.dumps({"thesis_id": self.tid, "predicate_id": "fees_floor"})))
        text = block(self.conn, job, self.sid)
        self.assertIn("re-research trigger queued it again", text)
        self.assertIn('fatal condition of its active thesis was breached: "30 day fees stay above the floor" (last reading 1.2M)', text)
        self.assertIn("called it neutral, confidence 0.25, value word neutral", text)
        self.assertIn("7 days -9.4% against BTC (right)", text)
        # a re-research keeps the earlier call unless new evidence changes it (worker.anchor)
        self.assertIn("where nothing new changes it, the old call stands", text)
        again = block(self.conn, self._job({"name": "[Coin A]", "trigger": "watchlist"}), self.sid)
        self.assertIn("do not restate the old call", again)

    def test_a_review_escalation_carries_its_detail(self):
        from worker.research_context import block
        job = self._job({"name": "[Coin A]", "trigger": "portfolio_review", "reason": "thesis_out_of_date"})
        self.conn.execute("""insert into portfolio_escalations (subject_id, reason, detail, status, job_id)
                             values (%s, 'thesis_out_of_date', 'the newer research disagrees', 'queued', %s)""", (self.sid, job["id"]))
        text = block(self.conn, job, self.sid)
        self.assertIn("newer research disagrees with the thesis it holds (the newer research disagrees)", text)

    def test_the_break_history_for_the_thesis_digest(self):
        from worker.facts.pack import _break_history
        c = self.conn
        c.execute("""insert into thesis_event (thesis_id, predicate_id, kind, detail, created_at)
                     values (%s, 'fees_floor', 'trip', '{}', now() - interval '3 days'),
                            (%s, 'fees_floor', 'breach', %s, now() - interval '1 day')""",
                  (self.tid, self.tid, json.dumps({"how_met": "chain.fees_30d read 1.2M on 3 checks."})))
        hist = _break_history(c, self.sid, None)
        self.assertEqual(len(hist), 1)
        v = hist[0]
        self.assertEqual((v["version"], v["status"], v["trips"]), (1, "active", 1))
        self.assertEqual(v["breaks"][0]["claim"], "30 day fees stay above the floor")
        self.assertEqual(v["breaks"][0]["severity"], "fatal")
        self.assertIn("1.2M", v["breaks"][0]["how_met"])
        self.assertNotIn("headline", v)

    def test_a_first_deep_dive_with_no_trigger_has_no_block(self):
        from worker.research_context import block
        other = self.conn.execute("""insert into subjects (kind, identifier, name, status) values ('coin', %s, '[Coin B]', 'candidate')
                                     returning id::text""", (f"coin-b-{uuid.uuid4().hex[:8]}",)).fetchone()["id"]
        job = dict(self.conn.execute("""insert into jobs (kind, subject, subject_id) values ('research', '{}', %s) returning *""", (other,)).fetchone())
        self.assertEqual(block(self.conn, job, other), "")


if __name__ == "__main__":
    unittest.main()
