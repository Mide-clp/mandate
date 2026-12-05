"""A deep dive queued from a watchlist (the core's portfolio.QueueDeepDive:
kind research, the subject exactly as the worker upserts it, subject_id set)
lands its report on that subject and leaves a watched coin watched. Every
model reply is recorded (tests/scripted.py); nothing reaches an AI service.

Without MANDATE_RESEARCH_TEST_DSN these tests skip."""
from __future__ import annotations

import tempfile
import unittest
import uuid
from pathlib import Path

from tests import scripted as replay

DSN = replay.safe_dsn()


@unittest.skipUnless(DSN, "MANDATE_RESEARCH_TEST_DSN not set")
class WatchResearchTests(unittest.TestCase):

    def setUp(self):
        workspace = Path(tempfile.mkdtemp(prefix="watch-research-"))
        replay.prepare_process(workspace)
        from worker.config import SETTINGS
        SETTINGS.workspace = workspace
        self.conn = replay.connect(DSN)
        replay.migrate(self.conn)
        saved = replay.save_state(self.conn)
        self.addCleanup(replay.restore_state, self.conn, saved)

    def _subject(self, status: str) -> str:
        tag = uuid.uuid4().hex[:10]
        return self.conn.execute(
            """insert into subjects (kind, chain, identifier, name, status) values ('token', 'solana', %s, 'Replay Token', %s)
               returning id::text""", (f"MINT{tag}", status)).fetchone()["id"]

    def test_mark_researched_lifts_early_stages_only(self):
        from worker import db
        cases = {"candidate": "researched", "scouted": "researched", "researched": "researched", "dropped": "researched",
                 "watchlist": "watchlist", "promoted": "promoted", "position": "position", "exited": "exited"}
        for before, after in cases.items():
            sid = self._subject(before)
            db.mark_researched(self.conn, sid)
            got = self.conn.execute("select status from subjects where id = %s", (sid,)).fetchone()["status"]
            self.assertEqual(got, after, before)

    def test_a_watchlist_deep_dive_keeps_the_coin_watched(self):
        replay.seed_replay(self.conn)
        self.conn.execute("update jobs set status = 'cancelled' where status in ('queued', 'running')")
        sid = self._subject("watchlist")
        # The job exactly as the core queues it.
        self.conn.execute(
            """insert into jobs (kind, subject, priority, subject_id)
               select 'research', jsonb_build_object('kind', s.kind, 'chain', s.chain, 'identifier', s.identifier, 'name', s.name,
                      'url', s.url, 'trigger', 'watchlist'), 2, s.id from subjects s where s.id = %s""", (sid,))
        with replay.recorded() as rec:
            jobs = replay.run_queue(self.conn)
        self.assertEqual(rec.refused, [])
        self.assertEqual([(j["kind"], j["status"]) for j in jobs], [("research", "done")], jobs)
        report = self.conn.execute("select count(*) as n from reports where subject_id = %s", (sid,)).fetchone()
        self.assertEqual(report["n"], 1)
        self.assertEqual(self.conn.execute("select status from subjects where id = %s", (sid,)).fetchone()["status"], "watchlist")
        # a watched coin's report queues its thesis (the thesis engine, the portfolio stage)
        th = self.conn.execute("select subject from jobs where kind = 'thesis_build' and subject_id = %s and status = 'queued'", (sid,)).fetchall()
        self.assertEqual(len(th), 1)
        self.assertEqual(th[0]["subject"]["reason"], "research")
        self.conn.execute("update jobs set status = 'cancelled' where kind = 'thesis_build' and subject_id = %s", (sid,))


if __name__ == "__main__":
    unittest.main()
