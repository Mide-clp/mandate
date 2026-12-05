"""The thesis compile prompt offers only metrics with a live reading.

ONDS, 13 Oct 2026: a stock's thesis build failed twice at the freeze because
the prompt's "closed list" of metrics still carried the yfinance
fundamentals (fund.gross_margin, fund.revenue_growth_yoy,
positioning.short_pct_float) that the fact pack marks UNAVAILABLE TODAY
while MANDATE_RESEARCH_FACTS_YFINANCE is off, and the predicate example itself used
fund.gross_margin. The model picked them on both attempts and nothing was
written. The registry now leaves unreadable metrics out of the usable list
and names them apart, and the example switches to a price metric. No model
is called; the ticker is fictional."""
from __future__ import annotations

import unittest


def _pack(unavailable: set[str]) -> dict:
    from worker.facts import pack as facts
    metrics = {}
    for name in facts.metrics_for_asset("stock"):
        if name in unavailable:
            metrics[name] = {"ok": False, "error": "yfinance fundamentals are behind MANDATE_RESEARCH_FACTS_YFINANCE (off)"}
        else:
            metrics[name] = {"ok": True, "value": 1.0, "unit": "percent"}
    return {"ticker": "FICTX", "asset_type": "stock", "metrics": metrics, "market": {}, "position": {}}


def _registry_block(prompt: str) -> str:
    start = prompt.index("=== METRICS YOU MAY USE")
    return prompt[start:prompt.index("=== WHAT TO RETURN")]


class CompilePromptMetrics(unittest.TestCase):
    YF = {"fund.gross_margin", "fund.revenue_growth_yoy", "positioning.short_pct_float", "val.forward_pe"}

    def test_unreadable_metrics_are_not_offered(self):
        from worker.thesis import engine
        prompt = engine.build_compile_prompt(_pack(self.YF), {"brief": "A fictional brief.", "research_mode": "fixture"}, {}, 12)
        block = _registry_block(prompt)
        for name in self.YF:
            self.assertNotIn(f"  {name} [", block, f"{name} is offered although it cannot be read today")
        self.assertIn("  price.pct_from_52w_low [", block)
        self.assertIn("Unavailable today, so a predicate on any of these is rejected: ", block)
        self.assertIn("fund.gross_margin", block.split("Unavailable today")[1])
        # the example models a metric that has a reading
        self.assertNotIn('"metric": "fund.gross_margin"', prompt)
        self.assertIn('"metric": "price.pct_from_52w_low"', prompt)

    def test_every_legal_metric_when_all_read(self):
        from worker.facts import pack as facts
        from worker.thesis import engine
        prompt = engine.build_compile_prompt(_pack(set()), {"brief": "A fictional brief.", "research_mode": "fixture"}, {}, 12)
        block = _registry_block(prompt)
        for name in facts.metrics_for_asset("stock"):
            self.assertIn(f"  {name} [", block)
        self.assertNotIn("Unavailable today", block)
        self.assertIn('"metric": "fund.gross_margin"', prompt)

    def test_registry_counts_the_usable(self):
        from worker.facts import pack as facts
        legal = facts.metrics_for_asset("stock")
        text = facts.registry_for_prompt("stock", unavailable={"fund.gross_margin"})
        self.assertIn(f"{len(legal) - 1} metrics are usable here.", text)
        self.assertNotIn("  fund.gross_margin [", text)

    def test_freeze_still_rejects_an_unreadable_metric(self):
        """The freeze stays the backstop: a predicate on an unreadable metric is an offence."""
        from worker.thesis import engine
        pack = _pack(self.YF)
        pred = {"id": "margin", "kind": "hard", "claim": "Margin holds", "metric": "fund.gross_margin", "params": {}, "op": "lt",
                "threshold": 30, "persistence": {"consecutive_checks": 3}, "severity": "fatal", "breach_means": "It fails."}
        obj = {"headline": "A fictional claim.", "body": "word " * 320, "stance": "hold", "confidence": "low", "conviction": 3,
               "entry_context": "Not held yet.", "predicates": [pred]}
        out = engine.validate_thesis(obj, pack, ctx={}, evaluate=False)
        self.assertFalse(out["ok"])
        self.assertTrue(any("UNAVAILABLE TODAY" in o for o in out["offences"]))



class PriorThesisDigest(unittest.TestCase):
    """The compile prompt sees how earlier versions broke, never their
    claims or prose (audit, 22 Oct 2026: the prior thesis was loaded and then
    hidden, so a rebuild lost the lesson)."""

    PRIOR = {"present": True, "thesis": {"headline": "A FICTIONAL OLD HEADLINE", "body": "FICTIONAL OLD BODY", "stance": "accumulate"},
             "versions": [
                 {"version": 2, "status": "broken", "created_at": "2026-09-01T00:00:00Z", "superseded_at": None, "trips": 5,
                  "breaks": [{"predicate_id": "fees_floor", "claim": "30 day fees stay above the floor", "severity": "fatal",
                              "at": "2026-09-20T21:30:00Z", "trips": 3, "how_met": "chain.fees_30d read 1.2M, under the 2M bar, on 3 checks."}]},
                 {"version": 1, "status": "superseded", "created_at": "2026-08-01T00:00:00Z", "superseded_at": "2026-09-01T00:00:00Z",
                  "supersede_reason": "rebuilt after research", "trips": 0, "breaks": []}],
             "followed": [{"version": 2, "predicate_id": "fees_floor", "line": "price -12.0% over 7 days, +4.0% over 30 days (2 of 2 days priced)"}]}

    def test_the_digest_names_each_break_and_withholds_the_old_claims(self):
        from worker.thesis import engine
        text = engine.render_prior_thesis({"prior_thesis": self.PRIOR})
        self.assertIn("v2 (broken, from 2026-09-01; 5 trip(s) in all):", text)
        self.assertIn("broke 2026-09-20: 30 day fees stay above the floor [fatal, 3 trip(s)]", text)
        self.assertIn("Monitor: chain.fees_30d read 1.2M", text)
        self.assertIn("After it: price -12.0% over 7 days", text)
        self.assertIn("v1 (superseded, from 2026-08-01, closed 2026-09-01: rebuilt after research; 0 trip(s) in all): no condition breached.", text)
        for hidden in ("A FICTIONAL OLD HEADLINE", "FICTIONAL OLD BODY", "accumulate"):
            self.assertNotIn(hidden, text)
        self.assertLessEqual(len(text), engine.PRIOR_DIGEST_MAX)

    def test_the_compile_prompt_carries_it_and_says_so_in_rule_0(self):
        from worker.thesis import engine
        pack = {**_pack(set()), "prior_thesis": self.PRIOR}
        prompt = engine.build_compile_prompt(pack, {"brief": "A fictional brief.", "research_mode": "fixture"}, {}, 12)
        self.assertIn("HOW EARLIER VERSIONS BROKE", prompt)
        self.assertIn("You have been shown only how earlier\n   versions broke.", prompt)
        self.assertNotIn("A FICTIONAL OLD HEADLINE", prompt)

    def test_no_earlier_version(self):
        from worker.thesis import engine
        self.assertEqual(engine.render_prior_thesis({"prior_thesis": {"present": False}}),
                         "HOW EARLIER VERSIONS BROKE: there is no earlier version of this thesis.")


if __name__ == "__main__":
    unittest.main()
