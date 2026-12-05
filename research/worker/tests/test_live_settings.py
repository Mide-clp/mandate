"""Live settings from the database (migration 0016): the per service switch,
budgets read at every job, the database skip reasons and the policy version
on every session.

Needs a throwaway Postgres: set MANDATE_RESEARCH_TEST_DSN (the same one the Go tests
use). The migrations are applied here when the database has not seen them.
Every outbound request is intercepted: the tests prove that a service the
operator turned off receives zero requests, and nothing here can reach a
real AI service."""
from __future__ import annotations

import asyncio
import json
import os
import unittest
from pathlib import Path
from unittest import mock

DSN = os.environ.get("MANDATE_RESEARCH_TEST_DSN", "")
MIGRATIONS = Path(__file__).resolve().parents[2] / "core" / "internal" / "db" / "migrations"


def _connect():
    """The one guard: never a database named research (the live one); these
    tests delete rows and turn every AI service back on."""
    from psycopg.conninfo import conninfo_to_dict
    if (conninfo_to_dict(DSN).get("dbname") or "").lower() == "research":
        raise RuntimeError("MANDATE_RESEARCH_TEST_DSN points at a database named research; tests only run against a throwaway database")
    import psycopg
    from psycopg.rows import dict_row
    return psycopg.connect(DSN, row_factory=dict_row, autocommit=True)


def _migrate(conn) -> None:
    conn.execute("create table if not exists schema_migrations (version text primary key, applied_at timestamptz not null default now())")
    done = {r["version"] for r in conn.execute("select version from schema_migrations").fetchall()}
    for path in sorted(MIGRATIONS.glob("*.sql")):
        if path.name in done:
            continue
        with conn.transaction():
            conn.execute(path.read_text())
            conn.execute("insert into schema_migrations (version) values (%s)", (path.name,))


class Counter:
    """Stands in for every HTTP entry point; counts and refuses."""

    def __init__(self):
        self.calls: list[str] = []

    def post(self, url, *a, **k):
        self.calls.append(url)
        raise AssertionError(f"an outbound request was attempted: {url}")

    def async_client(self, *a, **k):
        counter = self

        class _C:
            async def __aenter__(self):
                return self

            async def __aexit__(self, *exc):
                return False

            async def post(self, url, *a, **k):
                counter.calls.append(url)
                raise AssertionError(f"an outbound request was attempted: {url}")

            async def get(self, url, *a, **k):
                counter.calls.append(url)
                raise AssertionError(f"an outbound request was attempted: {url}")
        return _C()


