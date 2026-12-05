"""Pydantic schemas for every structured output in the worker."""
from __future__ import annotations

from typing import Any, Literal

from pydantic import BaseModel, Field, model_validator
from pydantic.json_schema import SkipJsonSchema

from ..schema import Claim, EquityClaim, EquityReport, Report, Scenario, Valuation  # the report schema lives in worker/schema.py

Role = Literal["project", "social", "narrative", "onchain", "contrarian", "synthesis", "scout"]


# The size of a role's final answer. A report that ran past the output limit
# used to fail the whole session (16,000 tokens of JSON on 9 Oct 2026), so
# the schema states the limits and validation trims instead of refusing: a
# few characters over is never worth a lost session. At these limits a full
# report is about 4,000 tokens, well under FINAL_MAX_TOKENS in the loop.
MAX_CLAIMS = 10
MAX_LIST_ITEMS = 8
CLAIM_CHARS = 300
EXCERPT_CHARS = 300
SUMMARY_CHARS = 1200
ITEM_CHARS = 240


def _cut(text: Any, limit: int) -> Any:
    if isinstance(text, str) and len(text) > limit:
        return text[:limit - 1].rstrip() + "\u2026"
    return text


def _cut_list(items: Any, n: int, chars: int) -> Any:
    if isinstance(items, list):
        return [_cut(i, chars) for i in items[:n]]
    return items


class RoleClaim(Claim):
    claim_id: str = Field(description="Stable id of the form <role>-<n>")

    @model_validator(mode="before")
    @classmethod
    def _trim(cls, data: Any) -> Any:
        if isinstance(data, dict):
            data = dict(data)
            data["claim"] = _cut(data.get("claim"), CLAIM_CHARS)
            data["excerpt"] = _cut(data.get("excerpt"), EXCERPT_CHARS)
        return data


class RoleReport(BaseModel):
    role: Role
    summary: str = Field(description=f"At most {SUMMARY_CHARS} characters")
    claims: list[RoleClaim] = Field(description=f"At most {MAX_CLAIMS} claims, the strongest first; claim and excerpt at most {CLAIM_CHARS} characters each. "
                                                "Every claim is already in evidence.jsonl; copy, do not expand")
    unknowns: list[str] = Field(default_factory=list, description=f"At most {MAX_LIST_ITEMS} short lines")
    blocked_fetches: list[str] = Field(default_factory=list, description=f"At most {MAX_LIST_ITEMS} URLs")
    questions_answered: list[str] = Field(default_factory=list, description=f"At most {MAX_LIST_ITEMS} short lines")
    # Set by Mandate, never by the model (hidden from the schema): the
    # session stopped before a final answer and this report was built from
    # the evidence it had already written.
    partial: SkipJsonSchema[bool] = False
    stopped_because: SkipJsonSchema[str | None] = None

    @model_validator(mode="before")
    @classmethod
    def _trim(cls, data: Any) -> Any:
        if isinstance(data, dict):
            data = dict(data)
            data["summary"] = _cut(data.get("summary"), SUMMARY_CHARS)
            if isinstance(data.get("claims"), list):
                data["claims"] = data["claims"][:MAX_CLAIMS]
            for k in ("unknowns", "blocked_fetches", "questions_answered"):
                if k in data:
                    data[k] = _cut_list(data[k], MAX_LIST_ITEMS, ITEM_CHARS if k != "blocked_fetches" else 500)
        return data


class Attack(BaseModel):
    target_claim_id: str
    attack: str = Field(description=f"At most {CLAIM_CHARS} characters")
    verdict: Literal["refuted", "weakened", "unverifiable"]
    evidence: RoleClaim | None = None
    resolving_fact: str = Field(description="The single fact that would settle this attack")

    @model_validator(mode="before")
    @classmethod
    def _trim(cls, data: Any) -> Any:
        if isinstance(data, dict):
            data = dict(data)
            data["attack"] = _cut(data.get("attack"), CLAIM_CHARS)
            data["resolving_fact"] = _cut(data.get("resolving_fact"), ITEM_CHARS)
        return data


