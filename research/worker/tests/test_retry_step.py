"""Try this step again: the final review queued again from the console (core
api/retry.go queues a synthesis job and marks the bundle queued). On the
Rhea Dex shape (run 0faf121a, 11 Oct 2026: project, social and market story
finished, the wallet researcher skipped on NEAR, the devil's advocate
finished, the final review failed on a schema error) the retry must read
the stored role reports and evidence and make exactly one model call: the
final review. Synthetic data, recorded replies; nothing reaches an AI
service. Needs a throwaway Postgres (MANDATE_RESEARCH_TEST_DSN, never Mandate)."""
from __future__ import annotations

import json
import tempfile
import unittest
import uuid
from pathlib import Path
from unittest import mock

from tests import scripted as replay

DSN = replay.safe_dsn()


def _recorded(role: str) -> dict:
    replies = json.loads((replay.FIXTURES / "replies.json").read_text())[role]
    final = replies[-1] if isinstance(replies, list) else replies
    return json.loads(final["choices"][0]["message"]["content"])


@unittest.skipUnless(DSN, "MANDATE_RESEARCH_TEST_DSN not set")
class SynthesisRetryTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.workspace = Path(tempfile.mkdtemp(prefix="retry-step-"))
        replay.prepare_process(cls.workspace)
        from worker.config import SETTINGS
        SETTINGS.workspace = cls.workspace
        cls.conn = replay.connect(DSN)
        replay.migrate(cls.conn)

    def setUp(self):
        from worker.config import SETTINGS
        SETTINGS.workspace = self.workspace
        self.saved = replay.save_state(self.conn)
        replay.seed_replay(self.conn)
        self.conn.execute("update jobs set status = 'cancelled' where status in ('queued', 'running')")

    def tearDown(self):
        replay.restore_state(self.conn, self.saved)

    def _rhea_shape(self) -> tuple[str, str, str, dict]:
        """A failed deep dive in the Rhea Dex shape, with a final review job queued again the way the core queues it."""
        from worker import db
        from worker.agents import load_registry
        from worker.schemas import RoleReport
        reg = load_registry()
        tag = uuid.uuid4().hex[:10]
        subject = {"kind": "protocol", "chain": "near", "identifier": f"rhea-like-{tag}", "name": "Example Near Dex"}
        sid = self.conn.execute("""insert into subjects (kind, chain, identifier, name, status) values ('protocol', 'near', %s, %s, 'scouted')
                                   returning id::text""", (subject["identifier"], subject["name"])).fetchone()["id"]
        jid = self.conn.execute("insert into jobs (kind, subject, priority, subject_id) values ('research', %s, 2, %s) returning id::text",
                                (json.dumps(subject), sid)).fetchone()["id"]
        bundle = db.start_bundle(self.conn, sid, jid, 6, {n: reg[n].agent_version for n in reg})
        db.record_skipped_run(self.conn, jid, bundle, sid, "onchain", reg["onchain"].agent_version,
                              "skipped: none of the data this role needs (holders, pairs, authorities) is available: chain near is not covered")
        stored = {}
        for role in ("project", "social", "narrative"):
            run = db.start_run(self.conn, jid, "deepseek-flash", reg[role].agent_version, sid, bundle_id=bundle, role=role,
                               provider="deepseek", loop="native")
            out = RoleReport.model_validate(_recorded(role)).model_dump()
            db.finish_run(self.conn, run, None, "done", [], 9, out, None)
            db.record_evidence(self.conn, run, subject, [c for c in out["claims"] if c["component"] in reg[role].components], sid, role=role)
            stored[role] = out
        crun = db.start_run(self.conn, jid, "deepseek-flash", reg["contrarian"].agent_version, sid, bundle_id=bundle, role="contrarian",
                            provider="deepseek", loop="native")
        db.finish_run(self.conn, crun, None, "done", [], 5, _recorded("contrarian"), None)
        srun = db.start_run(self.conn, jid, "deepseek-v4-pro", reg["synthesis"].agent_version, sid, bundle_id=bundle, role="synthesis",
                            provider="deepseek", loop="single_shot")
        err = "ValidationError: 4 validation errors for Report\nscenarios.0.assumption\n  Field required"
        db.finish_run(self.conn, srun, None, "failed", [], 1, None, err)
        db.finish_bundle(self.conn, bundle, "failed", err, failed_at="synthesis")
        self.conn.execute("update jobs set status = 'failed', finished_at = now(), error = %s where id = %s", (err, jid))
        # what POST /api/bundles/{id}/retry {step: synthesis} writes
        retry = self.conn.execute(
            """insert into jobs (kind, subject, priority, subject_id) values ('synthesis', %s, 2, %s) returning id::text""",
            (json.dumps({"bundle_id": bundle, "name": subject["name"], "trigger": "retry"}), sid)).fetchone()["id"]
        self.conn.execute("update run_bundles set status = 'queued', error = 'queued again by you: the final review', finished_at = null where id = %s",
                          (bundle,))
        return jid, bundle, retry, stored

    def test_final_review_retry_reads_the_stored_work_and_makes_one_call(self):
        from worker import pipeline
        jid, bundle, retry, stored = self._rhea_shape()
        runs_before = {r["role"]: r["n"] for r in self.conn.execute(
            "select role, count(*) as n from runs where bundle_id = %s group by role", (bundle,)).fetchall()}
        seen: list[dict] = []
        real = pipeline.complete

        def spy(choice, system, user, **kw):
            seen.append(json.loads(user))
            return real(choice, system, user, **kw)

        with mock.patch.object(pipeline, "complete", spy), replay.recorded() as rec:
            jobs = replay.run_queue(self.conn)
        self.assertEqual(rec.refused, [])
        self.assertEqual(rec.calls, ["synthesis"])  # exactly one model call, the final review
        self.assertEqual(len(seen), 1)
        self.assertEqual([(j["id"], j["kind"], j["status"]) for j in jobs], [(retry, "synthesis", "done")], jobs)

        # it read what the researchers and the devil's advocate stored, and named the skipped role
        sent = seen[0]
        self.assertEqual(sorted(sent["role_reports"]), ["narrative", "project", "social"])
        self.assertEqual(sent["role_reports"]["project"]["summary"], stored["project"]["summary"])
        self.assertEqual(sent["role_reports"]["project"]["claims_ids"], [c["claim_id"] for c in stored["project"]["claims"]])
        self.assertIsNotNone(sent["contrarian"])
        self.assertIn("onchain", sent["skipped_roles"])
        ids = {c["claim_id"] for c in sent["bundle_claims"]}
        self.assertTrue({"project-1", "social-1", "narrative-1"} <= ids, ids)

        # no researcher ran again: one new run, the final review
        runs_after = {r["role"]: r["n"] for r in self.conn.execute(
            "select role, count(*) as n from runs where bundle_id = %s group by role", (bundle,)).fetchall()}
        self.assertEqual({k: runs_after[k] - runs_before.get(k, 0) for k in runs_after}, {
            "onchain": 0, "project": 0, "social": 0, "narrative": 0, "contrarian": 0, "synthesis": 1})
        ledger = self.conn.execute("select kind from cost_ledger where job_id = %s", (retry,)).fetchall()
        self.assertEqual([r["kind"] for r in ledger], ["synthesis"])

        # the deep dive is done with a report, and its own job is no longer failed
        b = self.conn.execute("select status, error from run_bundles where id = %s", (bundle,)).fetchone()
        self.assertEqual((b["status"], b["error"]), ("done", None))
        self.assertIsNotNone(self.conn.execute("select 1 from reports where bundle_id = %s", (bundle,)).fetchone())
        j = self.conn.execute("select status, error, run_id::text from jobs where id = %s", (jid,)).fetchone()
        self.assertEqual((j["status"], j["error"]), ("done", None))
        self.assertIsNotNone(j["run_id"])

    def test_a_retry_that_fails_again_leaves_the_deep_dive_job_failed(self):
        from worker import pipeline
        from worker.oneshot import OneShotError
        jid, bundle, retry, _ = self._rhea_shape()
        calls: list[int] = []

        def broken(*a, **kw):
            calls.append(1)
            raise OneShotError("api.deepseek.com 400: Prompt must contain the word json")

        with mock.patch.object(pipeline, "complete", broken), replay.recorded() as rec:
            jobs = replay.run_queue(self.conn)
        self.assertEqual(rec.calls, [])
        self.assertEqual(len(calls), 1)  # a refused call is not tried twice
        self.assertEqual([(j["id"], j["status"]) for j in jobs], [(retry, "failed")])
        self.assertEqual(self.conn.execute("select status from run_bundles where id = %s", (bundle,)).fetchone()["status"], "failed")
        self.assertEqual(self.conn.execute("select status from jobs where id = %s", (jid,)).fetchone()["status"], "failed")


if __name__ == "__main__":
    unittest.main()
