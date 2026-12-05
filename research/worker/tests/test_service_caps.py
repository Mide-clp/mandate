"""AI service caps before every claim (13 Oct 2026). A kind whose every
usable AI service is at its own cap or turned off stays queued like a paused
stage, and is claimed again once a cap is raised, a service is switched on
or the day turns; the log says so once per stage per hour, not once per job
every 20 minutes. The 13 Oct morning is the case: DeepSeek spent $2.09 of its
own $2.00 across the stages and Anthropic is off, so deep dives wait while
the Scout and the final review still have Gemini. Fictional data; nothing
reaches an AI service. The database tests need a throwaway Postgres
(MANDATE_RESEARCH_TEST_DSN, never Mandate)."""
from __future__ import annotations

import contextlib
import io
import json
import tempfile
import unittest
import uuid
from pathlib import Path

from tests import scripted as replay

DSN = replay.safe_dsn()

POLICY = {
    "agent_research": [{"provider": "deepseek", "model": "deepseek-flash", "tier": "standard"},
                       {"provider": "anthropic", "model": "claude-haiku-5-5", "tier": "standard"}],
    "contrarian": [{"provider": "deepseek", "model": "deepseek-flash", "tier": "standard"},
                   {"provider": "anthropic", "model": "claude-haiku-5-5", "tier": "standard"}],
    "compile": [{"provider": "deepseek", "model": "deepseek-flash", "tier": "standard"},
                {"provider": "google", "model": "gemini-3.8-flash", "tier": "standard"}],
    "classify": [{"provider": "google", "model": "gemini-3.8-flash", "tier": "cheap"},
                 {"provider": "deepseek", "model": "deepseek-flash", "tier": "cheap"}],
}


def _providers(**kw):
    from worker.live import ProviderLive
    out = {"deepseek": ProviderLive(enabled=True, daily_cap_usd=2.0, spent_today=2.09),
           "anthropic": ProviderLive(enabled=False),
           "google": ProviderLive(enabled=True, daily_cap_usd=1.0, spent_today=0.2)}
    out.update(kw)
    return out


class BlockedTests(unittest.TestCase):
    """The step's own list alone (ai_fallback off). With the automatic
    fallback on, Gemini takes the deep dives: tests/test_provider_fallback.py."""

    def setUp(self):
        from worker.models import load_policy
        self.policy = load_policy(override=POLICY)

    def test_the_13_oct_morning(self):
        from worker.services import blocked
        b = blocked(self.policy, _providers(), fallback=False)
        self.assertEqual(set(b), {"research", "research_single"}, "deep dives wait; the Scout and the final review have Gemini")
        self.assertEqual((b["research"].capped, b["research"].off), (("deepseek",), ("anthropic",)))
        self.assertEqual(b["research"].words(), "deepseek over its own cap; anthropic turned off by you")

    def test_a_raised_cap_or_a_service_on_frees_it(self):
        from worker.live import ProviderLive
        from worker.services import blocked
        self.assertEqual(blocked(self.policy, _providers(deepseek=ProviderLive(enabled=True, daily_cap_usd=3.0, spent_today=2.09)), fallback=False), {})
        self.assertEqual(blocked(self.policy, _providers(anthropic=ProviderLive(enabled=True)), fallback=False), {})
        # the day turned: nothing spent today on DeepSeek
        self.assertEqual(blocked(self.policy, _providers(deepseek=ProviderLive(enabled=True, daily_cap_usd=2.0, spent_today=0.0)), fallback=False), {})

    def test_monthly_cap_and_unknown_services(self):
        from worker.live import ProviderLive
        from worker.services import blocked
        month = _providers(deepseek=ProviderLive(enabled=True, monthly_cap_usd=50.0, spent_month=50.0))
        self.assertIn("research", blocked(self.policy, month, fallback=False))
        # a service with no provider_settings row is on with no cap
        no_row = _providers()
        del no_row["anthropic"]
        self.assertEqual(blocked(self.policy, no_row, fallback=False), {})

    def test_everything_off_holds_every_ai_kind(self):
        from worker.live import ProviderLive
        from worker.services import KIND_TASKS, blocked
        off = {p: ProviderLive(enabled=False) for p in ("deepseek", "anthropic", "google")}
        self.assertEqual(set(blocked(self.policy, off)), set(KIND_TASKS))

    def test_mandate_model_override_runs_research_on_anthropic(self):
        from worker.live import ProviderLive
        from worker.services import blocked
        on = _providers(anthropic=ProviderLive(enabled=True))
        self.assertEqual(blocked(self.policy, on, override="claude-sonnet-5-5", fallback=False), {})
        # with Anthropic off the override cannot help
        self.assertIn("research", blocked(self.policy, _providers(), override="claude-sonnet-5-5", fallback=False))

    def test_kinds_are_known_and_in_a_stage(self):
        from worker import db
        from worker.budgets import stage_of
        from worker.services import KIND_TASKS
        for kind in KIND_TASKS:
            self.assertIn(kind, db.KNOWN_KINDS)
            self.assertIsNotNone(stage_of(kind), kind)


