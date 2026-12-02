"""Moving to another AI service when one reaches its cap (13 Oct 2026).

The operator: "the idea is we've a max daily cap and a cap per provider, if
we've not reached our max daily cap, but we've reached per provider, we
should move to next provider where their cap hasn't reached". On 13 Oct
DeepSeek was over its own $2.00, Anthropic was off and Gemini had $1.89 of
its own cap left, with room in the daily cap and in Deep research's budget,
yet six signed-off deep dives waited: agent_research listed only DeepSeek
and Anthropic, so Gemini was never tried.

Two layers, in this order:

1. Each step's own chain, the operator's list in AI models: one model from
   each AI service (DeepSeek, Gemini, Anthropic), in the operator's order,
   each row on or off. Walked top to bottom as before.
2. The automatic fallback, the safety net after that list: when every row
   is off, over its cap, cooling down or has no key, the other AI services
   the list does not name are tried, each with its model of the same tier
   (TIER_MODELS), when it can do the step (CAN: tool use for the research
   loops, JSON for the single shots, grounded search for web search). Order:
   the policy's preference (the order the services first appear in it), then
   price, cheapest first. A service the operator turned off is never used
   (the same skip as any row); a row the operator turned off for a step
   excludes that service from the step's fallback too. The setting
   ai_fallback ("Move to another AI service when one reaches its cap", on by
   default) turns the automatic layer off; the operator's own list always
   applies.

The core makes the same computation for Controls, the queue and Settings
(core/internal/controls/fallback.go); the tables here and there are kept
equal by a core test, and both read testdata/fallback_cases.json.

Money: a fallback is priced at its own rates before a deep dive starts
(ratio, below): a dearer model must still fit what is left of the stage
budget and the daily cap (worker/services.py, budgets.py), else the stage
waits. The per session and per case caps bound every session whatever its
model, and the native loop checks the service's own cap before every turn,
so a session that reaches it mid dive stops and the role moves on
(pipeline.py).
"""
from __future__ import annotations

from collections.abc import Callable, Iterable
from typing import Any

# The services, in the order the console lists them.
PROVIDERS = ("deepseek", "google", "anthropic")
NAMES = {"deepseek": "DeepSeek", "google": "Gemini", "anthropic": "Anthropic"}

# Each service's model for a tier (the policy's cheap, standard and deep).
# Gemini 3.8 Flash is Google's cheapest and newest model with a price, half
# Gemini 3.5 Flash's, so it stands for every tier.
TIER_MODELS: dict[str, dict[str, str]] = {
    "deepseek": {"cheap": "deepseek-flash", "standard": "deepseek-v4-pro", "deep": "deepseek-v4-pro"},
    "google": {"cheap": "gemini-3.8-flash", "standard": "gemini-3.8-flash", "deep": "gemini-3.8-flash"},
    "anthropic": {"cheap": "claude-haiku-5-5", "standard": "claude-sonnet-5-5", "deep": "claude-opus-5-5"},
}

# A model's own cost class, the tier gate a fallback row is judged by.
MODEL_TIER: dict[str, str] = {
    "deepseek-flash": "cheap", "deepseek-v4-flash": "cheap", "deepseek-v4-pro": "standard",
    "gemini-3.8-flash": "cheap", "gemini-3.5-flash": "standard",
    "claude-haiku-5-5": "cheap", "claude-sonnet-5-5": "standard", "claude-opus-5-5": "deep",
}

# What a step needs from the model and the client that runs it.
NEEDS: dict[str, tuple[str, ...]] = {
    "agent_research": ("tools", "json", "long_context"),
    "contrarian": ("tools", "json", "long_context"),
    "classify": ("json",),
    "extract": ("json",),
    "compile": ("json", "long_output"),
    "grounded_search": ("web_search",),
    "meme_supervisor": ("json",),
    "meme_specialist": ("tools", "json"),
    "meme_lookup": ("json",),
}

# What each service can do through this harness's own clients: the native
# tool loop (DeepSeek, and Gemini through its OpenAI compatible endpoint),
# the Claude Agent SDK (Anthropic), the single shot (all three, JSON mode)
# and grounded search (Gemini's google_search tool only).
CAN: dict[str, frozenset[str]] = {
    "deepseek": frozenset({"tools", "json", "long_context", "long_output", "thinking"}),
    "google": frozenset({"tools", "json", "long_context", "long_output", "web_search"}),
    "anthropic": frozenset({"tools", "json", "long_context", "long_output", "thinking"}),
}

LACKS = {
    "tools": "cannot use tools here",
    "json": "cannot answer in JSON here",
    "long_context": "cannot hold a long research context",
    "long_output": "cannot write a long report",
    "web_search": "has no grounded web search here (only Gemini does)",
}

# Blended price weights per million tokens: uncached input, cache reads,
# output, the mix of the last week's research turns (7.3M uncached, 32.6M
# cached, 3.9M out on 13 Oct 2026, about 2 : 8 : 1).
MIX = (2.0, 8.0, 1.0)
# The headline rate tier of each service, as the core's model_prices row
# names it (core/internal/settings: input_per_m is this tier's).
HEADLINE_TIER = {"deepseek": "peak", "google": "le_200k", "anthropic": "standard"}

# The words a session stops with when its service reaches its own cap mid
# dive; not an outage (no cooldown), the role moves to the next service.
CAP_STOP = "service over its own cap"


# Task classes whose automatic fallback is off whatever the ai_fallback
# setting says (TECHNICAL 7.5: the desk's task classes never move to another
# service on their own). The operator's own list still applies to them. An
# app names its own classes with set_auto_fallback; the research app names
# none, so its chains are as before.
NO_AUTO_FALLBACK: set[str] = set()


