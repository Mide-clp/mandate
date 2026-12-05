"""Sentiment history (worker.history.sentiment): community counts read back
from stored evidence as daily series, their trend only from two dated
readings, the tone, the market's mood. Synthetic rows, placeholder names."""
from __future__ import annotations

import unittest
import uuid
from datetime import date, datetime, timedelta, timezone

from tests import scripted as replay

DSN = replay.safe_dsn()


class ParseTests(unittest.TestCase):
    def test_typed_tool_excerpts(self):
        from worker.history.sentiment import parse_pairs
        got = parse_pairs("telegram_subscribers 2103 subscribers; telegram_posts_last_7d 0; telegram_newest_post 2026-10-03; "
                          "coingecko_watchlist_users 312,947 users; coingecko_sentiment_up 80.0 percent; discord_online_share 5.9 percent")
        self.assertEqual(got, {"telegram_subscribers": 2103, "telegram_posts_last_7d": 0, "coingecko_watchlist_users": 312947,
                               "coingecko_sentiment_up": 80.0})
        self.assertEqual(parse_pairs("The community looks small."), {})

    def test_trend_needs_two_readings(self):
        from worker.history.sentiment import trend_line
        d = date(2026, 10, 12)
        self.assertIn("one reading: no trend yet", trend_line("Telegram subscribers", "count", {d: 2103}))
        line = trend_line("Telegram subscribers", "count", {d: 2103, d + timedelta(days=10): 2140})
        self.assertIn("2,140 on 2026-10-22 against 2,103 on 2026-10-12, up +1.8% over 10 days (2 readings)", line)
        self.assertIn("down -5 pts", trend_line("Votes up", "percent", {d: 80, d + timedelta(days=3): 75}))


@unittest.skipUnless(DSN, "MANDATE_RESEARCH_TEST_DSN not set")
class SeriesTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.conn = replay.connect(DSN)
        replay.migrate(cls.conn)

    def test_the_card_carries_the_trend(self):
        from worker.history import build
        c = self.conn
        tag = uuid.uuid4().hex[:8]
        sid = c.execute("insert into subjects (kind, identifier, name, symbol, status) values ('coin', %s, '[Coin S]', 'CS', 'watchlist') returning id::text",
                        (f"coin-s-{tag}",)).fetchone()["id"]
        job = c.execute("insert into jobs (kind, subject, status, subject_id) values ('research', '{}', 'done', %s) returning id::text", (sid,)).fetchone()["id"]
        run = c.execute("insert into runs (id, job_id, status, model, prompt_version, subject_id) values (gen_random_uuid(), %s, 'done', 'm', 'p', %s) returning id::text",
                        (job, sid)).fetchone()["id"]
        now = datetime.now(timezone.utc)
        for ago, subs, up in ((20, 2103, True), (3, 2140, True), (3, None, False)):
            at = now - timedelta(days=ago)
            excerpt = f"telegram_subscribers {subs} subscribers; telegram_posts_last_7d 2" if subs else "Most posts are reposts of one account."
            c.execute("""insert into evidence (run_id, subject, source_type, source_url, retrieved_at, claim, excerpt, supports, subject_id, component, created_at)
                         values (%s, '{}', 'primary', 'https://t.me/s/example', %s, 'a claim', %s, %s, %s, 'social', %s)""",
                      (run, at.isoformat(), excerpt, up, sid, at))
        c.execute("""insert into cmc_regime_daily (day, fear_greed, fear_greed_label) values (current_date - 1, 38, 'Fear')
                     on conflict (day) do nothing""")
        text = build(c, sid).text
        self.assertIn("SENTIMENT", text)
        self.assertIn("Telegram subscribers: 2,140", text)
        self.assertIn("up +1.8% over 17 days (2 readings)", text)
        self.assertIn("Telegram posts in 7 days", text)
        self.assertIn("Tone of its social and attention claims over 30 days: 2 supporting, 1 against (n=3)", text)
        self.assertIn("fear and greed", text)


if __name__ == "__main__":
    unittest.main()
