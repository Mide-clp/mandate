"""Research pipeline correctness, worker side. Every model reply here
is recorded (tests/scripted.py); nothing reaches an AI service.

Without MANDATE_RESEARCH_TEST_DSN only the pure tests run."""
from __future__ import annotations

import asyncio
import json
import tempfile
import unittest
import uuid
from decimal import Decimal
from pathlib import Path

from tests import scripted as replay

DSN = replay.safe_dsn()


class OutageClassTests(unittest.TestCase):
    def test_billing_and_quota_are_not_rate_limits(self):
        from worker.models import COOLDOWN_MINUTES, outage_class
        self.assertEqual(outage_class('deepseek 402: {"error":{"message":"Insufficient Balance"}}'), "billing")
        self.assertEqual(outage_class("anthropic 400: Your credit balance is too low to access the API"), "billing")
        self.assertEqual(outage_class("gemini 429: You exceeded your current quota, please check your plan and billing"), "billing")
        self.assertEqual(outage_class("gemini 429: Quota exceeded for metric generate_requests per minute"), "rate")
        self.assertEqual(outage_class("anthropic 429: rate_limit_error"), "rate")
        self.assertEqual(outage_class("anthropic 529: overloaded_error"), "outage")
        self.assertIsNone(outage_class("output failed validation: 1 validation error for RoleReport"))
        self.assertGreater(COOLDOWN_MINUTES["billing"], 10 * COOLDOWN_MINUTES["rate"])

    def test_has_credit(self):
        from worker.db import has_credit
        self.assertTrue(has_credit({"available": True, "balances": [{"currency": "USD", "total": "3.10"}]}))
        self.assertFalse(has_credit({"available": True, "balances": [{"currency": "USD", "total": "0.00"}]}))
        self.assertFalse(has_credit({"available": False, "balances": []}))
        self.assertFalse(has_credit(None))


class RetroGradeTests(unittest.TestCase):
    def test_grade(self):
        from worker.retro import grade
        self.assertEqual(grade("undervalued", 22.0), "right")
        self.assertEqual(grade("undervalued", -12.0), "wrong")
        self.assertEqual(grade("overvalued", -12.0), "right")
        self.assertEqual(grade("undervalued", 2.0), "flat")
        self.assertEqual(grade("neutral", 2.0), "right")
        self.assertEqual(grade(None, 50.0), "no_thesis")


class EstimateTests(unittest.TestCase):
    def test_unpriced_rows_carry_an_estimate_and_keep_their_reason(self):
        from datetime import datetime, timezone

        from worker import prices
        from worker.loops import LoopResult, counted, no_result_row, price_call
        table = prices.embedded()
        when = datetime(2026, 10, 11, 12, tzinfo=timezone.utc)
        unknown = price_call("deepseek", "deepseek-unlisted", {"prompt_tokens": 1000, "completion_tokens": 100}, when, table)
        self.assertIsNone(unknown.cost_usd)
        self.assertEqual(unknown.unpriced_reason, "no_price_row")
        self.assertGreater(unknown.estimated_usd, 0)
        lost = no_result_row("anthropic", "claude-sonnet-5-5", when, "timed out", table)
        self.assertEqual(lost.unpriced_reason, "no_result")
        self.assertGreater(lost.estimated_usd, 0)
        priced = price_call("deepseek", "deepseek-flash", {"prompt_tokens": 1000, "completion_tokens": 100}, when, table)
        self.assertIsNone(priced.estimated_usd)
        res = LoopResult(None, 2, rows=[priced, unknown])
        self.assertEqual(res.cost_usd, priced.cost_usd)  # the priced figure stays priced only
        self.assertEqual(counted([priced, unknown]), priced.cost_usd + unknown.estimated_usd)