class ContrarianReport(BaseModel):
    role: Literal["contrarian"] = "contrarian"
    counter_thesis: str = Field(description=f"At most {SUMMARY_CHARS} characters")
    attacks: list[Attack] = Field(description=f"At most {MAX_CLAIMS} attacks, the most damaging first")
    new_risk_claims: list[RoleClaim] = Field(default_factory=list, description=f"At most {MAX_LIST_ITEMS} claims")
    confidence_haircut: float = Field(ge=0, le=0.5)
    surviving_bull_point: str
    invalidation: str = Field(default="", description="The single fact that would invalidate the bundle's thesis")
    unknowns: list[str] = Field(default_factory=list, description=f"At most {MAX_LIST_ITEMS} short lines")
    blocked_fetches: list[str] = Field(default_factory=list)
    partial: SkipJsonSchema[bool] = False
    stopped_because: SkipJsonSchema[str | None] = None

    @model_validator(mode="before")
    @classmethod
    def _trim(cls, data: Any) -> Any:
        if isinstance(data, dict):
            data = dict(data)
            data["counter_thesis"] = _cut(data.get("counter_thesis"), SUMMARY_CHARS)
            if isinstance(data.get("attacks"), list):
                data["attacks"] = data["attacks"][:MAX_CLAIMS]
            if isinstance(data.get("new_risk_claims"), list):
                data["new_risk_claims"] = data["new_risk_claims"][:MAX_LIST_ITEMS]
            if "unknowns" in data:
                data["unknowns"] = _cut_list(data["unknowns"], MAX_LIST_ITEMS, ITEM_CHARS)
        return data


# --- Stocks: the same shapes over the equity components -------------------------

EquityRole = Literal["business", "fundamentals", "ownership", "news", "contrarian"]


class EquityRoleClaim(EquityClaim):
    claim_id: str = Field(description="Stable id of the form <role>-<n>")

    @model_validator(mode="before")
    @classmethod
    def _trim(cls, data: Any) -> Any:
        if isinstance(data, dict):
            data = dict(data)
            data["claim"] = _cut(data.get("claim"), CLAIM_CHARS)
            data["excerpt"] = _cut(data.get("excerpt"), EXCERPT_CHARS)
        return data


class EquityRoleReport(RoleReport):
    role: EquityRole  # type: ignore[assignment]
    claims: list[EquityRoleClaim] = Field(description=f"At most {MAX_CLAIMS} claims, the strongest first; claim and excerpt at most "  # type: ignore[assignment]
                                                      f"{CLAIM_CHARS} characters each. Every claim is already in evidence.jsonl; copy, do not expand")


class EquityAttack(Attack):
    evidence: EquityRoleClaim | None = None  # type: ignore[assignment]


class EquityContrarianReport(ContrarianReport):
    attacks: list[EquityAttack] = Field(description=f"At most {MAX_CLAIMS} attacks, the most damaging first")  # type: ignore[assignment]
    new_risk_claims: list[EquityRoleClaim] = Field(default_factory=list, description=f"At most {MAX_LIST_ITEMS} claims")  # type: ignore[assignment]


# The find labels (core/internal/labels, the console's #lib/labels): keep the
# three lists in step. The Scout returns at most four; they replace the rule
# labels the core derived (labels.Merge).
Label = Literal["Meme", "Protocol", "Project", "Layer 1", "Layer 2", "DeFi", "AI", "Privacy", "RWA", "Gaming",
                "Stablecoin", "Exchange token", "Stock"]
LABELS: tuple[str, ...] = Label.__args__  # type: ignore[attr-defined]
MAX_LABELS = 4
THESIS_CHARS = 200


def clean_labels(raw: Any) -> list[str]:
    """Known labels only, matched without case, once each, in taxonomy order, at most MAX_LABELS. A label the
    model made up is dropped rather than failing the verdict (the call is already paid for)."""
    if not isinstance(raw, list):
        return []
    by = {x.lower(): x for x in LABELS}
    got = {by[str(x).strip().lower()] for x in raw if str(x).strip().lower() in by}
    return [x for x in LABELS if x in got][:MAX_LABELS]


