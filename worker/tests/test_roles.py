"""Reviewer, drafter and case replier against a fake core:
a scripted runner for the rules, and longtail_worker's real native loop over
a fake Gemini endpoint for the wiring. No network, no real key."""
from __future__ import annotations

import asyncio
from dataclasses import dataclass, field
from typing import Any

from fakes import (MINT, MINT_B, TEAM, FakeCore, FakeGemini, answer, digest, fact_ids_in, last_tool_text, rows_for,
                   step, tool_call)
from longtail_worker.loops import LoopResult

from mandate_worker.roles import CaseReplier, Drafter, Reviewer, case_task


@dataclass
class Script:
    """Returns each scripted output in turn; a callable entry gets the call."""
    outputs: list[Any]
    calls: list[Any] = field(default_factory=list)

    async def __call__(self, call) -> LoopResult:
        self.calls.append(call)
        out = self.outputs.pop(0)
        if callable(out):
            out = await out(call)
        return LoopResult(out, 1, None if out is not None else "no reply", rows_for(call.model))


def run(role_cls, core: FakeCore, settings, claimed, runner):
    api = core.api(settings)
    worker = role_cls(api, runner=runner, settings=settings)

    async def go():
        try:
            return await worker.run(claimed)
        finally:
            await api.aclose()
    return asyncio.run(go())


def items(**over) -> dict[str, Any]:
    base = {"items": [{"mint": MINT, "instruction": "watch", "note": "The share is {fact:2005}.", "fact_ids": []},
                      {"mint": MINT_B, "instruction": "nothing", "note": "Stable at {fact:2008}.", "fact_ids": []}]}
    base.update(over)
    return base


def review_claim(step_: str = "normal", allowed=None) -> dict[str, Any]:
    d = digest()
    if allowed is not None:
        d["allowed"] = allowed
    return {"team_id": TEAM, "review": {"id": 41, "trigger": "scheduled", "wake": None, "step": step_, "model_policy": None},
            "digest": d}


# --- Reviewer -----------------------------------------------------------------

def test_review_answer_posts_one_item_per_holding_with_its_facts(keyed):
    core, runner = FakeCore(runs=False), Script([items()])
    status = run(Reviewer, core, keyed, review_claim(), runner)
    assert status == "done"
    body = core.review_answers[41]
    assert [i["mint"] for i in body["items"]] == [MINT, MINT_B]
    assert body["items"][0]["fact_ids"] == [2005] and body["items"][1]["fact_ids"] == [2008]
    assert body["model"] == "gemini-3.8-flash" and body["cost_usd"] > 0 and "error" not in body
    assert body["team_id"] == TEAM and all(b.get("team_id") == TEAM for _, b in core.writes)
    assert core.costs and all(c["review_id"] == 41 and c["role"] == "reviewer" for c in core.costs)
    assert set(core.control_queries) == {str(TEAM)}
    # the task names every figure as a fact id
    assert "{fact:2005}" in runner.calls[0].task and "52.0%" in runner.calls[0].task


def signers_claim() -> dict[str, Any]:
    c = review_claim()
    c["digest"]["team"] = {"from": "1 of 2", "below_standard": True, "members": ["Abcd…Wxyz", "Efgh…Stuv"],
                           "threshold": {"id": 3001, "name": "threshold", "label": "Signers who must approve", "value": 1,
                                         "unit": "count", "display": "1"},
                           "signers": {"id": 3002, "name": "signers", "label": "Members who can approve", "value": 2,
                                       "unit": "count", "display": "2"}}
    return c


def test_review_answers_on_the_signers_when_one_signer_can_move_money(keyed):
    no_signers = items()
    plain = items(signers={"decision": "decline", "why": "Only {fact:2005} is held, so one more approval adds little."})
    core, runner = FakeCore(runs=False), Script([no_signers, plain])
    assert run(Reviewer, core, keyed, signers_claim(), runner) == "done"
    assert "THE TEAM:" in runner.calls[0].task and "Give `signers`" in runner.calls[0].task
    assert "has none" in runner.calls[1].task
    body = core.review_answers[41]
    assert body["signers"] == {"decision": "decline", "why": plain["signers"]["why"], "fact_ids": [2005]}


