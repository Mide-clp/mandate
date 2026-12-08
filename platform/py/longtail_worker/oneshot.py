"""Single-shot model calls for the classify, extract and compile task classes.

The calls go through the model policy of the user, on any provider with a
mounted key. One HTTP call, JSON out, and the caller validates it."""
from __future__ import annotations

import json
import re
from datetime import datetime, timezone
from typing import Any

import httpx  # noqa: F401  (the calls go through calls.post; tests patch oneshot.httpx.post)

from . import calls, prices
from .host import Host, Ref, current, using
from .loops import LedgerRow, emit_row, price_call, timeout_row
from .models import Choice

# The settings (API keys) and shutdown of the caller, read at call time (host.py).
SETTINGS = Ref("settings")
shutdown = Ref("shutdown")


class OneShotError(Exception):
    """A failed single shot. `rows` holds the ledger rows of the responses
    that arrived (a malformed answer is still billed)."""

    def __init__(self, message: str, rows: list[LedgerRow] | None = None, *,
                 usage: dict[str, Any] | None = None, request_id: str | None = None):
        super().__init__(message)
        self.rows: list[LedgerRow] = rows or []
        # Set when the provider answered (and billed), but the answer is not usable.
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
    """The call got no answer within its limit, two times (or one time, with
    no time left for a second try). It uses the words of calls.CallTimeout,
    which count as an outage. Thus the existing fallback of the caller applies."""


def complete(choice: Choice, system: str, user: str, *, max_tokens: int = 1200, timeout: float | None = None,
             schema: dict[str, Any] | None = None, thinking: bool = False,
             kind: str = "other", role: str | None = None,
             deadline: calls.Deadline | None = None, host: Host | None = None,
             provider_schema: bool = False, cache_ttl: str | None = None) -> tuple[dict[str, Any], list[LedgerRow]]:
    """Returns (parsed JSON, ledger rows).

    There is one row for each provider response, priced at the start of the
    request and tagged with `kind` (scout or synthesis). With a schema, Claude
    gets a request for structured output, so the JSON is valid by
    construction. The other providers get JSON mode plus one corrective retry
    on malformed output.

    Each call has a time limit (calls.py): the limit of the role (`role`, else
    `kind`), or `timeout` when the caller gives one, never past `deadline`. A
    call that gets no answer is billed as an estimate (an unpriced no_result
    row). It is tried one more time on the same model after a short pause.
    Then it raises OneShotTimeout.

    `host` is the dependencies of the caller (host.py) for this call. None
    uses the installed host.

    Opt in for each caller (when off, the request is the same byte for byte):
    `provider_schema` sends `schema` (in the portable form, portable.py) in
    the way of each provider. The structured output of Anthropic gets the copy
    where the bounds that it refuses are moved into descriptions. Gemini gets
    it as generationConfig.responseJsonSchema. DeepSeek keeps JSON mode and the
    schema text. `cache_ttl` ("5m" or "1h") marks the system prompt of
    Anthropic for caching with that lifetime. Caching needs the mark there.
    The other two providers cache on their own."""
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
        # Reasoning before the answer: DeepSeek needs time for it (see _openai_compat).
        base = max(base, 300.0)

    def once(prompt: str) -> dict[str, Any]:
        timed_out: calls.CallTimeout | None = None
        for attempt in range(2):
            shutdown.checkpoint()  # The worker is stopping: make no new call.
            if deadline is not None and not deadline.allows():
                break
            seconds = deadline.cap(base) if deadline is not None else base
            called_at = datetime.now(timezone.utc)

            def record(usage: dict[str, Any], request_id: str | None) -> None:
                row = price_call(choice.provider, choice.model, usage, called_at, table)
                row.kind, row.turn, row.request_id = kind, len(rows) + 1, request_id
                rows.append(row)
                emit_row(row)  # In cost_ledger now, when the caller opened a sink.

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
        if timed_out is None:  # The deadline left no time for a call.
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


