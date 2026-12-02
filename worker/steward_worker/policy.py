"""What an investigation session may do. Every refusal produces an audit row.

An AI role in an investigation has exactly one way to a figure: the ten
typed treasury tools, served in process as the MCP server "data" and
answered by the core. Web access (WebFetch, WebSearch), commands (Bash),
files (Read, Write, Edit, Glob, Grep, ...) and subagents are removed from
the model's context and refused by the guard if asked for anyway, which
is what makes the memo number check complete: a figure that did not come
from a tool has no fact id to cite.

The container is the primary isolation boundary; these rules are the second.
"""
from __future__ import annotations

import re
from collections.abc import Awaitable, Callable
from pathlib import Path
from typing import Any
from urllib.parse import unquote, urlparse

from claude_agent_sdk import PermissionResultAllow, PermissionResultDeny

from .config import SETTINGS

# The ten treasury tools (FEATURES F6), by bare name.
TOOL_NAMES: tuple[str, ...] = ("policy_reading", "vault_holdings", "price_history", "token_pools", "pool_trades",
                               "token_info", "top_holders", "coin_insights", "market_context", "candidate_plans")

# Nothing is pre-approved: every call, the ten tools included, passes the guard.
ALLOWED_TOOLS: list[str] = []

# MCP tools allowed by exact name; every other mcp__* call is denied.
ALLOWED_MCP_TOOLS: frozenset[str] = frozenset(f"mcp__data__{n}" for n in TOOL_NAMES)

# The file tools and the input keys that name a path. In an investigation
# every one is refused; the table names them so the audit can say why.
FILE_TOOLS: dict[str, tuple[tuple[str, bool], ...]] = {
    "Read": (("file_path", True),),
    "Write": (("file_path", True),),
    "Edit": (("file_path", True),),
    "MultiEdit": (("file_path", True),),
    "NotebookRead": (("notebook_path", True),),
    "NotebookEdit": (("notebook_path", True),),
    "Glob": (("path", False),),
    "Grep": (("path", False),),
    "LS": (("path", False),),
}
WEB_TOOLS = ("WebFetch", "WebSearch")
COMMAND_TOOLS = ("Bash", "BashOutput", "KillShell", "KillBash")

# Removed from the model's context entirely, and denied by the guard in every mode.
DISALLOWED_TOOLS: list[str] = [
    "Agent", "Task",    # each role is its own session; no helper subagents
    *COMMAND_TOOLS,
    *WEB_TOOLS,
    *FILE_TOOLS,
    "TodoWrite", "ExitPlanMode", "Skill", "SlashCommand",
]

REFUSAL_WEB = "web access is refused in an investigation: every figure must come from one of the treasury tools"
REFUSAL_COMMAND = "running commands is refused in an investigation"
REFUSAL_FILE = "file access is refused in an investigation"


def refusal(tool_name: str, allowed: frozenset[str] | None = None) -> str | None:
    """Why a tool call is refused, or None when it may run. `allowed`
    narrows the ten tools to one role's list."""
    if tool_name in WEB_TOOLS:
        return REFUSAL_WEB
    if tool_name in COMMAND_TOOLS:
        return REFUSAL_COMMAND
    if tool_name in FILE_TOOLS:
        return REFUSAL_FILE
    if tool_name.startswith("mcp__"):
        if tool_name not in ALLOWED_MCP_TOOLS:
            return f"MCP tool {tool_name} is not one of the treasury tools"
        if allowed is not None and tool_name not in allowed:
            return f"{tool_name.removeprefix('mcp__data__')} is not one of this role's tools"
        return None
    return f"tool {tool_name} is not permitted in an investigation"


def path_denial(tool_name: str, tool_input: dict[str, Any], run_dir: Path) -> str | None:
    """Why a file tool call is refused (every one is, in an investigation),
    or None for a tool that is not a file tool. Kept under the harness name
    so the audit hook's second check reads the same."""
    return REFUSAL_FILE if tool_name in FILE_TOOLS else None


Guard = Callable[[str, dict[str, Any], Any], Awaitable[PermissionResultAllow | PermissionResultDeny]]


def make_guard(run_dir: Path, *, allowed: frozenset[str] | None = None,
               on_refuse: Callable[[str, dict[str, Any], str], Awaitable[None]] | None = None) -> Guard:
    """The SDK permission callback for one session. `on_refuse(tool, input,
    reason)` records the refusal (the audit's end row) before the model
    hears it."""

    async def guard(tool_name: str, tool_input: dict[str, Any], context: Any) -> PermissionResultAllow | PermissionResultDeny:
        why = refusal(tool_name, allowed)
        if why is None and tool_name == "Bash" and (tool_input or {}).get("dangerouslyDisableSandbox"):
            why = "sandbox escape is never allowed"
        if why is None:
            return PermissionResultAllow()
        if on_refuse is not None:
            try:
                await on_refuse(tool_name, tool_input if isinstance(tool_input, dict) else {}, why)
            except Exception as exc:  # recording a refusal must never let the call through
                print(f"guard: could not record the refusal of {tool_name}: {type(exc).__name__}", flush=True)
        return PermissionResultDeny(message=why)

    return guard


def sandbox_settings() -> dict[str, Any]:
    """Nested command sandbox, kept on although no command tool is offered:
    inside Docker the full sandbox may be unavailable, so the weaker nested
    mode is enabled and the container boundary remains primary. No network
    is allowed from it."""
    return {
        "enabled": True,
        "autoAllowBashIfSandboxed": False,
        "allowUnsandboxedCommands": False,
        "enableWeakerNestedSandbox": True,
        "failIfUnavailable": False,
        "network": {"allowedDomains": list(SETTINGS.allowed_domains), "allowLocalBinding": False},
    }


# --- Key-free text (the Python twin of the core's clients.SafeURL) ---

CREDENTIAL_PARAMS = frozenset({"api-key", "apikey", "api_key", "key", "token", "secret", "access_token", "access-token",
                               "accesstoken", "client_secret", "client-secret", "auth", "password", "x-api-key",
                               "x_cg_demo_api_key", "x_cg_pro_api_key"})
_CREDENTIAL_IN_TEXT = re.compile(
    r"(?i)((?:[?&]|\\u0026)(?:api[-_]?key|x-api-key|key|token|secret|access[-_]?token|accesstoken|client[-_]?secret|auth|password"
    r"|x_cg_demo_api_key|x_cg_pro_api_key)=)[^&#\s\"'\\]+")
_BEARER = re.compile(r"(?i)(bearer\s+)[A-Za-z0-9._\-]{8,}")
_ANTHROPIC_KEY = re.compile(r"sk-ant-[A-Za-z0-9_\-]{8,}")


def redact_text(s: str) -> str:
    """Every credential query value, bearer token and provider key inside free text replaced by REDACTED."""
    s = _CREDENTIAL_IN_TEXT.sub(r"\1REDACTED", s or "")
    s = _BEARER.sub(r"\1REDACTED", s)
    return _ANTHROPIC_KEY.sub("REDACTED", s)


def safe_url(u: str) -> str:
    """u with every credential query parameter and any userinfo removed."""
    try:
        p = urlparse(u)
    except ValueError:
        return redact_text(u)
    if not p.scheme:
        return redact_text(u)
    netloc = p.hostname or ""
    if p.port:
        netloc += f":{p.port}"
    kept = [part for part in p.query.split("&") if part and unquote(part.split("=", 1)[0]).lower() not in CREDENTIAL_PARAMS]
    return p._replace(netloc=netloc, query="&".join(kept)).geturl()
