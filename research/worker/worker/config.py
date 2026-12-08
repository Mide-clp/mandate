"""Configuration from environment variables and secret files.

Secrets arrive as files (Docker secrets), never as environment variables on
the host. The SDK reads ANTHROPIC_API_KEY from the environment of the worker
process, so the key is read from its file and placed into this process's
environment only.
"""
from __future__ import annotations

import os
from dataclasses import dataclass, field
from pathlib import Path


def _read_secret(env_name: str) -> str | None:
    """NAME first (.env), else the file NAME_FILE names."""
    value = (os.environ.get(env_name) or "").strip()
    if value:
        return value
    path = os.environ.get(f"{env_name}_FILE")
    if path and Path(path).exists():
        return Path(path).read_text().strip()
    return None


def _csv(name: str, default: str = "") -> list[str]:
    raw = os.environ.get(name, default)
    return [p.strip() for p in raw.split(",") if p.strip()]


@dataclass
class Settings:
    database_url: str = os.environ.get("DATABASE_URL", "postgresql://research@localhost:5432/research")
    pg_password: str | None = field(default_factory=lambda: _read_secret("PGPASSWORD"))
    # Required when the Claude key is not scoped to one workspace: the API then wants
    # the anthropic-workspace-id header on every request.
    model_policy_file: str = os.environ.get("MANDATE_RESEARCH_MODEL_POLICY_FILE", "/app/config/models.yaml")
    workspace: Path = Path(os.environ.get("MANDATE_RESEARCH_WORKSPACE", "/workspace"))
    run_budget_usd: float = float(os.environ.get("MANDATE_RESEARCH_RUN_BUDGET_USD", "0.50"))
    run_max_turns: int = int(os.environ.get("MANDATE_RESEARCH_RUN_MAX_TURNS", "60"))
    run_wall_seconds: int = int(os.environ.get("MANDATE_RESEARCH_RUN_WALL_SECONDS", "1200"))
    daily_budget_usd: float = float(os.environ.get("MANDATE_RESEARCH_DAILY_BUDGET_USD", "20.00"))
    allowed_domains: list[str] = field(default_factory=lambda: _csv("MANDATE_RESEARCH_ALLOWED_DOMAINS"))
    poll_seconds: int = int(os.environ.get("MANDATE_RESEARCH_POLL_SECONDS", "10"))
    prompt_version: str = "researcher-v4"


    # Keys are read live from their secret files (Docker secrets are files),
    # so a key mounted after start-up is seen without restarting the worker.
    @property
    def anthropic_api_key(self) -> str | None:
        return _read_secret("ANTHROPIC_API_KEY")

    @property
    def gemini_api_key(self) -> str | None:
        return _read_secret("GEMINI_API_KEY")

    @property
    def deepseek_api_key(self) -> str | None:
        return _read_secret("DEEPSEEK_API_KEY")

    @property
    def anthropic_workspace_id(self) -> str | None:
        return _read_secret("ANTHROPIC_WORKSPACE_ID")

    def has_key(self, provider: str) -> bool:
        return bool({"anthropic": self.anthropic_api_key, "google": self.gemini_api_key,
                     "deepseek": self.deepseek_api_key}.get(provider))

    @property
    def dsn(self) -> str:
        if self.pg_password and "password=" not in self.database_url and "@" in self.database_url:
            scheme, rest = self.database_url.split("://", 1)
            user, host = rest.split("@", 1)
            return f"{scheme}://{user}:{self.pg_password}@{host}"
        return self.database_url


SETTINGS = Settings()