# The target of the single shot of each provider. Tests point these at a fake server.
ENDPOINTS = {
    "anthropic": "https://api.anthropic.com/v1/messages",
    "deepseek": "https://api.deepseek.com/chat/completions",
    "google": "https://generativelanguage.googleapis.com/v1beta/models/{model}:generateContent",
}


def _complete_once(choice: Choice, system: str, user: str, max_tokens: int, timeout: float,
                   schema: dict[str, Any] | None = None, thinking: bool = False, *,
                   provider_schema: bool = False, cache_ttl: str | None = None) -> tuple[str, dict[str, Any], str | None]:
    """One HTTP call. Returns (text, the usage object of the provider, request
    id). The caller parses the text, so a malformed answer still gives its
    usage. A service that the operator turned off raises live.ProviderOff
    before a request is built."""
    live = current().need("live")
    live.guard(choice.provider)
    if schema and choice.provider != "anthropic":
        # Only Anthropic enforces a schema natively. The json_object mode of DeepSeek and the JSON mode of Gemini do not.
        # Without this, the model guesses field names. A missing required field fails the deep dive.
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
        # An explicit breakpoint on the system prompt, the prefix that each run
        # of a role shares. Without one, Anthropic caches nothing.
        body["system"] = [{"type": "text", "text": system, "cache_control": {"type": "ephemeral", "ttl": cache_ttl}}]
    if schema:
        body["output_config"] = {"format": {"type": "json_schema", "schema": schema}}
    r = calls.post(ENDPOINTS["anthropic"], seconds=timeout, provider="anthropic", model=model, headers=headers, json=body)
    if r.status_code == 400 and schema and "output_config" in r.text:
        # The structured-output validator refused the schema. Use plain JSON parsing.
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
        # DeepSeek thinks by default, and the reasoning counts against
        # max_tokens. Thus a cheap classification call gets thinking turned off
        # (fast, exact JSON). When the caller wants reasoning, it gets a budget
        # that is large enough to hold the answer after the reasoning.
        body["thinking"] = {"type": "enabled" if thinking else "disabled"}
        if thinking:
            body["max_tokens"] = max(max_tokens * 4, 24000)
    # JSON mode (of DeepSeek and of the compatible endpoints) refuses a prompt
    # that never says "json".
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


# Gemini counts its thinking against maxOutputTokens. Thus a final review that
# the fallback moves to Gemini (8000 tokens requested) can use all its tokens
# to think and give no answer. The limit is the answer plus space to think.
# Only the used tokens are billed.
GEMINI_THINK_FACTOR = 3
GEMINI_MAX_OUTPUT = 65536


def _gemini(model: str, system: str, user: str, max_tokens: int, timeout: float, *, schema: dict[str, Any] | None = None):
    generation: dict[str, Any] = {"temperature": 0, "maxOutputTokens": min(GEMINI_MAX_OUTPUT, max_tokens * GEMINI_THINK_FACTOR),
                                  "responseMimeType": "application/json"}
    if schema:
        # Opt in (provider_schema): constrained decoding to the schema.
        generation["responseJsonSchema"] = schema
    r = calls.post(
        ENDPOINTS["google"].format(model=model), seconds=timeout, provider="google", model=model,
        headers={"x-goog-api-key": SETTINGS.gemini_api_key or "", "content-type": "application/json"},
        json={"systemInstruction": {"parts": [{"text": system}]},
              "contents": [{"role": "user", "parts": [{"text": user}]}],
              "generationConfig": generation},
    )
    if r.status_code >= 400:
        raise OneShotError(f"gemini {r.status_code}: {r.text[:300]}")
    data = r.json()
    cand = (data.get("candidates") or [{}])[0]
    parts = (cand.get("content") or {}).get("parts", [])
    text = "".join(p.get("text", "") for p in parts if not p.get("thought"))
    if not text.strip() and cand.get("finishReason") == "MAX_TOKENS":
        raise OneShotError("model ran out of tokens while reasoning; no answer produced",
                           usage=data.get("usageMetadata") or {}, request_id=data.get("responseId"))
    return text, data.get("usageMetadata") or {}, data.get("responseId")
