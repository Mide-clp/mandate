"""Themes, worker side: the theme.*
metrics on the recorded privacy run (CoinGecko daily data, 13 Oct 2025 to
12 Oct 2026, core/internal/themes/testdata/privacy_2026.json), the
theme_draft call's schema and its daily cap, a thesis built for a theme
with theme.* predicates, the predicate check on them (and the weekly soft
cadence), the Scout sending a theme's coin to sign-off, and the themes
stage switch. Every model reply is canned; nothing reaches an AI service.
The database tests need a throwaway Postgres (MANDATE_RESEARCH_TEST_DSN, never
Mandate)."""
from __future__ import annotations

import json
import tempfile
import unittest
import uuid
from datetime import date, datetime, timezone
from pathlib import Path

from tests import scripted as replay

DSN = replay.safe_dsn()
FIXTURE = Path(__file__).resolve().parents[2] / "core" / "internal" / "themes" / "testdata" / "privacy_2026.json"
# The tests' frozen today: the day after the fixture's last price, at the
# monitor's 21:30 UTC run. Theme rows are dated from it, never the wall clock.
TODAY = datetime(2026, 10, 13, 21, 30, tzinfo=timezone.utc)
THEME_DETECTED = datetime(2026, 9, 13, tzinfo=timezone.utc)


def fixture_series() -> dict:
    d = json.loads(FIXTURE.read_text())["coins"]
    return {c: {date.fromisoformat(r[0]): (r[1], r[2], r[3]) for r in rows} for c, rows in d.items()}


GOOD_DRAFT = {
    "name": "Privacy re\u2014rating",
    "merge": ["privacy-coins", "not-a-known-category"],
    "claim": "Privacy coins are re-rating against BTC as shielded value gets new routes.",
    "drivers": ["ZEC shielded usage grew", "Swap routes into shielded ZEC", "Exchange relistings"],
    "search_terms": ["zcash shielded", "privacy coins", "NEAR intents zcash"],
    "expressions": [
        {"coingecko_id": "zcash", "symbol": "zec", "role": "leader", "why": "Largest move against BTC"},
        {"coingecko_id": "near", "symbol": "near", "role": "catch_up", "why": "Correlated, still behind"},
        {"coingecko_id": "solana", "symbol": "sol", "role": "leader", "why": "not a member"},
        {"coingecko_id": "railgun", "symbol": "rail", "role": "shovel", "why": "Private DeFi rail"},
        {"coingecko_id": "secret", "symbol": "scrt", "role": "shovel", "why": "Private compute"},
        {"coingecko_id": "fictional-rail-one", "symbol": "fro", "role": "shovel", "why": "A rail"},
        {"coingecko_id": "fictional-rail-two", "symbol": "frt", "role": "shovel", "why": "One too many"},
        {"coingecko_id": "BAD ID", "role": "shovel", "why": "malformed"},
    ],
    "invalidation": ["The basket gives back against BTC for a week", "Only the leader is still moving",
                     "A top exchange delists ZEC"],
}

MEMBERS = [{"coingecko_id": "zcash", "role": "leader"}, {"coingecko_id": "near", "role": "catch_up"},
           {"coingecko_id": "monero", "role": "member"}, {"coingecko_id": "dash", "role": "member"}]