def test_review_trading_words_are_sent_back_once_then_kept(keyed):
    jargon = items(signers={"decision": "decline", "why": "The treasury declines to execute a rebalancing trade."})
    core, runner = FakeCore(runs=False), Script([jargon, jargon])
    assert run(Reviewer, core, keyed, signers_claim(), runner) == "done"
    assert "plain words" in runner.calls[1].task and "execute" in runner.calls[1].task
    assert core.review_answers[41]["signers"]["decision"] == "decline"


def test_review_without_a_team_question_posts_no_signers(keyed):
    core, runner = FakeCore(runs=False), Script([items(signers={"decision": "propose", "why": "x"})])
    assert run(Reviewer, core, keyed, review_claim(), runner) == "done"
    assert "signers" not in core.review_answers[41]


def test_review_outside_the_closed_set_or_holdings_is_asked_again(keyed):
    bad = {"items": [{"mint": MINT, "instruction": "sell everything", "note": "x"},
                     {"mint": "TokUnknown000000000000000000000000000000000", "instruction": "watch", "note": "x"}]}
    core, runner = FakeCore(runs=False), Script([bad, items()])
    assert run(Reviewer, core, keyed, review_claim(), runner) == "done"
    assert len(runner.calls) == 2 and "YOUR LAST REPLY WAS REFUSED" in runner.calls[1].task
    assert len(core.review_answers[41]["items"]) == 2


def test_review_unknown_mint_missing_holding_and_unknown_fact_fail_after_retry(keyed):
    bad = {"items": [{"mint": MINT, "instruction": "watch", "note": "The share is {fact:999}."},
                     {"mint": MINT, "instruction": "watch", "note": "Again."},
                     {"mint": "TokUnknown000000000000000000000000000000000", "instruction": "watch", "note": "x"}]}
    core, runner = FakeCore(runs=False), Script([bad, bad])
    assert run(Reviewer, core, keyed, review_claim(), runner) == "failed"
    err = core.review_answers[41]["error"]
    assert "999" in err and "not a holding" in err and "more than one item" in err and MINT_B in err


def test_look_closer_tools_carry_the_review_id_only_at_normal_step(keyed):
    async def looks(call):
        text = await step(call, "token_info", {"mint": MINT})
        fid = fact_ids_in(text)[0]
        return items(items=[{"mint": MINT, "instruction": "look_closer", "note": f"Closer: {{fact:{fid}}}."},
                            {"mint": MINT_B, "instruction": "nothing", "note": "Stable at {fact:2008}."}])
    core, runner = FakeCore(runs=False), Script([looks])
    assert run(Reviewer, core, keyed, review_claim("normal"), runner) == "done"
    assert "token_info" in runner.calls[0].tools
    assert core.tool_hits and core.tool_hits[0][1]["review_id"] == 41 and core.tool_hits[0][1]["team_id"] == TEAM
    assert core.calls_begun[0]["review_id"] == 41
    assert core.review_answers[41]["items"][0]["fact_ids"] == [1001]

    # a spending step other than normal: no tools, and look_closer is not allowed
    core, runner = FakeCore(runs=False), Script([items()])
    assert run(Reviewer, core, keyed, review_claim("reduced"), runner) == "done"
    assert runner.calls[0].tools == () and "look_closer" not in runner.calls[0].task.split("Allowed instructions now:")[1]


def test_review_cannot_look_at_a_mint_outside_the_vault(keyed):
    async def strays(call):
        text = await step(call, "token_info", {"mint": "TokOther00000000000000000000000000000000000"})
        assert "own holdings" in text
        return items()
    core = FakeCore(runs=False)
    assert run(Reviewer, core, keyed, review_claim(), Script([strays])) == "done"
    assert core.tool_hits == []


def test_review_when_killed_or_step_off_posts_an_error_without_a_call(keyed):
    core, runner = FakeCore(runs=False, controls={"killed": True, "budget_left_usd": 5.0}), Script([])
    assert run(Reviewer, core, keyed, review_claim(), runner) == "stopped"
    assert runner.calls == [] and "Stop everything" in core.review_answers[41]["error"]
    core = FakeCore(runs=False)
    assert run(Reviewer, core, keyed, review_claim("off"), Script([])) == "stopped"
    assert core.review_answers[41]["items"] == []


