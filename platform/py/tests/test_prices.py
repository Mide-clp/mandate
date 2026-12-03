"""The price tables: 2026-11-08.1 corrected Sonnet 5.5's cache read and
scheduled Gemini 3.8 Flash's 2027 rates; 2026-12-03.1 adds Gemini 3.1
Flash-Lite (checked on Google's pricing page on 3 Dec 2026)."""
from datetime import datetime, timezone
from decimal import Decimal

from harness_platform import prices
from harness_platform.loops import find_price, price_call


def test_the_newest_table_is_the_corrected_one():
    t = prices.embedded()
    assert t["version"] == "2026-12-03.1"
    assert find_price(t, "anthropic", "claude-sonnet-5-5")["tiers"]["standard"]["cache_read"] == "0.10"
    assert prices.load_version("2026-10-09.1")["version"] == "2026-10-09.1", "the old version stays readable"


def test_gemini_doubles_on_1_january_2027_and_not_before():
    t = prices.embedded()
    usage = {"promptTokenCount": 1_000_000, "candidatesTokenCount": 1_000_000}
    before = price_call("google", "gemini-3.8-flash", usage, datetime(2026, 12, 31, 23, 59, tzinfo=timezone.utc), t)
    after = price_call("google", "gemini-3.8-flash", usage, datetime(2027, 1, 1, tzinfo=timezone.utc), t)
    assert before.cost_usd == Decimal("4.5") and after.cost_usd == Decimal("9")
    assert after.price_table_version == "2026-12-03.1"


def test_gemini_flash_lite_is_priced_at_its_own_rate():
    t = prices.embedded()
    usage = {"promptTokenCount": 1_000_000, "candidatesTokenCount": 1_000_000}
    c = price_call("google", "gemini-3.1-flash-lite", usage, datetime(2026, 12, 3, tzinfo=timezone.utc), t)
    assert c.cost_usd == Decimal("1.75")  # 0.25 in + 1.50 out per million
