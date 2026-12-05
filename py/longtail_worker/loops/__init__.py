"""Loops run one agent role to a validated structured output. Two loops exist:
the Claude Agent SDK session and the native tool loop over OpenAI-style
function calling (DeepSeek, and Gemini through its compatible endpoint).

This module also prices calls: `price_call` turns one provider response's
usage object into a ledger row, bucketed by the provider the policy chose
(never by sniffing field names) and priced once with the versioned table.
An unknown model or empty usage is an unpriced row with a reason, never a
fallback price: its cost stays null and an estimate rides beside it
(estimated_usd), so the budget still counts the call.

Rows are written when each call returns, not at the end of a run: a loop
inside `ledger_sink` hands every row to `emit_row`, which inserts it at
once, so a job that times out, is reaped or crashes keeps its spend."""
from __future__ import annotations

import contextvars
from contextlib import contextmanager
from dataclasses import dataclass, field
from datetime import datetime, timezone
from decimal import Decimal
from typing import Any

MILLION = Decimal(1_000_000)
PROVIDERS = ("anthropic", "deepseek", "google")

NO_USAGE = "no_usage"
NO_PRICE_ROW = "no_price_row"
UNKNOWN_PROVIDER = "unknown_provider"
SDK_ESTIMATE_ONLY = "sdk_estimate_only"
NO_RESULT = "no_result"

# The nominal call an estimate assumes when there is no usage at all.
NOMINAL_INPUT_TOKENS = 20_000
NOMINAL_OUTPUT_TOKENS = 2_000
FALLBACK_ESTIMATE_USD = Decimal("0.05")


@dataclass
class LedgerRow:
    provider: str
    model: str
    called_at: datetime
    usage_raw: dict[str, Any]
    kind: str = "other"
    turn: int = 1
    request_id: str | None = None
    run_id: str | None = None
    bundle_id: str | None = None
    subject_id: str | None = None
    job_id: str | None = None
    uncached_input: int | None = None
    cache_write_5m: int | None = None
    cache_write_1h: int | None = None
    cache_read: int | None = None
    output: int | None = None
    thoughts: int | None = None
    web_searches: int | None = None
    rate_tier: str | None = None
    price_table_version: str | None = None
    cost_uncached_input: Decimal | None = None
    cost_cache_write: Decimal | None = None
    cost_cache_read: Decimal | None = None
    cost_output: Decimal | None = None
    cost_tools: Decimal | None = None
    cost_usd: Decimal | None = None
    unpriced_reason: str | None = None
    estimated_usd: Decimal | None = None
    ledger_id: int | None = None   # set once the row is in cost_ledger

    def money(self) -> dict[str, str | None]:
        """The cost columns as 8-digit strings, the only form that crosses a wire."""
        return {k: (format(v, ".8f") if v is not None else None) for k, v in (
            ("cost_uncached_input", self.cost_uncached_input), ("cost_cache_write", self.cost_cache_write),
            ("cost_cache_read", self.cost_cache_read), ("cost_output", self.cost_output),
            ("cost_tools", self.cost_tools), ("cost_usd", self.cost_usd))}


@dataclass
class LoopResult:
    output: dict[str, Any] | None
    turns: int
    error: str | None = None
    rows: list[LedgerRow] = field(default_factory=list)
    # output was built from the role's evidence after the session stopped
    # short of a final answer (flagged partial in the output itself)
    partial: bool = False
    # the session was stopped from outside (kill switch, a service turned
    # off, the provider out of credit or failing): no more calls were made,
    # the role counts as failed even when a partial output was kept
    hard_stop: bool = False

    @property
    def ok(self) -> bool:
        """The role delivered a report the bundle may use."""
        return self.output is not None and not self.hard_stop

    @property
    def cost_usd(self) -> Decimal | None:
        priced = [r.cost_usd for r in self.rows if r.cost_usd is not None]
        return sum(priced, Decimal(0)) if priced else None

    @property
    def unpriced_calls(self) -> int:
        return len([r for r in self.rows if r.cost_usd is None])

    @property
    def counted_usd(self) -> Decimal:
        """What the budget counts: priced rows plus the estimates of the rest."""
        return counted(self.rows)


