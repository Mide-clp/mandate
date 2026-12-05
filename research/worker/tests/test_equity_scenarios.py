"""A stock's scenarios carry their move against SPY (ONDS, 13 Oct 2026: the
note's bear, base and bull rows each read "n/a" for Move, because the equity
Synthesis was never asked for one). synthesis_equity v2 asks for the move
against the benchmark over the report's horizon and the value each scenario
assumes; both stay optional, so the notes written before still validate.
A coin's Report is unchanged. Fictional figures only; no model is called."""
from __future__ import annotations

import json
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


def _equity_report(scenarios):
    return {
        "subject": "Fictco", "summary": "A fictional summary.", "thesis": "Growth was bought.", "counter_thesis": "Orders may convert.",
        "valuation": {"value_measured_in": "revenue", "fair_value_basis": "peer median 8x P/S", "market_implied": "21.8x sales",
                      "gap": "price above value", "mechanism": "information", "margin_of_safety": "cash"},
        "direction": "overvalued", "horizon_days": 180, "confidence": 0.5, "scenarios": scenarios, "claims": [],
    }


class EquityScenarioMoves(unittest.TestCase):
    def test_a_stock_scenario_carries_its_move_and_value(self):
        from worker.schema import EquityReport
        r = EquityReport.model_validate(_equity_report([
            {"name": "bear", "probability": 0.4, "assumption": "no organic growth", "implied_change_pct": -45,
             "implied_value": "about 3 to 4 a share: 8x peer P/S on 174M TTM revenue plus 1.38B cash over 571M shares"},
            {"name": "base", "probability": 0.4, "assumption": "slow compression", "implied_change_pct": -20, "implied_value": "about 5 a share"},
            {"name": "bull", "probability": 0.2, "assumption": "orders convert", "implied_change_pct": 15, "implied_value": "about 8 a share"},
        ]))
        self.assertEqual(r.benchmark, "SPY")
        self.assertEqual([s.implied_change_pct for s in r.scenarios], [-45, -20, 15])
        self.assertTrue(r.scenarios[0].implied_value.startswith("about 3 to 4 a share"))

    def test_a_note_written_before_still_validates(self):
        """The ONDS note of 13 Oct: moves null, no implied value."""
        from worker.schema import EquityReport
        r = EquityReport.model_validate(_equity_report([
            {"name": "bear", "probability": 0.4, "assumption": "no organic growth", "implied_change_pct": None},
            {"name": "base", "probability": 0.4, "assumption": "slow compression"},
        ]))
        self.assertIsNone(r.scenarios[0].implied_change_pct)
        self.assertEqual(r.scenarios[1].implied_value, "")

    def test_the_schema_the_model_is_given_asks_for_both(self):
        from worker.schema import EquityReport, Report
        sc = EquityReport.model_json_schema()["$defs"]["EquityScenario"]["properties"]
        self.assertIn("implied_value", sc)
        self.assertIn("against the benchmark (SPY or the named sector ETF) over the report's horizon_days", sc["implied_change_pct"]["description"])
        # a coin's report is untouched
        self.assertNotIn("EquityScenario", json.dumps(Report.model_json_schema()))
        self.assertNotIn("implied_value", Report.model_json_schema()["$defs"]["Scenario"]["properties"])

    def test_the_prompt_and_the_version_moved_together(self):
        from worker.agents import check_versions, load_registry
        spec = load_registry(overrides=False)["synthesis_equity"]
        self.assertEqual(spec.version, 5)
        self.assertIn("synthesis-equity-v5", spec.system_prompt)
        self.assertIn("`implied_change_pct` (the rough move against the benchmark over its own horizon)", spec.system_prompt)
        self.assertIn("`implied_value`", spec.system_prompt)
        lock = json.loads((ROOT / "agents" / "versions.lock.json").read_text())["agents"]
        self.assertEqual(lock["synthesis_equity"]["version"], 5)
        self.assertEqual(lock["synthesis"]["version"], load_registry(overrides=False)["synthesis"].version)
        self.assertEqual(check_versions(load_registry(overrides=False)), [])


if __name__ == "__main__":
    unittest.main()
