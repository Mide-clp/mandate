"""The history card (worker.history): pure calculations always, and the card
from synthetic stored rows with MANDATE_RESEARCH_TEST_DSN. Every name is a
placeholder ("[Coin H]"); no model is called."""
from __future__ import annotations

import json
import math
import unittest
import uuid
from datetime import date, timedelta

from tests import scripted as replay

DSN = replay.safe_dsn()
# far in the past, so these rows never meet another test's recent theme rows
D0 = date(2023, 1, 2)
TODAY = D0 + timedelta(days=366)


def wave(i: int, base: float = 10.0) -> float:
    """A synthetic price: a 50% swing every 120 days on a slow rise."""
    return base * (1 + 0.5 * math.sin(2 * math.pi * i / 120)) * (1 + i / 800)


class CalcTests(unittest.TestCase):
    def test_swings_and_drawdowns_find_each_cycle(self):
        from worker.history import calc
        pts = [(D0 + timedelta(days=i), wave(i)) for i in range(366)]
        legs = calc.swings(pts, 0.25)
        self.assertGreaterEqual(len(legs), 5)
        for a, b in zip(legs, legs[1:]):
            self.assertEqual(a.end, b.start)
            self.assertNotEqual(a.pct > 0, b.pct > 0)
        dds = calc.drawdowns(pts, 0.30)
        self.assertGreaterEqual(len(dds), 2)
        self.assertTrue(all(x.depth <= -30 for x in dds))
        self.assertTrue(any(x.recovered for x in dds))

    def test_change_at_and_ratio(self):
        from worker.history import calc
        s = {D0 + timedelta(days=i): 100.0 + i for i in range(40)}
        end = D0 + timedelta(days=39)
        self.assertAlmostEqual(calc.change(s, end, 30), (139 / 109 - 1) * 100)
        self.assertIsNone(calc.change(s, end, 90))
        r, n = calc.ratio(s, end, 7, 30)
        self.assertEqual(n, 30)
        self.assertGreater(r, 1)

    def test_spread(self):
        from worker.history import calc
        sp = calc.spread([-20, -5, 0, 10, 40])
        self.assertEqual((sp["n"], sp["median"], sp["p25"], sp["p75"]), (5, 0, -5, 10))
        self.assertAlmostEqual(sp["above_15"], 0.2)
        self.assertEqual(calc.spread([])["n"], 0)