def call_rates(provider: str, model: str, called_at: datetime, table: dict[str, Any]) -> tuple[Decimal, Decimal, Decimal]:
    """(uncached input, cache read, output) USD per token for the tier a
    call made now would be billed at; the provider's dearest rates when the
    model has no price row, so a projection errs high."""
    price = find_price(table, provider, model, called_at)
    rates: dict[str, Any] | None = None
    if price is not None:
        tiers = price.get("tiers") or {}
        if provider == "deepseek":
            rates = tiers.get(deepseek_tier(called_at, table))
        else:
            rates = tiers.get("standard") or tiers.get("le_200k") or next(iter(tiers.values()), None)
    if rates is None:
        rates = _highest_rates(table, provider) or {}

    def per(k: str) -> Decimal:
        return Decimal(str(rates.get(k) or 0)) / MILLION
    unc = per("uncached_input")
    cache = per("cache_read") if rates.get("cache_read") is not None else unc
    return unc, cache, per("output")


def counted(rows: list[LedgerRow]) -> Decimal:
    return sum(((r.cost_usd if r.cost_usd is not None else (r.estimated_usd or Decimal(0))) for r in rows), Decimal(0))


def _num(usage: Any, *keys: str) -> int | None:
    cur = usage
    for k in keys:
        if not isinstance(cur, dict) or k not in cur or cur[k] is None:
            return None
        cur = cur[k]
    if isinstance(cur, bool) or not isinstance(cur, (int, float)):
        return None
    return int(cur)


def buckets(provider: str, usage: dict[str, Any], row: LedgerRow) -> None:
    """Split a usage object into the exclusive buckets of its provider. A
    bucket the provider does not report stays None, never 0."""
    if provider == "anthropic":
        row.uncached_input = _num(usage, "input_tokens")
        w5 = _num(usage, "cache_creation", "ephemeral_5m_input_tokens")
        row.cache_write_5m = w5 if w5 is not None else _num(usage, "cache_creation_input_tokens")
        row.cache_write_1h = _num(usage, "cache_creation", "ephemeral_1h_input_tokens")
        row.cache_read = _num(usage, "cache_read_input_tokens")
        row.output = _num(usage, "output_tokens")
        row.thoughts = None
        row.web_searches = _num(usage, "server_tool_use", "web_search_requests")
    elif provider == "deepseek":
        miss = _num(usage, "prompt_cache_miss_tokens")
        if miss is not None:
            row.uncached_input = miss
        else:
            prompt = _num(usage, "prompt_tokens")
            if prompt is not None:
                row.uncached_input = prompt - (_num(usage, "prompt_cache_hit_tokens") or 0)
        row.cache_read = _num(usage, "prompt_cache_hit_tokens")
        row.output = _num(usage, "completion_tokens")
    elif provider == "google":
        if "promptTokenCount" in usage:
            prompt = _num(usage, "promptTokenCount") or 0
            cached = _num(usage, "cachedContentTokenCount")
            row.uncached_input = prompt - (cached or 0)
            row.cache_read = cached
            thoughts = _num(usage, "thoughtsTokenCount")
            row.output = (_num(usage, "candidatesTokenCount") or 0) + (thoughts or 0)
            row.thoughts = thoughts
        else:
            prompt = _num(usage, "prompt_tokens") or 0
            cached = _num(usage, "prompt_tokens_details", "cached_tokens")
            row.uncached_input = prompt - (cached or 0)
            row.cache_read = cached
            row.output = _num(usage, "completion_tokens")
            row.thoughts = _num(usage, "completion_tokens_details", "reasoning_tokens")
            # Gemini's compatible endpoint (the native research loop) may
            # leave its thinking out of completion_tokens while counting it
            # in total_tokens; thinking is billed as output, so the gap is
            # counted as output too and named as thoughts.
            total = _num(usage, "total_tokens")
            if total is not None and row.output is not None and total > prompt + row.output:
                gap = total - prompt - row.output
                row.output += gap
                row.thoughts = max(row.thoughts or 0, gap)


