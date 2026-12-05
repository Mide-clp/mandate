"""The daily theme review, worker side (core/internal/themes/review.go,
migration 0050): the theme_note call's prompt, schema and cost, its place
in the Themes stage (and so the Themes budget), its daily cap, and the job
end to end on a throwaway Postgres with a canned reply (no AI service is
reached). The database tests need MANDATE_RESEARCH_TEST_DSN (never Mandate). Every
theme, coin and number is a placeholder."""
from __future__ import annotations

import importlib
import json
import re
import tempfile
import unittest
import uuid
from decimal import Decimal
from pathlib import Path

from tests import scripted as replay

DSN = replay.safe_dsn()
DASH = re.compile("[\u2013\u2014]")

FACTS = {"name": "[Theme A]", "market": "crypto", "benchmark": "BTC", "status": "active", "members": 8,
         "leader": "coin-b", "prev_leader": "coin-a", "basket_30d": 12.4, "basket_30d_7d_ago": -3.1, "basket_7d": 4.2,
         "breadth_30d": 62, "breadth_30d_7d_ago": 38, "volume_ratio": 0.75, "volume_ratio_day_before": 0.82,
         "conditions": [{"claim": "Breadth expands beyond zero", "severity": "structural", "state": "holding",
                         "loose": "It breaks only when breadth is exactly 0%, its lowest possible value, so it can hardly fail"},
                        {"claim": "Trading volume holds up", "severity": "watch", "state": "breached"}]}
CHANGES = [{"rule": "leader", "line": "COIN-B took the lead from COIN-A.", "weight": 3},
           {"rule": "breadth", "line": "Breadth widened from 38% to 62% of members up in 7 days.", "weight": 2},
           {"rule": "volume", "line": "Volume fell below 0.8x its month (0.75x): attention is leaving.", "weight": 2}]
ITEM = {"id": "x", "theme_id": "t", "stage": "leading", "prev_stage": "building", "changes": CHANGES, "facts": FACTS,
        "line": "COIN-B took the lead from COIN-A; breadth widened.", "note": "", "name": "[Theme A]", "market": "crypto",
        "status": "active", "subject_id": "s"}


class SchemaTests(unittest.TestCase):
    def test_note_schema_and_cleaning(self):
        from worker.themes.note import validate_note
        note, bad = validate_note({"note": "A new leader took over \u2014 we recommend you buy now; breadth widened to 62%."})
        self.assertTrue(note and not bad)
        self.assertFalse(DASH.search(note), note)
        self.assertNotRegex(note.lower(), r"recommend|buy now")
        self.assertEqual(validate_note({"note": " "})[0], None)
        self.assertEqual(validate_note("no")[1], ["the reply was not a JSON object"])

    def test_prompt_carries_only_the_facts(self):
        from worker.themes.note import SYSTEM, note_prompt
        p = note_prompt(ITEM)
        for want in ("[Theme A]", "Stage the review gave it: Leading (yesterday Building)", "leader: coin-b (before: coin-a)",
                     "+12.4% over 30 days (a week ago -3.1%)", "can hardly fail", "COIN-B took the lead from COIN-A."):
            self.assertIn(want, p)
        self.assertIn("never advice", SYSTEM)
        self.assertFalse(DASH.search(p + SYSTEM))

    def test_cost_stays_under_a_cent(self):
        """A note fits the core's sizing (2,000 tokens in, 250 out;
        core/internal/themes/review_pass.go NoteInTokens), so the day's two
        notes cost well under the $0.05 Themes budget on the classify models."""
        from worker.themes.note import SYSTEM, NOTE_TOKENS, note_prompt
        tin = (len(SYSTEM) + len(note_prompt(ITEM))) / 4
        self.assertLess(tin, 2000)
        self.assertLessEqual(NOTE_TOKENS, 400)
        table = json.loads(sorted((Path(importlib.import_module("worker.prices").__file__).parent).glob("*.json"))[-1].read_text())
        price = {f"{m['provider']}/{m['model']}": m["tiers"] for m in table["models"]}
        for model in ("deepseek/deepseek-flash", "google/gemini-3.8-flash", "anthropic/claude-haiku-5-5"):
            dear = max(price[model].values(), key=lambda r: Decimal(r["output"]))
            one = (Decimal(str(tin)) * Decimal(dear["uncached_input"]) + Decimal(NOTE_TOKENS) * Decimal(dear["output"])) / Decimal(1_000_000)
            self.assertLess(one * 2, Decimal("0.02"), f"{model}: {one}")


