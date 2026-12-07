"""The portable schema form, the per provider copies, the local check, the
opt in request fields, and that a call which does not opt in is unchanged."""
from __future__ import annotations

import json
from unittest import mock

import pytest

import fakes
from research_platform import calls, host, oneshot, portable
from research_platform.models import Choice

DIRECTIVE = {
    "type": "object",
    "properties": {
        "mint": {"type": "string", "minLength": 32, "maxLength": 44},
        "action": {"type": "string", "enum": ["hold", "trim", "sell"]},
        "trim_pct": {"type": "number", "minimum": 1, "maximum": 100},
        "reason": {"type": "string", "maxLength": 40, "description": "Why, in one line."},
        "tags": {"type": "array", "items": {"$ref": "#/$defs/tag"}, "maxItems": 2},
    },
    "required": ["mint", "action", "reason", "tags"],
    "$defs": {"tag": {"type": "string", "enum": ["flow", "holders"]}},
}
MINT = "M" * 40


@pytest.fixture(autouse=True)
def a_host():
    old = host.install(fakes.host())
    yield
    host.install(old)


def test_portable_requires_every_property_and_makes_optional_ones_nullable():
    p = portable.portable(DIRECTIVE)
    assert p["required"] == ["mint", "action", "trim_pct", "reason", "tags"]
    assert p["additionalProperties"] is False
    assert p["properties"]["trim_pct"] == {"anyOf": [{"type": "number", "minimum": 1, "maximum": 100}, {"type": "null"}]}
    assert p["properties"]["tags"]["items"] == {"type": "string", "enum": ["flow", "holders"]}
    assert "$defs" not in p and portable.problems(p) == []
    assert any("trim_pct out of required" in s for s in portable.problems(DIRECTIVE))
    assert any("$ref" in s for s in portable.problems(DIRECTIVE))


def test_each_provider_gets_what_it_accepts_with_the_rest_in_words():
    p = portable.portable(DIRECTIVE)
    a = portable.for_provider(p, "anthropic")
    text = json.dumps(a)
    for k in ("minLength", "maxLength", "minimum", "maximum", "maxItems"):
        assert f'"{k}"' not in text
    assert a["properties"]["reason"]["description"] == "Why, in one line. At most 40 characters."
    assert "At least 1; at most 100." == a["properties"]["trim_pct"]["anyOf"][0]["description"]
    d = portable.for_provider(p, "deepseek")
    assert d["properties"]["trim_pct"]["anyOf"][0]["maximum"] == 100 and "maxItems" not in d["properties"]["tags"]
    g = portable.for_provider(p, "google")
    assert g["properties"]["tags"]["maxItems"] == 2 and "maxLength" not in g["properties"]["mint"]
    assert p["properties"]["mint"]["maxLength"] == 44, "the input is never changed"


def test_validate_names_every_broken_rule():
    p = portable.portable(DIRECTIVE)
    ok = {"mint": MINT, "action": "trim", "trim_pct": 50, "reason": "flows out", "tags": ["flow"]}
    assert portable.validate(ok, p) == []
    assert portable.validate({**ok, "trim_pct": None}, p) == []
    bad = {"mint": "short", "action": "buy", "trim_pct": 150, "reason": "x" * 41, "tags": ["flow", "holders", "flow"],
           "extra": 1}
    found = portable.validate(bad, p)
    assert "mint has 5 characters; at least 32 are needed" in found
    assert any(s.startswith('action is "buy", not one of') for s in found)
    assert "trim_pct is 150; the most allowed is 100" in found
    assert "reason has 41 characters; at most 40 are allowed" in found
    assert "tags has 3 items; at most 2 are allowed" in found
    assert "extra is not a field of the reply" in found
    assert "action is missing" in portable.validate({k: v for k, v in ok.items() if k != "action"}, p)
    assert portable.validate({**ok, "trim_pct": True}, p) != []


def _capture():
    sent: list[dict] = []

    def post(url, *, seconds, provider="", model="", **kw):
        sent.append({"url": url, "json": kw["json"]})
        good = json.dumps({"mint": MINT, "action": "hold", "trim_pct": None, "reason": "fine", "tags": []})
        return {"anthropic": fakes.anthropic_reply, "google": fakes.gemini_reply,
                "deepseek": fakes.deepseek_reply}[provider](good)
    return sent, post


@pytest.mark.parametrize("provider,model", [("anthropic", "claude-haiku-5-5"), ("google", "gemini-3.8-flash"),
                                            ("deepseek", "deepseek-flash")])
