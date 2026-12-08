"""The Scout's labels and thesis (scout v3, 12 Oct 2026): the same single call returns a label set and a one-line
"why this could matter", saved on the find; its labels replace the rule labels the core derived and reach the asset.
Synthetic data; every model reply is recorded, nothing reaches an AI service. The database tests need a throwaway
Postgres (MANDATE_RESEARCH_TEST_DSN, never Mandate)."""
from __future__ import annotations

import copy
import json
import tempfile
import unittest
import uuid
from pathlib import Path

from tests import scripted as replay

DSN = replay.safe_dsn()

BASE = {"priority": 1, "attention": 1, "value": 1, "category": "defi", "one_line": "A small lending market.",
        "why": ["Some deposits"], "confidence": 0.4}


class SchemaTests(unittest.TestCase):
    def test_labels_and_thesis_validate_and_clean(self):
        from worker.schemas import ScoutVerdict
        v = ScoutVerdict.model_validate(BASE | {"labels": ["defi", "Protocol", "Made Up", "PROTOCOL", "AI", "Meme", "RWA"],
                                                "thesis": "  Deposits doubled in a week.  "})
        self.assertEqual(v.labels, ["Meme", "Protocol", "DeFi", "AI"], "known only, once, taxonomy order, at most four")
        self.assertEqual(v.thesis, "Deposits doubled in a week.")

    def test_a_near_miss_category_is_kept_not_failed(self):
        # a near-miss category must not fail with "category Input should be 'defi', ... [input_value='gaming']"
        from worker.schemas import ScoutVerdict
        v = ScoutVerdict.model_validate(BASE | {"category": "Gaming", "labels": ["Protocol"]})
        self.assertEqual(v.category, "consumer")
        self.assertEqual(v.labels, ["Protocol", "Gaming"], "the near miss is kept as the label it names")
        self.assertEqual(ScoutVerdict.model_validate(BASE | {"category": " Infrastructure "}).category, "infra")
        self.assertEqual(ScoutVerdict.model_validate(BASE | {"category": "something new"}).category, "other")
        full = ScoutVerdict.model_validate(BASE | {"category": "gaming", "labels": ["Meme", "Protocol", "DeFi", "AI"]})
        self.assertEqual(full.labels, ["Meme", "Protocol", "DeFi", "AI"], "never more than four labels")

    def test_a_missing_or_odd_confidence_is_kept_not_failed(self):
        # a missing confidence must not fail with "confidence Field required"
        from worker.schemas import MISSING_CONFIDENCE, ScoutVerdict
        no_conf = {k: v for k, v in BASE.items() if k != "confidence"}
        self.assertEqual(ScoutVerdict.model_validate(no_conf).confidence, MISSING_CONFIDENCE)
        self.assertAlmostEqual(ScoutVerdict.model_validate(BASE | {"confidence": 70}).confidence, 0.7)
        self.assertEqual(ScoutVerdict.model_validate(BASE | {"confidence": "high"}).confidence, MISSING_CONFIDENCE)
        self.assertEqual(ScoutVerdict.model_validate(BASE | {"confidence": -2}).confidence, 0.0)

    def test_a_v2_answer_still_validates(self):
        from worker.schemas import ScoutVerdict
        v = ScoutVerdict.model_validate(BASE)
        self.assertEqual((v.labels, v.thesis), ([], ""))
        v = ScoutVerdict.model_validate(BASE | {"labels": "Meme", "thesis": None})
        self.assertEqual((v.labels, v.thesis), ([], ""), "a wrong shape is dropped, never a failed verdict")

    def test_thesis_is_one_short_line(self):
        from worker.schemas import THESIS_CHARS, ScoutVerdict
        v = ScoutVerdict.model_validate(BASE | {"thesis": "x" * 500})
        self.assertLessEqual(len(v.thesis), THESIS_CHARS)

    def test_the_model_is_shown_the_labels(self):
        from worker.schemas import LABELS, json_schema
        s = json.dumps(json_schema("ScoutVerdict"))
        for label in LABELS:
            self.assertIn(f'"{label}"', s)
        self.assertIn('"thesis"', s)
        self.assertEqual(len(LABELS), 13)

    def test_labels_match_the_core(self):
        core = (Path(__file__).resolve().parents[2] / "core" / "internal" / "labels" / "labels.go").read_text()
        from worker.schemas import LABELS
        for label in LABELS:
            self.assertIn(f'"{label}"', core, f"{label} is not a core label")

    def test_merged_labels(self):
        from worker.scout import merged_labels
        self.assertEqual(merged_labels(["Meme"], ["Project", "AI"]), ["Project", "AI"], "the Scout's replace the rules'")
        self.assertEqual(merged_labels(["Meme", "AI"], []), ["Meme", "AI"], "no Scout labels keep the rules'")
        self.assertEqual(merged_labels(None, []), [])

    def test_the_prompt_asks_for_both(self):
        from worker.agents import load_registry
        spec = load_registry(overrides=False)["scout"]
        self.assertIn('"labels"', spec.system_prompt)
        self.assertIn('"thesis"', spec.system_prompt)
        self.assertTrue(spec.agent_version.startswith("scout-v5+"))


