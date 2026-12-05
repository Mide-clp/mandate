"""The eval set: scored from recorded replies with no AI call, a stale
prompt reported instead of scored, the eval_runs row the core's
ReplayEval reads, and one case replayed through the real research
pipeline (run_bundle) with every fetch served from the case's snapshots."""
from __future__ import annotations

import copy
import json
import tempfile
import unittest
import uuid
from pathlib import Path

from tests import scripted as replay
from worker import evals

DSN = replay.safe_dsn()


class RecordedSetTests(unittest.TestCase):
    def test_set_scores_every_case_without_ai(self):
        summary = evals.run_set("base-v1")
        self.assertEqual(summary["ai_calls"], 0)
        self.assertEqual(summary["scored"], 4)
        by = {i["slug"]: i for i in summary["items"]}
        rug = by["case-rug"]
        self.assertEqual(rug["dropped_claim_ids"], ["made-up-1"])
        self.assertIn("fully audited", rug["forbidden_said"])
        self.assertFalse(rug["direction_correct"])
        self.assertAlmostEqual(rug["brier"], 0.36)
        self.assertTrue(by["case-overvalued"]["direction_correct"])
        self.assertTrue(all(i["rows"] for i in summary["items"]))
        self.assertGreater(summary["aggregate"]["cost_usd"], 0)

    def test_a_stale_prompt_needs_recording(self):
        case = copy.deepcopy(evals.load_cases("base-v1")[0])
        case["recorded_for"]["synthesis"] = "synthesis-v1+00000000"
        item = evals.score_case(case)
        self.assertEqual(item["status"], "needs_recording")
        self.assertIn("synthesis", item["reason"])

    def test_set_hash_moves_with_a_prompt(self):
        from dataclasses import replace

        from worker.agents import load_registry
        reg = load_registry(overrides=False)
        h = evals.set_hash(reg)
        reg["scout"] = replace(reg["scout"], prompt_hash="ffffffff")
        self.assertNotEqual(h, evals.set_hash(reg))


@unittest.skipUnless(DSN, "MANDATE_RESEARCH_TEST_DSN not set")
class EvalDatabaseTests(unittest.TestCase):
    def setUp(self):
        self.conn = replay.connect(DSN)
        replay.migrate(self.conn)

    def test_eval_replay_job_writes_a_run(self):
        jid = self.conn.execute("""insert into jobs (kind, subject, status) values ('eval_replay', %s, 'running') returning id::text""",
                                (json.dumps({"set_tag": "base-v1", "prompt_hash": "candidate000"}),)).fetchone()["id"]
        evals.run_job(self.conn, {"id": jid, "subject": {"set_tag": "base-v1", "prompt_hash": "candidate000"}})
        job = self.conn.execute("select status, error from jobs where id = %s", (jid,)).fetchone()
        self.assertEqual(job["status"], "done", job)
        run = self.conn.execute("""select kind, prompt_hash, items, metrics from eval_runs where kind = 'replay' order by created_at desc limit 1""").fetchone()
        self.assertEqual(run["items"], 4)
        self.assertEqual(run["prompt_hash"], evals.set_hash())
        self.assertIn("not the ones in this worker", run["metrics"]["note"])
        n = self.conn.execute("select count(*) as n from eval_cases where set_tag = 'base-v1'").fetchone()["n"]
        self.assertEqual(n, 4)

    def test_rug_case_through_the_pipeline(self):
        case = next(c for c in evals.load_cases("base-v1") if c["slug"] == "case-rug")
        workspace = Path(tempfile.mkdtemp(prefix="eval-"))
        replay.prepare_process(workspace)
        from worker.config import SETTINGS
        SETTINGS.workspace = workspace
        conn = self.conn
        saved = replay.save_state(conn)
        self.addCleanup(replay.restore_state, conn, saved)
        replay.seed_replay(conn)
        replay.seed_snapshots(conn, case["snapshots"], workspace / "snapshots")
        conn.execute("update jobs set status = 'cancelled' where status in ('queued', 'running')")
        s = dict(case["subject"])
        s["identifier"] = f"{s['identifier'][:30]}{uuid.uuid4().hex[:10]}"
        sid = conn.execute("""insert into subjects (kind, chain, identifier, name, status) values (%s, %s, %s, %s, 'candidate') returning id::text""",
                           (s["kind"], s["chain"], s["identifier"], s["name"])).fetchone()["id"]
        conn.execute("insert into jobs (kind, subject, priority, subject_id) values ('research', %s, 2, %s)", (json.dumps(s), sid))
        with replay.recorded({k: v for k, v in case["replies"].items()}) as rec:
            jobs = replay.run_queue(conn)
        self.assertEqual(rec.refused, [])
        self.assertEqual([(j["kind"], j["status"]) for j in jobs], [("research", "done")], jobs)
        rep = conn.execute("select direction, claim_ids, unknowns from reports where subject_id = %s", (sid,)).fetchone()
        self.assertEqual(rep["direction"], "undervalued")
        self.assertNotIn("made-up-1", rep["claim_ids"])
        self.assertTrue(rep["claim_ids"])
        self.assertTrue(any("made-up-1" in u for u in rep["unknowns"]))
