"""Graceful stop and restart recovery (worker/worker/shutdown.py).

On 11 Oct 2026 every reaped session in a day had started minutes before a
deploy recreated the worker. Now SIGTERM ends the job after its current call
and puts it back in line (queued, no attempt counted, its sessions
"interrupted" with their ledger rows kept, a deep dive resuming with the
roles that finished), and a worker that starts puts back what a previous
instance left running. The reaper's own label ("lost: the worker stopped
responding") is tested with the reaper, in core/internal/scheduler.

The pure tests always run; the database tests need a throwaway Postgres
(MANDATE_RESEARCH_TEST_DSN, never Mandate) and answer every model call from recorded
replies, so nothing reaches an AI service."""
from __future__ import annotations

import asyncio
import copy
import json
import os
import signal
import tempfile
import time
import unittest
import uuid
from pathlib import Path

import pytest

from tests import scripted as replay
from worker import deadline, shutdown

DSN = replay.safe_dsn()


@pytest.fixture(autouse=True)
def _clear_stop():
    shutdown.reset()
    yield
    shutdown.reset()
    signal.signal(signal.SIGTERM, signal.SIG_DFL)
    signal.signal(signal.SIGINT, signal.default_int_handler)


def test_sigterm_asks_for_a_stop_and_does_not_kill():
    shutdown.install()
    os.kill(os.getpid(), signal.SIGTERM)
    assert shutdown.requested()
    with pytest.raises(shutdown.Interrupted):
        shutdown.checkpoint()


def test_sigint_asks_for_a_stop_too():
    shutdown.install()
    os.kill(os.getpid(), signal.SIGINT)
    assert shutdown.requested()


def test_checkpoint_is_quiet_until_a_stop():
    shutdown.checkpoint()
    shutdown.request(grace=30)
    with pytest.raises(shutdown.Interrupted):
        shutdown.checkpoint()


def test_grace_seconds(monkeypatch):
    monkeypatch.delenv("WORKER_STOP_GRACE_SECONDS", raising=False)
    assert shutdown.grace_seconds() == 45
    monkeypatch.setenv("WORKER_STOP_GRACE_SECONDS", "20")
    assert shutdown.grace_seconds() == 20
    monkeypatch.setenv("WORKER_STOP_GRACE_SECONDS", "nonsense")
    assert shutdown.grace_seconds() == 45
    # compose's stop_grace_period must cover the grace and the alarm after it
    compose = (Path(__file__).resolve().parents[3] / "compose.yaml").read_text()
    worker = compose[compose.index("\n  research-worker:"):]
    period = int(worker.split("stop_grace_period:", 1)[1].split()[0].rstrip("s"))
    assert period > shutdown.GRACE_SECONDS + shutdown.ALARM_AFTER_CANCEL


def _limited(kind: str, job, grace: float) -> float:
    """Run job under its limit the way the main loop does, ask for a stop,
    and return how long it took to end in Interrupted or CancelledError."""
    async def go():
        lp = asyncio.get_running_loop()
        task = asyncio.ensure_future(deadline.run_limited(kind, 30, job))
        shutdown.on_job(lambda: lp.call_soon_threadsafe(task.cancel), deadline.bring_forward)
        try:
            await asyncio.sleep(0)
            shutdown.request(grace=grace)
            await task
        finally:
            shutdown.on_job(None, None)

    started = time.monotonic()
    with pytest.raises((shutdown.Interrupted, asyncio.CancelledError)):
        asyncio.run(go())
    return time.monotonic() - started


def test_a_blocked_sync_job_is_cut_at_the_grace(monkeypatch):
    """SIGTERM lands while a synchronous job blocks the event loop: its
    alarm is brought forward and cuts it at the grace."""
    import threading
    monkeypatch.setattr(shutdown, "ALARM_AFTER_CANCEL", 0.1)
    monkeypatch.setenv("WORKER_STOP_GRACE_SECONDS", "0.2")
    shutdown.install()

    async def job():
        threading.Timer(0.1, os.kill, (os.getpid(), signal.SIGTERM)).start()
        time.sleep(5)  # a thesis kind blocked in synchronous code, never reaching a checkpoint

    async def go():
        lp = asyncio.get_running_loop()
        task = asyncio.ensure_future(deadline.run_limited("predicate_check", 30, job))
        shutdown.on_job(lambda: lp.call_soon_threadsafe(task.cancel), deadline.bring_forward)
        try:
            await task
        finally:
            shutdown.on_job(None, None)

    started = time.monotonic()
    with pytest.raises(shutdown.Interrupted):
        asyncio.run(go())
    assert time.monotonic() - started < 2