# --- Drafter ------------------------------------------------------------------

METRICS = [{"metric": "largest_position_share", "label": "Largest position share", "unit": "fraction", "ops": ["lte", "lt"]},
           {"metric": "stable_share", "label": "Stablecoin share", "unit": "fraction", "ops": ["gte", "gt"]},
           {"metric": "price_change_30d", "label": "30 day price change", "unit": "fraction", "ops": ["gte"]}]


def clause(metric="largest_position_share", op="lte", threshold=0.5, unit="fraction", rationale="Now {fact:2005}."):
    return {"input": {"metric": metric, "op": op, "threshold": threshold, "unit": unit}, "rationale": rationale}


def draft_claim():
    return {"team_id": TEAM, "draft": {"id": 61}, "digest": digest(), "metrics": METRICS}


def test_draft_posts_three_clauses_with_facts_and_the_metric_unit(keyed):
    good = {"clauses": [clause(unit="percent"), clause("stable_share", "gte", 0.3, rationale="Stable {fact:2009}."),
                        clause("price_change_30d", "gte", -0.4, rationale="Moved {fact:2006}.")]}
    core, runner = FakeCore(runs=False), Script([good])
    assert run(Drafter, core, keyed, draft_claim(), runner) == "ready"
    body = core.draft_answers[61]
    assert len(body["clauses"]) == 3 and body["team_id"] == TEAM and "error" not in body
    assert body["clauses"][0]["input"]["unit"] == "fraction"            # forced to the metric's unit
    assert body["clauses"][0]["fact_ids"] == [2005]
    assert body["model"] == "gemini-3.5-flash"
    assert all(c["draft_id"] == 61 for c in core.costs)
    assert runner.calls[0].tools == ()


def test_draft_count_metric_operator_and_facts_are_checked(keyed):
    bad = {"clauses": [clause("made_up_metric"), clause(op="gte"), clause(rationale="No citation.")]}
    two = {"clauses": [clause(), clause(rationale="Now {fact:777}.")]}
    core, runner = FakeCore(runs=False), Script([bad, two])
    assert run(Drafter, core, keyed, draft_claim(), runner) == "failed"
    first = runner.calls[1].task.split("YOUR LAST REPLY WAS REFUSED")[1]
    assert "made_up_metric" in first and "gte is not an operator" in first and "cites no fact" in first
    err = core.draft_answers[61]["error"]
    assert "3 to 10 clauses, not 2" in err and "777" in err


def test_draft_with_eleven_clauses_is_refused(keyed):
    many = {"clauses": [clause() for _ in range(11)]}
    core = FakeCore(runs=False)
    assert run(Drafter, core, keyed, draft_claim(), Script([many, many])) == "failed"
    assert "not 11" in core.draft_answers[61]["error"]


# --- Case replier -------------------------------------------------------------

def case_claim():
    return {"team_id": TEAM, "run_id": 81,
            "case": {"id": 9, "title": "A token ran up", "line": {"sentence": "The largest position stays under half."},
                     "facts": [{"id": 3101, "label": "share then", "display": "61%", "as_of": "2026-06-01T00:00:00Z"}],
                     "plans": [{"id": 5, "label": "Sell a fifth", "kind": "sell", "restores_line": True,
                                "outcome": "price fell 40% after", "realised_usd": 1234}]}}


def test_case_reply_names_a_given_plan(keyed):
    core, runner = FakeCore(runs=False), Script([{"action": "propose", "plan_id": 5, "reason": "Share was {fact:3101}."}])
    assert run(CaseReplier, core, keyed, case_claim(), runner) == "done"
    body = core.case_replies[9]
    assert body == {"run_id": 81, "action": "propose", "plan_id": 5, "reason": "Share was {fact:3101}.",
                    "model": "gemini-3.5-flash", "cost_usd": body["cost_usd"], "team_id": TEAM}
    assert all(c["case_run_id"] == 81 and c["case_id"] == 9 for c in core.costs)