@unittest.skipUnless(DSN, "MANDATE_RESEARCH_TEST_DSN not set")
class LiveSettingsTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.conn = _connect()
        _migrate(cls.conn)

    def setUp(self):
        from worker import live
        c = self.conn
        c.execute("update provider_settings set enabled = true, daily_cap_usd = null, monthly_cap_usd = null, max_concurrent = null")
        c.execute("update budgets set daily_usd = 20, monthly_usd = null, per_session_usd = 2, per_bundle_usd = 6, at_cap = 'wait' where id = 1")
        c.execute("delete from settings where key in ('research_max_turns', 'research_allowed_domains', 'research_roles', 'research_team')")
        c.execute("update provider_status set available = true, cooldown_until = null")
        self.old_ttl = live.GUARD_TTL_SECONDS
        live.GUARD_TTL_SECONDS = 0.0  # always re-read the switch in tests
        from worker.config import SETTINGS
        # live.load copies limits onto the process-wide SETTINGS; put them back after each test
        self.saved = {k: getattr(SETTINGS, k) for k in ("daily_budget_usd", "run_budget_usd", "run_max_turns", "run_wall_seconds", "allowed_domains")}

    def tearDown(self):
        from worker import live
        from worker.config import SETTINGS
        live.GUARD_TTL_SECONDS = self.old_ttl
        for k, v in self.saved.items():
            setattr(SETTINGS, k, v)
        live.CURRENT = live.Live()
        self.conn.execute("update provider_settings set enabled = true")

    def _off(self, provider: str):
        self.conn.execute("update provider_settings set enabled = false where provider = %s", (provider,))

    # --- the switch ---

    def test_default_after_migration_keeps_every_service_on(self):
        rows = self.conn.execute("select provider, enabled from provider_settings order by provider").fetchall()
        self.assertEqual({r["provider"] for r in rows}, {"anthropic", "deepseek", "google"})
        self.assertTrue(all(r["enabled"] for r in rows))

    def test_disabled_service_gets_zero_outbound_calls(self):
        from worker import live, oneshot, tools
        from worker.loops import native
        from worker.models import Choice
        self._off("google")
        live.load(self.conn)
        counter = Counter()
        with mock.patch("httpx.post", counter.post), mock.patch("httpx.AsyncClient", counter.async_client):
            with self.assertRaises(live.ProviderOff):
                oneshot.complete(Choice("google", "gemini-3.8-flash", "cheap"), "system", "user")
            ctx = tools.ToolContext("run", Path("/tmp"), self.conn, [], replay=False, snapshots={})
            with self.assertRaises(live.ProviderOff):
                asyncio.run(native.run(Choice("google", "gemini-3.8-flash", "cheap"), "s", "t", (), "ScoutVerdict", ctx,
                                       max_turns=3, wall_seconds=30, budget_usd=1.0, audit=mock.Mock()))
            with mock.patch.object(type(tools.SETTINGS), "gemini_api_key", new_callable=mock.PropertyMock, return_value="placeholder"):
                with self.assertRaises(tools.ToolDenied):
                    asyncio.run(tools.search(ctx, {"query": "anything"}))
        self.assertEqual(counter.calls, [])

    def test_disabled_anthropic_never_starts_the_sdk(self):
        from worker import live
        from worker.loops import claude_sdk
        self._off("anthropic")
        live.load(self.conn)
        with mock.patch.object(claude_sdk, "query") as q:
            with self.assertRaises(live.ProviderOff):
                asyncio.run(claude_sdk.run("claude-haiku-5-5", "s", "t", "ScoutVerdict", Path("/tmp"), mock.Mock(),
                                           max_turns=1, wall_seconds=10, budget_usd=0.1))
            q.assert_not_called()

    def test_switching_off_mid_job_stops_the_next_request(self):
        from worker import live
        live.load(self.conn)
        live.guard("deepseek")  # on: no error
        self._off("deepseek")
        with self.assertRaises(live.ProviderOff):
            live.guard("deepseek")

    def test_resolution_skips_a_disabled_service_with_its_reason(self):
        from worker import live
        from worker.models import Choice, resolve
        self._off("google")
        live.load(self.conn)
        _, kw = live.resolution(self.conn)
        kw["has_key"] = lambda p: True
        policy = {"classify": [Choice("google", "gemini-3.8-flash", "cheap"), Choice("deepseek", "deepseek-flash", "cheap")]}
        choice, skipped = resolve("classify", policy, **kw)
        self.assertEqual(choice.provider, "deepseek")
        self.assertEqual(skipped[0].reason, "turned off by you")

    def test_a_disabled_service_is_skipped_even_when_its_cooldown_ends(self):
        from worker import live
        from worker.models import Choice, ProviderUnavailable, choose
        self._off("google")
        self.conn.execute("update provider_status set available = false, cooldown_until = now() - interval '1 minute' where provider = 'google'")
        live.load(self.conn)
        _, kw = live.resolution(self.conn)
        kw["has_key"] = lambda p: True
        with self.assertRaises(ProviderUnavailable) as e:
            choose("grounded_search", {"grounded_search": [Choice("google", "gemini-3.8-flash", "standard")]}, **kw)
        self.assertIn("turned off by you", str(e.exception))

    def test_over_its_own_cap_is_a_skip_reason(self):
        from worker import live
        self.conn.execute("update provider_settings set daily_cap_usd = 0.0001 where provider = 'deepseek'")
        self.conn.execute("""insert into cost_ledger (kind, provider, model, called_at, usage_raw, cost_usd)
                             values ('scout', 'deepseek', 'deepseek-flash', now(), '{}', 0.01)""")
        try:
            live.load(self.conn)
            self.assertEqual(live.skip_reason(self.conn, "deepseek"), "service over its own cap")
        finally:
            self.conn.execute("delete from cost_ledger where provider = 'deepseek' and model = 'deepseek-flash' and usage_raw = '{}'")

    def test_every_service_off_is_allowed_and_jobs_wait_with_the_reason(self):
        from worker import db, live
        from worker.models import Choice, ProviderUnavailable, choose, resolve
        for p in ("anthropic", "deepseek", "google"):
            self._off(p)
        live.load(self.conn)
        self.assertTrue(live.all_off())
        policy, kw = live.resolution(self.conn)
        kw["has_key"] = lambda p: True
        for task in policy:
            choice, skipped = resolve(task, policy, **kw)
            self.assertIsNone(choice)
            self.assertTrue(skipped and all(s.reason == "turned off by you" for s in skipped), task)
        with self.assertRaises(ProviderUnavailable) as e:
            choose("classify", policy, **kw)
        self.assertEqual(str(e.exception), live.NO_AI)
        # the job is parked with that sentence, not failed
        job = self.conn.execute("insert into jobs (kind, subject, status) values ('scout', '{}', 'running') returning id::text").fetchone()["id"]
        db.requeue_job(self.conn, job, 20, f"waiting: {e.exception}")
        row = self.conn.execute("select status, error from jobs where id = %s", (job,)).fetchone()
        self.assertEqual(row["status"], "queued")
        self.assertIn("No AI service is on", row["error"])
        counter = Counter()
        from worker import oneshot
        with mock.patch("httpx.post", counter.post):
            for p, m in (("anthropic", "claude-haiku-5-5"), ("deepseek", "deepseek-flash"), ("google", "gemini-3.8-flash")):
                with self.assertRaises(live.ProviderOff):
                    oneshot.complete(Choice(p, m, "cheap"), "s", "u")
        self.assertEqual(counter.calls, [])

    # --- budgets and limits from the database (the budget bug) ---

    def test_budgets_come_from_the_database_not_the_environment(self):
        from worker import live
        from worker.config import SETTINGS
        with mock.patch.dict(os.environ, {"MANDATE_RESEARCH_DAILY_BUDGET_USD": "20.00"}):
            self.conn.execute("update budgets set daily_usd = 35, per_session_usd = 1.5, per_bundle_usd = 4 where id = 1")
            live.load(self.conn)
            self.assertEqual(SETTINGS.daily_budget_usd, 35.0)
            self.assertEqual(SETTINGS.run_budget_usd, 1.5)
            self.assertEqual(live.CURRENT.bundle_budget_usd, 4.0)
            # the console's Raise button writes the row; the next job obeys it
            self.conn.execute("update budgets set daily_usd = 52.5 where id = 1")
            live.load(self.conn)
            self.assertEqual(SETTINGS.daily_budget_usd, 52.5)

    def test_tier_gates_turns_wall_and_domains_from_the_database(self):
        from worker import live
        from worker.config import SETTINGS
        self.conn.execute("update budgets set tier_deep_share = 0.7, tier_standard_share = 0.3 where id = 1")
        for k, v in (("research_max_turns", 12), ("research_wall_seconds", 300), ("research_allowed_domains", ["coingecko.com"])):
            self.conn.execute("insert into settings (key, value) values (%s, %s) on conflict (key) do update set value = excluded.value",
                              (k, json.dumps(v)))
        live.load(self.conn)
        self.assertEqual(live.CURRENT.tier_min_share["deep"], 0.7)
        self.assertEqual((SETTINGS.run_max_turns, SETTINGS.run_wall_seconds), (12, 300))
        self.assertEqual(SETTINGS.allowed_domains, ["coingecko.com"])
        self.conn.execute("delete from settings where key = 'research_wall_seconds'")
        self.conn.execute("update budgets set tier_deep_share = 0.5, tier_standard_share = 0.2 where id = 1")

    def test_research_team_overrides_apply_to_the_registry(self):
        from worker import live
        from worker.agents import load_registry
        self.conn.execute("""insert into settings (key, value) values ('research_team', '{"scout": {"max_turns": 2, "budget_share": 0.05}}')
                             on conflict (key) do update set value = excluded.value""")
        live.load(self.conn)
        reg = load_registry()
        self.assertEqual((reg["scout"].max_turns, reg["scout"].budget_share), (2, 0.05))
        self.assertEqual(load_registry(overrides=False)["scout"].max_turns, 1)
        row = self.conn.execute("select max_turns from agent_defaults where name = 'scout'").fetchone()
        self.assertEqual(row["max_turns"], 1)

    def test_every_session_records_the_policy_version(self):
        from worker import db, live
        live.load(self.conn)
        vid = self.conn.execute("select id from model_policy_versions where active").fetchone()["id"]
        job = self.conn.execute("insert into jobs (kind, subject) values ('research', '{}') returning id::text").fetchone()["id"]
        run_id = db.start_run(self.conn, job, "deepseek-flash", "test-v1", provider="deepseek")
        got = self.conn.execute("select policy_version_id from runs where id = %s", (run_id,)).fetchone()["policy_version_id"]
        self.assertEqual(got, vid)

    def test_policy_comes_from_the_active_version(self):
        from worker import live
        live.load(self.conn)
        policy, _ = live.resolution(self.conn)
        self.assertIn("agent_research", policy)
        self.assertTrue(policy["classify"])

    def test_keys_are_reported_as_presence_only(self):
        from worker import live
        live.load(self.conn)
        rows = self.conn.execute("select name, present, detail from connection_status where name like 'key_%'").fetchall()
        self.assertEqual({r["name"] for r in rows}, {"key_anthropic", "key_deepseek", "key_google"})
        for r in rows:
            self.assertIn(r["present"], (True, False))
            self.assertIsNone(r["detail"])

    def test_prices_are_read_from_the_database(self):
        from worker import prices
        t = prices.refresh(self.conn)
        self.assertTrue(t["version"].startswith("db-"))
        self.assertTrue(any(m["model"] == "deepseek-v4-pro" for m in t["models"]))


if __name__ == "__main__":
    unittest.main()
