"""What a research session may do. Every rule here produces an audit row.

Only tools that touch no file and no address are pre-approved. Anything that
reads or writes a file, runs a command or fetches a URL goes through the
guard `make_guard(run_dir)` returns, the SDK's permission callback; the audit
hook repeats the file check so a pre-approved tool cannot skip it.
The container is the primary isolation boundary; these rules are the second.
"""
from __future__ import annotations

import asyncio
import ipaddress
import re
import socket
from collections.abc import Awaitable, Callable
from pathlib import Path
from typing import Any
from urllib.parse import urlparse

from claude_agent_sdk import PermissionResultAllow, PermissionResultDeny

from .config import SETTINGS

# Auto-approved: they touch no file and no address of ours. Read, Glob and
# Grep are not here: they go through the guard (and the audit hook), which
# keeps them inside the run directory, as the native path's _inside does.
ALLOWED_TOOLS = ["WebSearch", "TodoWrite"]

# MCP tools allowed by exact name; every other mcp__* call is denied.
# The in-process "data" server (worker/worker/data) is the one listed: its
# typed tools read public market and chain APIs and nothing else.
ALLOWED_MCP_TOOLS: frozenset[str] = frozenset({
    "mcp__data__protocol_overview", "mcp__data__protocol_fees", "mcp__data__category_protocols",
    "mcp__data__compare_protocols", "mcp__data__token_market", "mcp__data__market_peers", "mcp__data__dex_pairs",
    "mcp__data__token_holders", "mcp__data__token_authorities", "mcp__data__repo_activity",
    "mcp__data__protocol_yields", "mcp__data__stablecoin_supply",
    "mcp__data__community_stats", "mcp__data__telegram_channel", "mcp__data__discord_invite", "mcp__data__reddit_search",
    "mcp__data__reddit_community", "mcp__data__youtube_search", "mcp__data__x_search",
    # stocks: SEC EDGAR, FMP's profile, the price (worker/worker/data/equity.py)
    "mcp__data__company_profile", "mcp__data__sec_filings", "mcp__data__sec_filing_section", "mcp__data__company_financials",
    "mcp__data__valuation", "mcp__data__insider_activity", "mcp__data__ownership_filings", "mcp__data__company_news",
    "mcp__data__sec_fulltext",
    # CoinMarketCap's profile as the core stored it (no network)
    "mcp__data__asset_profile",
    # the asset's own stored history, validated assets only (worker/worker/history; no network)
    "mcp__data__asset_history",
})

# Removed from the model's context entirely, or denied by pattern in every mode.
DISALLOWED_TOOLS = [
    "Agent",            # roles are separate sessions; helper subagents are reserved for later
    "Bash",             # research roles read and write; nothing they need runs a command
    "NotebookEdit",
    "Bash(sudo *)",
    "Bash(docker *)",
    "Bash(ssh *)",
    "Bash(nc *)",
    "Bash(* | sh)",
    "Bash(* | bash)",
]


def _inside(path: str | None, root: Path) -> bool:
    """True when path (relative paths resolve against root) is root or below it."""
    if not path:
        return False
    if path.startswith("~"):
        return False
    try:
        p = Path(path)
        p = (root / p) if not p.is_absolute() else p
        return p.resolve().is_relative_to(root.resolve())
    except Exception:
        return False


def _inside_workspace(path: str | None) -> bool:
    return _inside(path, SETTINGS.workspace)


# The file tools and the input keys that name a path. A required key must be
# present; an optional one defaults to the session's cwd, the run directory.
FILE_TOOLS: dict[str, tuple[tuple[str, bool], ...]] = {
    "Read": (("file_path", True),),
    "NotebookRead": (("notebook_path", True),),
    "Glob": (("path", False),),
    "Grep": (("path", False),),
    "LS": (("path", False),),
}
# Keys that hold a glob pattern rather than a path.
PATTERN_KEYS = {"Glob": "pattern", "Grep": "glob"}
_GLOB_CHARS = re.compile(r"[*?\[{]")


def _pattern_inside(pattern: str, root: Path) -> bool:
    if pattern.startswith("~") or ".." in Path(pattern).parts:
        return False
    if not pattern.startswith("/"):
        return True
    # An absolute pattern: its literal prefix must sit inside the run directory.
    m = _GLOB_CHARS.search(pattern)
    prefix = pattern[: m.start()] if m else pattern
    prefix = prefix.rsplit("/", 1)[0] or "/"
    return _inside(prefix, root)