def test_case_outcome_never_reaches_the_prompt():
    task = case_task(case_claim()["case"])
    assert "Sell a fifth" in task and "3101" in task and "61%" in task
    assert "price fell" not in task and "1234" not in task and "outcome" not in task


def test_case_unknown_plan_is_asked_again_then_sent_as_escalate_with_error(keyed):
    bad = {"action": "propose", "plan_id": 99, "reason": "x"}
    core, runner = FakeCore(runs=False), Script([bad, bad])
    assert run(CaseReplier, core, keyed, case_claim(), runner) == "failed"
    assert "plan 99 is not one of the given plans" in runner.calls[1].task
    body = core.case_replies[9]
    assert body["action"] == "escalate" and body["plan_id"] is None and "plan 99" in body["error"]


def test_case_when_killed_posts_nothing(keyed):
    core = FakeCore(runs=False, controls={"killed": True})
    assert run(CaseReplier, core, keyed, case_claim(), Script([])) == "stopped"
    assert core.case_replies == {}


# --- the real native loop over a fake Gemini ------------------------------------

def test_reviewer_on_the_native_loop_with_fake_gemini(settings, tmp_path, monkeypatch):
    key = tmp_path / "gemini_api_key"
    key.write_text("  placeholder-gemini-file-key \n")
    monkeypatch.setenv("MANDATE_GEMINI_API_KEY_FILE", str(key))

    def final(body):
        fid = fact_ids_in(last_tool_text(body))[0]
        return answer({"items": [{"mint": MINT, "instruction": "look_closer", "note": f"Closer: {{fact:{fid}}}."},
                                 {"mint": MINT_B, "instruction": "nothing", "note": "Stable at {fact:2008}."}]})
    gemini = FakeGemini([lambda body: tool_call("token_info", {"mint": MINT}), final])
    gemini.install(monkeypatch)
    core = FakeCore(runs=False)
    api = core.api(settings)
    worker = Reviewer(api, settings=settings)       # the default runner: longtail_worker's native loop

    async def go():
        try:
            return await worker.run(review_claim())
        finally:
            await api.aclose()
    status = asyncio.run(go())
    assert status == "done", core.review_answers
    # the key came from the file, trimmed, as a Bearer token; the model is the reviewer's
    assert {h["authorization"] for h in gemini.headers} == {"Bearer placeholder-gemini-file-key"}
    assert gemini.requests[0]["model"] == "gemini-3.8-flash"
    offered = {t["function"]["name"] for t in gemini.requests[0]["tools"]}
    assert "token_info" in offered and "candidate_plans" not in offered
    # the tool ran through the core with the review id, as a recorded step
    assert core.tool_hits[0][0] == "token_info" and core.tool_hits[0][1]["review_id"] == 41
    assert core.calls_ended and all(e["ok"] for e in core.calls_ended.values())
    body = core.review_answers[41]
    assert body["items"][0]["fact_ids"] == [1001] and body["model"] == "gemini-3.8-flash"
    # each response priced from the dated table and posted as a cost row
    assert len(core.costs) == 2 and all(c["tokens_in"] == 800 and c["tokens_out"] == 120 for c in core.costs)
    assert abs(core.costs[0]["usd"] - (800 * 0.75 + 120 * 3.75) / 1e6) < 1e-9
    assert body["cost_usd"] > 0


def test_session_stopped_early_fails_cleanly_through_the_platform(settings, tmp_path):
    """A RoleReport or ChallengerReport session that stops before its answer
    goes through the platform's partial_report, which reads fixed report names
    off the schema module. They must resolve; Mandate's roles get no partial form."""
    from longtail_worker import host as platform_host
    from longtail_worker.loops.finalize import partial_report
    from mandate_worker.host import make_host

    prev = platform_host.install(make_host(settings=settings))
    try:
        assert partial_report("RoleReport", "market", tmp_path, "budget") is None
        assert partial_report("ChallengerReport", "challenger", tmp_path, "budget") is None
    finally:
        platform_host.install(prev)
