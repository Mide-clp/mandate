from decimal import Decimal
from types import SimpleNamespace

from mandate_worker.runner import row_usd


def row(**kw):
    base = dict(cost_usd=None, estimated_usd=None, uncached_input=0, cache_write_5m=0, cache_write_1h=0, cache_read=0, output=0)
    base.update(kw)
    return SimpleNamespace(**base)


def test_a_call_that_never_reached_the_model_costs_nothing():
    assert row_usd(row(estimated_usd=Decimal("0.2975"))) == 0.0


def test_a_priced_call_costs_its_price_and_an_unpriced_answer_its_estimate():
    assert row_usd(row(cost_usd=Decimal("0.12"), estimated_usd=Decimal("0.30"), uncached_input=900, output=400)) == 0.12
    assert row_usd(row(estimated_usd=Decimal("0.30"), uncached_input=900, output=400)) == 0.30


def test_a_call_with_no_tokens_costs_nothing_even_when_a_price_was_put_on_it():
    assert row_usd(row(cost_usd=Decimal("0.2975"), estimated_usd=Decimal("0.2975"))) == 0.0