def path_denial(tool_name: str, tool_input: dict[str, Any], run_dir: Path) -> str | None:
    """Why a file tool call leaves the run directory, or None when it stays inside."""
    keys = FILE_TOOLS.get(tool_name)
    if keys is None:
        return None
    for key, required in keys:
        value = tool_input.get(key)
        if value in (None, ""):
            if required:
                return f"{tool_name} needs {key}"
            continue
        if not _inside(str(value), run_dir):
            return f"{tool_name} is limited to the run directory"
    pkey = PATTERN_KEYS.get(tool_name)
    if pkey and tool_input.get(pkey) and not _pattern_inside(str(tool_input[pkey]), run_dir):
        return f"{tool_name} is limited to the run directory"
    return None


# Names that are never fetched, matched as the whole host or as its last
# labels (so "core" and "x.internal" are blocked, "coredao.org" and
# "workers.dev" are not). The docker service names are here because the
# research network resolves them.
BLOCKED_HOSTS = frozenset({"localhost", "postgres", "core", "worker", "codeworker", "trader", "metadata",
                           "metadata.google.internal", "host.docker.internal", "gateway.docker.internal"})
BLOCKED_SUFFIXES = (".localhost", ".internal", ".local", ".localdomain", ".home.arpa")

# Hosts only the core may call: the CoinMarketCap Pro API spends a metered
# key under the core's credit guard (core/internal/cmc). The worker reads
# what the core stored (asset_profile) and never reaches the host, whatever
# the allowlist holds (an allowlisted coinmarketcap.com must not open it).
CORE_ONLY_HOSTS: dict[str, str] = {
    "pro-api.coinmarketcap.com": "asset_profile (the core reads CoinMarketCap under its credit guard; the worker never calls it)",
}


def address_allowed(ip: str) -> bool:
    """Only globally routable unicast addresses: no loopback, private (10/8,
    172.16/12 where docker networks live, 192.168/16), link-local
    (169.254/16, the metadata service), CGNAT, multicast or reserved space."""
    try:
        a = ipaddress.ip_address(ip.split("%", 1)[0])
    except ValueError:
        return False
    if isinstance(a, ipaddress.IPv6Address) and a.ipv4_mapped is not None:
        a = a.ipv4_mapped
    return a.is_global and not a.is_multicast


def _host_blocked(host: str) -> bool:
    host = host.rstrip(".").lower()
    if not host:
        return True
    if host in BLOCKED_HOSTS or host.endswith(BLOCKED_SUFFIXES):
        return True
    if any(host == h or host.endswith("." + h) for h in CORE_ONLY_HOSTS):
        return True
    try:
        ipaddress.ip_address(host.strip("[]"))
    except ValueError:
        # A name: a bare single label (no dot) only resolves on a local network.
        return "." not in host
    return not address_allowed(host.strip("[]"))


def _domain_allowed(url: str | None) -> bool:
    """The static check: scheme, blocked names and literal addresses, the
    allowlist. The resolved addresses are checked separately (resolve_allowed)."""
    if not url:
        return False
    parsed = urlparse(url)
    if parsed.scheme not in ("https", "http"):
        return False
    host = (parsed.hostname or "").lower()
    if _host_blocked(host):
        return False
    allowed = SETTINGS.allowed_domains
    if not allowed or allowed == ["*"]:
        return True
    return any(host == d or host.endswith("." + d) for d in allowed)


async def resolve_host(host: str, port: int) -> list[str]:
    """Every address the name resolves to. Tests replace this."""
    loop = asyncio.get_running_loop()
    infos = await loop.getaddrinfo(host, port, type=socket.SOCK_STREAM)
    return sorted({info[4][0] for info in infos})


async def resolve_allowed(url: str) -> str | None:
    """Why the URL's host resolves somewhere private, or None when every
    address it resolves to is public. A name that does not resolve is refused."""
    parsed = urlparse(url)
    host = parsed.hostname or ""
    port = parsed.port or (443 if parsed.scheme == "https" else 80)
    try:
        addrs = await resolve_host(host, port)
    except Exception:
        return f"{host} does not resolve"
    if not addrs:
        return f"{host} does not resolve"
    bad = [a for a in addrs if not address_allowed(a)]
    if bad:
        return f"{host} resolves to a private address"
    return None


