"""Job wall clock limits: every kind stops at its limit, the limit never
exceeds WORKER_WALL_SECONDS, and a timed-out job is marked failed with a
clear error and its errored row."""
from __future__ import annotations

import asyncio
import time

import pytest

from worker import deadline


def test_limit_for_caps_every_kind_at_worker_wall_seconds(monkeypatch):
    monkeypatch.setenv("WORKER_WALL_SECONDS", "600")
    assert deadline.limit_for("scout") == 300
    assert deadline.limit_for("predicate_check") == 600
    assert deadline.limit_for("thesis_build") == 600
    assert deadline.limit_for("research") == 600
    assert deadline.limit_for(None) == 600
    assert deadline.limit_for("a_kind_added_later") == 600
    for kind in ("scout", "synthesis", "research_single", "stage", "research",
                 "fact_pack", "predicate_check", "thesis_build", "book_review"):
        assert kind in deadline.KIND_DEFAULTS


def test_wall_seconds_falls_back(monkeypatch):
    monkeypatch.delenv("WORKER_WALL_SECONDS", raising=False)
    monkeypatch.setenv("MANDATE_RESEARCH_RUN_WALL_SECONDS", "900")
    assert deadline.wall_seconds() == 900
    monkeypatch.setenv("WORKER_WALL_SECONDS", "nonsense")
    assert deadline.wall_seconds() == 900
    monkeypatch.delenv("MANDATE_RESEARCH_RUN_WALL_SECONDS")
    monkeypatch.delenv("WORKER_WALL_SECONDS")
    assert deadline.wall_seconds() == 1200


def test_a_blocking_sync_kind_is_interrupted_at_its_limit():
    async def job():
        time.sleep(5)  # a thesis kind blocked in synchronous code

    started = time.monotonic()
    with pytest.raises(deadline.JobTimeout) as info:
        asyncio.run(deadline.run_limited("predicate_check", 0.2, job))
    assert time.monotonic() - started < 2
    assert info.value.kind == "predicate_check"
    assert "wall clock limit" in str(info.value)


def test_an_async_kind_is_cancelled_at_its_limit():
    cancelled = []

    async def job():
        try:
            await asyncio.sleep(5)
        except asyncio.CancelledError:
            cancelled.append(True)
            raise

    started = time.monotonic()
    with pytest.raises(deadline.JobTimeout):
        asyncio.run(deadline.run_limited("research", 0.2, job, grace=5))
    assert time.monotonic() - started < 2
    assert cancelled == [True]


def test_an_async_kind_blocked_in_sync_code_hits_the_backstop():
    async def job():
        time.sleep(5)  # a blocking HTTP call inside an async job: wait_for cannot fire

    started = time.monotonic()
    with pytest.raises(deadline.JobTimeout) as info:
        asyncio.run(deadline.run_limited("stage", 0.2, job, grace=0.2))
    assert time.monotonic() - started < 2
    assert info.value.seconds == 0.2  # the error names the limit, not the grace


def test_job_code_cannot_swallow_the_timeout():
    async def job():
        try:
            time.sleep(5)
        except Exception:  # the broad handlers in the job code
            return "swallowed"

    with pytest.raises(deadline.JobTimeout):
        asyncio.run(deadline.run_limited("book_review", 0.2, job))


def test_a_job_inside_its_limit_returns_and_disarms_the_alarm():
    async def job():
        return 42

    assert asyncio.run(deadline.run_limited("scout", 1, job)) == 42
    time.sleep(1.2)  # a leftover alarm would raise here


class FakeResult:
    def __init__(self, row):
        self.row = row

    def fetchone(self):
        return self.row


class FakeConn:
    def __init__(self, bundle=None, cost=None):
        self.bundle, self.cost = bundle, cost
        self.sql: list[tuple[str, tuple]] = []

    def execute(self, sql, params=()):
        self.sql.append((" ".join(sql.split()), params))
        if "from run_bundles where job_id" in sql:
            return FakeResult({"id": self.bundle} if self.bundle else None)
        if "sum(cost_usd)" in sql:
            return FakeResult({"cost": self.cost})
        return FakeResult(None)


def test_a_timed_out_job_is_failed_with_a_clear_error_and_its_errored_row(monkeypatch):
    monkeypatch.setenv("WORKER_WALL_SECONDS", "1200")
    conn = FakeConn(cost=None)
    job = {"id": "j1", "kind": "predicate_check", "subject": {"name": "SOL"}}
    err = deadline.fail_timed_out(conn, job, deadline.JobTimeout("predicate_check", 900))
    assert err.startswith("timed out after 15 min, the job wall clock limit for predicate_check")
    updates: dict = {}
    for sql, params in conn.sql:
        if sql.startswith("update"):
            updates.setdefault(sql.split()[1], params)  # the first update of each table
    assert updates["runs"][1] == "j1" and "status = 'failed'" in next(s for s, _ in conn.sql if s.startswith("update runs"))
    assert updates["jobs"] == (err, "j1")
    insert = next(p for s, p in conn.sql if s.startswith("insert into events"))
    topic, entity, entity_id, payload, actor, verb = insert
    assert (topic, entity, entity_id, actor, verb) == ("job.finished", "job", "j1", "Predicate check", "errored")
    assert '"provider_message": "Timed out after 15 min"' in payload
    assert '"cost_usd": null' in payload
    # the cost caches are refreshed from the rows written as the calls returned
    assert any(s.startswith("update runs r set cost_usd") for s, _ in conn.sql)


def test_a_timed_out_bundle_fails_through_finish_bundle(monkeypatch):
    calls = []
    from worker import db
    monkeypatch.setattr(db, "finish_bundle", lambda conn, bid, status, error, **kw: calls.append((bid, status, error)))
    conn = FakeConn(bundle="b1")
    deadline.fail_timed_out(conn, {"id": "j2", "kind": "research", "subject": {}}, deadline.JobTimeout("research", 1200))
    assert calls == [("b1", "failed", "timed out after 20 min")]
    assert not any(s.startswith("insert into events") for s, _ in conn.sql)