def test_a_stop_before_the_job_starts_still_cuts_it(monkeypatch):
    monkeypatch.setattr(shutdown, "ALARM_AFTER_CANCEL", 0.1)
    shutdown.request(grace=0.2)

    async def job():
        time.sleep(5)

    async def go():
        await deadline.run_limited("predicate_check", 30, job)

    started = time.monotonic()
    with pytest.raises(shutdown.Interrupted):
        asyncio.run(go())
    assert time.monotonic() - started < 2


def test_an_async_job_is_cancelled_at_the_grace():
    async def job():
        await asyncio.sleep(5)  # a call in flight that does not end in time

    assert _limited("research", job, 0.2) < 2


def test_a_job_that_reaches_a_checkpoint_stops_there():
    calls = []

    async def job():
        for i in range(50):
            shutdown.checkpoint()
            calls.append(i)
            await asyncio.sleep(0.01)

    assert _limited("research", job, 30) < 2
    assert len(calls) < 5


def _recorded_with_a_tool_turn() -> dict:
    """The scripted replies, with the devil's advocate opening on a tool call (the
    project researcher's first turn) before its final answer, so a stop
    asked during that call lands at the checkpoint before the tool."""
    replies = json.loads((replay.FIXTURES / "replies.json").read_text())
    opening = copy.deepcopy(replies["project"][0])
    final = replies["contrarian"][-1] if isinstance(replies["contrarian"], list) else replies["contrarian"]
    replies["contrarian"] = [opening, final]
    return replies


