"""The investigation team against a fake core and a fake model runner."""
from __future__ import annotations

import asyncio

from fakes import MINT, TEAM, FakeCore, FakeRunner, rows_for
from harness_platform.loops import LoopResult

from mandate_worker.team import Team


def run_team(core: FakeCore, runner: FakeRunner, settings):
    api = core.api(settings)
    team = Team(api, runner=runner, settings=settings)

    async def go():
        try:
            return await team.run(core.claimed())
        finally:
            await api.aclose()
    return asyncio.run(go())


def test_full_team_writes_claims_attacks_memo_and_costs(keyed):
    core, runner = FakeCore(), FakeRunner()
    out = run_team(core, runner, keyed)
    assert out.status == "done", out.sentence
    roles = [c.role for c in runner.calls]
    assert set(roles[:2]) == {"market", "token"} and roles[2:] == ["challenger", "memo"]
    assert {11, 12, 13, 14} <= set(core.finished)
    assert all(core.finished[s]["status"] == "done" for s in (11, 12, 13, 14))
    # one claim per analyst kept; the claim citing a fact no tool returned never reached the core
    assert len(core.claims) == 2
    assert "A figure from memory." in core.memos[0]["could_not_support"]
    memo = core.memos[0]
    assert memo["decision"] == "propose" and memo["plan_id"] == 2
    # each paragraph's fact_ids include the fact its text cites
    assert all(p["fact_ids"] for p in memo["paragraphs"])
    assert memo["gaps"] == []
    # every session's AI cost was posted with its role
    assert {c["role"] for c in core.costs} == {"market", "token", "challenger", "memo"}
    assert all(c["usd"] > 0 and c["tokens_in"] == 1000 for c in core.costs)
    # every step was written before it ran and closed after, with its facts
    assert core.calls_begun and all(c["seq"] >= 1 for c in core.calls_begun)
    assert all(e["ok"] and e["fact_ids"] for e in core.calls_ended.values())
    assert core.auth == {"Bearer test-internal-token"}
    # the tools went to the core with the run and the session
    name, body = core.tool_hits[0]
    assert body["run_id"] == 27 and body["session_id"] in (11, 12) and body["args"] == {"mint": MINT}
    # many teams: every write carries the claim's team, and the controls read are that team's
    assert core.writes and all(b.get("team_id") == TEAM for _, b in core.writes)
    assert core.control_queries and set(core.control_queries) == {str(TEAM)}
    # the cost rows name the run and the session
    assert all(c["run_id"] == 27 and c["session_id"] in (11, 12, 13, 14) for c in core.costs)


def test_analysts_run_together_and_challenger_waits_for_both(keyed):
    core, runner = FakeCore(), FakeRunner(delay=0.2)
    out = run_team(core, runner, keyed)
    assert out.status == "done"
    t = {(r, e): when for r, e, when in runner.events}
    # both analysts started before either finished
    assert t[("market", "start")] < t[("token", "end")] and t[("token", "start")] < t[("market", "end")]
    # the challenger started only after both finished
    assert t[("challenger", "start")] >= max(t[("market", "end")], t[("token", "end")])
    assert t[("memo", "start")] >= t[("challenger", "end")]


def test_attack_on_unknown_claim_is_dropped(keyed):
    core, runner = FakeCore(), FakeRunner(attack_unknown=True)
    run_team(core, runner, keyed)
    assert len(core.attacks) == 1
    assert all(a["claim_id"] in core.claims for a in core.attacks)
    assert core.finished[13]["output"]["dropped_attacks"] == 1


def test_one_analyst_fails_the_memo_names_the_gap(keyed):
    core, runner = FakeCore(), FakeRunner(fail={"token"})
    out = run_team(core, runner, keyed)
    assert out.status == "done"
    assert core.finished[12]["status"] == "failed"
    assert "The token analyst did not finish." in core.memos[0]["gaps"]
    assert "The token analyst did not finish." in runner.calls[-1].task   # the memo writer was told
    # the failed analyst's spend is still recorded
    assert any(c["role"] == "token" for c in core.costs)


def test_both_analysts_fail_the_investigation_fails(keyed):
    core, runner = FakeCore(), FakeRunner(fail={"market", "token"})
    out = run_team(core, runner, keyed)
    assert out.status == "failed"
    assert [c.role for c in runner.calls if c.role in ("challenger", "memo")] == []
    assert core.finished[13]["status"] == "failed" and core.finished[14]["status"] == "failed"
    assert core.memos == [] and core.attacks == []


