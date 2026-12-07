"""Single-shot model calls for the classify, extract and compile task classes,
through the user's model policy, on any provider with a mounted key. One
HTTP call, JSON out, validated by the caller."""
from __future__ import annotations

import json
import os
import re
from datetime import datetime, timezone
from typing import Any

import httpx  # noqa: F401  (the calls go through calls.post; tests patch oneshot.httpx.post)

from . import calls, prices
from .host import Host, Ref, current, using
from .loops import LedgerRow, emit_row, price_call, timeout_row
from .models import Choice

# The caller's settings (API keys) and shutdown, read at call time (host.py).
SETTINGS = Ref("settings")
shutdown = Ref("shutdown")


class OneShotError(Exception):
    """A failed single shot. `rows` holds the ledger rows of the responses
    that did arrive (a malformed answer is still billed)."""

    def __init__(self, message: str, rows: list[LedgerRow] | None = None, *,
                 usage: dict[str, Any] | None = None, request_id: str | None = None):
        super().__init__(message)
        self.rows: list[LedgerRow] = rows or []
        # set when the provider answered (and billed) but the answer is unusable
        self.usage = usage
        self.request_id = request_id


def _extract_json(text: str) -> dict[str, Any]:
    text = text.strip()
    if text.startswith("```"):
        text = re.sub(r"^```[a-z]*\n?", "", text)
        text = re.sub(r"\n?```$", "", text)
    m = re.search(r"\{.*\}", text, re.S)
    if not m:
        raise OneShotError("no JSON object in model output")
    return json.loads(m.group(0))


class OneShotTimeout(OneShotError):
    """The call got no answer within its limit, twice (or once, with no
    time left for a second try): calls.CallTimeout's words, which count as
    an outage, so the caller's existing fallback applies."""


def complete(choice: Choice, system: str, user: str, *, max_tokens: int = 1200, timeout: float | None = None,
             schema: dict[str, Any] | None = None, thinking: bool = False,
             kind: str = "other", role: str | None = None,
             deadline: calls.Deadline | None = None, host: Host | None = None,
             provider_schema: bool = False, cache_ttl: str | None = None) -> tuple[dict[str, Any], list[LedgerRow]]:
    """Returns (parsed JSON, ledger rows): one row per provider response,
    priced at the request's start and tagged with `kind` (scout or
    synthesis). With a schema, Claude is asked for structured output so the
    JSON is valid by construction; the other providers get JSON mode plus one
    corrective retry on malformed output.

    Each call has a time limit (calls.py): the role's (`role`, else `kind`),
    or `timeout` when the caller names one, never past `deadline`. A call
    that gets no answer is billed as an estimate (an unpriced no_result
    row), tried once more on the same model after a short pause, and then
    raises OneShotTimeout.

    `host` is the caller's dependencies (host.py) for this call; the
    installed one when None.

    Opt in per caller (off, the request is byte for
    byte what it was, so this app's calls do not change):
    `provider_schema` sends `schema` (in the portable form, portable.py) in
    each provider's own way: Anthropic's structured output gets the copy
    with the bounds it refuses moved into descriptions, Gemini gets it as
    generationConfig.responseJsonSchema, DeepSeek keeps JSON mode and the
    schema text. `cache_ttl` ("5m" or "1h") marks Anthropic's system prompt
    for caching with that lifetime (caching needs it there; the other two
    cache on their own)."""
    if cache_ttl not in (None, "5m", "1h"):
        raise ValueError(f"cache_ttl is 5m or 1h, not {cache_ttl!r}")
    opts = {"provider_schema": provider_schema, "cache_ttl": cache_ttl} if (provider_schema or cache_ttl) else {}
    with using(host):
        return _complete(choice, system, user, max_tokens=max_tokens, timeout=timeout, schema=schema,
                         thinking=thinking, kind=kind, role=role, deadline=deadline, opts=opts)


