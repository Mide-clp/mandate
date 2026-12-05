"""The daily portfolio review, worker side (core/internal/portfolio/review.go,
migration 0041): the position_note call's prompt, schema and cost, the
idea_lines call's schema, the kinds' place in the Portfolio jobs stage, and
both jobs end to end on a throwaway Postgres with canned replies (no AI
service is reached). The database tests need MANDATE_RESEARCH_TEST_DSN (never
Mandate). Every ticker and number is synthetic."""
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

FACTS = {
    "book": "Synthetic book", "ticker": "RVQ", "kind": "stock", "price": 41.0, "prev_price": 40.0, "move_pct": 2.5, "gain_pct": 2.5,
    "target_low": 35, "target_mid": 50, "target_high": 60, "stance": "hold",
    "conditions": [{"claim": "Synthetic margin holds", "state": "tripping", "new_trip": True},
                   {"claim": "Cash lasts two years", "state": "holding"}],
    "filings": [{"form": "10-Q", "filed": "2026-10-12T00:00:00Z", "material": True}],
    "facts_moved": ["revenue ttm", "shares out"], "last_report": "2026-10-09T00:00:00Z", "research_age_days": 5,
    "report_call": "neutral",
}
ITEM = {"id": "x", "subject_id": "y", "status": "attention", "thesis_state": "tripping", "facts": FACTS, "ticker": "RVQ", "kind": "stock",
        "changes": ["Price $41.00, up 2.5% on the day; 22% below the thesis's mid target of $50.00.",
                    "1 of 2 thesis conditions hold; \"Synthetic margin holds\" is tripping since yesterday.",
                    "New SEC filing: the 10-Q filed 12 Oct."],
        "action": "Deep dive queued (a material filing since the research); the case and thesis are rebuilt from its report.",
        "escalation": "material_filing", "note": ""}


class SchemaTests(unittest.TestCase):
    def test_clean_strips_dashes_and_advice(self):
        from worker.review import clean
        s = clean("Margins slipped \u2014 we recommend you trim the position and take profit.", 300)
        self.assertFalse(DASH.search(s), s)
        self.assertNotRegex(s.lower(), r"recommend|trim the position|take profit")
        self.assertEqual(clean("x " * 400, 50)[-1], ".")
        self.assertLessEqual(len(clean("word " * 200, 60)), 61)
        self.assertIn("conditions hold", clean("Two of three conditions hold.", 100), "hold as a plain verb stays")

    def test_note_schema(self):
        from worker.review import validate_note
        note, bad = validate_note({"note": "The 10-Q landed and a margin condition is tripping; the thesis needs the new figures."})
        self.assertTrue(note and not bad)
        self.assertEqual(validate_note({"note": "  "})[0], None)
        self.assertEqual(validate_note(["not an object"])[1], ["the reply was not a JSON object"])

    def test_lines_schema(self):
        from worker.review import validate_lines
        got, notes = validate_lines({"lines": [{"key": "us:RVA", "line": "Same chips, \u2013 cheaper."},
                                               {"key": "us:NOPE", "line": "invented"}, {"key": "us:RVB", "line": ""}]},
                                    {"us:RVA", "us:RVB"})
        self.assertEqual(list(got), ["us:RVA"])
        self.assertFalse(DASH.search(got["us:RVA"]))
        self.assertTrue(any("not one of the ideas" in n for n in notes))
        self.assertEqual(validate_lines({"lines": "x"}, {"us:RVA"})[0], {})

    def test_note_prompt_carries_only_the_facts(self):
        from worker.review import note_prompt, NOTE_SYSTEM
        p = note_prompt(ITEM)
        for want in ("RVQ", "targets: low 35.00, mid 50.00, high 60.00", "tripping (new since yesterday): Synthetic margin holds",
                     "New SEC filing: 10-Q filed 2026-10-12 (results)", "22% below the thesis's mid target", "Deep dive queued"):
            self.assertIn(want, p)
        self.assertIn("never advice", NOTE_SYSTEM)
        self.assertFalse(DASH.search(p + NOTE_SYSTEM))

    def test_cost_stays_in_cents(self):
        """A note's prompt fits the core's sizing (2,500 tokens in, 300 out;
        core/internal/portfolio/review_api.go NoteInTokens), so eight
        positions and the day's lines cost cents on the classify models."""
        from worker.review import note_prompt, lines_prompt, NOTE_SYSTEM, LINES_SYSTEM, NOTE_TOKENS, LINES_TOKENS
        note_in = (len(NOTE_SYSTEM) + len(note_prompt(ITEM))) / 4
        self.assertLess(note_in, 2500)
        self.assertLessEqual(NOTE_TOKENS, 400)
        ideas = [{"key": f"us:RV{i}", "symbol": f"RV{i}", "name": f"Synthetic {i}", "source_ticker": "RVQ", "market": "stocks",
                  "reason": "Similar to RVQ", "signals": {"market_cap": 5e9, "rel_30d": 12.5, "relations": ["in the theme Synthetic power (adopted)"]}}
                 for i in range(5)]
        lines_in = (len(LINES_SYSTEM) + len(lines_prompt(ideas))) / 4
        self.assertLess(lines_in, 3500)
        table = json.loads(sorted((Path(importlib.import_module("worker.prices").__file__).parent).glob("*.json"))[-1].read_text())
        price = {f"{m['provider']}/{m['model']}": m["tiers"] for m in table["models"]}

        def cost(model: str, tin: float, tout: float) -> Decimal:
            tiers = price[model]
            dear = max(tiers.values(), key=lambda r: Decimal(r["output"]))
            return (Decimal(str(tin)) * Decimal(dear["uncached_input"]) + Decimal(str(tout)) * Decimal(dear["output"])) / Decimal(1_000_000)

        for model in ("deepseek/deepseek-flash", "google/gemini-3.8-flash", "anthropic/claude-haiku-5-5"):
            day = cost(model, note_in, NOTE_TOKENS) * 8 + cost(model, lines_in, LINES_TOKENS)
            self.assertLess(day, Decimal("0.05"), f"{model}: {day}")