def test_resume_skips_sessions_already_done(keyed):
    done_market = {"role": "market", "summary": "Earlier work.", "unknowns": [], "dropped_claims": [],
                   "claims": [{"id": 701, "text": "Price is {fact:3001}.", "kind": "price", "supports": True,
                               "fact_ids": [3001], "as_of": None}]}
    done_token = {"role": "token", "summary": "Earlier work.", "unknowns": [], "dropped_claims": [],
                  "claims": [{"id": 702, "text": "Depth is {fact:3002}.", "kind": "depth", "supports": False,
                              "fact_ids": [3002], "as_of": None}]}
    core = FakeCore(sessions=[{"id": 11, "role": "market", "status": "done", "output": done_market},
                              {"id": 12, "role": "token", "status": "done", "output": done_token},
                              {"id": 13, "role": "challenger", "status": "interrupted"},
                              {"id": 14, "role": "memo", "status": "pending"}])
    core.claims = {701: {}, 702: {}}
    runner = FakeRunner(attack_unknown=False)
    out = run_team(core, runner, keyed)
    assert out.status == "done"
    assert [c.role for c in runner.calls] == ["challenger", "memo"]
    assert 11 not in core.started and 12 not in core.started
    assert 11 not in core.finished and 12 not in core.finished
    assert not any(c["role"] in ("market", "token") for c in core.costs)   # not paid twice
    assert "701" in runner.calls[0].task and "702" in runner.calls[0].task
    assert core.attacks and core.attacks[0]["claim_id"] == 701


def test_memo_retry_once_then_held(keyed):
    core = FakeCore(memo_verdicts=[{"ok": False, "retry": True, "unsourced": [{"text": "52%", "paragraph": 1}]},
                                   {"ok": False, "retry": False, "status": "held",
                                    "number_check": {"ok": False, "attempt": 2}}])
    runner = FakeRunner()
    out = run_team(core, runner, keyed)
    assert out.status == "held"
    memo_calls = [c for c in runner.calls if c.role == "memo"]
    assert len(memo_calls) == 2 and len(core.memos) == 2
    assert "FAILED THE NUMBER CHECK" in memo_calls[1].task and "52%" in memo_calls[1].task
    assert core.started.count(14) == 1
    assert core.finished[14]["status"] == "done"


def test_memo_retry_once_then_accepted(keyed):
    core = FakeCore(memo_verdicts=[{"ok": False, "retry": True, "unsourced": []}, {"ok": True, "status": "done"}])
    out = run_team(core, FakeRunner(), keyed)
    assert out.status == "done" and len(core.memos) == 2


def test_kill_switch_during_analysts_stops_the_run(keyed):
    core, runner = FakeCore(), FakeRunner()

    async def market(call):
        core.controls_body = {**core.controls_body, "killed": True}
        return await FakeRunner.market(runner, call)
    runner.on_role["market"] = market
    out = run_team(core, runner, keyed)
    assert out.status == "stopped"
    assert not any(c.role in ("challenger", "memo") for c in runner.calls)
    assert core.finished[11]["status"] == "interrupted"
    refused = [e for e in core.calls_ended.values() if e["refused_reason"]]
    assert refused and "Stop everything" in refused[0]["refused_reason"]


def test_paused_before_start_runs_nothing(keyed):
    core = FakeCore(controls={"killed": False, "investigate_paused": True, "budget_left_usd": 5.0})
    runner = FakeRunner()
    out = run_team(core, runner, keyed)
    assert out.status == "stopped" and runner.calls == []


def test_session_budget_never_exceeds_what_is_left_today(keyed):
    core = FakeCore(controls={"killed": False, "investigate_paused": False, "budget_left_usd": 0.02})
    runner = FakeRunner()
    run_team(core, runner, keyed)
    assert runner.calls and all(c.budget_usd <= 0.02 for c in runner.calls)


def test_a_failed_first_model_still_counts_against_the_budget(keyed):
    """market's first model answers 503 after spending; the second model
    works. Both tries' cost rows reach the core, whose budget sums them."""
    core = FakeCore(controls={"killed": False, "investigate_paused": False, "budget_left_usd": 0.05})
    runner = FakeRunner()
    tries: list[str] = []

    async def market(call):
        tries.append(call.model)
        if len(tries) == 1:
            return LoopResult(None, 1, 'google 503: {"error": {"code": 503, "status": "UNAVAILABLE"}}', rows_for(call.model))
        return await FakeRunner.market(runner, call)

    runner.on_role["market"] = market
    run_team(core, runner, keyed)
    assert len(tries) == 2 and tries[0] != tries[1]
    market_rows = [c for c in core.costs if c["role"] == "market"]
    assert [c["model"] for c in market_rows] == tries and all(c["usd"] > 0 for c in market_rows)