def _complete(choice: Choice, system: str, user: str, *, max_tokens: int, timeout: float | None,
              schema: dict[str, Any] | None, thinking: bool, kind: str, role: str | None,
              deadline: calls.Deadline | None, opts: dict[str, Any]) -> tuple[dict[str, Any], list[LedgerRow]]:
    rows: list[LedgerRow] = []
    table = prices.table()
    base = calls.seconds_for(role or kind, timeout)
    if choice.provider == "deepseek" and thinking and calls.env_override(role or kind) is None:
        # reasoning before the answer: DeepSeek needs its time (see _openai_compat)
        base = max(base, 300.0)

    def once(prompt: str) -> dict[str, Any]:
        timed_out: calls.CallTimeout | None = None
        for attempt in range(2):
            shutdown.checkpoint()  # the worker is stopping: make no new call
            if deadline is not None and not deadline.allows():
                break
            seconds = deadline.cap(base) if deadline is not None else base
            called_at = datetime.now(timezone.utc)

            def record(usage: dict[str, Any], request_id: str | None) -> None:
                row = price_call(choice.provider, choice.model, usage, called_at, table)
                row.kind, row.turn, row.request_id = kind, len(rows) + 1, request_id
                rows.append(row)
                emit_row(row)  # in cost_ledger now when the caller opened a sink

            try:
                text, usage, request_id = _complete_once(choice, system, prompt, max_tokens, seconds, schema, thinking, **opts)
            except calls.CallTimeout as exc:
                timed_out = exc
                row = timeout_row(choice.provider, choice.model, called_at, exc.plain(),
                                  prompt_chars=len(system) + len(prompt), max_output=max_tokens, table=table)
                row.kind, row.turn = kind, len(rows) + 1
                rows.append(row)
                emit_row(row)
                print(f"oneshot: {choice.provider}/{choice.model} {exc.plain()} (attempt {attempt + 1})", flush=True)
                if attempt == 0 and (deadline is None or deadline.allows(calls.MIN_ATTEMPT_SECONDS + calls.backoff_seconds())):
                    calls.sleep_backoff(deadline)
                    continue
                break
            except OneShotError as exc:
                if exc.usage is not None:
                    record(exc.usage, exc.request_id)
                exc.rows = rows
                raise
            record(usage, request_id)
            return _extract_json(text)
        tries = len([r for r in rows if r.usage_raw.get("timed_out")])
        if timed_out is None:  # the deadline left no time for a call at all
            timed_out = calls.CallTimeout(base, choice.provider, choice.model)
        timed_out.tries = max(tries, 1)
        raise OneShotTimeout(timed_out.plain(), rows)

    try:
        try:
            return once(user), rows
        except (OneShotError, json.JSONDecodeError) as exc:
            if isinstance(exc, OneShotError) and "no JSON object" not in str(exc):
                raise
            corrective = user + "\n\nYour previous reply was not a single valid JSON object. Reply with only the JSON object: no prose, no code fence, every string properly escaped."
            return once(corrective), rows
    except (OneShotError, json.JSONDecodeError) as exc:
        exc.rows = rows  # type: ignore[union-attr]
        raise


# Where each provider's single shot goes; tests point these at a fake server.
ENDPOINTS = {
    "anthropic": "https://api.anthropic.com/v1/messages",
    "deepseek": "https://api.deepseek.com/chat/completions",
    "google": "https://generativelanguage.googleapis.com/v1beta/models/{model}:generateContent",
}