@unittest.skipUnless(DSN, "MANDATE_RESEARCH_TEST_DSN not set")
class DatabaseTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.workspace = Path(tempfile.mkdtemp(prefix="pipeline-worker-"))
        replay.prepare_process(cls.workspace)
        from worker.config import SETTINGS
        SETTINGS.workspace = cls.workspace
        cls.conn = replay.connect(DSN)
        replay.migrate(cls.conn)

    def setUp(self):
        c = self.conn
        self.saved = replay.save_state(c)
        replay.seed_replay(c)
        # nothing else in the queue: each test sees only its own jobs
        c.execute("update jobs set status = 'cancelled' where status in ('queued', 'running')")

    def tearDown(self):
        replay.restore_state(self.conn, self.saved)

    # --- helpers ---

    def _candidate(self, status: str = "gated") -> dict:
        tag = uuid.uuid4().hex[:10]
        sid = self.conn.execute("""insert into subjects (kind, chain, identifier, name, status) values ('token', 'solana', %s, 'Replay Token', 'candidate')
                                   returning id::text""", (f"MINT{tag}",)).fetchone()["id"]
        cid = self.conn.execute(
            """insert into candidates (chain, identifier, name, feed, kind, status, subject_id, gate_passed)
               values ('solana', %s, 'Replay Token', 'test', 'token', %s, %s, true) returning id::text""",
            (f"MINT{tag}", status, sid)).fetchone()["id"]
        return {"id": cid, "subject_id": sid, "identifier": f"MINT{tag}"}

    def _scout_job(self, cand: dict) -> str:
        return self.conn.execute(
            """insert into jobs (kind, subject, priority, subject_id) values ('scout', %s, 1, %s) returning id::text""",
            (json.dumps({"candidate_id": cand["id"], "kind": "token", "chain": "solana", "identifier": cand["identifier"],
                         "name": "Replay Token"}), cand["subject_id"])).fetchone()["id"]

    # --- item 1: the scout ---

    def test_run_scout_from_a_recorded_reply_queues_research(self):
        from worker import db, live
        from worker.agents import load_registry
        from worker.scout import run_scout
        # sign-off off: the old behaviour, research queued by the scout itself
        # (with it on, test_signoff_pauses covers the wait)
        self.conn.execute("""insert into settings (key, value) values ('deep_dive_signoff', 'false')
                             on conflict (key) do update set value = excluded.value""")
        self.addCleanup(self.conn.execute, "delete from settings where key = 'deep_dive_signoff'")
        cand = self._candidate()
        job_id = self._scout_job(cand)
        live.load(self.conn)
        from worker import prices
        prices.set_table(prices.embedded())
        from worker.config import SETTINGS
        orig = SETTINGS.__class__.has_key
        SETTINGS.__class__.has_key = lambda self, p: p == "deepseek"
        try:
            with replay.recorded() as rec:
                job = db.claim_job(self.conn, "test")
                self.assertEqual(str(job["id"]), job_id)
                run_scout(self.conn, job)
        finally:
            SETTINGS.__class__.has_key = orig
        self.assertEqual(rec.calls, ["scout"])
        c = self.conn.execute("select status, priority, scout from candidates where id = %s", (cand["id"],)).fetchone()
        self.assertEqual((c["status"], c["priority"]), ("picked", 3))
        self.assertEqual(c["scout"]["attention"], 2)
        research = self.conn.execute("select subject from jobs where kind = 'research' and subject->>'candidate_id' = %s",
                                     (cand["id"],)).fetchall()
        self.assertEqual(len(research), 1)
        self.assertEqual(research[0]["subject"]["research_questions"][0], "Who are the developers?")
        run = self.conn.execute("select prompt_version, status, cost_usd from runs where job_id = %s", (job_id,)).fetchone()
        self.assertEqual(run["prompt_version"], load_registry(overrides=False)["scout"].agent_version)
        self.assertTrue(run["prompt_version"].startswith("scout-v5+"))
        ledger = self.conn.execute("select kind, cost_usd from cost_ledger where job_id = %s", (job_id,)).fetchall()
        self.assertEqual([r["kind"] for r in ledger], ["scout"])
        self.assertEqual(run["cost_usd"], ledger[0]["cost_usd"])
        self.assertEqual(self.conn.execute("select status from jobs where id = %s", (job_id,)).fetchone()["status"], "done")

    def test_queue_research_is_idempotent(self):
        from worker.scout import queue_research
        cand = self._candidate("picked")
        row = {"id": cand["id"], "subject_id": cand["subject_id"], "kind": "token", "chain": "solana",
               "identifier": cand["identifier"], "name": "Replay Token", "url": None}
        self.assertIsNotNone(queue_research(self.conn, row, 2, []))
        self.assertIsNone(queue_research(self.conn, row, 2, []))

    # --- item 2: kinds ---

    def test_unknown_kinds_are_failed_loudly_and_never_claimed(self):
        from worker import db
        bad = self.conn.execute("insert into jobs (kind, subject) values ('mystery', '{}') returning id::text").fetchone()["id"]
        self.assertIsNone(db.claim_job(self.conn, "test"))
        self.assertGreaterEqual(db.fail_unknown_kinds(self.conn), 1)
        row = self.conn.execute("select status, error from jobs where id = %s", (bad,)).fetchone()
        self.assertEqual(row["status"], "failed")
        self.assertIn("no handler for job kind 'mystery'", row["error"])

    def test_retro_job_is_graded_without_any_model_call(self):
        from worker import db, main
        cand = self._candidate("picked")
        self.conn.execute("""insert into jobs (id, kind, subject, status) values (gen_random_uuid(), 'research', '{}', 'done')""")
        run_job = self.conn.execute("select id from jobs where kind = 'research' order by created_at desc limit 1").fetchone()["id"]
        run_id = self.conn.execute("""insert into runs (id, job_id, status, model, prompt_version, subject_id) values (gen_random_uuid(), %s, 'done', 'm', 'p', %s)
                                      returning id::text""", (run_job, cand["subject_id"])).fetchone()["id"]
        self.conn.execute("""insert into reports (subject_id, run_id, direction, horizon_days, confidence, created_at)
                             values (%s, %s, 'undervalued', 60, 0.6, now() - interval '30 days')""", (cand["subject_id"], run_id))
        subject = {"kind": "retro", "subject_id": cand["subject_id"], "name": "Replay Token", "entry_avg": 1.0, "exit_avg": 1.3,
                   "realized": 30.0, "hold_days": 20, "opened_at": "2026-09-20T00:00:00Z", "closed_at": "2026-10-10T00:00:00Z",
                   "predicate_states": []}
        jid = self.conn.execute("insert into jobs (kind, subject, priority, subject_id) values ('retro', %s, 1, %s) returning id::text",
                                (json.dumps(subject), cand["subject_id"])).fetchone()["id"]
        before = self.conn.execute("select count(*) as n from subjects where kind = 'retro'").fetchone()["n"]
        with replay.recorded() as rec:
            job = db.claim_job(self.conn, "test")
            self.assertEqual(str(job["id"]), jid)
            asyncio.run(main.execute(self.conn, job))
        self.assertEqual(rec.calls, [])
        r = self.conn.execute("select verdict, direction, round(return_pct) as pct from position_retros where job_id = %s", (jid,)).fetchone()
        self.assertEqual((r["verdict"], r["direction"], int(r["pct"])), ("right", "undervalued", 30))
        self.assertEqual(self.conn.execute("select status from jobs where id = %s", (jid,)).fetchone()["status"], "done")
        self.assertEqual(self.conn.execute("select count(*) as n from subjects where kind = 'retro'").fetchone()["n"], before)
        self.assertEqual(self.conn.execute("select count(*) as n from run_bundles where job_id = %s", (jid,)).fetchone()["n"], 0)

    # --- item 4: billing and deferrals ---

    def test_deferrals_are_not_attempts_and_park_at_the_cap(self):
        from worker import db
        jid = self.conn.execute("insert into jobs (kind, subject) values ('scout', '{}') returning id::text").fetchone()["id"]
        for _ in range(db.MAX_DEFERRALS - 1):
            self.assertFalse(db.requeue_job(self.conn, jid, 20, "waiting: deepseek/deepseek-flash: provider in cooldown"))
        self.assertTrue(db.requeue_job(self.conn, jid, 20, "waiting: deepseek/deepseek-flash: provider in cooldown"))
        j = self.conn.execute("select attempts, deferrals, parked_at, error, not_before > now() + interval '20 days' as far from jobs where id = %s",
                              (jid,)).fetchone()
        self.assertEqual(j["attempts"], 0)
        self.assertEqual(j["deferrals"], db.MAX_DEFERRALS)
        self.assertIsNotNone(j["parked_at"])
        self.assertTrue(j["far"])
        self.assertTrue(j["error"].startswith("waiting: parked after"))
        # nothing changed since parking: it stays parked
        self.assertEqual(db.unpark_jobs(self.conn), 0)
        # the operator switches a service on (or edits its card): back in the queue
        self.conn.execute("update provider_settings set updated_at = now() + interval '1 second' where provider = 'deepseek'")
        self.assertGreaterEqual(db.unpark_jobs(self.conn), 1)
        j = self.conn.execute("select deferrals, parked_at, not_before <= now() as due from jobs where id = %s", (jid,)).fetchone()
        self.assertEqual((j["deferrals"], j["parked_at"], j["due"]), (0, None, True))

    def test_billing_cooldown_is_long_and_released_by_the_operator_or_a_balance_check(self):
        from worker import db
        self.assertEqual(db.cool_provider(self.conn, "deepseek", 'deepseek 402: {"error":{"message":"Insufficient Balance"}}'), "billing")
        row = self.conn.execute("""select cooldown_kind, cooldown_until > now() + interval '12 hours' as long
                                   from provider_status where provider = 'deepseek'""").fetchone()
        self.assertEqual((row["cooldown_kind"], row["long"]), ("billing", True))
        self.assertFalse(db.provider_usable(self.conn, "deepseek"))
        # a balance check newer than the cooldown with nothing left: still cooling
        self.conn.execute("""update provider_settings set credit = %s, credit_at = now() + interval '1 second' where provider = 'deepseek'""",
                          (json.dumps({"available": True, "balances": [{"currency": "USD", "total": "0.00"}]}),))
        self.assertFalse(db.provider_usable(self.conn, "deepseek"))
        # topped up: the next balance check releases it
        self.conn.execute("""update provider_settings set credit = %s, credit_at = now() + interval '2 seconds' where provider = 'deepseek'""",
                          (json.dumps({"available": True, "balances": [{"currency": "USD", "total": "4.00"}]}),))
        self.assertTrue(db.provider_usable(self.conn, "deepseek"))
        self.assertTrue(self.conn.execute("select available from provider_status where provider = 'deepseek'").fetchone()["available"])
        # the switch releases a billing cooldown too
        db.cool_provider(self.conn, "anthropic", "anthropic 400: Your credit balance is too low")
        self.assertFalse(db.provider_usable(self.conn, "anthropic"))
        self.conn.execute("update provider_settings set updated_at = now() + interval '1 second' where provider = 'anthropic'")
        self.assertTrue(db.provider_usable(self.conn, "anthropic"))
        # a rate limit stays short and is not released by a balance check
        self.assertEqual(db.cool_provider(self.conn, "google", "gemini 429: rate limit"), "rate")
        row = self.conn.execute("""select cooldown_kind, cooldown_until < now() + interval '20 minutes' as short
                                   from provider_status where provider = 'google'""").fetchone()
        self.assertEqual((row["cooldown_kind"], row["short"]), ("rate", True))
        self.conn.execute("update provider_status set available = true, cooldown_kind = null, cooled_at = null")

    # --- item 5: spend is never lost ---

    def test_a_row_is_in_the_ledger_when_its_call_returns(self):
        from datetime import datetime, timezone

        from worker import db, prices
        from worker.loops import emit_row, ledger_sink, price_call
        jid = self.conn.execute("insert into jobs (kind, subject, status) values ('research', '{}', 'running') returning id::text").fetchone()["id"]
        run_id = db.start_run(self.conn, jid, "deepseek-v4-pro", "project-v1", None, role="project", provider="deepseek", loop="native")
        when = datetime.now(timezone.utc)
        with ledger_sink(self.conn, run_id, "project"):
            row = emit_row(price_call("deepseek", "deepseek-v4-pro", {"prompt_tokens": 5000, "completion_tokens": 500}, when,
                                      prices.embedded()))
            # the job dies here (time limit, reaper, crash): finish_run never runs
        self.assertIsNotNone(row.ledger_id)
        got = self.conn.execute("select kind, cost_usd from cost_ledger where run_id = %s", (run_id,)).fetchall()
        self.assertEqual([(g["kind"], g["cost_usd"]) for g in got], [("project", row.cost_usd)])
        self.assertEqual(self.conn.execute("select cost_usd from runs where id = %s", (run_id,)).fetchone()["cost_usd"], row.cost_usd)
        # a later finish_run does not write it twice
        db.finish_run(self.conn, run_id, None, "failed", [row], 1, None, "timed out")
        self.assertEqual(self.conn.execute("select count(*) as n from cost_ledger where run_id = %s", (run_id,)).fetchone()["n"], 1)

    def test_a_cancelled_sdk_session_is_counted_at_an_estimate(self):
        from worker import db
        from worker.loops import claude_sdk, ledger_sink
        jid = self.conn.execute("insert into jobs (kind, subject, status) values ('research', '{}', 'running') returning id::text").fetchone()["id"]
        run_id = db.start_run(self.conn, jid, "claude-sonnet-5-5", "project-v1", None, role="project", provider="anthropic", loop="claude_sdk")

        async def never(*a, **k):
            await asyncio.sleep(3600)
            yield None

        from unittest import mock

        from worker import live

        async def go():
            with ledger_sink(self.conn, run_id, "project"):
                await asyncio.wait_for(claude_sdk.run("claude-sonnet-5-5", "s", "t", "RoleReport", self.workspace, mock.MagicMock(),
                                                      max_turns=1, wall_seconds=600, budget_usd=1.0), timeout=0.2)
        with mock.patch.object(claude_sdk, "query", never), mock.patch.object(live, "guard", lambda p: None):
            with self.assertRaises(asyncio.TimeoutError):
                asyncio.run(go())
        row = self.conn.execute("select unpriced_reason, cost_usd, estimated_usd from cost_ledger where run_id = %s", (run_id,)).fetchone()
        self.assertEqual(row["unpriced_reason"], "no_result")
        self.assertIsNone(row["cost_usd"])
        self.assertGreater(row["estimated_usd"], 0)
        from worker.db import spent_today_usd
        self.assertGreaterEqual(Decimal(str(spent_today_usd(self.conn))), row["estimated_usd"])


