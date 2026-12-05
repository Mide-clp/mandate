"""price_call against the acceptance fixture: each usage object prices to a
known 8-digit Decimal under table 2026-10-09.1; an unknown model and empty
usage are unpriced with a reason. The same seven files are priced by the Go
core's tests (platform/go/ledger/testdata/usage)."""
from __future__ import annotations

import json
from datetime import datetime, timezone
from decimal import Decimal
from pathlib import Path
from types import SimpleNamespace

import pytest

from worker import prices
from worker.loops import (NO_PRICE_ROW, NO_USAGE, SDK_ESTIMATE_ONLY, UNKNOWN_PROVIDER, LoopResult, price_call,
                          sdk_rows)

FIXTURES = Path(__file__).resolve().parent / "testinputs" / "usage"
TABLE = prices.load_version("2026-10-09.1")


def _when(s: str) -> datetime:
    return datetime.fromisoformat(s.replace("Z", "+00:00"))


def _fixtures():
    return sorted(FIXTURES.glob("*.json"))


def test_seven_fixtures_present():
    assert [p.name for p in _fixtures()] == sorted([
        "anthropic_sonnet.json", "deepseek_peak.json", "deepseek_offpeak.json", "google_native.json",
        "anthropic_haiku_long.json", "unknown_model.json", "empty_usage.json"])


@pytest.mark.parametrize("path", _fixtures(), ids=lambda p: p.stem)
def test_fixture_prices_exactly(path: Path):
    fx = json.loads(path.read_text())
    row = price_call(fx["provider"], fx["model"], fx["usage"], _when(fx["called_at"]), TABLE)
    want = fx["expect"]
    if want["cost_usd"] is None:
        assert row.cost_usd is None
        assert row.unpriced_reason == want["unpriced_reason"]
        assert row.price_table_version is None
        return
    assert isinstance(row.cost_usd, Decimal)
    assert format(row.cost_usd, ".8f") == want["cost_usd"]
    assert row.unpriced_reason is None
    assert row.price_table_version == "2026-10-09.1"
    assert row.rate_tier == want["rate_tier"]
    if "thoughts" in want:
        assert row.thoughts == want["thoughts"]
    assert row.usage_raw == fx["usage"]


def test_five_priced_fixtures_sum_to_home_figure():
    total = Decimal(0)
    for path in _fixtures():
        fx = json.loads(path.read_text())
        row = price_call(fx["provider"], fx["model"], fx["usage"], _when(fx["called_at"]), TABLE)
        total += row.cost_usd or 0
    assert format(total, ".8f") == "0.19140000"


def test_worked_example_buckets():
    fx = json.loads((FIXTURES / "deepseek_peak.json").read_text())
    row = price_call("deepseek", "deepseek-v4-pro", fx["usage"], _when(fx["called_at"]), TABLE)
    assert (row.uncached_input, row.cache_read, row.output) == (12000, 40000, 2500)
    assert row.cache_write_5m is None and row.thoughts is None and row.web_searches is None
    m = row.money()
    assert (m["cost_uncached_input"], m["cost_cache_read"], m["cost_output"], m["cost_usd"]) == \
        ("0.01584000", "0.00176000", "0.00990000", "0.02750000")


def test_no_sonnet_fallback_and_unknown_provider():
    usage = {"input_tokens": 1000, "output_tokens": 10}
    row = price_call("anthropic", "claude-unknown-1", usage, datetime.now(timezone.utc), TABLE)
    assert row.cost_usd is None and row.unpriced_reason == NO_PRICE_ROW
    row = price_call("openai", "gpt-x", usage, datetime.now(timezone.utc), TABLE)
    assert row.cost_usd is None and row.unpriced_reason == UNKNOWN_PROVIDER
    row = price_call("deepseek", "deepseek-v4-pro", None, datetime.now(timezone.utc), TABLE)
    assert row.unpriced_reason == NO_USAGE


def test_provider_decides_shape_not_field_names():
    # Gemini through the OpenAI-compatible endpoint looks like DeepSeek; the
    # provider from the policy choice keeps its cache and thought buckets.
    usage = {"prompt_tokens": 30000, "completion_tokens": 2000,
             "prompt_tokens_details": {"cached_tokens": 20000},
             "completion_tokens_details": {"reasoning_tokens": 1200}}
    row = price_call("google", "gemini-3.8-flash", usage, _when("2026-10-09T14:02:00Z"), TABLE)
    assert (row.uncached_input, row.cache_read, row.output, row.thoughts) == (10000, 20000, 2000, 1200)
    assert row.rate_tier == "le_200k"
    assert format(row.cost_usd, ".8f") == "0.01650000"


