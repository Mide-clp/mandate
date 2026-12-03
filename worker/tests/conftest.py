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
    for k in ("MANDATE_GEMINI_API_KEY", "MANDATE_INTERNAL_TOKEN", "MANDATE_INTERNAL_TOKEN_FILE"):
        monkeypatch.delenv(k, raising=False)
    # never the real /run/secrets mount
    monkeypatch.setenv("MANDATE_GEMINI_API_KEY_FILE", str(tmp_path / "no-such-key-file"))
    from mandate_worker.config import Settings
    return Settings(core_url="http://core.test", work_dir=tmp_path / "work", heartbeat_seconds=0)


PLACEHOLDER_KEY = "placeholder-gemini-key-not-real"


@pytest.fixture
def keyed(settings, monkeypatch):
    """Settings with a placeholder Gemini key in the variable (never sent anywhere real)."""
    monkeypatch.setenv("MANDATE_GEMINI_API_KEY", PLACEHOLDER_KEY)
    return settings
