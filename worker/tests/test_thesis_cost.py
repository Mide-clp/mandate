"""The note writer's spend rules: a reserve before each call, a refusing
model left alone, and no thesis paid for when its research got no answer."""
from types import SimpleNamespace

import pytest

from longtail_worker.oneshot import OneShotError
from mandate_worker.thesis import llm


class Core:
    def __init__(self):
        self.costs = []

    def post_cost(self, **kw):
        self.costs.append(kw)


POLICY = {"analyst": [{"provider": "google", "model": "gemini-3.8-flash", "tier": "cheap"},
                      {"provider": "google", "model": "gemini-3.1-flash-lite", "tier": "cheap"}]}
SETTINGS = SimpleNamespace(has_key=lambda p: True, any_key=lambda: True)


def caller(fn, left):
    llm._refused.clear()
    return llm.Caller(Core(), file_policy={**POLICY, "note_doubter": POLICY["analyst"]}, budget_left=left,
                      settings=SETTINGS, complete_fn=fn)


def test_a_call_whose_dearest_outcome_does_not_fit_is_not_made():
    made = []
    c = caller(lambda *a, **k: made.append(1) or ({}, []), left=0.005)
    with pytest.raises(llm.LimitSpent):
        c.json("compile", "s", "u" * 30000, max_tokens=4000)
    assert made == []


def test_a_model_that_refused_is_not_asked_again_and_charges_nothing():
    asked = []

    def fn(choice, system, user, **k):
        asked.append(choice.model)
        if choice.model == "gemini-3.8-flash":
            exc = OneShotError("google 503: high demand")
            exc.rows = [SimpleNamespace(cost_usd=0.12, estimated_usd=0.12, uncached_input=0, cache_write_5m=0,
                                        cache_write_1h=0, cache_read=0, output=0, model=choice.model)]
            raise exc
        return {"ok": True}, []

    c = caller(fn, left=1.0)
    assert c.json("research", "s", "u", max_tokens=100) == {"ok": True}
    assert c.json("compile", "s", "u", max_tokens=100) == {"ok": True}
    assert asked == ["gemini-3.8-flash", "gemini-3.1-flash-lite", "gemini-3.1-flash-lite"]
    assert c.cost_usd == 0.0 and all(r["usd"] == 0.0 for r in c.core.costs)


def test_research_that_got_no_answer_stops_the_job_before_compile():
    from mandate_worker.facts import llm as bound
    from mandate_worker.thesis import engine

    def fn(choice, *a, **k):
        raise OneShotError("google 503: high demand")

    c = caller(fn, left=1.0)
    tok = bound.bind(c)
    try:
        with pytest.raises(OneShotError):
            engine.run_research({"ticker": "JUP", "asset_type": "crypto"}, {"articles": [], "article_count": 0},
                                use_grounding=False)
    finally:
        bound.unbind(tok)
