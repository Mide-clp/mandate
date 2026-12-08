"""Time limits on every model call (calls.py, the 11 Oct 2026 review): a call
that gets no answer ends at its limit, is tried once more on the same model,
then gives way to the next AI in the policy or ends the session with a plain
reason, and the job never waits for the reaper.

Every test talks to a fake provider on 127.0.0.1 (or an in-process client
that never answers); nothing reaches an AI service. The scout tests that
need a database use a throwaway Postgres (MANDATE_RESEARCH_TEST_DSN, never Mandate)."""
from __future__ import annotations

import asyncio
import copy
import json
import os
import tempfile
import threading
import time
import unittest
import uuid
from contextlib import contextmanager
from decimal import Decimal
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from unittest import mock

from tests import scripted as replay

DSN = replay.safe_dsn()

VERDICT = {"priority": 1, "attention": 1, "value": 1, "category": "defi", "one_line": "A small lending market.",
           "why": ["Some deposits"], "confidence": 0.4}


def _answer(provider: str, obj: dict) -> dict:
    text = json.dumps(obj)
    if provider == "anthropic":
        return {"id": "msg_fake", "content": [{"type": "text", "text": text}], "usage": {"input_tokens": 120, "output_tokens": 40}}
    if provider == "google":
        return {"responseId": "resp_fake", "candidates": [{"content": {"parts": [{"text": text}]}}],
                "usageMetadata": {"promptTokenCount": 120, "candidatesTokenCount": 40}}
    return {"id": "chat_fake", "choices": [{"message": {"content": text}, "finish_reason": "stop"}],
            "usage": {"prompt_tokens": 120, "completion_tokens": 40}}


class FakeProvider:
    """A local HTTP server standing in for the three providers. Each path
    (/anthropic, /deepseek, /google/<model>) plays its script one request at
    a time: "hang" never answers, "trickle" sends the headers then one byte
    at a time, "ok" answers at once. The last step repeats."""

    def __init__(self):
        self.scripts: dict[str, list[str]] = {}
        self.hits: dict[str, int] = {}
        self.release = threading.Event()
        outer = self

        class Handler(BaseHTTPRequestHandler):
            def log_message(self, *a):
                pass

            def do_POST(self):
                n = int(self.headers.get("content-length") or 0)
                self.rfile.read(n)
                provider = self.path.strip("/").split("/")[0]
                i = outer.hits.get(provider, 0)
                outer.hits[provider] = i + 1
                script = outer.scripts.get(provider) or ["ok"]
                step = script[min(i, len(script) - 1)]
                if step == "hang":
                    outer.release.wait(30)
                    return
                body = json.dumps(_answer(provider, VERDICT)).encode()
                if step == "trickle":
                    self.send_response(200)
                    self.send_header("content-type", "application/json")
                    self.send_header("content-length", str(len(body)))
                    self.end_headers()
                    for b in body:
                        if outer.release.wait(0.3):
                            return
                        try:
                            self.wfile.write(bytes([b]))
                            self.wfile.flush()
                        except OSError:
                            return
                    return
                self.send_response(200)
                self.send_header("content-type", "application/json")
                self.send_header("content-length", str(len(body)))
                self.end_headers()
                self.wfile.write(body)

        self.server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.server.daemon_threads = True
        self.base = f"http://127.0.0.1:{self.server.server_address[1]}"
        threading.Thread(target=self.server.serve_forever, daemon=True).start()

    def close(self):
        self.release.set()
        self.server.shutdown()
        self.server.server_close()


@contextmanager
def fast_limits(seconds: float = 1.0, **extra: str):
    """Every role's limit at `seconds`, a short pause before the retry."""
    env = {f"MANDATE_RESEARCH_CALL_SECONDS_{r.upper()}": str(seconds)
           for r in ("scout", "classify", "extract", "other", "research", "final", "grounded", "synthesis", "stage")}
    env["MANDATE_RESEARCH_CALL_RETRY_BACKOFF_SECONDS"] = "0.05"
    env.update(extra)
    with mock.patch.dict(os.environ, env):
        yield


