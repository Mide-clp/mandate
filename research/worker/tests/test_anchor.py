"""Researching a coin again without drifting (worker.anchor): a changed
call or value that names no fact newer than the earlier research is
refused and the earlier report stands; a change that names one is kept.
The rule on its own first, then the final review end to end on recorded
replies (synthetic data; nothing reaches an AI service; needs a throwaway
Postgres, MANDATE_RESEARCH_TEST_DSN)."""
from __future__ import annotations

import copy
import json
import tempfile
import unittest
import uuid
from datetime import datetime, timezone
from pathlib import Path
from unittest import mock

from tests import scripted as replay

DSN = replay.safe_dsn()

OLD = {"claim_id": "project-1", "claim": "[Coin A] ships a working swap router.", "source_url": "https://example.org/docs",
       "retrieved_at": "2026-12-14T09:00:00Z", "published_at": "2026-08-02", "excerpt": "routes swaps across three venues"}
NEW = {"claim_id": "onchain-2", "claim": "Holders of [Coin A] fell to 640 on 13 Dec.", "source_url": "https://example.org/holders",
       "retrieved_at": "2026-12-14T09:00:00Z", "as_of": "2026-12-13", "excerpt": "640 holders"}
SEEN = {"claim_id": "social-1", "claim": "The team is anonymous.", "source_url": "https://example.org/team",
        "retrieved_at": "2026-12-14T09:00:00Z", "excerpt": "no named founders"}
UNDATED = {"claim_id": "narrative-3", "claim": "A rival router launched.", "source_url": "https://example.org/rival",
           "retrieved_at": "2026-12-14T09:05:00Z", "excerpt": "launch post"}
CLAIMS = {c["claim_id"]: c for c in (OLD, NEW, SEEN, UNDATED)}


def anchor_of(direction="neutral", target=2.0, invalidation="Holders fall below 1,000."):
    from worker import anchor
    return {"job_id": "j", "reason": "note_condition_broken", "since": datetime(2026, 12, 10, 12, tzinfo=timezone.utc),
            "known": anchor.marks(SEEN),
            "condition": {"condition": "Holders stay above 1,000", "limit": "1,000", "number_read": "640", "broke_on": "2026-12-13"},
            "previous": {"report_id": "r0", "date": "2026-12-10", "direction": direction, "benchmark": "BTC",
                         "base_price_target_usd": target, "invalidation": invalidation}}


def report_of(direction="neutral", target=2.0, invalidation="Holders fall below 1,000.", changes=()):
    return {"direction": direction, "benchmark": "BTC", "invalidation": invalidation, "changes_since_last": [dict(c) for c in changes],
            "scenarios": [{"name": "bear", "price_target_usd": 1.0}, {"name": "base", "price_target_usd": target}]}


