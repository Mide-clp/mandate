"""Recorded model replies for tests: no live AI, ever.

`recorded()` replaces every way the worker reaches an AI service (the sync
httpx.post the single shots use and the httpx.AsyncClient of the native
loop) with a fake that answers from tests/testinputs/scripted/replies.json and
refuses any other URL. A role is recognised by its system prompt, so each
researcher gets its own replies in order. Web fetches run in replay mode
(MANDATE_RESEARCH_REPLAY=1): they read the seeded snapshot, never the network.

`safe_dsn()` is the test database: MANDATE_RESEARCH_TEST_DSN, refused when the
database is named research (the live one)."""
from __future__ import annotations

import copy
import json
import os
from contextlib import contextmanager
from pathlib import Path
from typing import Any
from urllib.parse import urlparse

FIXTURES = Path(__file__).resolve().parent / "testinputs" / "scripted"
DEEPSEEK = "https://api.deepseek.com/chat/completions"
SNAPSHOT_URL = "https://docs.replaytoken.org/whitepaper"

# Every task on DeepSeek, so every reply has the one recorded shape.
POLICY = {
    "agent_research": [{"provider": "deepseek", "model": "deepseek-v4-pro", "tier": "standard"}],
    "contrarian": [{"provider": "deepseek", "model": "deepseek-v4-pro", "tier": "standard"}],
    "classify": [{"provider": "deepseek", "model": "deepseek-flash", "tier": "cheap"}],
    "extract": [{"provider": "deepseek", "model": "deepseek-flash", "tier": "cheap"}],
    "compile": [{"provider": "deepseek", "model": "deepseek-v4-pro", "tier": "standard"}],
}


def safe_dsn() -> str:
    """MANDATE_RESEARCH_TEST_DSN, or "" when unset. Raises on the live database."""
    dsn = os.environ.get("MANDATE_RESEARCH_TEST_DSN", "")
    if not dsn:
        return ""
    name = urlparse(dsn).path.lstrip("/").split("?")[0]
    if not name:
        for part in dsn.split():
            if part.startswith("dbname="):
                name = part.split("=", 1)[1]
    if name == "research":
        raise RuntimeError("refusing to run tests against a database named research")
    return dsn


def connect(dsn: str):
    import psycopg
    from psycopg.rows import dict_row
    conn = psycopg.connect(dsn, row_factory=dict_row, autocommit=True)
    if conn.execute("select current_database() as d").fetchone()["d"] == "research":
        conn.close()
        raise RuntimeError("refusing to run tests against a database named research")
    return conn


def migrate(conn) -> None:
    """The core's migrations, as the Go migrator records them."""
    root = Path(__file__).resolve().parents[2] / "core" / "internal" / "db" / "migrations"
    conn.execute("create table if not exists schema_migrations (version text primary key, applied_at timestamptz not null default now())")
    done = {r["version"] for r in conn.execute("select version from schema_migrations").fetchall()}
    for path in sorted(root.glob("*.sql")):
        if path.name in done:
            continue
        with conn.transaction():
            conn.execute(path.read_text())
            conn.execute("insert into schema_migrations (version) values (%s)", (path.name,))


class Recorded:
    """Answers model calls from the recorded replies, by role, in order."""

    def __init__(self, replies: dict[str, Any] | None = None):
        from worker.agents import load_registry
        self.replies: dict[str, Any] = replies if replies is not None else json.loads((FIXTURES / "replies.json").read_text())
        self.by_prompt = {spec.system_prompt.strip(): name for name, spec in load_registry(overrides=False).items()}
        self.turn: dict[str, int] = {}
        self.calls: list[str] = []
        self.refused: list[str] = []
        # every request body by role, so a test can read what a role was sent
        self.bodies: list[tuple[str, dict[str, Any]]] = []

    def answer(self, url: str, body: dict[str, Any]) -> dict[str, Any]:
        if url != DEEPSEEK:
            self.refused.append(url)
            raise AssertionError(f"a request left the replay: {url}")
        system = next((m["content"] for m in body.get("messages", []) if m.get("role") == "system"), "")
        role = self.by_prompt.get(system.strip())
        if role is None:
            self.refused.append(f"{url} (unknown system prompt)")
            raise AssertionError("a model call from an unknown role")
        self.calls.append(role)
        self.bodies.append((role, body))
        recorded = self.replies[role]
        if isinstance(recorded, list):
            n = self.turn.get(role, 0)
            self.turn[role] = n + 1
            recorded = recorded[min(n, len(recorded) - 1)]
        return copy.deepcopy(recorded)


class _Response:
    def __init__(self, data: dict[str, Any]):
        self._data = data
        self.status_code = 200
        self.text = json.dumps(data)
        self.headers = {"content-type": "application/json"}

    def json(self) -> dict[str, Any]:
        return self._data


@contextmanager
def recorded(replies: dict[str, Any] | None = None):
    """Install the fake for the duration; yields the Recorded instance.
    replies defaults to the scripted bundle replies; an eval case passes its own."""
    import httpx
    rec = Recorded(replies)
    real_post, real_client = httpx.post, httpx.AsyncClient

    def post(url, *a, json=None, **k):  # noqa: A002 - httpx's own keyword
        return _Response(rec.answer(str(url), json or {}))

    class Client:
        def __init__(self, *a, **k):
            pass

        async def __aenter__(self):
            return self

        async def __aexit__(self, *exc):
            return False

        async def post(self, url, *a, json=None, **k):  # noqa: A002
            return _Response(rec.answer(str(url), json or {}))

        async def get(self, url, *a, **k):
            rec.refused.append(str(url))
            raise AssertionError(f"a request left the replay: {url}")

        def stream(self, *a, **k):
            rec.refused.append(str(a[1] if len(a) > 1 else a))
            raise AssertionError("a streamed request left the replay")

    httpx.post, httpx.AsyncClient = post, Client
    try:
        yield rec
    finally:
        httpx.post, httpx.AsyncClient = real_post, real_client