# The scout's categories, and the near misses models send instead (15 Oct
# 2026: "gaming" failed a paid verdict). Matched without case; anything else
# is "other", so a made up category never fails the verdict.
CATEGORIES: tuple[str, ...] = ("defi", "infra", "consumer", "ai", "rwa", "meme", "other")
CATEGORY_ALIASES = {
    "gaming": "consumer", "game": "consumer", "games": "consumer", "gamefi": "consumer", "social": "consumer",
    "socialfi": "consumer", "nft": "consumer", "nfts": "consumer", "entertainment": "consumer", "payments": "consumer",
    "infrastructure": "infra", "layer 1": "infra", "layer 2": "infra", "l1": "infra", "l2": "infra", "bridge": "infra",
    "oracle": "infra", "depin": "infra", "privacy": "infra", "interoperability": "infra",
    "dex": "defi", "lending": "defi", "stablecoin": "defi", "yield": "defi", "derivatives": "defi", "perps": "defi",
    "real world assets": "rwa", "real-world assets": "rwa", "tokenization": "rwa",
    "memecoin": "meme", "memes": "meme", "meme coin": "meme",
    "artificial intelligence": "ai", "ai agents": "ai", "agents": "ai",
}
# A verdict that left out its confidence is kept at this low figure rather
# than thrown away (12 Oct 2026: "confidence Field required").
MISSING_CONFIDENCE = 0.3


def clean_category(raw: Any) -> str:
    """One of CATEGORIES: the model's word without case, its known near miss, or "other"."""
    k = str(raw or "").strip().lower().replace("_", " ")
    if k in CATEGORIES:
        return k
    return CATEGORY_ALIASES.get(k, "other")


def clean_confidence(raw: Any) -> float:
    """A figure from 0 to 1. A percentage (70) reads as 0.7; missing or unreadable is MISSING_CONFIDENCE."""
    try:
        v = float(raw)
    except (TypeError, ValueError):
        return MISSING_CONFIDENCE
    if v != v:  # NaN
        return MISSING_CONFIDENCE
    if 1 < v <= 100:
        v = v / 100
    return min(1.0, max(0.0, v))


class ScoutVerdict(BaseModel):
    priority: Literal[0, 1, 2, 3]
    attention: Literal[0, 1, 2, 3] = 0
    value: Literal[0, 1, 2, 3] = 0
    category: Literal["defi", "infra", "consumer", "ai", "rwa", "meme", "other"]
    one_line: str
    why: list[str] = Field(max_length=3)
    red_flags: list[str] = Field(default_factory=list)
    research_questions: list[str] = Field(default_factory=list, max_length=3)
    confidence: float = Field(ge=0, le=1)
    # scout v3 (12 Oct 2026): the find's labels and a one-line thesis, "why this could matter", from the same call.
    labels: list[Label] = Field(default_factory=list, max_length=MAX_LABELS)
    thesis: str = ""

    @model_validator(mode="before")
    @classmethod
    def _labels_and_thesis(cls, data: Any) -> Any:
        if isinstance(data, dict):
            data = dict(data)
            data["labels"] = clean_labels(data.get("labels"))
            # a near miss keeps its meaning as a label when it names one ("gaming" is the Gaming label)
            word = str(data.get("category") or "").strip().lower()
            data["category"] = clean_category(word)
            extra = clean_labels([word]) if word not in CATEGORIES else []
            if extra and extra[0] not in data["labels"] and len(data["labels"]) < MAX_LABELS:
                data["labels"] = clean_labels(data["labels"] + extra)
            data["confidence"] = clean_confidence(data.get("confidence"))
            if data.get("thesis") is None:
                data["thesis"] = ""
            data["thesis"] = _cut(str(data["thesis"]).strip(), THESIS_CHARS)
        return data


# The improve workflow's proposals. The metric and change kind
# sets mirror the core: evalMetrics and lowerIsBetter in
# core/internal/workflow/eval.go, the change kinds proposalFrom accepts in
# core/internal/workflow/builtins.go. Keep them in step.
EvalMetric = Literal["spearman", "mean_brier", "precision_top_decile", "direction_accuracy", "cost_per_report"]
LOWER_IS_BETTER = frozenset({"mean_brier", "cost_per_report"})
ChangeKind = Literal["weights", "scorer", "prompt", "code"]