def seed_history(conn, tag: str, *, validated: bool = True) -> dict:
    """A coin with a year of archive closes, BTC beside it, two graded
    reports, a thesis that broke, an adopted theme it belongs to with a
    review and a radar row, and a CoinMarketCap category. Returns the ids."""
    c = conn
    cg = f"coin-h-{tag}"
    status = "watchlist" if validated else "scouted"
    sid = c.execute("""insert into subjects (kind, identifier, name, symbol, status) values ('coin', %s, '[Coin H]', 'CH', %s)
                       returning id::text""", (cg, status)).fetchone()["id"]
    cmc_id = int(tag[:6], 16) % 1000000 + 7000000
    c.execute("""insert into subject_tokens (subject_id, coingecko_id, source, confidence, cmc_id) values (%s, %s, 'test', 1, %s)""",
              (sid, cg, cmc_id))
    for i in range(366):
        day = D0 + timedelta(days=i)
        c.execute("""insert into theme_member_daily (coingecko_id, day, price_usd, volume_usd, market_cap) values (%s, %s, %s, %s, %s)
                     on conflict (coingecko_id, day) do update set price_usd = excluded.price_usd""",
                  (cg, day, wave(i), 1e6 * (1 + (i % 7) / 10), 1e8 * wave(i) / 10))
        c.execute("""insert into theme_member_daily (coingecko_id, day, price_usd) values ('bitcoin', %s, %s)
                     on conflict (coingecko_id, day) do nothing""", (day, 60000 + i * 10))
    job = c.execute("insert into jobs (kind, subject, status, subject_id) values ('research', '{}', 'done', %s) returning id::text", (sid,)).fetchone()["id"]
    reports = []
    for k, (direction, conf, ago) in enumerate((("neutral", 0.25, 40), ("undervalued", 0.35, 12))):
        run = c.execute("""insert into runs (id, job_id, status, model, prompt_version, subject_id) values (gen_random_uuid(), %s, 'done', 'm', 'p', %s)
                           returning id::text""", (job, sid)).fetchone()["id"]
        rid = c.execute("""insert into reports (subject_id, run_id, direction, confidence, value_word, created_at)
                           values (%s, %s, %s, %s, 'neutral', %s) returning id::text""",
                        (sid, run, direction, conf, TODAY - timedelta(days=ago))).fetchone()["id"]
        reports.append(rid)
        c.execute("""insert into retro_outcomes (report_id, horizon_days, benchmark, excess_return_pct, direction_correct, graded_at)
                     values (%s, 7, 'BTC', %s, %s, now())""", (rid, -4.0 + 10 * k, k == 0))
    tid = c.execute("""insert into thesis (subject_id, version, status, stance, horizon_months, headline, body, created_at)
                       values (%s, 1, 'broken', 'hold', 12, 'h', 'b', %s) returning id::text""", (sid, TODAY - timedelta(days=90))).fetchone()["id"]
    c.execute("""insert into thesis_predicate (thesis_id, predicate_id, kind, claim, spec, severity, state)
                 values (%s, 'holds_above_low', 'hard', 'The price holds well clear of its 52 week low', '{}', 'fatal', 'breached')""", (tid,))
    c.execute("""insert into thesis_event (thesis_id, predicate_id, kind, detail, created_at) values (%s, 'holds_above_low', 'breach', '{}', %s)""",
              (tid, TODAY - timedelta(days=60)))
    th_sub = c.execute("""insert into subjects (kind, identifier, name, status) values ('theme', %s, '[Theme H]', 'theme') returning id::text""",
                       (f"theme-h-{tag}",)).fetchone()["id"]
    theme = c.execute("""insert into themes (subject_id, slug, name, source, status, adopted_at) values (%s, %s, '[Theme H]', 'operator', 'active', now())
                         returning id::text""", (th_sub, f"theme-h-{tag}")).fetchone()["id"]
    c.execute("""insert into theme_members (theme_id, coingecko_id, symbol, name, role, numbers) values
                 (%s, %s, 'ch', '[Coin H]', 'member', %s), (%s, %s, 'cj', '[Coin J]', 'member', %s)""",
              (theme, cg, json.dumps({"rel_btc_30d": 12.5, "rel_btc_7d": 3.0, "vol_ratio": 1.4}),
               theme, f"coin-j-{tag}", json.dumps({"rel_btc_30d": 20.0})))
    review = c.execute("""insert into theme_reviews (day, status) values (%s, 'done') on conflict (day) do update set status = 'done' returning id::text""",
                       (TODAY - timedelta(days=500 + int(tag[:4], 16) % 3000),)).fetchone()["id"]
    c.execute("""insert into theme_review_items (review_id, theme_id, stage, prev_stage, facts) values (%s, %s, 'building', 'emerging', %s)""",
              (review, theme, json.dumps({"basket_30d": 8.0, "basket_7d": 1.5, "breadth_30d": 60, "members": 2, "leader": "[Coin J]", "benchmark": "BTC"})))
    c.execute("""insert into trend_radar (day, market, key, kind, name, days_seen, theme_id) values (current_date, 'crypto', %s, 'now', '[Theme H]', 4, %s)""",
              (f"theme-h-{tag}", theme))
    c.execute("""insert into cmc_asset_info (cmc_id, slug, name, symbol, tags, category) values (%s, %s, '[Coin H]', 'CH', %s, 'token')
                 on conflict (cmc_id) do nothing""", (cmc_id, f"coin-h-{tag}", json.dumps([{"name": f"[Category H {tag}]", "group": "CATEGORY"}])))
    for i in range(5):
        c.execute("""insert into cmc_category_daily (day, category_id, name, market_cap) values (%s, %s, %s, %s)
                     on conflict (day, category_id) do nothing""", (TODAY - timedelta(days=5 - i), f"cat-h-{tag}", f"[Category H {tag}]", 1e9 * (1 + i / 50)))
    return {"sid": sid, "cg": cg, "theme": theme, "thesis": tid, "reports": reports}


