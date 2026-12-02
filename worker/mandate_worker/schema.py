"""The shapes the AI roles return, validated in code (pydantic).

A claim's source is a stored fact: `fact_ids` replace the harness claim's
source address, snapshot, excerpt and fetch time, because the fact already
holds the endpoint, the fetch time and the saved answer. `kind` replaces
the research score component. Over-long text is trimmed, never refused: a
few characters over is not worth a lost session."""
from __future__ import annotations

from typing import Any, Literal

from pydantic import BaseModel, Field, field_validator, model_validator
from pydantic.json_schema import SkipJsonSchema

MAX_CLAIMS = 10
MAX_LIST_ITEMS = 8
MAX_ATTACKS = 10
CLAIM_CHARS = 400
SUMMARY_CHARS = 1200
ITEM_CHARS = 240
PARAGRAPH_CHARS = 1600

Kind = Literal["price", "depth", "holders", "flow", "context"]
Verdict = Literal["refuted", "weakened", "unverifiable"]
Decision = Literal["propose", "decline", "escalate"]
MEMO_HEADINGS = ("Finding", "Cause", "The case against", "Decision")


def _cut(text: Any, limit: int) -> Any:
    if isinstance(text, str) and len(text) > limit:
        return text[:limit - 1].rstrip() + "…"
    return text


def _cut_list(items: Any, n: int, chars: int) -> Any:
    if isinstance(items, list):
        return [_cut(i, chars) for i in items[:n]]
    return items


def _ids(v: Any) -> list[int]:
    """Fact or claim ids as ints; "12", 12.0 and "fact:12" are read as 12, anything else dropped."""
    out: list[int] = []
    for x in v or []:
        if isinstance(x, bool):
            continue
        if isinstance(x, str):
            x = x.strip().removeprefix("fact:").removeprefix("{fact:").rstrip("}")
        try:
            n = int(x)
        except (TypeError, ValueError):
            continue
        if n > 0 and n not in out:
            out.append(n)
    return out


class Claim(BaseModel):
    text: str = Field(description=f"One statement, at most {CLAIM_CHARS} characters; every figure as {{fact:<id>}}")
    kind: Kind = Field(description="price, depth (pools and liquidity), holders, flow (trades and volume) or context")
    supports: bool = Field(description="True when the facts support acting on the breach; false when they argue against acting")
    fact_ids: list[int] = Field(description="Ids of the facts, returned by a tool in this investigation, the claim rests on")
    as_of: str | None = Field(default=None, description="ISO 8601 time the facts refer to (copy the fact's as_of)")
    # Set by code once the core keeps the claim (its claim id); never by the model.
    id: SkipJsonSchema[int | None] = None

    @model_validator(mode="before")
    @classmethod
    def _trim(cls, data: Any) -> Any:
        if isinstance(data, dict):
            data = dict(data)
            data["text"] = _cut(data.get("text"), CLAIM_CHARS)
        return data

    @field_validator("fact_ids", mode="before")
    @classmethod
    def _fact_ids(cls, v: Any) -> list[int]:
        return _ids(v)


class RoleReport(BaseModel):
    role: Literal["market", "token"]
    summary: str = Field(description=f"At most {SUMMARY_CHARS} characters; figures as {{fact:<id>}}")
    claims: list[Claim] = Field(description=f"At most {MAX_CLAIMS} claims, the strongest first")
    unknowns: list[str] = Field(default_factory=list, description=f"At most {MAX_LIST_ITEMS} short lines: what could not be found")

    @model_validator(mode="before")
    @classmethod
    def _trim(cls, data: Any) -> Any:
        if isinstance(data, dict):
            data = dict(data)
            data["summary"] = _cut(data.get("summary"), SUMMARY_CHARS)
            if isinstance(data.get("claims"), list):
                data["claims"] = data["claims"][:MAX_CLAIMS]
            if "unknowns" in data:
                data["unknowns"] = _cut_list(data["unknowns"], MAX_LIST_ITEMS, ITEM_CHARS)
        return data


class Attack(BaseModel):
    claim_id: int = Field(description="The id of the claim attacked, one of the ids in the brief")
    verdict: Verdict
    reason: str = Field(description=f"At most {CLAIM_CHARS} characters; figures as {{fact:<id>}}")
    fact_ids: list[int] = Field(default_factory=list, description="Ids of the facts the attack rests on")

    @model_validator(mode="before")
    @classmethod
    def _trim(cls, data: Any) -> Any:
        if isinstance(data, dict):
            data = dict(data)
            data["reason"] = _cut(data.get("reason"), CLAIM_CHARS)
        return data

    @field_validator("fact_ids", mode="before")
    @classmethod
    def _fact_ids(cls, v: Any) -> list[int]:
        return _ids(v)