@unittest.skipUnless(DSN, "MANDATE_RESEARCH_TEST_DSN not set")
class StopTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.workspace = Path(tempfile.mkdtemp(prefix="graceful-"))
        replay.prepare_process(cls.workspace)
        from worker.config import SETTINGS
        SETTINGS.workspace = cls.workspace
        cls.conn = replay.connect(DSN)
        replay.migrate(cls.conn)

    def setUp(self):
        from worker import prices
        from worker.config import SETTINGS
        SETTINGS.workspace = self.workspace
        SETTINGS.allowed_domains = []
        prices.set_table(prices.embedded())
        self.has_key = SETTINGS.__class__.has_key
        SETTINGS.__class__.has_key = lambda self, p: p == "deepseek"  # presence only, no key is read or sent
        self.saved = replay.save_state(self.conn)
        replay.seed_replay(self.conn)
        self.conn.execute("update jobs set status = 'cancelled' where status in ('queued', 'running')")

    def tearDown(self):
        from worker.config import SETTINGS
        SETTINGS.__class__.has_key = self.has_key
        replay.restore_state(self.conn, self.saved)

    def _deep_dive(self) -> tuple[str, str]:
        tag = uuid.uuid4().hex[:10]
        subject = {"kind": "token", "chain": "solana", "identifier": f"MINT{tag}", "name": "Replay Token"}
        sid = self.conn.execute("""insert into subjects (kind, chain, identifier, name, status) values ('token', 'solana', %s, 'Replay Token', 'scouted')
                                   returning id::text""", (subject["identifier"],)).fetchone()["id"]
        jid = self.conn.execute("insert into jobs (kind, subject, priority, subject_id) values ('research', %s, 2, %s) returning id::text",
                                (json.dumps(subject), sid)).fetchone()["id"]
        return jid, sid

    def _run(self, worker: str = "graceful-test") -> dict:
        from unittest import mock

        from worker import db, live, main
        live.load(self.conn)
        job = db.claim_job(self.conn, worker)
        self.assertIsNotNone(job)
        with mock.patch("worker.db.connect", lambda: replay.connect(DSN)):  # a fresh connection after a stop
            self.conn = asyncio.run(main.run_claimed(self.conn, job))
        return job

    def test_sigterm_mid_session_puts_the_job_back_and_the_retry_reuses_finished_roles(self):
        jid, _ = self._deep_dive()
        shutdown.install()
        with replay.recorded(_recorded_with_a_tool_turn()) as rec:
            real = rec.answer

            def answer(url, body):
                out = real(url, body)
                if rec.calls[-1] == "contrarian":
                    os.kill(os.getpid(), signal.SIGTERM)  # the deploy, while the call is in flight
                return out

            rec.answer = answer
            self._run()
        self.assertEqual(rec.refused, [])
        job = self.conn.execute("select status, attempts, worker, error, not_before from jobs where id = %s", (jid,)).fetchone()
        self.assertEqual(job["status"], "queued")
        self.assertEqual(job["attempts"], 0)
        self.assertIsNone(job["worker"])
        self.assertIsNone(job["not_before"])
        self.assertEqual(job["error"], shutdown.REASON)
        runs = {r["role"]: r for r in self.conn.execute(
            """select role, status, error, cost_usd, (select count(*) from cost_ledger l where l.run_id = r.id) as rows
               from runs r where job_id = %s""", (jid,)).fetchall()}
        self.assertEqual(runs["contrarian"]["status"], "interrupted")
        self.assertEqual(runs["contrarian"]["error"], shutdown.REASON)
        self.assertGreaterEqual(runs["contrarian"]["rows"], 1, "the call in flight finished and its ledger row stays")
        for role in ("project", "social", "narrative", "onchain"):
            self.assertEqual(runs[role]["status"], "done", role)
        self.assertNotIn("failed", {r["status"] for r in runs.values()})
        self.assertEqual(self.conn.execute("select status from run_bundles where job_id = %s", (jid,)).fetchone()["status"], "waiting")
        ev = self.conn.execute("select verb, actor, payload from events where entity = 'job' and entity_id = %s and topic = 'job.interrupted'",
                               (jid,)).fetchone()
        self.assertEqual((ev["verb"], ev["actor"]), ("interrupted", "Scheduler"))
        self.assertEqual(ev["payload"]["roles"], ["contrarian"])
        self.assertIsNone(self.conn.execute("select 1 from events where entity_id = %s and topic = 'job.finished'", (jid,)).fetchone())

        # the next worker picks it up: only the devil's advocate and the final review run
        shutdown.reset()
        with replay.recorded() as rec2:
            self._run()
        self.assertEqual(rec2.refused, [])
        self.assertEqual(sorted(set(rec2.calls)), ["contrarian", "synthesis"])
        job = self.conn.execute("select status, attempts from jobs where id = %s", (jid,)).fetchone()
        self.assertEqual((job["status"], job["attempts"]), ("done", 0))
        self.assertEqual(self.conn.execute("select count(*) as n from run_bundles where job_id = %s", (jid,)).fetchone()["n"], 1)
        self.assertEqual(self.conn.execute("select status from run_bundles where job_id = %s", (jid,)).fetchone()["status"], "done")
        # the interrupted session keeps its rows; the whole job's ledger is the runs' total
        totals = self.conn.execute(
            """select (select sum(cost_usd) from cost_ledger where run_id in (select id from runs where job_id = %s)) as ledger,
                      (select sum(cost_usd) from runs where job_id = %s) as runs""", (jid, jid)).fetchone()
        self.assertEqual(totals["ledger"], totals["runs"])

    def test_a_stop_while_idle_claims_nothing(self):
        from worker import main
        self._deep_dive()
        shutdown.request(grace=1)

        async def bounded():
            await asyncio.wait_for(main.loop(), timeout=20)

        from unittest import mock
        with mock.patch("worker.main._watchdog"), mock.patch("worker.main._pulse"), mock.patch("worker.db.connect", lambda: replay.connect(DSN)):
            asyncio.run(bounded())
        self.assertEqual(self.conn.execute("select count(*) as n from jobs where status = 'running'").fetchone()["n"], 0)
        from worker import heartbeat
        row = self.conn.execute("select last_error from loop_runs where name = %s", (heartbeat.name(),)).fetchone()
        self.assertEqual(row["last_error"], "stopped", "the next worker reads this and recovers at once")


