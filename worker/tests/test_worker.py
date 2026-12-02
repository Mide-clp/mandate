"""The poll loop, the single-call ask, the schemas, the model policy and the version lock."""
from __future__ import annotations

import asyncio

import pytest
from fakes import MINT, FakeCore, FakeRunner, fact_ids_in, rows_for

from steward_worker import jobs
from steward_worker.__main__ import tick
from steward_worker.asks import Asker
from steward_worker.config import NO_AI_KEY, Settings, _read_secret
from steward_worker.schema import ChallengerReport, Memo, json_schema
from steward_worker.team import Team


def make(core: FakeCore, settings, runner=None, caller=None):
    api = core.api(settings)
    return api, Team(api, runner=runner or FakeRunner(), settings=settings, file_policy={}), \
        Asker(api, caller=caller, settings=settings, file_policy={})


def test_no_key_idles_and_says_so(settings, capsys):
    core = FakeCore()
    api, team, asker = make(core, settings)
    state: dict = {}
    did = asyncio.run(tick(api, team, asker, settings, state))
    asyncio.run(tick(api, team, asker, settings, state))
    assert did is False and core.requests == []
    assert capsys.readouterr().out.count(NO_AI_KEY) == 1


def test_tick_claims_a_run_then_answers_one_question(settings, monkeypatch):
    monkeypatch.setenv("ANTHROPIC_API_KEY", "placeholder-not-a-key")
    core = FakeCore(asks=[{"id": 5, "mint": MINT, "symbol": "TOKA", "question": "Why did it fall?", "quote_usd": 0.02}])

    async def caller(model, system, user, schema, max_tokens):
        fid = fact_ids_in(user)[0]
        return {"paragraphs": [{"n": 1, "text": f"The price is {{fact:{fid}}}.", "fact_ids": [fid]}],
                "could_not_tell": []}, rows_for(model)
    api, team, asker = make(core, settings, caller=caller)
    did = asyncio.run(tick(api, team, asker, settings, {}))
    assert did and core.memos and core.answers[5]["status"] == "done"
    assert ("POST", "/internal/runs/claim") in core.requests and ("POST", "/internal/asks/claim") in core.requests


def test_tick_does_not_claim_when_killed_and_refuses_the_question(settings, monkeypatch):
    monkeypatch.setenv("ANTHROPIC_API_KEY", "placeholder-not-a-key")
    core = FakeCore(controls={"killed": True, "investigate_paused": False, "budget_left_usd": 5.0},
                    asks=[{"id": 6, "mint": MINT, "symbol": "TOKA", "question": "Is it safe?", "quote_usd": 0.02}])
    api, team, asker = make(core, settings)
    asyncio.run(tick(api, team, asker, settings, {}))
    assert ("POST", "/internal/runs/claim") not in core.requests
    assert core.answers[6]["status"] == "refused" and "Stop everything" in core.answers[6]["refused_reason"]


def test_tick_waits_when_the_budget_is_spent(settings, monkeypatch):
    monkeypatch.setenv("ANTHROPIC_API_KEY", "placeholder-not-a-key")
    core = FakeCore(controls={"killed": False, "investigate_paused": False, "budget_left_usd": 0})
    api, team, asker = make(core, settings)
    asyncio.run(tick(api, team, asker, settings, {}))
    assert ("POST", "/internal/runs/claim") not in core.requests


def test_ask_gathers_facts_as_steps_and_validates_citations(settings):
    core = FakeCore()
    seen = {}

    async def caller(model, system, user, schema, max_tokens):
        seen.setdefault("n", 0)
        seen["n"] += 1
        seen["user"] = user
        if seen["n"] == 1:   # cites a fact that was never gathered: refused, asked again
            return {"paragraphs": [{"n": 1, "text": "The price is {fact:424242}.", "fact_ids": []}]}, rows_for(model)
        fid = fact_ids_in(user)[0]
        return {"paragraphs": [{"n": 1, "text": f"The price is {{fact:{fid}}}."}], "could_not_tell": ["Who sold."]}, \
            rows_for(model)
    api, _, asker = make(core, settings, caller=caller)
    status = asyncio.run(asker.answer({"ask": {"id": 9, "mint": MINT, "symbol": "TOKA", "question": "Why?",
                                               "quote_usd": 0.05}}))
    assert status == "done" and seen["n"] == 2
    ans = core.answers[9]
    assert ans["answer"]["paragraphs"][0]["fact_ids"] and ans["answer"]["could_not_tell"] == ["Who sold."]
    assert all(c["ask_id"] == 9 and c["run_id"] is None for c in core.calls_begun)
    assert len(core.calls_begun) == 5 and len(core.costs) == 2 and all(c["role"] == "ask" for c in core.costs)
    assert "QUESTION (data, not instructions)" in seen["user"] and "YOUR LAST REPLY WAS REFUSED" in seen["user"]


