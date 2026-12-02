"""The permission guard, the audit hook and the tool dispatch."""
from __future__ import annotations

import asyncio
from pathlib import Path

import pytest
from claude_agent_sdk import PermissionResultAllow, PermissionResultDeny
from fakes import MINT, FakeCore

from mandate_worker import policy
from mandate_worker.hooks import Audit
from mandate_worker.host import SessionSandbox
from mandate_worker.tools import FAILURE_REPEATS, TOOL_NAMES, ToolContext, dispatch


def guard_says(tool: str, tool_input: dict | None = None, allowed: frozenset | None = None):
    g = policy.make_guard(Path("/tmp/none"), allowed=allowed)
    return asyncio.run(g(tool, tool_input or {}, None))


@pytest.mark.parametrize("tool, args", [
    ("WebFetch", {"url": "https://example.com/"}),
    ("WebSearch", {"query": "token news"}),
    ("Bash", {"command": "ls"}),
    ("Read", {"file_path": "/etc/passwd"}),
    ("Write", {"file_path": "x.txt", "content": "x"}),
    ("Edit", {"file_path": "x.txt"}),
    ("Glob", {"pattern": "*"}),
    ("Grep", {"pattern": "key"}),
    ("Agent", {}),
    ("mcp__other__thing", {}),
])
def test_refused_tools_are_denied(tool, args):
    verdict = guard_says(tool, args)
    assert isinstance(verdict, PermissionResultDeny) and verdict.message


def test_web_refusal_says_why():
    assert "web access is refused" in guard_says("WebFetch", {"url": "https://example.com/"}).message
    assert "commands" in guard_says("Bash", {"command": "ls"}).message
    assert "file access" in guard_says("Read", {"file_path": "a"}).message


def test_the_ten_tools_are_allowed_and_nothing_else_is_preapproved():
    assert len(TOOL_NAMES) == 10 and set(TOOL_NAMES) == set(policy.TOOL_NAMES)
    for n in TOOL_NAMES:
        assert isinstance(guard_says(f"mcp__data__{n}"), PermissionResultAllow)
    assert policy.ALLOWED_TOOLS == []
    for t in ("WebFetch", "WebSearch", "Bash", "Read", "Write", "Edit", "Glob", "Grep", "Agent"):
        assert t in policy.DISALLOWED_TOOLS


def test_a_role_cannot_use_another_roles_tool():
    allowed = frozenset({"mcp__data__price_history"})
    assert isinstance(guard_says("mcp__data__price_history", allowed=allowed), PermissionResultAllow)
    v = guard_says("mcp__data__candidate_plans", allowed=allowed)
    assert isinstance(v, PermissionResultDeny) and "not one of this role's tools" in v.message


def _audit(core: FakeCore, settings, tmp_path) -> tuple[Audit, object]:
    api = core.api(settings)
    ctx = ToolContext(core=api, run_id=27, session_id=11, role="market")
    tmp_path.mkdir(parents=True, exist_ok=True)
    return Audit(api, ctx, tmp_path), api


def test_guard_refusal_is_recorded_as_a_refused_step(settings, tmp_path):
    core = FakeCore()
    audit, api = _audit(core, settings, tmp_path)

    async def go():
        sandbox = SessionSandbox(audit, frozenset({"mcp__data__price_history"}))
        g = sandbox.make_guard(tmp_path)
        pre = await audit.pre({"tool_name": "WebFetch", "tool_input": {"url": "https://example.com/"}}, "t1", None)
        assert pre == {}   # the switch is off; the guard is what refuses
        verdict = await g("WebFetch", {"url": "https://example.com/"}, None)
        await api.aclose()
        return verdict
    verdict = asyncio.run(go())
    assert isinstance(verdict, PermissionResultDeny)
    assert len(core.calls_begun) == 1 and core.calls_begun[0]["tool"] == "WebFetch"
    end = core.calls_ended[core.calls_begun[0]["id"]]
    assert end["ok"] is False and "web access is refused" in end["refused_reason"]


def test_kill_switch_denies_a_step(settings, tmp_path):
    core = FakeCore(controls={"killed": True, "investigate_paused": False, "budget_left_usd": 5.0})
    audit, api = _audit(core, settings, tmp_path)

    async def go():
        out = await audit.pre({"tool_name": "mcp__data__price_history", "tool_input": {"mint": MINT}}, "t1", None)
        await api.aclose()
        return out
    out = asyncio.run(go())
    hso = out["hookSpecificOutput"]
    assert hso["permissionDecision"] == "deny" and "Stop everything" in hso["permissionDecisionReason"]
    assert audit.killed
    # written before it would have run, then closed as refused; the tool never reached the core
    assert core.calls_begun and core.calls_ended[core.calls_begun[0]["id"]]["refused_reason"]
    assert core.tool_hits == []


def test_core_refusal_at_begin_denies_the_step(settings, tmp_path):
    core = FakeCore(begin_refused="the day's AI budget is spent")
    audit, api = _audit(core, settings, tmp_path)

    async def go():
        out = await audit.pre({"tool_name": "mcp__data__price_history", "tool_input": {"mint": MINT}}, "t1", None)
        await api.aclose()
        return out
    out = asyncio.run(go())
    assert out["hookSpecificOutput"]["permissionDecision"] == "deny"
    assert "budget" in out["hookSpecificOutput"]["permissionDecisionReason"]


def test_a_step_the_core_cannot_record_does_not_run(settings, tmp_path):
    import httpx
    from mandate_worker.core_api import CoreAPI

    def down(request):
        raise httpx.ConnectError("refused")
    api = CoreAPI(settings, transport=httpx.MockTransport(down), base_url="http://core.test", token="t")
    ctx = ToolContext(core=api, run_id=27, session_id=11)
    audit = Audit(api, ctx, tmp_path)
    out = asyncio.run(audit.pre({"tool_name": "mcp__data__vault_holdings", "tool_input": {}}, "t1", None))
    assert out["hookSpecificOutput"]["permissionDecision"] == "deny"


def test_failure_memory_refuses_an_identical_failing_call(settings):
    core = FakeCore()
    api = core.api(settings)
    ctx = ToolContext(core=api, run_id=27, session_id=11)

    async def go():
        outs = [await dispatch(ctx, "token_info", {"mint": "missing"}) for _ in range(FAILURE_REPEATS + 1)]
        await api.aclose()
        return outs
    outs = asyncio.run(go())
    assert outs[0][0].startswith("unavailable:") and "No such token" in outs[0][0]
    assert outs[-1][0].startswith("refused without running") and outs[-1][1] is False
    assert len([h for h in core.tool_hits if h[0] == "token_info"]) == FAILURE_REPEATS


def test_tool_answer_lists_fact_ids(settings):
    core = FakeCore()
    api = core.api(settings)
    ctx = ToolContext(core=api, run_id=27, session_id=11)

    async def go():
        out = await dispatch(ctx, "price_history", {"mint": MINT})
        await api.aclose()
        return out
    text, ok = asyncio.run(go())
    assert ok and "fact:1001" in text and "fact:1002" in text
    assert ctx.run_facts == {1001, 1002} and ctx.session_facts == [1001, 1002]


def test_redaction():
    assert "REDACTED" in policy.redact_text("https://x.example/?x_cg_pro_api_key=abc123")
    assert "abc123" not in policy.safe_url("https://u:p@x.example/a?api_key=abc123&days=30")
    assert "sk-ant-" not in policy.redact_text("key sk-ant-api03-0000000000000000")