@unittest.skipUnless(DSN, "MANDATE_RESEARCH_TEST_DSN not set")
class ReplayedRunTests(unittest.TestCase):
    """The worker half of the acceptance run: a gated find through the
    scout, the four researchers, the Contrarian and Synthesis on recorded
    replies, and the ledger total equal to the runs total. The core's
    TestReplayedFindReachesNeedsYou runs the whole chain, gate to Needs you."""

    def test_scout_then_bundle_on_recorded_replies(self):
        workspace = Path(tempfile.mkdtemp(prefix="pipeline-replay-"))
        replay.prepare_process(workspace)
        from worker.config import SETTINGS
        SETTINGS.workspace = workspace
        conn = replay.connect(DSN)
        replay.migrate(conn)
        saved = replay.save_state(conn)
        self.addCleanup(replay.restore_state, conn, saved)
        replay.seed_replay(conn)
        conn.execute("update jobs set status = 'cancelled' where status in ('queued', 'running')")
        # sign-off off: the scout queues the deep dive itself (the core's
        # replay runs the sign-off between the two)
        conn.execute("""insert into settings (key, value) values ('deep_dive_signoff', 'false')
                        on conflict (key) do update set value = excluded.value""")
        self.addCleanup(conn.execute, "delete from settings where key = 'deep_dive_signoff'")
        tag = uuid.uuid4().hex[:10]
        sid = conn.execute("""insert into subjects (kind, chain, identifier, name, status) values ('token', 'solana', %s, 'Replay Token', 'candidate')
                              returning id::text""", (f"MINT{tag}",)).fetchone()["id"]
        cid = conn.execute("""insert into candidates (chain, identifier, name, feed, kind, status, subject_id, gate_passed)
                              values ('solana', %s, 'Replay Token', 'test', 'token', 'gated', %s, true) returning id::text""",
                           (f"MINT{tag}", sid)).fetchone()["id"]
        conn.execute("""insert into jobs (kind, subject, priority, subject_id) values ('scout', %s, 1, %s)""",
                     (json.dumps({"candidate_id": cid, "kind": "token", "chain": "solana", "identifier": f"MINT{tag}", "name": "Replay Token"}), sid))
        with replay.recorded() as rec:
            jobs = replay.run_queue(conn)
        self.assertEqual(rec.refused, [])
        self.assertEqual([(j["kind"], j["status"]) for j in jobs], [("scout", "done"), ("research", "done")], jobs)
        self.assertEqual(rec.calls.count("project"), 2)  # a fetch turn (replayed snapshot), then the answer
        report = conn.execute("select direction, bundle_id::text from reports where subject_id = %s", (sid,)).fetchone()
        self.assertEqual(report["direction"], "undervalued")
        fetched = conn.execute("""select count(*) as n from tool_calls t join runs r on r.id = t.run_id
                                  where r.bundle_id = %s and t.tool = 'fetch'""", (report["bundle_id"],)).fetchone()["n"]
        self.assertGreaterEqual(fetched, 1)
        totals = conn.execute(
            """select (select sum(cost_usd) from cost_ledger where job_id in (select id from jobs where subject_id = %s)) as ledger,
                      (select sum(cost_usd) from runs where job_id in (select id from jobs where subject_id = %s)) as runs""",
            (sid, sid)).fetchone()
        self.assertIsNotNone(totals["ledger"])
        self.assertEqual(totals["ledger"], totals["runs"])
        self.assertEqual(conn.execute("select status from subjects where id = %s", (sid,)).fetchone()["status"], "researched")
        # The devil's advocate reads the claims from its own workspace and
        # attacks real claim ids (until 22 Oct 2026 the file sat outside it).
        crun = conn.execute("select id::text from runs where bundle_id = %s and role = 'contrarian'", (report["bundle_id"],)).fetchone()["id"]
        read = conn.execute("select input from tool_calls where run_id = %s and tool = 'workspace_read'", (crun,)).fetchall()
        self.assertTrue(read, "the contrarian never read its workspace")
        claims_file = workspace / "runs" / crun / "bundle_evidence.jsonl"
        self.assertTrue(claims_file.exists())
        in_file = {json.loads(ln)["claim_id"] for ln in claims_file.read_text().splitlines() if ln.strip()}
        known = {r["claim_id"] for r in conn.execute(
            "select claim_id from evidence where run_id in (select id from runs where bundle_id = %s)", (report["bundle_id"],)).fetchall()}
        targets = [r["target_claim_id"] for r in conn.execute(
            "select target_claim_id from contrarian_attacks where bundle_id = %s", (report["bundle_id"],)).fetchall()]
        self.assertTrue(targets)
        self.assertTrue(set(targets) <= in_file <= known | in_file, (targets, in_file))
        self.assertTrue(set(targets) <= known, (targets, known))
        self.assertFalse(list((workspace / "runs").glob("bundle-*.jsonl")), "no claims file outside a run directory")