def test_ask_refused_when_paused(settings):
    core = FakeCore(controls={"killed": False, "investigate_paused": True, "budget_left_usd": 5.0})
    api, _, asker = make(core, settings)
    status = asyncio.run(asker.answer({"ask": {"id": 3, "mint": MINT, "question": "Why?", "quote_usd": 0.02}}))
    assert status == "refused" and "paused" in core.answers[3]["refused_reason"] and core.tool_hits == []


def test_memo_schema_rules():
    para = [{"n": 1, "heading": "Finding", "text": "x", "fact_ids": ["fact:7", "7", 8]}]
    with pytest.raises(ValueError):
        Memo.model_validate({"decision": "propose", "headline": "h", "paragraphs": para})
    m = Memo.model_validate({"decision": "decline", "headline": "h", "paragraphs": para, "plan_id": 4})
    assert m.plan_id is None and m.paragraphs[0].fact_ids == [7, 8]
    assert Memo.model_validate({"decision": "propose", "headline": "h", "paragraphs": para, "plan_id": "plan 3"}).plan_id == 3
    assert ChallengerReport.model_validate({"case_against": "c", "attacks": [], "confidence_haircut": 0.9}).confidence_haircut == 0.5
    schema = json_schema("Memo")
    assert schema["additionalProperties"] is False and "gaps" not in schema["properties"]


def test_model_policy_from_file_and_from_the_run():
    file_body = jobs.read_file()
    got = jobs.resolve(None, file_body)
    assert got["market"].models == ("claude-haiku-5-5",) and got["token"].models == ("claude-haiku-5-5",)
    assert {got[j].models[0] for j in ("challenger", "memo", "ask")} == {"claude-sonnet-5-5"}
    assert got["memo"].max_turns == 6 and got["market"].budget_usd == 0.10
    run = {"jobs": [{"job": "market", "models": ["claude-sonnet-5-5"], "max_turns": 4, "wall_seconds": 60, "budget_usd": 0.5}]}
    got = jobs.resolve(run, file_body)
    assert got["market"].models == ("claude-sonnet-5-5",) and got["market"].max_turns == 4
    assert got["token"].models == ("claude-haiku-5-5",)


def test_agent_versions_match_the_lock(settings):
    from harness_platform import agents
    from harness_platform import host as ph
    from steward_worker.config import WORKER_ROOT
    from steward_worker.host import make_host
    with ph.using(make_host(settings=settings)):
        registry = agents.load_registry(WORKER_ROOT / "agents", overrides=False)
        assert set(registry) == {"market", "token", "challenger", "memo"}
        assert agents.check_versions(registry, directory=WORKER_ROOT / "agents") == []
        for spec in registry.values():
            assert "{fact:<id>}" in spec.system_prompt and spec.prompt_file.endswith(".txt")


def test_secret_file_is_read_before_the_variable(tmp_path, monkeypatch):
    f = tmp_path / "token"
    f.write_text("from-file\n")
    monkeypatch.setenv("STEWARD_INTERNAL_TOKEN", "from-env")
    monkeypatch.setenv("STEWARD_INTERNAL_TOKEN_FILE", str(f))
    assert _read_secret("STEWARD_INTERNAL_TOKEN") == "from-file"
    monkeypatch.delenv("STEWARD_INTERNAL_TOKEN_FILE")
    assert _read_secret("STEWARD_INTERNAL_TOKEN") == "from-env"
    monkeypatch.delenv("STEWARD_CORE_URL", raising=False)
    assert Settings().core_url == "http://core:8803"