class ChallengerReport(BaseModel):
    role: Literal["challenger"] = "challenger"
    case_against: str = Field(description=f"The strongest case against acting, at most {SUMMARY_CHARS} characters")
    attacks: list[Attack] = Field(description=f"At most {MAX_ATTACKS} attacks, the most damaging first")
    confidence_haircut: float = Field(ge=0, le=0.5, description="How much the attacks should lower confidence, 0 to 0.5")
    unknowns: list[str] = Field(default_factory=list, description=f"At most {MAX_LIST_ITEMS} short lines")

    @model_validator(mode="before")
    @classmethod
    def _trim(cls, data: Any) -> Any:
        if isinstance(data, dict):
            data = dict(data)
            data["case_against"] = _cut(data.get("case_against"), SUMMARY_CHARS)
            if isinstance(data.get("attacks"), list):
                data["attacks"] = data["attacks"][:MAX_ATTACKS]
            if "unknowns" in data:
                data["unknowns"] = _cut_list(data["unknowns"], MAX_LIST_ITEMS, ITEM_CHARS)
            h = data.get("confidence_haircut")
            if isinstance(h, (int, float)) and not isinstance(h, bool):
                data["confidence_haircut"] = min(0.5, max(0.0, float(h)))
        return data


class Paragraph(BaseModel):
    n: int
    heading: str = Field(description="Finding, Cause, The case against, or Decision")
    text: str = Field(description="Every figure written as {fact:<id>}; no typed numbers")
    fact_ids: list[int] = Field(default_factory=list)

    @model_validator(mode="before")
    @classmethod
    def _trim(cls, data: Any) -> Any:
        if isinstance(data, dict):
            data = dict(data)
            data["text"] = _cut(data.get("text"), PARAGRAPH_CHARS)
        return data

    @field_validator("fact_ids", mode="before")
    @classmethod
    def _fact_ids(cls, v: Any) -> list[int]:
        return _ids(v)


class Memo(BaseModel):
    """docs/API.md Memo. `gaps` is written by code (a role that did not
    finish), never by the model."""
    decision: Decision
    headline: str = Field(description="One sentence, no figures typed")
    paragraphs: list[Paragraph] = Field(description="Four paragraphs: Finding, Cause, The case against, Decision")
    plan_id: int | None = Field(default=None, description="For propose: the id of one plan from candidate_plans; else null")
    could_not_support: list[str] = Field(default_factory=list, description="Statements the facts could not support")
    gaps: SkipJsonSchema[list[str]] = Field(default_factory=list)

    @model_validator(mode="before")
    @classmethod
    def _trim(cls, data: Any) -> Any:
        if isinstance(data, dict):
            data = dict(data)
            data["headline"] = _cut(data.get("headline"), ITEM_CHARS)
            if "could_not_support" in data:
                data["could_not_support"] = _cut_list(data["could_not_support"], MAX_LIST_ITEMS * 2, ITEM_CHARS)
            pid = data.get("plan_id")
            if isinstance(pid, str):
                digits = pid.strip().lstrip("planPLAN:#- ")
                data["plan_id"] = int(digits) if digits.isdigit() else None
        return data

    @model_validator(mode="after")
    def _propose_names_a_plan(self) -> "Memo":
        if self.decision == "propose" and not self.plan_id:
            raise ValueError("a propose decision must name a plan_id from candidate_plans")
        if self.decision != "propose":
            self.plan_id = None
        return self


class AskParagraph(BaseModel):
    n: int
    text: str = Field(description="Every figure written as {fact:<id>}; no typed numbers")
    fact_ids: list[int] = Field(default_factory=list)

    @field_validator("fact_ids", mode="before")
    @classmethod
    def _fact_ids(cls, v: Any) -> list[int]:
        return _ids(v)


class AskAnswer(BaseModel):
    paragraphs: list[AskParagraph] = Field(description="One to four short paragraphs answering the question")
    could_not_tell: list[str] = Field(default_factory=list, description="What the stored facts could not tell; may be empty")

    @model_validator(mode="before")
    @classmethod
    def _trim(cls, data: Any) -> Any:
        if isinstance(data, dict):
            data = dict(data)
            if isinstance(data.get("paragraphs"), list):
                data["paragraphs"] = data["paragraphs"][:4]
            if "could_not_tell" in data:
                data["could_not_tell"] = _cut_list(data["could_not_tell"], MAX_LIST_ITEMS, ITEM_CHARS)
        return data


SCHEMAS: dict[str, type[BaseModel]] = {
    "RoleReport": RoleReport,
    "ChallengerReport": ChallengerReport,
    "Memo": Memo,
    "AskAnswer": AskAnswer,
}


def _strict(node: Any) -> Any:
    """Anthropic's structured output requires additionalProperties: false on
    every object; Pydantic omits it. Range and length keywords are dropped
    (validation in code enforces and trims them). Applied recursively."""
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