@unittest.skipUnless(DSN, "MANDATE_RESEARCH_TEST_DSN not set")
class ValidatedContextTests(unittest.TestCase):
    """A validated asset's researchers, devil's advocate and final review
    get the history card; a discovery's do not (the operator's rule)."""

    def _run(self, validated: bool) -> tuple[list[tuple[str, dict]], str]:
        from tests.test_history_card import seed_history
        workspace = Path(tempfile.mkdtemp(prefix="pipeline-hist-"))
        replay.prepare_process(workspace)
        from worker.config import SETTINGS
        SETTINGS.workspace = workspace
        conn = replay.connect(DSN)
        replay.migrate(conn)
        saved = replay.save_state(conn)
        self.addCleanup(replay.restore_state, conn, saved)
        replay.seed_replay(conn)
        conn.execute("update jobs set status = 'cancelled' where status in ('queued', 'running')")
        ids = seed_history(conn, uuid.uuid4().hex, validated=validated)
        if not validated:
            conn.execute("update theme_members set removed_at = now() where coingecko_id = %s", (ids["cg"],))
        conn.execute("""insert into jobs (kind, subject, priority, subject_id) values ('research', %s, 2, %s)""",
                     (json.dumps({"kind": "coin", "identifier": ids["cg"], "name": "[Coin H]", "trigger": "watchlist"}), ids["sid"]))
        with replay.recorded() as rec:
            jobs = replay.run_queue(conn)
        self.assertEqual([(j["kind"], j["status"]) for j in jobs], [("research", "done")], jobs)
        return rec.bodies, ids["sid"]

    @staticmethod
    def _first_user(bodies, role: str) -> str:
        for r, body in bodies:
            if r == role:
                return next(m["content"] for m in body["messages"] if m.get("role") == "user")
        return ""

    def test_a_validated_asset_gets_the_card_everywhere(self):
        bodies, _ = self._run(True)
        for role in ("project", "contrarian", "synthesis"):
            text = self._first_user(bodies, role)
            self.assertIn("HISTORY CARD for CH", text, role)
        self.assertIn("Why this deep dive runs now: you asked for it from a watchlist", self._first_user(bodies, "project"))
        size = len(self._first_user(bodies, "synthesis"))
        print(f"\nfinal review input with the card: {size} characters, about {size // 4} tokens")

    def test_a_discovery_gets_no_card(self):
        bodies, _ = self._run(False)
        for role in ("project", "contrarian", "synthesis"):
            self.assertNotIn("HISTORY CARD", self._first_user(bodies, role), role)


