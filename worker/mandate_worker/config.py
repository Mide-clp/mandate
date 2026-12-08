"""Configuration from environment variables and secret files.

Every secret is its variable `<NAME>` or, when that is empty, the mounted
file in `<NAME>_FILE`. Keys are read on every use, so a key
mounted after start-up is seen without a restart. Nothing here prints a
secret.
"""
from __future__ import annotations

import os
from dataclasses import dataclass, field
from pathlib import Path

# The display name, in one place: prompts and sentences use this constant.
APP_NAME = "Mandate"
USER_AGENT = "mandate/0.1"

# The worker's own files (agents/, prompts/, config/): the image puts them in
# /app beside the package; a checkout has them one level above it.
WORKER_ROOT = Path(os.environ.get("MANDATE_WORKER_ROOT") or Path(__file__).resolve().parents[1])

NO_AI_KEY = "investigation is off: no AI key"
GEMINI_KEY_FILE = "/run/secrets/gemini_api_key"
# The providers the worker can run (longtail_worker's native tool loop).
AI_PROVIDERS = ("google",)


# Keys also read under their plain names (after the MANDATE_ ones).
PLAIN_NAMES = ("COINGECKO_API_KEY", "SOLANA_RPC_URL", "GEMINI_API_KEY")


def _read_secret(env_name: str, default_file: str = "") -> str | None:
    """`<env_name>` first (a value pasted into .env), then the file in
    `<env_name>_FILE` (or `default_file` when that is unset), read at each
    call; whitespace is trimmed and an empty value means absent."""
    value = os.environ.get(env_name, "").strip()
    if not value and env_name.startswith("MANDATE_") and env_name[8:] in PLAIN_NAMES:
        value = os.environ.get(env_name[8:], "").strip()   # GEMINI_API_KEY, as the other apps name it
    if value:
        return value
    path = (os.environ.get(f"{env_name}_FILE") or default_file).strip()
    if path:
        try:
            value = Path(path).read_text().strip()
        except OSError:
            value = ""
    return value or None


def _float(name: str, default: float) -> float:
    try:
        return float(os.environ.get(name, "") or default)
    except ValueError:
        return default



@dataclass
class Settings:
    core_url: str = field(default_factory=lambda: (os.environ.get("MANDATE_CORE_URL") or "http://core:8803").rstrip("/"))
    poll_seconds: float = field(default_factory=lambda: _float("MANDATE_POLL_SECONDS", 5.0))
    heartbeat_seconds: float = field(default_factory=lambda: _float("MANDATE_HEARTBEAT_SECONDS", 15.0))
    # The core enforces the daily budget (GET /internal/controls budget_left_usd);
    # this is only the figure used when the core does not report one.
    daily_ai_usd: float = field(default_factory=lambda: _float("MANDATE_DAILY_AI_USD", 5.00))
    work_dir: Path = field(default_factory=lambda: Path(os.environ.get("MANDATE_WORK_DIR") or "/tmp/mandate"))
    model_policy_file: Path = field(
        default_factory=lambda: Path(os.environ.get("MANDATE_MODEL_POLICY_FILE") or WORKER_ROOT / "config" / "models.yaml"))
    http_seconds: float = field(default_factory=lambda: _float("MANDATE_CORE_HTTP_SECONDS", 30.0))
    tool_seconds: float = field(default_factory=lambda: _float("MANDATE_TOOL_SECONDS", 60.0))
    # "notes": claim coins' notes only (the analyst service); empty: everything.
    only: str = field(default_factory=lambda: (os.environ.get("MANDATE_WORKER_ONLY") or "").strip().lower())
    # MANDATE_THESIS selects how the worker writes notes.
    # "on": the thesis engine writes them, with its three job kinds.
    # "facts": the worker takes fact packs only and calls no AI model.
    # "off" (default): the worker writes plain notes.
    thesis: str = field(default_factory=lambda: (os.environ.get("MANDATE_THESIS") or "off").strip().lower())
    # The worker reaches the AI provider and the core for keyed sources; the
    # fact pack also reads the free public sources (RSS, DefiLlama,
    # alternative.me, GitHub) directly.
    allowed_domains: list[str] = field(default_factory=list)

    @property
    def internal_token(self) -> str | None:
        return _read_secret("MANDATE_INTERNAL_TOKEN")

    @property
    def gemini_api_key(self) -> str | None:
        """Read at each use: MANDATE_GEMINI_API_KEY_FILE (default
        /run/secrets/gemini_api_key), then MANDATE_GEMINI_API_KEY."""
        return _read_secret("MANDATE_GEMINI_API_KEY", GEMINI_KEY_FILE)

    # longtail_worker reads this (host.py contract). Only Gemini has a key here.
    # Add the key of each other provider in config/models.yaml here.
    deepseek_api_key = None
    anthropic_api_key = None
    anthropic_workspace_id = None

    def has_key(self, provider: str) -> bool:
        return provider == "google" and bool(self.gemini_api_key)

    def any_key(self) -> bool:
        return any(self.has_key(p) for p in AI_PROVIDERS)


SETTINGS = Settings()
