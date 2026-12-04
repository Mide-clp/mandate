"""The coin note writer (M3/M4) against a fake core: the analyst, the
doubter, the core's refusal sent back once, and costs on the notes' own
route. No network, no real key."""
from __future__ import annotations

import asyncio
from dataclasses import dataclass, field
from typing import Any

from fakes import FakeCore, rows_for
from harness_platform.loops import LoopResult

from mandate_worker.roles import NoteWriter, check_note


@dataclass
class Script:
    outputs: list[Any]
    calls: list[Any] = field(default_factory=list)

    async def __call__(self, call) -> LoopResult:
        self.calls.append(call)
        out = self.outputs.pop(0)
        return LoopResult(out, 1, None if out is not None else "no reply", rows_for(call.model))


MEASURES = [{"id": "holders_change_7d", "label": "change in holders over 7 days", "unit": "percent"},
            {"id": "top10_share", "label": "share held by the 10 largest holders", "unit": "share"},
            {"id": "pool_money", "label": "money in the token's trading pools", "unit": "usd"},
            {"id": "mint_authority", "label": "whether new tokens can still be made", "unit": "word"},
            {"id": "volume_vs_30d_average", "label": "24-hour trading against its 30-day average", "unit": "ratio"}]


def claim() -> dict[str, Any]:
    return {"note": {"id": 7, "token": {"mint": "Tok1111111111111111111111111111111111111111", "symbol": "AAA"}, "attempt": 1},
            "measures": MEASURES,
            "facts": [{"id": 31, "measure": "holders_change_7d", "label": "AAA change in holders", "display": "6.2%", "unit": "percent"},
                      {"id": 32, "measure": "top10_share", "label": "AAA top 10", "display": "41.8%", "unit": "share"},
                      {"id": 33, "measure": "pool_money", "label": "AAA pools", "display": "$24,600,000", "unit": "usd"},
                      {"id": 34, "measure": "mint_authority", "label": "AAA mint", "display": "none", "unit": "word"}],
            "unread": [{"measure": "volume_vs_30d_average", "why": "no pool"}],
            "min_conditions": 3, "max_conditions": 5, "budget_left_usd": 1.0}


def draft(**over) -> dict[str, Any]:
    d = {"case_for": "Holders grew {fact:31} and pools hold {fact:33}.",
         "conditions": [{"measure": "holders_change_7d", "op": "gte", "limit": 0, "why": "Growth is the case, now {fact:31}."},
                        {"measure": "top10_share", "op": "lte", "limit": 0.45, "why": "Now {fact:32}."},
                        {"measure": "mint_authority", "op": "eq", "limit_text": "none", "why": "No one can make more."}],
         "call": {"benchmark": "SOL", "said": "ahead", "confidence": 58}}
    d.update(over)
    return d


AGAINST = {"case_against": "The 10 largest holders keep {fact:32}, so a few wallets decide."}


def run(core: FakeCore, settings, runner) -> str:
    api = core.api(settings)
    w = NoteWriter(api, runner=runner, settings=settings)

    async def go():
        try:
            return await w.run(claim())
        finally:
            await api.aclose()
    return asyncio.run(go())


def test_note_is_written_and_posted(keyed):
    core, runner = FakeCore(runs=False), Script([draft(), AGAINST])
    assert run(core, keyed, runner) == "ready"
    nid, body = core.note_answers[0]
    assert nid == 7 and body["attempt"] == 1 and body["case_against"] == AGAINST["case_against"]
    assert [c["measure"] for c in body["conditions"]] == ["holders_change_7d", "top10_share", "mint_authority"]
    assert body["conditions"][1]["fact_ids"] == [32] and body["call"]["said"] == "ahead"
    assert core.note_costs and all(c["note_id"] == 7 for c in core.note_costs) and not core.costs
    assert [c.role for c in runner.calls] == ["analyst", "note_doubter"]
    assert "{fact:33}" in runner.calls[0].task and "volume_vs_30d_average (no pool)" in runner.calls[0].task
    assert "team_id" not in body


def test_core_refusal_is_sent_back_once(keyed):
    refused = {"ok": False, "retry": True, "status": "writing", "problems": ["1 number in the note has no source: $3.10."]}
    core = FakeCore(runs=False, note_verdicts=[refused])
    runner = Script([draft(), AGAINST, draft(), AGAINST])
    assert run(core, keyed, runner) == "ready"
    assert [b["attempt"] for _, b in core.note_answers] == [1, 2]
    assert "YOUR LAST NOTE WAS REFUSED" in runner.calls[2].task and "$3.10" in runner.calls[2].task


def test_check_note_keeps_to_the_list():
    known = {31, 32, 33, 34}
    measures = {m["id"]: m for m in MEASURES}
    bad = draft(conditions=[{"measure": "etf_flows", "op": "gt", "limit": 1, "why": "x"},
                            {"measure": "volume_vs_30d_average", "op": "gt", "limit": 1, "why": "x"},
                            {"measure": "top10_share", "op": "lte", "limit": 45, "why": "{fact:99}"}])
    _, problems = check_note(bad, measures, {"volume_vs_30d_average"}, known)
    text = " | ".join(problems)
    assert "etf_flows" in text and "could not be read" in text and "fraction" in text and "99" in text
    _, problems = check_note(draft(conditions=draft()["conditions"][:2]), measures, set(), known)
    assert any("3 to 5" in p for p in problems)


def test_no_usable_note_fails_it(keyed):
    core, runner = FakeCore(runs=False), Script([None])
    assert run(core, keyed, runner) == "failed"
    assert "error" in core.note_answers[0][1]


def test_sol_itself_is_called_against_btc(keyed):
    c = claim()
    c["benchmark"] = "BTC"
    c["note"]["token"] = {"mint": "So11111111111111111111111111111111111111112", "symbol": "SOL"}
    core, runner = FakeCore(runs=False), Script([draft(), AGAINST])
    api = core.api(keyed)
    w = NoteWriter(api, runner=runner, settings=keyed)

    async def go():
        try:
            return await w.run(c)
        finally:
            await api.aclose()
    assert asyncio.run(go()) == "ready"
    assert core.note_answers[0][1]["call"]["benchmark"] == "BTC"
    assert "THE CALL is against BTC" in runner.calls[0].task


def test_the_call_is_7_days_against_sol_only():
    known = {31, 32, 33, 34}
    measures = {m["id"]: m for m in MEASURES}
    for call in ({"benchmark": "SOL", "said": "within", "confidence": 50}, {"said": "behind", "confidence": 40}):
        d, problems = check_note(draft(call=call), measures, set(), known)
        assert not problems and d["call"]["benchmark"] == "SOL"
    for call in ({"benchmark": "ETH", "said": "ahead", "confidence": 50}, {"benchmark": "SOL", "said": "beats", "confidence": 50},
                 {"benchmark": "SOL", "said": "moves_with", "confidence": 50}):
        d, problems = check_note(draft(call=call), measures, set(), known)
        assert d is None and any(p.startswith("call.") for p in problems)
