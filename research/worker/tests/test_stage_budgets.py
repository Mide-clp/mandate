"""A daily AI budget per stage, worker side (migration 0033). Before every
claim the worker skips a stage that reached its own budget, like a paused
stage, while the others flow; the daily cap stays the ceiling but counts
each stage only up to its own budget, so deep research running over never
starves scouting; a new deep dive needs what one usually costs left. The
12 Oct day is the case: deep dives $2.06 against a $1.70 research budget,
scouting $0.01 of $0.10, daily cap $2.00. Synthetic data; nothing reaches an
AI service. The database tests need a throwaway Postgres (MANDATE_RESEARCH_TEST_DSN,
never Mandate)."""
from __future__ import annotations

import json
import tempfile
import unittest
import uuid
from datetime import datetime, timezone
from pathlib import Path

from tests import scripted as replay

DSN = replay.safe_dsn()

DAY = {"scout": 0.10, "research": 1.70, "portfolio": 0.20}
RESEARCH = frozenset({"research", "research_single", "synthesis"})


class DecideTests(unittest.TestCase):
    def test_research_at_its_budget_does_not_block_scouting(self):
        from worker.budgets import decide
        d = decide(2.00, DAY, {"research": 2.06, "scout": 0.0102}, 0.0, deep_dive_need=0.13, session_need=0.10)
        self.assertEqual(d.skip, RESEARCH, "every research kind waits; scouting and portfolio flow")
        self.assertEqual(d.reached, ("research",))
        self.assertAlmostEqual(d.counted, 1.7102, places=6, msg="research counts only up to its own $1.70")
        self.assertFalse(d.at_cap, "the overspend of a running deep dive never uses scouting's allowance")
        self.assertFalse(d.over)

    def test_the_daily_cap_is_still_the_ceiling(self):
        from worker.budgets import decide
        # outside the stages (a retro, a workflow step) counts in full
        d = decide(2.00, DAY, {"research": 1.0, "scout": 0.1, "portfolio": 0.2}, 0.7)
        self.assertTrue(d.at_cap)
        # a stage with no budget of its own counts in full too
        d = decide(2.00, {"scout": 0.10}, {"research": 2.5}, 0.0)
        self.assertTrue(d.at_cap)
        self.assertEqual(d.skip, frozenset(), "no stage reached its own budget; the cap stops everything instead")

    def test_over_allocated_budgets_let_the_cap_win(self):
        from worker.budgets import decide
        d = decide(2.00, {"scout": 1.0, "research": 2.0, "portfolio": 0.5}, {"research": 1.2, "scout": 0.8}, 0.0, deep_dive_need=0.13)
        self.assertTrue(d.over)
        self.assertTrue(d.at_cap, "$2.00 counted: the cap wins over the $1.50 stage budgets still have")
        d = decide(2.00, {"scout": 1.0, "research": 2.0}, {"research": 1.0, "scout": 0.95}, 0.0, deep_dive_need=0.13)
        self.assertFalse(d.at_cap)
        self.assertIn("research", d.skip, "$0.05 under the cap is too little for a $0.13 deep dive")

    def test_headroom_rule(self):
        from worker.budgets import decide
        d = decide(2.00, DAY, {"research": 1.62}, 0.0, deep_dive_need=0.13, session_need=0.10)
        self.assertEqual(d.skip, RESEARCH, "$0.08 left: no new deep dive, no new session")
        d = decide(2.00, DAY, {"research": 1.55}, 0.0, deep_dive_need=0.13, session_need=0.10)
        self.assertEqual(d.skip, frozenset(), "$0.15 left covers both")
        d = decide(2.00, DAY, {"research": 1.60}, 0.0, deep_dive_need=0.13, session_need=0.10)
        self.assertEqual(d.skip, frozenset({"research"}), "$0.10 left: a final review fits, a deep dive does not")
        # never more than the whole budget: one deep dive on an untouched budget
        d = decide(2.00, DAY, {}, 0.0, deep_dive_need=6.0, session_need=0.10)
        self.assertEqual(d.skip, frozenset())
        d = decide(2.00, DAY, {"research": 0.01}, 0.0, deep_dive_need=6.0, session_need=0.10)
        self.assertEqual(d.skip, frozenset({"research"}))

    def test_share_for_the_tier_gates(self):
        from worker.budgets import decide
        d = decide(2.00, DAY, {"research": 2.06, "scout": 0.01}, 0.0)
        self.assertAlmostEqual(d.share_for("scout"), 0.9)
        self.assertEqual(d.share_for("research"), 0.0)
        self.assertIsNone(d.share_for("retro"), "a kind with no stage uses the day's share")

    def test_live_counts_the_cap_on_counted_spend(self):
        from worker import live
        from worker.budgets import decide
        lv = live.Live(daily_budget_usd=2.0, spent_today=2.0702)
        self.assertEqual(lv.over_budget(), "daily", "without stage budgets every ledger row counts")
        lv.budget = decide(2.00, DAY, {"research": 2.06, "scout": 0.0102}, 0.0)
        self.assertIsNone(lv.over_budget())
        self.assertGreater(lv.share_left(), 0.0, "a scout job still finds a model tier")
        lv.job_share = 0.9
        self.assertEqual(lv.share_left(), 0.9)