@unittest.skipUnless(DSN, "MANDATE_RESEARCH_TEST_DSN not set")
class CardTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.conn = replay.connect(DSN)
        replay.migrate(cls.conn)

    def test_the_card_for_a_validated_coin(self):
        from worker.history import build
        ids = seed_history(self.conn, uuid.uuid4().hex)
        card = build(self.conn, ids["sid"], today=TODAY)
        text = card.text
        self.assertTrue(card.reason)
        self.assertIn("HISTORY CARD for CH", text)
        self.assertIn("one market regime", text)
        self.assertIn("PRICE (the theme member archive, 366 daily closes", text)
        self.assertIn("against BTC", text)
        self.assertIn("CYCLES (swings of 25% or more", text)
        self.assertIn("Drawdowns of 30% or more", text)
        self.assertIn("PRIOR CALLS ON THIS ASSET (the newest 2 reports", text)
        self.assertIn("Record: 7 days 1 of 2 right (n=2)", text)
        self.assertIn('broke', text)
        self.assertIn("The price holds well clear of its 52 week low", text)
        self.assertIn("over 7 days", text)
        self.assertIn("[Theme H] (active), stage building (was emerging)", text)
        self.assertIn("rank 2 of 2", text)
        self.assertIn("Trend radar: seen on 4 of the last 5 days", text)
        self.assertIn("CATEGORY", text)
        self.assertIn("n=5 days", text)
        for dash in (chr(0x2014), chr(0x2013)):
            self.assertNotIn(dash, text)
        # compact: about 2,500 tokens at most, measured at four characters a token
        self.assertLess(card.tokens, 2500)
        print(f"\nhistory card: {len(text)} characters, about {card.tokens} tokens")

    def test_an_unvalidated_discovery_gets_no_card(self):
        from worker.history import build, validation
        ids = seed_history(self.conn, uuid.uuid4().hex, validated=False)
        # the seed made it a member of an adopted theme, which validates it: take that away
        self.conn.execute("update theme_members set removed_at = now() where coingecko_id = %s", (ids["cg"],))
        self.assertIsNone(validation(self.conn, ids["sid"]))
        self.assertEqual(build(self.conn, ids["sid"], today=TODAY).text, "")

    def test_the_rule_names_its_reason(self):
        from worker.history import validation
        c = self.conn
        tag = uuid.uuid4().hex[:8]

        def subject(status: str, kind: str = "coin") -> str:
            return c.execute("insert into subjects (kind, identifier, name, status) values (%s, %s, '[Coin V]', %s) returning id::text",
                             (kind, f"coin-v-{tag}-{uuid.uuid4().hex[:6]}", status)).fetchone()["id"]
        self.assertEqual(validation(c, subject("position")), "status position")
        self.assertIsNone(validation(c, subject("scouted")))
        # a scout pick alone is not validated; an approval at sign-off is
        picked = subject("researched")
        c.execute("""insert into candidates (chain, identifier, name, feed, kind, status, subject_id) values ('solana', %s, '[Coin V]', 'test', 'coin', 'picked', %s)""",
                  (f"cand-{tag}", picked))
        self.assertIsNone(validation(c, picked))
        c.execute("update candidates set signoff_decision = 'approved' where subject_id = %s", (picked,))
        self.assertEqual(validation(c, picked), "approved at sign-off")
        # a fresh Portfolio idea is not; moved to the operator's own list it is
        idea = subject("watchlist")
        ideas_list = c.execute("""insert into watchlists (owner, name, purpose) values ('mandate', 'Portfolio ideas', 'portfolio_ideas')
                                  on conflict (purpose) where purpose is not null do update set name = watchlists.name returning id::text""").fetchone()["id"]
        item = c.execute("insert into watchlist_items (watchlist_id, subject_id, added_by) values (%s, %s, 'mandate') returning id::text",
                         (ideas_list, idea)).fetchone()["id"]
        c.execute("""insert into portfolio_ideas (subject_id, key, market, source_subject_id, watchlist_item_id, reason)
                     values (%s, %s, 'crypto', %s, %s, 'a peer')""", (idea, f"idea-{tag}", picked, item))
        self.assertIsNone(validation(c, idea))
        mine = c.execute("insert into watchlists (owner, name) values ('user', %s) returning id::text", (f"[List {tag}]",)).fetchone()["id"]
        c.execute("insert into watchlist_items (watchlist_id, subject_id, added_by) values (%s, %s, 'user')", (mine, idea))
        self.assertEqual(validation(c, idea), "on a watchlist")

    def _run_for(self, sid: str) -> str:
        job = self.conn.execute("insert into jobs (kind, subject, subject_id) values ('research', '{}', %s) returning id::text", (sid,)).fetchone()["id"]
        return self.conn.execute("""insert into runs (id, job_id, status, model, prompt_version, subject_id) values (gen_random_uuid(), %s, 'running', 'm', 'p', %s)
                                    returning id::text""", (job, sid)).fetchone()["id"]

    def test_the_asset_history_tool_answers_a_section_and_refuses_a_discovery(self):
        import asyncio
        import tempfile
        from pathlib import Path
        from worker.tools import ToolContext, dispatch
        ids = seed_history(self.conn, uuid.uuid4().hex)
        run = self._run_for(ids["sid"])
        ctx = ToolContext(run, Path(tempfile.mkdtemp()), self.conn, [], snapshots={})
        out, ok = asyncio.run(dispatch(ctx, "asset_history", {"section": "calls"}))
        self.assertTrue(ok)
        self.assertIn("PRIOR CALLS ON THIS ASSET", out)
        self.assertNotIn("CYCLES", out)
        self.assertIn(f"mandate://history/{ids['sid']}/", out)
        self.assertEqual(len(ctx.snapshots), 1)
        other = seed_history(self.conn, uuid.uuid4().hex, validated=False)
        self.conn.execute("update theme_members set removed_at = now() where coingecko_id = %s", (other["cg"],))
        ctx2 = ToolContext(self._run_for(other["sid"]), Path(tempfile.mkdtemp()), self.conn, [], snapshots={})
        out, ok = asyncio.run(dispatch(ctx2, "asset_history", {}))
        self.assertIn("not validated", out)

    def test_the_thesis_build_gets_the_card_and_what_followed_each_break(self):
        from unittest import mock
        from worker.thesis import engine
        ids = seed_history(self.conn, uuid.uuid4().hex)
        pack = {"subject_id": ids["sid"], "ticker": "CH", "portfolio_id": None,
                "prior_thesis": {"present": True, "versions": [{"version": 1, "status": "broken", "created_at": "2023-10-04", "trips": 0,
                                                                "breaks": [{"predicate_id": "holds_above_low", "claim": "The price holds",
                                                                            "severity": "fatal", "at": "2023-11-03"}]}]}}
        with mock.patch.object(engine, "_book_conn", return_value=self.conn):
            engine.attach_history(pack, today=TODAY)
        self.assertIn("HISTORY CARD for CH", pack["history_card"])
        self.assertGreater(pack["history_tokens"], 100)
        digest = engine.render_prior_thesis(pack)
        self.assertIn("After it: price", digest)
        self.assertIn("HISTORY CARD, COMPUTED IN CODE", engine.render_history(pack))


if __name__ == "__main__":
    unittest.main()
