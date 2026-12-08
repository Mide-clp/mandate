"""The tests of the platform package. No app is imported. Each dependency is
a fake Host (longtail_worker/host.py)."""
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

import pytest  # noqa: E402


@pytest.fixture(autouse=True)
def embedded_prices():
    """Price with the table beside the package, never the core's."""
    from longtail_worker import prices
    old = prices._table
    prices.set_table(prices.embedded())
    yield
    prices.set_table(old)
