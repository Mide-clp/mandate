"""From the trend radar to a proposed theme, worker side
(core/internal/themes/radar.go, migration 0051): a radar theme's draft sees
the radar's evidence and may choose members and metrics only from lists
built in code; its conditions are set in code from one claim template per
metric and kept only when they have room against today's reading and can
realistically fail; the theme build applies the templates and refuses a
loose condition. Canned replies only (no AI service is reached); the
database tests need MANDATE_RESEARCH_TEST_DSN (never Mandate). Placeholder themes and
coins; the prices are the recorded privacy fixture."""
from __future__ import annotations

import json
import re
import tempfile
import unittest
import uuid
from pathlib import Path

from tests import scripted as replay
from tests.test_themes import FIXTURE, THEME_DETECTED, _compile_answer

DSN = replay.safe_dsn()
DASH = re.compile("[\u2013\u2014]")

RADAR_EVIDENCE = {"radar_kind": "next", "days_seen": 3, "radar_day": "2026-10-12",
                  "radar": {"signals": [{"key": "widening", "side": "next", "label": "Breadth widening",
                                         "line": "Breadth went from 25% to 50% in 7 days.", "value": 25},
                                        {"key": "small_caps", "side": "next", "label": "Small caps leading",
                                         "line": "The smaller half of the members is 6 points ahead of the larger half over 7 days.", "value": 6}]}}


class TemplateTests(unittest.TestCase):
    def test_every_template_says_its_metric(self):
        """Each claim template states the threshold in the metric's unit, so
        the claim check (figures.claim_mismatch) never finds it faulty."""
        from worker.thesis import figures
        from worker.themes import conditions as c
        for metric, sides in c.TEMPLATES.items():
            for side, op, t in (("floor", "lt", -12.0), ("ceiling", "gt", 40.0)):
                if side not in sides:
                    continue
                unit = c.unit_of(metric)
                claim = c.template_claim(metric, op, t, unit)
                self.assertTrue(claim and figures.value(t, unit) in claim, (metric, claim))
                self.assertEqual(figures.claim_mismatch(claim, {"metric": metric, "op": op, "threshold": t, "unit": unit}), "", claim)
                self.assertFalse(DASH.search(claim))
        self.assertIsNone(c.template_claim("theme.breadth_30d", "eq", 0), "no template for a rule that breaks at one value")

    def test_proposed_conditions_have_room_and_can_fail(self):
        from worker.thesis import figures
        from worker.themes import conditions as c
        steady = [10.0 + (3 if i % 2 else -3) for i in range(90)]
        cond, why = c.propose({"metric": "theme.basket_rel_btc_30d", "today": 12.0, "mean_90d": 10.0, "sd_90d": 3.0, "unit": "percent",
                               "history": steady}, "crypto")
        self.assertIsNone(why)
        self.assertEqual((cond["op"], cond["threshold"], cond["severity"]), ("lt", 2.0, "structural"))
        self.assertEqual(cond["claim"], "The basket stays above 2% against BTC over 30 days")
        self.assertEqual(c.check(cond, 12.0, steady), [], "room today and within reach of its history")
        # today far under its history: a floor within reach of the history has no room
        cond, why = c.propose({"metric": "theme.basket_rel_btc_30d", "today": -30.0, "mean_90d": 10.0, "sd_90d": 4.0, "unit": "percent",
                               "history": steady}, "crypto")
        self.assertIsNone(cond)
        self.assertTrue(why.startswith("no room: today's -30% already breaks a floor of 0%"), why)
        # breadth with no spread at 15%: a floor 20 points under it is below zero and can never fail
        cond, why = c.propose({"metric": "theme.breadth_30d", "today": 15.0, "mean_90d": 15.0, "sd_90d": 0.0, "unit": "percent",
                               "history": [15.0] * 90}, "crypto")
        self.assertIsNone(cond)
        self.assertIn("can never fail", why)
        # the build's checks on a written condition
        self.assertEqual(c.check({"metric": "theme.breadth_30d", "op": "lte", "threshold": 0, "unit": "percent"}, 24.0, None),
                         ["it breaks only when the share of members up over 30 days is exactly 0%, its lowest possible value, so it can hardly fail"])
        self.assertIn("no room", c.check({"metric": "theme.volume_ratio_7v30", "op": "lt", "threshold": 0.8, "unit": "ratio"}, 0.75, None)[0])
        self.assertEqual(figures.loose_reason({"metric": "theme.volume_ratio_7v30", "op": "lt", "threshold": 0.6}, None), "")