def set_auto_fallback(task: str, on: bool) -> None:
    """Turn the automatic fallback on or off for one task class."""
    if on:
        NO_AUTO_FALLBACK.discard(task)
    else:
        NO_AUTO_FALLBACK.add(task)


def turn_off_auto_fallback(tasks: Iterable[str] | None = None) -> None:
    """Turn the automatic fallback off for an app's task classes, the
    desk's (models.DESK_TASKS) when none are named. The desk's worker calls
    this at start; the research app never does, so its chains are as
    before."""
    from .models import DESK_TASKS
    for t in (DESK_TASKS if tasks is None else tasks):
        set_auto_fallback(t, False)


def cannot(task: str, provider: str) -> str | None:
    """Why a service cannot do a step here, or None when it can."""
    from .models import RUNNERS
    if task in RUNNERS and provider not in RUNNERS[task]:
        need = next((n for n in NEEDS.get(task, ()) if n not in CAN.get(provider, frozenset())), None)
        return LACKS.get(need or "", "has no runner for this step yet")
    for n in NEEDS.get(task, ()):
        if n not in CAN.get(provider, frozenset()):
            return LACKS.get(n, f"cannot {n}")
    return None


def model_for(provider: str, tier: str) -> str:
    return TIER_MODELS[provider].get(tier) or TIER_MODELS[provider]["cheap"]


def blended(provider: str, model: str, table: dict[str, Any] | None) -> float | None:
    """USD per million tokens at the MIX, from the price table's headline
    tier; None when the model has no price."""
    if not table:
        return None
    from .loops import find_price
    m = find_price(table, provider, model)  # the row in force now
    if m is None:
        return None
    tiers = m.get("tiers") or {}
    rates = tiers.get(HEADLINE_TIER.get(provider, "")) or next(iter(tiers.values()), None)
    if not rates:
        return None
    unc = float(rates.get("uncached_input") or 0)
    cache = float(rates["cache_read"]) if rates.get("cache_read") is not None else unc
    out = float(rates.get("output") or 0)
    return (MIX[0] * unc + MIX[1] * cache + MIX[2] * out) / sum(MIX)


def ratio(a: Any, b: Any, table: dict[str, Any] | None) -> float:
    """What b costs against a, at the MIX; 1 when either has no price."""
    pa, pb = blended(a.provider, a.model, table), blended(b.provider, b.model, table)
    if not pa or pb is None:
        return 1.0
    return pb / pa


def preference(policy: dict[str, list[Any]]) -> list[str]:
    """The services in the order they first appear in the policy (rows
    turned on); a service it never names is not in the list."""
    seen: list[str] = []
    for entries in policy.values():
        for c in entries:
            if not getattr(c, "off", False) and c.provider not in seen:
                seen.append(c.provider)
    return seen


def role_tier(entries: Iterable[Any]) -> str:
    for c in entries:
        if not getattr(c, "off", False):
            return c.tier if c.tier in ("cheap", "standard", "deep") else "standard"
    return "cheap"


def auto_entries(task: str, policy: dict[str, list[Any]], table: dict[str, Any] | None = None) -> list[Any]:
    """The automatic fallback rows for a step: every service its list does
    not name (a row turned off names it too, as excluded), that can do the
    step, with its model of the step's tier; by the policy's preference,
    then price, cheapest first."""
    from .models import Choice
    if task in NO_AUTO_FALLBACK:
        return []
    entries = policy.get(task, [])
    named = {c.provider for c in entries}
    tier = role_tier(entries)
    pref = preference(policy)
    out = []
    for p in PROVIDERS:
        if p in named or cannot(task, p):
            continue
        model = model_for(p, tier)
        out.append(Choice(p, model, MODEL_TIER.get(model, tier), auto=True))
    rank = {p: i for i, p in enumerate(pref)}

    def key(c):
        # services the policy names elsewhere first, in its order; then the
        # rest by price, cheapest first (an unpriced model last)
        price = blended(c.provider, c.model, table)
        return (rank.get(c.provider, len(rank)), price if price is not None else float("inf"), PROVIDERS.index(c.provider))
    return sorted(out, key=key)


def chain(task: str, policy: dict[str, list[Any]], *, enabled: bool = True,
          table: dict[str, Any] | None = None) -> list[Any]:
    """The step's whole chain: the operator's rows, then (when the setting
    is on) the automatic ones."""
    rows = list(policy.get(task, []))
    return rows + (auto_entries(task, policy, table) if enabled else [])


def auto_for(policy: dict[str, list[Any]], *, enabled: bool, table: dict[str, Any] | None) -> Callable[[str], list[Any]]:
    """The `auto` callable models.resolve takes."""
    def auto(task: str) -> list[Any]:
        return auto_entries(task, policy, table) if enabled else []
    return auto


def model_name(model: str) -> str:
    """A model as people say it, the same rule as the core's
    settings.ModelName with no catalogue name: "gemini-3.8-flash" is
    "Gemini 3.8 Flash", "deepseek-v4-pro" is "DeepSeek V4 Pro",
    "claude-haiku-5-5" is "Claude Haiku 5.5"."""
    parts = [p for p in model.split("/")[-1].lower().split("-")]
    out: list[str] = []
    i = 0
    while i < len(parts):
        p = parts[i]
        if not p:
            i += 1
            continue
        if p.isdigit() and i + 1 < len(parts) and parts[i + 1].isdigit():
            out.append(f"{p}.{parts[i + 1]}")
            i += 2
            continue
        if p == "deepseek":
            out.append("DeepSeek")
        elif len(p) > 1 and p[0] == "v" and p[1].isdigit():
            out.append(p.upper())
        else:
            out.append(p[:1].upper() + p[1:])
        i += 1
    return " ".join(out)


def name(provider: str) -> str:
    return NAMES.get(provider, provider[:1].upper() + provider[1:])
