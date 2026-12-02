from __future__ import annotations

import sys
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[1]
for p in (ROOT, ROOT.parent / "platform" / "py", Path(__file__).resolve().parent):
    if str(p) not in sys.path:
        sys.path.insert(0, str(p))

from harness_platform import prices  # noqa: E402


@pytest.fixture(autouse=True)
def _no_network_prices():
    """The price table from the dated copy; never the core's route."""
    prices.set_table(prices.embedded())
    yield


@pytest.fixture
def settings(tmp_path, monkeypatch):
    for k in ("ANTHROPIC_API_KEY", "ANTHROPIC_API_KEY_FILE", "STEWARD_INTERNAL_TOKEN", "STEWARD_INTERNAL_TOKEN_FILE"):
        monkeypatch.delenv(k, raising=False)
    from steward_worker.config import Settings
    return Settings(core_url="http://core.test", work_dir=tmp_path / "work", heartbeat_seconds=0)