class MetricTests(unittest.TestCase):
    """The contract's definitions on the recorded data: the numbers the
    plan's backtest quotes."""

    @classmethod
    def setUpClass(cls):
        cls.s = fixture_series()

    def test_zcash_leader_breakout_on_23_august(self):
        from worker.themes import metrics as m
        btc = self.s["bitcoin"]
        rel = m.rel_btc(self.s["zcash"], btc, 30, date(2026, 8, 23))
        self.assertAlmostEqual(rel, 34.4, delta=0.1)
        self.assertGreaterEqual(m.vol_ratio(self.s["zcash"], btc, date(2026, 8, 23)), 1.5)
        self.assertGreater(self.s["zcash"][date(2026, 8, 23)][1], 1e9)
        self.assertLess(m.rel_btc(self.s["zcash"], btc, 30, date(2026, 8, 22)), 30, "23 August is the first day it fires")

    def test_near_qualifies_as_catch_up_on_25_august(self):
        from worker.themes import metrics as m
        btc = self.s["bitcoin"]
        self.assertAlmostEqual(m.corr_30(self.s["zcash"], self.s["near"], btc, date(2026, 8, 25)), 0.43, delta=0.01)
        self.assertLess(m.corr_30(self.s["zcash"], self.s["near"], btc, date(2026, 8, 23)), 0.4)
        lead = m.rel_btc(self.s["zcash"], btc, 30, date(2026, 8, 25))
        self.assertLess(m.rel_btc(self.s["near"], btc, 30, date(2026, 8, 25)), lead / 2)

    def test_basket_breadth_and_missing_history(self):
        from worker.themes import metrics as m
        btc = self.s["bitcoin"]
        mem = {k: self.s[k] for k in ("zcash", "near", "monero", "dash")}
        at = date(2026, 9, 25)
        rels = sorted(m.rel_btc(v, btc, 30, at) for v in mem.values())
        self.assertAlmostEqual(m.basket_rel_btc(mem, btc, 30, at), (rels[1] + rels[2]) / 2)
        self.assertEqual(m.breadth_30d(mem, btc, at), 100.0 * sum(1 for r in rels if r > 10) / 4)
        self.assertIsNone(m.rel_btc(self.s["zcash"], btc, 30, date(2025, 10, 20)), "no day D-30 is no number")
        self.assertIsNone(m.news_velocity({}))
        self.assertAlmostEqual(m.news_velocity({date(2026, 10, d): 10 for d in range(1, 13)}), (10 * 7 / 7) / (120 / 28))

    def test_drawdown_and_share(self):
        from worker.themes import metrics as m
        btc = self.s["bitcoin"]
        dd = m.drawdown_pct(self.s["zcash"], btc, date(2026, 8, 23))
        peak = max(p for d, (p, _, _) in self.s["zcash"].items() if d >= date(2026, 8, 23))
        self.assertAlmostEqual(dd, (1 - self.s["zcash"][date(2026, 10, 12)][0] / peak) * 100)
        cat = {date(2026, 9, 1): 10.0, date(2026, 10, 1): 15.0}
        tot = {date(2026, 9, 1): 100.0, date(2026, 10, 1): 100.0}
        self.assertAlmostEqual(m.share_change_30d(cat, tot), 50.0)


class DraftSchemaTests(unittest.TestCase):
    def test_a_good_draft_is_cleaned(self):
        from worker.themes.draft import validate
        out, offences = validate(GOOD_DRAFT, MEMBERS, {"privacy", "privacy-coins"})
        self.assertEqual(offences, [])
        self.assertNotIn("\u2014", out["name"])
        self.assertEqual(out["merge"], ["privacy-coins"], "only categories the prompt listed can merge")
        roles = [(e["coingecko_id"], e["role"]) for e in out["expressions"]]
        self.assertIn(("zcash", "leader"), roles)
        self.assertNotIn(("solana", "leader"), roles, "a leader must be a member")
        self.assertEqual(sum(1 for _, r in roles if r == "shovel"), 3, "at most three shovels")
        self.assertTrue(any("BAD ID" in n or "dropped" in n for n in out["notes"]))

    def test_a_bad_draft_is_refused(self):
        from worker.themes.draft import validate
        bad = dict(GOOD_DRAFT, name="x" * 60, claim="", drivers=["one"], search_terms=[], invalidation="none")
        out, offences = validate(bad, MEMBERS, set())
        self.assertIsNone(out)
        text = "; ".join(offences)
        for want in ("name is 60 characters", "claim is empty", "1 drivers", "0 search terms", "0 invalidation"):
            self.assertIn(want, text)
        self.assertEqual(validate("nope", MEMBERS, set()), (None, ["the reply was not a JSON object"]))

    def test_prompt_carries_members_and_headlines(self):
        from worker.themes.draft import build_prompt
        theme = {"name": "privacy", "source": "category", "category_ids": ["privacy"], "evidence": {"leader": "zcash"}}
        p = build_prompt(theme, [{"coingecko_id": "zcash", "symbol": "ZEC", "role": "leader", "rel_btc_30d": 34.4}],
                         [], [{"title": "Fictional headline about shielded pools", "published": "2026-08-20"}], [])
        self.assertIn("zcash ZEC leader 34.4", p)
        self.assertIn("Fictional headline about shielded pools", p)
        self.assertNotIn("\u2014", p)