def _complete_once(choice: Choice, system: str, user: str, max_tokens: int, timeout: float,
                   schema: dict[str, Any] | None = None, thinking: bool = False, *,
                   provider_schema: bool = False, cache_ttl: str | None = None) -> tuple[str, dict[str, Any], str | None]:
    """One HTTP call. Returns (text, the provider's usage object, request id);
    parsing is the caller's, so a malformed answer still yields its usage.
    A service the operator turned off raises live.ProviderOff before any
    request is built."""
    live = current().need("live")
    live.guard(choice.provider)
    if schema and choice.provider != "anthropic":
        # Only Anthropic enforces a schema natively; DeepSeek's json_object mode and Gemini's JSON mode do not, so
        # without this the model guesses field names (11 Oct 2026: a final review on V4 Pro left out every
        # scenario's assumption and the risks list twice, and the deep dive failed).
        user = user + "\n\nReturn one JSON object that validates against this JSON Schema, with every required field present:\n" + \
            json.dumps(schema, separators=(",", ":"))
    if choice.provider == "anthropic":
        if provider_schema or cache_ttl:
            from .portable import for_provider
            sent = for_provider(schema, "anthropic") if (schema and provider_schema) else schema
            return _anthropic(choice.model, system, user, max_tokens, timeout, sent, cache_ttl=cache_ttl)
        return _anthropic(choice.model, system, user, max_tokens, timeout, schema)
    if choice.provider == "deepseek":
        return _openai_compat(ENDPOINTS["deepseek"], SETTINGS.deepseek_api_key or "",
                              choice.model, system, user, max_tokens, timeout, thinking)
    if choice.provider == "google":
        if provider_schema and schema:
            from .portable import for_provider
            return _gemini(choice.model, system, user, max_tokens, timeout, schema=for_provider(schema, "google"))
        return _gemini(choice.model, system, user, max_tokens, timeout)
    raise OneShotError(f"no single-shot runner for provider {choice.provider}")


def _anthropic(model: str, system: str, user: str, max_tokens: int, timeout: float, schema: dict[str, Any] | None = None,
               *, cache_ttl: str | None = None):
    headers = {"x-api-key": SETTINGS.anthropic_api_key or "", "anthropic-version": "2023-06-01",
               "content-type": "application/json",
               **({"anthropic-workspace-id": SETTINGS.anthropic_workspace_id} if SETTINGS.anthropic_workspace_id else {})}
    body: dict[str, Any] = {"model": model, "max_tokens": max_tokens, "system": system,
                            "messages": [{"role": "user", "content": user}]}
    if cache_ttl:
        # an explicit breakpoint on the system prompt, the prefix every run
        # of a role shares; Anthropic caches nothing without one
        body["system"] = [{"type": "text", "text": system, "cache_control": {"type": "ephemeral", "ttl": cache_ttl}}]
    if schema:
        body["output_config"] = {"format": {"type": "json_schema", "schema": schema}}
    r = calls.post(ENDPOINTS["anthropic"], seconds=timeout, provider="anthropic", model=model, headers=headers, json=body)
    if r.status_code == 400 and schema and "output_config" in r.text:
        # the schema was refused by the structured-output validator; fall back to plain JSON parsing
        print(f"oneshot: structured output refused for {model}: {r.text[:200]}", flush=True)
        body.pop("output_config")
        r = calls.post(ENDPOINTS["anthropic"], seconds=timeout, provider="anthropic", model=model, headers=headers, json=body)
    if r.status_code >= 400:
        raise OneShotError(f"anthropic {r.status_code}: {r.text[:300]}")
    data = r.json()
    text = "".join(b.get("text", "") for b in data.get("content", []) if b.get("type") == "text")
    return text, data.get("usage") or {}, data.get("id")