def deepseek_tier(called_at: datetime, table: dict[str, Any]) -> str:
    """Peak Monday to Friday in 01:00 to 03:59 and 06:00 to 09:59 UTC, unless
    the UTC date is a listed holiday; everything else is off_peak."""
    t = called_at.astimezone(timezone.utc)
    if t.weekday() >= 5:
        return "off_peak"
    if t.strftime("%Y-%m-%d") in (table.get("deepseek_holidays") or []):
        return "off_peak"
    return "peak" if (1 <= t.hour <= 3) or (6 <= t.hour <= 9) else "off_peak"


def find_price(table: dict[str, Any], provider: str, model: str, at: datetime | None = None) -> dict[str, Any] | None:
    """The model's price row in force at `at` (now when None): the latest
    of the table's scheduled rows that has started, else its row in models
    (platform/go/ledger FindAt, the same rule)."""
    when = (at or datetime.now(timezone.utc))
    if when.tzinfo is None:
        when = when.replace(tzinfo=timezone.utc)
    best: dict[str, Any] | None = None
    best_from: datetime | None = None
    for s in table.get("scheduled") or []:
        if s.get("model") != model or s.get("provider") != provider:
            continue
        start = datetime.fromisoformat(str(s["effective_from"]).replace("Z", "+00:00"))
        if start <= when and (best_from is None or start > best_from):
            best, best_from = s, start
    if best is not None:
        return best
    for m in table.get("models", []):
        if m.get("model") == model and m.get("provider") == provider:
            return m
    return None


def rate_tier(provider: str, price: dict[str, Any], row: LedgerRow, called_at: datetime, table: dict[str, Any],
              usage: dict[str, Any]) -> str:
    tiers = price.get("tiers") or {}
    if provider == "anthropic":
        total_in = (row.uncached_input or 0) + (row.cache_write_5m or 0) + (row.cache_write_1h or 0) + (row.cache_read or 0)
        return "long" if "long" in tiers and total_in > 100_000 else "standard"
    if provider == "deepseek":
        return deepseek_tier(called_at, table)
    if provider == "google":
        prompt = _num(usage, "promptTokenCount")
        if prompt is None:
            prompt = _num(usage, "prompt_tokens") or 0
        return "gt_200k" if "gt_200k" in tiers and prompt > 200_000 else "le_200k"
    return "standard"


def _per_million(tokens: int | None, price: str | None) -> Decimal | None:
    if tokens is None or price is None:
        return None
    return Decimal(tokens) * Decimal(price) / MILLION


def price_call(provider: str, model: str, usage: dict[str, Any] | None, called_at: datetime,
               table: dict[str, Any]) -> LedgerRow:
    """One ledger row for one provider response. Nothing is rounded: every
    figure is a Decimal carried to the database as numeric(14,8)."""
    if called_at.tzinfo is None:
        called_at = called_at.replace(tzinfo=timezone.utc)
    row = LedgerRow(provider=provider, model=model, called_at=called_at.astimezone(timezone.utc),
                    usage_raw=dict(usage) if usage else {})
    if provider not in PROVIDERS:
        row.unpriced_reason = UNKNOWN_PROVIDER
        return estimate(row, table)
    if not usage:
        row.unpriced_reason = NO_USAGE
        return estimate(row, table)
    buckets(provider, usage, row)
    price = find_price(table, provider, model, row.called_at)
    if price is None:
        row.unpriced_reason = NO_PRICE_ROW
        return estimate(row, table)
    tier = rate_tier(provider, price, row, called_at, table, usage)
    rates = (price.get("tiers") or {}).get(tier)
    if rates is None:
        row.unpriced_reason = NO_PRICE_ROW
        return estimate(row, table)
    row.rate_tier = tier
    row.price_table_version = table["version"]
    row.cost_uncached_input = _per_million(row.uncached_input, rates.get("uncached_input"))
    w5 = _per_million(row.cache_write_5m, rates.get("cache_write_5m"))
    w1 = _per_million(row.cache_write_1h, rates.get("cache_write_1h"))
    if w5 is not None or w1 is not None:
        row.cost_cache_write = (w5 or Decimal(0)) + (w1 or Decimal(0))
    row.cost_cache_read = _per_million(row.cache_read, rates.get("cache_read"))
    row.cost_output = _per_million(row.output, rates.get("output"))
    per_1000 = price.get("web_search_usd_per_1000")
    if row.web_searches is not None and per_1000 is not None:
        row.cost_tools = Decimal(row.web_searches) * Decimal(per_1000) / Decimal(1000)
    row.cost_usd = sum((c for c in (row.cost_uncached_input, row.cost_cache_write, row.cost_cache_read,
                                    row.cost_output, row.cost_tools) if c is not None), Decimal(0))
    row.unpriced_reason = None
    return row