class Base(unittest.TestCase):
    def setUp(self):
        from worker import oneshot, prices
        from worker.loops import native
        prices.set_table(prices.embedded())
        self.fake = FakeProvider()
        self.addCleanup(self.fake.close)
        self.endpoints = mock.patch.dict(oneshot.ENDPOINTS, {
            "anthropic": f"{self.fake.base}/anthropic",
            "deepseek": f"{self.fake.base}/deepseek",
            "google": f"{self.fake.base}/google/{{model}}",
        })
        self.endpoints.start()
        self.addCleanup(self.endpoints.stop)
        native_eps = mock.patch.dict(native.ENDPOINTS, {"deepseek": f"{self.fake.base}/deepseek",
                                                        "google": f"{self.fake.base}/google/openai"})
        native_eps.start()
        self.addCleanup(native_eps.stop)
        # the calls only reach the fake provider above, so each needs a key
        # that is not one: the tests run with no provider key on the machine,
        # and a key file, if one is mounted, is never read
        keys = {f"{k}_API_KEY": "fake-provider-key" for k in ("ANTHROPIC", "GEMINI", "DEEPSEEK")}
        keys.update({f"{k}_API_KEY_FILE": "" for k in ("ANTHROPIC", "GEMINI", "DEEPSEEK")})
        stub = mock.patch.dict(os.environ, keys)
        stub.start()
        self.addCleanup(stub.stop)


class LimitsTable(unittest.TestCase):
    def test_roles_are_sized_and_overridable(self):
        from worker import calls
        with mock.patch.dict(os.environ, {}, clear=False):
            for k in [k for k in os.environ if k.startswith("MANDATE_RESEARCH_CALL_SECONDS_")]:
                os.environ.pop(k)
            self.assertEqual(calls.seconds_for("scout"), 75)
            self.assertEqual(calls.seconds_for("research"), 180)
            self.assertEqual(calls.seconds_for("grounded"), 120)
            self.assertEqual(calls.seconds_for("synthesis"), 300)
            self.assertEqual(calls.seconds_for("nothing-like-it"), 90, "an unknown role is a plain single shot")
            self.assertEqual(calls.seconds_for("stage", 42), 42, "the caller's figure beats the table")
            os.environ["MANDATE_RESEARCH_CALL_SECONDS_SCOUT"] = "60"
            self.assertEqual(calls.seconds_for("scout", 42), 60, "the environment beats both")
        t = calls.limits(75)
        self.assertEqual((t.connect, t.read), (10.0, 75))

    def test_scout_deadline_is_well_under_the_wall_clock(self):
        from worker import calls, deadline
        self.assertLess(calls.scout_deadline_seconds(), deadline.limit_for("scout"))
        self.assertLessEqual(calls.scout_deadline_seconds() * 4, deadline.wall_seconds())

    def test_a_timeout_reads_plainly_and_counts_as_an_outage(self):
        from worker import calls
        from worker.models import outage_class
        e = calls.CallTimeout(90, "google", "gemini-3.8-flash", tries=2)
        self.assertEqual(str(e), "the AI service did not answer in 90 s (google gemini-3.8-flash, tried twice)")
        self.assertEqual(outage_class(str(e)), "outage")
        self.assertEqual(outage_class("the AI service dropped the connection before it answered"), "outage")