class RuleTests(unittest.TestCase):
    def judge(self, report, **prev):
        from worker import anchor
        return anchor.judge(anchor_of(**prev), report, CLAIMS)

    def test_the_same_conclusions_are_nothing_changed(self):
        rep = report_of(target=2.1)  # 5% off the earlier target: the same value
        v = self.judge(rep)
        self.assertEqual((v["outcome"], v["changes"]), ("unchanged", []))
        self.assertEqual(v["condition"]["condition"], "Holders stay above 1,000")

    def test_a_changed_call_with_no_fact_is_refused(self):
        v = self.judge(report_of(direction="overvalued"))
        self.assertEqual(v["outcome"], "refused")
        self.assertIn("the call moved from neutral to overvalued", v["why"])
        self.assertIn("The research of 2026-12-10 stands", v["why"])

    def test_the_broken_condition_alone_does_not_carry_a_change(self):
        # the change points at nothing but the condition: no claim id, so no new fact
        v = self.judge(report_of(direction="overvalued", changes=[{"what": "call", "why": "The holders condition broke."}]))
        self.assertEqual(v["outcome"], "refused")

    def test_a_changed_call_that_cites_only_old_facts_is_refused(self):
        for cid in ("project-1", "social-1", "nobody-9"):  # published before, already recorded, not a claim
            v = self.judge(report_of(direction="overvalued", changes=[{"what": "call", "new_fact_claim_ids": [cid]}]))
            self.assertEqual(v["outcome"], "refused", cid)

    def test_a_changed_call_that_cites_a_new_fact_is_kept(self):
        rep = report_of(direction="overvalued", changes=[
            {"what": "call", "was": "neutral", "now": "overvalued", "new_fact_claim_ids": ["project-1", "onchain-2"], "why": "Holders left."},
            {"what": "fair_value", "new_fact_claim_ids": ["onchain-2"]}])  # no such change happened: dropped
        v = self.judge(rep)
        self.assertEqual(v["outcome"], "changed")
        self.assertEqual([(c["what"], c["was"], c["now"], c["benchmark"]) for c in v["changes"]], [("call", "neutral", "overvalued", "BTC")])
        self.assertEqual([f["claim_id"] for f in v["changes"][0]["facts"]], ["onchain-2"])
        self.assertEqual(v["changes"][0]["facts"][0]["claim"], NEW["claim"])
        self.assertEqual([c["what"] for c in rep["changes_since_last"]], ["call"])

    def test_a_fact_for_one_change_does_not_carry_another(self):
        v = self.judge(report_of(direction="overvalued", target=1.0, changes=[{"what": "call", "new_fact_claim_ids": ["onchain-2"]}]))
        self.assertEqual(v["outcome"], "refused")
        self.assertIn("price target moved from $2.00 to $1.00", v["why"])
        self.assertNotIn("the call moved", v["why"])

    def test_a_changed_value_needs_a_new_fact_too(self):
        self.assertEqual(self.judge(report_of(target=1.4))["outcome"], "refused")
        self.assertEqual(self.judge(report_of(target=None))["outcome"], "refused")  # the target was dropped
        v = self.judge(report_of(target=1.4, changes=[{"what": "fair_value", "new_fact_claim_ids": ["narrative-3"]}]))
        self.assertEqual((v["outcome"], v["changes"][0]["was"], v["changes"][0]["now"]), ("changed", "$2.00", "$1.40"))
        # no earlier target: there is nothing to carry over
        self.assertEqual(self.judge(report_of(target=1.4), target=None)["outcome"], "unchanged")

    def test_what_would_drop_the_call_carries_over(self):
        rep = report_of(invalidation="Fees halve.")
        v = self.judge(rep)
        self.assertEqual((v["outcome"], rep["invalidation"]), ("unchanged", "Holders fall below 1,000."))
        rep = report_of(invalidation="Fees halve.", changes=[{"what": "conditions", "new_fact_claim_ids": ["onchain-2"]}])
        v = self.judge(rep)
        self.assertEqual((v["outcome"], rep["invalidation"], v["changes"][0]["what"]), ("changed", "Fees halve.", "conditions"))

    def test_a_fact_dated_the_day_of_the_earlier_research_is_not_newer(self):
        from worker import anchor
        a = anchor_of()
        self.assertFalse(anchor.is_new({**NEW, "as_of": "2026-12-10"}, a))
        self.assertTrue(anchor.is_new({**NEW, "as_of": "2026-12-11"}, a))
        self.assertFalse(anchor.is_new({**UNDATED, "retrieved_at": "2026-12-10T11:00:00Z"}, a))
        self.assertFalse(anchor.is_new({**UNDATED, "retrieved_at": ""}, a))
        self.assertFalse(anchor.is_new(None, a))

    def test_only_a_re_research_is_anchored(self):
        from worker import anchor
        self.assertIsNone(anchor.load(object(), {"id": "x", "subject": {"trigger": "watchlist"}}, "s"))
        self.assertEqual(anchor.brief(None), {})
        self.assertEqual(anchor.lines(None), "")


