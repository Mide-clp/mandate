"""What an AI role may do. Every refusal produces an audit row.

A role has exactly one way to a figure: the treasury tools named in its
agent file, answered by the core. The native tool loop offers the model
only those tools; any other name it asks for (a web fetch, a shell, a file,
another role's tool) is refused here, in dispatch, and the refusal is
recorded as a step. That is what makes the memo number check complete: a
figure that did not come from a tool has no fact id to cite.

The container is the primary isolation boundary; these rules are the second.
"""
from __future__ import annotations

import re
from typing import Any
from urllib.parse import unquote, urlparse

# The treasury tools (FEATURES F6), by name. coin_insights is not offered: the
# CoinGecko key does not reach /coins/{id}/insights (spike S4, 3 Dec).
TOOL_NAMES: tuple[str, ...] = ("policy_reading", "vault_holdings", "price_history", "token_pools", "pool_trades",
                               "token_info", "top_holders", "market_context", "candidate_plans")

# Names a model trained on agent tools may still ask for; each refused with its reason.
FILE_TOOLS = ("Read", "Write", "Edit", "MultiEdit", "NotebookRead", "NotebookEdit", "Glob", "Grep", "LS",
              "read_file", "write_file", "list_files")
WEB_TOOLS = ("WebFetch", "WebSearch", "fetch", "search", "web_search", "google_search", "x_search", "browse")
COMMAND_TOOLS = ("Bash", "BashOutput", "KillShell", "shell", "run", "python", "code_execution")

REFUSAL_WEB = "web access is refused: every figure must come from one of the treasury tools"
REFUSAL_COMMAND = "running commands is refused"
REFUSAL_FILE = "file access is refused"


def refusal(tool_name: str, allowed: frozenset[str] | None = None) -> str | None:
    """Why a tool call is refused, or None when it may run. `allowed`
    narrows the ten tools to one role's list."""
    name = tool_name.removeprefix("mcp__data__")
    if name in WEB_TOOLS:
        return REFUSAL_WEB
    if name in COMMAND_TOOLS:
        return REFUSAL_COMMAND
    if name in FILE_TOOLS:
        return REFUSAL_FILE
    if name not in TOOL_NAMES:
        return f"tool {tool_name} is not one of the treasury tools"
    if allowed is not None and name not in allowed:
        return f"{name} is not one of this role's tools"
    return None


def mint_refusal(args: dict[str, Any], mints: frozenset[str] | None) -> str | None:
    """A review's "look closer" may read only the holdings in its digest."""
    if mints is None:
        return None
    mint = args.get("mint")
    if mint and mint not in mints:
        return "this review may look closer only at the vault's own holdings"
    return None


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