class SingleShotTimeouts(Base):
    """oneshot.complete, the path the Scout, classify, extract and the
    final review take, for each provider."""

    def _complete(self, provider: str, model: str, **kw):
        from worker import oneshot
        from worker.models import Choice
        from worker.config import SETTINGS
        with mock.patch.object(type(SETTINGS), "has_key", lambda self, p: True):
            return oneshot.complete(Choice(provider, model, "cheap"), "system", "classify this", kind="scout", **kw)

    def test_each_provider_times_out_retries_once_then_says_so(self):
        from worker import oneshot
        for provider, model in (("anthropic", "claude-haiku-5-5"), ("deepseek", "deepseek-flash"), ("google", "gemini-3.8-flash")):
            with self.subTest(provider=provider):
                self.fake.scripts = {provider: ["hang"]}
                self.fake.hits = {}
                t0 = time.monotonic()
                with fast_limits(1.0), self.assertRaises(oneshot.OneShotTimeout) as cm:
                    self._complete(provider, model)
                took = time.monotonic() - t0
                self.assertEqual(self.fake.hits.get(provider), 2, "one try, one retry on the same model, no third")
                self.assertLess(took, 6, "two limits of 1 s and a short pause, never the job's wall clock")
                self.assertIn("the AI service did not answer in 1 s", str(cm.exception))
                self.assertIn("tried twice", str(cm.exception))
                rows = cm.exception.rows
                self.assertEqual(len(rows), 2, "each miss is a ledger row")
                for r in rows:
                    self.assertIsNone(r.cost_usd)
                    self.assertEqual(r.unpriced_reason, "no_result")
                    self.assertGreater(r.estimated_usd, Decimal(0), "counted at an estimate")
                    self.assertTrue(r.usage_raw.get("timed_out"))
                    self.assertEqual(r.kind, "scout")

    def test_the_retry_that_answers_is_used(self):
        for provider, model in (("anthropic", "claude-haiku-5-5"), ("deepseek", "deepseek-flash"), ("google", "gemini-3.8-flash")):
            with self.subTest(provider=provider):
                self.fake.scripts = {provider: ["hang", "ok"]}
                self.fake.hits = {}
                with fast_limits(1.0):
                    out, rows = self._complete(provider, model)
                self.assertEqual(out["priority"], 1)
                self.assertEqual([r.unpriced_reason for r in rows], ["no_result", None], "the miss, then the priced answer")
                self.assertEqual(self.fake.hits[provider], 2)

    def test_a_trickling_answer_is_cut_at_the_overall_limit(self):
        from worker import oneshot
        self.fake.scripts = {"google": ["trickle"]}
        t0 = time.monotonic()
        with fast_limits(1.0), mock.patch("worker.calls.OVERALL_SLACK_SECONDS", 0.5), \
                self.assertRaises(oneshot.OneShotTimeout):
            self._complete("google", "gemini-3.8-flash")
        self.assertLess(time.monotonic() - t0, 6, "bytes every 0.3 s never reset the overall limit")

    def test_a_deadline_caps_every_try(self):
        from worker import calls, oneshot
        self.fake.scripts = {"deepseek": ["hang"]}
        t0 = time.monotonic()
        with fast_limits(30.0), mock.patch.object(calls, "MIN_ATTEMPT_SECONDS", 0.5), self.assertRaises(oneshot.OneShotTimeout):
            self._complete("deepseek", "deepseek-flash", deadline=calls.Deadline(1.5))
        self.assertLess(time.monotonic() - t0, 9, "the deadline, not the 30 s limit, ended it")
        self.assertEqual(self.fake.hits["deepseek"], 1, "no retry once the deadline cannot fit one")

    def test_a_dropped_connection_is_an_outage_too(self):
        import httpx
        from worker import oneshot
        from worker.models import outage_class

        def boom(*a, **k):
            raise httpx.RemoteProtocolError("peer closed connection without sending complete message body")
        with fast_limits(1.0), mock.patch.object(oneshot.httpx, "post", boom), self.assertRaises(oneshot.OneShotTimeout) as cm:
            self._complete("deepseek", "deepseek-flash")
        self.assertIn("dropped the connection", str(cm.exception))
        self.assertEqual(outage_class(str(cm.exception)), "outage")


class NativeLoopTimeouts(Base):
    """The native tool loop (DeepSeek, Gemini's compatible endpoint): a turn
    and the final answer each have a limit and one retry."""

    def _run(self, provider: str):
        from worker.loops import native
        from worker.models import Choice
        from worker.tools import ToolContext
        d = Path(tempfile.mkdtemp(prefix="native-timeouts-"))
        ctx = ToolContext("run-fake", d, None, [], replay=True, snapshots={})
        with mock.patch.object(native.db, "kill_switch_on", lambda conn: False), \
                mock.patch.object(native, "_still_on", lambda p: True):
            return asyncio.run(native.run(Choice(provider, "deepseek-flash" if provider == "deepseek" else "gemini-3.8-flash", "cheap"),
                                          "system", "task", (), "ScoutVerdict", ctx, max_turns=3, wall_seconds=60, budget_usd=1.0,
                                          audit=mock.Mock(), limits=native.Limits()))

    def test_no_answer_ends_the_session_cleanly_as_an_outage(self):
        from worker.models import outage_class
        for provider in ("deepseek", "google"):
            with self.subTest(provider=provider):
                self.fake.scripts = {provider: ["hang"]}
                self.fake.hits = {}
                t0 = time.monotonic()
                with fast_limits(1.0):
                    res = self._run(provider)
                self.assertLess(time.monotonic() - t0, 8)
                self.assertTrue(res.hard_stop, "no further call, the bundle waits and the policy's next AI takes it")
                self.assertIsNone(res.output)
                self.assertIn("did not answer in 1 s", res.error)
                self.assertEqual(outage_class(res.error), "outage")
                self.assertEqual(self.fake.hits[provider], 2, "the turn and its one retry; no final answer call after a hard stop")
                self.assertEqual([r.unpriced_reason for r in res.rows], ["no_result", "no_result"])

    def test_a_retried_turn_carries_on(self):
        self.fake.scripts = {"deepseek": ["hang", "ok"]}
        with fast_limits(1.0):
            res = self._run("deepseek")
        self.assertIsNotNone(res.output)
        self.assertEqual(res.output["priority"], 1)
        self.assertFalse(res.hard_stop)
        self.assertEqual([r.unpriced_reason for r in res.rows], ["no_result", None])