def _openai_compat(url: str, key: str, model: str, system: str, user: str, max_tokens: int, timeout: float,
                   thinking: bool = False, provider: str | None = None):
    body: dict[str, Any] = {"model": model, "max_tokens": max_tokens, "temperature": 0,
                            "response_format": {"type": "json_object"},
                            "messages": [{"role": "system", "content": system}, {"role": "user", "content": user}]}
    provider = provider or ("deepseek" if "deepseek" in url else "")
    if provider == "deepseek":
        # DeepSeek thinks by default and the reasoning counts against
        # max_tokens, so a cheap classification call either gets thinking
        # turned off (fast, exact JSON) or, when the caller wants reasoning,
        # a budget large enough that the answer still fits after it.
        body["thinking"] = {"type": "enabled" if thinking else "disabled"}
        if thinking:
            body["max_tokens"] = max(max_tokens * 4, 24000)
    # JSON mode (DeepSeek's, and the compatible endpoints') refuses a prompt
    # that never says "json": on 9 Oct 2026 three Synthesis calls died on it.
    from .loops.finalize import ensure_json_word
    ensure_json_word(body["messages"])
    r = calls.post(url, seconds=timeout, provider=provider, model=model,
                   headers={"Authorization": f"Bearer {key}", "content-type": "application/json"}, json=body)
    if r.status_code >= 400:
        host = "api.deepseek.com" if provider == "deepseek" else url.split('/')[2]
        raise OneShotError(f"{host} {r.status_code}: {r.text[:300]}")
    data = r.json()
    choice0 = data["choices"][0]
    text = choice0["message"].get("content") or ""
    if not text.strip() and choice0.get("finish_reason") == "length":
        raise OneShotError("model ran out of tokens while reasoning; no answer produced",
                           usage=data.get("usage") or {}, request_id=data.get("id"))
    return text, data.get("usage") or {}, data.get("id")


# Gemini counts its thinking against maxOutputTokens, so a final review
# moved to Gemini by the fallback (8000 tokens asked) could think its whole
# allowance away and answer nothing. The limit is the answer's plus room to
# think; only the tokens used are billed.
GEMINI_THINK_FACTOR = 3
GEMINI_MAX_OUTPUT = 65536
GEMINI_THINKING = os.environ.get("MANDATE_GEMINI_THINKING", "low").strip().lower()


def _gemini(model: str, system: str, user: str, max_tokens: int, timeout: float, *, schema: dict[str, Any] | None = None):
    generation: dict[str, Any] = {"temperature": 0, "maxOutputTokens": min(GEMINI_MAX_OUTPUT, max_tokens * GEMINI_THINK_FACTOR),
                                  "responseMimeType": "application/json"}
    if schema:
        # opt in (provider_schema): constrained decoding to the schema
        generation["responseJsonSchema"] = schema
    if GEMINI_THINKING:
        # thinking is billed as output: a final review thinks at a low level
        generation["thinkingConfig"] = {"thinkingLevel": GEMINI_THINKING}
    r = _gemini_post(model, system, user, generation, timeout)
    if r.status_code == 400 and "thinking" in r.text.lower() and "thinkingConfig" in generation:
        generation.pop("thinkingConfig")  # a model that takes no level answers as before
        r = _gemini_post(model, system, user, generation, timeout)
    if r.status_code >= 400:
        raise OneShotError(f"gemini {r.status_code}: {r.text[:300]}")
    return _gemini_answer(r)


def _gemini_post(model: str, system: str, user: str, generation: dict[str, Any], timeout: float):
    return calls.post(
        ENDPOINTS["google"].format(model=model), seconds=timeout, provider="google", model=model,
        headers={"x-goog-api-key": SETTINGS.gemini_api_key or "", "content-type": "application/json"},
        json={"systemInstruction": {"parts": [{"text": system}]},
              "contents": [{"role": "user", "parts": [{"text": user}]}],
              "generationConfig": generation},
    )


def _gemini_answer(r):
    data = r.json()
    cand = (data.get("candidates") or [{}])[0]
    parts = (cand.get("content") or {}).get("parts", [])
    text = "".join(p.get("text", "") for p in parts if not p.get("thought"))
    if not text.strip() and cand.get("finishReason") == "MAX_TOKENS":
        raise OneShotError("model ran out of tokens while reasoning; no answer produced",
                           usage=data.get("usageMetadata") or {}, request_id=data.get("responseId"))
    return text, data.get("usageMetadata") or {}, data.get("responseId")