class StageTests(unittest.TestCase):
    def test_kinds_and_labels(self):
        from worker import budgets, db
        self.assertIn("theme_draft", db.KNOWN_KINDS)
        self.assertEqual(db.STAGE_KINDS["themes"], ("theme_draft", "theme_note", "theme_upside"))
        self.assertEqual(budgets.LABELS["themes"], "Themes")
        self.assertEqual(budgets.stage_of("theme_draft"), "themes")

    def test_themes_are_held_until_switched_on(self):
        from worker import db

        class Conn:
            def __init__(self, settings):
                self.settings = settings

            def execute(self, sql, args=None):
                class R:
                    def __init__(s, rows):
                        s.rows = rows

                    def fetchall(s):
                        return s.rows

                    def fetchone(s):
                        return s.rows[0] if s.rows else None
                if "like 'pause" in sql:
                    return R([])
                return R([{"value": self.settings[args[0]]}] if args[0] in self.settings else [])
        _, held = db.paused(Conn({}))
        self.assertIn("theme_draft", held, "off until the operator turns Themes on")
        _, held = db.paused(Conn({"themes_enabled": False}))
        self.assertIn("theme_draft", held)
        _, held = db.paused(Conn({"themes_enabled": True}))
        self.assertNotIn("theme_draft", held)

    def test_weekly_cadence(self):
        from worker.thesis.monitor import weekly_due
        soft = {"kind": "soft", "spec": {"cadence": "weekly"}, "last_checked_at": "2026-10-12T21:30:00Z"}
        tuesday = datetime(2026, 10, 13, 21, 30, tzinfo=timezone.utc)
        due, nxt = weekly_due(soft, tuesday)
        self.assertFalse(due)
        self.assertEqual(nxt, "2026-10-19")
        self.assertTrue(weekly_due(soft, datetime(2026, 10, 19, 21, 30, tzinfo=timezone.utc))[0], "Mondays")
        self.assertTrue(weekly_due(dict(soft, last_checked_at=None), tuesday)[0], "never judged")
        self.assertTrue(weekly_due(dict(soft, last_checked_at="2026-10-06T21:30:00Z"), tuesday)[0], "a week old")
        self.assertTrue(weekly_due({"kind": "soft", "spec": {}}, tuesday)[0], "daily by default")
        self.assertTrue(weekly_due({"kind": "hard", "spec": {"cadence": "weekly"}}, tuesday)[0])

    def test_registry_and_freeze_for_themes(self):
        from worker.facts import pack
        from worker.thesis import engine
        names = pack.metrics_for_asset("theme", "crypto")
        self.assertEqual(len(names), 10)
        self.assertEqual(len(pack.metrics_for_asset("theme")), 14, "both markets' theme metrics")
        self.assertTrue(all(n.startswith("theme.") for n in names))
        self.assertNotIn("theme.breadth_30d", pack.metrics_for_asset("crypto"))
        prompt = pack.registry_for_prompt("theme")
        self.assertIn("theme.basket_rel_btc_30d", prompt)
        body = " ".join(["word"] * 320)
        obj = {"headline": "Privacy coins re-rate against BTC.", "body": body, "entry_context": "Lead with ZEC.",
               "stance": "accumulate", "conviction": 3, "horizon_months": 12, "confidence": "medium",
               "predicates": [
                   {"id": "basket", "kind": "hard", "claim": "Basket holds", "metric": "theme.basket_rel_btc_30d",
                    "op": "lt", "threshold": -15, "persistence": {"consecutive_checks": 5}, "severity": "structural",
                    "breach_means": "The re-rating reversed."},
                   {"id": "price", "kind": "hard", "claim": "Price holds", "metric": "price.spot",
                    "op": "lt", "threshold": 1, "persistence": {"consecutive_checks": 3}, "severity": "watch",
                    "breach_means": "x"},
                   {"id": "delist", "kind": "soft", "claim": "No delisting", "search_queries": ["zcash delisting"],
                    "judge_rubric": "A dated announcement confirmed by 2 outlets.", "confirm_sources": 2,
                    "severity": "fatal", "breach_means": "Access is gone."}]}
        out = engine.validate_thesis(obj, {"asset_type": "theme", "ticker": "PRIVACY", "metrics": {}}, ctx={},
                                     evaluate=False)
        self.assertFalse(out["ok"])
        self.assertTrue(any("price.spot" in o and "does not apply" in o for o in out["offences"]))
        self.assertFalse(any("entry_context" in o for o in out["offences"]), "a theme has no position to cite")
        soft = [p for p in out["predicates"] if p["kind"] == "soft"][0]
        self.assertEqual(soft["cadence"], "weekly")
        self.assertEqual(out["thesis"]["horizon_months"], 3, "a theme lives 1 to 6 months")

    def test_theme_compile_prompt(self):
        from worker.thesis import engine
        pack = {"asset_type": "theme", "ticker": "PRIVACY", "market": {"theme_name": {"value": "Privacy", "source": "t"}},
                "metrics": {}}
        p = engine.build_theme_compile_prompt(pack, {"brief": "a brief", "research_mode": "corpus_only"}, {}, 3)
        self.assertIn('crypto market theme "Privacy"', p)
        self.assertIn("theme.basket_rel_btc_30d", p)
        self.assertNotIn("THE POSITION IS THE POINT", p)
        self.assertNotIn("\u2014", p)
        self.assertNotIn("\u2013", p)


