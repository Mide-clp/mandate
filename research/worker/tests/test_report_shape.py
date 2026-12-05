"""The 11 Oct 2026 final review failure (run 0faf121a): DeepSeek V4 Pro left out every scenario's assumption and the
risks list, the Report would not validate twice, and the whole deep dive failed."""
import json

from worker import oneshot
from worker.models import Choice
from worker.schema import Report


def test_report_keeps_without_assumption_or_risks():
    raw = {"subject": "Example Dex", "summary": "s", "thesis": "t", "counter_thesis": "c",
           "valuation": {"value_measured_in": "no edge", "fair_value_basis": "b", "market_implied": "m", "gap": "none", "mechanism": "none", "margin_of_safety": "none"}, "direction": "neutral", "horizon_days": 60, "confidence": 0.3, "claims": [],
           "scenarios": [{"name": "bear", "probability": 0.33, "value": "no edge"},
                         {"name": "base", "probability": 0.33, "value": "no edge"},
                         {"name": "bull", "probability": 0.34, "value": "no edge"}]}
    r = Report.model_validate(raw)
    assert r.risks == [] and r.unknowns == [] and all(s.assumption == "" for s in r.scenarios)


def test_non_anthropic_requests_carry_the_schema(monkeypatch):
    seen = {}

    def fake_compat(url, key, model, system, user, max_tokens, timeout, thinking):
        seen["user"] = user
        return "{}", {}, None

    monkeypatch.setattr(oneshot, "_openai_compat", fake_compat)
    monkeypatch.setattr("worker.live.guard", lambda provider: None)
    oneshot._complete_once(Choice("deepseek", "deepseek-v4-pro", "standard"), "sys", "write the report", 100, 10,
                           {"type": "object", "required": ["risks"]}, False)
    assert "JSON Schema" in seen["user"] and '"required":["risks"]' in seen["user"]
