"""The final review's scenario check (worker.review_check) and the analogues
base rate (worker.history.analogues). No model is called; names are
placeholders."""
from __future__ import annotations

import copy
import math
import unittest
from datetime import date, timedelta

from worker import review_check
from worker.history import analogues, calc


def scenario(name: str, p: float, **kw) -> dict:
    base = {"name": name, "probability": p, "assumption": "a", "implied_change_pct": {"bear": -40, "base": 0, "bull": 60}[name],
            "horizon_days": 90, "catalysts": [{"event": "Token unlock of 5% of supply", "when": "2026-11-15", "claim_ids": ["onchain-1"]}],
            "evidence_claim_ids": ["onchain-1"], "probability_basis": "base rate 0.25 from analogues (n=22), +0.05 for narrative-2"}
    base.update(kw)
    return base


GOOD = {"direction": "neutral", "unknowns": [], "scenarios": [scenario("bear", 0.3), scenario("base", 0.45), scenario("bull", 0.25)]}
KNOWN = {"onchain-1", "narrative-2"}


class CheckTests(unittest.TestCase):
    def test_a_complete_neutral_report_passes(self):
        self.assertEqual(review_check.offences(copy.deepcopy(GOOD), KNOWN), [])

    def test_each_gap_is_named(self):
        r = copy.deepcopy(GOOD)
        r["scenarios"][2].update(catalysts=[{"event": "Listing", "when": "soon", "claim_ids": []}], horizon_days=None,
                                 implied_change_pct=None, probability_basis="", evidence_claim_ids=["made-up-9"])
        gaps = review_check.offences(r, KNOWN)
        self.assertEqual(len(gaps), 5, gaps)
        self.assertTrue(all(g.startswith("bull:") for g in gaps))
        self.assertEqual(r["scenarios"][2]["evidence_claim_ids"], [])  # the unknown id was dropped

    def test_probabilities_and_names(self):
        r = copy.deepcopy(GOOD)
        r["scenarios"] = [scenario("bull", 0.5), scenario("bull", 0.3)]
        gaps = review_check.offences(r, KNOWN)
        self.assertTrue(any("exactly one bear" in g for g in gaps))
        self.assertTrue(any("sum to 0.80" in g for g in gaps))

    def test_date_forms(self):
        for ok in ("2026-11-02", "2026-11", "Q1 2027", "H2 2026", "November 2026", "2 Nov 2026", "Nov 2, 2026", "within 30 days of 2026-10-22"):
            self.assertTrue(review_check.dated(ok), ok)
        for bad in ("soon", "this cycle", "next quarter", "within 30 days"):
            self.assertFalse(review_check.dated(bad), bad)

    def test_note_records_gaps_without_touching_the_call(self):
        r = copy.deepcopy(GOOD)
        review_check.note(r, ["bull: needs a dated catalyst"])
        self.assertEqual(r["direction"], "neutral")
        self.assertFalse(r["review_check"]["ok"])
        self.assertIn("Final review check: bull: needs a dated catalyst", r["unknowns"])


def daily(n: int, f) -> dict[date, float]:
    d0 = date(2024, 1, 1)
    return {d0 + timedelta(days=i): f(i) for i in range(n)}


class AnalogueTests(unittest.TestCase):
    def test_a_repeating_cycle_gives_its_own_base_rate(self):
        from worker.history import series as ser
        # a 60 day cycle against a flat benchmark: the setup at each trough recurs every cycle
        price = daily(400, lambda i: 10 * (1 + 0.4 * math.sin(2 * math.pi * i / 60)))
        vol = daily(400, lambda i: 1e6)
        bench = daily(400, lambda i: 100.0)
        own = ser.Daily(price=price, volume=vol, source="theme")
        today = max(price) + timedelta(days=1)
        end = max(price)
        target = analogues.setup_on(price, vol, bench, end)
        res = analogues.scan(target, {"__own__": own}, "__own__", bench, {}, today)
        res.bench = "BTC"
        self.assertGreaterEqual(res.own, analogues.MIN_N)
        self.assertEqual(res.peers, 0)
        sp = res.forward[30]
        self.assertGreaterEqual(sp["n"], analogues.MIN_N)
        text = analogues.render(res)
        self.assertIn("ANALOGUES", text)
        self.assertIn(f"n={sp['n']}", text)
        self.assertIn("one market regime", text)
        rates = analogues.scenario_rates(res, 30)
        self.assertAlmostEqual(rates["bull"] + rates["base"] + rates["bear"], 1, places=2)

    def test_too_little_history_says_so(self):
        res = analogues.Result(analogues.Setup(None, None, None, None), "BTC")
        self.assertIn("no usable base rate", analogues.render(res))
        self.assertIsNone(analogues.scenario_rates(res))

    def test_forward_excess_is_against_the_benchmark(self):
        price = daily(40, lambda i: 10 + i)
        bench = daily(40, lambda i: 100 + i)
        d = date(2024, 1, 1)
        fx = analogues.forward_excess(price, bench, d, 30)
        self.assertAlmostEqual(fx, (40 / 10 - 130 / 100) * 100)
        self.assertIsNone(calc.at(price, d + timedelta(days=90), 2))


if __name__ == "__main__":
    unittest.main()
