"""The 2026-11-08.1 price table: the corrected Sonnet 5.5 cache read, and
Gemini 3.8 Flash's 2027 rates scheduled for their date."""
from datetime import datetime, timezone
from decimal import Decimal

from research_platform import prices
from research_platform.loops import find_price, price_call


def test_the_newest_table_is_the_corrected_one():
    t = prices.embedded()
    assert t["version"] == "2026-11-08.1"
    assert find_price(t, "anthropic", "claude-sonnet-5-5")["tiers"]["standard"]["cache_read"] == "0.10"
    assert prices.load_version("2026-10-09.1")["version"] == "2026-10-09.1", "the old version stays readable"


def test_gemini_doubles_on_1_january_2027_and_not_before():
    t = prices.embedded()
    usage = {"promptTokenCount": 1_000_000, "candidatesTokenCount": 1_000_000}
    before = price_call("google", "gemini-3.8-flash", usage, datetime(2026, 12, 31, 23, 59, tzinfo=timezone.utc), t)
    after = price_call("google", "gemini-3.8-flash", usage, datetime(2027, 1, 1, tzinfo=timezone.utc), t)
    assert before.cost_usd == Decimal("4.5") and after.cost_usd == Decimal("9")
    assert after.price_table_version == "2026-11-08.1"
