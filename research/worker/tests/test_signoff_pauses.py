"""Sign-off before deep research and the pause controls, worker side
(migration 0032). The scout no longer queues a deep dive while sign-off is
on: the find waits for the operator. The claim leaves a paused section's
kinds in the queue while the others flow, and claims nothing while
everything is paused. Synthetic data; every model reply is recorded, nothing
reaches an AI service. The database tests need a throwaway Postgres
(MANDATE_RESEARCH_TEST_DSN, never Mandate)."""
from __future__ import annotations

import json
import tempfile
import unittest
import uuid
from pathlib import Path

from tests import scripted as replay

DSN = replay.safe_dsn()


class _Rows:
    def __init__(self, rows):
        self.rows = rows

    def fetchall(self):
        return self.rows

    def fetchone(self):
        return self.rows[0] if self.rows else None


class _Conn:
    """Answers the pause read and the knob read from a dict of settings."""

    def __init__(self, settings):
        self.settings = settings

    def execute(self, sql, args=None):
        if "like 'pause" in sql:
            return _Rows([{"key": k, "value": v} for k, v in self.settings.items() if k.startswith("pause_")])
        key = args[0]
        return _Rows([{"value": self.settings[key]}] if key in self.settings else [])


class PureTests(unittest.TestCase):
    def test_paused_reads_sections_and_everything(self):
        from worker import db
        everything, held = db.paused(_Conn({}))
        # Themes (migration 0037), the lead (0060) and Asks (0062) are off
        # until switched on: their kinds are held.
        self.assertEqual((everything, held), (False, frozenset({"theme_draft", "theme_note", "theme_upside", "lead_plan", "asset_ask"})))
        everything, held = db.paused(_Conn({"themes_enabled": True}))
        self.assertEqual((everything, held), (False, frozenset({"lead_plan", "asset_ask"})))
        everything, held = db.paused(_Conn({"themes_enabled": True, "lead_enabled": True}))
        self.assertEqual((everything, held), (False, frozenset({"asset_ask"})))
        everything, held = db.paused(_Conn({"themes_enabled": True, "lead_enabled": True, "asks_enabled": True}))
        self.assertEqual((everything, held), (False, frozenset()))
        everything, held = db.paused(_Conn({"pause_research": {"paused": True, "by": "you"},
                                            "pause_scout": {"paused": False},
                                            "pause_screen": {"paused": True}, "themes_enabled": True,
                                            "lead_enabled": True, "asks_enabled": True}))
        self.assertFalse(everything)
        self.assertEqual(held, frozenset({"research", "research_single", "synthesis"}),
                         "only paused sections with job kinds hold kinds; the safety check is a core loop")
        everything, _ = db.paused(_Conn({"pause_all": {"paused": True}}))
        self.assertTrue(everything)

    def test_signoff_is_on_unless_turned_off(self):
        from worker import live
        self.assertTrue(live.signoff_on(_Conn({})))
        self.assertTrue(live.signoff_on(_Conn({"deep_dive_signoff": True})))
        self.assertFalse(live.signoff_on(_Conn({"deep_dive_signoff": False})))

    def test_claim_with_every_kind_held_claims_nothing(self):
        from worker import db

        class Never:
            def execute(self, *a):
                raise AssertionError("no query when nothing may be claimed")
        self.assertIsNone(db.claim_job(Never(), "w", skip=frozenset(db.KNOWN_KINDS)))


