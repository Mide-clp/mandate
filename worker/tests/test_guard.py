"""The guard, the step recorder and the tool dispatch (no AI, no network)."""
from __future__ import annotations

import asyncio

import httpx
import pytest
from fakes import MINT, MINT_B, FakeCore

from mandate_worker import policy
from mandate_worker.core_api import CoreAPI
from mandate_worker.hooks import Audit
from mandate_worker.tools import FAILURE_REPEATS, REGISTRY, TOOL_NAMES, ToolContext, dispatch, to_openai


@pytest.mark.parametrize("tool", ["WebFetch", "WebSearch", "web_search", "google_search", "Bash", "shell",
                                  "code_execution", "Read", "Write", "Edit", "Glob", "Grep", "Agent", "mcp__other__thing"])
def test_tools_outside_the_ten_are_refused(tool):
    assert policy.refusal(tool)


def test_refusals_say_why():
    assert "web access is refused" in policy.refusal("WebFetch")
    assert "commands" in policy.refusal("Bash")
    assert "file access" in policy.refusal("Read")


def test_the_treasury_tools_are_allowed_and_offered():
    assert len(TOOL_NAMES) == 9 and "coin_insights" not in TOOL_NAMES and set(TOOL_NAMES) == set(policy.TOOL_NAMES) == set(REGISTRY)
    for n in TOOL_NAMES:
        assert policy.refusal(n) is None and policy.refusal(f"mcp__data__{n}") is None
    offered = to_openai(("price_history", "token_pools"))
    assert [t["function"]["name"] for t in offered] == ["price_history", "token_pools"]


def test_a_role_cannot_use_another_roles_tool():
    allowed = frozenset({"price_history"})
    assert policy.refusal("price_history", allowed) is None
    assert "not one of this role's tools" in policy.refusal("candidate_plans", allowed)


def test_a_review_looks_closer_only_at_its_own_holdings():
    mints = frozenset({MINT})
    assert policy.mint_refusal({"mint": MINT}, mints) is None
    assert "own holdings" in policy.mint_refusal({"mint": MINT_B}, mints)
    assert policy.mint_refusal({"mint": MINT_B}, None) is None


def _ctx(core: FakeCore, settings, tmp_path, **kw) -> tuple[ToolContext, CoreAPI]:
    api = core.api(settings)
    ctx = ToolContext(core=api, run_id=27, session_id=11, role="market", run_dir=tmp_path, **kw)
    tmp_path.mkdir(parents=True, exist_ok=True)
    ctx.audit = Audit(api, ctx, tmp_path)
    return ctx, api


def _run(ctx, api, name, args):
    async def go():
        try:
            return await dispatch(ctx, name, args)
        finally:
            await api.aclose()
    return asyncio.run(go())


def test_guard_refusal_is_recorded_as_a_refused_step(settings, tmp_path):
    core = FakeCore()
    ctx, api = _ctx(core, settings, tmp_path, allowed=frozenset({"price_history"}))
    text, ok = _run(ctx, api, "WebFetch", {"url": "https://example.com/"})
    assert ok is False and "web access is refused" in text
    assert len(core.calls_begun) == 1 and core.calls_begun[0]["tool"] == "WebFetch"
    end = core.calls_ended[core.calls_begun[0]["id"]]
    assert end["ok"] is False and "web access is refused" in end["refused_reason"]
    assert core.tool_hits == []


def test_kill_switch_refuses_a_step_and_sets_the_flag(settings, tmp_path):
    core = FakeCore(controls={"killed": True, "investigate_paused": False, "budget_left_usd": 5.0})
    ctx, api = _ctx(core, settings, tmp_path)
    text, ok = _run(ctx, api, "price_history", {"mint": MINT})
    assert ok is False and "Stop everything" in text
    assert ctx.conn.killed and ctx.audit.killed
    # the native loop reads the flag between turns
    from mandate_worker.host import SwitchDB
    assert SwitchDB.kill_switch_on(ctx.conn) is True
    # written before it would have run, then closed as refused; the tool never reached the core
    assert core.calls_begun and core.calls_ended[core.calls_begun[0]["id"]]["refused_reason"]
    assert core.tool_hits == []


def test_core_refusal_at_begin_refuses_the_step(settings, tmp_path):
    core = FakeCore(begin_refused="the day's AI budget is spent")
    ctx, api = _ctx(core, settings, tmp_path)
    text, ok = _run(ctx, api, "price_history", {"mint": MINT})
    assert ok is False and "budget" in text and core.tool_hits == []


def test_a_step_the_core_cannot_record_does_not_run(settings, tmp_path):
    hits = []

    def down(request):
        hits.append(request.url.path)
        raise httpx.ConnectError("refused")
    api = CoreAPI(settings, transport=httpx.MockTransport(down), base_url="http://core.test", token="t")
    ctx = ToolContext(core=api, run_id=27, session_id=11, run_dir=tmp_path)
    ctx.audit = Audit(api, ctx, tmp_path)
    text, ok = _run(ctx, api, "vault_holdings", {})
    assert ok is False and "could not be recorded" in text
    assert not any(p.startswith("/internal/tools/") for p in hits)


def test_failure_memory_refuses_an_identical_failing_call(settings, tmp_path):
    core = FakeCore()
    ctx, api = _ctx(core, settings, tmp_path)

    async def go():
        try:
            return [await dispatch(ctx, "token_info", {"mint": "missing"}) for _ in range(FAILURE_REPEATS + 1)]
        finally:
            await api.aclose()
    outs = asyncio.run(go())
    assert outs[0][0].startswith("unavailable:") and "No such token" in outs[0][0]
    assert outs[-1][0].startswith("refused without running") and outs[-1][1] is False
    assert len([h for h in core.tool_hits if h[0] == "token_info"]) == FAILURE_REPEATS


def test_tool_answer_lists_fact_ids_and_steps_carry_them(settings, tmp_path):
    core = FakeCore()
    ctx, api = _ctx(core, settings, tmp_path)
    text, ok = _run(ctx, api, "price_history", {"mint": MINT})
    assert ok and "fact:1001" in text and "fact:1002" in text
    assert ctx.run_facts == {1001, 1002} and ctx.session_facts == [1001, 1002]
    end = core.calls_ended[core.calls_begun[0]["id"]]
    assert end["ok"] and end["fact_ids"] == [1001, 1002]


def test_gemini_placeholder_argument_never_reaches_the_core(settings, tmp_path):
    core = FakeCore()
    ctx, api = _ctx(core, settings, tmp_path)
    _run(ctx, api, "vault_holdings", {"text": "placeholder"})
    assert core.tool_hits[0][1]["args"] == {}


def test_review_steps_carry_the_review_id(settings, tmp_path):
    core = FakeCore()
    api = core.api(settings)
    ctx = ToolContext(core=api, review_id=91, role="reviewer", run_dir=tmp_path, mints=frozenset({MINT}))
    ctx.audit = Audit(api, ctx, tmp_path)
    _run(ctx, api, "token_info", {"mint": MINT})
    assert core.calls_begun[0]["review_id"] == 91 and core.calls_begun[0]["run_id"] is None
    assert core.tool_hits[0][1]["review_id"] == 91


def test_redaction():
    assert "REDACTED" in policy.redact_text("https://x.example/?x_cg_pro_api_key=abc123")
    assert "abc123" not in policy.safe_url("https://u:p@x.example/a?api_key=abc123&days=30")
    assert "placeholder-token-000000" not in policy.redact_text("Authorization: Bearer placeholder-token-000000")