@unittest.skipUnless(DSN, "MANDATE_RESEARCH_TEST_DSN not set")
class DatabaseTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.workspace = Path(tempfile.mkdtemp(prefix="scout-labels-"))
        replay.prepare_process(cls.workspace)
        from worker.config import SETTINGS
        SETTINGS.workspace = cls.workspace
        cls.conn = replay.connect(DSN)
        replay.migrate(cls.conn)

    def setUp(self):
        self.saved = replay.save_state(self.conn)
        replay.seed_replay(self.conn)
        self.conn.execute("update jobs set status = 'cancelled' where status in ('queued', 'running')")
        self.tag = uuid.uuid4().hex[:10]

    def tearDown(self):
        self.conn.execute("update jobs set status = 'cancelled' where status in ('queued', 'running')")
        replay.restore_state(self.conn, self.saved)

    def _candidate(self) -> dict:
        sid = self.conn.execute("""insert into subjects (kind, chain, identifier, name, status) values ('token', 'solana', %s, 'Glowpup', 'candidate')
                                   returning id::text""", (f"MINT{self.tag}",)).fetchone()["id"]
        cid = self.conn.execute(
            """insert into candidates (chain, identifier, name, feed, kind, status, subject_id, gate_passed, labels, reason)
               values ('solana', %s, 'Glowpup', 'dexscreener', 'token', 'gated', %s, true, '{Meme}', 'Paid DexScreener profile')
               returning id::text""", (f"MINT{self.tag}", sid)).fetchone()["id"]
        self.conn.execute("""insert into jobs (kind, subject, priority, subject_id) values ('scout', %s, 1, %s)""",
                          (json.dumps({"candidate_id": cid, "kind": "token", "chain": "solana", "identifier": f"MINT{self.tag}",
                                       "name": "Glowpup"}), sid))
        return {"id": cid, "subject_id": sid}

    def _scout(self, verdict: dict):
        from worker import db, live, prices
        from worker.config import SETTINGS
        from worker.scout import run_scout
        replies = json.loads((replay.FIXTURES / "replies.json").read_text())
        reply = copy.deepcopy(replies["scout"])
        reply["choices"][0]["message"]["content"] = json.dumps(verdict)
        live.load(self.conn)
        prices.set_table(prices.embedded())
        orig = SETTINGS.__class__.has_key
        SETTINGS.__class__.has_key = lambda self, p: p == "deepseek"
        try:
            with replay.recorded({"scout": reply}) as rec:
                job = db.claim_job(self.conn, "test")
                run_scout(self.conn, job)
        finally:
            SETTINGS.__class__.has_key = orig
        return rec, job

    def test_the_scout_refines_labels_and_saves_its_thesis(self):
        cand = self._candidate()
        rec, job = self._scout(BASE | {"labels": ["Project", "DeFi"], "thesis": "Real deposits on a young lending market."})
        self.assertEqual(rec.calls, ["scout"], "one call, as before")
        c = self.conn.execute("select labels, scout from candidates where id = %s", (cand["id"],)).fetchone()
        self.assertEqual(c["labels"], ["Project", "DeFi"], "the Scout's labels replace the rule label Meme")
        self.assertEqual(c["scout"]["thesis"], "Real deposits on a young lending market.")
        s = self.conn.execute("select labels from subjects where id = %s", (cand["subject_id"],)).fetchone()
        self.assertEqual(s["labels"], ["Project", "DeFi"], "the asset carries them")
        # the prompt showed the rule labels and the feed's reason
        run = self.conn.execute("select count(*) as n from runs where job_id = %s", (job["id"],)).fetchone()
        self.assertEqual(run["n"], 1)

    def test_no_scout_labels_keep_the_rules(self):
        cand = self._candidate()
        self._scout(BASE)
        c = self.conn.execute("select labels, scout from candidates where id = %s", (cand["id"],)).fetchone()
        self.assertEqual(c["labels"], ["Meme"])
        self.assertEqual(c["scout"]["thesis"], "")


class PromptTests(unittest.TestCase):
    def test_the_user_prompt_carries_the_reason_and_rule_labels(self):
        from worker.scout import _user_prompt
        text = _user_prompt({"name": "Glowpup", "kind": "token", "chain": "solana", "identifier": "MINT", "feeds": ["dexscreener"],
                             "reason": "Paid DexScreener profile", "labels": ["Meme"]}, [])
        self.assertIn("Why a feed listed it: Paid DexScreener profile", text)
        self.assertIn("Labels from rules: Meme", text)
