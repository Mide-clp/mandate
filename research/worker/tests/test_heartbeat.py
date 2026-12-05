"""The heartbeat file, the healthcheck and the stale limit."""
import os
import tempfile
import time
import unittest
from unittest import mock

from worker import heartbeat


class HeartbeatTest(unittest.TestCase):
    def setUp(self):
        self.dir = tempfile.TemporaryDirectory()
        self.path = os.path.join(self.dir.name, "hb")
        self.env = mock.patch.dict(os.environ, {"MANDATE_RESEARCH_HEARTBEAT_FILE": self.path,
                                                "WORKER_WALL_SECONDS": "1200"}, clear=False)
        self.env.start()
        os.environ.pop("MANDATE_RESEARCH_HEARTBEAT_STALE_SECONDS", None)

    def tearDown(self):
        self.env.stop()
        self.dir.cleanup()

    def test_missing_file_is_unhealthy(self):
        self.assertEqual(heartbeat.check(), 1)

    def test_fresh_beat_is_healthy(self):
        heartbeat.beat("polling")
        self.assertEqual(heartbeat.check(), 0)

    def test_stale_beat_is_unhealthy(self):
        heartbeat.beat("running", now=time.time() - 1600)
        self.assertEqual(heartbeat.stale_after(), 1500)
        self.assertEqual(heartbeat.check(), 1)

    def test_a_long_job_inside_the_wall_stays_healthy(self):
        heartbeat.beat("running", now=time.time() - 1300)
        self.assertEqual(heartbeat.check(), 0)

    def test_explicit_stale_limit_wins(self):
        os.environ["MANDATE_RESEARCH_HEARTBEAT_STALE_SECONDS"] = "60"
        heartbeat.beat("polling", now=time.time() - 90)
        self.assertEqual(heartbeat.check(), 1)

    def test_garbage_file_is_unhealthy(self):
        with open(self.path, "w") as fh:
            fh.write("not json")
        self.assertIsNone(heartbeat.age())
        self.assertEqual(heartbeat.check(), 1)

    def test_database_row_failure_never_raises(self):
        class Broken:
            def execute(self, *a, **k):
                raise RuntimeError("no table")
        heartbeat._state["db_at"] = 0.0
        heartbeat.beat("polling", Broken())
        self.assertEqual(heartbeat.check(), 0)

    def test_database_row_written_at_most_once_a_minute(self):
        calls = []

        class Conn:
            def execute(self, sql, params):
                calls.append(params)
        heartbeat._state["db_at"] = 0.0
        now = time.time()
        heartbeat.beat("polling", Conn(), now=now)
        heartbeat.beat("polling", Conn(), now=now + 10)
        heartbeat.beat("polling", Conn(), now=now + 61)
        self.assertEqual(len(calls), 2)
        self.assertTrue(calls[0][0].startswith("worker:"))


    def test_pulse_beats_while_a_job_holds_the_loop_and_survives_a_lost_connection(self):
        """The pulse writes the loop_runs row from its own thread, so a
        busy worker still looks alive to recovery; it never touches the
        watchdog's clock, so a hung job still trips the watchdog."""
        calls, made = [], []

        class Conn:
            def __init__(self, broken):
                self.broken = broken

            def execute(self, sql, params):
                if self.broken:
                    raise RuntimeError("server closed the connection")
                calls.append(params)

            def close(self):
                pass

        def connect():
            made.append(1)
            return Conn(broken=len(made) == 1)

        heartbeat.beat("running", None, "job-1")
        last = heartbeat._state["last"]
        import threading
        stop = threading.Event()
        self.addCleanup(stop.set)
        heartbeat.start_pulse(connect, interval=0.01, stop=stop)
        deadline = time.time() + 2
        while len(calls) < 2 and time.time() < deadline:
            time.sleep(0.01)
        self.assertGreaterEqual(len(calls), 2)
        self.assertGreaterEqual(len(made), 2, "a failed write reconnects")
        self.assertEqual(calls[0], (heartbeat.name(), "running"))
        self.assertEqual(heartbeat._state["last"], last)


if __name__ == "__main__":
    unittest.main()