class DraftTests(unittest.TestCase):
    MEMBERS = [{"coingecko_id": "tt-a", "symbol": "AAA", "role": "leader"}, {"coingecko_id": "tt-b", "symbol": "BBB", "role": "member"}]

    def _theme(self) -> dict:
        return {"id": "t", "slug": "tt-radar", "name": "[Category R]", "source": "radar", "market": "crypto", "category_ids": ["tt-cat"],
                "evidence": RADAR_EVIDENCE}

    def test_the_prompt_carries_the_radar_and_the_closed_lists(self):
        from worker.themes.draft import build_prompt
        watch = [{"metric": "theme.breadth_30d", "label": "the share of members up over 30 days", "today": 50.0, "mean_90d": 30.0}]
        p = build_prompt(self._theme(), [dict(m, rel_btc_30d=10, rel_btc_7d=2) for m in self.MEMBERS], [], [], [], watch)
        for want in ("TREND RADAR (computed in code): seen on 3 of the last 5 days, early and unconfirmed.",
                     "Breadth widening: Breadth went from 25% to 50% in 7 days.", "METRICS YOU MAY WATCH",
                     "theme.breadth_30d: the share of members up over 30 days, today 50.00", '"watch"',
                     "Every expression, a shovel too, must be one of the members above."):
            self.assertIn(want, p)
        self.assertFalse(DASH.search(p))

    def test_validate_keeps_to_the_lists(self):
        from worker.themes.draft import validate
        obj = {"name": "Radar theme", "claim": "These coins re-rate together.", "drivers": ["one", "two"], "search_terms": ["x"],
               "invalidation": ["a", "b"], "watch": ["theme.breadth_30d", "theme.invented_metric", "theme.breadth_30d"],
               "expressions": [{"coingecko_id": "tt-a", "role": "leader"}, {"coingecko_id": "tt-outside", "role": "shovel"}]}
        d, bad = validate(obj, self.MEMBERS, set(), "crypto", closed=True, watch_ids={"theme.breadth_30d", "theme.volume_ratio_7v30"})
        self.assertEqual(bad, [])
        self.assertEqual([e["coingecko_id"] for e in d["expressions"]], ["tt-a"])
        self.assertEqual(d["watch"], ["theme.breadth_30d"])
        self.assertTrue(any("not on the list built in code" in n for n in d["notes"]))
        self.assertTrue(any("tt-outside: not a member" in n for n in d["notes"]))
        # a category theme keeps its shovels and has no watch list
        d, _ = validate(obj, self.MEMBERS, set(), "crypto")
        self.assertIn("tt-outside", [e["coingecko_id"] for e in d["expressions"]])
        self.assertNotIn("watch", d)