class GroundedTimeouts(unittest.TestCase):
    def test_grounded_search_tool_fails_plainly_and_books_the_miss(self):
        from worker import tools, prices
        prices.set_table(prices.embedded())

        class Never:
            def __init__(self, *a, **k):
                pass

            async def __aenter__(self):
                return self

            async def __aexit__(self, *exc):
                return False

            async def post(self, *a, **k):
                await asyncio.sleep(30)

        d = Path(tempfile.mkdtemp(prefix="grounded-timeouts-"))
        ctx = tools.ToolContext("run-fake", d, None, [], replay=False, snapshots={})
        t0 = time.monotonic()
        with fast_limits(1.0), mock.patch.object(tools.httpx, "AsyncClient", Never), \
                mock.patch.object(type(tools.SETTINGS), "gemini_api_key", new_callable=mock.PropertyMock, return_value="placeholder"), \
                mock.patch("worker.live.skip_reason", lambda conn, p: None):
            with self.assertRaises(tools.ToolFailed) as cm:
                asyncio.run(tools.search(ctx, {"query": "anything"}))
        self.assertLess(time.monotonic() - t0, 8)
        self.assertIn("did not answer in 1 s", str(cm.exception))
        self.assertEqual(len(ctx.side_rows), 1)
        self.assertEqual(ctx.side_rows[0].unpriced_reason, "no_result")

    def test_thesis_grounding_returns_a_reason_instead_of_hanging(self):
        import httpx
        from worker.thesis import grounding

        class Caller:
            rows: list = []

            def choice(self, task):
                from worker.models import Choice
                return Choice("google", "gemini-3.8-flash", "cheap")

        def never(*a, **k):
            time.sleep(30)
        t0 = time.monotonic()
        with fast_limits(1.0), mock.patch.object(httpx, "post", never), mock.patch.object(grounding._llm, "current", lambda: Caller()), \
                mock.patch("worker.calls.OVERALL_SLACK_SECONDS", 0.5):
            res = grounding._gemini_grounded("prompt", 1)
        self.assertLess(time.monotonic() - t0, 5)
        self.assertIn("did not answer in 1 s", res["reason"])
        self.assertEqual(Caller.rows[-1].unpriced_reason, "no_result")


class NoUnboundedClients(unittest.TestCase):
    """Every HTTP client in the worker names a timeout: a call without one
    could hold the event loop or the job until the wall clock."""

    def test_every_client_names_a_timeout(self):
        import re
        root = Path(__file__).resolve().parents[1] / "worker"
        bad = []
        pat = re.compile(r"httpx\.(post|get|put|request|Client|AsyncClient|stream)\(|urlopen\(")
        for p in root.rglob("*.py"):
            for i, line in enumerate(p.read_text().splitlines(), 1):
                if pat.search(line) and "timeout" not in line and "def " not in line:
                    bad.append(f"{p.relative_to(root)}:{i}: {line.strip()}")
        self.assertEqual(bad, [])