def _highest_rates(table: dict[str, Any], provider: str) -> dict[str, Any] | None:
    """The dearest input and output rates the table lists for a provider:
    an estimate errs high, never low."""
    best: dict[str, Any] | None = None
    for m in table.get("models", []):
        if m.get("provider") != provider:
            continue
        for rates in (m.get("tiers") or {}).values():
            if not rates:
                continue
            if best is None or Decimal(str(rates.get("output") or 0)) > Decimal(str(best.get("output") or 0)):
                best = rates
    return best


def estimate(row: LedgerRow, table: dict[str, Any]) -> LedgerRow:
    """Fill estimated_usd on an unpriced row: its own tokens at the
    provider's dearest listed rates, or a nominal call when there are no
    tokens, or a flat figure when the provider has no rates at all. The cost
    stays null and the reason stays, so the row is still flagged."""
    if row.cost_usd is not None:
        return row
    rates = _highest_rates(table, row.provider)
    if rates is None:
        row.estimated_usd = FALLBACK_ESTIMATE_USD
        return row
    inp = sum(v or 0 for v in (row.uncached_input, row.cache_write_5m, row.cache_write_1h, row.cache_read))
    out = (row.output or 0)
    if inp == 0 and out == 0:
        inp, out = NOMINAL_INPUT_TOKENS, NOMINAL_OUTPUT_TOKENS
    row.estimated_usd = (Decimal(inp) * Decimal(str(rates.get("uncached_input") or 0))
                         + Decimal(out) * Decimal(str(rates.get("output") or 0))) / MILLION
    if row.estimated_usd == 0:
        row.estimated_usd = FALLBACK_ESTIMATE_USD
    return row


def sdk_estimate_row(provider: str, model: str, called_at: datetime, total_cost_usd: float | None,
                     turns: int | None, table: dict[str, Any] | None = None) -> LedgerRow:
    """The row for an SDK session that returned no usage: the SDK's local
    list-price estimate is kept in usage_raw for the hover and is the row's
    estimate, never its cost."""
    if called_at.tzinfo is None:
        called_at = called_at.replace(tzinfo=timezone.utc)
    row = LedgerRow(provider=provider, model=model, called_at=called_at.astimezone(timezone.utc),
                    usage_raw={"sdk_total_cost_usd": total_cost_usd, "num_turns": turns,
                               "note": "SDK estimate only, usage not captured"},
                    turn=turns or 1, unpriced_reason=SDK_ESTIMATE_ONLY)
    if total_cost_usd:
        row.estimated_usd = Decimal(str(total_cost_usd))
        return row
    return estimate(row, table or {})


def no_result_row(provider: str, model: str, called_at: datetime, note: str,
                  table: dict[str, Any] | None = None) -> LedgerRow:
    """The row for a session that ended with no usage at all (a time limit,
    a crash): the call was made and may have billed, so it is counted at an
    estimate."""
    if called_at.tzinfo is None:
        called_at = called_at.replace(tzinfo=timezone.utc)
    row = LedgerRow(provider=provider, model=model, called_at=called_at.astimezone(timezone.utc),
                    usage_raw={"note": note}, unpriced_reason=NO_RESULT)
    return estimate(row, table or {})


def timeout_row(provider: str, model: str, called_at: datetime, note: str, *, prompt_chars: int = 0,
                max_output: int = 0, table: dict[str, Any] | None = None) -> LedgerRow:
    """The row for a call that got no answer within its limit (calls.py):
    nothing came back, but the provider may have billed what it read and
    began to write, so it is unpriced (no_result) and counted at an
    estimate: the prompt at about 3.5 characters a token plus `max_output`
    at the model's own rates (the provider's dearest when the model has no
    price row). With neither size known it is the nominal call."""
    if called_at.tzinfo is None:
        called_at = called_at.replace(tzinfo=timezone.utc)
    table = table or {}
    row = LedgerRow(provider=provider, model=model, called_at=called_at.astimezone(timezone.utc),
                    usage_raw={"note": note, "timed_out": True}, unpriced_reason=NO_RESULT)
    if prompt_chars <= 0 and max_output <= 0:
        return estimate(row, table)
    unc, _, out = call_rates(provider, model, row.called_at, table)
    est = Decimal(int(prompt_chars / 3.5)) * unc + Decimal(max_output) * out
    row.estimated_usd = est if est > 0 else FALLBACK_ESTIMATE_USD
    return row