def test_deepseek_peak_windows_and_weekend():
    usage = {"prompt_cache_miss_tokens": 1_000_000}
    tier = lambda s: price_call("deepseek", "deepseek-v4-flash", usage, _when(s), TABLE).rate_tier  # noqa: E731
    assert tier("2026-10-13T01:00:00Z") == "peak"
    assert tier("2026-10-13T03:59:59Z") == "peak"
    assert tier("2026-10-13T04:00:00Z") == "off_peak"
    assert tier("2026-10-13T09:59:00Z") == "peak"
    assert tier("2026-10-13T10:00:00Z") == "off_peak"
    assert tier("2026-10-10T07:30:00Z") == "off_peak"  # Saturday
    off = price_call("deepseek", "deepseek-v4-flash", usage, _when("2026-10-13T12:00:00Z"), TABLE)
    assert format(off.cost_usd, ".8f") == "0.15000000"


def test_anthropic_cache_write_split():
    usage = {"input_tokens": 100, "output_tokens": 0, "cache_read_input_tokens": 0,
             "cache_creation_input_tokens": 3000,
             "cache_creation": {"ephemeral_5m_input_tokens": 1000, "ephemeral_1h_input_tokens": 2000}}
    row = price_call("anthropic", "claude-sonnet-5-5", usage, datetime.now(timezone.utc), TABLE)
    assert (row.cache_write_5m, row.cache_write_1h) == (1000, 2000)
    # 1000 * 2.50 + 2000 * 4.00 per million
    assert format(row.cost_cache_write, ".8f") == "0.01050000"


def test_loop_result_sums_priced_rows_only():
    fx = json.loads((FIXTURES / "anthropic_sonnet.json").read_text())
    priced = price_call("anthropic", "claude-sonnet-5-5", fx["usage"], _when(fx["called_at"]), TABLE)
    unpriced = price_call("anthropic", "claude-sonnet-9", fx["usage"], _when(fx["called_at"]), TABLE)
    res = LoopResult(None, 2, rows=[priced, unpriced])
    assert format(res.cost_usd, ".8f") == "0.05740000" and res.unpriced_calls == 1
    assert LoopResult(None, 1, rows=[unpriced]).cost_usd is None
    assert LoopResult(None, 0).cost_usd is None


def test_sdk_rows_never_take_total_cost():
    when = _when("2026-10-09T14:02:00Z")
    bare = SimpleNamespace(total_cost_usd=0.55, num_turns=7, usage=None, model_usage=None)
    [row] = sdk_rows("claude-sonnet-5-5", bare, when, TABLE)
    assert row.cost_usd is None and row.unpriced_reason == SDK_ESTIMATE_ONLY
    assert row.usage_raw["sdk_total_cost_usd"] == 0.55
    fx = json.loads((FIXTURES / "anthropic_sonnet.json").read_text())
    with_usage = SimpleNamespace(total_cost_usd=9.99, num_turns=3, usage=fx["usage"], model_usage=None)
    [row] = sdk_rows("claude-sonnet-5-5", with_usage, when, TABLE)
    assert format(row.cost_usd, ".8f") == "0.05740000"
    per_model = SimpleNamespace(total_cost_usd=9.99, num_turns=3, usage=fx["usage"], model_usage={
        "claude-sonnet-5-5": {"inputTokens": 9400, "outputTokens": 1100, "cacheReadInputTokens": 38000,
                              "cacheCreationInputTokens": 0, "webSearchRequests": 2, "costUSD": 9.0},
        "claude-haiku-5-5": {"inputTokens": 150000, "outputTokens": 500, "cacheReadInputTokens": 0,
                             "cacheCreationInputTokens": 0, "webSearchRequests": 0, "costUSD": 0.5}})
    rows = sdk_rows("claude-sonnet-5-5", per_model, when, TABLE)
    assert [format(r.cost_usd, ".8f") for r in rows] == ["0.05740000", "0.07625000"]
    assert rows[1].rate_tier == "long"
    assert sdk_rows("claude-sonnet-5-5", None, when, TABLE) == []


def test_embedded_table_matches_core_when_checked_out():
    core = Path(__file__).resolve().parents[2] / "platform" / "go" / "ledger" / "prices"
    if not core.is_dir():
        pytest.skip("platform tree not mounted (running inside the worker image)")
    for p in core.glob("*.json"):
        assert (Path(prices.__file__).parent / p.name).read_bytes() == p.read_bytes(), p.name