class ScopeWeights(BaseModel):
    """Evidence weight per source reliability (scoring.Weights)."""
    primary: float | None = None
    secondary: float | None = None
    official: float | None = None
    social: float | None = None
    unknown: float | None = None


class ScopeComponents(BaseModel):
    """A number per score component (scoring.Components), for max or target."""
    project_quality: float | None = None
    traction: float | None = None
    team: float | None = None
    development: float | None = None
    tokenomics: float | None = None
    liquidity: float | None = None
    onchain: float | None = None
    social: float | None = None
    attention: float | None = None
    narrative: float | None = None
    mispricing: float | None = None


class ProposalScope(BaseModel):
    """What the change touches. weights, max, targets, max_risk_penalty and
    risk_points_each are read by the core's rescore (CandidateParams); paths
    and agents describe a prompt or code change for the improve run's
    research and plan stages."""
    weights: ScopeWeights | None = None
    max: ScopeComponents | None = None
    targets: ScopeComponents | None = None
    max_risk_penalty: float | None = Field(default=None, ge=0, le=100)
    risk_points_each: float | None = Field(default=None, ge=0, le=100)
    paths: list[str] = Field(default_factory=list, max_length=20, description="Repository paths the change would touch")
    agents: list[str] = Field(default_factory=list, max_length=10, description="Agent names whose prompt would change")


class Proposal(BaseModel):
    title: str = Field(min_length=3, max_length=160)
    rationale: str = Field(min_length=10, description="Why, citing the retro numbers or the changelog lines it rests on")
    metric: EvalMetric = Field(description="The one primary metric the change should move")
    expected_delta: float = Field(description="Signed change in the metric's own units: negative for mean_brier and cost_per_report, positive otherwise")
    change_kind: ChangeKind
    scope: ProposalScope | None = None

    @model_validator(mode="after")
    def _sign(self) -> "Proposal":
        if self.expected_delta == 0:
            raise ValueError("expected_delta must not be zero")
        if self.metric in LOWER_IS_BETTER and self.expected_delta > 0:
            raise ValueError(f"lower {self.metric} is better, so expected_delta must be negative")
        if self.metric not in LOWER_IS_BETTER and self.expected_delta < 0:
            raise ValueError(f"higher {self.metric} is better, so expected_delta must be positive")
        if self.change_kind in ("weights", "scorer"):
            s = self.scope
            if s is None or not any(v is not None for v in (s.weights, s.max, s.targets, s.max_risk_penalty, s.risk_points_each)):
                raise ValueError("a weights or scorer change must name the numbers it changes in scope")
        return self


class WatchProposals(BaseModel):
    proposals: list[Proposal] = Field(default_factory=list, max_length=5)
    skipped: list[str] = Field(default_factory=list, max_length=20, description="One line per changed source that warranted no proposal, and why")


SCHEMAS: dict[str, type[BaseModel]] = {
    "RoleReport": RoleReport,
    "ContrarianReport": ContrarianReport,
    "Report": Report,
    "ScoutVerdict": ScoutVerdict,
    "Proposal": Proposal,
    "WatchProposals": WatchProposals,
    "EquityRoleReport": EquityRoleReport,
    "EquityContrarianReport": EquityContrarianReport,
    "EquityReport": EquityReport,
}


def _strict(node: Any) -> Any:
    """Anthropic's structured output requires additionalProperties: false on
    every object; Pydantic omits it. Applied recursively, $defs included."""
    if isinstance(node, dict):
        if node.get("type") == "object" and "additionalProperties" not in node:
            node["additionalProperties"] = False
        if node.get("type") in ("integer", "number"):
            for k in ("minimum", "maximum", "exclusiveMinimum", "exclusiveMaximum", "multipleOf"):
                node.pop(k, None)
        if node.get("type") in ("string", "array"):
            for k in ("minLength", "maxLength", "minItems", "maxItems", "pattern", "format"):
                node.pop(k, None)
        for v in list(node.values()):
            _strict(v)
    elif isinstance(node, list):
        for v in node:
            _strict(v)
    return node


def json_schema(name: str) -> dict[str, Any]:
    return _strict(SCHEMAS[name].model_json_schema())