class StageTests(unittest.TestCase):
    def test_kinds_are_portfolio_jobs(self):
        from worker import db, deadline, services
        for k in ("position_note", "idea_lines"):
            self.assertIn(k, db.KNOWN_KINDS)
            self.assertIn(k, db.STAGE_KINDS["portfolio"])
            self.assertEqual(services.KIND_TASKS[k], ("classify",))
            self.assertIn(k, deadline.SYNC_KINDS)
            self.assertLessEqual(deadline.limit_for(k), 180)


@unittest.skipUnless(DSN, "MANDATE_RESEARCH_TEST_DSN not set")
class DatabaseTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.workspace = Path(tempfile.mkdtemp(prefix="review-worker-"))
        replay.prepare_process(cls.workspace)
        from worker.config import SETTINGS
        SETTINGS.workspace = cls.workspace
        cls.conn = replay.connect(DSN)
        replay.migrate(cls.conn)

    def setUp(self):
        self.saved = replay.save_state(self.conn)
        replay.seed_replay(self.conn)
        self.tag = uuid.uuid4().hex[:6].upper()
        c = self.conn
        self.pid = c.execute("insert into portfolios (name) values ('Synthetic book') returning id::text as id").fetchone()["id"]
        self.sid = c.execute("""insert into subjects (kind, identifier, name, symbol, status) values ('stock', %s, %s, %s, 'position')
                                returning id::text as id""", (f"RQ{self.tag}",) * 3).fetchone()["id"]
        self.peer = c.execute("""insert into subjects (kind, identifier, name, symbol, status) values ('stock', %s, 'Synthetic peer', %s, 'candidate')
                                 returning id::text as id""", (f"RP{self.tag}", f"RP{self.tag}")).fetchone()["id"]
        self.rid = c.execute("""insert into portfolio_reviews (day, status) values (current_date - (random() * 3000)::int, 'done')
                                on conflict (day) do update set status = 'done' returning id::text as id""").fetchone()["id"]

    def tearDown(self):
        self.conn.execute("update jobs set status = 'cancelled' where status in ('queued', 'running')")
        replay.restore_state(self.conn, self.saved)

    def _job(self, kind: str, subject: dict, sid: str | None) -> dict:
        return self.conn.execute("""insert into jobs (kind, subject, priority, subject_id, status, started_at)
                                    values (%s, %s, 1, %s, 'running', now()) returning *""", (kind, json.dumps(subject), sid)).fetchone()

    def test_position_note_end_to_end(self):
        from worker.review import run_position_note
        from worker.thesis.llm import FakeCaller
        facts = dict(FACTS, ticker=f"RQ{self.tag}")
        item = self.conn.execute(
            """insert into portfolio_review_items (review_id, subject_id, portfolio_id, status, thesis_state, facts, changes, action, escalation)
               values (%s, %s, %s, 'attention', 'tripping', %s, %s, %s, 'material_filing') returning id::text as id""",
            (self.rid, self.sid, self.pid, json.dumps(facts), ITEM["changes"], ITEM["action"])).fetchone()["id"]
        caller = FakeCaller({"classify": {"note": "A 10-Q landed and the margin condition is tripping \u2014 buy more is not the point; "
                                                  "the thesis needs the new quarter's figures."}})
        job = self._job("position_note", {"review_item_id": item, "subject_id": self.sid}, self.sid)
        out = run_position_note(self.conn, job, caller=caller)
        self.assertTrue(out["ok"] and out["called"], out)
        self.assertEqual(len(caller.calls), 1)
        self.assertEqual(caller.calls[0]["task"], "classify")
        self.assertIn(f"RQ{self.tag}", caller.calls[0]["user"])
        row = self.conn.execute("select note, note_model, note_at from portfolio_review_items where id = %s", (item,)).fetchone()
        self.assertTrue(row["note"] and row["note_at"])
        self.assertFalse(DASH.search(row["note"]))
        self.assertNotRegex(row["note"].lower(), r"buy more")
        st = self.conn.execute("select status from jobs where id = %s", (job["id"],)).fetchone()["status"]
        self.assertEqual(st, "done")
        run = self.conn.execute("select prompt_version, status from runs where job_id = %s", (job["id"],)).fetchone()
        self.assertEqual((run["prompt_version"], run["status"]), ("position-note-v1", "done"))
        # a second job for the same item makes no call
        again = run_position_note(self.conn, self._job("position_note", {"review_item_id": item}, self.sid), caller=caller)
        self.assertFalse(again["called"])
        self.assertEqual(len(caller.calls), 1)

    def test_idea_lines_end_to_end(self):
        from worker.review import run_idea_lines
        from worker.thesis.llm import FakeCaller
        key = f"us:RP{self.tag}"
        idea = self.conn.execute(
            """insert into portfolio_ideas (subject_id, key, market, source_subject_id, source_portfolio_id, review_id, sources, reason, score, signals)
               values (%s, %s, 'stocks', %s, %s, %s, '{theme}', 'Similar to RQ: in the theme Synthetic power (adopted).', 4.2, %s)
               returning id::text as id""",
            (self.peer, key, self.sid, self.pid, self.rid, json.dumps({"market_cap": 4e9, "rel_30d": 16.5,
                                                                        "relations": ["in the theme Synthetic power (adopted)"]}))).fetchone()["id"]
        caller = FakeCaller({"classify": {"lines": [{"key": key, "line": "Shares the Synthetic power theme and is 16.5% ahead of SPY."},
                                                    {"key": "us:INVENTED", "line": "not on the list"}]}})
        job = self._job("idea_lines", {"review_id": self.rid, "idea_ids": [idea]}, None)
        out = run_idea_lines(self.conn, job, caller=caller)
        self.assertTrue(out["ok"] and out["called"], out)
        self.assertEqual(list(out["lines"]), [key])
        row = self.conn.execute("select why_line, why_at from portfolio_ideas where id = %s", (idea,)).fetchone()
        self.assertTrue(row["why_line"].startswith("Shares the Synthetic power theme") and row["why_at"])
        # lines already written: no call
        again = run_idea_lines(self.conn, self._job("idea_lines", {"idea_ids": [idea]}, None), caller=caller)
        self.assertFalse(again["called"])
        self.assertEqual(len(caller.calls), 1)
        self.conn.execute("delete from portfolio_ideas where id = %s", (idea,))


if __name__ == "__main__":
    unittest.main()
