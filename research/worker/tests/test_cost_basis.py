"""scripts/backfill_cost_basis.py on a throwaway database with recorded-shape
CoinGecko answers (no network, no AI): the dry run writes nothing, --apply
fills only empty prices, from /coins/{id}/history at 00:00 UTC of the row's
day, and leaves zero prices, stocks and days beyond the Demo plan's 365 days
alone."""
from __future__ import annotations

import importlib.util
import unittest
import uuid
from datetime import datetime, timedelta, timezone
from pathlib import Path

from tests import scripted as replay

DSN = replay.safe_dsn()
SCRIPT = Path(__file__).resolve().parents[2] / "scripts" / "backfill_cost_basis.py"


def load():
    spec = importlib.util.spec_from_file_location("backfill_cost_basis", SCRIPT)
    mod = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(mod)
    return mod


class DayTests(unittest.TestCase):
    def test_date_form_and_demo_window(self):
        m = load()
        now = datetime(2026, 10, 11, 0, 20, tzinfo=timezone.utc)
        self.assertEqual(m.cg_date(datetime(2026, 1, 5, tzinfo=timezone.utc)), "05-01-2026")
        self.assertIn("365 days", m.day_problem(now - timedelta(days=400), now))
        self.assertIn("00:35", m.day_problem(m.utc_day(now), now))       # today's price is not out yet
        self.assertIsNone(m.day_problem(m.utc_day(now) - timedelta(days=1), now))


@unittest.skipUnless(DSN, "MANDATE_RESEARCH_TEST_DSN not set")
class BackfillTests(unittest.TestCase):
    def setUp(self):
        self.m = load()
        self.conn = replay.connect(DSN)
        c = self.conn
        tag = uuid.uuid4().hex[:8]
        self.now = datetime(2026, 10, 11, 12, 0, tzinfo=timezone.utc)
        pid = c.execute("insert into portfolios (name) values (%s) returning id::text as id", (f"t-{tag}",)).fetchone()["id"]

        def subj(kind, chain, ident):
            return c.execute("insert into subjects (kind, chain, identifier, name) values (%s, %s, %s, %s) returning id::text as id",
                             (kind, chain, ident, f"{ident}-{tag}")).fetchone()["id"]

        coin, tok, stock = subj("coin", None, f"coin-{tag}"), subj("token", "solana", f"Mint{tag}"), subj("stock", None, f"STK{tag}")

        def log(sid, delta, price, days_ago):
            return c.execute("""insert into position_log (portfolio_id, subject_id, qty_total, qty_delta, price_used, value_delta, ts)
                                values (%s, %s, %s, %s, %s, %s, %s) returning id""",
                             (pid, sid, abs(delta), delta, price, None if price is None else delta * price,
                              self.now - timedelta(days=days_ago, hours=5))).fetchone()["id"]

        self.gap_coin = log(coin, 2, None, 10)
        self.gap_tok = log(tok, 1000, None, 3)
        self.old = log(coin, 1, None, 400)
        self.zero = log(stock, 5, 0, 30)
        self.priced = log(coin, 1, 7.5, 2)
        wl = c.execute("insert into watchlists (owner, name) values ('user', %s) returning id::text as id", (f"w-{tag}",)).fetchone()["id"]
        self.wi = c.execute("""insert into watchlist_items (watchlist_id, subject_id, entry_price, added_at) values (%s, %s, null, %s)
                               returning id::text as id""", (wl, coin, self.now - timedelta(days=1, hours=3))).fetchone()["id"]
        self.calls: list[str] = []
        self.tag = tag

        def get(path):
            self.calls.append(path)
            if path.startswith("/coins/solana/contract/"):
                return 200, {"id": f"tok-{tag}"}
            if "/history?date=" in path:
                return 200, {"id": "x", "market_data": {"current_price": {"usd": 2.0 if "tok-" in path else 100.0}}}
            return 404, None

        self.get = get

    def tearDown(self):
        self.conn.close()

    def row(self, i):
        return self.conn.execute("select price_used::float8 as p, value_delta::float8 as v, note from position_log where id = %s", (i,)).fetchone()

    def test_dry_run_then_apply(self):
        import psycopg
        from psycopg.rows import dict_row
        with psycopg.connect(DSN, row_factory=dict_row) as pg:
            report = self.m.run(pg, self.m.Prices(self.get, 60), apply=False, now=self.now)
            pg.rollback()
        self.assertIn("dry run", report)
        self.assertIn("that would be filled", report)
        self.assertIsNone(self.row(self.gap_coin)["p"])          # nothing written
        with psycopg.connect(DSN, row_factory=dict_row) as pg:
            report = self.m.run(pg, self.m.Prices(self.get, 60), apply=True, now=self.now)
            pg.commit()
        r = self.row(self.gap_coin)
        self.assertEqual((r["p"], r["v"]), (100.0, 200.0))
        self.assertIn(f"/coins/coin-{self.tag}/history", r["note"])
        day = (self.now - timedelta(days=10, hours=5)).strftime("%d-%m-%Y")
        self.assertIn(f"/coins/coin-{self.tag}/history?date={day}&localization=false", self.calls)
        self.assertEqual(self.row(self.gap_tok)["p"], 2.0)           # token id from its contract
        self.assertIsNone(self.row(self.old)["p"])                    # beyond 365 days
        self.assertIn("365 days", report)
        self.assertEqual(self.row(self.zero)["p"], 0.0)               # zero left as is
        self.assertEqual(self.row(self.priced)["p"], 7.5)
        w = self.conn.execute("select entry_price::float8 as p, entry_price_at from watchlist_items where id = %s", (self.wi,)).fetchone()
        self.assertEqual(w["p"], 100.0)
        self.assertEqual(w["entry_price_at"].hour, 0)
        self.assertIn("POST /api/portfolio/rebuild", report)
        n = len(self.calls)
        with psycopg.connect(DSN, row_factory=dict_row) as pg:   # idempotent: nothing of ours left to ask about
            self.m.run(pg, self.m.Prices(self.get, 60), apply=True, now=self.now)
            pg.commit()
        self.assertFalse(any(self.tag in c for c in self.calls[n:]))

    def test_call_budget_stops_lookups(self):
        import psycopg
        from psycopg.rows import dict_row
        with psycopg.connect(DSN, row_factory=dict_row) as pg:
            report = self.m.run(pg, self.m.Prices(self.get, 0), apply=False, now=self.now)
            pg.rollback()
        self.assertIn("call budget used up", report)
        self.assertEqual(self.calls, [])