def save_state(conn) -> dict[str, Any]:
    """The shared rows seed_replay changes, so a test can put them back and
    the next test (or the Go suite on the same database) sees them as before."""
    return {
        "enabled": {r["provider"]: r["enabled"] for r in conn.execute("select provider, enabled from provider_settings").fetchall()},
        "active": [r["id"] for r in conn.execute("select id from model_policy_versions where active").fetchall()],
        "budgets": conn.execute("select daily_usd, monthly_usd, per_session_usd, per_bundle_usd, at_cap from budgets where id = 1").fetchone(),
    }


def restore_state(conn, saved: dict[str, Any]) -> None:
    for provider, enabled in saved["enabled"].items():
        conn.execute("update provider_settings set enabled = %s where provider = %s", (enabled, provider))
    # one active version at a time (a unique index): clear, then restore
    conn.execute("update model_policy_versions set active = false where active")
    conn.execute("update model_policy_versions set active = true where id = any(%s)", (saved["active"],))
    conn.execute("update provider_status set available = true, cooldown_until = null, cooldown_kind = null, cooled_at = null")
    b = saved["budgets"]
    if b:
        conn.execute("""update budgets set daily_usd = %s, monthly_usd = %s, per_session_usd = %s, per_bundle_usd = %s, at_cap = %s
                        where id = 1""", (b["daily_usd"], b["monthly_usd"], b["per_session_usd"], b["per_bundle_usd"], b["at_cap"]))


def seed_replay(conn) -> None:
    """What a replayed run needs in the database: DeepSeek on (and only
    it), the all DeepSeek policy active, the budgets, and the snapshot the
    project researcher fetches."""
    import hashlib
    conn.execute("update provider_settings set enabled = (provider = 'deepseek')")
    conn.execute("update provider_status set available = true, cooldown_until = null, cooldown_kind = null, cooled_at = null")
    conn.execute("update model_policy_versions set active = false where active")
    conn.execute("insert into model_policy_versions (policy, active, note, author) values (%s, true, 'replay test', 'test')",
                 (json.dumps(POLICY),))
    conn.execute("update budgets set daily_usd = 50, monthly_usd = null, per_session_usd = 5, per_bundle_usd = 15, at_cap = 'wait' where id = 1")
    conn.execute("delete from settings where key in ('kill_switch', 'research_roles', 'research_team', 'research_allowed_domains')")
    path = FIXTURES / "whitepaper.txt"
    body = path.read_text()
    digest = hashlib.sha256(body.encode()).hexdigest()
    conn.execute("""insert into snapshots (hash, url, bytes, path, fetched_at) values (%s, %s, %s, %s, now())
                    on conflict (hash) do update set path = excluded.path, fetched_at = now()""",
                 (digest, SNAPSHOT_URL, len(body), str(path)))


def prepare_process(workspace: Path) -> None:
    """Environment the worker reads at import: call before importing worker
    modules in a fresh process."""
    os.environ["MANDATE_RESEARCH_REPLAY"] = "1"
    os.environ["MANDATE_RESEARCH_WORKSPACE"] = str(workspace)
    os.environ.setdefault("MANDATE_RESEARCH_APP_ROOT", str(Path(__file__).resolve().parents[1]))
    workspace.mkdir(parents=True, exist_ok=True)


# The thesis engine's jobs: a finished deep dive on a watched asset queues a
# thesis_build (pipeline.queue_thesis_after_research), and the recorded
# replies cover research only, so the replay leaves those in the queue for
# the test to look at.
THESIS_KINDS = ("thesis_build", "fact_pack", "predicate_check", "book_review")


def run_queue(conn, *, max_jobs: int = 20, skip: tuple[str, ...] = THESIS_KINDS) -> list[dict[str, Any]]:
    """Claim and run every due job but the skipped kinds, the way the
    worker loop does, until the queue is empty. Returns the jobs as run."""
    import asyncio

    from worker import db, live, main, prices
    from worker.config import SETTINGS
    prices.set_table(prices.embedded())
    SETTINGS.allowed_domains = []
    has_key = SETTINGS.__class__.has_key
    SETTINGS.__class__.has_key = lambda self, p: p == "deepseek"  # presence only, no key is read or sent
    done: list[dict[str, Any]] = []
    try:
        for _ in range(max_jobs):
            live.load(conn)
            db.fail_unknown_kinds(conn)
            job = db.claim_job(conn, "replay", skip=frozenset(skip))
            if not job:
                break
            asyncio.run(main.execute(conn, job))
            row = conn.execute("select kind, status, error from jobs where id = %s", (job["id"],)).fetchone()
            done.append({"id": str(job["id"]), **row})
    finally:
        SETTINGS.__class__.has_key = has_key
    return done


def seed_snapshots(conn, snapshots: dict[str, str], directory: Path) -> None:
    """Store each url's body as a snapshot file the replayed fetch serves."""
    import hashlib
    directory.mkdir(parents=True, exist_ok=True)
    for url, body in snapshots.items():
        digest = hashlib.sha256(body.encode()).hexdigest()
        path = directory / f"{digest}.txt"
        path.write_text(body)
        conn.execute("""insert into snapshots (hash, url, bytes, path, fetched_at) values (%s, %s, %s, %s, now())
                        on conflict (hash) do update set path = excluded.path, url = excluded.url, fetched_at = now()""",
                     (digest, url, len(body), str(path)))