@unittest.skipUnless(DSN, "MANDATE_RESEARCH_TEST_DSN not set")
class DatabaseTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.workspace = Path(tempfile.mkdtemp(prefix="signoff-worker-"))
        replay.prepare_process(cls.workspace)
        from worker.config import SETTINGS
        SETTINGS.workspace = cls.workspace
        cls.conn = replay.connect(DSN)
        replay.migrate(cls.conn)

    def setUp(self):
        self.saved = replay.save_state(self.conn)
        replay.seed_replay(self.conn)
        self.conn.execute("update jobs set status = 'cancelled' where status in ('queued', 'running')")
        self.conn.execute("delete from settings where key like 'pause!_%' escape '!' or key = 'deep_dive_signoff'")
        self.tag = uuid.uuid4().hex[:10]

    def tearDown(self):
        self.conn.execute("update jobs set status = 'cancelled' where status in ('queued', 'running')")
        self.conn.execute("delete from settings where key like 'pause!_%' escape '!' or key = 'deep_dive_signoff'")
        replay.restore_state(self.conn, self.saved)

    def _candidate(self) -> dict:
        sid = self.conn.execute("""insert into subjects (kind, chain, identifier, name, status) values ('token', 'solana', %s, 'Replay Token', 'candidate')
                                   returning id::text""", (f"MINT{self.tag}",)).fetchone()["id"]
        cid = self.conn.execute(
            """insert into candidates (chain, identifier, name, feed, kind, status, subject_id, gate_passed)
               values ('solana', %s, 'Replay Token', 'test', 'token', 'gated', %s, true) returning id::text""",
            (f"MINT{self.tag}", sid)).fetchone()["id"]
        self.conn.execute(
            """insert into jobs (kind, subject, priority, subject_id) values ('scout', %s, 1, %s)""",
            (json.dumps({"candidate_id": cid, "kind": "token", "chain": "solana", "identifier": f"MINT{self.tag}",
                         "name": "Replay Token"}), sid))
        return {"id": cid, "subject_id": sid}

    def _scout(self):
        from worker import db, live, prices
        from worker.config import SETTINGS
        from worker.scout import run_scout
        live.load(self.conn)
        prices.set_table(prices.embedded())
        orig = SETTINGS.__class__.has_key
        SETTINGS.__class__.has_key = lambda self, p: p == "deepseek"
        try:
            with replay.recorded() as rec:
                job = db.claim_job(self.conn, "test")
                run_scout(self.conn, job)
        finally:
            SETTINGS.__class__.has_key = orig
        return rec

    def _research_jobs(self, cid: str) -> int:
        return self.conn.execute("select count(*) as n from jobs where kind = 'research' and subject->>'candidate_id' = %s",
                                 (cid,)).fetchone()["n"]

    def test_scout_waits_for_signoff_and_queues_nothing(self):
        cand = self._candidate()
        rec = self._scout()
        self.assertEqual(rec.calls, ["scout"])
        c = self.conn.execute("select status, priority, signoff_at, signoff_announced_at, picked_at from candidates where id = %s",
                              (cand["id"],)).fetchone()
        self.assertEqual((c["status"], c["priority"]), ("awaiting_signoff", 3))
        self.assertIsNotNone(c["signoff_at"])
        self.assertIsNone(c["signoff_announced_at"], "the core narrates the wait with the deep dive's cost")
        self.assertIsNone(c["picked_at"])
        self.assertEqual(self._research_jobs(cand["id"]), 0, "no deep dive without the operator's sign-off")
        ev = self.conn.execute("select payload from events where topic = 'scout.verdict' and entity_id = %s",
                               (cand["id"],)).fetchone()
        self.assertTrue(ev["payload"]["signoff"])

    def test_scout_queues_research_when_signoff_is_off(self):
        self.conn.execute("insert into settings (key, value) values ('deep_dive_signoff', 'false')")
        cand = self._candidate()
        self._scout()
        c = self.conn.execute("select status from candidates where id = %s", (cand["id"],)).fetchone()
        self.assertEqual(c["status"], "picked")
        self.assertEqual(self._research_jobs(cand["id"]), 1)

    def _job(self, kind: str, priority: int) -> str:
        return self.conn.execute("insert into jobs (kind, subject, priority) values (%s, %s, %s) returning id::text",
                                 (kind, json.dumps({"tag": self.tag}), priority)).fetchone()["id"]

    def test_claim_skips_paused_kinds_and_other_kinds_flow(self):
        from worker import db
        research = self._job("research", 3)
        scout = self._job("scout", 1)
        self.conn.execute("""insert into settings (key, value) values ('pause_research', '{"paused": true, "by": "you"}')""")
        everything, held = db.paused(self.conn)
        self.assertFalse(everything)
        job = db.claim_job(self.conn, "test", skip=held)
        self.assertEqual(str(job["id"]), scout, "the scout flows while deep research is paused")
        self.assertIsNone(db.claim_job(self.conn, "test", skip=held), "the paused deep dive stays queued")
        self.assertEqual(self.conn.execute("select status from jobs where id = %s", (research,)).fetchone()["status"], "queued")
        self.conn.execute("""update settings set value = '{"paused": false, "by": "you"}' where key = 'pause_research'""")
        _, held = db.paused(self.conn)
        self.assertEqual(str(db.claim_job(self.conn, "test", skip=held)["id"]), research)

    def test_pause_everything_is_read(self):
        from worker import db
        self.conn.execute("""insert into settings (key, value) values ('pause_all', '{"paused": true, "by": "you"}')""")
        everything, _ = db.paused(self.conn)
        self.assertTrue(everything)


if __name__ == "__main__":
    unittest.main()