@unittest.skipUnless(DSN, "MANDATE_RESEARCH_TEST_DSN not set")
class ScoutTimeouts(Base):
    """The whole scout job against a throwaway database: a service that never
    answers gives way to the next in the policy, or the job goes back in
    line; no session is left running for the reaper."""

    @classmethod
    def setUpClass(cls):
        cls.workspace = Path(tempfile.mkdtemp(prefix="scout-timeouts-"))
        replay.prepare_process(cls.workspace)
        from worker.config import SETTINGS
        SETTINGS.workspace = cls.workspace
        cls.conn = replay.connect(DSN)
        replay.migrate(cls.conn)

    def setUp(self):
        super().setUp()
        self.saved = replay.save_state(self.conn)
        replay.seed_replay(self.conn)
        self.conn.execute("update jobs set status = 'cancelled' where status in ('queued', 'running')")
        self.conn.execute("delete from provider_status")
        # the replay seed turns on DeepSeek only; these tests need Gemini first in line
        self.conn.execute("update provider_settings set enabled = provider in ('google', 'deepseek')")
        self.tag = uuid.uuid4().hex[:10]

    def tearDown(self):
        self.conn.execute("update jobs set status = 'cancelled' where status in ('queued', 'running')")
        self.conn.execute("delete from provider_status")
        replay.restore_state(self.conn, self.saved)

    def _job(self) -> dict:
        sid = self.conn.execute("""insert into subjects (kind, chain, identifier, name, status) values ('token', 'solana', %s, 'Glowpup', 'candidate')
                                   returning id::text""", (f"MINT{self.tag}",)).fetchone()["id"]
        cid = self.conn.execute(
            """insert into candidates (chain, identifier, name, feed, kind, status, subject_id, gate_passed, labels, reason)
               values ('solana', %s, 'Glowpup', 'dexscreener', 'token', 'gated', %s, true, '{Meme}', 'Paid DexScreener profile')
               returning id::text""", (f"MINT{self.tag}", sid)).fetchone()["id"]
        self.conn.execute("""insert into jobs (kind, subject, priority, subject_id) values ('scout', %s, 1, %s)""",
                          (json.dumps({"candidate_id": cid, "kind": "token", "chain": "solana", "identifier": f"MINT{self.tag}",
                                       "name": "Glowpup"}), sid))
        return {"candidate_id": cid}

    def _scout(self):
        from worker import db, live, scout
        from worker.config import SETTINGS
        from worker.models import Choice
        live.load(self.conn)
        policy = {"classify": [Choice("google", "gemini-3.8-flash", "cheap"), Choice("deepseek", "deepseek-flash", "cheap")]}
        real = live.resolution

        def resolution(conn):
            _, kw = real(conn)
            return copy.deepcopy(policy), kw
        with mock.patch.object(type(SETTINGS), "has_key", lambda self, p: p in ("google", "deepseek")), \
                mock.patch.object(scout.live, "resolution", resolution):
            job = db.claim_job(self.conn, "test")
            t0 = time.monotonic()
            scout.run_scout(self.conn, job)
            took = time.monotonic() - t0
        return job, took

    def test_no_answer_falls_back_to_the_next_ai_and_finishes(self):
        self._job()
        self.fake.scripts = {"google": ["hang"], "deepseek": ["ok"]}
        with fast_limits(1.0):
            job, took = self._scout()
        self.assertLess(took, 10)
        runs = self.conn.execute("select provider, status, error from runs where job_id = %s order by started_at", (job["id"],)).fetchall()
        self.assertEqual([(r["provider"], r["status"]) for r in runs], [("google", "failed"), ("deepseek", "done")])
        self.assertIn("did not answer in 1 s", runs[0]["error"])
        self.assertNotIn("OneShot", runs[0]["error"], "the reason is plain words")
        j = self.conn.execute("select status from jobs where id = %s", (job["id"],)).fetchone()
        self.assertEqual(j["status"], "done")
        led = self.conn.execute("""select unpriced_reason, estimated_usd from cost_ledger
                                   where run_id = (select id from runs where job_id = %s and provider = 'google')""", (job["id"],)).fetchall()
        self.assertEqual([r["unpriced_reason"] for r in led], ["no_result", "no_result"], "both misses are in the ledger")
        self.assertTrue(all(r["estimated_usd"] and r["estimated_usd"] > 0 for r in led))
        cool = self.conn.execute("select available from provider_status where provider = 'google'").fetchone()
        self.assertFalse(cool["available"], "the service that did not answer is cooling")

    def test_no_answer_anywhere_puts_the_job_back_in_line(self):
        self._job()
        self.fake.scripts = {"google": ["hang"], "deepseek": ["hang"]}
        with fast_limits(1.0):
            job, took = self._scout()
        self.assertLess(took, 15)
        runs = self.conn.execute("select status, error from runs where job_id = %s", (job["id"],)).fetchall()
        self.assertEqual(len(runs), 2)
        self.assertTrue(all(r["status"] == "failed" and "did not answer" in r["error"] for r in runs), runs)
        j = self.conn.execute("select status, error, not_before from jobs where id = %s", (job["id"],)).fetchone()
        self.assertEqual(j["status"], "queued", "back in line, never left running for the reaper")
        self.assertIn("did not answer", j["error"])
        self.assertIsNotNone(j["not_before"])
        running = self.conn.execute("select count(*) as n from runs where job_id = %s and status = 'running'", (job["id"],)).fetchone()
        self.assertEqual(running["n"], 0)


if __name__ == "__main__":
    unittest.main()