@unittest.skipUnless(DSN, "MANDATE_RESEARCH_TEST_DSN not set")
class DatabaseTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.workspace = Path(tempfile.mkdtemp(prefix="budgets-worker-"))
        replay.prepare_process(cls.workspace)
        from worker.config import SETTINGS
        SETTINGS.workspace = cls.workspace
        cls.conn = replay.connect(DSN)
        replay.migrate(cls.conn)

    def setUp(self):
        self.saved = replay.save_state(self.conn)
        replay.seed_replay(self.conn)
        self.conn.execute("update budgets set daily_usd = 2, per_session_usd = 0.10, per_bundle_usd = 0.40, at_cap = 'wait' where id = 1")
        self._clean()
        for stage, usd in DAY.items():
            self.conn.execute("insert into settings (key, value) values (%s, %s)", (f"budget_{stage}", json.dumps({"usd": usd, "by": "you"})))
        self.tag = uuid.uuid4().hex[:10]

    def tearDown(self):
        self._clean()
        replay.restore_state(self.conn, self.saved)

    def _clean(self):
        self.conn.execute("update jobs set status = 'cancelled' where status in ('queued', 'running')")
        self.conn.execute("delete from settings where key like 'budget!_%' escape '!' or key like 'pause!_%' escape '!'")
        self.conn.execute("delete from cost_ledger where day_utc >= (now() at time zone 'UTC')::date - 1")
        self.conn.execute("delete from events where topic = 'controls.budget'")

    def _job(self, kind: str, priority: int, status: str = "queued") -> str:
        return self.conn.execute("insert into jobs (kind, subject, priority, status) values (%s, %s, %s, %s) returning id::text",
                                 (kind, json.dumps({"tag": self.tag}), priority, status)).fetchone()["id"]

    def _spend(self, kind: str, usd: float, *, estimate: bool = False) -> None:
        job = self._job(kind, 1, "done")
        if estimate:
            self.conn.execute("""insert into cost_ledger (job_id, kind, provider, model, called_at, usage_raw, unpriced_reason, estimated_usd)
                                 values (%s, 'other', 'deepseek', 'm', now(), '{}', 'no_price_row', %s)""", (job, usd))
        else:
            self.conn.execute("""insert into cost_ledger (job_id, kind, provider, model, called_at, usage_raw, cost_usd)
                                 values (%s, 'other', 'deepseek', 'm', now(), '{}', %s)""", (job, usd))

    def _claim(self):
        from worker import db, live
        current = live.load(self.conn)
        self.assertIsNone(current.over_budget())
        _, held = db.paused(self.conn)
        return current, db.claim_job(self.conn, "test", skip=held | current.budget.skip)

    def test_research_capped_does_not_block_scout(self):
        self._spend("research", 2.06)
        self._spend("scout", 0.006)
        self._spend("scout", 0.004, estimate=True)
        research = self._job("research", 3)
        scout = self._job("scout", 1)
        current, job = self._claim()
        self.assertAlmostEqual(current.budget.spent["scout"], 0.01, places=6, msg="an unpriced call counts its estimate")
        self.assertEqual(str(job["id"]), scout, "the scout flows while deep research waits for its budget")
        from worker import db
        self.assertIsNone(db.claim_job(self.conn, "test", skip=current.budget.skip))
        self.assertEqual(self.conn.execute("select status from jobs where id = %s", (research,)).fetchone()["status"], "queued")

    def test_scout_at_budget_waits_and_research_flows(self):
        self._spend("scout", 0.1004)
        scout = self._job("scout", 3)
        research = self._job("research", 1)
        current, job = self._claim()
        self.assertEqual(str(job["id"]), research)
        self.assertEqual(self.conn.execute("select status from jobs where id = %s", (scout,)).fetchone()["status"], "queued")

    def test_overall_cap_is_the_ceiling(self):
        from worker import live
        self._spend("retro", 1.0)
        self._spend("research", 0.7)
        self._spend("scout", 0.1)
        self._spend("portfolio", 0.2)
        self.assertEqual(live.load(self.conn).over_budget(), "daily")

    def test_headroom_uses_the_typical_deep_dive(self):
        from worker import budgets, live
        # more than half of the recent finished deep dives cost $0.13, whatever earlier tests left
        others = self.conn.execute("""select count(*) as n from run_bundles where status = 'done' and cost_usd is not null
                                      and finished_at > now() - interval '14 days'""").fetchone()["n"]
        for _ in range(int(others) + 5):
            job = self._job("research", 1, "done")
            self.conn.execute("""insert into run_bundles (job_id, budget_usd, versions, status, cost_usd, finished_at)
                                 values (%s, 0.4, '{}', 'done', 0.13, now())""", (job,))
        self.addCleanup(lambda: self.conn.execute("delete from run_bundles where job_id in (select id from jobs where subject->>'tag' = %s)", (self.tag,)))
        self.assertAlmostEqual(budgets.deep_dive_need(self.conn, 0.4), 0.13, places=6)
        self._spend("research", 1.62)
        current = live.load(self.conn)
        self.assertIn("research", current.budget.skip)

    def test_tape_line_once_per_stage_per_day_and_stop_pauses(self):
        from worker import budgets, live
        self._spend("scout", 0.12)
        current = live.load(self.conn)
        self.assertEqual(budgets.announce(self.conn, current.budget, "wait"), ["scout"])
        self.assertEqual(budgets.announce(self.conn, current.budget, "wait"), [], "once per stage per budget day")
        ev = self.conn.execute("select actor, verb, entity, payload from events where topic = 'controls.budget'").fetchone()
        self.assertEqual((ev["actor"], ev["verb"], ev["entity"]), ("Budget", "paused", "controls"))
        self.assertEqual(ev["payload"]["reason"], "budget")
        self.assertEqual(ev["payload"]["budget_usd"], 0.1)
        resets = datetime.fromisoformat(ev["payload"]["resets_at"].replace("Z", "+00:00"))
        self.assertEqual((resets.hour, resets.minute), (0, 0))
        self.assertGreater(resets, datetime.now(timezone.utc))
        self.assertIsNone(self.conn.execute("select 1 from settings where key = 'pause_scout'").fetchone(), "wait never pauses")

        self.conn.execute("delete from events where topic = 'controls.budget'")
        budgets.announce(self.conn, current.budget, "stop")
        p = self.conn.execute("select value from settings where key = 'pause_scout'").fetchone()["value"]
        self.assertEqual((p["paused"], p["by"]), (True, "mandate"))
        a = self.conn.execute("select actor from settings_audit where area = 'pause' and key = 'pause_scout' order by id desc limit 1").fetchone()
        self.assertEqual(a["actor"], "mandate")


if __name__ == "__main__":
    unittest.main()