def _compile_answer(user: str) -> dict:
    if "Compile one thesis" not in user:
        return {"text": "THE CLAIM. Privacy coins re-rate against BTC. DRIVERS. Dated items. FALSIFIERS. The basket gives back."}
    body = ("The claim is that privacy coins re-rate against BTC together. " * 30).strip()
    return {
        "headline": "Privacy coins re-rate against BTC while the basket and breadth hold.",
        "body": body, "entry_context": "ZEC leads; NEAR lags and needs a deep dive before anyone acts.",
        "stance": "accumulate", "conviction": 3, "horizon_months": 3, "confidence": "medium",
        "predicates": [
            {"id": "basket_gives_back", "kind": "hard", "claim": "The basket keeps pace with BTC",
             "metric": "theme.basket_rel_btc_30d", "params": {}, "op": "lt", "threshold": -20,
             "persistence": {"consecutive_checks": 5}, "severity": "structural",
             "breach_means": "The re-rating has reversed. It is not one weak day."},
            {"id": "breadth_collapses", "kind": "hard", "claim": "More than the leader moves",
             "metric": "theme.breadth_30d", "params": {}, "op": "lt", "threshold": 10,
             "persistence": {"consecutive_checks": 5}, "severity": "structural",
             "breach_means": "Only the leader is moving. The theme is one coin."},
            {"id": "leader_breaks", "kind": "hard", "claim": "ZEC holds within 95 percent of its high",
             "metric": "theme.leader_drawdown_pct", "params": {"coin": "zcash"}, "op": "gt", "threshold": 95,
             "persistence": {"consecutive_checks": 3}, "severity": "watch",
             "breach_means": "The leader has broken. The theme lost its anchor."},
            {"id": "no_major_delisting", "kind": "soft", "claim": "No top 5 exchange delists ZEC",
             "search_queries": ["zcash delisting"], "judge_rubric": "A dated delisting confirmed by 2 outlets.",
             "confirm_sources": 2, "severity": "fatal", "breach_means": "Access is gone. The theme cannot trade."},
        ],
    }