# --- Key-free URLs (the Python twin of core/internal/clients/safeurl.go) ---

# Query parameters that carry a credential. A URL carrying one is never
# stored, logged or shown to a model as is.
CREDENTIAL_PARAMS = frozenset({"api-key", "apikey", "api_key", "key", "token", "secret", "access_token", "access-token",
                               "accesstoken", "client_secret", "client-secret", "auth", "password", "x-api-key",
                               "x_cg_demo_api_key", "x_cg_pro_api_key"})
_CREDENTIAL_IN_TEXT = re.compile(
    r"(?i)((?:[?&]|\\u0026)(?:api[-_]?key|x-api-key|key|token|secret|access[-_]?token|accesstoken|client[-_]?secret|auth|password"
    r"|x_cg_demo_api_key|x_cg_pro_api_key)=)[^&#\s\"'\\]+")


def redact_text(s: str) -> str:
    """Every credential query value inside free text replaced by REDACTED."""
    return _CREDENTIAL_IN_TEXT.sub(r"\1REDACTED", s or "")


def safe_url(u: str) -> str:
    """u with every credential query parameter and any userinfo removed; the
    other parameters keep their order. The only form of a URL that may be
    stored (evidence, snapshots, tool results) or logged."""
    from urllib.parse import unquote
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


# --- Hosts that have a typed data tool ---
# The raw fetch (and WebFetch) refuses these: the typed tools call them with
# the right parameters, respect their rate limits, cache, and return small
# sourced facts instead of megabytes of JSON. Matched as the whole host or a
# subdomain of it.
TYPED_API_HOSTS: dict[str, str] = {
    "llama.fi": "protocol_overview, protocol_fees, category_protocols, compare_protocols, protocol_yields or stablecoin_supply",
    "api.coingecko.com": "token_market or market_peers",
    "pro-api.coingecko.com": "token_market or market_peers",
    "api.dexscreener.com": "dex_pairs",
    "api.geckoterminal.com": "dex_pairs",
    "blockscout.com": "token_holders or token_authorities",
    "api.etherscan.io": "token_holders or token_authorities",
    "mainnet.helius-rpc.com": "token_holders or token_authorities",
    "api.mainnet-beta.solana.com": "token_holders or token_authorities",
    "graphql.mainnet.sui.io": "token_authorities",
    "fullnode.mainnet.sui.io": "token_authorities",
    "api.github.com": "repo_activity",
    # stocks: SEC EDGAR needs the declared User-Agent and a rate limit, FMP's
    # day is shared and counted, Yahoo is quotes only
    "sec.gov": "sec_filings, sec_filing_section, company_financials, insider_activity, ownership_filings, company_news or sec_fulltext",
    "financialmodelingprep.com": "company_profile or valuation",
    "query1.finance.yahoo.com": "valuation (the price)",
    "query2.finance.yahoo.com": "valuation (the price)",
}
# Social sites that answer an automated reader with a login wall or an empty
# JavaScript shell (11 Oct 2026: every logged-out old.reddit.com request was
# redirected to /login/?reason=lor2 and returned a 327 KB "Welcome to Reddit"
# page; syndication.twitter.com returned nothing usable). Refused with the
# typed tool that reads them properly.
SOCIAL_HOSTS: dict[str, str] = {
    "reddit.com": "logged-out Reddit returns a login wall, not posts: call reddit_search or reddit_community (Reddit Data "
                  "API through OAuth)",
    "redd.it": "logged-out Reddit returns a login wall, not posts: call reddit_search or reddit_community",
    "x.com": "X pages are an empty JavaScript shell and X has no free read API: call x_search (indirect, through grounded "
             "search) and community_stats for the official handle",
    "twitter.com": "X pages are an empty JavaScript shell and X has no free read API: call x_search (indirect, through "
                   "grounded search)",
    "twimg.com": "X's embed hosts are undocumented and unreliable: call x_search (indirect, through grounded search)",
    "t.me": "call telegram_channel: it reads the public preview and the exact subscriber count",
    "telegram.me": "call telegram_channel",
    "discord.gg": "call discord_invite: it reads member and online counts",
    "discord.com": "Discord pages are an empty JavaScript shell: call discord_invite with the invite code",
}

