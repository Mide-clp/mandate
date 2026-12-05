"""A stock deep dive end to end on recorded model replies (no live AI) and
recorded data (tests/testinputs/equity, a fictional company): the four equity
researchers, technicals computed in code, the equity Contrarian and
Synthesis, the report in the same shape as crypto's, and the thesis build
it queues for a watched stock. Needs MANDATE_RESEARCH_TEST_DSN (a throwaway
Postgres, never Mandate database); the pure parts run without it."""
from __future__ import annotations

import asyncio
import json
import tempfile
import unittest
import uuid
from pathlib import Path

from tests import scripted as replay

DSN = replay.safe_dsn()
FIX = Path(__file__).resolve().parent / "testinputs"


class PureTests(unittest.TestCase):
    def test_market_and_roles(self):
        from worker.agents import EQUITY_RESEARCHERS, bundle_roles, load_registry, market_of
        self.assertEqual(market_of({"kind": "stock"}), "equity")
        self.assertEqual(market_of({"kind": "token"}), "crypto")
        self.assertEqual(bundle_roles("equity"), (EQUITY_RESEARCHERS, "contrarian_equity", "synthesis_equity"))
        reg = load_registry(overrides=False)
        for n in (*EQUITY_RESEARCHERS, "contrarian_equity", "synthesis_equity"):
            self.assertEqual(reg[n].market, "equity", n)
        # the equity researchers read the equity protocol, the crypto ones the crypto protocol
        self.assertIn("listed stocks", reg["business"].system_prompt)
        self.assertNotIn("listed stocks", reg["project"].system_prompt)
        # four researcher sessions, like crypto
        self.assertEqual(len(EQUITY_RESEARCHERS), 4)

    def test_task_text_names_exchange_ticker_and_cik(self):
        from worker.agents import load_registry
        from worker.pipeline import _task_text
        spec = load_registry(overrides=False)["business"]
        t = _task_text({"kind": "stock", "chain": "XNAS", "identifier": "HLSX", "name": "Harbor Lantern Systems Inc.",
                        "meta": {"cik": "1990001", "exchange": "Nasdaq", "sector": "Technology", "industry": "Computer Hardware"}},
                       spec, Path("/tmp/x"))
        self.assertIn("Exchange: Nasdaq (XNAS). Ticker: HLSX (SEC CIK 1990001).", t)
        self.assertIn("Sector: Technology, Computer Hardware.", t)
        self.assertNotIn("Chain:", t)

    def test_research_note_line_and_no_advice_words(self):
        from worker.pipeline import NOT_ADVICE, note_line
        r = {"thesis": "Strong buy here; take profit later.", "risks": ["One supplier", NOT_ADVICE]}
        note_line(r)
        self.assertEqual(r["risks"], ["One supplier", NOT_ADVICE])
        self.assertNotIn("buy", r["thesis"].lower())
        self.assertNotIn("take profit", r["thesis"].lower())

    def test_equity_report_validates_equity_components_only(self):
        from worker.schemas import SCHEMAS
        replies = json.loads((FIX / "scripted" / "replies_equity.json").read_text())
        raw = json.loads(replies["synthesis_equity"]["choices"][0]["message"]["content"])
        rep = SCHEMAS["EquityReport"].model_validate(raw)
        self.assertEqual(rep.benchmark, "SPY")
        bad = dict(raw, claims=[dict(raw["claims"][0], component="traction")])
        with self.assertRaises(Exception):
            SCHEMAS["EquityReport"].model_validate(bad)


def seed_snapshot_files(conn, directory: Path) -> None:
    """The recorded data bodies as snapshots the replayed data tools read,
    with the header _replay expects."""
    import hashlib
    directory.mkdir(parents=True, exist_ok=True)
    for f in sorted((FIX / "equity").glob("*.json")):
        e = json.loads(f.read_text())
        body = f"# url: {e['url']}\n# fetched_at: 2026-10-12T08:00:00Z\n# status: {e['status']}\n\n{e['text']}"
        digest = hashlib.sha256(body.encode()).hexdigest()
        path = directory / f"{digest}.txt"
        path.write_text(body)
        conn.execute("""insert into snapshots (hash, url, bytes, path, fetched_at) values (%s, %s, %s, %s, now())
                        on conflict (hash) do update set path = excluded.path, url = excluded.url, fetched_at = now()""",
                     (digest, e["url"], len(body), str(path)))