@unittest.skipUnless(DSN, "MANDATE_RESEARCH_TEST_DSN not set")
class FinalReviewTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.workspace = Path(tempfile.mkdtemp(prefix="anchor-"))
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
        self.replies = json.loads((replay.FIXTURES / "replies.json").read_text())

    def tearDown(self):
        replay.restore_state(self.conn, self.saved)

    def _recorded(self, role: str) -> dict:
        r = self.replies[role]
        return json.loads((r[-1] if isinstance(r, list) else r)["choices"][0]["message"]["content"])

    def _final(self, edit) -> None:
        """Change what the recorded final review answers."""
        body = self._recorded("synthesis")
        edit(body)
        reply = copy.deepcopy(self.replies["synthesis"][-1] if isinstance(self.replies["synthesis"], list) else self.replies["synthesis"])
        reply["choices"][0]["message"]["content"] = json.dumps(body)
        self.replies["synthesis"] = reply

    def _again(self, previous_direction: str) -> tuple[str, str, str, str]:
        """A coin researched in August (previous_direction), researched again
        because a condition of its daily note broke, up to its final review."""
        from worker import db
        from worker.agents import load_registry
        from worker.schemas import RoleReport
        c, reg = self.conn, load_registry()
        tag = uuid.uuid4().hex[:10]
        subject = {"kind": "token", "chain": "solana", "identifier": f"coin-a-{tag}", "name": "[Coin A]"}
        sid = c.execute("""insert into subjects (kind, chain, identifier, name, status) values ('token', 'solana', %s, '[Coin A]', 'researched')
                           returning id::text""", (subject["identifier"],)).fetchone()["id"]
        old_job = c.execute("""insert into jobs (kind, subject, status, subject_id, created_at) values ('research', '{}', 'done', %s, '2026-08-01')
                               returning id::text""", (sid,)).fetchone()["id"]
        old_full = {"direction": previous_direction, "benchmark": "SOL", "invalidation": "Fees fall by half.",
                    "scenarios": [{"name": "base", "probability": 0.5, "price_target_usd": None}], "claims": []}
        old_run = c.execute("""insert into runs (id, job_id, status, model, prompt_version, subject_id, report)
                               values (gen_random_uuid(), %s, 'done', 'm', 'p', %s, %s) returning id::text""",
                            (old_job, sid, json.dumps(old_full))).fetchone()["id"]
        old_report = c.execute("""insert into reports (subject_id, run_id, direction, confidence, created_at)
                                  values (%s, %s, %s, 0.5, '2026-08-01') returning id::text""", (sid, old_run, previous_direction)).fetchone()["id"]
        jid = c.execute("insert into jobs (kind, subject, priority, subject_id) values ('research', %s, 2, %s) returning id::text",
                        (json.dumps({**subject, "trigger": "rerearch", "reason": "note_condition_broken"}), sid)).fetchone()["id"]
        c.execute("insert into rerearch_log (subject_id, job_id, reason, detail) values (%s, %s, 'note_condition_broken', %s)",
                  (sid, jid, json.dumps({"condition_id": 7, "sentence": "Holders stay above 1,000", "limit": "1,000", "reading": "640",
                                         "broke_at": "2026-12-13T11:00:00Z"})))
        bundle = db.start_bundle(c, sid, jid, 6, {n: reg[n].agent_version for n in reg})
        for role in ("project", "social", "narrative"):
            run = db.start_run(c, jid, "deepseek-flash", reg[role].agent_version, sid, bundle_id=bundle, role=role, provider="deepseek", loop="native")
            out = RoleReport.model_validate(self._recorded(role)).model_dump()
            db.finish_run(c, run, None, "done", [], 9, out, None)
            db.record_evidence(c, run, subject, [x for x in out["claims"] if x["component"] in reg[role].components], sid, role=role)
        crun = db.start_run(c, jid, "deepseek-flash", reg["contrarian"].agent_version, sid, bundle_id=bundle, role="contrarian",
                            provider="deepseek", loop="native")
        db.finish_run(c, crun, None, "done", [], 5, self._recorded("contrarian"), None)
        db.finish_bundle(c, bundle, "failed", "stopped before the final review", failed_at="synthesis")
        c.execute("update jobs set status = 'failed', finished_at = now() where id = %s", (jid,))
        c.execute("insert into jobs (kind, subject, priority, subject_id) values ('synthesis', %s, 2, %s)",
                  (json.dumps({"bundle_id": bundle, "name": "[Coin A]", "trigger": "retry"}), sid))
        c.execute("update run_bundles set status = 'queued', error = null, finished_at = null where id = %s", (bundle,))
        return sid, jid, bundle, old_report

    def _run(self) -> dict:
        from worker import pipeline
        seen: list[dict] = []
        real = pipeline.complete

        def spy(choice, system, user, **kw):
            seen.append(json.loads(user))
            return real(choice, system, user, **kw)

        with mock.patch.object(pipeline, "complete", spy), replay.recorded(self.replies) as rec:
            replay.run_queue(self.conn)
        self.assertEqual((rec.refused, rec.calls), ([], ["synthesis"]))
        return seen[0]

    def _log(self, jid: str) -> dict:
        return self.conn.execute("select outcome, outcome_detail, finished_at from rerearch_log where job_id = %s", (jid,)).fetchone()

    def test_an_unsupported_change_is_refused_and_the_earlier_report_stands(self):
        # the earlier research called it neutral; the new one says undervalued and names no new fact
        sid, jid, bundle, old_report = self._again("neutral")
        sent = self._run()
        self.assertEqual(sent["previous_research"]["direction"], "neutral")
        self.assertEqual(sent["previous_research"]["date"], "2026-08-01")
        self.assertEqual(sent["broken_condition"], {"condition": "Holders stay above 1,000", "limit": "1,000", "number_read": "640",
                                                    "broke_on": "2026-12-13"})
        self.assertIn("it is not a verdict", sent["carry_over_rule"])
        self.assertIn('a condition of its daily note broke: "Holders stay above 1,000" (limit 1,000); the number read was 640', sent["why_now"])
        self.assertIn("the old call stands", sent["why_now"])

        reports = self.conn.execute("select id::text from reports where subject_id = %s", (sid,)).fetchall()
        self.assertEqual([r["id"] for r in reports], [old_report])  # no new report
        log = self._log(jid)
        self.assertEqual(log["outcome"], "refused")
        self.assertIsNotNone(log["finished_at"])
        self.assertIn("the call moved from neutral to undervalued", log["outcome_detail"]["why"])
        self.assertIsNone(log["outcome_detail"]["report_id"])
        self.assertEqual(log["outcome_detail"]["condition"]["condition"], "Holders stay above 1,000")
        # the deep dive ended; nothing is left failed or queued, and no thesis is built from the refused report
        b = self.conn.execute("select status from run_bundles where id = %s", (bundle,)).fetchone()
        self.assertEqual(b["status"], "done")
        self.assertIsNone(self.conn.execute("select 1 from jobs where subject_id = %s and kind = 'thesis_build'", (sid,)).fetchone())
        draft = self.conn.execute("""select report from runs where bundle_id = %s and role = 'synthesis' order by started_at desc limit 1""",
                                  (bundle,)).fetchone()["report"]
        self.assertEqual(draft["anchor_check"]["outcome"], "refused")

    def test_a_change_resting_on_a_new_fact_is_kept(self):
        sid, jid, bundle, old_report = self._again("neutral")
        self._final(lambda body: body.update(changes_since_last=[
            {"what": "call", "was": "neutral", "now": "undervalued", "new_fact_claim_ids": ["project-1"],
             "why": "The router now has 4,100 monthly users."}]))
        self._run()
        new = self.conn.execute("select id::text, direction from reports where subject_id = %s and id <> %s", (sid, old_report)).fetchall()
        self.assertEqual([r["direction"] for r in new], ["undervalued"])
        log = self._log(jid)
        self.assertEqual(log["outcome"], "changed")
        self.assertEqual(log["outcome_detail"]["report_id"], new[0]["id"])
        ch = log["outcome_detail"]["changes"]
        self.assertEqual([(x["what"], x["was"], x["now"], x["benchmark"]) for x in ch], [("call", "neutral", "undervalued", "SOL")])
        self.assertEqual(ch[0]["facts"][0]["claim"], "The protocol ships a working swap router.")

    def test_the_same_call_is_nothing_changed_and_its_condition_carries_over(self):
        sid, jid, bundle, old_report = self._again("undervalued")
        self._run()
        new = self.conn.execute("""select r.id::text, u.report from reports r join runs u on u.id = r.run_id
                                   where r.subject_id = %s and r.id <> %s""", (sid, old_report)).fetchall()
        self.assertEqual(len(new), 1)
        # the recorded review wrote "Users fall by half."; nothing new supports another, so the earlier one stays
        self.assertEqual(new[0]["report"]["invalidation"], "Fees fall by half.")
        self.assertEqual(new[0]["report"]["changes_since_last"], [])
        log = self._log(jid)
        self.assertEqual((log["outcome"], log["outcome_detail"]["changes"]), ("unchanged", []))

    def test_a_first_deep_dive_is_not_anchored(self):
        from worker import anchor
        sid, jid, bundle, old_report = self._again("neutral")
        job = dict(self.conn.execute("select * from jobs where id = %s", (jid,)).fetchone())
        self.assertEqual(anchor.load(self.conn, job, sid)["previous"]["report_id"], old_report)
        self.conn.execute("delete from retro_outcomes where report_id = %s", (old_report,))
        self.conn.execute("delete from reports where id = %s", (old_report,))
        self.assertIsNone(anchor.load(self.conn, job, sid))


if __name__ == "__main__":
    unittest.main()
