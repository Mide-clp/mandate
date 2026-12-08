"""The poll loop, the key rules, the schemas, the model policy and the version lock."""
from __future__ import annotations

import asyncio

import pytest
from fakes import TEAM, FakeCore, FakeRunner, digest

from mandate_worker import jobs
from mandate_worker.__main__ import Workers, tick
from mandate_worker.config import NO_AI_KEY, Settings, _read_secret
from mandate_worker.schema import ChallengerReport, Memo, json_schema


def make(core: FakeCore, settings, runner=None):
    api = core.api(settings)
    return api, Workers(api, settings, runner=runner or FakeRunner())


def run_tick(core, settings, runner=None, state=None):
    api, workers = make(core, settings, runner)

    async def go():
        try:
            return await tick(workers, settings, state if state is not None else {})
        finally:
            await api.aclose()
    return asyncio.run(go())


def test_no_key_idles_and_says_so_once(settings, capsys):
    core = FakeCore()
    state: dict = {}
    assert run_tick(core, settings, state=state) is False
    run_tick(core, settings, state=state)
    assert core.requests == []
    assert capsys.readouterr().out.count(NO_AI_KEY) == 1


def test_key_file_is_read_at_each_use_trimmed_and_empty_means_absent(settings, tmp_path, monkeypatch):
    f = tmp_path / "gemini_api_key"
    monkeypatch.setenv("MANDATE_GEMINI_API_KEY_FILE", str(f))
    assert settings.gemini_api_key is None and not settings.any_key()
    f.write_text("   \n")
    assert settings.gemini_api_key is None                     # an empty file is no key
    f.write_text("  placeholder-from-file \n")
    assert settings.gemini_api_key == "placeholder-from-file"  # mounted after start: seen without a restart
    monkeypatch.setenv("MANDATE_GEMINI_API_KEY", "placeholder-from-env")
    assert settings.gemini_api_key == "placeholder-from-env"   # the variable wins
    monkeypatch.setenv("MANDATE_GEMINI_API_KEY", "")
    assert settings.gemini_api_key == "placeholder-from-file"  # empty: the file again
    assert settings.has_key("google") and not settings.has_key("anthropic")


def test_tick_claims_a_run_first_for_its_team(keyed):
    core = FakeCore(reviews=[{"team_id": TEAM, "review": {"id": 3}, "digest": digest()}])
    assert run_tick(core, keyed) is True
    assert core.memos and core.review_answers == {}            # one item per pass
    assert ("POST", "/internal/reviews/claim") not in core.requests
    assert all(b.get("team_id") == TEAM for _, b in core.writes)


def test_tick_claims_review_then_draft_then_case_when_no_run(keyed):
    core = FakeCore(runs=False, drafts=[{"team_id": TEAM, "draft": {"id": 4}, "digest": digest(), "metrics": []}])
    runner = FakeRunner(on_role={"drafter": _fail})
    assert run_tick(core, keyed, runner) is True
    claims = [p for m, p in core.requests if p.endswith("/claim")]
    assert claims == ["/internal/runs/claim", "/internal/reviews/claim", "/internal/drafts/claim"]
    assert 4 in core.draft_answers


async def _fail(call):
    from longtail_worker.loops import LoopResult
    return LoopResult(None, 1, "no reply")


def test_tick_does_not_claim_when_killed(keyed):
    core = FakeCore(controls={"killed": True, "investigate_paused": False, "budget_left_usd": 5.0})
    assert run_tick(core, keyed) is False
    assert not any(p.endswith("/claim") for _, p in core.requests)


def test_a_team_with_its_budget_spent_runs_no_session(keyed):
    core = FakeCore(controls={"killed": False, "investigate_paused": False, "budget_left_usd": 0})
    runner = FakeRunner()
    run_tick(core, keyed, runner)
    assert runner.calls == []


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


def test_model_policy_from_file_and_from_the_item():
    file_body = jobs.read_file()
    got = jobs.resolve(None, file_body)
    first = {j: got[j].models[0] for j in jobs.JOBS}
    assert all(c.provider == "google" for c in first.values())
    assert {first[j].model for j in ("market", "token", "reviewer")} == {"gemini-3.8-flash"}
    assert {first[j].model for j in ("challenger", "memo", "drafter", "case")} == {"gemini-3.5-flash"}
    assert [c.model for c in got["memo"].models] == ["gemini-3.5-flash", "gemini-3.8-flash", "gemini-3.1-flash-lite"]
    assert got["memo"].max_turns == 6 and got["market"].budget_usd == 0.10
    run = {"jobs": [{"job": "market", "models": [{"provider": "google", "model": "gemini-3.5-flash"}],
                     "max_turns": 4, "wall_seconds": 60, "budget_usd": 0.5}]}
    got = jobs.resolve(run, file_body)
    assert got["market"].models[0].model == "gemini-3.5-flash" and got["market"].max_turns == 4
    assert got["token"].models[0].model == "gemini-3.8-flash"


def test_without_a_key_no_model_is_usable(settings, keyed):
    got = jobs.resolve(None, jobs.read_file())
    assert got["memo"].usable(keyed)
    assert [c.model for c in got["challenger"].usable(keyed)] == ["gemini-3.5-flash", "gemini-3.8-flash", "gemini-3.1-flash-lite"]


def test_no_model_without_a_key(settings):
    got = jobs.resolve(None, jobs.read_file())
    assert all(got[j].usable(settings) == [] for j in jobs.JOBS)


def test_agent_versions_match_the_lock(settings):
    from longtail_worker import agents
    from longtail_worker import host as ph
    from mandate_worker.config import WORKER_ROOT
    from mandate_worker.host import make_host
    with ph.using(make_host(settings=settings)):
        registry = agents.load_registry(WORKER_ROOT / "agents", overrides=False)
        assert set(registry) == {"market", "token", "challenger", "memo", "reviewer", "drafter", "case", "analyst", "note_doubter"}
        assert agents.check_versions(registry, directory=WORKER_ROOT / "agents") == []
        for spec in registry.values():
            assert "{fact:<id>}" in spec.system_prompt and spec.prompt_file.endswith(".txt")
        assert registry["drafter"].tools == () and registry["case"].tools == ()


def test_secret_variable_is_read_before_the_file(tmp_path, monkeypatch):
    f = tmp_path / "token"
    f.write_text("from-file\n")
    monkeypatch.setenv("MANDATE_INTERNAL_TOKEN", "from-env")
    monkeypatch.setenv("MANDATE_INTERNAL_TOKEN_FILE", str(f))
    assert _read_secret("MANDATE_INTERNAL_TOKEN") == "from-env"
    monkeypatch.delenv("MANDATE_INTERNAL_TOKEN")
    assert _read_secret("MANDATE_INTERNAL_TOKEN") == "from-file"
    monkeypatch.delenv("MANDATE_CORE_URL", raising=False)
    assert Settings().core_url == "http://core:8803"



def test_plain_gemini_name(tmp_path, monkeypatch):
    monkeypatch.setenv("MANDATE_GEMINI_API_KEY_FILE", str(tmp_path / "none"))
    monkeypatch.setenv("MANDATE_GEMINI_API_KEY", "")
    monkeypatch.setenv("GEMINI_API_KEY", " plain ")
    assert _read_secret("MANDATE_GEMINI_API_KEY") == "plain"
    monkeypatch.setenv("MANDATE_GEMINI_API_KEY", "prefixed")
    assert _read_secret("MANDATE_GEMINI_API_KEY") == "prefixed"
