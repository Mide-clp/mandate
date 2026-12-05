"""The theme upside pick (worker.themes.upside): the ranking in code, the
one recorded call, the daily cap and the event when the top pick changes.
Synthetic rows and placeholder names; no AI service is called."""
from __future__ import annotations

import json
import math
import unittest
import uuid
from datetime import date, timedelta

from tests import scripted as replay

DSN = replay.safe_dsn()
TODAY = date(2023, 6, 1)


class FakeCaller:
    def __init__(self, reply):
        self.reply, self.rows, self.calls = reply, [], 0

    def models(self, task):
        return "recorded/fake-classify"

    def json(self, task, system, user, **kw):
        self.calls += 1
        self.last_user = user
        return self.reply(user) if callable(self.reply) else self.reply


class PureTests(unittest.TestCase):
    def test_choose_takes_a_close_second_and_skips_the_ineligible(self):
        from worker.themes import upside
        ranked = [{"coingecko_id": "a", "score": 80, "eligible": False}, {"coingecko_id": "b", "score": 70, "eligible": True},
                  {"coingecko_id": "c", "score": 66, "eligible": True}, {"coingecko_id": "d", "score": 50, "eligible": True}]
        self.assertEqual([p["coingecko_id"] for p in upside.choose(ranked)], ["b", "c"])
        ranked[2]["score"] = 60
        self.assertEqual([p["coingecko_id"] for p in upside.choose(ranked)], ["b"])
        self.assertEqual(upside.choose([{"coingecko_id": "x", "score": 90, "eligible": False}]), [])

    def test_it_is_a_themes_job_on_the_classify_tier(self):
        from worker import budgets, db, deadline, services
        self.assertIn("theme_upside", db.KNOWN_KINDS)
        self.assertIn("theme_upside", db.STAGE_KINDS["themes"])
        self.assertEqual(budgets.stage_of("theme_upside"), "themes", "paid from the Themes budget")
        self.assertEqual(services.KIND_TASKS["theme_upside"], ("classify",))
        self.assertLessEqual(deadline.limit_for("theme_upside"), 240)

    def test_validate_keeps_an_honest_undated_catalyst(self):
        from worker.themes import upside
        picks = [{"coingecko_id": "coin-a"}]
        out, bad = upside.validate({"picks": [{"coingecko_id": "coin-a", "bull_case": "It trails the basket.",
                                               "catalyst": {"event": "The basket keeps rising", "when": "no dated catalyst in the stored facts"},
                                               "horizon_days": 30, "risks": ["The basket turns."], "invalidation": "Breadth falls under 40%."}]}, picks)
        self.assertEqual(bad, [])
        self.assertFalse(out[0]["catalyst"]["dated"])
        out, bad = upside.validate({"picks": [{"coingecko_id": "other"}]}, picks)
        self.assertIsNone(out)
        self.assertTrue(bad)


def seed_theme(conn, tag: str) -> dict:
    c = conn
    th_sub = c.execute("insert into subjects (kind, identifier, name, status) values ('theme', %s, '[Theme U]', 'theme') returning id::text",
                       (f"theme-u-{tag}",)).fetchone()["id"]
    theme = c.execute("""insert into themes (subject_id, slug, name, source, status, adopted_at, draft) values (%s, %s, '[Theme U]', 'operator', 'active', now(), %s)
                         returning id::text""", (th_sub, f"theme-u-{tag}", json.dumps({"drivers": ["[Driver A]"]}))).fetchone()["id"]
    d0 = TODAY - timedelta(days=200)
    members = {"lag": (-12.0, 9.0, 1.4), "lead": (25.0, 2.0, 1.1), "thin": (5.0, 5.0, 1.0)}
    ids = {}
    for name, (rel30, rel7, vr) in members.items():
        cg = f"coin-u-{name}-{tag}"
        ids[name] = cg
        cap, vol = (5e8, 3e7) if name != "thin" else (5e6, 1e5)
        c.execute("""insert into theme_members (theme_id, coingecko_id, symbol, name, role, numbers) values (%s, %s, %s, %s, 'member', %s)""",
                  (theme, cg, name[:3], f"[Coin {name}]", json.dumps({"rel_btc_30d": rel30, "rel_btc_7d": rel7, "vol_ratio": vr,
                                                                     "market_cap": cap, "volume_24h": vol})))
        for i in range(200):
            c.execute("""insert into theme_member_daily (coingecko_id, day, price_usd, volume_usd, market_cap) values (%s, %s, %s, %s, %s)""",
                      (cg, d0 + timedelta(days=i), 10 * (1 + 0.3 * math.sin(i / 9 + len(name))), vol, cap))
    review = c.execute("""insert into theme_reviews (day, status) values (%s, 'done') on conflict (day) do update set status = 'done' returning id::text""",
                       (TODAY - timedelta(days=3000 + int(tag[:4], 16) % 3000),)).fetchone()["id"]
    c.execute("""insert into theme_review_items (review_id, theme_id, stage, facts) values (%s, %s, 'building', %s)""",
              (review, theme, json.dumps({"basket_30d": 6.5, "breadth_30d": 60, "benchmark": "BTC"})))
    return {"theme": theme, "subject": th_sub, "members": ids}


