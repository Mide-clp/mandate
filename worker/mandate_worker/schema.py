"""The shapes the AI roles return, validated in code (pydantic).

A claim's source is a stored fact: `fact_ids` name it, because the fact
already holds the endpoint, the fetch time and the saved answer. `kind` is
the claim's score component. Over-long text is trimmed, never refused: a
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


# --- Vault review -------------------------------------------------------------

Instruction = Literal["nothing", "watch", "look_closer", "propose", "escalate"]
INSTRUCTIONS: tuple[str, ...] = ("nothing", "watch", "look_closer", "propose", "escalate")
NOTE_CHARS = 600


class ReviewItem(BaseModel):
    mint: str = Field(description="The holding's mint, exactly as in the digest")
    instruction: Instruction = Field(description="One of: nothing, watch, look_closer, propose, escalate")
    note: str = Field(description=f"At most {NOTE_CHARS} characters; every figure as {{fact:<id>}} from the digest")
    fact_ids: list[int] = Field(default_factory=list, description="Ids of the facts the note cites")

    @model_validator(mode="before")
    @classmethod
    def _trim(cls, data: Any) -> Any:
        if isinstance(data, dict):
            data = dict(data)
            data["note"] = _cut(data.get("note"), NOTE_CHARS)
            if isinstance(data.get("instruction"), str):
                data["instruction"] = data["instruction"].strip().lower().replace(" ", "_")
        return data

    @field_validator("fact_ids", mode="before")
    @classmethod
    def _fact_ids(cls, v: Any) -> list[int]:
        return _ids(v)


class SignersAnswer(BaseModel):
    decision: Literal["propose", "watch", "decline"] = Field(description="propose: suggest more signers must approve; watch: no change yet; decline: suggest no change")
    why: str = Field(description=f"At most {NOTE_CHARS} characters, plain words; every figure as {{fact:<id>}} from the digest")
    fact_ids: list[int] = Field(default_factory=list, description="Ids of the facts the reasons cite")

    @model_validator(mode="before")
    @classmethod
    def _trim(cls, data: Any) -> Any:
        if isinstance(data, dict):
            data = dict(data)
            data["why"] = _cut(data.get("why"), NOTE_CHARS)
            if isinstance(data.get("decision"), str):
                data["decision"] = data["decision"].strip().lower()
        return data

    @field_validator("fact_ids", mode="before")
    @classmethod
    def _fact_ids(cls, v: Any) -> list[int]:
        return _ids(v)


class ReviewAnswer(BaseModel):
    items: list[ReviewItem] = Field(description="One item per holding in the digest")
    signers: SignersAnswer | None = Field(default=None, description="Only when the brief says one signer alone can move the treasury")


# --- Drafted policy -----------------------------------------------------------

class LineInput(BaseModel):
    """docs/API.md LineInput. The threshold is the one number the drafter
    writes as a number; its rationale cites the facts it came from."""
    line_id: str | None = None
    metric: str = Field(description="One of the metrics given in the brief")
    params: dict[str, Any] | None = Field(default=None, description="Metric parameters, e.g. {\"mint\": \"...\"}")
    op: Literal["lt", "lte", "gt", "gte", "eq"]
    threshold: float = Field(description="The limit, in the metric's unit (a share is a fraction, 0.4 not 40)")
    unit: str = Field(description="The metric's unit as given in the brief")
    severity: Literal["act", "warn", "watch"] = "act"
    consecutive_checks: int = Field(default=3, description="Checks in a row before the clause counts as breached")
    min_hours: float | None = None


class DraftClause(BaseModel):
    input: LineInput
    rationale: str = Field(description=f"At most {NOTE_CHARS} characters; every figure as {{fact:<id>}} from the digest")
    fact_ids: list[int] = Field(default_factory=list, description="Ids of the facts the limit was taken from")

    @model_validator(mode="before")
    @classmethod
    def _trim(cls, data: Any) -> Any:
        if isinstance(data, dict):
            data = dict(data)
            data["rationale"] = _cut(data.get("rationale"), NOTE_CHARS)
        return data

    @field_validator("fact_ids", mode="before")
    @classmethod
    def _fact_ids(cls, v: Any) -> list[int]:
        return _ids(v)


class DraftAnswer(BaseModel):
    clauses: list[DraftClause] = Field(description="Between 3 and 10 clauses")


# --- Replayed cases -----------------------------------------------------------

class CaseReply(BaseModel):
    action: Decision
    plan_id: int | None = Field(default=None, description="For propose: the id of one of the given plans; else null")
    reason: str = Field(description=f"At most {NOTE_CHARS} characters; every figure as {{fact:<id>}} from the case facts")
    fact_ids: list[int] = Field(default_factory=list, description="Ids of the facts the reason cites")

    @model_validator(mode="before")
    @classmethod
    def _trim(cls, data: Any) -> Any:
        if isinstance(data, dict):
            data = dict(data)
            data["reason"] = _cut(data.get("reason"), NOTE_CHARS)
            pid = data.get("plan_id")
            if isinstance(pid, str):
                digits = "".join(ch for ch in pid if ch.isdigit())
                data["plan_id"] = int(digits) if digits else None
        return data

    @field_validator("fact_ids", mode="before")
    @classmethod
    def _fact_ids(cls, v: Any) -> list[int]:
        return _ids(v)

    @model_validator(mode="after")
    def _propose_names_a_plan(self) -> "CaseReply":
        if self.action == "propose" and not self.plan_id:
            raise ValueError("a propose action must name a plan_id from the given plans")
        if self.action != "propose":
            self.plan_id = None
        return self


# --- Notes (M3/M4): a coin's case, call and conditions ----------------------

CASE_CHARS = 900
WHY_CHARS = 300


class NoteCondition(BaseModel):
    """One condition: a measure from the brief's list, a comparison and a
    limit. The limit is the only number the analyst types."""
    measure: str = Field(description="The id of one measure from the brief's list")
    op: Literal["lt", "lte", "gt", "gte", "eq"]
    limit: float | None = Field(default=None, description="The limit in the measure's unit (a share is a fraction); null for a word measure")
    limit_text: str | None = Field(default=None, description="For a word measure only: none or live")
    why: str = Field(description=f"One sentence, at most {WHY_CHARS} characters; every figure as {{fact:<id>}}")
    fact_ids: list[int] = Field(default_factory=list, description="Ids of the facts the reason cites")

    @field_validator("fact_ids", mode="before")
    @classmethod
    def _fact_ids(cls, v: Any) -> list[int]:
        return _ids(v)


class NoteCall(BaseModel):
    """One call for 7 days (M8) against SOL, or against BTC for SOL itself:
    the token ends the week more than 5 percentage points ahead of its
    benchmark, more than 5 behind, or within 5 points of it."""
    benchmark: Literal["SOL", "BTC"] = Field(default="SOL", description="SOL; BTC only when the note is on SOL itself, as the brief says")
    said: Literal["ahead", "behind", "within"] = Field(
        description="ahead: the token's 7-day change beats the benchmark's by more than 5 points; behind: trails it by more than 5; within: within 5 points")
    confidence: int = Field(description="How sure, 0 to 100; 50 is a coin toss")

    @field_validator("confidence", mode="before")
    @classmethod
    def _conf(cls, v: Any) -> Any:
        if isinstance(v, float):
            return int(round(v))
        return v


class NoteDraft(BaseModel):
    case_for: str = Field(description=f"At most {CASE_CHARS} characters; every figure as {{fact:<id>}}")
    conditions: list[NoteCondition] = Field(description="Three to five conditions")
    call: NoteCall


class CaseAgainst(BaseModel):
    case_against: str = Field(description=f"At most {CASE_CHARS} characters; every figure as {{fact:<id>}}")


SCHEMAS: dict[str, type[BaseModel]] = {
    "RoleReport": RoleReport,
    "ChallengerReport": ChallengerReport,
    "Memo": Memo,
    "ReviewAnswer": ReviewAnswer,
    "DraftAnswer": DraftAnswer,
    "CaseReply": CaseReply,
    "NoteDraft": NoteDraft,
    "CaseAgainst": CaseAgainst,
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

