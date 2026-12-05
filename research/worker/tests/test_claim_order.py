"""Operator first (migration 0029): a job the operator queues carries
priority 3 and is claimed before Mandate's own work at 1 and 2, however
old that work is; within a priority the oldest goes first, and a job whose
not_before is still ahead is skipped. The worker's claim itself is unchanged
(one job at a time, priority then age); these tests pin the order it gives.
The scout's own research jobs stay at 2 or below even when it rates a coin
3. Synthetic data; nothing reaches an AI service. Needs a throwaway Postgres
(MANDATE_RESEARCH_TEST_DSN, never Mandate) for the claim tests."""
from __future__ import annotations

import json
import unittest
import uuid

from tests import scripted as replay

DSN = replay.safe_dsn()


class MandateCapTests(unittest.TestCase):
    def test_the_scout_never_queues_into_the_operators_lane(self):
        from worker import scout
        self.assertEqual(scout.MANDATE_RESEARCH_TOP_PRIORITY, 2)

        class Conn:
            def __init__(self):
                self.args = None

            def execute(self, sql, args):
                self.args = args
                return self

            def fetchone(self):
                return {"id": "j1"}

        conn = Conn()
        cand = {"id": "c1", "kind": "project", "chain": "near", "identifier": "x", "name": "Example", "subject_id": None}
        scout.queue_research(conn, cand, 3, [])
        self.assertEqual(conn.args[1], 2, "a verdict of 3 must not put Mandate's job beside the operator's")
        scout.queue_research(conn, cand, 2, [])
        self.assertEqual(conn.args[1], 2)


@unittest.skipUnless(DSN, "MANDATE_RESEARCH_TEST_DSN not set")
class ClaimOrderTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.conn = replay.connect(DSN)
        replay.migrate(cls.conn)

    def setUp(self):
        self.saved = replay.save_state(self.conn)
        # nothing else may be due while the order is checked
        self.conn.execute("update jobs set status = 'cancelled' where status in ('queued', 'running')")
        self.tag = uuid.uuid4().hex[:8]

    def tearDown(self):
        self.conn.execute("update jobs set status = 'cancelled' where status = 'queued' and subject->>'tag' = %s", (self.tag,))
        replay.restore_state(self.conn, self.saved)

    def _job(self, kind: str, priority: int, age_min: int, queued_by: str | None = None, not_before_min: int | None = None) -> str:
        subject = json.dumps({"name": f"{kind}-{priority}-{age_min}", "tag": self.tag})
        nb = None if not_before_min is None else f"{not_before_min} minutes"
        return self.conn.execute(
            """insert into jobs (kind, subject, priority, queued_by, created_at, not_before)
               values (%s, %s, %s, %s, now() - (%s || ' minutes')::interval,
                       case when %s::text is null then null else now() + %s::interval end)
               returning id::text""",
            (kind, subject, priority, queued_by, str(age_min), nb, nb)).fetchone()["id"]

    def _claim_all(self) -> list[str]:
        from worker import db
        out = []
        while True:
            job = db.claim_job(self.conn, "test-claim-order")
            if not job:
                return out
            out.append(str(job["id"]))
            self.conn.execute("update jobs set status = 'done', finished_at = now() where id = %s", (job["id"],))

    def test_operator_jobs_go_first_then_priority_then_age(self):
        old_scout = self._job("scout", 1, 600)
        old_research = self._job("research", 2, 300)
        newer_research = self._job("research", 2, 60)
        retry = self._job("synthesis", 3, 1, queued_by="you")
        older_retry = self._job("synthesis", 3, 5, queued_by="you")
        later = self._job("research", 3, 2, queued_by="you", not_before_min=30)
        order = self._claim_all()
        self.assertEqual(order, [older_retry, retry, old_research, newer_research, old_scout])
        self.assertNotIn(later, order, "a job set to start later is not claimed early")

    def test_queued_by_is_kept_on_the_row(self):
        jid = self._job("research", 3, 1, queued_by="you")
        row = self.conn.execute("select priority, queued_by from jobs where id = %s", (jid,)).fetchone()
        self.assertEqual((row["priority"], row["queued_by"]), (3, "you"))


if __name__ == "__main__":
    unittest.main()