# --- writing rows as calls return ---

@dataclass
class _Sink:
    conn: Any
    run_id: str
    kind: str
    write: Any = None   # callable(conn, run_id, row); None is the host's


_SINK: contextvars.ContextVar[_Sink | None] = contextvars.ContextVar("ledger_sink", default=None)


@contextmanager
def ledger_sink(conn, run_id: str, kind: str = "other", write=None):
    """Inside this block every row handed to emit_row is inserted into
    cost_ledger at once, tagged with the run and `kind`. Context local, so
    the researchers running side by side each write to their own run.
    `write(conn, run_id, row)` is where a row goes: the caller's own, else
    the host's ledger_writer, else its db.write_ledger_row_now."""
    token = _SINK.set(_Sink(conn, run_id, kind, write))
    try:
        yield
    finally:
        _SINK.reset(token)


def emit_row(row: LedgerRow) -> LedgerRow:
    """Write one row now when a sink is open; otherwise leave it for
    finish_run. Never raises: a failed write leaves the row unwritten and
    finish_run writes it."""
    sink = _SINK.get()
    if sink is None or row.ledger_id is not None:
        return row
    if row.kind == "other" and sink.kind:
        row.kind = sink.kind
    try:
        write = sink.write
        if write is None:
            from ..host import current
            h = current()
            write = h.ledger_writer or h.need("db").write_ledger_row_now
        write(sink.conn, sink.run_id, row)
    except Exception as exc:  # the row stays in memory and finish_run retries it
        print(f"ledger: write at call time failed ({type(exc).__name__}: {exc}); kept for the run's close", flush=True)
    return row


def _model_usage_as_messages(entry: dict[str, Any]) -> dict[str, Any]:
    """The SDK's per-model modelUsage entry (camelCase, passed through from
    the CLI) in the Messages usage shape the anthropic buckets read."""
    out: dict[str, Any] = {}
    for src, dst in (("inputTokens", "input_tokens"), ("outputTokens", "output_tokens"),
                     ("cacheReadInputTokens", "cache_read_input_tokens"),
                     ("cacheCreationInputTokens", "cache_creation_input_tokens")):
        if entry.get(src) is not None:
            out[dst] = entry[src]
    if entry.get("webSearchRequests") is not None:
        out["server_tool_use"] = {"web_search_requests": entry["webSearchRequests"]}
    return out


def sdk_rows(model: str, result: Any, called_at: datetime, table: dict[str, Any]) -> list[LedgerRow]:
    """Ledger rows for one Claude Agent SDK session, from its ResultMessage:
    one row per model in model_usage when the SDK reports it (side calls on
    another model get their own price row), else one row from the aggregate
    usage, else one sdk_estimate_only row. total_cost_usd is never a cost."""
    if result is None:
        return []
    total = getattr(result, "total_cost_usd", None)
    turns = getattr(result, "num_turns", None)
    per_model = getattr(result, "model_usage", None) or {}
    rows: list[LedgerRow] = []
    if isinstance(per_model, dict) and per_model:
        for name, entry in per_model.items():
            if not isinstance(entry, dict):
                continue
            row = price_call("anthropic", name, _model_usage_as_messages(entry), called_at, table)
            row.usage_raw = {"modelUsage": {name: entry}}
            rows.append(row)
        if rows:
            return rows
    usage = getattr(result, "usage", None)
    if isinstance(usage, dict) and usage:
        return [price_call("anthropic", model, usage, called_at, table)]
    return [sdk_estimate_row("anthropic", model, called_at, total, turns, table)]


def tag(rows: list[LedgerRow], kind: str) -> list[LedgerRow]:
    """Set the kind on rows not yet written (a written row already carries
    its sink's kind)."""
    for r in rows:
        if r.ledger_id is None:
            r.kind = kind
    return rows