class _Conn:
    """Counts the release and the queued count; nothing else is asked."""

    def __init__(self):
        self.released: list = []

    def execute(self, sql, args=None):
        conn = self

        class R:
            def fetchall(self_inner):
                conn.released.append(args[0])
                return [{"id": 1}, {"id": 2}]

            def fetchone(self_inner):
                return {"n": 6}
        return R()


class HolderLogTests(unittest.TestCase):
    def _current(self, providers):
        from worker.live import Live
        return Live(providers=providers, policy=POLICY, fallback=False)

    def test_one_line_per_stage_per_hour_then_release(self):
        from worker.live import ProviderLive
        from worker.services import Holder
        h, conn = Holder(), _Conn()
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            held = h.update(conn, self._current(_providers()), now=1000.0)
            h.update(conn, self._current(_providers()), now=1000.0 + 600)
            h.update(conn, self._current(_providers()), now=1000.0 + 1800)
        self.assertEqual(held, frozenset({"research", "research_single"}))
        lines = [ln for ln in out.getvalue().splitlines() if "waits for" in ln]
        self.assertEqual(len(lines), 1, lines)
        self.assertIn("Deep research waits for an AI service", lines[0])
        self.assertIn("6 queued", lines[0])
        with contextlib.redirect_stdout(out):
            h.update(conn, self._current(_providers()), now=1000.0 + 3700)
        self.assertEqual(len([ln for ln in out.getvalue().splitlines() if "waits for" in ln]), 2, "a second line after an hour")
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            held = h.update(conn, self._current(_providers(deepseek=ProviderLive(enabled=True, daily_cap_usd=3.0, spent_today=2.09))), now=5000.0)
        self.assertEqual(held, frozenset())
        self.assertEqual(conn.released, [["research", "research_single"]])
        self.assertIn("can start again; 2 waiting jobs are due now", out.getvalue())

    def test_quiet_kinds_are_not_logged(self):
        from worker.services import Holder
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            held = Holder().update(_Conn(), self._current(_providers()), quiet=frozenset({"research", "research_single"}), now=1.0)
        self.assertEqual(held, frozenset({"research", "research_single"}), "still held, only quiet")
        self.assertNotIn("waits for", out.getvalue())