@unittest.skipUnless(DSN, "MANDATE_RESEARCH_TEST_DSN not set")
class DatabaseTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.workspace = Path(tempfile.mkdtemp(prefix="themes-worker-"))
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
        self.conn.execute("delete from settings where key in ('themes_daily_ai_cap', 'themes_enabled', 'deep_dive_signoff')")
        self.tag = uuid.uuid4().hex[:8]
        self.btok = _book.bind(_book.Book(self.conn))

    def tearDown(self):
        from worker.facts import book as _book
        _book._CURRENT.reset(self.btok)
        self.conn.execute("update jobs set status = 'cancelled' where status in ('queued', 'running')")
        self.conn.execute("delete from settings where key in ('themes_daily_ai_cap', 'themes_enabled', 'deep_dive_signoff')")
        # earlier drafts of this run must not count against the next test's cap
        self.conn.execute("update runs set report = report - 'called' where prompt_version = 'theme-draft-v1'")
        replay.restore_state(self.conn, self.saved)

    def _theme(self, status: str = "candidate", name: str = "privacy") -> dict:
        slug = f"{name}-{self.tag}-{uuid.uuid4().hex[:4]}"
        sid = self.conn.execute("""insert into subjects (kind, identifier, name, status) values ('theme', %s, %s, 'theme')
                                   returning id::text""", (slug, name)).fetchone()["id"]
        # first detected a month before the frozen today (THEME_DETECTED), not
        # the database's now(): the fixture prices end on 12 Oct 2026, and a
        # theme first seen after that has no price since its start
        tid = self.conn.execute(
            """insert into themes (subject_id, slug, name, source, category_ids, status, evidence, first_detected_at)
               values (%s, %s, %s, 'category', %s, %s, %s, %s) returning id::text""",
            (sid, slug, name, [f"privacy-{self.tag}"], status, json.dumps({"leader": "zcash", "rel_btc_30d": 34.4}),
             THEME_DETECTED)).fetchone()["id"]
        for i, (coin, role) in enumerate([("zcash", "leader"), ("near", "catch_up"), ("monero", "member"), ("dash", "member")]):
            self.conn.execute("""insert into theme_members (theme_id, coingecko_id, symbol, role, rank, numbers)
                                 values (%s, %s, %s, %s, %s, %s)""",
                              (tid, coin, coin[:4].upper(), role, i + 1, json.dumps({"rel_btc_30d": 10.0 * (4 - i)})))
        return {"id": tid, "subject_id": sid, "slug": slug}

    def _draft_job(self, theme: dict) -> dict:
        return self.conn.execute("""insert into jobs (kind, subject, priority, subject_id, status, started_at)
                                    values ('theme_draft', %s, 1, %s, 'running', now()) returning *""",
                                 (json.dumps({"theme_id": theme["id"], "subject_id": theme["subject_id"], "reason": "detected"}),
                                  theme["subject_id"])).fetchone()

    def test_theme_metrics_from_the_tables(self):
        from worker.facts import pack
        from worker.themes import metrics as m
        t = self._theme("active")
        ctx = pack.build_ctx(None, t["subject_id"], "theme")
        self.assertEqual(ctx["asset_type"], "theme")
        got = pack.evaluate_metric("theme.basket_rel_btc_30d", ctx["ticker"], {}, ctx)
        s = fixture_series()
        want = m.basket_rel_btc({k: s[k] for k in ("zcash", "near", "monero", "dash")}, s["bitcoin"], 30)
        self.assertTrue(got["ok"], got)
        self.assertAlmostEqual(got["value"], want)
        lead = pack.evaluate_metric("theme.leader_rel_btc_30d", ctx["ticker"], {}, ctx)
        self.assertAlmostEqual(lead["value"], m.rel_btc(s["zcash"], s["bitcoin"], 30), msg="the leader by default")
        corr = pack.evaluate_metric("theme.corr_30d", ctx["ticker"], {"a": "zcash", "b": "near"}, ctx)
        self.assertTrue(corr["ok"])
        share = pack.evaluate_metric("theme.mcap_share_change_30d", ctx["ticker"], {}, ctx)
        self.assertFalse(share["ok"], "no category snapshots: unavailable, never estimated")
        coin = pack.evaluate_metric("theme.breadth_30d", "ZEC", {}, {"asset_type": "crypto", "ticker": "ZEC"})
        self.assertFalse(coin["ok"])

    def test_draft_proposes_and_the_cap_stops_the_next(self):
        from worker.thesis.llm import FakeCaller
        from worker.themes.draft import run_theme_draft
        self.conn.execute("insert into settings (key, value) values ('themes_daily_ai_cap', '1')")
        t = self._theme()
        other = self._theme(name="privacy-coins")
        self.conn.execute("update themes set category_ids = %s where id = %s", (["privacy-coins"], other["id"]))
        caller = FakeCaller({"classify": GOOD_DRAFT})
        out = run_theme_draft(self.conn, self._draft_job(t), caller=caller, headlines=lambda th, mem: [
            {"title": "Fictional headline", "published": "2026-08-20"}])
        self.assertTrue(out["ok"], out)
        self.assertEqual(len(caller.calls), 1)
        row = self.conn.execute("select status, name, draft, search_terms, category_ids from themes where id = %s", (t["id"],)).fetchone()
        self.assertEqual(row["status"], "proposed")
        self.assertEqual(row["name"], "Privacy re,rating")
        self.assertIn("privacy-coins", row["category_ids"])
        self.assertEqual(row["draft"]["claim"], GOOD_DRAFT["claim"])
        shovels = self.conn.execute("select coingecko_id, set_by, numbers from theme_members where theme_id = %s and role = 'shovel'",
                                    (t["id"],)).fetchall()
        self.assertEqual(len(shovels), 3)
        self.assertTrue(all(s["numbers"]["unverified"] and s["set_by"] == "draft" for s in shovels))
        self.assertEqual(self.conn.execute("select status from themes where id = %s", (other["id"],)).fetchone()["status"],
                         "dismissed", "the merged candidate is folded in")
        self.assertEqual(self.conn.execute("select count(*) as n from theme_event where theme_id = %s and kind = 'drafted'",
                                           (t["id"],)).fetchone()["n"], 1)
        third = self._theme(name="another")
        out = run_theme_draft(self.conn, self._draft_job(third), caller=caller, headlines=lambda th, mem: [])
        self.assertFalse(out["called"])
        self.assertIn("daily cap of 1", out["reason"])
        self.assertEqual(len(caller.calls), 1, "no model call past the cap")
        self.assertEqual(self.conn.execute("select status from themes where id = %s", (third["id"],)).fetchone()["status"], "candidate")

    def test_an_invalid_draft_writes_nothing(self):
        from worker.thesis.llm import FakeCaller
        from worker.themes.draft import run_theme_draft
        t = self._theme()
        job = self._draft_job(t)
        out = run_theme_draft(self.conn, job, caller=FakeCaller({"classify": {"name": "x"}}), headlines=lambda th, mem: [])
        self.assertFalse(out["ok"])
        self.assertEqual(self.conn.execute("select status, draft from themes where id = %s", (t["id"],)).fetchone(),
                         {"status": "candidate", "draft": None})
        self.assertEqual(self.conn.execute("select status from jobs where id = %s", (job["id"],)).fetchone()["status"], "failed")

    def _build(self, t: dict) -> dict:
        from worker.facts import llm as _llm
        from worker.thesis import engine
        from worker.thesis.llm import FakeCaller
        tok = _llm.bind(FakeCaller({"compile": _compile_answer}))
        orig = engine._theme_corpus
        engine._theme_corpus = lambda pack: {"articles": [], "article_count": 0, "sentiment": {"available": False}}
        try:
            return engine.build_thesis_blocking(None, t["subject_id"], 12, force=True, use_grounding=False, persist=True)
        finally:
            engine._theme_corpus = orig
            _llm.unbind(tok)

    def test_thesis_for_a_theme_and_its_check(self):
        from worker.thesis import monitor
        t = self._theme("active")
        out = self._build(t)
        self.assertTrue(out["ok"], out.get("offences") or out.get("error"))
        th = out["thesis"]
        self.assertEqual(th["subject_id"], t["subject_id"])
        self.assertEqual(th["horizon_months"], 3)
        preds = self.conn.execute("select predicate_id, kind, spec from thesis_predicate where thesis_id = %s", (th["id"],)).fetchall()
        hard = [p for p in preds if p["kind"] == "hard"]
        self.assertTrue(all(p["spec"]["metric"].startswith("theme.") for p in hard))
        soft = [p for p in preds if p["kind"] == "soft"]
        self.assertEqual(soft[0]["spec"]["cadence"], "weekly")
        # A breaking condition (any basket reading is above -1000) trips on the check; the weekly soft one waits.
        self.conn.execute("""update thesis_predicate set spec = jsonb_set(jsonb_set(spec, '{op}', '"gt"'), '{threshold}', '-1000')
                             where thesis_id = %s and predicate_id = 'basket_gives_back'""", (th["id"],))
        self.conn.execute("""update thesis_predicate set last_checked_at = '2026-10-12T21:30:00Z'
                             where thesis_id = %s and kind = 'soft'""", (th["id"],))
        res = monitor.check_thesis_now(th["id"], {"now": TODAY})
        by = {tr["predicate_id"]: tr for tr in res["traces"]}
        self.assertIn(by["basket_gives_back"]["state"], ("tripping", "breached"))
        self.assertEqual(by["breadth_collapses"]["state"], "holding")
        self.assertTrue(by["no_major_delisting"]["skipped"])
        self.assertIn("next on Monday 2026-10-19", by["no_major_delisting"]["reason"])
        row = self.conn.execute("select state, trip_count from thesis_predicate where thesis_id = %s and predicate_id = 'basket_gives_back'",
                                (th["id"],)).fetchone()
        self.assertEqual((row["state"], row["trip_count"]), ("tripping", 1))

    def test_a_theme_coin_rated_one_waits_for_signoff(self):
        from worker import db, live, prices
        from worker.config import SETTINGS
        from worker.scout import run_scout
        replies = json.loads((replay.FIXTURES / "replies.json").read_text())
        scout = replies["scout"]
        content = json.loads(scout["choices"][0]["message"]["content"])
        content["priority"] = 1
        scout["choices"][0]["message"]["content"] = json.dumps(content)
        ident = f"fictional-coin-{self.tag}"
        cid = self.conn.execute(
            """insert into candidates (chain, identifier, name, feed, feeds, kind, status, gate_passed)
               values (null, %s, 'Fictional Coin', 'theme', array['theme'], 'coin', 'gated', true) returning id::text""",
            (ident,)).fetchone()["id"]
        self.conn.execute("insert into jobs (kind, subject, priority) values ('scout', %s, 1)",
                          (json.dumps({"candidate_id": cid, "kind": "coin", "identifier": ident, "name": "Fictional Coin"}),))
        live.load(self.conn)
        prices.set_table(prices.embedded())
        orig = SETTINGS.__class__.has_key
        SETTINGS.__class__.has_key = lambda self, p: p == "deepseek"
        try:
            with replay.recorded(replies):
                run_scout(self.conn, db.claim_job(self.conn, "test"))
        finally:
            SETTINGS.__class__.has_key = orig
        c = self.conn.execute("select status, priority from candidates where id = %s", (cid,)).fetchone()
        self.assertEqual((c["status"], c["priority"]), ("awaiting_signoff", 1))
        self.assertEqual(self.conn.execute("select count(*) as n from jobs where kind = 'research' and subject->>'candidate_id' = %s",
                                           (cid,)).fetchone()["n"], 0)

    def test_research_block_for_a_theme_coin(self):
        from worker.themes.research import block
        t = self._theme("proposed")
        self.conn.execute("update themes set status = 'dismissed' where id <> %s", (t["id"],))
        self.conn.execute("update themes set draft = %s where id = %s",
                          (json.dumps({"claim": "Privacy re-rates.", "invalidation": ["The basket gives back"]}), t["id"]))
        text = block(self.conn, {"kind": "coin", "identifier": "near"}, None)
        self.assertIn("catching up", text)
        self.assertIn("not adopted yet", text)
        self.assertIn("Privacy re-rates.", text)
        self.assertIn("The basket gives back", text)
        self.assertEqual(block(self.conn, {"kind": "coin", "identifier": f"nothing-{self.tag}"}, None), "")


if __name__ == "__main__":
    unittest.main()
