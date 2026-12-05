"""The improve workflow's two agents, proposer and watch_analyst: they load
through the registry, their schemas take a recorded reply and refuse a bad
one, and run_stage accepts a recorded proposer reply with no live model.
The metric and change kind sets must match the core (eval.go evalMetrics,
builtins.go proposalFrom); the last test reads the Go source to check."""
from __future__ import annotations

import asyncio
import contextlib
import re
from pathlib import Path

import pytest
from pydantic import ValidationError

from worker import stages
from worker.agents import load_registry
from worker.models import Choice
from worker.schemas import SCHEMAS, Proposal, WatchProposals, json_schema

REPO = Path(__file__).resolve().parents[2]

# Recorded replies, shaped as a model returned them.
PROPOSER_REPLY = {
    "title": "Halve the weight of social sources in the score",
    "rationale": "Spearman is 0.08 over 41 scored outcomes and social rows dominate the low scorers.",
    "metric": "spearman",
    "expected_delta": 0.03,
    "change_kind": "weights",
    "scope": {"weights": {"social": 0.12}},
}

WATCH_REPLY = {
    "proposals": [
        {
            "title": "Move the token lookups to the renamed v2 field",
            "rationale": "dexscreener-reference: '+ pairs[].liquidity.usd is now pairs[].liquidityUsd'",
            "metric": "cost_per_report",
            "expected_delta": -0.01,
            "change_kind": "code",
            "scope": {"paths": ["core/internal/clients/dexscreener.go"]},
        }
    ],
    "skipped": ["coingecko-changelog: docs wording only"],
}


def test_registry_loads_both_agents():
    reg = load_registry(overrides=False)
    for name, schema in (("proposer", "Proposal"), ("watch_analyst", "WatchProposals")):
        spec = reg[name]
        assert spec.runner == "single_shot"
        assert spec.tools == ()
        assert spec.output_schema == schema
        assert spec.system_prompt.strip()
        assert spec.agent_version.startswith(f"{name}-v2+")


def test_core_default_agents_all_exist():
    """Every name in the core's DefaultAgents has a YAML file."""
    src = (REPO / "core/internal/workflow/defs.go").read_text()
    m = re.search(r"DefaultAgents = \[\]string\{([^}]*)\}", src)
    assert m
    names = re.findall(r'"([a-z_]+)"', m.group(1))
    reg = load_registry(overrides=False)
    assert set(names) <= set(reg), set(names) - set(reg)


def test_schemas_registered_and_strict():
    for name in ("Proposal", "WatchProposals"):
        assert name in SCHEMAS
        js = json_schema(name)
        assert js["additionalProperties"] is False


def test_proposal_recorded_reply_validates():
    p = Proposal.model_validate(PROPOSER_REPLY)
    assert p.metric == "spearman" and p.scope.weights.social == 0.12
    w = WatchProposals.model_validate(WATCH_REPLY)
    assert len(w.proposals) == 1
    assert WatchProposals.model_validate({"proposals": []}).proposals == []


@pytest.mark.parametrize("change", [
    {"metric": "sharpe"},                                   # not a metric the eval measures
    {"change_kind": "policy"},                              # not a change kind the core accepts
    {"expected_delta": 0},                                  # zero delta
    {"metric": "mean_brier", "expected_delta": 0.02},       # wrong sign: lower is better
    {"metric": "direction_accuracy", "expected_delta": -0.02},
    {"scope": None},                                        # weights change with no numbers
])
def test_proposal_bad_reply_refused(change):
    bad = {**PROPOSER_REPLY, **change}
    with pytest.raises(ValidationError):
        Proposal.model_validate(bad)


@pytest.mark.parametrize("missing", ["title", "metric", "expected_delta", "change_kind", "rationale"])
def test_proposal_missing_field_refused(missing):
    bad = {k: v for k, v in PROPOSER_REPLY.items() if k != missing}
    with pytest.raises(ValidationError):
        Proposal.model_validate(bad)


def test_watch_proposals_capped():
    with pytest.raises(ValidationError):
        WatchProposals.model_validate({"proposals": [WATCH_REPLY["proposals"][0]] * 6})


def test_sets_match_core():
    """The schema's metric and change kind sets equal the core's."""
    from typing import get_args

    from worker.schemas import ChangeKind, EvalMetric, LOWER_IS_BETTER
    ev = (REPO / "core/internal/workflow/eval.go").read_text()
    metrics = re.findall(r'"([a-z_]+)"', re.search(r"var evalMetrics = \[\]string\{([^}]*)\}", ev).group(1))
    assert set(get_args(EvalMetric)) == set(metrics)
    lower = re.findall(r'"([a-z_]+)": true', re.search(r"var lowerIsBetter = map\[string\]bool\{([^}]*)\}", ev).group(1))
    assert set(LOWER_IS_BETTER) == set(lower)
    bi = (REPO / "core/internal/workflow/builtins.go").read_text()
    kinds = re.findall(r'"([a-z_]*)"', re.search(r"switch p\.ChangeKind \{\s*case ([^:]*):", bi).group(1))
    assert set(get_args(ChangeKind)) == {k for k in kinds if k}


class _Conn:
    def execute(self, *a, **kw):
        raise AssertionError("run_stage should not write directly in this path")


def _run(monkeypatch, tmp_path, reply, agent, required):
    finished = {}
    monkeypatch.setattr(stages.SETTINGS, "workspace", tmp_path)
    monkeypatch.setattr(stages.live, "resolution", lambda conn: ({}, {}))
    monkeypatch.setattr(stages, "choose", lambda task, policy, **kw: Choice("deepseek", "recorded", "standard"))
    monkeypatch.setattr(stages, "ledger_sink", lambda *a, **kw: contextlib.nullcontext())
    monkeypatch.setattr(stages, "complete", lambda *a, **kw: (dict(reply), []))
    monkeypatch.setattr(stages.db, "start_run", lambda *a, **kw: "run-1")

    def finish(conn, run_id, job_id, status, rows, turns, report, error, job_status=None):
        finished.update(status=status, report=report, error=error, job_status=job_status)
    monkeypatch.setattr(stages.db, "finish_run", finish)
    job = {"id": "job-1", "kind": "stage", "subject": {
        "agent": agent, "runner": "single_shot", "subject": None, "subject_id": None,
        "input": {"workflow": "improve", "stage": agent, "attempt": 1, "tools": [], "budget_usd": 0.5,
                  "depends": {"retro_summary": {"outcomes": 41, "metrics": {"spearman": 0.08}}},
                  "output": {"required": required}}}}
    asyncio.run(stages.run_stage(_Conn(), job))
    return finished


def test_run_stage_accepts_recorded_proposer_reply(monkeypatch, tmp_path):
    out = _run(monkeypatch, tmp_path, PROPOSER_REPLY, "proposer", ["title", "metric", "expected_delta", "change_kind", "rationale"])
    assert out["status"] == "done", out["error"]
    assert out["report"]["metric"] == "spearman" and out["report"]["expected_delta"] == 0.03


def test_run_stage_accepts_recorded_watch_reply(monkeypatch, tmp_path):
    out = _run(monkeypatch, tmp_path, WATCH_REPLY, "watch_analyst", ["proposals"])
    assert out["status"] == "done", out["error"]
    assert out["report"]["proposals"][0]["change_kind"] == "code"


def test_run_stage_fails_bad_proposer_reply(monkeypatch, tmp_path):
    out = _run(monkeypatch, tmp_path, {**PROPOSER_REPLY, "metric": "sharpe"}, "proposer", ["title"])
    assert out["status"] == "failed" and "validation" in out["error"]