@unittest.skipUnless(DSN, "MANDATE_RESEARCH_TEST_DSN not set")
class DatabaseTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.workspace = Path(tempfile.mkdtemp(prefix="caps-worker-"))
        replay.prepare_process(cls.workspace)
        from worker.config import SETTINGS
        SETTINGS.workspace = cls.workspace
        cls.conn = replay.connect(DSN)
        replay.migrate(cls.conn)

    def setUp(self):
        self.saved = replay.save_state(self.conn)
        self.caps = {r["provider"]: (r["daily_cap_usd"], r["monthly_cap_usd"])
                     for r in self.conn.execute("select provider, daily_cap_usd, monthly_cap_usd from provider_settings").fetchall()}
        self.tag = uuid.uuid4().hex[:10]
        self._clean()
        self.conn.execute("update budgets set daily_usd = 20, per_session_usd = 0.50, per_bundle_usd = 0.50, at_cap = 'wait' where id = 1")
        # the step's own list alone; the automatic fallback is tests/test_provider_fallback.py's
        self.conn.execute("""insert into settings (key, value) values ('ai_fallback', 'false')
                             on conflict (key) do update set value = excluded.value""")
        for p in ("deepseek", "anthropic", "google"):
            self.conn.execute("insert into provider_settings (provider) values (%s) on conflict do nothing", (p,))
        self.conn.execute("update provider_settings set enabled = true, daily_cap_usd = 2.00, monthly_cap_usd = null where provider = 'deepseek'")
        self.conn.execute("update provider_settings set enabled = false, daily_cap_usd = null, monthly_cap_usd = null where provider = 'anthropic'")
        self.conn.execute("update provider_settings set enabled = true, daily_cap_usd = null, monthly_cap_usd = null where provider = 'google'")
        self.conn.execute("update model_policy_versions set active = false where active")
        self.conn.execute("insert into model_policy_versions (policy, active, author, source) values (%s, true, 'test', 'test')", (json.dumps(POLICY),))
        # DeepSeek's day: $1.96 of deep research and $0.13 of scouting, an estimate
        self._spend("research", 1.96)
        self._spend("scout", 0.13, estimate=True)

    def tearDown(self):
        self._clean()
        for p, (d, m) in self.caps.items():
            self.conn.execute("update provider_settings set daily_cap_usd = %s, monthly_cap_usd = %s where provider = %s", (d, m, p))
        self.conn.execute("delete from model_policy_versions where author = 'test' and source = 'test' and policy = %s::jsonb", (json.dumps(POLICY),))
        replay.restore_state(self.conn, self.saved)

    def _clean(self):
        self.conn.execute("update jobs set status = 'cancelled' where status in ('queued', 'running')")
        self.conn.execute("delete from settings where key like 'budget!_%' escape '!' or key like 'pause!_%' escape '!' or key = 'ai_fallback'")
        self.conn.execute("delete from cost_ledger where day_utc >= (now() at time zone 'UTC')::date - 2")

    def _job(self, kind: str, priority: int, status: str = "queued", error: str | None = None, minutes: int = 0) -> str:
        return self.conn.execute(
            """insert into jobs (kind, subject, priority, status, queued_by, error, not_before)
               values (%s, %s, %s, %s, 'you', %s, case when %s > 0 then now() + (%s || ' minutes')::interval end) returning id::text""",
            (kind, json.dumps({"tag": self.tag}), priority, status, error, minutes, str(minutes))).fetchone()["id"]

    def _spend(self, kind: str, usd: float, *, estimate: bool = False, provider: str = "deepseek") -> None:
        job = self._job(kind, 1, "done")
        if estimate:
            self.conn.execute("""insert into cost_ledger (job_id, kind, provider, model, called_at, usage_raw, unpriced_reason, estimated_usd)
                                 values (%s, 'other', %s, 'm', now(), '{}', 'no_price_row', %s)""", (job, provider, usd))
        else:
            self.conn.execute("""insert into cost_ledger (job_id, kind, provider, model, called_at, usage_raw, cost_usd)
                                 values (%s, 'other', %s, 'm', now(), '{}', %s)""", (job, provider, usd))

    def _claim(self, holder):
        from worker import db, live
        current = live.load(self.conn)
        self.assertIsNone(current.over_budget())
        _, held = db.paused(self.conn)
        held = held | current.budget.skip
        with contextlib.redirect_stdout(io.StringIO()):
            held = held | holder.update(self.conn, current, quiet=held)
        return db.claim_job(self.conn, "test", skip=held)

    def test_capped_research_is_not_claimed_and_scout_flows(self):
        from worker.services import Holder
        h = Holder()
        research = self._job("research", 3)
        scout = self._job("scout", 1)
        job = self._claim(h)
        self.assertEqual(str(job["id"]), scout, "the Scout runs on Gemini while deep dives wait")
        self.assertIsNone(self._claim(h), "the deep dive is not claimed, so no claimed ... finished line")
        row = self.conn.execute("select status, deferrals from jobs where id = %s", (research,)).fetchone()
        self.assertEqual((row["status"], row["deferrals"]), ("queued", 0), "never claimed and requeued")

    def test_resumes_when_the_cap_is_raised(self):
        from worker.services import Holder
        h = Holder()
        raw = "waiting: agent_research: deepseek/deepseek-flash: service over its own cap; anthropic/claude-haiku-5-5: turned off by you"
        research = self._job("research", 3, error=raw, minutes=20)
        self.assertIsNone(self._claim(h))
        self.conn.execute("update provider_settings set daily_cap_usd = 3.00 where provider = 'deepseek'")
        job = self._claim(h)
        self.assertIsNotNone(job, "released at once, not after its 20 minutes")
        self.assertEqual(str(job["id"]), research)

    def test_resumes_when_the_day_turns(self):
        from worker.services import Holder
        h = Holder()
        research = self._job("research", 3, error="waiting: agent_research: deepseek/deepseek-flash: service over its own cap", minutes=20)
        self.assertIsNone(self._claim(h))
        # the budget day turned: today's DeepSeek spend is yesterday's now
        self.conn.execute("update cost_ledger set called_at = called_at - interval '1 day' where day_utc = (now() at time zone 'UTC')::date")
        job = self._claim(h)
        self.assertEqual(str(job["id"]), research)

    def test_resumes_when_anthropic_is_switched_on(self):
        from worker.services import Holder
        h = Holder()
        research = self._job("research", 3)
        self.assertIsNone(self._claim(h))
        self.conn.execute("update provider_settings set enabled = true where provider = 'anthropic'")
        self.assertEqual(str(self._claim(h)["id"]), research)