def run_research_only(conn, max_jobs: int = 10) -> list[dict]:
    """Claim and run research jobs only (a thesis build queued on the way is
    left in the queue for the assertions)."""
    from worker import db, live, main, prices
    from worker.config import SETTINGS
    prices.set_table(prices.embedded())
    SETTINGS.allowed_domains = []
    has_key = SETTINGS.__class__.has_key
    SETTINGS.__class__.has_key = lambda self, p: p == "deepseek"
    done = []
    try:
        for _ in range(max_jobs):
            live.load(conn)
            job = db.claim_job(conn, "replay", skip=frozenset(k for k in db.KNOWN_KINDS if k != "research"))
            if not job:
                break
            asyncio.run(main.execute(conn, job))
            row = conn.execute("select kind, status, error from jobs where id = %s", (job["id"],)).fetchone()
            done.append({"id": str(job["id"]), **row})
    finally:
        SETTINGS.__class__.has_key = has_key
    return done


@unittest.skipUnless(DSN, "MANDATE_RESEARCH_TEST_DSN not set")
class StockBundleTests(unittest.TestCase):
    def setUp(self):
        self.workspace = Path(tempfile.mkdtemp(prefix="stock-bundle-"))
        replay.prepare_process(self.workspace)
        from worker.config import SETTINGS
        SETTINGS.workspace = self.workspace
        self.conn = replay.connect(DSN)
        replay.migrate(self.conn)
        self.saved = replay.save_state(self.conn)
        self.addCleanup(replay.restore_state, self.conn, self.saved)
        replay.seed_replay(self.conn)
        self.conn.execute("update jobs set status = 'cancelled' where status in ('queued', 'running')")
        seed_snapshot_files(self.conn, self.workspace / "seeded")
        self.replies = json.loads((FIX / "scripted" / "replies_equity.json").read_text())

    def _stock(self, watched: bool) -> str:
        tag = uuid.uuid4().hex[:6].upper()
        sid = self.conn.execute(
            """insert into subjects (kind, chain, identifier, name, symbol, status, meta) values ('stock', 'XNAS', 'HLSX', %s, 'HLSX', %s,
               '{"cik": "1990001", "exchange": "Nasdaq", "sector": "Technology", "industry": "Computer Hardware"}'::jsonb) returning id::text""",
            (f"Harbor Lantern Systems {tag}", "watchlist" if watched else "candidate")).fetchone()["id"]
        if watched:
            wl = self.conn.execute("insert into watchlists (owner, name) values ('user', %s) returning id::text", (f"Synthetic {tag}",)).fetchone()["id"]
            self.conn.execute("insert into watchlist_items (watchlist_id, subject_id, entry_price) values (%s, %s, 48)", (wl, sid))
        self.conn.execute("""insert into jobs (kind, subject, priority, subject_id, queued_by)
                             select 'research', jsonb_build_object('kind', kind, 'chain', chain, 'identifier', identifier, 'name', name,
                                    'trigger', 'watchlist'), 3, id, 'you' from subjects where id = %s""", (sid,))
        return sid

    def test_stock_deep_dive_on_recorded_replies(self):
        sid = self._stock(watched=True)
        with replay.recorded(self.replies) as rec:
            jobs = run_research_only(self.conn)
        self.assertEqual(rec.refused, [])
        self.assertEqual([(j["kind"], j["status"]) for j in jobs], [("research", "done")], jobs)
        for role in ("business", "fundamentals", "ownership", "news", "contrarian_equity", "synthesis_equity"):
            self.assertIn(role, rec.calls)
        self.assertEqual(rec.calls.count("fundamentals"), 2)   # a company_financials turn on replayed SEC data, then the answer
        c = self.conn
        rep = c.execute("select id::text, bundle_id::text, direction, risks, thesis, valuation from reports where subject_id = %s", (sid,)).fetchone()
        self.assertIsNotNone(rep)
        self.assertEqual(rep["direction"], "neutral")
        self.assertEqual(rep["risks"][-1], "Generated research, may be wrong, not financial advice.")
        self.assertNotIn("buy now", rep["thesis"].lower())
        self.assertEqual(rep["valuation"]["value_measured_in"], "free cash flow")
        comps = {r["component"] for r in c.execute("""select distinct component from evidence where run_id in
                                                      (select id from runs where bundle_id = %s)""", (rep["bundle_id"],)).fetchall()}
        self.assertTrue({"business_quality", "fundamentals", "insider_flows", "narrative", "technicals", "risk"} <= comps, comps)
        self.assertFalse(comps & {"traction", "tokenomics", "onchain"})
        roles = {r["role"]: r for r in c.execute("select role, provider, status, cost_usd from runs where bundle_id = %s", (rep["bundle_id"],)).fetchall()}
        self.assertEqual(roles["technicals"]["provider"], "code")
        self.assertEqual(roles["technicals"]["status"], "done")
        # the yardstick of a stock's call is SPY, never BTC (the console words the call from it)
        bench = c.execute("select report->>'benchmark' as b from runs where bundle_id = %s and role = 'synthesis'", (rep["bundle_id"],)).fetchone()
        self.assertEqual(bench["b"], "SPY")
        kinds = {r["kind"] for r in c.execute("select distinct kind from cost_ledger where run_id in (select id from runs where bundle_id = %s)",
                                               (rep["bundle_id"],)).fetchall()}
        self.assertTrue({"business", "fundamentals", "ownership", "news", "contrarian", "synthesis"} <= kinds, kinds)
        tools = {r["tool"] for r in c.execute("select tool from tool_calls where run_id in (select id from runs where bundle_id = %s)",
                                              (rep["bundle_id"],)).fetchall()}
        self.assertIn("company_financials", tools)
        # the stage and the budget key: a stock deep dive is a 'research' job, the Deep research stage
        self.assertEqual(c.execute("select kind from jobs where id = %s", (jobs[0]["id"],)).fetchone()["kind"], "research")
        # the thesis engine is queued for the watched stock, on the watchlist (no portfolio), from this report
        th = c.execute("select subject, priority, status from jobs where kind = 'thesis_build' and subject_id = %s", (sid,)).fetchall()
        self.assertEqual(len(th), 1)
        body = th[0]["subject"]
        self.assertEqual((body["report_id"], body["portfolio_id"], body["status"], body["reason"]), (rep["id"], None, "active", "research"))
        self.assertEqual(c.execute("select status from subjects where id = %s", (sid,)).fetchone()["status"], "watchlist")

    def test_unwatched_stock_gets_no_thesis_and_a_young_thesis_is_not_rebuilt(self):
        from worker.pipeline import queue_thesis_after_research
        loose = self._stock(watched=False)
        self.conn.execute("update jobs set status = 'cancelled' where subject_id = %s", (loose,))
        self.assertIsNone(queue_thesis_after_research(self.conn, loose, None))
        sid = self._stock(watched=True)
        self.conn.execute("update jobs set status = 'cancelled' where subject_id = %s", (sid,))
        self.conn.execute("""insert into thesis (subject_id, portfolio_id, version, status, stance, horizon_months, headline, body, fact_hash)
                             values (%s, null, 1, 'active', 'hold', 12, 'Synthetic', 'Synthetic', '')""", (sid,))
        self.assertIsNone(queue_thesis_after_research(self.conn, sid, None))
        self.conn.execute("update thesis set created_at = now() - interval '40 days' where subject_id = %s", (sid,))
        jid = queue_thesis_after_research(self.conn, sid, None)
        self.assertIsNotNone(jid)
        body = self.conn.execute("select subject from jobs where id = %s", (jid,)).fetchone()["subject"]
        self.assertEqual(body["status"], "proposed")
        self.assertIsNone(queue_thesis_after_research(self.conn, sid, None))   # one at a time
        self.conn.execute("update jobs set status = 'cancelled' where id = %s", (jid,))


if __name__ == "__main__":
    unittest.main()