class StageTests(unittest.TestCase):
    def test_theme_note_is_a_themes_job(self):
        from worker import budgets, db, deadline, services
        self.assertIn("theme_note", db.KNOWN_KINDS)
        self.assertIn("theme_note", db.STAGE_KINDS["themes"])
        self.assertEqual(budgets.stage_of("theme_note"), "themes", "paid from the Themes budget")
        self.assertEqual(services.KIND_TASKS["theme_note"], ("classify",), "the classify tier and its fallbacks")
        self.assertLessEqual(deadline.limit_for("theme_note"), 180)

    def test_the_themes_budget_holds_it(self):
        from worker import budgets
        d = budgets.decide(2.0, {"themes": 0.05}, {"themes": 0.05}, 0.0)
        self.assertIn("theme_note", d.skip)
        self.assertIn("theme_draft", d.skip)
        d = budgets.decide(2.0, {"themes": 0.05}, {"themes": 0.01}, 0.0)
        self.assertNotIn("theme_note", d.skip)


@unittest.skipUnless(DSN, "MANDATE_RESEARCH_TEST_DSN not set")
class DatabaseTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.workspace = Path(tempfile.mkdtemp(prefix="theme-review-worker-"))
        replay.prepare_process(cls.workspace)
        from worker.config import SETTINGS
        SETTINGS.workspace = cls.workspace
        cls.conn = replay.connect(DSN)
        replay.migrate(cls.conn)

    def setUp(self):
        self.saved = replay.save_state(self.conn)
        replay.seed_replay(self.conn)
        c = self.conn
        tag = uuid.uuid4().hex[:6]
        self.sid = c.execute("""insert into subjects (kind, identifier, name, status) values ('theme', %s, '[Theme A]', 'theme')
                                returning id::text as id""", (f"tt-theme-{tag}",)).fetchone()["id"]
        self.tid = c.execute("""insert into themes (subject_id, slug, name, source, status) values (%s, %s, '[Theme A]', 'operator', 'active')
                                returning id::text as id""", (self.sid, f"tt-theme-{tag}")).fetchone()["id"]
        self.rid = c.execute("""insert into theme_reviews (day, status) values (current_date - (random() * 3000)::int, 'done')
                                on conflict (day) do update set status = 'done' returning id::text as id""").fetchone()["id"]
        self.item = c.execute("""insert into theme_review_items (review_id, theme_id, stage, prev_stage, changes, facts, line)
                                 values (%s, %s, 'leading', 'building', %s, %s, %s) returning id::text as id""",
                              (self.rid, self.tid, json.dumps(CHANGES), json.dumps(FACTS), ITEM["line"])).fetchone()["id"]

    def tearDown(self):
        self.conn.execute("update jobs set status = 'cancelled' where status in ('queued', 'running')")
        self.conn.execute("delete from settings where key = 'themes_review_ai_cap'")
        replay.restore_state(self.conn, self.saved)

    def _job(self) -> dict:
        return self.conn.execute("""insert into jobs (kind, subject, priority, subject_id, status, started_at)
                                    values ('theme_note', %s, 1, %s, 'running', now()) returning *""",
                                 (json.dumps({"review_item_id": self.item, "theme_id": self.tid}), self.sid)).fetchone()

    def test_theme_note_end_to_end(self):
        from worker.themes.note import run_theme_note
        from worker.thesis.llm import FakeCaller
        caller = FakeCaller({"classify": {"note": "COIN-B took the lead \u2014 breadth widened to 62% while volume slipped under 0.8x; "
                                                  "the loose breadth condition is no test of the thesis."}})
        job = self._job()
        out = run_theme_note(self.conn, job, caller=caller)
        self.assertTrue(out["ok"] and out["called"], out)
        self.assertEqual([c["task"] for c in caller.calls], ["classify"])
        row = self.conn.execute("select note, note_at from theme_review_items where id = %s", (self.item,)).fetchone()
        self.assertTrue(row["note"] and row["note_at"])
        self.assertFalse(DASH.search(row["note"]))
        run = self.conn.execute("select prompt_version, status from runs where job_id = %s", (job["id"],)).fetchone()
        self.assertEqual((run["prompt_version"], run["status"]), ("theme-note-v1", "done"))
        again = run_theme_note(self.conn, self._job(), caller=caller)
        self.assertFalse(again["called"], "a written note makes no call")
        self.assertEqual(len(caller.calls), 1)

    def test_the_daily_cap_makes_no_call(self):
        from worker.themes.note import run_theme_note
        from worker.thesis.llm import FakeCaller
        self.conn.execute("insert into settings (key, value) values ('themes_review_ai_cap', '0') on conflict (key) do update set value = excluded.value")
        caller = FakeCaller({"classify": {"note": "never asked"}})
        out = run_theme_note(self.conn, self._job(), caller=caller)
        self.assertFalse(out["called"])
        self.assertIn("daily cap of 0", out["reason"])
        self.assertEqual(caller.calls, [])


if __name__ == "__main__":
    unittest.main()