@unittest.skipUnless(DSN, "MANDATE_RESEARCH_TEST_DSN not set")
class JobTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.conn = replay.connect(DSN)
        replay.migrate(cls.conn)

    def _job(self, theme: str, subject: str) -> dict:
        return dict(self.conn.execute("insert into jobs (kind, subject, subject_id, status) values ('theme_upside', %s, %s, 'running') returning *",
                                      (json.dumps({"theme_id": theme}), subject)).fetchone())

    def test_one_call_ranks_picks_and_reasons(self):
        from worker.themes import upside
        ids = seed_theme(self.conn, uuid.uuid4().hex)

        def reply(user):
            # reasoning for every member: validate keeps only the picks
            return {"picks": [{"coingecko_id": cg, "bull_case": "It trails the basket while its week improves.",
                               "catalyst": {"event": "The basket's breadth widens", "when": "no dated catalyst in the stored facts"},
                               "horizon_days": 30, "risks": ["The basket turns down."], "invalidation": "Its 30 day strength falls below -25 pts."}
                              for cg in ids["members"].values()]}
        caller = FakeCaller(reply)
        out = upside.run_theme_upside(self.conn, self._job(ids["theme"], ids["subject"]), caller=caller, today=TODAY)
        self.assertTrue(out["ok"], out)
        self.assertTrue(out["called"])
        self.assertEqual(caller.calls, 1)
        row = self.conn.execute("select * from theme_upside_picks where theme_id = %s", (ids["theme"],)).fetchone()
        self.assertEqual(row["status"], "reasoned")
        ranked = row["ranked"]
        self.assertEqual(len(ranked), 3)
        thin = next(r for r in ranked if r["coingecko_id"] == ids["members"]["thin"])
        self.assertFalse(thin["eligible"])  # below the liquidity floors: ranked, never picked
        self.assertNotIn(ids["members"]["thin"], [p["coingecko_id"] for p in row["picks"]])
        for p in row["picks"]:
            self.assertTrue(p["subject_id"])  # the console can act on it
        self.assertEqual(row["reasoning"][0]["catalyst"]["dated"], False)
        self.assertIn("RANKED BY CODE", caller.last_user)
        ev = self.conn.execute("select payload from events where topic = 'theme.upside' and entity_id = %s", (ids["theme"],)).fetchone()
        self.assertEqual(ev["payload"]["top"], row["picks"][0]["coingecko_id"])
        self.assertIsNone(ev["payload"]["previous_top"])
        # the cap: a second run the same day makes no call and raises no event
        again = upside.run_theme_upside(self.conn, self._job(ids["theme"], ids["subject"]), caller=caller, today=TODAY)
        self.assertFalse(again["called"])
        self.assertEqual(caller.calls, 1)
        n = self.conn.execute("select count(*) as n from events where topic = 'theme.upside' and entity_id = %s", (ids["theme"],)).fetchone()["n"]
        self.assertEqual(n, 1)

    def test_a_theme_not_adopted_is_skipped(self):
        from worker.themes import upside
        ids = seed_theme(self.conn, uuid.uuid4().hex)
        self.conn.execute("update themes set adopted_at = null, status = 'proposed' where id = %s", (ids["theme"],))
        caller = FakeCaller({})
        out = upside.run_theme_upside(self.conn, self._job(ids["theme"], ids["subject"]), caller=caller, today=TODAY)
        self.assertFalse(out["called"])
        self.assertEqual(caller.calls, 0)


if __name__ == "__main__":
    unittest.main()
