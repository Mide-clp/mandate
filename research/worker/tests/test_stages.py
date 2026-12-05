"""The stage runner's pure parts: payload parsing, the tool allowlist
narrowing, output validation against the agent schema and the stage's
required keys, and the task text."""
from __future__ import annotations

from pathlib import Path

import pytest

from worker.agents import AgentSpec
from worker.stages import StageError, _allowed_tools, _payload, _task_text, _validate


def spec(**kw) -> AgentSpec:
    base = dict(name="project", version=1, role="Project researcher", runner="agentic", task_class="agent_research",
                prompt_file="p", components=("traction",), tools=("fetch", "search", "workspace_write"),
                output_schema="ScoutVerdict", max_turns=5, budget_share=0.1, wall_seconds=60)
    base.update(kw)
    return AgentSpec(**base)


def test_payload_requires_agent():
    with pytest.raises(StageError):
        _payload({"subject": {"input": {}}})
    assert _payload({"subject": '{"agent": "scout"}'})["agent"] == "scout"


def test_allowlist_only_narrows():
    s = spec()
    assert _allowed_tools(s, {"input": {"tools": ["fetch", "edit"]}}) == ("fetch",)
    assert _allowed_tools(s, {"input": {}}) == s.tools


def test_validate_schema_and_required():
    s = spec()
    good = {"priority": 2, "category": "defi", "one_line": "x", "why": ["a"], "confidence": 0.5}
    out = _validate(s, {"input": {"output": {"required": ["priority"]}}}, good)
    assert out["priority"] == 2
    with pytest.raises(ValueError):
        _validate(s, {"input": {}}, {"priority": 9})
    with pytest.raises(ValueError):
        _validate(spec(output_schema="none"), {"input": {"output": {"required": ["x"]}}}, {"y": 1})
    with pytest.raises(ValueError):
        _validate(s, {}, None)


def test_task_text_carries_dependencies_and_contract():
    text = _task_text(spec(), {"subject": {"name": "Foo"}, "input": {"workflow": "research", "stage": "research",
                                                                    "depends": {"gate": {"approved": True}},
                                                                    "output": {"required": ["role", "claims"]}}}, Path("/tmp/x"))
    assert "Foo" in text and '"approved": true' in text and "role, claims" in text


def _report(claims):
    return {"subject": "Foo", "summary": "s", "thesis": "t", "counter_thesis": "c",
            "valuation": {"value_measured_in": "fees", "fair_value_basis": "b", "market_implied": "m", "gap": "none",
                          "mechanism": "none", "margin_of_safety": "x"},
            "direction": "neutral", "horizon_days": 30, "confidence": 0.5, "claims": claims, "risks": [], "unknowns": []}


def _claim(cid):
    return {"claim_id": cid, "claim": "x", "component": "traction", "source_url": "https://example.org/a",
            "retrieved_at": "2026-10-11T00:00:00Z", "excerpt": "x", "supports": True, "reliability": "primary"}


def test_synthesis_stage_drops_claims_no_dependency_produced():
    from worker.stages import check_report_claims
    synth = spec(name="synthesis", runner="single_shot", output_schema="Report", components=(), tools=())
    payload = {"input": {"depends": {"research": [{"role": "project", "claims": [_claim("project-1")]},
                                                  {"role": "social", "claims": [_claim("social-1")]}]}}}
    report = _validate(synth, payload, _report([_claim("project-1"), _claim("social-1"), _claim("made-up-9")]))
    assert [c["claim_id"] for c in report["claims"]] == ["project-1", "social-1", "made-up-9"], "the schema keeps claim ids"
    assert check_report_claims(synth, payload, report) == ["made-up-9"]
    assert [c["claim_id"] for c in report["claims"]] == ["project-1", "social-1"]
    assert any("made-up-9" in u for u in report["unknowns"])


def test_claim_check_leaves_other_outputs_alone():
    from worker.stages import check_report_claims
    out = {"claims": [_claim("x-1")]}
    assert check_report_claims(spec(), {"input": {}}, out) == []
    assert out["claims"][0]["claim_id"] == "x-1"