@unittest.skipUnless(DSN, "MANDATE_RESEARCH_TEST_DSN not set")
class RecoveryTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.conn = replay.connect(DSN)
        replay.migrate(cls.conn)

    def setUp(self):
        self.conn.execute("update jobs set status = 'cancelled' where status in ('queued', 'running')")
        self.tag = uuid.uuid4().hex[:8]

    def _held(self, worker: str, minutes: int = 10) -> tuple[str, str]:
        jid = self.conn.execute(
            """insert into jobs (kind, subject, status, worker, started_at, attempts)
               values ('scout', %s, 'running', %s, now() - make_interval(mins => %s), 1) returning id::text""",
            (json.dumps({"name": f"Held {self.tag}"}), worker, minutes)).fetchone()["id"]
        rid = self.conn.execute(
            """insert into runs (id, job_id, status, model, prompt_version, started_at)
               values (gen_random_uuid(), %s, 'running', 'deepseek-flash', 'test', now() - make_interval(mins => %s)) returning id::text""",
            (jid, minutes)).fetchone()["id"]
        self.conn.execute("""insert into cost_ledger (run_id, job_id, provider, model, kind, cost_usd, usage_raw, called_at)
                             values (%s, %s, 'deepseek', 'deepseek-flash', 'scout', 0.001, '{}', now())""", (rid, jid))
        return jid, rid

    def _beat(self, worker: str, ago_s: int) -> None:
        self.conn.execute("""insert into loop_runs (name, last_started, last_finished, last_ok, runs, updated_at)
                             values (%s, now(), now(), true, 1, now() - make_interval(secs => %s))
                             on conflict (name) do update set updated_at = excluded.updated_at""", (f"worker:{worker}", ago_s))

    def _state(self, jid: str, rid: str) -> tuple:
        j = self.conn.execute("select status, attempts, error from jobs where id = %s", (jid,)).fetchone()
        r = self.conn.execute("select status, error, cost_usd from runs where id = %s", (rid,)).fetchone()
        return j["status"], j["attempts"], j["error"], r["status"], r["error"], r["cost_usd"]

    def test_start_puts_back_what_the_previous_instance_left_running(self):
        me = f"me-{self.tag}"
        jid, rid = self._held(me, minutes=1)
        self._beat(me, 0)
        self.assertEqual(shutdown.recover_orphans(self.conn, me), [jid])
        status, attempts, err, rstatus, rerr, cost = self._state(jid, rid)
        self.assertEqual((status, attempts, err), ("queued", 1, shutdown.REASON), "no attempt counted")
        self.assertEqual((rstatus, rerr), ("interrupted", shutdown.REASON))
        self.assertIsNotNone(cost, "the ledger row stays and the run's cost follows it")
        self.assertEqual(self.conn.execute("select verb from events where entity_id = %s and topic = 'job.interrupted'", (jid,)).fetchone()["verb"],
                         "interrupted")

    def test_a_quiet_worker_loses_its_job_and_a_live_one_keeps_it(self):
        me, gone, live = f"me-{self.tag}", f"gone-{self.tag}", f"live-{self.tag}"
        self._beat(me, 0)
        self._beat(gone, 600)
        self._beat(live, 10)
        g, gr = self._held(gone)
        lj, lr = self._held(live)
        nobody, nr = self._held(f"never-beat-{self.tag}")
        out = shutdown.recover_orphans(self.conn, me)
        self.assertIn(g, out)
        self.assertIn(nobody, out)
        self.assertNotIn(lj, out)
        self.assertEqual(self._state(lj, lr)[0], "running", "a live worker's job is the reaper's, never recovery's")
        self.assertEqual(self._state(g, gr)[3], "interrupted")

    def test_a_worker_that_said_stopped_loses_its_job_at_once(self):
        me, old = f"me-{self.tag}", f"old-{self.tag}"
        self._beat(me, 0)
        self._beat(old, 5)
        self.conn.execute("update loop_runs set last_error = 'stopped' where name = %s", (f"worker:{old}",))
        j, r = self._held(old)
        self.assertEqual(shutdown.recover_orphans(self.conn, me), [j])
        self.assertEqual(self._state(j, r)[3], "interrupted")

    def test_no_heartbeat_of_its_own_means_no_guessing(self):
        me, gone = f"me-{self.tag}", f"gone-{self.tag}"
        self._beat(gone, 600)
        g, _ = self._held(gone)
        self.assertEqual(shutdown.recover_orphans(self.conn, me), [], "loop_runs not written: only the same name counts")
        self.assertEqual(self.conn.execute("select status from jobs where id = %s", (g,)).fetchone()["status"], "running")

    def test_a_job_started_just_now_is_left_alone(self):
        me, other = f"me-{self.tag}", f"other-{self.tag}"
        self._beat(me, 0)
        j, _ = self._held(other, minutes=0)
        self.assertNotIn(j, shutdown.recover_orphans(self.conn, me))


if __name__ == "__main__":
    unittest.main()