@unittest.skipUnless(DSN, "MANDATE_RESEARCH_TEST_DSN not set")
class ScenarioCheckTests(unittest.TestCase):
    """The final review is asked once more when its scenarios lack a dated
    catalyst, a horizon, an implied change or their evidence; a report
    still short after that is kept with the gaps named."""

    def _replies(self, second_ok: bool) -> dict:
        replies = json.loads((replay.FIXTURES / "replies.json").read_text())
        good = replies["synthesis"]
        bad = json.loads(json.dumps(good))
        msg = bad["choices"][0]["message"]
        rep = json.loads(msg["content"])
        for sc in rep["scenarios"]:
            sc.update(catalysts=[], horizon_days=None)
        msg["content"] = json.dumps(rep)
        replies["synthesis"] = [bad, good if second_ok else bad]
        return replies

    def _run(self, second_ok: bool):
        workspace = Path(tempfile.mkdtemp(prefix="pipeline-check-"))
        replay.prepare_process(workspace)
        from worker.config import SETTINGS
        SETTINGS.workspace = workspace
        conn = replay.connect(DSN)
        replay.migrate(conn)
        saved = replay.save_state(conn)
        self.addCleanup(replay.restore_state, conn, saved)
        replay.seed_replay(conn)
        conn.execute("update jobs set status = 'cancelled' where status in ('queued', 'running')")
        tag = uuid.uuid4().hex[:10]
        sid = conn.execute("""insert into subjects (kind, chain, identifier, name, status) values ('token', 'solana', %s, 'Replay Token', 'researched')
                              returning id::text""", (f"MINT{tag}",)).fetchone()["id"]
        conn.execute("insert into jobs (kind, subject, priority, subject_id) values ('research', %s, 2, %s)",
                     (json.dumps({"kind": "token", "chain": "solana", "identifier": f"MINT{tag}", "name": "Replay Token"}), sid))
        with replay.recorded(self._replies(second_ok)) as rec:
            jobs = replay.run_queue(conn)
        self.assertEqual([(j["kind"], j["status"]) for j in jobs], [("research", "done")], jobs)
        report = conn.execute("""select r.report from runs r where r.subject_id = %s and r.role = 'synthesis'""", (sid,)).fetchone()["report"]
        return rec, report

    def test_the_second_answer_fixes_the_scenarios(self):
        rec, report = self._run(True)
        self.assertEqual(rec.calls.count("synthesis"), 2)
        self.assertTrue(report["review_check"]["ok"])
        retry = next(b for r, b in reversed(rec.bodies) if r == "synthesis")
        user = next(m["content"] for m in retry["messages"] if m["role"] == "user")
        self.assertIn("failed the scenario check", user)
        self.assertIn("Do not change your direction to satisfy the check", user)

    def test_a_report_still_short_is_kept_with_its_gaps(self):
        rec, report = self._run(False)
        self.assertEqual(rec.calls.count("synthesis"), 2)
        self.assertFalse(report["review_check"]["ok"])
        self.assertTrue(any(u.startswith("Final review check: bull") for u in report["unknowns"]))


if __name__ == "__main__":
    unittest.main()