# Explorers of chains the operator does not watch: refused with the reason.
UNWATCHED_API_HOSTS: dict[str, str] = {
    "tronscanapi.com": "TRON is not a watched chain",
    "tronscan.org": "TRON is not a watched chain",
    "trongrid.io": "TRON is not a watched chain",
}


def _host_match(url: str | None, table: dict[str, str]) -> str | None:
    if not url:
        return None
    try:
        host = (urlparse(url).hostname or "").lower()
    except ValueError:
        return None
    for h, v in table.items():
        if host == h or host.endswith("." + h):
            return v
    return None


def typed_tool_for(url: str | None) -> str | None:
    """Why a raw fetch of this URL is refused (the typed tool to use, or the
    chain is not watched), or None when it may be fetched."""
    return (_host_match(url, CORE_ONLY_HOSTS) or _host_match(url, TYPED_API_HOSTS) or _host_match(url, UNWATCHED_API_HOSTS)
            or _host_match(url, SOCIAL_HOSTS))


def typed_tool_refusal(url: str) -> str:
    host = urlparse(url).hostname or url
    why = _host_match(url, UNWATCHED_API_HOSTS)
    if why:
        return f"{host}: {why}; no data is collected for it. Record the gap under unknowns and move on."
    core = _host_match(url, CORE_ONLY_HOSTS)
    if core:
        return f"{host} is refused for the worker: call {core}."
    social = _host_match(url, SOCIAL_HOSTS)
    if social:
        return f"{host} is refused for a raw fetch: {social}."
    return (f"{host} is an API with a typed data tool: call {_host_match(url, TYPED_API_HOSTS)} instead. "
            "Raw API fetches are refused because wrong parameters waste turns and full responses are megabytes.")


def make_guard(run_dir: Path) -> Callable[[str, dict[str, Any], Any], Awaitable[PermissionResultAllow | PermissionResultDeny]]:
    """The SDK permission callback for one run, bound to its run directory."""
    root = Path(run_dir)

    async def guard(tool_name: str, tool_input: dict[str, Any], context: Any) -> PermissionResultAllow | PermissionResultDeny:
        if tool_name == "Bash":
            if tool_input.get("dangerouslyDisableSandbox"):
                return PermissionResultDeny(message="sandbox escape is never allowed in a research run")
            return PermissionResultAllow()

        if tool_name in FILE_TOOLS:
            why = path_denial(tool_name, tool_input, root)
            return PermissionResultDeny(message=why) if why else PermissionResultAllow()

        if tool_name in ("Write", "Edit", "MultiEdit"):
            if _inside(tool_input.get("file_path"), root):
                return PermissionResultAllow()
            return PermissionResultDeny(message="writes are allowed only inside the run directory")

        if tool_name == "WebFetch":
            url = tool_input.get("url")
            if typed_tool_for(url):
                return PermissionResultDeny(message=typed_tool_refusal(url))
            if not _domain_allowed(url):
                return PermissionResultDeny(message="domain is not on the egress allowlist for this run")
            why = await resolve_allowed(url)
            if why:
                return PermissionResultDeny(message=f"refused: {why}")
            return PermissionResultAllow()

        if tool_name.startswith("mcp__"):
            if tool_name in ALLOWED_MCP_TOOLS:
                return PermissionResultAllow()
            return PermissionResultDeny(message=f"MCP tool {tool_name} is not on the research allowlist")

        return PermissionResultDeny(message=f"tool {tool_name} is not permitted in a research run")

    return guard


def sandbox_settings() -> dict[str, Any]:
    """Nested command sandbox. Inside Docker the full sandbox may be unavailable
    (user namespaces are blocked by the default seccomp profile), so the weaker
    nested mode is enabled and the container boundary remains primary."""
    return {
        "enabled": True,
        "autoAllowBashIfSandboxed": True,
        "allowUnsandboxedCommands": False,
        "enableWeakerNestedSandbox": True,
        "failIfUnavailable": False,
        "network": {
            "allowedDomains": list(SETTINGS.allowed_domains),
            "allowLocalBinding": False,
        },
    }