def test_a_call_that_does_not_opt_in_sends_what_it_always_sent(provider, model):
    sent, post = _capture()
    with mock.patch.object(calls, "post", post):
        oneshot.complete(Choice(provider, model, "cheap"), "sys", "user", schema=DIRECTIVE)
    body = sent[0]["json"]
    if provider == "anthropic":
        assert body["system"] == "sys" and body["output_config"]["format"]["schema"] == DIRECTIVE
    elif provider == "google":
        assert body["generationConfig"] == {"temperature": 0, "maxOutputTokens": 3600, "responseMimeType": "application/json",
                                            "thinkingConfig": {"thinkingLevel": "low"}}
    else:
        assert body["response_format"] == {"type": "json_object"}
    if provider != "anthropic":
        user = (body.get("contents") or [{}])[0].get("parts", [{}])[0].get("text") or body["messages"][1]["content"]
        assert json.dumps(DIRECTIVE, separators=(",", ":")) in user


def test_opting_in_sends_each_providers_schema_and_the_cache_breakpoint():
    p = portable.portable(DIRECTIVE)
    sent, post = _capture()
    with mock.patch.object(calls, "post", post):
        oneshot.complete(Choice("anthropic", "claude-haiku-5-5", "cheap"), "sys", "user", schema=p,
                         provider_schema=True, cache_ttl="1h")
        oneshot.complete(Choice("google", "gemini-3.8-flash", "cheap"), "sys", "user", schema=p, provider_schema=True)
    a, g = sent[0]["json"], sent[1]["json"]
    assert a["system"] == [{"type": "text", "text": "sys", "cache_control": {"type": "ephemeral", "ttl": "1h"}}]
    assert a["output_config"]["format"]["schema"] == portable.for_provider(p, "anthropic")
    assert g["generationConfig"]["responseJsonSchema"] == portable.for_provider(p, "google")
    with pytest.raises(ValueError):
        oneshot.complete(Choice("anthropic", "claude-haiku-5-5", "cheap"), "s", "u", cache_ttl="2h")


def test_complete_checked_retries_once_with_the_rules_it_broke_then_gives_up():
    p = portable.portable(DIRECTIVE)
    replies = [{"mint": MINT, "action": "trim", "trim_pct": None, "reason": "r", "tags": []},
               {"mint": MINT, "action": "trim", "trim_pct": 30, "reason": "r", "tags": []}]
    prompts: list[str] = []

    def post(url, *, seconds, provider="", model="", **kw):
        prompts.append(kw["json"]["messages"][1]["content"])
        return fakes.deepseek_reply(json.dumps(replies[min(len(prompts) - 1, len(replies) - 1)]))

    def rules(out):
        return ["a trim needs trim_pct"] if out["action"] == "trim" and out["trim_pct"] is None else []

    with mock.patch.object(calls, "post", post):
        got = portable.complete_checked(Choice("deepseek", "deepseek-flash", "cheap"), "sys json", "user", p, rules=rules)
    assert got.retried and got.output["trim_pct"] == 30 and len(got.rows) == 2
    assert "- a trim needs trim_pct" in prompts[1]

    replies[1] = replies[0]
    prompts.clear()
    with mock.patch.object(calls, "post", post), pytest.raises(portable.CheckFailed) as cm:
        portable.complete_checked(Choice("deepseek", "deepseek-flash", "cheap"), "sys json", "user", p, rules=rules)
    assert cm.value.problems == ["a trim needs trim_pct"] and len(cm.value.rows) == 2
    with pytest.raises(ValueError, match="portable form"):
        portable.complete_checked(Choice("deepseek", "deepseek-flash", "cheap"), "s", "u", DIRECTIVE)


def test_complete_checked_prepares_each_reply_before_the_check():
    p = portable.portable(DIRECTIVE)
    reply = {"mint": MINT, "action": "hold", "reason": "r", "tags": []}  # trim_pct left out
    calls_made: list[int] = []

    def post(url, *, seconds, provider="", model="", **kw):
        calls_made.append(1)
        return fakes.deepseek_reply(json.dumps(reply))

    def fill(out):
        return {"trim_pct": None, **out}

    with mock.patch.object(calls, "post", post), pytest.raises(portable.CheckFailed) as cm:
        portable.complete_checked(Choice("deepseek", "deepseek-flash", "cheap"), "sys json", "user", p)
    assert cm.value.problems == ["trim_pct is missing"] and len(calls_made) == 2
    calls_made.clear()
    with mock.patch.object(calls, "post", post):
        got = portable.complete_checked(Choice("deepseek", "deepseek-flash", "cheap"), "sys json", "user", p,
                                        prepare=fill)
    assert not got.retried and got.output["trim_pct"] is None and len(calls_made) == 1