@unittest.skipUnless(DSN, "MANDATE_RESEARCH_TEST_DSN not set")
class DatabaseTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.workspace = Path(tempfile.mkdtemp(prefix="radar-worker-"))
        replay.prepare_process(cls.workspace)
        from worker.config import SETTINGS
        SETTINGS.workspace = cls.workspace
        cls.conn = replay.connect(DSN)
        replay.migrate(cls.conn)
        d = json.loads(FIXTURE.read_text())["coins"]
        with cls.conn.transaction():
            for coin, rows in d.items():
                for r in rows:
                    cls.conn.execute("""insert into theme_member_daily (coingecko_id, day, price_usd, market_cap, volume_usd)
                                        values (%s, %s, %s, %s, %s) on conflict do nothing""", (coin, r[0], r[1], r[2], r[3]))

    def setUp(self):
        from worker.facts import book as _book
        self.saved = replay.save_state(self.conn)
        replay.seed_replay(self.conn)
        self.conn.execute("update jobs set status = 'cancelled' where status in ('queued', 'running')")
        self.conn.execute("delete from settings where key in ('themes_daily_ai_cap', 'themes_enabled')")
        self.tag = uuid.uuid4().hex[:8]
        self.btok = _book.bind(_book.Book(self.conn))

    def tearDown(self):
        from worker.facts import book as _book
        _book._CURRENT.reset(self.btok)
        self.conn.execute("update jobs set status = 'cancelled' where status in ('queued', 'running')")
        self.conn.execute("update runs set report = report - 'called' where prompt_version = 'theme-draft-v1'")
        replay.restore_state(self.conn, self.saved)

    def _theme(self, status: str = "candidate", draft: dict | None = None) -> dict:
        slug = f"tt-radar-{self.tag}-{uuid.uuid4().hex[:4]}"
        sid = self.conn.execute("""insert into subjects (kind, identifier, name, status) values ('theme', %s, '[Category R]', 'theme')
                                   returning id::text""", (slug,)).fetchone()["id"]
        tid = self.conn.execute(
            """insert into themes (subject_id, slug, name, source, category_ids, status, evidence, first_detected_at, draft)
               values (%s, %s, '[Category R]', 'radar', %s, %s, %s, %s, %s) returning id::text""",
            (sid, slug, [f"tt-cat-{self.tag}"], status, json.dumps(RADAR_EVIDENCE), THEME_DETECTED,
             json.dumps(draft) if draft else None)).fetchone()["id"]
        for i, (coin, role) in enumerate([("zcash", "leader"), ("near", "member"), ("monero", "member"), ("dash", "member")]):
            self.conn.execute("""insert into theme_members (theme_id, coingecko_id, symbol, role, rank, numbers) values (%s, %s, %s, %s, %s, '{}')""",
                              (tid, coin, coin[:4].upper(), role, i + 1))
        return {"id": tid, "subject_id": sid, "slug": slug}

    def test_radar_draft_sets_its_conditions_in_code(self):
        from worker.themes.draft import run_theme_draft
        from worker.thesis.llm import FakeCaller
        t = self._theme()
        caller = FakeCaller({"classify": {"name": "Radar privacy", "claim": "Privacy coins pick up against BTC.", "drivers": ["breadth", "small caps"],
                                          "search_terms": ["privacy coins"], "invalidation": ["breadth fades", "volume dries up"],
                                          "watch": ["theme.basket_rel_btc_30d", "theme.breadth_30d", "theme.volume_ratio_7v30", "theme.not_on_the_list"],
                                          "expressions": [{"coingecko_id": "zcash", "role": "leader"}, {"coingecko_id": "tt-invented", "role": "shovel"}]}})
        job = self.conn.execute("""insert into jobs (kind, subject, priority, subject_id, status, started_at)
                                   values ('theme_draft', %s, 1, %s, 'running', now()) returning *""",
                                (json.dumps({"theme_id": t["id"], "subject_id": t["subject_id"]}), t["subject_id"])).fetchone()
        out = run_theme_draft(self.conn, job, caller=caller, headlines=lambda th, mem: [])
        self.assertTrue(out["ok"], out)
        prompt = caller.calls[0]["user"]
        self.assertIn("TREND RADAR (computed in code)", prompt)
        self.assertIn("theme.basket_rel_btc_30d:", prompt)
        row = self.conn.execute("select status, draft from themes where id = %s", (t["id"],)).fetchone()
        self.assertEqual(row["status"], "proposed", "a proposal; nothing is adopted")
        d = row["draft"]
        self.assertEqual(d["watch"], ["theme.basket_rel_btc_30d", "theme.breadth_30d", "theme.volume_ratio_7v30"])
        self.assertTrue(d["conditions"] or d["refused_conditions"])
        for c in d["conditions"]:
            self.assertTrue(c["claim"].startswith(("The basket stays above", "Breadth stays above", "Member volume stays above")), c)
            self.assertGreater(c["room"], 0)
        shovels = self.conn.execute("select count(*) as n from theme_members where theme_id = %s and coingecko_id = 'tt-invented'",
                                    (t["id"],)).fetchone()["n"]
        self.assertEqual(shovels, 0, "a radar draft names only the members built in code")

    def test_the_theme_build_templates_claims_and_refuses_loose_ones(self):
        from worker.facts import llm as _llm
        from worker.thesis import engine
        from worker.thesis.llm import FakeCaller
        coded = [{"metric": "theme.basket_rel_btc_30d", "op": "lt", "threshold": -20, "severity": "structural",
                  "persistence": {"consecutive_checks": 5}, "claim": "The basket stays above -20% against BTC over 30 days"}]
        t = self._theme("active", draft={"claim": "x", "conditions": coded})
        seen: list[str] = []

        def answer(user: str):
            seen.append(user)
            obj = _compile_answer(user)
            if "predicates" in obj and len(seen) == 2:
                obj["predicates"][1] = dict(obj["predicates"][1], op="lte", threshold=0)  # breadth at zero: loose
            return obj

        tok = _llm.bind(FakeCaller({"compile": answer}))
        orig = engine._theme_corpus
        engine._theme_corpus = lambda pack: {"articles": [], "article_count": 0, "sentiment": {"available": False}}
        try:
            out = engine.build_thesis_blocking(None, t["subject_id"], 3, force=True, use_grounding=False, persist=True, status="proposed")
        finally:
            engine._theme_corpus = orig
            _llm.unbind(tok)
        compile_prompts = [u for u in seen if "Compile one thesis" in u]
        self.assertIn("CONDITIONS SET IN CODE FROM THE TREND RADAR", compile_prompts[0])
        self.assertIn("theme.basket_rel_btc_30d lt -20 (structural, 5 checks)", compile_prompts[0])
        self.assertTrue(any("can hardly fail" in u for u in compile_prompts[1:]), "the loose breadth rule is sent back")
        self.assertTrue(out["ok"], out.get("offences") or out.get("error"))
        th = out["thesis"]
        self.assertEqual(th["status"], "proposed")
        preds = {p["predicate_id"]: p for p in self.conn.execute("select predicate_id, claim, spec from thesis_predicate where thesis_id = %s",
                                                                 (th["id"],)).fetchall()}
        self.assertEqual(preds["basket_gives_back"]["claim"], "The basket stays above -20% against BTC over 30 days")
        self.assertEqual(preds["breadth_collapses"]["claim"], "Breadth stays above 10% of members up over 30 days")


if __name__ == "__main__":
    unittest.main()
