"""The default runner on harness_platform's real Claude Agent SDK loop, with
only `query` replaced (no CLI, no network, a placeholder key): the options
the loop builds from the worker's Host, and a tool call through the
in-process MCP server it serves."""
from __future__ import annotations

import asyncio

from claude_agent_sdk import PermissionResultDeny, ResultMessage
from fakes import FakeCore
from harness_platform.loops import claude_sdk

from mandate_worker import policy
from mandate_worker.team import Team


def test_sdk_runner_wiring(settings, monkeypatch):
    monkeypatch.setenv("ANTHROPIC_API_KEY", "placeholder-not-a-key")
    seen: dict = {}

    async def fake_query(*, prompt, options):
        seen["options"] = options
        seen["prompt"] = prompt
        server = options.mcp_servers["data"]["instance"]
        seen["server"] = server
        # what the CLI would do for one allowed call and one refused call
        seen["deny"] = await options.can_use_tool("WebFetch", {"url": "https://example.com/"}, None)
        report = {"role": "market", "summary": "s", "unknowns": [],
                  "claims": [{"text": "Price is {fact:1001}.", "kind": "price", "supports": True, "fact_ids": [1001]}]}
        yield ResultMessage(subtype="success", duration_ms=1, duration_api_ms=1, is_error=False, num_turns=2,
                            session_id="s1", usage={"input_tokens": 500, "output_tokens": 50},
                            structured_output=report)

    monkeypatch.setattr(claude_sdk, "query", fake_query)
    core = FakeCore()
    api = core.api(settings)
    team = Team(api, settings=settings, file_policy={})   # the default runner: the SDK loop

    async def go():
        res, audit, model = await team._session(_state(team, core), "market", "brief")
        await api.aclose()
        return res, model
    res, model = asyncio.run(go())
    opts = seen["options"]
    assert res.ok and res.output["claims"][0]["fact_ids"] == [1001] and res.turns == 2
    assert model == "claude-haiku-5-5" and opts.model == "claude-haiku-5-5"
    assert opts.allowed_tools == [] and "WebFetch" in opts.disallowed_tools and "Bash" in opts.disallowed_tools
    assert opts.max_turns == 12 and opts.max_budget_usd == 0.10
    assert opts.output_format["type"] == "json_schema" and opts.output_format["schema"]["additionalProperties"] is False
    assert set(opts.hooks) == {"PreToolUse", "PostToolUse", "PostToolUseFailure"}
    assert opts.env["ANTHROPIC_API_KEY"] == "placeholder-not-a-key"
    assert isinstance(seen["deny"], PermissionResultDeny) and seen["deny"].message == policy.REFUSAL_WEB
    assert "{fact:<id>}" in opts.system_prompt and seen["prompt"] == "brief"
    # the refused WebFetch was recorded as a refused step
    assert any(e["refused_reason"] == policy.REFUSAL_WEB for e in core.calls_ended.values())
    # the session's usage became one priced row
    assert res.rows and res.rows[0].cost_usd is not None


def test_mcp_server_serves_the_roles_tools_through_dispatch(settings):
    from harness_platform import host as ph
    from mandate_worker.host import make_host
    from mandate_worker.tools import ToolContext
    core = FakeCore()
    api = core.api(settings)
    ctx = ToolContext(core=api, run_id=27, session_id=11)
    with ph.using(make_host(settings=settings)):
        server, names = claude_sdk.data_server(ctx, ("price_history", "candidate_plans", "WebFetch"))
    assert names == ["mcp__data__price_history", "mcp__data__candidate_plans"]
    assert server["name"] == "data"


def _state(team, core):
    from mandate_worker import jobs
    from mandate_worker.team import _RunState
    claimed = core.claimed()
    return _RunState(run=claimed["run"], run_id=27, sessions={s["role"]: s for s in claimed["sessions"]},
                     policy=jobs.resolve(None))
